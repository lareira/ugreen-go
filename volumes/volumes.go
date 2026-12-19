// Package volumes is the resource package for the volumes domain of the
// UGOS Pro API: storage volumes on a UGOS NAS — create, list, delete, and
// inspect them. See doc.go for the domain overview and docs/api.md for
// the endpoint inventory.
package volumes

import (
	"context"
	"net/http"
	"net/url"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/validate"
)

// Volume is one storage volume, the data of GET /v1/storage/volume/list.
// The response shape is captured from UGOS Pro 1.17.0.0095.
type Volume struct {
	Name              string   `json:"name"`       // e.g. "volume1"
	Label             string   `json:"label"`      // e.g. "Volume 1"
	Device            string   `json:"device"`     // e.g. "/dev/mapper/ug_..._pool1-volume1"
	Filesystem        string   `json:"filesystem"` // e.g. "ext4", "btrfs"
	UUID              string   `json:"uuid"`
	Health            int      `json:"health"` // 0 = healthy
	Hostname          string   `json:"hostname"`
	Total             int64    `json:"total"`     // bytes
	Used              int64    `json:"used"`      // bytes
	Available         int64    `json:"available"` // bytes
	HasCache          bool     `json:"hascache"`
	CacheName         string   `json:"cachename"`
	MountPath         string   `json:"mntpath"` // e.g. "/volume1"
	MountPaths        []string `json:"mntpaths"`
	PoolName          string   `json:"poolname"`
	Status            int      `json:"status"`   // 0 = ready
	Describe          string   `json:"describe"` // user description
	SpaceAlertPercent int      `json:"space_alert_percent"`
	ReadyToUse        bool     `json:"ready_to_use"`
	IsHome            bool     `json:"is_home"`
	CacheMode         string   `json:"cache_mode"`
}

// List fetches all volumes (GET /v1/storage/volume/list).
func List(ctx context.Context, c *client.Client) ([]Volume, error) {
	var out struct {
		Result []Volume `json:"result"`
	}
	if err := c.Get(ctx, "/v1/storage/volume/list", nil, &out); err != nil {
		return nil, err
	}
	return out.Result, nil
}

// NextName returns the next auto-generated volume name (GET
// /v1/storage/volume/name), e.g. "Volume 2". The web UI calls it when the
// create-volume dialog opens, to prefill the name field.
func NextName(ctx context.Context, c *client.Client) (string, error) {
	var out struct {
		Result string `json:"result"`
	}
	if err := c.Get(ctx, "/v1/storage/volume/name", nil, &out); err != nil {
		return "", err
	}
	return out.Result, nil
}

// CreateRequest is the body of POST /v1/storage/volume/createWithPool, as
// captured from the web UI: the storage pool name and the volume's size
// and filesystem. Size is a human-readable string ("17GB", "1TB"); the
// web UI sends the value the user typed, and the NAS parses it.
type CreateRequest struct {
	Pool    string        `json:"pool"`
	Storage CreateStorage `json:"storage"`
}

// CreateStorage is the storage section of CreateRequest.
type CreateStorage struct {
	Size       string `json:"size"`
	Filesystem string `json:"filesystem"`
}

// Create creates a volume on a storage pool (POST
// /v1/storage/volume/createWithPool). The operation is synchronous: the
// response data is empty and the volume appears in List once formatting
// completes. Pool, size, and filesystem are required; empty or
// whitespace-only values return a *validate.Error before any request is
// sent (issue #8).
func Create(ctx context.Context, c *client.Client, req CreateRequest) error {
	var v validate.Validator
	v.Required("pool", req.Pool)
	v.Required("size", req.Storage.Size)
	v.Required("filesystem", req.Storage.Filesystem)
	if err := v.Err(); err != nil {
		return err
	}
	return c.Post(ctx, "/v1/storage/volume/createWithPool", req, nil)
}

// deleteRequest is the body of POST /v1/storage/volume/delete, as
// captured from the web UI: the volume's device path.
type deleteRequest struct {
	Name string `json:"name"`
}

// Delete deletes a volume (POST /v1/storage/volume/delete). The operation
// is password-protected: the login password is RSA-sealed with a fresh key
// from POST /v1/verify/check (client.SealCurrentPassword) and sent in the
// X-CurPass-Token and X-Cloud-Token headers, as captured from the web UI.
// A wrong password answers 1115 (client.CodeBadPassword); a password
// sealed with the wrong key answers 1006 (client.CodePasswordDecrypt).
// The delete is asynchronous: the request answers success and the volume
// disappears from the list shortly after; a second delete while one is in
// progress answers 9999 (client.CodeOperationFailed). Device is the
// volume's device path (Volume.Device). An empty device returns a
// *validate.Error before any request is sent; no stored login credentials
// returns client.ErrNoCredentials.
func Delete(ctx context.Context, c *client.Client, device string) error {
	var v validate.Validator
	v.Required("device", device)
	if err := v.Err(); err != nil {
		return err
	}
	sealed, err := c.SealCurrentPassword(ctx)
	if err != nil {
		return err
	}
	extra := http.Header{
		"X-CurPass-Token": {sealed},
		"X-Cloud-Token":   {sealed},
	}
	return c.DoWithHeaders(ctx, http.MethodPost, "/v1/storage/volume/delete", deleteRequest{Name: device}, nil, extra, nil)
}

// SpaceUsage is the data of GET /v1/storage/volume/spaceUsage: the
// volume's space broken down by consumer (shared folders, LUNs,
// snapshots, system directories). The response shape is captured from
// UGOS Pro 1.17.0.0095.
type SpaceUsage struct {
	Total        int64 `json:"total"`      // bytes
	Available    int64 `json:"available"`  // bytes
	ShareSize    int64 `json:"share_size"` // bytes in shared folders
	SnapshotSize int64 `json:"snapshot_size"`
	LUNSize      int64 `json:"lun_size"`
	OtherSize    int64 `json:"other_size"`
	Finished     bool  `json:"finished"` // true when the breakdown is complete
}

// Usage fetches the space-usage breakdown of a volume (GET
// /v1/storage/volume/spaceUsage?poolName=...&volumeName=...). PoolName
// and VolumeName are the pool and volume names (Volume.PoolName,
// Volume.Name).
func Usage(ctx context.Context, c *client.Client, poolName, volumeName string) (*SpaceUsage, error) {
	var v validate.Validator
	v.Required("poolName", poolName)
	v.Required("volumeName", volumeName)
	if err := v.Err(); err != nil {
		return nil, err
	}
	var out SpaceUsage
	query := url.Values{"poolName": {poolName}, "volumeName": {volumeName}}
	if err := c.Get(ctx, "/v1/storage/volume/spaceUsage", query, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
