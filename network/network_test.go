package network_test

// Network-domain tests, run against the mock UGOS server — the single test
// seam of the SDK (docs/testing.md). They assert the decoded shapes of the
// control panel's Network endpoints, the read-modify-write interface
// update and its per-kind body, the general/gateway settings, and the
// validation paths.

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/internal/mockugos"
	"github.com/lareira/ugreen-go/network"
	"github.com/lareira/ugreen-go/validate"
)

const (
	testUser     = "agent"
	testPassword = "Gy4nQerN"
)

func loggedInClient(t *testing.T, s *mockugos.Server) *client.Client {
	t.Helper()
	s.SetUser(testUser, testPassword)
	c, err := client.New("", client.WithBaseURL(s.URL()), client.WithInsecureSkipVerify())
	if err != nil {
		t.Fatalf("client.New: %v", err)
	}
	if _, err := c.Login(context.Background(), testUser, testPassword); err != nil {
		t.Fatalf("Login: %v", err)
	}
	return c
}

func ptr[T any](v T) *T { return &v }

func TestListInterfaces(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	ctx := context.Background()

	all, err := network.ListInterfaces(ctx, c, network.InterfacesAll)
	if err != nil {
		t.Fatalf("ListInterfaces: %v", err)
	}
	if len(all) != 4 {
		t.Fatalf("len(all) = %d, want 4", len(all))
	}
	var eth0 *network.Iface
	for i := range all {
		if all[i].Interface == "eth0" {
			eth0 = &all[i]
		}
	}
	if eth0 == nil {
		t.Fatal("eth0 missing from the list")
	}
	if eth0.Label != "LAN1" || eth0.Kind != network.IfaceEthernet || eth0.Connection != 1 {
		t.Errorf("eth0 = %+v, want LAN1 Ethernet connected", eth0)
	}
	if eth0.IPv4.Protocol != network.ProtocolStatic || eth0.IPv4.IPAddr != "192.168.20.20" {
		t.Errorf("eth0 ipv4 = %+v, want the static address", eth0.IPv4)
	}
	if len(eth0.IPv4.DNS) != 2 || eth0.IPv4.DNS[0] != "8.8.8.8" {
		t.Errorf("eth0 dns = %v, want the captured servers", eth0.IPv4.DNS)
	}

	eth, err := network.ListInterfaces(ctx, c, network.InterfacesValidEth)
	if err != nil {
		t.Fatalf("ListInterfaces(valid_eth): %v", err)
	}
	if len(eth) != 2 {
		t.Errorf("len(valid_eth) = %d, want 2 (eth0, eth1)", len(eth))
	}
	if got := s.LastNetworkQuery("iface/list").Get("interface"); got != network.InterfacesValidEth {
		t.Errorf("selector query = %q, want valid_eth", got)
	}
}

func TestGetInterface(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	ctx := context.Background()

	byName, err := network.GetInterface(ctx, c, "eth0")
	if err != nil {
		t.Fatalf("GetInterface(eth0): %v", err)
	}
	if byName.Label != "LAN1" {
		t.Errorf("label = %q, want LAN1", byName.Label)
	}
	byLabel, err := network.GetInterface(ctx, c, "lan1")
	if err != nil {
		t.Fatalf("GetInterface(lan1): %v", err)
	}
	if byLabel.Interface != "eth0" {
		t.Errorf("interface = %q, want eth0 (case-insensitive label)", byLabel.Interface)
	}
	if _, err := network.GetInterface(ctx, c, "nope"); err == nil {
		t.Error("GetInterface(nope): nil error, want not-found")
	}
	if _, err := network.GetInterface(ctx, c, ""); err == nil {
		t.Error("GetInterface(\"\"): nil error, want validation error")
	}
}

