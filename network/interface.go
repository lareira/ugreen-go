package network

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/validate"
)

// ListInterfaces fetches the interfaces (GET /v1/network/iface/list). The
// selector is one of the Interfaces* constants; an empty selector means
// InterfacesAll. The NAS returns null results when there are none;
// ListInterfaces returns an empty slice instead.
func ListInterfaces(ctx context.Context, c *client.Client, selector string) ([]Iface, error) {
	if selector == "" {
		selector = InterfacesAll
	}
	var out struct {
		Ifaces []Iface `json:"ifaces"`
	}
	query := url.Values{"interface": {selector}}
	if err := c.Get(ctx, "/v1/network/iface/list", query, &out); err != nil {
		return nil, err
	}
	if out.Ifaces == nil {
		out.Ifaces = []Iface{}
	}
	return out.Ifaces, nil
}

// GetInterface finds one interface by name (e.g. "eth0") or by label
// (e.g. "LAN1", case-insensitive).
func GetInterface(ctx context.Context, c *client.Client, which string) (*Iface, error) {
	if err := requiredField("interface", which); err != nil {
		return nil, err
	}
	list, err := ListInterfaces(ctx, c, InterfacesAll)
	if err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].Interface == which || strings.EqualFold(list[i].Label, which) {
			return &list[i], nil
		}
	}
	return nil, fmt.Errorf("network: interface %q not found", which)
}

// IfaceChange is the set of fields to change on an interface. A nil field
// is left alone, so a caller overlays only what it means to change
// (read-modify-write). DNS is the whole list; the CLI's incremental edits
// build it before calling here.
type IfaceChange struct {
	IPv4Protocol *string
	IPv4Address  *string
	IPv4Netmask  *string
	IPv4Gateway  *string
	IPv4DNS      *[]string
	IPv4Route    *bool

	IPv6Mode    *string // ProtocolDHCP, ProtocolDisable, or ProtocolStatic
	IPv6Address *string
	IPv6Prefix  *int
	IPv6Gateway *string
	IPv6DNS     *[]string
	IPv6Route   *bool

	MTU      *int
	MTUAuto  *bool // true clears the manual MTU (mtu_manual = 0)
	BondMode *string
}

// IsEmpty reports whether the change names no fields.
func (c IfaceChange) IsEmpty() bool {
	return c.IPv4Protocol == nil && c.IPv4Address == nil && c.IPv4Netmask == nil &&
		c.IPv4Gateway == nil && c.IPv4DNS == nil && c.IPv4Route == nil &&
		c.IPv6Mode == nil && c.IPv6Address == nil && c.IPv6Prefix == nil &&
		c.IPv6Gateway == nil && c.IPv6DNS == nil && c.IPv6Route == nil &&
		c.MTU == nil && c.MTUAuto == nil && c.BondMode == nil
}

// ApplyIfaceChange applies a change to a copy of the interface and checks
// the form rules the web UI enforces, without sending anything.
func ApplyIfaceChange(iface Iface, change IfaceChange) (Iface, error) {
	next, err := cloneIface(iface)
	if err != nil {
		return Iface{}, err
	}
	if err := applyIPv4(&next, change); err != nil {
		return Iface{}, err
	}
	if err := applyIPv6(&next, change); err != nil {
		return Iface{}, err
	}
	if err := applyMTU(&next, change); err != nil {
		return Iface{}, err
	}
	if change.BondMode != nil {
		if next.Kind != IfaceBond {
			return Iface{}, fieldError("bond_mode", "is only valid on a bond")
		}
		next.BondMode = *change.BondMode
	}
	return next, nil
}

// UpdateInterface changes an interface read-modify-write: it reads the
// current interface, applies change, and POSTs the body the web UI's form
// for that kind builds (POST /v1/network/iface/set). It returns the
// interface as sent and the addresses UGOS reports afterwards — the
// session may now live at a different address.
func UpdateInterface(ctx context.Context, c *client.Client, which string, change IfaceChange) (*IfaceUpdate, error) {
	if change.IsEmpty() {
		return nil, fieldError("change", "names no fields to change")
	}
	current, err := GetInterface(ctx, c, which)
	if err != nil {
		return nil, err
	}
	return UpdateInterfaceFrom(ctx, c, *current, change)
}

