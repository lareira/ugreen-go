// Package client implements the UGOS Pro HTTP transport: base URL handling,
// the RSA login handshake, per-request token sealing, the response envelope,
// typed errors, and automatic re-authentication with single-flight semantics.
//
// Status: transport, envelope, and pagination landed (issue #4); the login
// handshake and token sealing land with issue #5, typed errors and
// re-authentication with issue #6.
//
// This is the single test seam of the SDK: unit tests for the SDK, CLI, and
// MCP server all exercise this package's HTTP boundary against a mock UGOS
// server built on httptest. Nothing else in the codebase talks to the network.
//
// The wire protocol is reverse-engineered from the UGOS Pro web UI and
// verified against UGOS Pro 1.17.0.0095 (DXP4800 Plus). See docs/adr/0001
// for the methodology and docs/api.md for the endpoint inventory.
package client
