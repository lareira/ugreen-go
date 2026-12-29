#!/usr/bin/env node
// tools/capture/capture.js — Playwright capture script for the UGOS Pro web UI.
//
// Drives the web UI against a real NAS and records every API request/response
// (method, path, query, headers, bodies, timing) to a JSONL file, for API
// discovery and the post-update re-validation ritual. See README.md.

import { chromium } from 'playwright';
import { createWriteStream, mkdirSync, readFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const __dirname = dirname(fileURLToPath(import.meta.url));

// Single source of truth for the tool version (package.json).
const TOOL_VERSION = JSON.parse(readFileSync(resolve(__dirname, 'package.json'), 'utf8')).version;

// Only traffic under /ugreen/ is the API surface; the rest of the web UI
// (SPA assets, fonts, images) is noise for discovery purposes.
const API_PREFIX = '/ugreen/';

// The login response carries the UGOS build the capture was taken against.
const LOGIN_PATH = '/ugreen/v1/verify/login';

// Header values that carry session material. Names are recorded, values are
// redacted by default (--no-redact keeps them, for local-only use).
const SENSITIVE_HEADERS = new Set([
    'x-ugreen-token',
    'x-ugreen-security-key',
    'x-rsa-token',
    'cookie',
    'authorization',
    'set-cookie',
]);

// Body fields that carry session material (login password, session token).
const SENSITIVE_BODY_FIELDS = new Set([
    'password',
    'token',
    'token_id',
    'static_token',
    'third_token',
]);

// Query keys whose values may carry session material (tokens, keys).
const SENSITIVE_QUERY_KEYS = new Set([
    'token',
    'key',
    'password',
    'passwd',
    'pwd',
    'secret',
    'auth',
]);

// Non-JSON bodies (images, downloads) are summarized, not dumped.
const MAX_BODY_BYTES = 1 << 20; // 1 MiB

const LOGIN_USERNAME_SELECTOR = 'input[name="ugos-username"]';
const LOGIN_PASSWORD_SELECTOR = 'input[name="ugos-password"]';
const LOGIN_BUTTON_SELECTOR = 'button:has-text("Login")';

function usage() {
    console.log(`Usage: node capture.js [options]

Drives the UGOS Pro web UI against a real NAS and records every API
request/response to a JSONL file for API discovery.

Options (env var in parentheses):
  --host HOST        NAS host or base URL, e.g. 192.0.2.20 (UGREEN_HOST)
  --user USER        login username (UGREEN_USER)
  --password PASS    login password (UGREEN_PASSWORD)
  --out FILE         output file; default captures/<ts>-<host>.jsonl
                     (UGREEN_CAPTURE_OUT)
  --duration SECS    stop after SECS seconds; default: wait for Enter
                     (UGREEN_CAPTURE_DURATION)
  --headful          show the browser window (default: headless)
  --no-redact        keep sensitive header/body values (tokens, passwords)
  --help             show this help

Credentials are required; prefer env vars over flags (flags leak into shell
history). Captures contain session data and device identifiers — the
captures/ directory is gitignored; never commit a capture file.`);
}

function parseArgs(argv) {
    const args = {
        host: process.env.UGREEN_HOST,
        user: process.env.UGREEN_USER,
        password: process.env.UGREEN_PASSWORD,
        out: process.env.UGREEN_CAPTURE_OUT,
        duration: process.env.UGREEN_CAPTURE_DURATION,
        headful: false,
        redact: true,
    };
    for (let i = 0; i < argv.length; i++) {
        const a = argv[i];
        switch (a) {
            case '--host':
                args.host = argv[++i];
                break;
            case '--user':
                args.user = argv[++i];
                break;
            case '--password':
                args.password = argv[++i];
                break;
            case '--out':
                args.out = argv[++i];
                break;
            case '--duration':
                args.duration = argv[++i];
                break;
            case '--headful':
                args.headful = true;
                break;
            case '--no-redact':
                args.redact = false;
                break;
            case '--help':
                usage();
                process.exit(0);
            default:
                console.error(`error: unknown option: ${a}`);
                usage();
                process.exit(2);
        }
    }
    if (!args.host || !args.user || !args.password) {
        console.error(
            'error: --host, --user and --password are required (or UGREEN_HOST, UGREEN_USER, UGREEN_PASSWORD)',
        );
        usage();
        process.exit(2);
    }
    if (args.duration !== undefined && !/^\d+$/.test(args.duration)) {
        console.error('error: --duration must be a number of seconds');
        process.exit(2);
    }
    return args;
}

function baseUrl(host) {
    let h = host.trim();
    if (!/^https?:\/\//i.test(h)) h = `https://${h}`;
    return h.replace(/\/+$/, '');
}

function redactHeaders(headers, redact) {
    const out = {};
    for (const [k, v] of Object.entries(headers)) {
        out[k] = redact && SENSITIVE_HEADERS.has(k.toLowerCase()) ? '<redacted>' : v;
    }
    return out;
}

function redactBody(value, redact) {
    if (!redact || value === null || typeof value !== 'object') return value;
    if (Array.isArray(value)) return value.map((v) => redactBody(v, redact));
    const out = {};
    for (const [k, v] of Object.entries(value)) {
        out[k] = SENSITIVE_BODY_FIELDS.has(k.toLowerCase()) ? '<redacted>' : redactBody(v, redact);
    }
    return out;
}

function redactQuery(searchParams, redact) {
    const out = {};
    for (const [k, v] of searchParams) {
        out[k] = redact && SENSITIVE_QUERY_KEYS.has(k.toLowerCase()) ? '<redacted>' : v;
    }
    return out;
}

// JSON bodies are parsed for discovery; non-JSON bodies are summarized, not
// dumped (a multipart upload would otherwise fill the capture with file data).
function tryParseJson(text) {
    const trimmed = text.trimStart();
    if (!trimmed.startsWith('{') && !trimmed.startsWith('[')) return null;
    try {
        return JSON.parse(text);
    } catch {
        return null;
    }
}

function parseBody(text) {
    if (!text) return null;
    if (text.length > MAX_BODY_BYTES) {
        return { note: `body truncated (${text.length} bytes)` };
    }
    return tryParseJson(text) ?? text;
}

async function readResponseBody(response) {
    const ct = (response.headers()['content-type'] || '').toLowerCase();
    // Bail on the declared size before buffering: a large download under
    // /ugreen/ must not be read into memory just to be discarded.
    const len = parseInt(response.headers()['content-length'] || '', 10);
    if (Number.isFinite(len) && len > MAX_BODY_BYTES) {
        return { note: `body truncated (${len} bytes, ${ct || 'no content-type'})` };
    }
    const buf = await response.body().catch(() => null);
    if (buf === null) return { note: 'body unreadable' };
    if (buf.length > MAX_BODY_BYTES) {
        return { note: `body truncated (${buf.length} bytes, ${ct || 'no content-type'})` };
    }
    const text = buf.toString('utf8');
    return tryParseJson(text) ?? {
        note: `non-JSON body (${buf.length} bytes, ${ct || 'no content-type'})`,
    };
}

// Recorder: correlates requests with responses (Playwright gives us the same
// Request object on both events) and appends one JSON line per API request.
// Entries are buffered until start() is called (after login), so a failed run
// leaves no output file, and the meta line can carry the UGOS version.
function makeRecorder(out, redact) {
    let stream = null;
    const pending = new Map(); // Request -> entry
    const endpoints = new Map(); // "METHOD path" -> count
    const buffer = [];
    let seq = 0;
    let written = 0;
    let loginEntry = null;
    let resolveLoginDone;
    // Resolves when the login request is finalized (success or failure), so
    // callers can read the UGOS version without racing the async body read.
    const loginDone = new Promise((r) => {
        resolveLoginDone = r;
    });

    function writeLine(entry) {
        if (!stream) {
            buffer.push(entry);
            return;
        }
        stream.write(JSON.stringify(entry) + '\n');
        written++;
    }

    function start(meta) {
        stream = createWriteStream(out, { flags: 'w' });
        stream.write(JSON.stringify({ _meta: meta }) + '\n');
        for (const entry of buffer) {
            stream.write(JSON.stringify(entry) + '\n');
            written++;
        }
        buffer.length = 0;
    }

    function onRequest(request) {
        let url;
        try {
            url = new URL(request.url());
        } catch {
            return; // not an HTTP(S) request
        }
        if (!url.pathname.startsWith(API_PREFIX)) return;
        const entry = {
            ts: new Date().toISOString(),
            seq: ++seq,
            method: request.method(),
            // Origin + path only: the raw query string would defeat the
            // redaction below (the redacted params live in `query`).
            url: url.origin + url.pathname,
            path: url.pathname,
            query: redactQuery(url.searchParams, redact),
            requestHeaders: redactHeaders(request.headers(), redact),
            requestBody: redactBody(parseBody(request.postData()), redact),
            startedAt: Date.now(),
        };
        pending.set(request, entry);
    }

    // Shared finalize for completed and failed requests: drop the pending
    // entry, record timing, count the endpoint, and write the line.
    function finalize(request, extra) {
        const entry = pending.get(request);
        if (!entry) return;
        pending.delete(request);
        entry.durationMs = Date.now() - entry.startedAt;
        delete entry.startedAt;
        Object.assign(entry, extra);
        if (entry.path === LOGIN_PATH) {
            loginEntry = entry;
            resolveLoginDone();
        }
        const key = `${entry.method} ${entry.path}`;
        endpoints.set(key, (endpoints.get(key) || 0) + 1);
        writeLine(entry);
    }

    async function onResponse(response) {
        const request = response.request();
        if (!pending.has(request)) return;
        finalize(request, {
            response: {
                status: response.status(),
                headers: redactHeaders(response.headers(), redact),
                body: redactBody(await readResponseBody(response), redact),
            },
        });
    }

    function onRequestFailed(request) {
        if (!pending.has(request)) return;
        finalize(request, { failed: request.failure()?.errorText || 'unknown' });
    }

    // UGOS build the capture was taken against, from the login response.
    function loginVersion() {
        return loginEntry?.response?.body?.data?.system_version || null;
    }

    function close() {
        return new Promise((resolveClose) => {
            stream.end(() => resolveClose());
        });
    }

    return {
        onRequest,
        onResponse,
        onRequestFailed,
        start,
        loginDone,
        loginVersion,
        close,
        get written() {
            return written;
        },
        endpoints,
    };
}

async function login(page, user, password) {
    await page.waitForSelector(LOGIN_USERNAME_SELECTOR, { timeout: 30000 });
    await page.fill(LOGIN_USERNAME_SELECTOR, user);
    await page.fill(LOGIN_PASSWORD_SELECTOR, password);
    await page.click(LOGIN_BUTTON_SELECTOR);
    try {
        await page.waitForSelector(LOGIN_USERNAME_SELECTOR, { state: 'detached', timeout: 30000 });
    } catch {
        const hint = await page
            .evaluate(() => document.body.innerText.replace(/\s+/g, ' ').trim().slice(0, 200))
            .catch(() => '');
        console.error(`error: login did not complete within 30s${hint ? ` — page says: ${hint}` : ''}`);
        process.exitCode = 1;
        throw new Error('login failed');
    }
}

async function main() {
    const args = parseArgs(process.argv.slice(2));
    const base = baseUrl(args.host);
    const out = args.out
        ? resolve(args.out)
        : resolve(__dirname, 'captures', `${new Date().toISOString().replace(/[:.]/g, '-')}-${args.host}.jsonl`);
    mkdirSync(dirname(out), { recursive: true });

    const browser = await chromium.launch({
        headless: !args.headful,
    });
    const context = await browser.newContext({
        ignoreHTTPSErrors: true, // the NAS serves a self-signed cert
    });
    const page = await context.newPage();

    const recorder = makeRecorder(out, args.redact);
    page.on('request', recorder.onRequest);
    page.on('response', recorder.onResponse);
    page.on('requestfailed', recorder.onRequestFailed);

    console.log(`capturing API traffic to ${out}`);
    console.log(`opening ${base}/desktop/ ...`);
    await page.goto(`${base}/desktop/`, { waitUntil: 'domcontentloaded', timeout: 60000 });

    console.log(`logging in as ${args.user} ...`);
    await login(page, args.user, args.password);
    // The login response may still be finalizing (async body read); wait for it
    // so _meta.ugosVersion is not spuriously null on a fast network.
    await Promise.race([
        recorder.loginDone,
        new Promise((r) => setTimeout(r, 10000)),
    ]);
    const ugosVersion = recorder.loginVersion();
    recorder.start({
        tool: 'ugreen-capture',
        version: TOOL_VERSION,
        startedAt: new Date().toISOString(),
        redacted: args.redact,
        host: args.host,
        user: args.user,
        ugosVersion,
    });
    console.log(`logged in${ugosVersion ? ` (UGOS ${ugosVersion})` : ''}; capturing...`);

    // Capture window: fixed duration, or until Enter / Ctrl+C.
    let finish;
    const stopped = new Promise((resolveStop) => {
        finish = resolveStop;
    });
    if (args.duration !== undefined) {
        const secs = parseInt(args.duration, 10);
        console.log(`capturing for ${secs}s (--duration); press Ctrl+C to stop early`);
        setTimeout(finish, secs * 1000);
    } else if (process.stdin.isTTY) {
        console.log('capturing until you press Enter — click through the UI to exercise endpoints');
        process.stdin.resume();
        process.stdin.once('data', finish);
    } else {
        console.log('no TTY and no --duration; capturing for 30s');
        setTimeout(finish, 30 * 1000);
    }
    process.on('SIGINT', () => {
        console.log('\nstopping...');
        finish();
    });

    await stopped;
    await recorder.close();
    await browser.close();

    const sorted = [...recorder.endpoints.entries()].sort((a, b) => b[1] - a[1]);
    console.log(`\nwrote ${recorder.written} requests to ${out}`);
    if (ugosVersion) console.log(`UGOS version: ${ugosVersion}`);
    console.log('endpoints:');
    for (const [ep, n] of sorted) console.log(`  ${String(n).padStart(3)}x ${ep}`);
    console.log('\nre-validation: diff the endpoints above against docs/api.md;');
    console.log('see tools/capture/README.md for the full ritual.');
}

main().catch((err) => {
    console.error(`error: ${err.message}`);
    process.exit(1);
});
