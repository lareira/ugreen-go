//go:build integration

package network_test

// Integration tests against a real NAS, gated by the integration build tag
// (docs/testing.md). The read-only test needs only the NAS env vars; the
// mutating test is gated further by UGREEN_TEST_NETWORK=1 because interface
// changes can move or disconnect the NAS:
//
//	UGREEN_HOST=https://nas.local:9443 \
//	UGREEN_USER=agent \
//	UGREEN_PASSWORD=... \
//	UGREEN_TEST_NETWORK=1 \
//	go test -tags=integration ./network/ -run TestNetworkIntegration
//
// There is no resource to create: interfaces, DNS, and gateways already
// exist on the NAS. The mutating test instead flips the benign
// clash-check switch and reverses the gateway order, and registers a
// t.Cleanup before each change that restores exactly the field it
// touched (not the whole object, so a concurrent change is not
// clobbered). Interface writes are deliberately not exercised against a
// live NAS: changing the interface that carries the session's address
// can cut the connection.

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/network"
)

func networkTestEnabled() bool {
	return os.Getenv("UGREEN_TEST_NETWORK") == "1"
}

func networkIntegrationClient(t *testing.T) *client.Client {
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

// TestNetworkIntegrationReadOnly lists the interfaces, reads the general
// settings, the default gateways, and the IPv6 nominee.
func TestNetworkIntegrationReadOnly(t *testing.T) {
	c := networkIntegrationClient(t)
	ctx := context.Background()

	ifaces, err := network.ListInterfaces(ctx, c, network.InterfacesAll)
	if err != nil {
		t.Fatalf("ListInterfaces: %v", err)
	}
	if len(ifaces) == 0 {
		t.Fatal("no interfaces reported")
	}
	for _, iface := range ifaces {
		if iface.Interface == "" || iface.Label == "" {
			t.Errorf("interface = %+v, want a name and label", iface)
		}
	}
	if _, err := network.ListInterfaces(ctx, c, network.InterfacesValidEth); err != nil {
		t.Fatalf("ListInterfaces(valid_eth): %v", err)
	}

	general, err := network.GetGeneral(ctx, c)
	if err != nil {
		t.Fatalf("GetGeneral: %v", err)
	}
	if general.General.DNSMode == 1 && len(general.General.DNS) == 0 {
		t.Errorf("manual DNS mode with no servers: %+v", general.General)
	}

	if _, err := network.ListGateways(ctx, c); err != nil {
		t.Fatalf("ListGateways: %v", err)
	}
	if _, err := network.GetIPv6Nominee(ctx, c); err != nil {
		t.Fatalf("GetIPv6Nominee: %v", err)
	}
}

// TestNetworkIntegration flips the benign clash-check switch and reverses
// the IPv4 gateway order, restoring each in a t.Cleanup registered before
// the change. Nothing is created, so the cleanup restores exactly the
// fields it touched.
func TestNetworkIntegration(t *testing.T) {
	if !networkTestEnabled() {
		t.Skip("set UGREEN_TEST_NETWORK=1 to run network write integration tests")
	}
	c := networkIntegrationClient(t)
	ctx := context.Background()

	before, err := network.GetGeneral(ctx, c)
	if err != nil {
		t.Fatalf("GetGeneral: %v", err)
	}
	originalClash := before.General.ClashCheck != 0
	// Restore the switch, not the whole object, so a concurrent change to
	// another setting is not clobbered. Registered before the change.
	t.Cleanup(func() {
		restoreCtx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if _, _, err := network.UpdateGeneral(restoreCtx, c, network.GeneralChange{ClashCheck: &originalClash}); err != nil {
			t.Errorf("restore clash_check: %v", err)
		}
	})
	changedClash := !originalClash
	after, _, err := network.UpdateGeneralFrom(ctx, c, *before, network.GeneralChange{ClashCheck: &changedClash})
	if err != nil {
		t.Fatalf("UpdateGeneral (clash_check): %v", err)
	}
	if got := after.General.ClashCheck != 0; got != changedClash {
		t.Errorf("clash_check = %t, want %t", got, changedClash)
	}

	gateways, err := network.ListGateways(ctx, c)
	if err != nil {
		t.Fatalf("ListGateways: %v", err)
	}
	if len(gateways.IPv4) > 1 {
		originalOrder := make([]string, 0, len(gateways.IPv4))
		for _, entry := range gateways.IPv4 {
			originalOrder = append(originalOrder, entry.Interface)
		}
		t.Cleanup(func() {
			restoreCtx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			if _, err := network.SetGatewayOrder(restoreCtx, c, false, originalOrder); err != nil {
				t.Errorf("restore gateway order: %v", err)
			}
		})
		reversed := make([]string, 0, len(originalOrder))
		for i := len(originalOrder) - 1; i >= 0; i-- {
			reversed = append(reversed, originalOrder[i])
		}
		now, err := network.SetGatewayOrder(ctx, c, false, reversed)
		if err != nil {
			t.Fatalf("SetGatewayOrder (reverse): %v", err)
		}
		if now.IPv4[0].Interface != reversed[0] {
			t.Errorf("first gateway = %q, want %q", now.IPv4[0].Interface, reversed[0])
		}
	}
}