func TestUpdateInterfaceEthernetReadModifyWrite(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	ctx := context.Background()

	dns := []string{"9.9.9.9", "149.112.112.112"}
	res, err := network.UpdateInterface(ctx, c, "LAN1", network.IfaceChange{IPv4DNS: &dns})
	if err != nil {
		t.Fatalf("UpdateInterface: %v", err)
	}
	if len(res.Addresses) != 1 || res.Addresses[0].IPAddr != "192.168.20.20" {
		t.Errorf("addresses = %+v, want the unchanged static address", res.Addresses)
	}

	body := s.LastNetworkBody("iface/set")
	var raw map[string]any
	if err := json.Unmarshal([]byte(body), &raw); err != nil {
		t.Fatalf("iface/set body is not JSON: %v (%q)", err, body)
	}
	if raw["interface"] != "eth0" {
		t.Errorf("interface = %v, want eth0", raw["interface"])
	}
	if raw["mtu"] != float64(0) || raw["mtu_manual"] != float64(0) {
		t.Errorf("mtu = %v/%v, want 0/0 (not manual)", raw["mtu"], raw["mtu_manual"])
	}
	ipv4, ok := raw["ipv4"].(map[string]any)
	if !ok {
		t.Fatalf("ipv4 = %T, want object", raw["ipv4"])
	}
	if ipv4["protocol"] != "static" || ipv4["ipaddr"] != "192.168.20.20" || ipv4["netmask"] != "255.255.255.0" {
		t.Errorf("ipv4 = %v, want the current static setup", ipv4)
	}
	if got, ok := ipv4["dns"].([]any); !ok || len(got) != 2 || got[0] != "9.9.9.9" {
		t.Errorf("ipv4 dns = %v, want the overlaid servers", ipv4["dns"])
	}
	ipv6, ok := raw["ipv6"].(map[string]any)
	if !ok || ipv6["ipaddr"] != "/" {
		t.Errorf("ipv6 = %v, want the empty-input form", raw["ipv6"])
	}

	after, err := network.GetInterface(ctx, c, "eth0")
	if err != nil {
		t.Fatalf("GetInterface after update: %v", err)
	}
	if len(after.IPv4.DNS) != 2 || after.IPv4.DNS[0] != "9.9.9.9" {
		t.Errorf("dns after update = %v, want 9.9.9.9", after.IPv4.DNS)
	}
	if after.IPv4.Protocol != network.ProtocolStatic || after.IPv4.Gateway != "192.168.20.1" {
		t.Errorf("ipv4 after update = %+v, want the untouched static fields", after.IPv4)
	}
}

func TestUpdateInterfaceBridgeSendsWholeItem(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	ctx := context.Background()

	dns := []string{"8.8.4.4"}
	if _, err := network.UpdateInterface(ctx, c, "bridge0", network.IfaceChange{IPv4DNS: &dns}); err != nil {
		t.Fatalf("UpdateInterface(bridge0): %v", err)
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(s.LastNetworkBody("iface/set")), &raw); err != nil {
		t.Fatalf("body is not JSON: %v", err)
	}
	if raw["type"] != float64(network.IfaceBridge) {
		t.Errorf("type = %v, want the bridge code", raw["type"])
	}
	slaves, ok := raw["slaves"].([]any)
	if !ok || len(slaves) != 1 {
		t.Errorf("slaves = %v, want one port", raw["slaves"])
	}
	ipv4, ok := raw["ipv4"].(map[string]any)
	if !ok || ipv4["dns"].([]any)[0] != "8.8.4.4" {
		t.Errorf("ipv4 = %v, want the overlaid DNS", raw["ipv4"])
	}
}

