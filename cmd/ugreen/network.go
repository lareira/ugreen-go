package main

// Network CLI commands (issue #20): the control panel's Network section.
// interface list/get/update manage the interfaces; update follows
// read-modify-write and edits the DNS list incrementally with
// --add-ipv4-dns / --rm-ipv4-dns (or replaces it with --ipv4-dns).
// general get/update read-modify-write the DNS and
// gateway switches (with --add-dns / --rm-dns list edits); gateway
// list/order read and reorder the default gateways; ipv6 reads the IPv6
// nominee. list/get are read-only, so --dry-run is rejected.

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/lareira/ugreen-go/network"
	"github.com/spf13/cobra"
)

// newNetworkCmd builds the network domain.
func newNetworkCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "network",
		Short: "Network: interfaces, DNS/gateway settings, and the IPv6 nominee",
	}
	cmd.AddCommand(
		newNetworkInterfaceCmd(a),
		newNetworkGeneralCmd(a),
		newNetworkGatewayCmd(a),
		newNetworkIPv6Cmd(a),
	)
	return cmd
}

// --- interfaces ---

func newNetworkInterfaceCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "interface",
		Short: "Network interfaces: list, get, and update",
	}
	cmd.AddCommand(
		newNetworkInterfaceListCmd(a),
		newNetworkInterfaceGetCmd(a),
		newNetworkInterfaceUpdateCmd(a),
	)
	return cmd
}

// networkIfaceListResult is the output of "ugreen network interface list".
type networkIfaceListResult struct {
	Interfaces []network.Iface `json:"interfaces"`
}

