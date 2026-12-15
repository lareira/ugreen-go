package network

import (
	"encoding/json"
	"strconv"

	"github.com/lareira/ugreen-go/validate"
)

// IfaceKind is an interface type code reported by
// GET /v1/network/iface/list.
type IfaceKind int

// Interface type codes.
const (
	IfaceEthernet      IfaceKind = 0
	IfaceBond          IfaceKind = 1
	IfaceWiFi          IfaceKind = 2
	IfacePPPoE         IfaceKind = 3
	IfaceVPN           IfaceKind = 4
	IfaceBridge        IfaceKind = 5
	IfaceVirtualBridge IfaceKind = 6
	IfaceThunderbolt   IfaceKind = 11
)

// String names the interface type as the web UI does.
func (k IfaceKind) String() string {
	switch k {
	case IfaceEthernet:
		return "ethernet"
	case IfaceBond:
		return "bond"
	case IfaceWiFi:
		return "wifi"
	case IfacePPPoE:
		return "pppoe"
	case IfaceVPN:
		return "vpn"
	case IfaceBridge:
		return "bridge"
	case IfaceVirtualBridge:
		return "virtual-bridge"
	case IfaceThunderbolt:
		return "thunderbolt"
	default:
		return "type-" + strconv.Itoa(int(k))
	}
}

// Selectors of GET /v1/network/iface/list. The bare selector "all" (and
// the empty string) returns every interface.
const (
	InterfacesAll          = "all"
	InterfacesValidEth     = "valid_eth"
	InterfacesValidPhysics = "valid_physics"
	InterfacesValid        = "valid"
	InterfacesFirewall     = "fw"
)

// IPv4 and IPv6 protocols used by the interface forms.
const (
	ProtocolDHCP    = "dhcp"
	ProtocolStatic  = "static"
	ProtocolIPv4LL  = "ipv4ll"
	ProtocolDisable = "disable"
)

// Address is the IPv4 or IPv6 setup of an interface. The web UI sends
// whole object back on a change, so unknown fields are preserved in Extra
// and re-emitted.
type Address struct {
	Protocol     string   `json:"protocol"`
	IPAddr       string   `json:"ipaddr"`
	Netmask      string   `json:"netmask"`
	Mask         string   `json:"mask"`
	Gateway      string   `json:"gateway"`
	DefaultRoute string   `json:"default_route"`
	DNS          []string `json:"dns"`
	IP6Addr      []string `json:"ip6addr"`
	Status       int      `json:"status"`
	Route        int      `json:"route"`
	Prefix       int      `json:"prefix"`

	Extra map[string]json.RawMessage `json:"-"`
}

func (a *Address) UnmarshalJSON(b []byte) error {
	type plain Address
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	*a = Address(p)
	if a.DNS == nil {
		a.DNS = []string{}
	}
	if a.IP6Addr == nil {
		a.IP6Addr = []string{}
	}
	a.Extra = extraFields(b, addressFields)
	return nil
}

func (a Address) MarshalJSON() ([]byte, error) {
	type plain Address
	return marshalWithExtra(plain(a), a.Extra)
}

// Slave is a port that belongs to a bond or a bridge.
type Slave struct {
	Interface  string `json:"interface"`
	Label      string `json:"label"`
	Connection int    `json:"connection"`
	Speed      int    `json:"speed"`
	Duplex     string `json:"duplex"`
}

// Ieee8021x is the 802.1X switch of an interface.
type Ieee8021x struct {
	Enable bool `json:"enable"`
}

// Iface is one network interface, the shape of GET
// /v1/network/iface/list. Kind is the interface type code (IfaceEthernet,
// IfaceBond, …). Unknown fields are preserved in Extra so a bridge update
// can send the whole item back as the web UI does.
type Iface struct {
	Interface  string    `json:"interface"`
	Label      string    `json:"label"`
	MAC        string    `json:"mac"`
	MTU        int       `json:"mtu"`
	MTUManual  int       `json:"mtu_manual"`
	Speed      int       `json:"speed"`
	Duplex     string    `json:"duplex"`
	Connection int       `json:"connection"`
	Kind       IfaceKind `json:"type"`
	BondMode   string    `json:"bond_mode"`
	IPv4       Address   `json:"ipv4"`
	IPv6       Address   `json:"ipv6"`
	IEEE8021x  Ieee8021x `json:"ieee8021x"`
	Slaves     []Slave   `json:"slaves"`

	Extra map[string]json.RawMessage `json:"-"`
}

func (i *Iface) UnmarshalJSON(b []byte) error {
	type plain Iface
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	*i = Iface(p)
	if i.Slaves == nil {
		i.Slaves = []Slave{}
	}
	i.Extra = extraFields(b, ifaceFields)
	return nil
}

func (i Iface) MarshalJSON() ([]byte, error) {
	type plain Iface
	return marshalWithExtra(plain(i), i.Extra)
}

// NewAddress is one address UGOS reports after a change that moved an
// interface. It is empty when the interface has no address now.
type NewAddress struct {
	IPAddr string `json:"ipaddr"`
}

// IfaceUpdate is the outcome of UpdateInterface: the interface as it was
// sent, and the addresses UGOS reports afterwards.
type IfaceUpdate struct {
	Iface     Iface        `json:"iface"`
	Addresses []NewAddress `json:"addresses"`
}

