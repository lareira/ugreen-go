package main

// CLI network-command tests (issue #20), run against the mock UGOS server
// — the single test seam of the SDK (docs/testing.md). They drive the CLI
// through run() and assert exit codes, stdout, --dry-run previews, and the
// read-modify-write interface/general updates with incremental list edits.

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/lareira/ugreen-go/internal/mockugos"
)

// networkArgs point the CLI at the mock after a cached session exists.
func networkArgs(s *mockugos.Server) []string {
	return []string{"--host", s.URL(), "--insecure"}
}

func TestNetworkInterfaceList(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"network", "interface", "list"}, networkArgs(s)...)...)
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %q", code, stderr)
	}
	for _, want := range []string{"eth0", "LAN1", "ethernet", "192.168.20.20"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout missing %q:\n%s", want, stdout)
		}
	}
}

func TestNetworkInterfaceListJSON(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"-o", "json", "network", "interface", "list"}, networkArgs(s)...)...)
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %q", code, stderr)
	}
	var got struct {
		Interfaces []struct {
			Interface string `json:"interface"`
			Label     string `json:"label"`
			Type      int    `json:"type"`
		} `json:"interfaces"`
	}
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("stdout is not JSON: %v (%q)", err, stdout)
	}
	if len(got.Interfaces) != 4 {
		t.Fatalf("interfaces = %d, want 4", len(got.Interfaces))
	}
	if got.Interfaces[0].Interface != "bridge0" || got.Interfaces[0].Type != 5 {
		t.Errorf("first interface = %+v, want the sorted bridge0", got.Interfaces[0])
	}
}

func TestNetworkInterfaceListSelector(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"network", "interface", "list", "--selector", "valid_eth",
	}, networkArgs(s)...)...)
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %q", code, stderr)
	}
	if strings.Contains(stdout, "bridge0") || !strings.Contains(stdout, "eth1") {
		t.Errorf("stdout = %q, want only the Ethernet ports", stdout)
	}
	if got := s.LastNetworkQuery("iface/list").Get("interface"); got != "valid_eth" {
		t.Errorf("selector = %q, want valid_eth", got)
	}
}

func TestNetworkInterfaceGet(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"network", "interface", "get", "LAN1"}, networkArgs(s)...)...)
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %q", code, stderr)
	}
	for _, want := range []string{"eth0 (LAN1)", "ethernet, up", "192.168.20.20/255.255.255.0"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout missing %q:\n%s", want, stdout)
		}
	}
}

func TestNetworkInterfaceUpdateDryRun(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"--dry-run", "network", "interface", "update", "eth0", "--add-ipv4-dns", "9.9.9.9",
	}, networkArgs(s)...)...)
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "POST /v1/network/iface/set") || !strings.Contains(stdout, `"9.9.9.9"`) {
		t.Errorf("preview = %q, want the iface/set body", stdout)
	}
	if !strings.Contains(stdout, `"8.8.8.8"`) {
		t.Errorf("preview = %q, want the existing DNS kept", stdout)
	}
	if got := s.NetworkCountFor("iface/set"); got != 0 {
		t.Errorf("iface/set calls = %d, want 0 (dry run)", got)
	}
}

func TestNetworkInterfaceUpdate(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"network", "interface", "update", "eth0",
		"--rm-ipv4-dns", "8.8.8.8", "--add-ipv4-dns", "9.9.9.9",
	}, networkArgs(s)...)...)
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "updated interface eth0") {
		t.Errorf("stdout = %q, want the updated message", stdout)
	}
	if got := s.NetworkCountFor("iface/set"); got != 1 {
		t.Errorf("iface/set calls = %d, want 1", got)
	}

	stdout, stderr, code = runCLI(t, dir, append([]string{"network", "interface", "get", "eth0"}, networkArgs(s)...)...)
	if code != 0 {
		t.Fatalf("get exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "1.1.1.1,9.9.9.9") {
		t.Errorf("stdout = %q, want the edited DNS list", stdout)
	}
	if strings.Contains(stdout, "8.8.8.8") {
		t.Errorf("stdout = %q, want 8.8.8.8 removed", stdout)
	}
}

func TestNetworkInterfaceUpdateValidation(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	_, stderr, code := runCLI(t, dir, append([]string{
		"network", "interface", "update", "wlan0", "--ipv4-protocol", "static",
	}, networkArgs(s)...)...)
	if code == 0 {
		t.Fatal("exit code = 0, want a validation failure")
	}
	if !strings.Contains(stderr, "ipv4") {
		t.Errorf("stderr = %q, want the validation error", stderr)
	}
	if got := s.NetworkCountFor("iface/set"); got != 0 {
		t.Errorf("iface/set calls = %d, want 0 (validation before sending)", got)
	}
}