func TestUpdateInterfaceStaticIPv6(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	ctx := context.Background()

	mode := network.ProtocolStatic
	addr := "fd00::20"
	prefix := 64
	gateway := "fd00::1"
	res, err := network.UpdateInterface(ctx, c, "eth0", network.IfaceChange{
		IPv6Mode: &mode, IPv6Address: &addr, IPv6Prefix: &prefix, IPv6Gateway: &gateway,
	})
	if err != nil {
		t.Fatalf("UpdateInterface: %v", err)
	}
	if got := res.Iface.IPv6.IP6Addr; len(got) != 1 || got[0] != "fd00::20/64" {
		t.Errorf("ip6addr = %v, want fd00::20/64", got)
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(s.LastNetworkBody("iface/set")), &raw); err != nil {
		t.Fatalf("body is not JSON: %v", err)
	}
	if ipv6 := raw["ipv6"].(map[string]any); ipv6["ipaddr"] != "fd00::20/64" {
		t.Errorf("ipv6 body = %v, want the static address", ipv6)
	}
}

func TestUpdateInterfaceValidation(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	ctx := context.Background()

	cases := []struct {
		name   string
		which  string
		change network.IfaceChange
	}{
		{"static without address", "wlan0", network.IfaceChange{IPv4Protocol: ptr(network.ProtocolStatic)}},
		{"bad netmask", "eth0", network.IfaceChange{IPv4Netmask: ptr("255.0.255.0")}},
		{"bad address", "eth0", network.IfaceChange{IPv4Address: ptr("not-an-ip")}},
		{"bad dns", "eth0", network.IfaceChange{IPv4DNS: &[]string{"nope"}}},
		{"mtu too small", "eth0", network.IfaceChange{MTU: ptr(100)}},
		{"mtu too large", "eth0", network.IfaceChange{MTU: ptr(9001)}},
		{"mtu on wi-fi", "wlan0", network.IfaceChange{MTU: ptr(1500)}},
		{"mtu and auto", "eth0", network.IfaceChange{MTU: ptr(1500), MTUAuto: ptr(true)}},
		{"bond mode on ethernet", "eth0", network.IfaceChange{BondMode: ptr("active-backup")}},
		{"bad ipv4 protocol", "eth0", network.IfaceChange{IPv4Protocol: ptr("carrier-pigeon")}},
		{"ipv4ll on ethernet", "eth0", network.IfaceChange{IPv4Protocol: ptr(network.ProtocolIPv4LL)}},
		{"static ipv6 missing gateway", "eth0", network.IfaceChange{
			IPv6Mode: ptr(network.ProtocolStatic), IPv6Address: ptr("fd00::20"),
		}},
		{"bad ipv6 prefix", "eth0", network.IfaceChange{
			IPv6Mode: ptr(network.ProtocolStatic), IPv6Address: ptr("fd00::20"),
			IPv6Gateway: ptr("fd00::1"), IPv6Prefix: ptr(200),
		}},
		{"empty change", "eth0", network.IfaceChange{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := network.UpdateInterface(ctx, c, tc.which, tc.change); err == nil {
				t.Fatal("nil error, want validation error")
			}
		})
	}
	if got := s.NetworkCountFor("iface/set"); got != 0 {
		t.Errorf("iface/set calls = %d, want 0 (validation before sending)", got)
	}
}

func TestUpdateInterfaceValidationErrorType(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	_, err := network.UpdateInterface(context.Background(), c, "wlan0",
		network.IfaceChange{IPv4Protocol: ptr(network.ProtocolStatic)})
	var ve *validate.Error
	if !errors.As(err, &ve) {
		t.Fatalf("error = %T %v, want *validate.Error", err, err)
	}
}

