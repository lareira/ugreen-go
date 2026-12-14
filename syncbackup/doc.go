// Package syncbackup is the resource package for the syncbackup domain of
// the UGOS Pro API: the Sync & Backup app.
//
// The package covers the app's global settings and warnings, the remote
// sync/backup connections, the sync and backup tasks (list and live
// progress) and their control operations (start, stop, delete), the
// transfer and operation logs, the available backup storage pools, and
// the Syncthing device settings (serial number, API key, relay
// configuration). All endpoints were captured from the app's web bundle
// and verified against a real NAS (UGOS Pro 1.17.0.0095, Sync & Backup
// 1.19.0.0058).
//
// See docs/api.md for the endpoint inventory and
// docs/domains/syncbackup.md for the per-domain API documentation.
package syncbackup