func TestNetworkGeneral(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"network", "general", "get"}, networkArgs(s)...)...)
	if code != 0 {
		t.Fatalf("get exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "dns (manual): 8.8.8.8,1.1.1.1") {
		t.Errorf("stdout = %q, want the DNS servers", stdout)
	}

	stdout, stderr, code = runCLI(t, dir, append([]string{
		"network", "general", "update", "--rm-dns", "8.8.8.8", "--add-dns", "1.0.0.1",
	}, networkArgs(s)...)...)
	if code != 0 {
		t.Fatalf("update exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "1.1.1.1,1.0.0.1") {
		t.Errorf("stdout = %q, want the edited DNS list", stdout)
	}
	if got := s.NetworkCountFor("general/set"); got != 1 {
		t.Errorf("general/set calls = %d, want 1", got)
	}
}

func TestNetworkGeneralUpdateDryRun(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"--dry-run", "network", "general", "update", "--dns-auto",
	}, networkArgs(s)...)...)
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "POST /v1/network/general/set") || !strings.Contains(stdout, `"proxy"`) {
		t.Errorf("preview = %q, want the whole settings object", stdout)
	}
	if got := s.NetworkCountFor("general/set"); got != 0 {
		t.Errorf("general/set calls = %d, want 0 (dry run)", got)
	}
}

func TestNetworkGatewayListAndOrder(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"network", "gateway", "list"}, networkArgs(s)...)...)
	if code != 0 {
		t.Fatalf("list exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "LAN1") || !strings.Contains(stdout, "LAN2") {
		t.Errorf("stdout = %q, want both gateways", stdout)
	}

	stdout, stderr, code = runCLI(t, dir, append([]string{
		"network", "gateway", "order", "--iface", "LAN2",
	}, networkArgs(s)...)...)
	if code != 0 {
		t.Fatalf("order exit code = %d, stderr = %q", code, stderr)
	}
	if i, j := strings.Index(stdout, "LAN2"), strings.Index(stdout, "LAN1"); i < 0 || j < 0 || i > j {
		t.Errorf("stdout = %q, want LAN2 before LAN1", stdout)
	}
	if got := s.NetworkCountFor("general/gateway_set"); got != 1 {
		t.Errorf("gateway_set calls = %d, want 1", got)
	}
}

func TestNetworkIPv6(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"network", "ipv6"}, networkArgs(s)...)...)
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "IPv6: off") {
		t.Errorf("stdout = %q, want IPv6: off", stdout)
	}
}

func TestNetworkGeneralUpdateDryRunRedactsProxyPassword(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)
	s.SetNetworkSettings(map[string]any{
		"general": map[string]any{
			"dns": []string{"8.8.8.8", "1.1.1.1"}, "dns_mode": 1,
			"ipv4_gateway":      map[string]any{"ipaddr": "192.168.20.1", "interface": "eth0", "label": "LAN1"},
			"ipv6_gateway":      map[string]any{"ipaddr": "", "interface": "", "label": ""},
			"multiple_gateways": 0, "prior_ipv4": 1, "clash_check": 1,
		},
		"proxy": map[string]any{
			"enable": 1, "httpx_proxy": 0, "local_proxy": 0,
			"auth": map[string]any{"enable": 1, "username": "proxyuser", "password": "supersecret123"},
			"list": []map[string]any{{"host": "10.0.0.9", "port": 3128, "protocol": "all"}},
		},
	})

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"--dry-run", "network", "general", "update", "--dns-auto",
	}, networkArgs(s)...)...)
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %q", code, stderr)
	}
	if strings.Contains(stdout, "supersecret123") {
		t.Errorf("preview leaked the proxy password:\n%s", stdout)
	}
	if !strings.Contains(stdout, `"password": "<redacted>"`) {
		t.Errorf("preview = %q, want the redacted password", stdout)
	}
}

func TestNetworkUpdateDryRunRejectsEmptyChange(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	if _, stderr, code := runCLI(t, dir, append([]string{
		"--dry-run", "network", "interface", "update", "eth0",
	}, networkArgs(s)...)...); code == 0 {
		t.Error("interface update with no flags: exit code 0, want an error")
	} else if !strings.Contains(stderr, "no interface fields") {
		t.Errorf("stderr = %q, want the empty-change error", stderr)
	}

	if _, stderr, code := runCLI(t, dir, append([]string{
		"--dry-run", "network", "general", "update",
	}, networkArgs(s)...)...); code == 0 {
		t.Error("general update with no flags: exit code 0, want an error")
	} else if !strings.Contains(stderr, "no general settings") {
		t.Errorf("stderr = %q, want the empty-change error", stderr)
	}
}
