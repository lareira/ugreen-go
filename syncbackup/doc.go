// Package syncbackup is the resource package for the syncbackup domain of
// the UGOS Pro API: the Sync & Backup app.
//
// The package covers the app's global settings and warnings, the remote
// sync/backup connections (list and create), the sync and backup tasks
// (create, update, list, live progress, and control: start, stop, delete),
// task-name and path checks, the transfer and operation logs, the
// available backup storage pools, and the Syncthing device settings
// (serial number, API key, relay configuration).
//
// The read endpoints were captured from the app's web bundle and verified
// against a real NAS (UGOS Pro 1.17.0.0095, Sync & Backup 1.19.0.0058).
// Task and connection creation were implemented from the captured request
// contract; the test NAS has no configured connection, so create/update
// are exercised by the mock-based tests rather than the live integration
// tests.
//
// See docs/api.md for the endpoint inventory and
// docs/domains/syncbackup.md for the per-domain API documentation.
package syncbackup