func (r networkIfaceListResult) String() string {
	if len(r.Interfaces) == 0 {
		return "no interfaces"
	}
	var b strings.Builder
	for _, iface := range r.Interfaces {
		fmt.Fprintf(&b, "%s\t%s\t%s\t%s\t%s\n",
			iface.Interface, iface.Label, iface.Kind.String(),
			connectionState(iface), formatIPv4(iface.IPv4))
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func newNetworkInterfaceListCmd(a *app) *cobra.Command {
	f := &struct{ selector string }{}
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List network interfaces",
		Long: `Lists the interfaces (GET /v1/network/iface/list): name, label,
type, link state, and IPv4 address. --selector picks the web UI's filter:
all (default), valid_eth, valid_physics, valid, or fw.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := readOnlyDryRun(a, "network interface list"); err != nil {
				return err
			}
			selector := f.selector
			if selector == "" {
				selector = network.InterfacesAll
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			list, err := network.ListInterfaces(cmd.Context(), c, selector)
			if err != nil {
				return err
			}
			sort.Slice(list, func(i, j int) bool { return list[i].Interface < list[j].Interface })
			return a.printResult(networkIfaceListResult{Interfaces: list})
		},
	}
	cmd.Flags().StringVar(&f.selector, "selector", network.InterfacesAll,
		"interface selector: all, valid_eth, valid_physics, valid, or fw")
	return cmd
}

// networkIfaceGetResult is the output of "ugreen network interface get".
type networkIfaceGetResult struct {
	network.Iface
}

func (r networkIfaceGetResult) String() string {
	iface := r.Iface
	var b strings.Builder
	fmt.Fprintf(&b, "%s (%s): %s, %s", iface.Interface, iface.Label, iface.Kind.String(), connectionState(iface))
	if iface.MAC != "" {
		fmt.Fprintf(&b, ", mac %s", iface.MAC)
	}
	if iface.MTUManual == 1 {
		fmt.Fprintf(&b, ", mtu %d (manual)", iface.MTU)
	} else {
		fmt.Fprintf(&b, ", mtu %d", iface.MTU)
	}
	fmt.Fprintf(&b, "\n  ipv4: %s", formatIPv4(iface.IPv4))
	if len(iface.IPv4.DNS) > 0 {
		fmt.Fprintf(&b, " (dns %s)", strings.Join(iface.IPv4.DNS, ","))
	}
	fmt.Fprintf(&b, "\n  ipv6: %s", formatIPv6(iface.IPv6))
	return b.String()
}

func newNetworkInterfaceGetCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "get <name|label>",
		Short: "Show one network interface",
		Long:  `Shows one interface by name (eth0) or label (LAN1), reading the full list.`,
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := readOnlyDryRun(a, "network interface get"); err != nil {
				return err
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			iface, err := network.GetInterface(cmd.Context(), c, args[0])
			if err != nil {
				return err
			}
			return a.printResult(networkIfaceGetResult{Iface: *iface})
		},
	}
}

// networkInterfaceUpdateFlags are the flags of "network interface update".
type networkInterfaceUpdateFlags struct {
	ipv4Protocol string
	ipv4Address  string
	ipv4Netmask  string
	ipv4Gateway  string
	ipv4DNS      []string
	ipv4Route    bool
	ipv6Mode     string
	ipv6Address  string
	ipv6Prefix   int
	ipv6Gateway  string
	ipv6DNS      []string
	ipv6Route    bool
	mtu          int
	mtuAuto      bool
	bondMode     string

	ipv4DNSEdits listFlags
	ipv6DNSEdits listFlags
}

func (f *networkInterfaceUpdateFlags) add(cmd *cobra.Command) {
	cmd.Flags().StringVar(&f.ipv4Protocol, "ipv4-protocol", "", "IPv4 protocol: dhcp or static")
	cmd.Flags().StringVar(&f.ipv4Address, "ipv4-address", "", "static IPv4 address")
	cmd.Flags().StringVar(&f.ipv4Netmask, "ipv4-netmask", "", "static IPv4 netmask")
	cmd.Flags().StringVar(&f.ipv4Gateway, "ipv4-gateway", "", "static IPv4 gateway")
	cmd.Flags().StringArrayVar(&f.ipv4DNS, "ipv4-dns", nil, "replace the interface DNS list (repeatable)")
	f.ipv4DNSEdits.registerEdits(cmd, "ipv4-dns", "interface DNS")
	cmd.Flags().BoolVar(&f.ipv4Route, "ipv4-route", false, "make this the IPv4 default route")
	cmd.Flags().StringVar(&f.ipv6Mode, "ipv6-mode", "", "IPv6 mode: dhcp, disable, or static")
	cmd.Flags().StringVar(&f.ipv6Address, "ipv6-address", "", "static IPv6 address")
	cmd.Flags().IntVar(&f.ipv6Prefix, "ipv6-prefix", 0, "static IPv6 prefix length")
	cmd.Flags().StringVar(&f.ipv6Gateway, "ipv6-gateway", "", "static IPv6 gateway")
	cmd.Flags().StringArrayVar(&f.ipv6DNS, "ipv6-dns", nil, "replace the interface IPv6 DNS list (repeatable)")
	f.ipv6DNSEdits.registerEdits(cmd, "ipv6-dns", "interface IPv6 DNS")
	cmd.Flags().BoolVar(&f.ipv6Route, "ipv6-route", false, "make this the IPv6 default route")
	cmd.Flags().IntVar(&f.mtu, "mtu", 0, "manual MTU (1100-9000 on Ethernet)")
	cmd.Flags().BoolVar(&f.mtuAuto, "mtu-auto", false, "let the system choose the MTU")
	cmd.Flags().StringVar(&f.bondMode, "bond-mode", "", "bond mode (bonds only)")
}

// overlay applies only the flags the user passed to change.
func (f *networkInterfaceUpdateFlags) overlay(cmd *cobra.Command, current network.Iface, change *network.IfaceChange) error {
	if cmd.Flags().Changed("ipv4-protocol") {
		change.IPv4Protocol = &f.ipv4Protocol
	}
	if cmd.Flags().Changed("ipv4-address") {
		change.IPv4Address = &f.ipv4Address
	}
	if cmd.Flags().Changed("ipv4-netmask") {
		change.IPv4Netmask = &f.ipv4Netmask
	}
	if cmd.Flags().Changed("ipv4-gateway") {
		change.IPv4Gateway = &f.ipv4Gateway
	}
	if cmd.Flags().Changed("ipv4-dns") || f.ipv4DNSEdits.changed(cmd, "ipv4-dns") {
		dns, err := f.ipv4DNSEdits.applyStrings(cmd, "ipv4-dns", "ipv4-dns", current.IPv4.DNS, f.ipv4DNS)
		if err != nil {
			return err
		}
		change.IPv4DNS = &dns
	}
	if cmd.Flags().Changed("ipv4-route") {
		change.IPv4Route = &f.ipv4Route
	}
	if cmd.Flags().Changed("ipv6-mode") {
		change.IPv6Mode = &f.ipv6Mode
	}
	if cmd.Flags().Changed("ipv6-address") {
		change.IPv6Address = &f.ipv6Address
	}
	if cmd.Flags().Changed("ipv6-prefix") {
		change.IPv6Prefix = &f.ipv6Prefix
	}
	if cmd.Flags().Changed("ipv6-gateway") {
		change.IPv6Gateway = &f.ipv6Gateway
	}
	if cmd.Flags().Changed("ipv6-dns") || f.ipv6DNSEdits.changed(cmd, "ipv6-dns") {
		dns, err := f.ipv6DNSEdits.applyStrings(cmd, "ipv6-dns", "ipv6-dns", current.IPv6.DNS, f.ipv6DNS)
		if err != nil {
			return err
		}
		change.IPv6DNS = &dns
	}
	if cmd.Flags().Changed("ipv6-route") {
		change.IPv6Route = &f.ipv6Route
	}
	if cmd.Flags().Changed("mtu") {
		change.MTU = &f.mtu
	}
	if cmd.Flags().Changed("mtu-auto") {
		change.MTUAuto = &f.mtuAuto
	}
	if cmd.Flags().Changed("bond-mode") {
		change.BondMode = &f.bondMode
	}
	return nil
}

// networkIfaceUpdateResult is the output of "ugreen network interface update".
type networkIfaceUpdateResult struct {
	network.IfaceUpdate
}

func (r networkIfaceUpdateResult) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "updated interface %s", r.Iface.Interface)
	addresses := make([]string, 0, len(r.Addresses))
	for _, address := range r.Addresses {
		if address.IPAddr != "" {
			addresses = append(addresses, address.IPAddr)
		}
	}
	if len(addresses) > 0 {
		fmt.Fprintf(&b, " (now at %s)", strings.Join(addresses, ", "))
	}
	return b.String()
}

func newNetworkInterfaceUpdateCmd(a *app) *cobra.Command {
	f := &networkInterfaceUpdateFlags{}
	cmd := &cobra.Command{
		Use:   "update <name|label>",
		Short: "Update a network interface",
		Long: `Updates an interface (POST /v1/network/iface/set). The API takes the
whole interface, so the command reads the current one and overlays only the
flags you pass (read-modify-write). The DNS list is edited incrementally
with --add-ipv4-dns / --rm-ipv4-dns (or replaced with --ipv4-dns). A
change that moves the address this session uses can
disconnect the NAS; the command prints the addresses UGOS reports
afterwards. With --dry-run the request is previewed without sending it
(the current interface is still read, so credentials and network are
needed).`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			current, err := network.GetInterface(cmd.Context(), c, args[0])
			if err != nil {
				return err
			}
			var change network.IfaceChange
			if err := f.overlay(cmd, *current, &change); err != nil {
				return err
			}
			if change.IsEmpty() {
				return errors.New("no interface fields to change")
			}
			next, err := network.ApplyIfaceChange(*current, change)
			if err != nil {
				return err
			}
			body, err := network.IfaceRequestBody(next)
			if err != nil {
				return err
			}
			if a.dryRun {
				return a.previewRequest(http.MethodPost, "/v1/network/iface/set", body)
			}
			res, err := network.UpdateInterfaceFrom(cmd.Context(), c, *current, change)
			if err != nil {
				return err
			}
			return a.printResult(networkIfaceUpdateResult{IfaceUpdate: *res})
		},
	}
	f.add(cmd)
	return cmd
}

// --- general settings ---

// networkGeneralResult is the output of "ugreen network general get" and
// update. It omits the proxy section, which the SDK preserves but does not
// model.
type networkGeneralResult struct {
	General network.GeneralNet `json:"general"`
	Reboot  bool               `json:"reboot,omitempty"`
}

func (r networkGeneralResult) String() string {
	g := r.General
	dnsMode := "automatic"
	if g.DNSMode != 0 {
		dnsMode = "manual"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "dns (%s): %s", dnsMode, listOrDash(g.DNS))
	fmt.Fprintf(&b, "\nIPv4 gateway: %s", gatewayText(g.IPv4Gateway))
	fmt.Fprintf(&b, "\nIPv6 gateway: %s", gatewayText(g.IPv6Gateway))
	fmt.Fprintf(&b, "\nmultiple gateways: %t; prefer IPv4: %t; clash check: %t",
		g.MultipleGateways != 0, g.PriorIPv4 != 0, g.ClashCheck != 0)
	if r.Reboot {
		b.WriteString("\nUGOS asks for a reboot")
	}
	return b.String()
}

func newNetworkGeneralCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "general",
		Short: "General network settings: DNS, gateway preference, and switches",
	}
	cmd.AddCommand(newNetworkGeneralGetCmd(a), newNetworkGeneralUpdateCmd(a))
	return cmd
}

func newNetworkGeneralGetCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "get",
		Short: "Show the general network settings",
		Long:  `Shows DNS, the gateway preference, and the IPv4/IPv6 switches (GET /v1/network/general/get).`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := readOnlyDryRun(a, "network general get"); err != nil {
				return err
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			settings, err := network.GetGeneral(cmd.Context(), c)
			if err != nil {
				return err
			}
			return a.printResult(networkGeneralResult{General: settings.General})
		},
	}
}

// networkGeneralUpdateFlags are the flags of "network general update".
type networkGeneralUpdateFlags struct {
	dns              []string
	dnsAuto          bool
	multipleGateways bool
	priorIPv4        bool
	clashCheck       bool

	dnsEdits listFlags
}

func (f *networkGeneralUpdateFlags) add(cmd *cobra.Command) {
	cmd.Flags().StringArrayVar(&f.dns, "dns", nil, "replace the DNS server list (repeatable)")
	f.dnsEdits.registerEdits(cmd, "dns", "DNS server")
	cmd.Flags().BoolVar(&f.dnsAuto, "dns-auto", false, "take the DNS servers DHCP hands out")
	cmd.Flags().BoolVar(&f.multipleGateways, "multiple-gateways", false, "allow several default gateways")
	cmd.Flags().BoolVar(&f.priorIPv4, "prior-ipv4", false, "prefer IPv4 over IPv6")
	cmd.Flags().BoolVar(&f.clashCheck, "clash-check", false, "check for an address clash on change")
}

func (f *networkGeneralUpdateFlags) overlay(cmd *cobra.Command, current network.NetSettings, change *network.GeneralChange) error {
	if cmd.Flags().Changed("dns") || f.dnsEdits.changed(cmd, "dns") {
		dns, err := f.dnsEdits.applyStrings(cmd, "dns", "dns", current.General.DNS, f.dns)
		if err != nil {
			return err
		}
		change.DNS = &dns
	}
	if cmd.Flags().Changed("dns-auto") {
		change.DNSAuto = &f.dnsAuto
	}
	if cmd.Flags().Changed("multiple-gateways") {
		change.MultipleGateways = &f.multipleGateways
	}
	if cmd.Flags().Changed("prior-ipv4") {
		change.PriorIPv4 = &f.priorIPv4
	}
	if cmd.Flags().Changed("clash-check") {
		change.ClashCheck = &f.clashCheck
	}
	return nil
}

func newNetworkGeneralUpdateCmd(a *app) *cobra.Command {
	f := &networkGeneralUpdateFlags{}
	cmd := &cobra.Command{
		Use:   "update",
		Short: "Update the general network settings",
		Long: `Updates the general settings (POST /v1/network/general/set). The
API takes the whole object, so the command reads it and overlays only the
flags you pass (read-modify-write). The DNS list is edited incrementally
with --add-dns / --rm-dns (or replaced with --dns); --dns-auto
switches to DHCP-provided servers. The proxy section is preserved
untouched. With --dry-run the request is previewed without sending it.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			current, err := network.GetGeneral(cmd.Context(), c)
			if err != nil {
				return err
			}
			var change network.GeneralChange
			if err := f.overlay(cmd, *current, &change); err != nil {
				return err
			}
			if change.IsEmpty() {
				return errors.New("no general settings to change")
			}
			next, err := network.ApplyGeneralChange(*current, change)
			if err != nil {
				return err
			}
			if a.dryRun {
				body, err := redactedSettings(next)
				if err != nil {
					return err
				}
				return a.previewRequest(http.MethodPost, "/v1/network/general/set", body)
			}
			after, reboot, err := network.UpdateGeneralFrom(cmd.Context(), c, *current, change)
			if err != nil {
				return err
			}
			return a.printResult(networkGeneralResult{General: after.General, Reboot: reboot})
		},
	}
	f.add(cmd)
	return cmd
}