func TestGeneralReadModifyWrite(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	ctx := context.Background()

	current, err := network.GetGeneral(ctx, c)
	if err != nil {
		t.Fatalf("GetGeneral: %v", err)
	}
	if current.General.DNSMode != 1 || len(current.General.DNS) != 2 {
		t.Errorf("general = %+v, want manual DNS", current.General)
	}

	dns := []string{"1.0.0.1"}
	after, reboot, err := network.UpdateGeneral(ctx, c, network.GeneralChange{DNS: &dns})
	if err != nil {
		t.Fatalf("UpdateGeneral: %v", err)
	}
	if reboot {
		t.Error("reboot = true, want false")
	}
	if after.General.DNSMode != 1 || len(after.General.DNS) != 1 || after.General.DNS[0] != "1.0.0.1" {
		t.Errorf("dns after update = %+v, want 1.0.0.1", after.General)
	}

	var raw map[string]any
	if err := json.Unmarshal([]byte(s.LastNetworkBody("general/set")), &raw); err != nil {
		t.Fatalf("general/set body is not JSON: %v", err)
	}
	general, ok := raw["general"].(map[string]any)
	if !ok {
		t.Fatalf("general = %T, want object", raw["general"])
	}
	if got := general["dns"].([]any); len(got) != 1 || got[0] != "1.0.0.1" {
		t.Errorf("general dns = %v, want the overlaid server", general["dns"])
	}
	if general["dns_mode"] != float64(1) {
		t.Errorf("dns_mode = %v, want 1", general["dns_mode"])
	}
	if _, ok := raw["proxy"]; !ok {
		t.Error("proxy section missing, want it preserved verbatim")
	}
}

func TestGeneralAutoDNS(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	ctx := context.Background()

	after, _, err := network.UpdateGeneral(ctx, c, network.GeneralChange{DNSAuto: ptr(true)})
	if err != nil {
		t.Fatalf("UpdateGeneral: %v", err)
	}
	if after.General.DNSMode != 0 {
		t.Errorf("dns_mode = %d, want 0 (automatic)", after.General.DNSMode)
	}
}

func TestGeneralValidation(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	ctx := context.Background()

	cases := []network.GeneralChange{
		{},
		{DNS: &[]string{}},
		{DNS: &[]string{"1.1.1.1", "8.8.8.8", "9.9.9.9"}},
		{DNS: &[]string{"nope"}},
		{DNS: &[]string{"1.1.1.1"}, DNSAuto: ptr(true)},
	}
	for i, change := range cases {
		if _, _, err := network.UpdateGeneral(ctx, c, change); err == nil {
			t.Errorf("case %d: nil error, want validation error", i)
		}
	}
	if got := s.NetworkCountFor("general/set"); got != 0 {
		t.Errorf("general/set calls = %d, want 0 (validation before sending)", got)
	}
}

func TestGateways(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	ctx := context.Background()

	gateways, err := network.ListGateways(ctx, c)
	if err != nil {
		t.Fatalf("ListGateways: %v", err)
	}
	if len(gateways.IPv4) != 2 || gateways.IPv4[0].Interface != "eth0" {
		t.Fatalf("ipv4 gateways = %+v, want eth0 first", gateways.IPv4)
	}

	reordered, err := network.SetGatewayOrder(ctx, c, false, []string{"LAN2"})
	if err != nil {
		t.Fatalf("SetGatewayOrder: %v", err)
	}
	if len(reordered.IPv4) != 2 || reordered.IPv4[0].Interface != "eth1" || reordered.IPv4[0].Priority != 0 {
		t.Errorf("reordered = %+v, want eth1 first with priority 0", reordered.IPv4)
	}
	if reordered.IPv4[1].Interface != "eth0" || reordered.IPv4[1].Priority != 1 {
		t.Errorf("reordered tail = %+v, want eth0 second", reordered.IPv4[1])
	}
	if _, err := network.SetGatewayOrder(ctx, c, false, []string{"nope"}); err == nil {
		t.Error("SetGatewayOrder(nope): nil error, want validation error")
	}
	if _, err := network.SetGatewayOrder(ctx, c, false, nil); err == nil {
		t.Error("SetGatewayOrder(nil): nil error, want validation error")
	}
}

func TestIPv6Nominee(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	nominee, err := network.GetIPv6Nominee(context.Background(), c)
	if err != nil {
		t.Fatalf("GetIPv6Nominee: %v", err)
	}
	if nominee.Enabled || nominee.Interface != "" {
		t.Errorf("nominee = %+v, want disabled", nominee)
	}
}

