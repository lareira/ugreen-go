// Package files is the resource package for the files domain of the UGOS
// Pro API: files and folders on a UGOS NAS — list, create, upload,
// download, move, copy, delete, and rename them. See
// docs/domains/files.md for the domain overview and docs/api.md for the
// endpoint inventory.
//
// Move and copy are asynchronous: they return a *client.Task handle
// polled via the desktop task list (client.NewTaskList); callers block on
// completion with Wait. All other operations are synchronous.
package files
