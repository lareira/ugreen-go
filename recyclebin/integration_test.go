//go:build integration

package recyclebin_test

// Integration tests against a real NAS (issue #25). They are read-only:
// they read the switches, the bins, the plan targets, the plans, and (when a
// share's bin holds files) its listing. Run manually, never in CI:
//
//	UGREEN_HOST=https://nas.local:9443 \
//	UGREEN_USER=agent \
//	UGREEN_PASSWORD=... \
//	go test -tags=integration ./recyclebin/ -run TestRecycleBinIntegration
//
// The Recycle Bin endpoints are part of the file manager and always exist.

import (
	"context"
	"os"
	"testing"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/recyclebin"
)

func recycleIntegrationClient(t *testing.T) *client.Client {
	t.Helper()
	host := os.Getenv("UGREEN_HOST")
	user := os.Getenv("UGREEN_USER")
	pass := os.Getenv("UGREEN_PASSWORD")
	if host == "" || user == "" || pass == "" {
		t.Skip("set UGREEN_HOST/UGREEN_USER/UGREEN_PASSWORD to run integration tests")
	}
	c, err := client.New(host, client.WithInsecureSkipVerify())
	if err != nil {
		t.Fatalf("client.New: %v", err)
	}
	if _, err := c.Login(context.Background(), user, pass); err != nil {
		t.Fatalf("Login: %v", err)
	}
	return c
}

// TestRecycleBinIntegration verifies the read-only Recycle Bin contract.
func TestRecycleBinIntegration(t *testing.T) {
	c := recycleIntegrationClient(t)
	ctx := context.Background()

	cfg, err := recyclebin.Config(ctx, c)
	if err != nil {
		t.Fatalf("Config: %v", err)
	}
	t.Logf("recycle switches: desktop=%t folder=%t", cfg.DesktopRecycle, cfg.DirRecycle)

	bins, err := recyclebin.Bins(ctx, c)
	if err != nil {
		t.Fatalf("Bins: %v", err)
	}
	for _, bin := range bins.All() {
		if bin.Name == "" || bin.Path == "" {
			t.Errorf("bin = %+v, want name and path", bin)
		}
		if bin.RecyclePath != "" && !recyclebin.InRecycle(bin.RecyclePath) {
			t.Errorf("bin recycle path = %q, want a #recycle component", bin.RecyclePath)
		}
	}

	if _, err := recyclebin.Plans(ctx, c); err != nil {
		t.Fatalf("Plans: %v", err)
	}
	if _, err := recyclebin.PlanChoices(ctx, c); err != nil {
		t.Fatalf("PlanChoices: %v", err)
	}

	// List every non-empty bin's root; this is read-only.
	for _, bin := range bins.All() {
		if !bin.RecycleNotEmpty || bin.RecyclePath == "" {
			continue
		}
		files, err := recyclebin.ListAt(ctx, c, bin.RecyclePath)
		if err != nil {
			t.Fatalf("ListAt(%s): %v", bin.RecyclePath, err)
		}
		for _, file := range files {
			if file.Name == "" || !recyclebin.InRecycle(file.Path) {
				t.Errorf("file = %+v, want a name and a #recycle path", file)
			}
		}
	}
}
