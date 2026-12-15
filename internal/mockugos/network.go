package mockugos

// Network endpoints of the mock: the control panel's Network section —
// interfaces, DNS/gateway/proxy settings, default gateways, and the IPv6
// nominee. The wire shapes follow the web UI's bundle (see
// docs/domains/network.md): lists answer {ifaces}, the general settings
// answer {general, proxy}, and mutations echo the addresses they left
// behind as {result: [{ipaddr}]}.

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
)

// networkErr is one network endpoint's failure knob.
type networkErr struct {
	code int
	msg  string
}

// networkAddress builds one interface address object.
func networkAddress(protocol, ipaddr, netmask, gateway string, dns []string, route int) map[string]any {
	return map[string]any{
		"protocol": protocol, "ipaddr": ipaddr, "netmask": netmask,
		"mask": "", "gateway": gateway, "default_route": "",
		"dns": dns, "ip6addr": []string{}, "status": 0, "route": route,
		"prefix": 0,
	}
}

// networkIface builds one interface entry.
func networkIface(name, label string, kind, connection int, mac string, ipv4, ipv6 map[string]any, slaves []map[string]any) map[string]any {
	return map[string]any{
		"interface": name, "label": label, "type": kind,
		"connection": connection, "mac": mac, "mtu": 1500, "mtu_manual": 0,
		"speed": 1000, "duplex": "full", "bond_mode": "unknown",
		"ipv4": ipv4, "ipv6": ipv6,
		"ieee8021x": map[string]any{"enable": false},
		"slaves":    slaves,
	}
}

// defaultNetworkInterfaces returns the mock's initial interfaces: a static
// Ethernet port (the connected one), a DHCP Ethernet port, a software
// bridge over it, and a Wi-Fi adapter.
func defaultNetworkInterfaces() map[string]map[string]any {
	eth0 := networkIface("eth0", "LAN1", 0, 1, "AA:BB:CC:DD:EE:01",
		networkAddress("static", "192.168.20.20", "255.255.255.0", "192.168.20.1",
			[]string{"8.8.8.8", "1.1.1.1"}, 1),
		networkAddress("dhcp", "", "", "", nil, 0), nil)
	eth1 := networkIface("eth1", "LAN2", 0, 0, "AA:BB:CC:DD:EE:02",
		networkAddress("dhcp", "192.168.20.21", "255.255.255.0", "192.168.20.1",
			nil, 0),
		networkAddress("dhcp", "", "", "", nil, 0), nil)
	bridge := networkIface("bridge0", "VBR-LAN1", 5, 1, "AA:BB:CC:DD:EE:03",
		networkAddress("dhcp", "192.168.20.30", "255.255.255.0", "192.168.20.1",
			nil, 0),
		networkAddress("dhcp", "", "", "", nil, 0),
		[]map[string]any{{"interface": "eth1", "label": "LAN2", "connection": 0, "speed": 1000, "duplex": "full"}})
	wlan := networkIface("wlan0", "Wi-Fi", 2, 0, "AA:BB:CC:DD:EE:04",
		networkAddress("dhcp", "", "", "", nil, 0),
		networkAddress("dhcp", "", "", "", nil, 0), nil)
	return map[string]map[string]any{
		"eth0": eth0, "eth1": eth1, "bridge0": bridge, "wlan0": wlan,
	}
}

// defaultNetworkSettings returns the mock's initial general and proxy
// settings.
func defaultNetworkSettings() map[string]any {
	return map[string]any{
		"general": map[string]any{
			"dns": []string{"8.8.8.8", "1.1.1.1"}, "dns_mode": 1,
			"ipv4_gateway":      map[string]any{"ipaddr": "192.168.20.1", "interface": "eth0", "label": "LAN1"},
			"ipv6_gateway":      map[string]any{"ipaddr": "", "interface": "", "label": ""},
			"multiple_gateways": 0, "prior_ipv4": 1, "clash_check": 1,
		},
		"proxy": map[string]any{
			"enable": 0, "httpx_proxy": 0, "local_proxy": 0,
			"auth": map[string]any{"enable": 0, "username": "", "password": ""},
			"list": []map[string]any{},
		},
	}
}