// UpdateInterfaceFrom is UpdateInterface for a caller that already read
// the current interface, so the preview and the sent body come from the
// same read.
func UpdateInterfaceFrom(ctx context.Context, c *client.Client, current Iface, change IfaceChange) (*IfaceUpdate, error) {
	if change.IsEmpty() {
		return nil, fieldError("change", "names no fields to change")
	}
	next, err := ApplyIfaceChange(current, change)
	if err != nil {
		return nil, err
	}
	body, err := IfaceRequestBody(next)
	if err != nil {
		return nil, err
	}
	var out struct {
		Result []NewAddress `json:"result"`
	}
	if err := c.Post(ctx, "/v1/network/iface/set", body, &out); err != nil {
		return nil, err
	}
	if out.Result == nil {
		out.Result = []NewAddress{}
	}
	return &IfaceUpdate{Iface: next, Addresses: out.Result}, nil
}

// IfaceRequestBody builds the POST /v1/network/iface/set body for an
// interface, as the web UI's form for its kind builds it. It is exported
// so --dry-run can preview it.
func IfaceRequestBody(iface Iface) (map[string]any, error) {
	switch iface.Kind {
	case IfaceEthernet:
		mtu := iface.MTU
		if iface.MTUManual != 1 {
			mtu = 0
		}
		return map[string]any{
			"interface": iface.Interface,
			"mtu":       mtu, "mtu_manual": iface.MTUManual,
			"vlan": 0, "status": 0,
			"ipv4": ipv4Minimal(iface.IPv4),
			"ipv6": ipv6Minimal(iface.IPv6),
		}, nil
	case IfaceBond:
		ipv4, err := spreadAddress(iface.IPv4, ipv4Minimal(iface.IPv4))
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"interface": iface.Interface,
			"bond_mode": iface.BondMode,
			"ipv4":      ipv4,
			"ipv6":      ipv6Minimal(iface.IPv6),
		}, nil
	case IfaceWiFi:
		return map[string]any{
			"interface": iface.Interface,
			"ipv4":      ipv4Minimal(iface.IPv4),
			"ipv6":      ipv6Minimal(iface.IPv6),
		}, nil
	case IfaceBridge:
		return bridgeBody(iface)
	case IfaceThunderbolt:
		ipv4, err := spreadAddress(iface.IPv4, map[string]any{
			"protocol": iface.IPv4.Protocol, "ipaddr": iface.IPv4.IPAddr,
			"netmask": iface.IPv4.Netmask,
		})
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"interface": iface.Interface, "status": 0,
			"mtu_manual": iface.MTUManual, "mtu": iface.MTU,
			"ipv4": ipv4,
			"ipv6": map[string]any{
				"protocol": iface.IPv6.Protocol, "ipaddr": ipv6Text(iface.IPv6),
			},
		}, nil
	default:
		return nil, fmt.Errorf("network: the web UI has no form for an interface of type %d", iface.Kind)
	}
}

// bridgeBody sends the whole listed item, with the two address objects
// replaced, as the web UI does.
func bridgeBody(iface Iface) (map[string]any, error) {
	whole, err := objectValue(iface)
	if err != nil {
		return nil, err
	}
	v6 := iface.IPv6
	first := ""
	if len(v6.IP6Addr) > 0 {
		first = v6.IP6Addr[0]
	}
	address, prefix, _ := strings.Cut(first, "/")
	ipv4, err := spreadAddress(iface.IPv4, map[string]any{
		"dns": ensureStrings(iface.IPv4.DNS), "route": iface.IPv4.Route,
	})
	if err != nil {
		return nil, err
	}
	ipv6, err := spreadAddress(v6, map[string]any{
		"ip6addr": address, "prefixValue": prefix, "dns": ensureStrings(v6.DNS),
		"ipaddr": ipv6Text(v6), "route": v6.Route,
	})
	if err != nil {
		return nil, err
	}
	whole["ipv4"] = ipv4
	whole["ipv6"] = ipv6
	return whole, nil
}