// --- gateways ---

// networkGatewayListResult is the output of "ugreen network gateway list".
type networkGatewayListResult struct {
	Gateways network.Gateways `json:"gateways"`
}

func (r networkGatewayListResult) String() string {
	var b strings.Builder
	for _, entry := range r.Gateways.IPv4 {
		fmt.Fprintf(&b, "%d\tIPv4\t%s\t%s\t%s\n", entry.Priority, entry.Interface, entry.Label, entry.Gateway)
	}
	for _, entry := range r.Gateways.IPv6 {
		fmt.Fprintf(&b, "%d\tIPv6\t%s\t%s\t%s\n", entry.Priority, entry.Interface, entry.Label, entry.Gateway)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func newNetworkGatewayCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "gateway",
		Short: "Default gateways: list and reorder",
	}
	cmd.AddCommand(newNetworkGatewayListCmd(a), newNetworkGatewayOrderCmd(a))
	return cmd
}

func newNetworkGatewayListCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List the default gateways",
		Long:  `Lists the default gateways in priority order (GET /v1/network/general/gateway_get). Priority 0 is the default.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := readOnlyDryRun(a, "network gateway list"); err != nil {
				return err
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			gateways, err := network.ListGateways(cmd.Context(), c)
			if err != nil {
				return err
			}
			return a.printResult(networkGatewayListResult{Gateways: *gateways})
		},
	}
}

// networkGatewayOrderFlags are the flags of "network gateway order".
type networkGatewayOrderFlags struct {
	family string
	order  []string
}

func newNetworkGatewayOrderCmd(a *app) *cobra.Command {
	f := &networkGatewayOrderFlags{}
	cmd := &cobra.Command{
		Use:   "order",
		Short: "Reorder the default gateways",
		Long: `Puts the named interfaces first in the default-gateway order