// defaultNetworkGateways returns the mock's initial default gateways:
// LAN1 first, then LAN2.
func defaultNetworkGateways() map[string]any {
	return map[string]any{
		"ipv4": []map[string]any{
			{"gateway": "192.168.20.1", "interface": "eth0", "label": "LAN1", "priority": 0},
			{"gateway": "192.168.20.2", "interface": "eth1", "label": "LAN2", "priority": 1},
		},
		"ipv6": []map[string]any{},
	}
}

// defaultNetworkIPv6 returns the mock's initial IPv6 nominee.
func defaultNetworkIPv6() map[string]any {
	return map[string]any{"enabled": false, "interface": ""}
}

// NetworkInterfaceCount returns how many interfaces the mock holds.
func (s *Server) NetworkInterfaceCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.networkIfaces)
}

// NetworkCountFor returns how many times a network endpoint was requested.
func (s *Server) NetworkCountFor(endpoint string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.networkCounts[endpoint]
}

// LastNetworkBody returns the last request body served for a network
// endpoint.
func (s *Server) LastNetworkBody(endpoint string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.networkLastBody[endpoint]
}

// LastNetworkQuery returns the last query parameters served for a network
// endpoint.
func (s *Server) LastNetworkQuery(endpoint string) url.Values {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.networkLastQuery[endpoint].Clone()
}

// SetNetworkError makes a network endpoint fail with the given UGOS error
// code and message. Pass code 0 to restore success.
func (s *Server) SetNetworkError(endpoint string, code int, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.networkErrors[endpoint] = networkErr{code: code, msg: msg}
}

// SetNetworkSettings overrides the general settings data.
func (s *Server) SetNetworkSettings(settings map[string]any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.networkSettings = settings
}

// SetNetworkGateways overrides the default-gateway data.
func (s *Server) SetNetworkGateways(gateways map[string]any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.networkGateways = gateways
}

// SetNetworkInterfaces overrides the interface data.
func (s *Server) SetNetworkInterfaces(ifaces map[string]map[string]any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.networkIfaces = ifaces
}

// networkEndpoint records one network endpoint request and returns its
// failure knob.
func (s *Server) networkEndpoint(endpoint, body string, query url.Values) (int, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.networkCounts[endpoint]++
	s.networkLastBody[endpoint] = body
	s.networkLastQuery[endpoint] = query
	e := s.networkErrors[endpoint]
	return e.code, e.msg
}

// handleNetworkIfaceList serves GET /v1/network/iface/list.
func (s *Server) handleNetworkIfaceList(w http.ResponseWriter, r *http.Request) {
	code, msg := s.networkEndpoint("iface/list", "", r.URL.Query())
	if s.failIfSet(w, code, msg) {
		return
	}
	selector := r.URL.Query().Get("interface")
	s.mu.Lock()
	list := make([]map[string]any, 0, len(s.networkIfaces))
	for _, iface := range s.networkIfaces {
		if matchesInterfaceSelector(iface, selector) {
			list = append(list, iface)
		}
	}
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", map[string]any{"ifaces": list}, s.elapsed())
}

// matchesInterfaceSelector reports whether iface belongs to the selector
// the web UI asked for. The empty selector and "all" return everything.
func matchesInterfaceSelector(iface map[string]any, selector string) bool {
	switch selector {
	case "", "all", "valid", "fw":
		return true
	case "valid_eth":
		return numericID(iface["type"]) == 0
	case "valid_physics":
		switch numericID(iface["type"]) {
		case 0, 2, 11:
			return true
		}
		return false
	default:
		return true
	}
}