func TestServerErrors(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	ctx := context.Background()

	cases := []struct {
		name     string
		endpoint string
		call     func() error
	}{
		{"iface list", "iface/list", func() error { _, err := network.ListInterfaces(ctx, c, network.InterfacesAll); return err }},
		{"iface set", "iface/set", func() error {
			dns := []string{"1.1.1.1"}
			_, err := network.UpdateInterface(ctx, c, "eth0", network.IfaceChange{IPv4DNS: &dns})
			return err
		}},
		{"general get", "general/get", func() error { _, err := network.GetGeneral(ctx, c); return err }},
		{"gateway list", "general/gateway_get", func() error { _, err := network.ListGateways(ctx, c); return err }},
		{"ipv6", "ipv6/nominate", func() error { _, err := network.GetIPv6Nominee(ctx, c); return err }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s.SetNetworkError(tc.endpoint, client.CodeOperationFailed, "boom")
			defer s.SetNetworkError(tc.endpoint, 0, "")
			err := tc.call()
			if err == nil {
				t.Fatal("nil error, want the server error")
			}
			var ugosErr *client.Error
			if !errors.As(err, &ugosErr) || ugosErr.Code != client.CodeOperationFailed {
				t.Fatalf("error = %T %v, want code %d", err, err, client.CodeOperationFailed)
			}
		})
	}
}

func TestUpdateInterfacePreservesIPv6Prefix(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	ctx := context.Background()

	s.SetNetworkInterfaces(map[string]map[string]any{"eth0": {
		"interface": "eth0", "label": "LAN1", "type": 0, "connection": 1,
		"ipv4": map[string]any{
			"protocol": "static", "ipaddr": "192.168.20.20", "netmask": "255.255.255.0",
			"gateway": "192.168.20.1", "dns": []any{"8.8.8.8"}, "route": 1,
		},
		"ipv6": map[string]any{
			"protocol": "static", "ip6addr": []any{"fd00::20/48"},
			"gateway": "fd00::1", "dns": []any{}, "prefix": 0, "route": 0,
		},
		"ieee8021x": map[string]any{"enable": false}, "slaves": []any{},
	}})

	dns := []string{"9.9.9.9"}
	res, err := network.UpdateInterface(ctx, c, "eth0", network.IfaceChange{IPv4DNS: &dns})
	if err != nil {
		t.Fatalf("UpdateInterface: %v", err)
	}
	if got := res.Iface.IPv6.IP6Addr; len(got) != 1 || got[0] != "fd00::20/48" {
		t.Errorf("ip6addr = %v, want the embedded /48 preserved", got)
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(s.LastNetworkBody("iface/set")), &raw); err != nil {
		t.Fatalf("body is not JSON: %v", err)
	}
	if got := raw["ipv6"].(map[string]any)["ipaddr"]; got != "fd00::20/48" {
		t.Errorf("ipv6 ipaddr = %v, want fd00::20/48", got)
	}
}

func TestUpdateInterfaceRejectsStaticIPv6FieldsWithoutStaticMode(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	ctx := context.Background()

	cases := []network.IfaceChange{
		{IPv6Address: ptr("fd00::20")},
		{IPv6Prefix: ptr(64)},
		{IPv6Gateway: ptr("fd00::1")},
	}
	for i, change := range cases {
		if _, err := network.UpdateInterface(ctx, c, "eth0", change); err == nil {
			t.Errorf("case %d: nil error, want static-mode validation error", i)
		}
	}
	if got := s.NetworkCountFor("iface/set"); got != 0 {
		t.Errorf("iface/set calls = %d, want 0", got)
	}
}

func TestUpdateInterfaceMTUAutoUnsupportedKind(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	if _, err := network.UpdateInterface(context.Background(), c, "wlan0", network.IfaceChange{MTUAuto: ptr(true)}); err == nil {
		t.Error("MTUAuto on Wi-Fi: nil error, want validation error")
	}
}

