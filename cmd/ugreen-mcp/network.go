package main

// Network MCP tools (issue #20): the control panel's Network section. The
// tools mirror the CLI. Interface and general updates are
// read-modify-write, overlaying only the provided fields; interface DNS
// and general DNS are whole-list fields.

import (
	"context"
	"errors"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/network"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// addNetworkTools registers the network tools on s.
func addNetworkTools(s *mcp.Server, u *ugreenServer) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_network_interface_list",
		Description: "List the network interfaces: name, label, type, link state, and IPv4/IPv6 setup. The selector is all (default), valid_eth, valid_physics, valid, or fw.",
	}, u.networkInterfaceList)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_network_interface_get",
		Description: "Show one network interface by name (eth0) or label (LAN1).",
	}, u.networkInterfaceGet)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_network_interface_update",
		Description: "Update an interface read-modify-write. Only the provided fields change; the DNS list is replaced when provided. Changing the interface that carries the session's address can move the NAS.",
	}, u.networkInterfaceUpdate)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_network_general_get",
		Description: "Report the general network settings: DNS, gateway preference, and the multiple-gateway/prior-IPv4/clash-check switches.",
	}, u.networkGeneralGet)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_network_general_update",
		Description: "Update the general network settings read-modify-write. DNS is one or two servers; dns_auto switches to DHCP-provided servers. The proxy section is preserved untouched.",
	}, u.networkGeneralUpdate)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_network_gateway_list",
		Description: "List the default gateways in priority order; priority 0 is the default.",
	}, u.networkGatewayList)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_network_gateway_set",
		Description: "Put the named interfaces first in the default-gateway order. family is ipv4 (default) or ipv6.",
	}, u.networkGatewaySet)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_network_ipv6",
		Description: "Report whether IPv6 is on and which interface carries it.",
	}, u.networkIPv6)
}

func (u *ugreenServer) networkInterfaceList(ctx context.Context, _ *mcp.CallToolRequest, args networkInterfaceListArgs) (*mcp.CallToolResult, any, error) {
	selector := args.Selector
	if selector == "" {
		selector = network.InterfacesAll
	}
	list, err := network.ListInterfaces(ctx, u.c, selector)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"interfaces": list}), nil, nil
}

// networkInterfaceListArgs are the arguments of
// ugreen_network_interface_list.
type networkInterfaceListArgs struct {
	Selector string `json:"selector,omitempty" jsonschema:"Interface selector: all (default), valid_eth, valid_physics, valid, or fw"`
}

// networkInterfaceGetArgs are the arguments of ugreen_network_interface_get.
type networkInterfaceGetArgs struct {
	Name string `json:"name" jsonschema:"Interface name (eth0) or label (LAN1)"`
}

func (u *ugreenServer) networkInterfaceGet(ctx context.Context, _ *mcp.CallToolRequest, args networkInterfaceGetArgs) (*mcp.CallToolResult, any, error) {
	iface, err := network.GetInterface(ctx, u.c, args.Name)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(iface), nil, nil
}

// networkInterfaceUpdateArgs are the arguments of
// ugreen_network_interface_update.
type networkInterfaceUpdateArgs struct {
	Name         string    `json:"name" jsonschema:"Interface name (eth0) or label (LAN1)"`
	IPv4Protocol *string   `json:"ipv4_protocol,omitempty" jsonschema:"IPv4 protocol: dhcp or static"`
	IPv4Address  *string   `json:"ipv4_address,omitempty" jsonschema:"Static IPv4 address"`
	IPv4Netmask  *string   `json:"ipv4_netmask,omitempty" jsonschema:"Static IPv4 netmask"`
	IPv4Gateway  *string   `json:"ipv4_gateway,omitempty" jsonschema:"Static IPv4 gateway"`
	IPv4DNS      *[]string `json:"ipv4_dns,omitempty" jsonschema:"Interface DNS servers (replaces the list)"`
	IPv4Route    *bool     `json:"ipv4_route,omitempty" jsonschema:"Make this the IPv4 default route"`
	IPv6Mode     *string   `json:"ipv6_mode,omitempty" jsonschema:"IPv6 mode: dhcp, disable, or static"`
	IPv6Address  *string   `json:"ipv6_address,omitempty" jsonschema:"Static IPv6 address"`
	IPv6Prefix   *int      `json:"ipv6_prefix,omitempty" jsonschema:"Static IPv6 prefix length"`
	IPv6Gateway  *string   `json:"ipv6_gateway,omitempty" jsonschema:"Static IPv6 gateway"`
	IPv6DNS      *[]string `json:"ipv6_dns,omitempty" jsonschema:"Interface IPv6 DNS servers (replaces the list)"`
	IPv6Route    *bool     `json:"ipv6_route,omitempty" jsonschema:"Make this the IPv6 default route"`
	MTU          *int      `json:"mtu,omitempty" jsonschema:"Manual MTU (1100-9000 on Ethernet)"`
	MTUAuto      *bool     `json:"mtu_auto,omitempty" jsonschema:"Let the system choose the MTU"`
	BondMode     *string   `json:"bond_mode,omitempty" jsonschema:"Bond mode (bonds only)"`
}