// handleNetworkIfaceSet serves POST /v1/network/iface/set.
func (s *Server) handleNetworkIfaceSet(w http.ResponseWriter, r *http.Request) {
	body, ok := s.networkBody(r)
	if !ok {
		s.Error(w, 1005, "Parameter error!")
		return
	}
	code, msg := s.networkEndpoint("iface/set", string(body), r.URL.Query())
	if s.failIfSet(w, code, msg) {
		return
	}
	var req map[string]any
	if err := json.Unmarshal(body, &req); err != nil {
		s.Error(w, 1005, "Parameter error!")
		return
	}
	name, _ := req["interface"].(string)
	s.mu.Lock()
	iface, ok := s.networkIfaces[name]
	if !ok {
		s.mu.Unlock()
		s.Error(w, 404, "interface not found")
		return
	}
	for _, key := range []string{"ipv4", "ipv6", "mtu_manual", "bond_mode"} {
		if value, present := req[key]; present {
			iface[key] = value
		}
	}
	// The web UI sends mtu 0 when the MTU is automatic; keep the actual
	// value the NAS reported unless the change makes the MTU manual.
	if mtuManual := numericID(req["mtu_manual"]); mtuManual != 0 {
		if value, present := req["mtu"]; present {
			iface["mtu"] = value
		}
	}
	ipaddr := ""
	if v4, ok := iface["ipv4"].(map[string]any); ok {
		ipaddr, _ = v4["ipaddr"].(string)
	}
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", map[string]any{
		"result": []map[string]any{{"ipaddr": ipaddr}},
	}, s.elapsed())
}

// handleNetworkGeneral serves GET/POST /v1/network/general/{get,set}.
func (s *Server) handleNetworkGeneral(w http.ResponseWriter, r *http.Request, set bool) {
	endpoint := "general/get"
	if set {
		endpoint = "general/set"
	}
	body := ""
	if set {
		raw, ok := s.networkBody(r)
		if !ok {
			s.Error(w, 1005, "Parameter error!")
			return
		}
		body = string(raw)
	}
	code, msg := s.networkEndpoint(endpoint, body, r.URL.Query())
	if s.failIfSet(w, code, msg) {
		return
	}
	if set {
		var req map[string]any
		if err := json.Unmarshal([]byte(body), &req); err != nil {
			s.Error(w, 1005, "Parameter error!")
			return
		}
		s.mu.Lock()
		s.networkSettings = req
		s.mu.Unlock()
		writeEnvelope(w, 200, "success", map[string]any{"reboot": false}, s.elapsed())
		return
	}
	s.mu.Lock()
	settings := s.networkSettings
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", settings, s.elapsed())
}

// handleNetworkGateways serves GET/POST
// /v1/network/general/gateway_{get,set}.
func (s *Server) handleNetworkGateways(w http.ResponseWriter, r *http.Request, set bool) {
	endpoint := "general/gateway_get"
	if set {
		endpoint = "general/gateway_set"
	}
	body := ""
	if set {
		raw, ok := s.networkBody(r)
		if !ok {
			s.Error(w, 1005, "Parameter error!")
			return
		}
		body = string(raw)
	}
	code, msg := s.networkEndpoint(endpoint, body, r.URL.Query())
	if s.failIfSet(w, code, msg) {
		return
	}
	if set {
		var req map[string]any
		if err := json.Unmarshal([]byte(body), &req); err != nil {
			s.Error(w, 1005, "Parameter error!")
			return
		}
		s.mu.Lock()
		s.networkGateways = req
		s.mu.Unlock()
		writeEnvelope(w, 200, "success", map[string]any{}, s.elapsed())
		return
	}
	s.mu.Lock()
	gateways := s.networkGateways
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", gateways, s.elapsed())
}

// handleNetworkIPv6 serves GET /v1/network/ipv6/nominate.
func (s *Server) handleNetworkIPv6(w http.ResponseWriter, r *http.Request) {
	code, msg := s.networkEndpoint("ipv6/nominate", "", r.URL.Query())
	if s.failIfSet(w, code, msg) {
		return
	}
	s.mu.Lock()
	nominee := s.networkIPv6
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", nominee, s.elapsed())
}

// networkBody reads a request body.
func (s *Server) networkBody(r *http.Request) ([]byte, bool) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, false
	}
	return body, true
}