func TestEmptyChangesMakeNoRequest(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	ctx := context.Background()
	before := s.RequestCount()

	if _, err := network.UpdateInterface(ctx, c, "eth0", network.IfaceChange{}); err == nil {
		t.Error("UpdateInterface(empty): nil error, want validation error")
	}
	if _, _, err := network.UpdateGeneral(ctx, c, network.GeneralChange{}); err == nil {
		t.Error("UpdateGeneral(empty): nil error, want validation error")
	}
	if _, err := network.SetGatewayOrder(ctx, c, false, nil); err == nil {
		t.Error("SetGatewayOrder(empty): nil error, want validation error")
	}
	if got := s.RequestCount(); got != before {
		t.Errorf("requests = %d, want %d (validation before any request)", got, before)
	}
}

func TestIfaceRequestBodyPerKind(t *testing.T) {
	bond := network.Iface{
		Interface: "bond0", Kind: network.IfaceBond, BondMode: "active-backup",
		IPv4: network.Address{
			Protocol: network.ProtocolStatic, IPAddr: "10.0.0.2", Netmask: "255.255.255.0",
			Gateway: "10.0.0.1", DNS: []string{"1.1.1.1"}, Route: 1,
			Extra: map[string]json.RawMessage{"vlan": json.RawMessage("5")},
		},
		IPv6: network.Address{Protocol: network.ProtocolDHCP},
	}
	body, err := network.IfaceRequestBody(bond)
	if err != nil {
		t.Fatalf("IfaceRequestBody(bond): %v", err)
	}
	if body["bond_mode"] != "active-backup" {
		t.Errorf("bond_mode = %v, want active-backup", body["bond_mode"])
	}
	bondV4 := body["ipv4"].(map[string]any)
	if bondV4["protocol"] != "static" || bondV4["ipaddr"] != "10.0.0.2" || bondV4["vlan"] != float64(5) {
		t.Errorf("bond ipv4 = %v, want the spread object with the preserved extra", bondV4)
	}

	tb := network.Iface{
		Interface: "thunder0", Kind: network.IfaceThunderbolt, MTU: 9000, MTUManual: 1,
		IPv4: network.Address{Protocol: network.ProtocolIPv4LL, IPAddr: "169.254.1.2", Netmask: "255.255.0.0"},
		IPv6: network.Address{Protocol: network.ProtocolDHCP},
	}
	body, err = network.IfaceRequestBody(tb)
	if err != nil {
		t.Fatalf("IfaceRequestBody(thunderbolt): %v", err)
	}
	if body["status"] != 0 || body["mtu"] != 9000 || body["mtu_manual"] != 1 {
		t.Errorf("thunderbolt = %v, want status/mtu fields", body)
	}
	if body["ipv4"].(map[string]any)["protocol"] != network.ProtocolIPv4LL {
		t.Errorf("thunderbolt ipv4 = %v, want ipv4ll", body["ipv4"])
	}
	if body["ipv6"].(map[string]any)["ipaddr"] != "/" {
		t.Errorf("thunderbolt ipv6 = %v, want the empty form", body["ipv6"])
	}

	wifi := network.Iface{
		Interface: "wlan0", Kind: network.IfaceWiFi,
		IPv4: network.Address{Protocol: network.ProtocolDHCP},
		IPv6: network.Address{Protocol: network.ProtocolDHCP},
	}
	body, err = network.IfaceRequestBody(wifi)
	if err != nil {
		t.Fatalf("IfaceRequestBody(wifi): %v", err)
	}
	if _, ok := body["mtu"]; ok {
		t.Errorf("wifi body = %v, want no MTU", body)
	}
}

func TestSetGatewayOrderMatchesInterfaceCaseInsensitively(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	reordered, err := network.SetGatewayOrder(context.Background(), c, false, []string{"ETH1"})
	if err != nil {
		t.Fatalf("SetGatewayOrder: %v", err)
	}
	if reordered.IPv4[0].Interface != "eth1" {
		t.Errorf("first gateway = %q, want eth1", reordered.IPv4[0].Interface)
	}
}
