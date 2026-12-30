package client

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"syscall"
)

// UGOS protocol error codes (docs/api.md). Match *Error.Code against these
// to branch on specific failures (e.g. re-auth on CodeAuthExpired).
//
// 404, 1005, 1006, 1007, 1101, 1115, 9999, 1301, and 1321 are captured from the
// real NAS (UGOS Pro 1.17.0.0095): unknown routes answer with a bare HTTP 404
// and an empty body (no envelope), malformed requests answer 1005
// "Parameter error!", a password sealed with the wrong key answers 1006
// "Password decryption failed!", a taken username answers 1007
// "Username already exists", password-protected operations (e.g.
// volume deletion) answer 1115 when the submitted password is wrong, iSCSI
// X-CurPass-Token verification failures answer 1101, an
// operation already in progress (e.g. a volume already being deleted)
// answers 9999 "Operation failed", a download token issued for the wrong
// parameters answers 1301 "Access not allowed", and a file move/copy with
// the same source and destination answers 1321 "File source and
// destination cannot be the same". The Theater app answers 1300 "No access
// permission" and 1508 "Resource does not exist"; the Recycle Bin app
// answers 1359 when a system-wide cleanup plan already exists. Two codes
// come from reconstructed contracts rather than this repo's captures: 1014
// (a sync/backup task without a configured connection) and 1302 (a
// download-center add pointing at a missing directory). The
// task-failed code (5000) is the mock's contract, provisional until captured
// (ADR-0001).
const (
	CodeBadCredentials     = 1003
	CodeTokenEmpty         = 1010
	CodeConnectionMissing  = 1014
	CodeAuthExpired        = 1024
	CodeNotFound           = 404
	CodeValidation         = 1005
	CodeUsernameExists     = 1007
	CodePasswordDecrypt    = 1006
	CodeBadPassword        = 1115
	CodePasswordVerify     = 1101
	CodeNoPermission       = 1300
	CodeAccessNotAllowed   = 1301
	CodePathMissing        = 1302
	CodeSamePath           = 1321
	CodePlanExists         = 1359
	CodeResourceMissing    = 1508
	CodeOperationFailed    = 9999
	CodeTaskFailed         = 5000
	CodeAppWorkflowRunning = 7026
)

// ugosError is the UGOS API error: the envelope's code, msg, and optional
// debug field. The raw code is preserved so callers can match on specific
// failures (e.g. 1024 auth expired, 1003 bad credentials). It is the base
// of the typed errors below: every typed error embeds *ugosError and
// unwraps to it, so errors.As matches both the specific type and *Error.
//
// The type is unexported under the name ugosError so the typed errors can
// embed it: an embedded field named Error would shadow the Error() method
// and break the error interface.
type ugosError struct {
	Code  int
	Msg   string
	Debug string
}

// Error implements the error interface.
func (e *ugosError) Error() string {
	if e.Debug != "" {
		return fmt.Sprintf("ugos error %d: %s (debug: %s)", e.Code, e.Msg, e.Debug)
	}
	return fmt.Sprintf("ugos error %d: %s", e.Code, e.Msg)
}

// Error is the generic UGOS error, returned for envelope codes without a
// dedicated type. It aliases the unexported base type (see ugosError).
type Error = ugosError

// AuthError is a UGOS authentication error: bad credentials (1003), token
// empty (1010), or auth expired (1024). Match with errors.As.
type AuthError struct{ *ugosError }

// Unwrap exposes the embedded base so errors.As matches both AuthError and
// the generic Error.
func (e *AuthError) Unwrap() error { return e.ugosError }

// NotFoundError is a UGOS not-found error (404): the requested resource
// does not exist. The real NAS answers unknown routes with a bare HTTP 404
// and an empty body (no envelope), which the client maps to this type.
// Match with errors.As.
type NotFoundError struct{ *ugosError }

// Unwrap exposes the embedded base so errors.As matches both NotFoundError
// and the generic Error.
func (e *NotFoundError) Unwrap() error { return e.ugosError }

// ValidationError is a UGOS validation error (1005 "Parameter error!",
// captured from the real NAS): the request was rejected for invalid input.
// Match with errors.As.
type ValidationError struct{ *ugosError }

// Unwrap exposes the embedded base so errors.As matches both
// ValidationError and the generic Error.
func (e *ValidationError) Unwrap() error { return e.ugosError }

// TaskFailedError is a failed async task (5000, provisional): the task
// status endpoint reported a failure. Match with errors.As.
type TaskFailedError struct{ *ugosError }

// Unwrap exposes the embedded base so errors.As matches both
// TaskFailedError and the generic Error.
func (e *TaskFailedError) Unwrap() error { return e.ugosError }