func applyIPv4(next *Iface, change IfaceChange) error {
	v4 := &next.IPv4
	if change.IPv4Protocol != nil {
		p := *change.IPv4Protocol
		switch p {
		case ProtocolDHCP, ProtocolStatic:
		case ProtocolIPv4LL:
			if next.Kind != IfaceThunderbolt {
				return fieldError("ipv4.protocol", "ipv4ll is only valid on Thunderbolt")
			}
		default:
			return fieldError("ipv4.protocol", "must be dhcp or static (ipv4ll on Thunderbolt)")
		}
		v4.Protocol = p
	}
	if change.IPv4Address != nil {
		v4.IPAddr = *change.IPv4Address
	}
	if change.IPv4Netmask != nil {
		v4.Netmask = *change.IPv4Netmask
	}
	if change.IPv4Gateway != nil {
		v4.Gateway = *change.IPv4Gateway
	}
	if change.IPv4DNS != nil {
		if err := validateDNS("ipv4.dns", *change.IPv4DNS); err != nil {
			return err
		}
		v4.DNS = append([]string{}, (*change.IPv4DNS)...)
	}
	if change.IPv4Route != nil {
		v4.Route = boolInt(*change.IPv4Route)
	}
	if v4.Protocol != ProtocolStatic {
		return nil
	}
	var fields []validate.FieldError
	add := func(field, msg string) { fields = append(fields, validate.FieldError{Field: field, Msg: msg}) }
	needsGateway := next.Kind != IfaceThunderbolt
	if v4.IPAddr == "" {
		add("ipv4.ipaddr", "is required for a static address")
	}
	if v4.Netmask == "" {
		add("ipv4.netmask", "is required for a static address")
	}
	if needsGateway && v4.Gateway == "" {
		add("ipv4.gateway", "is required for a static address")
	}
	if v4.IPAddr != "" && !isIPv4(v4.IPAddr) {
		add("ipv4.ipaddr", "must be an IPv4 address")
	}
	if v4.Netmask != "" && !isIPv4Netmask(v4.Netmask) {
		add("ipv4.netmask", "must be a contiguous IPv4 netmask")
	}
	if v4.Gateway != "" && !isIPv4(v4.Gateway) {
		add("ipv4.gateway", "must be an IPv4 address")
	}
	if v4.IPAddr != "" && v4.IPAddr == v4.Gateway {
		add("ipv4.gateway", "must differ from the address")
	}
	if len(fields) > 0 {
		return &validate.Error{Fields: fields}
	}
	return nil
}

func applyIPv6(next *Iface, change IfaceChange) error {
	v6 := &next.IPv6
	if change.IPv6Mode != nil {
		switch *change.IPv6Mode {
		case ProtocolDHCP, ProtocolDisable, ProtocolStatic:
			v6.Protocol = *change.IPv6Mode
		default:
			return fieldError("ipv6.mode", "must be dhcp, disable, or static")
		}
	}
	if change.IPv6DNS != nil {
		if err := validateDNS("ipv6.dns", *change.IPv6DNS); err != nil {
			return err
		}
		v6.DNS = append([]string{}, (*change.IPv6DNS)...)
	}
	if change.IPv6Route != nil {
		v6.Route = boolInt(*change.IPv6Route)
	}
	if v6.Protocol != ProtocolStatic {
		if change.IPv6Address != nil || change.IPv6Prefix != nil || change.IPv6Gateway != nil {
			return fieldError("ipv6", "address, prefix, and gateway require a static IPv6 mode")
		}
		return nil
	}
	address := ""
	switch {
	case change.IPv6Address != nil:
		address = *change.IPv6Address
	case len(v6.IP6Addr) > 0:
		address = strings.SplitN(v6.IP6Addr[0], "/", 2)[0]
	}
	// Preserve the prefix embedded in the current address ("addr/prefix");
	// fall back to the Prefix field, then to the /64 the form defaults to.
	prefix := 0
	if len(v6.IP6Addr) > 0 {
		if _, text, ok := strings.Cut(v6.IP6Addr[0], "/"); ok {
			if n, err := strconv.Atoi(text); err == nil {
				prefix = n
			}
		}
	}
	if prefix == 0 {
		prefix = v6.Prefix
	}
	if prefix == 0 {
		prefix = 64
	}
	if change.IPv6Prefix != nil {
		prefix = *change.IPv6Prefix
	}
	gateway := v6.Gateway
	if change.IPv6Gateway != nil {
		gateway = *change.IPv6Gateway
	}
	var fields []validate.FieldError
	add := func(field, msg string) { fields = append(fields, validate.FieldError{Field: field, Msg: msg}) }
	if address == "" {
		add("ipv6.ipaddr", "is required for a static address")
	} else if !isIPv6(address) {
		add("ipv6.ipaddr", "must be an IPv6 address")
	}
	if gateway == "" {
		add("ipv6.gateway", "is required for a static address")
	} else if !isIPv6(gateway) {
		add("ipv6.gateway", "must be an IPv6 address")
	}
	if err := inRange("ipv6.prefix", prefix, 1, 128); err != nil {
		fields = append(fields, err.(*validate.Error).Fields...)
	}
	if len(fields) > 0 {
		return &validate.Error{Fields: fields}
	}
	v6.IP6Addr = []string{fmt.Sprintf("%s/%d", address, prefix)}
	v6.Prefix = prefix
	v6.Gateway = gateway
	return nil
}

