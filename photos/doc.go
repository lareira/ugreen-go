// Package photos is the resource package for the Photos app of the UGOS Pro
// API: the library timeline and folder browser, albums, the folder-range
// settings, and the thumbnail-regeneration RPC (folder reindex), which is a
// long-running operation polled through the folder settings and blocked on
// with client.Task.Wait. See docs/api.md for the endpoint inventory and
// docs/domains/photos.md for the per-domain documentation.
package photos