// Retryable reports whether err is worth retrying: a UGOS auth-expired
// error (1024) or a transient network failure — a timeout or a
// connection-level failure (connection refused, reset, unreachable).
// Deterministic failures (certificate or pin mismatch, protocol errors,
// DNS not-found) and explicit cancellation (context.Canceled) are not
// retryable.
func Retryable(err error) bool {
	if IsAuthExpired(err) {
		return true
	}
	// The client's own transport failures arrive as *url.Error; classify
	// the wrapped error, not the wrapper.
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		err = urlErr.Err
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return netErr.Timeout() ||
			errors.Is(err, syscall.ECONNREFUSED) ||
			errors.Is(err, syscall.ECONNRESET) ||
			errors.Is(err, syscall.EHOSTUNREACH) ||
			errors.Is(err, syscall.ENETUNREACH)
	}
	return false
}

// IsAuthExpired reports whether err is a UGOS auth-expired error (1024).
// It is the narrow classification behind Retryable's auth branch, exported
// for callers that need the distinction (e.g. the CLI's re-login policy).
func IsAuthExpired(err error) bool {
	var ugosErr *Error
	return errors.As(err, &ugosErr) && ugosErr.Code == CodeAuthExpired
}

// CodeName returns the friendly name of a known UGOS error code
// (docs/api.md), or "" for codes without a name. It is the SDK's
// code→name decoration table: the CLI uses it to decorate error output
// ("error 1024 (auth expired): ...").
func CodeName(code int) string {
	switch code {
	case CodeBadCredentials:
		return "bad credentials"
	case CodeTokenEmpty:
		return "token empty"
	case CodeConnectionMissing:
		return "connection error"
	case CodeAuthExpired:
		return "auth expired"
	case CodeNotFound:
		return "not found"
	case CodeValidation:
		return "parameter error"
	case CodePasswordDecrypt:
		return "password decryption failed"
	case CodeBadPassword:
		return "incorrect password"
	case CodePasswordVerify:
		return "password verification failed"
	case CodeNoPermission:
		return "no permission"
	case CodeAccessNotAllowed:
		return "access not allowed"
	case CodePathMissing:
		return "path does not exist"
	case CodeSamePath:
		return "source and destination are the same"
	case CodePlanExists:
		return "cleanup plan already exists"
	case CodeResourceMissing:
		return "resource does not exist"
	case CodeOperationFailed:
		return "operation failed"
	case CodeTaskFailed:
		return "task failed"
	case CodeAppWorkflowRunning:
		return "app workflow running"
	case CodeUsernameExists:
		return "username already exists"
	}
	return ""
}

// ErrorString renders an error for humans: UGOS errors carry their code,
// a friendly code name (CodeName), the server message, and the debug
// field; other errors render as-is. It is the shared decoration used by
// the CLI's error output and the MCP server's tool results.
func ErrorString(err error) string {
	var ugosErr *Error
	if errors.As(err, &ugosErr) {
		s := fmt.Sprintf("error %d", ugosErr.Code)
		if name := CodeName(ugosErr.Code); name != "" {
			s += fmt.Sprintf(" (%s)", name)
		}
		s += ": " + ugosErr.Msg
		if ugosErr.Debug != "" {
			s += fmt.Sprintf(" (debug: %s)", ugosErr.Debug)
		}
		// Preserve context added by wrappers around the typed error (e.g.
		// a domain prerequisite hint): the wrapper's text ends with the
		// embedded error's own text, so its prefix is kept in front of
		// the decorated code (issue #85).
		if msg := err.Error(); msg != ugosErr.Error() {
			if prefix, ok := strings.CutSuffix(msg, ugosErr.Error()); ok {
				return prefix + s
			}
		}
		return s
	}
	return err.Error()
}

// envelopeError returns the typed error for a non-200 envelope code, or
// nil.
func envelopeError(env envelope) error {
	if env.Code == 200 {
		return nil
	}
	return classifyError(env.Code, env.Msg, env.Debug)
}

// classifyError maps a UGOS envelope code to its typed error. Codes
// without a dedicated type return *Error. It is also used for bare HTTP
// statuses (the real NAS answers unknown routes with HTTP 404 and no
// envelope). The task-failed code (5000) is the mock's contract,
// provisional until captured from the real NAS (ADR-0001).
func classifyError(code int, msg, debug string) error {
	e := &ugosError{Code: code, Msg: msg, Debug: debug}
	switch code {
	case CodeBadCredentials, CodeTokenEmpty, CodeAuthExpired:
		return &AuthError{ugosError: e}
	case CodeNotFound:
		return &NotFoundError{ugosError: e}
	case CodeValidation:
		return &ValidationError{ugosError: e}
	case CodeTaskFailed:
		return &TaskFailedError{ugosError: e}
	}
	return e
}