func (u *ugreenServer) networkInterfaceUpdate(ctx context.Context, _ *mcp.CallToolRequest, args networkInterfaceUpdateArgs) (*mcp.CallToolResult, any, error) {
	change := network.IfaceChange{
		IPv4Protocol: args.IPv4Protocol, IPv4Address: args.IPv4Address,
		IPv4Netmask: args.IPv4Netmask, IPv4Gateway: args.IPv4Gateway,
		IPv4DNS: args.IPv4DNS, IPv4Route: args.IPv4Route,
		IPv6Mode: args.IPv6Mode, IPv6Address: args.IPv6Address,
		IPv6Prefix: args.IPv6Prefix, IPv6Gateway: args.IPv6Gateway,
		IPv6DNS: args.IPv6DNS, IPv6Route: args.IPv6Route,
		MTU: args.MTU, MTUAuto: args.MTUAuto, BondMode: args.BondMode,
	}
	current, err := network.GetInterface(ctx, u.c, args.Name)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	res, err := network.UpdateInterfaceFrom(ctx, u.c, *current, change)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(res), nil, nil
}

func (u *ugreenServer) networkGeneralGet(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
	settings, err := network.GetGeneral(ctx, u.c)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"general": settings.General}), nil, nil
}

// networkGeneralUpdateArgs are the arguments of
// ugreen_network_general_update.
type networkGeneralUpdateArgs struct {
	DNS              *[]string `json:"dns,omitempty" jsonschema:"Manual DNS servers, one or two (replaces the list)"`
	DNSAuto          *bool     `json:"dns_auto,omitempty" jsonschema:"Take the DNS servers DHCP hands out"`
	MultipleGateways *bool     `json:"multiple_gateways,omitempty" jsonschema:"Allow several default gateways"`
	PriorIPv4        *bool     `json:"prior_ipv4,omitempty" jsonschema:"Prefer IPv4 over IPv6"`
	ClashCheck       *bool     `json:"clash_check,omitempty" jsonschema:"Check for an address clash on change"`
}

func (u *ugreenServer) networkGeneralUpdate(ctx context.Context, _ *mcp.CallToolRequest, args networkGeneralUpdateArgs) (*mcp.CallToolResult, any, error) {
	current, err := network.GetGeneral(ctx, u.c)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	settings, reboot, err := network.UpdateGeneralFrom(ctx, u.c, *current, network.GeneralChange{
		DNS: args.DNS, DNSAuto: args.DNSAuto,
		MultipleGateways: args.MultipleGateways, PriorIPv4: args.PriorIPv4,
		ClashCheck: args.ClashCheck,
	})
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"general": settings.General, "reboot": reboot}), nil, nil
}

func (u *ugreenServer) networkGatewayList(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
	gateways, err := network.ListGateways(ctx, u.c)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(gateways), nil, nil
}

// networkGatewaySetArgs are the arguments of ugreen_network_gateway_set.
type networkGatewaySetArgs struct {
	Family string   `json:"family,omitempty" jsonschema:"ipv4 (default) or ipv6"`
	Order  []string `json:"order" jsonschema:"Interface names or labels, in priority order"`
}

func (u *ugreenServer) networkGatewaySet(ctx context.Context, _ *mcp.CallToolRequest, args networkGatewaySetArgs) (*mcp.CallToolResult, any, error) {
	ipv6 := false
	switch args.Family {
	case "", "ipv4":
	case "ipv6":
		ipv6 = true
	default:
		return nil, nil, errors.New("family must be ipv4 or ipv6")
	}
	gateways, err := network.SetGatewayOrder(ctx, u.c, ipv6, args.Order)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(gateways), nil, nil
}

func (u *ugreenServer) networkIPv6(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
	nominee, err := network.GetIPv6Nominee(ctx, u.c)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(nominee), nil, nil
}