func applyMTU(next *Iface, change IfaceChange) error {
	if change.MTUAuto != nil && *change.MTUAuto {
		if change.MTU != nil {
			return fieldError("mtu", "use only one of mtu and mtu_auto")
		}
		if next.Kind != IfaceEthernet && next.Kind != IfaceThunderbolt {
			return fieldError("mtu", "this kind of interface has no MTU setting")
		}
		next.MTUManual = 0
	}
	if change.MTU == nil {
		return nil
	}
	var max int
	switch next.Kind {
	case IfaceEthernet:
		max = 9000
	case IfaceThunderbolt:
		max = 62000
	default:
		return fieldError("mtu", "this kind of interface has no MTU setting")
	}
	if err := inRange("mtu", *change.MTU, 1100, max); err != nil {
		return err
	}
	next.MTU = *change.MTU
	next.MTUManual = 1
	return nil
}

// ipv4Minimal is the IPv4 object the Ethernet/Wi-Fi forms send.
func ipv4Minimal(a Address) map[string]any {
	return map[string]any{
		"protocol": a.Protocol, "ipaddr": a.IPAddr, "netmask": a.Netmask,
		"gateway": a.Gateway, "dns": ensureStrings(a.DNS), "route": a.Route,
	}
}

// ipv6Text is the IPv6 address text the forms send: "addr/prefix" for a
// static address, or "/" for two empty inputs, as the web UI builds it.
func ipv6Text(a Address) string {
	if a.Protocol == ProtocolStatic && len(a.IP6Addr) > 0 {
		return a.IP6Addr[0]
	}
	return "/"
}

func ipv6Minimal(a Address) map[string]any {
	return map[string]any{
		"protocol": a.Protocol, "ipaddr": ipv6Text(a),
		"gateway": a.Gateway, "dns": ensureStrings(a.DNS), "route": a.Route,
	}
}

// spreadAddress serializes the whole address and puts the overrides on
// top.
func spreadAddress(a Address, overrides map[string]any) (map[string]any, error) {
	base, err := objectValue(a)
	if err != nil {
		return nil, err
	}
	for key, value := range overrides {
		base[key] = value
	}
	return base, nil
}

// objectValue serializes v and decodes it back as a JSON object.
func objectValue(v any) (map[string]any, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// cloneIface deep-copies an interface through its JSON form.
func cloneIface(iface Iface) (Iface, error) {
	return clone(iface)
}

func validateDNS(field string, servers []string) error {
	for i, server := range servers {
		if net.ParseIP(server) == nil {
			return &validate.Error{Fields: []validate.FieldError{
				{Field: fmt.Sprintf("%s[%d]", field, i), Msg: "must be an IP address"},
			}}
		}
	}
	return nil
}

func isIPv4(value string) bool {
	ip := net.ParseIP(value)
	return ip != nil && ip.To4() != nil
}

func isIPv6(value string) bool {
	ip := net.ParseIP(value)
	return ip != nil && ip.To4() == nil
}

func isIPv4Netmask(value string) bool {
	ip := net.ParseIP(value)
	if ip == nil || ip.To4() == nil {
		return false
	}
	ones, bits := net.IPMask(ip.To4()).Size()
	return bits == 32 && ones >= 0
}

func ensureStrings(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func requiredField(field, value string) error {
	if strings.TrimSpace(value) != "" {
		return nil
	}
	return fieldError(field, "is required")
}

func fieldError(field, msg string) error {
	return &validate.Error{Fields: []validate.FieldError{{Field: field, Msg: msg}}}
}