(POST /v1/network/general/gateway_set). Interfaces not named follow in
their old order. --family picks IPv4 (default) or IPv6. With --dry-run the
request is previewed without sending it.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ipv6 := false
			switch f.family {
			case "", "ipv4":
			case "ipv6":
				ipv6 = true
			default:
				return fmt.Errorf("invalid --family %q (use ipv4 or ipv6)", f.family)
			}
			if len(f.order) == 0 {
				return errors.New("name at least one interface with --iface")
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			if a.dryRun {
				current, err := network.ListGateways(cmd.Context(), c)
				if err != nil {
					return err
				}
				next, err := network.ApplyGatewayOrder(*current, ipv6, f.order)
				if err != nil {
					return err
				}
				return a.previewRequest(http.MethodPost, "/v1/network/general/gateway_set", next)
			}
			gateways, err := network.SetGatewayOrder(cmd.Context(), c, ipv6, f.order)
			if err != nil {
				return err
			}
			return a.printResult(networkGatewayListResult{Gateways: *gateways})
		},
	}
	cmd.Flags().StringVar(&f.family, "family", "ipv4", "gateway family: ipv4 or ipv6")
	cmd.Flags().StringArrayVar(&f.order, "iface", nil, "interface name or label, in priority order (repeatable)")
	return cmd
}

