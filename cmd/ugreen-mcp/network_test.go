package main

// Network MCP-tool tests (issue #20), run against the mock UGOS server —
// the single test seam of the SDK (docs/testing.md). They drive the tools
// through an MCP client and assert their JSON text results, including the
// read-modify-write interface and general updates.

import (
	"context"
	"testing"

	"github.com/lareira/ugreen-go/internal/mockugos"
)

func TestNetworkTools(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser(testUser, testPassword)
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), testUser, testPassword); err != nil {
		t.Fatalf("Login: %v", err)
	}
	cs := connectClient(t, newHandler(c, testUser, testPassword, ""))

	// Interface list, filtered and unfiltered.
	all := callToolJSON(t, cs, "ugreen_network_interface_list")
	if entries, ok := all["interfaces"].([]any); !ok || len(entries) != 4 {
		t.Fatalf("interface_list = %v, want four interfaces", all)
	}
	ethOnly := callToolJSONArgs(t, cs, "ugreen_network_interface_list", map[string]any{
		"selector": "valid_eth",
	})
	if entries := ethOnly["interfaces"].([]any); len(entries) != 2 {
		t.Errorf("interface_list(valid_eth) = %v, want two", ethOnly)
	}

	// Interface get by label.
	iface := callToolJSONArgs(t, cs, "ugreen_network_interface_get", map[string]any{"name": "LAN1"})
	if iface["interface"] != "eth0" || iface["label"] != "LAN1" {
		t.Errorf("interface_get = %v, want eth0/LAN1", iface)
	}

	// Interface update read-modify-write.
	updated := callToolJSONArgs(t, cs, "ugreen_network_interface_update", map[string]any{
		"name": "eth0", "ipv4_dns": []any{"9.9.9.9", "149.112.112.112"},
	})
	if addrs, ok := updated["addresses"].([]any); !ok || len(addrs) != 1 {
		t.Errorf("interface_update = %v, want one address", updated)
	}
	again := callToolJSONArgs(t, cs, "ugreen_network_interface_get", map[string]any{"name": "eth0"})
	ipv4, ok := again["ipv4"].(map[string]any)
	if !ok || len(ipv4["dns"].([]any)) != 2 || ipv4["dns"].([]any)[0] != "9.9.9.9" {
		t.Errorf("dns after update = %v, want 9.9.9.9", again["ipv4"])
	}

	// General get and update.
	general := callToolJSON(t, cs, "ugreen_network_general_get")
	g := general["general"].(map[string]any)
	if g["dns_mode"] != float64(1) {
		t.Errorf("general = %v, want manual DNS", g)
	}
	changed := callToolJSONArgs(t, cs, "ugreen_network_general_update", map[string]any{
		"dns": []any{"1.0.0.1"}, "prior_ipv4": true,
	})
	cg := changed["general"].(map[string]any)
	if dns := cg["dns"].([]any); len(dns) != 1 || dns[0] != "1.0.0.1" {
		t.Errorf("general after update = %v, want 1.0.0.1", cg)
	}
	if changed["reboot"] != false {
		t.Errorf("reboot = %v, want false", changed["reboot"])
	}

	// Gateway list and order.
	gateways := callToolJSON(t, cs, "ugreen_network_gateway_list")
	if entries := gateways["ipv4"].([]any); len(entries) != 2 {
		t.Fatalf("gateway_list = %v, want two", gateways)
	}
	ordered := callToolJSONArgs(t, cs, "ugreen_network_gateway_set", map[string]any{
		"order": []any{"LAN2"},
	})
	entries := ordered["ipv4"].([]any)
	if len(entries) != 2 || entries[0].(map[string]any)["interface"] != "eth1" {
		t.Errorf("gateway_set = %v, want eth1 first", ordered)
	}

	// IPv6 nominee.
	ipv6 := callToolJSON(t, cs, "ugreen_network_ipv6")
	if ipv6["enabled"] != false {
		t.Errorf("ipv6 = %v, want disabled", ipv6)
	}
}
