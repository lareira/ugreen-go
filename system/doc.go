// Package system provides read-only system operations for the UGOS Pro
// API: hardware information (GetMachineInfo), firmware version and status
// (GetFirmwareVersion, GetFirmwareStatus), live system readings
// (GetLiveStats), and the version-support contract (SupportedVersion,
// CheckVersion).
//
// It is the first domain slice (issue #12) and the first tracer bullet
// through the SDK, CLI, and MCP layers. The response shapes are captured
// from UGOS Pro 1.17.0.0095 (see docs/api.md and
// docs/domains/system.md).
package system