// Gateway is the default gateway of the general settings.
type Gateway struct {
	IPAddr    string `json:"ipaddr"`
	Interface string `json:"interface"`
	Label     string `json:"label"`
}

// GatewayEntry is one entry of the default-gateway list. Priority 0 is
// the default gateway; unknown fields are preserved on a reorder.
type GatewayEntry struct {
	Gateway   string `json:"gateway"`
	Interface string `json:"interface"`
	Label     string `json:"label"`
	Priority  int    `json:"priority"`

	Extra map[string]json.RawMessage `json:"-"`
}

func (g *GatewayEntry) UnmarshalJSON(b []byte) error {
	type plain GatewayEntry
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	*g = GatewayEntry(p)
	g.Extra = extraFields(b, gatewayEntryFields)
	return nil
}

func (g GatewayEntry) MarshalJSON() ([]byte, error) {
	type plain GatewayEntry
	return marshalWithExtra(plain(g), g.Extra)
}

// Gateways is the default-gateway list, the shape of
// GET /v1/network/general/gateway_get.
type Gateways struct {
	IPv4 []GatewayEntry `json:"ipv4"`
	IPv6 []GatewayEntry `json:"ipv6"`
}

// GeneralNet is the DNS and gateway section of the general settings.
// Unknown fields are preserved on an update.
type GeneralNet struct {
	DNS              []string `json:"dns"`
	DNSMode          int      `json:"dns_mode"`
	IPv4Gateway      Gateway  `json:"ipv4_gateway"`
	IPv6Gateway      Gateway  `json:"ipv6_gateway"`
	MultipleGateways int      `json:"multiple_gateways"`
	PriorIPv4        int      `json:"prior_ipv4"`
	ClashCheck       int      `json:"clash_check"`

	Extra map[string]json.RawMessage `json:"-"`
}

func (g *GeneralNet) UnmarshalJSON(b []byte) error {
	type plain GeneralNet
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	*g = GeneralNet(p)
	if g.DNS == nil {
		g.DNS = []string{}
	}
	g.Extra = extraFields(b, generalFields)
	return nil
}

func (g GeneralNet) MarshalJSON() ([]byte, error) {
	type plain GeneralNet
	return marshalWithExtra(plain(g), g.Extra)
}

// NetSettings is the whole general settings object, the data of
// GET /v1/network/general/get. The proxy section is kept verbatim in
// Extra: general/set takes the whole object back, and this package does
// not model or expose the proxy (its password is stored in the clear).
type NetSettings struct {
	General GeneralNet `json:"general"`

	Extra map[string]json.RawMessage `json:"-"`
}

func (s *NetSettings) UnmarshalJSON(b []byte) error {
	type plain NetSettings
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	*s = NetSettings(p)
	s.Extra = extraFields(b, netSettingsFields)
	return nil
}

func (s NetSettings) MarshalJSON() ([]byte, error) {
	type plain NetSettings
	return marshalWithExtra(plain(s), s.Extra)
}

// IPv6Nominee is the interface that carries IPv6, the data of
// GET /v1/network/ipv6/nominate.
type IPv6Nominee struct {
	Enabled   bool   `json:"enabled"`
	Interface string `json:"interface"`
}

// field sets for the extra-field preservation helpers.
var (
	addressFields = fieldSet(
		"protocol", "ipaddr", "netmask", "mask", "gateway", "default_route",
		"dns", "ip6addr", "status", "route", "prefix",
	)
	ifaceFields = fieldSet(
		"interface", "label", "mac", "mtu", "mtu_manual", "speed", "duplex",
		"connection", "type", "bond_mode", "ipv4", "ipv6", "ieee8021x", "slaves",
	)
	gatewayEntryFields = fieldSet("gateway", "interface", "label", "priority")
	generalFields      = fieldSet(
		"dns", "dns_mode", "ipv4_gateway", "ipv6_gateway",
		"multiple_gateways", "prior_ipv4", "clash_check",
	)
	netSettingsFields = fieldSet("general")
)

func fieldSet(names ...string) map[string]struct{} {
	set := make(map[string]struct{}, len(names))
	for _, name := range names {
		set[name] = struct{}{}
	}
	return set
}

// extraFields returns the keys of b that are not in known, or nil when
// there are none.
func extraFields(b []byte, known map[string]struct{}) map[string]json.RawMessage {
	var all map[string]json.RawMessage
	if err := json.Unmarshal(b, &all); err != nil {
		return nil
	}
	for key := range all {
		if _, ok := known[key]; ok {
			delete(all, key)
		}
	}
	if len(all) == 0 {
		return nil
	}
	return all
}

// marshalWithExtra marshals v and adds the preserved fields that v does
// not already carry.
func marshalWithExtra(v any, extra map[string]json.RawMessage) ([]byte, error) {
	b, err := json.Marshal(v)
	if err != nil || len(extra) == 0 {
		return b, err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(b, &fields); err != nil {
		return nil, err
	}
	for key, raw := range extra {
		if _, ok := fields[key]; !ok {
			fields[key] = raw
		}
	}
	return json.Marshal(fields)
}

// inRange returns the typed validation error for a value outside [min,max].
func inRange(field string, value, min, max int) error {
	if value >= min && value <= max {
		return nil
	}
	return &validate.Error{Fields: []validate.FieldError{
		{Field: field, Msg: "must be between " + strconv.Itoa(min) + " and " + strconv.Itoa(max)},
	}}
}