// --- IPv6 ---

// networkIPv6Result is the output of "ugreen network ipv6".
type networkIPv6Result struct {
	network.IPv6Nominee
}

func (r networkIPv6Result) String() string {
	if !r.Enabled {
		return "IPv6: off"
	}
	return fmt.Sprintf("IPv6: on (%s)", r.Interface)
}

func newNetworkIPv6Cmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "ipv6",
		Short: "Show the IPv6 nominee",
		Long:  `Shows which interface carries IPv6 and whether IPv6 is on (GET /v1/network/ipv6/nominate).`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := readOnlyDryRun(a, "network ipv6"); err != nil {
				return err
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			nominee, err := network.GetIPv6Nominee(cmd.Context(), c)
			if err != nil {
				return err
			}
			return a.printResult(networkIPv6Result{IPv6Nominee: *nominee})
		},
	}
}

// redactedSettings renders the general update preview with the stored
// proxy password masked, which the SDK preserves verbatim but never
// prints.
func redactedSettings(settings network.NetSettings) (map[string]any, error) {
	b, err := json.Marshal(settings)
	if err != nil {
		return nil, err
	}
	var body map[string]any
	if err := json.Unmarshal(b, &body); err != nil {
		return nil, err
	}
	if proxy, ok := body["proxy"].(map[string]any); ok {
		if auth, ok := proxy["auth"].(map[string]any); ok {
			if _, ok := auth["password"]; ok {
				auth["password"] = "<redacted>"
			}
		}
	}
	return body, nil
}

// --- formatting helpers ---

// connectionState renders whether a cable is connected.
func connectionState(iface network.Iface) string {
	if iface.Connection == 1 {
		return "up"
	}
	return "down"
}

// formatIPv4 renders an address for text output.
func formatIPv4(a network.Address) string {
	switch {
	case a.IPAddr == "":
		return "-"
	case a.Netmask != "":
		return a.IPAddr + "/" + a.Netmask
	default:
		return a.IPAddr
	}
}

// formatIPv6 renders an IPv6 address or "-".
func formatIPv6(a network.Address) string {
	if a.Protocol == network.ProtocolDisable {
		return "disabled"
	}
	if len(a.IP6Addr) == 0 {
		return "-"
	}
	return strings.Join(a.IP6Addr, ", ")
}

func gatewayText(g network.Gateway) string {
	if g.IPAddr == "" {
		return "-"
	}
	if g.Label != "" {
		return fmt.Sprintf("%s (%s)", g.IPAddr, g.Label)
	}
	return g.IPAddr
}

func listOrDash(values []string) string {
	if len(values) == 0 {
		return "-"
	}
	return strings.Join(values, ",")
}
