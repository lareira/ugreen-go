package network

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/lareira/ugreen-go/client"
)

// GetGeneral fetches the general settings (GET /v1/network/general/get):
// DNS, gateway preference, and the proxy section, which is preserved
// verbatim in NetSettings.Extra.
func GetGeneral(ctx context.Context, c *client.Client) (*NetSettings, error) {
	var out NetSettings
	if err := c.Get(ctx, "/v1/network/general/get", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// GeneralChange is the set of general settings to change. A nil field is
// left alone.
type GeneralChange struct {
	DNS              *[]string // manual DNS servers, one or two
	DNSAuto          *bool     // true takes the servers DHCP hands out
	MultipleGateways *bool
	PriorIPv4        *bool
	ClashCheck       *bool
}

// IsEmpty reports whether the change names no settings.
func (c GeneralChange) IsEmpty() bool {
	return c.DNS == nil && c.DNSAuto == nil && c.MultipleGateways == nil &&
		c.PriorIPv4 == nil && c.ClashCheck == nil
}

// ApplyGeneralChange applies a change to a copy of the settings and checks
// the form rules, without sending anything.
func ApplyGeneralChange(settings NetSettings, change GeneralChange) (NetSettings, error) {
	next, err := cloneSettings(settings)
	if err != nil {
		return NetSettings{}, err
	}
	if change.DNSAuto != nil && *change.DNSAuto {
		if change.DNS != nil {
			return NetSettings{}, fieldError("dns", "use only one of manual DNS and automatic DNS")
		}
		next.General.DNSMode = 0
	}
	if change.DNS != nil {
		servers := *change.DNS
		if len(servers) == 0 || len(servers) > 2 {
			return NetSettings{}, fieldError("dns", "gives one or two servers")
		}
		if err := validateDNS("dns", servers); err != nil {
			return NetSettings{}, err
		}
		next.General.DNS = append([]string{}, servers...)
		next.General.DNSMode = 1
	}
	if change.MultipleGateways != nil {
		next.General.MultipleGateways = boolInt(*change.MultipleGateways)
	}
	if change.PriorIPv4 != nil {
		next.General.PriorIPv4 = boolInt(*change.PriorIPv4)
	}
	if change.ClashCheck != nil {
		next.General.ClashCheck = boolInt(*change.ClashCheck)
	}
	return next, nil
}

// UpdateGeneral changes the general settings read-modify-write: it reads
// the current object, overlays change, and POSTs the whole object back
// (POST /v1/network/general/set). The proxy section rides along in Extra,
// untouched. It returns the settings as UGOS reports them afterwards and
// whether UGOS asks for a reboot.
func UpdateGeneral(ctx context.Context, c *client.Client, change GeneralChange) (*NetSettings, bool, error) {
	if change.IsEmpty() {
		return nil, false, fieldError("change", "names no settings to change")
	}
	current, err := GetGeneral(ctx, c)
	if err != nil {
		return nil, false, err
	}
	return UpdateGeneralFrom(ctx, c, *current, change)
}

// UpdateGeneralFrom is UpdateGeneral for a caller that already read the
// current settings, so the preview and the sent object come from the same
// read.
func UpdateGeneralFrom(ctx context.Context, c *client.Client, current NetSettings, change GeneralChange) (*NetSettings, bool, error) {
	if change.IsEmpty() {
		return nil, false, fieldError("change", "names no settings to change")
	}
	next, err := ApplyGeneralChange(current, change)
	if err != nil {
		return nil, false, err
	}
	var out struct {
		Reboot bool `json:"reboot"`
	}
	if err := c.Post(ctx, "/v1/network/general/set", next, &out); err != nil {
		return nil, false, err
	}
	after, err := GetGeneral(ctx, c)
	if err != nil {
		return nil, out.Reboot, err
	}
	return after, out.Reboot, nil
}

// ListGateways fetches the default gateways (GET
// /v1/network/general/gateway_get). Priority 0 is the default gateway.
func ListGateways(ctx context.Context, c *client.Client) (*Gateways, error) {
	var out Gateways
	if err := c.Get(ctx, "/v1/network/general/gateway_get", nil, &out); err != nil {
		return nil, err
	}
	if out.IPv4 == nil {
		out.IPv4 = []GatewayEntry{}
	}
	if out.IPv6 == nil {
		out.IPv6 = []GatewayEntry{}
	}
	return &out, nil
}

// ApplyGatewayOrder returns a copy of gateways with the named interfaces
// first, in the given order; interfaces not named keep their old order.
// Names match an interface name or label (case-insensitive).
func ApplyGatewayOrder(gateways Gateways, ipv6 bool, order []string) (Gateways, error) {
	if len(order) == 0 {
		return Gateways{}, fieldError("order", "names no interfaces to order")
	}
	list := gateways.IPv4
	if ipv6 {
		list = gateways.IPv6
	}
	remaining := append([]GatewayEntry{}, list...)
	sorted := make([]GatewayEntry, 0, len(remaining))
	for _, name := range order {
		at := -1
		for i, entry := range remaining {
			if strings.EqualFold(entry.Interface, name) || strings.EqualFold(entry.Label, name) {
				at = i
				break
			}
		}
		if at < 0 {
			return Gateways{}, fieldError("order", fmt.Sprintf("%q has no gateway to order", name))
		}
		sorted = append(sorted, remaining[at])
		remaining = append(remaining[:at], remaining[at+1:]...)
	}
	sorted = append(sorted, remaining...)
	for i := range sorted {
		sorted[i].Priority = i
	}
	if ipv6 {
		gateways.IPv6 = sorted
	} else {
		gateways.IPv4 = sorted
	}
	return gateways, nil
}

// SetGatewayOrder puts the default gateways in the given order of
// preference, by interface name or label. Gateways not named keep their
// old order after the named ones. It read-modify-writes the whole list
// (POST /v1/network/general/gateway_set) and returns the list UGOS
// reports afterwards.
func SetGatewayOrder(ctx context.Context, c *client.Client, ipv6 bool, order []string) (*Gateways, error) {
	if len(order) == 0 {
		return nil, fieldError("order", "names no interfaces to order")
	}
	gateways, err := ListGateways(ctx, c)
	if err != nil {
		return nil, err
	}
	next, err := ApplyGatewayOrder(*gateways, ipv6, order)
	if err != nil {
		return nil, err
	}
	if err := c.Post(ctx, "/v1/network/general/gateway_set", next, nil); err != nil {
		return nil, err
	}
	return ListGateways(ctx, c)
}

// GetIPv6Nominee reports the interface that carries IPv6 (GET
// /v1/network/ipv6/nominate).
func GetIPv6Nominee(ctx context.Context, c *client.Client) (*IPv6Nominee, error) {
	var out IPv6Nominee
	if err := c.Get(ctx, "/v1/network/ipv6/nominate", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// cloneSettings deep-copies the settings through their JSON form.
func cloneSettings(settings NetSettings) (NetSettings, error) {
	return clone(settings)
}

// clone deep-copies v through its JSON form.
func clone[T any](v T) (T, error) {
	var out T
	b, err := json.Marshal(v)
	if err != nil {
		return out, err
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return out, err
	}
	return out, nil
}
