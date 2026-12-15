# network — API documentation

> **Status: landed (S7, #20).** The control panel's Network section:
> interface read and write, DNS/gateway settings, default gateways, and
> the IPv6 nominee. Interface writes are read-modify-write and build the
> body the web UI's form for each kind of interface builds.

The endpoint names and payloads follow the control panel's web bundle and
the `ugos-cli` network implementation, which was read against a live NAS
on UGOS 1.20 (2026-11-07). The env-gated integration tests are the live
verification step on this repo's test NAS.

## Endpoints

All paths are `/v1/network/…`, plain transport, JSON bodies.

| Method | Path | SDK |
| --- | --- | --- |
| GET | `iface/list?interface=all\|valid_eth\|valid_physics\|valid\|fw` | `ListInterfaces`, `GetInterface` |
| POST | `iface/set` | `UpdateInterface` |
| GET | `general/get` | `GetGeneral` |
| POST | `general/set` | `UpdateGeneral` |
| GET | `general/gateway_get` | `ListGateways` |
| POST | `general/gateway_set` | `SetGatewayOrder` |
| GET | `ipv6/nominate` | `GetIPv6Nominee` |

`iface/list` takes `interface=all` (every interface), `valid_eth`
(Ethernet candidates), `valid_physics` (physical ports, bridge members
included), `valid` (interfaces for traffic rules), and `fw` (for firewall
rules). The SDK constants are `InterfacesAll`, `InterfacesValidEth`,
`InterfacesValidPhysics`, `InterfacesValid`, and `InterfacesFirewall`.

The rest of the section's endpoints (bonds, bridges, Wi-Fi, traffic
control) are documented in the upstream `ugos-cli` notes but are not
modeled here yet; see [Not yet modeled](#not-yet-modeled).

## Models

`iface/list` answers `{ifaces: [...]}`. An `Iface` has:

- `interface`, `label` (`eth0`, `LAN1`), `mac`, `mtu`, `mtu_manual`,
  `speed`, `duplex`, `connection` (`1` cable connected), `type`, and
  `bond_mode`;
- `ipv4` and `ipv6` `Address` objects: `protocol` (`dhcp`, `static`, and
  `ipv4ll` on Thunderbolt), `ipaddr`, `netmask`, `gateway`, `dns[]`,
  `route`, and for IPv6 `ip6addr[]` as `addr/prefix` strings;
- `ieee8021x` (`{enable}`) and `slaves` for a bond or bridge.

Interface type codes: Ethernet `0`, bond `1`, Wi-Fi `2`, PPPoE `3`, VPN
`4`, bridge `5`, virtual bridge `6`, Thunderbolt `11` (`IfaceEthernet`,
`IfaceBond`, …).

Unknown fields are preserved in `Extra` and re-emitted, because a bridge
change sends the whole listed item back.

`general/get` answers `{general, proxy}`. `GeneralNet` has `dns`, `dns_mode`
(`0` automatic, `1` manual), `ipv4_gateway`, `ipv6_gateway`,
`multiple_gateways`, `prior_ipv4`, and `clash_check`. The proxy section
is not modeled: it rides along in `NetSettings.Extra` untouched, so a
general update does not clobber it and its stored password is never
decoded or printed.

`gateway_get` answers `{ipv4: [...], ipv6: [...]}`; a `GatewayEntry` has
`gateway`, `interface`, `label`, and `priority`. Priority `0` is the
default gateway.

`ipv6/nominate` answers `{enabled, interface}`.

## Operations

`ListInterfaces` fetches the interfaces for a selector; `GetInterface`
finds one by name or label (case-insensitive).

`UpdateInterface` is read-modify-write: it reads the current interface,
applies the `IfaceChange` (nil fields are left alone), checks the form
rules the web UI enforces, and POSTs the body for that kind of interface:

| Type | Body |
| --- | --- |
| Ethernet | `mtu` (0 when not manual), `mtu_manual`, `vlan: 0`, `status: 0`, `ipv4 {protocol, ipaddr, netmask, gateway, dns[], route}`, `ipv6 {protocol, ipaddr: "addr/prefix", gateway, dns[], route}` |
| Bond | `bond_mode`, `ipv4` (the whole listed object, spread, with the fields above on top), `ipv6` as above |
| Bridge | the whole listed item, with `ipv4` and `ipv6` replaced (`ipv6` adds `ip6addr`, `prefixValue`) |
| Wi-Fi | `ipv4` and `ipv6` as for Ethernet, no MTU |
| Thunderbolt | `status: 0`, `mtu_manual`, `mtu`, `ipv4` (spread; `ipv4ll` or `static`), `ipv6 {protocol, ipaddr}` |

For an IPv6 that is not static the form sends `ipaddr: "/"` (two empty
inputs). The answer is `{result: [{ipaddr}]}`, the addresses the NAS has
afterwards; `UpdateInterface` returns them, because a change that moves
the interface carrying the session's address will move the NAS.

Validation before sending: a static IPv4 needs an address, a contiguous
netmask, and (except on Thunderbolt) a gateway, with address and gateway
different; DNS servers are IP addresses; a static IPv6 needs an address,
a gateway, and a prefix of 1 to 128; MTU is 1100-9000 on Ethernet and
1100-62000 on Thunderbolt; `ipv4ll` only on Thunderbolt; `bond_mode`
only on a bond.

`GetGeneral` / `UpdateGeneral` read and read-modify-write the whole
general object. `GeneralChange` overlays DNS (one or two servers, which
sets `dns_mode` to manual), `DNSAuto` (mode 0), and the three switches.
`UpdateGeneral` returns the settings UGOS reports afterwards and whether
it asks for a reboot.

`ListGateways` / `SetGatewayOrder` read and reorder the default gateways.
`ApplyGatewayOrder` is the pure half, used by `--dry-run`.

`GetIPv6Nominee` reports the interface that carries IPv6.

## CLI

```sh
ugreen network interface list                 # name, label, type, link, IPv4
ugreen network interface list --selector valid_eth
ugreen network interface get LAN1             # by name or label
ugreen network interface update eth0 --add-ipv4-dns 9.9.9.9
ugreen network interface update LAN1 --rm-ipv4-dns 8.8.8.8
ugreen network interface update eth0 --ipv4-protocol static \
  --ipv4-address 192.168.20.50 --ipv4-netmask 255.255.255.0 --ipv4-gateway 192.168.20.1
ugreen network interface update eth0 --ipv6-mode static \
  --ipv6-address fd00::20 --ipv6-prefix 64 --ipv6-gateway fd00::1
ugreen network interface update eth0 --mtu 9000
ugreen network general get
ugreen network general update --add-dns 1.0.0.1 --rm-dns 8.8.8.8
ugreen network general update --dns-auto
ugreen network gateway list
ugreen network gateway order --iface LAN2 --iface LAN1
ugreen network ipv6
```

`interface update` and `general update` are read-modify-write and accept
`--dry-run` (the current state is still read). The DNS lists are edited
incrementally with `--add-ipv4-dns` / `--rm-ipv4-dns` and `--add-dns` /
`--rm-dns`; `--ipv4-dns` / `--dns` replace the whole list.

## MCP

`ugreen_network_interface_list`, `ugreen_network_interface_get`,
`ugreen_network_interface_update`, `ugreen_network_general_get`,
`ugreen_network_general_update`, `ugreen_network_gateway_list`,
`ugreen_network_gateway_set`, and `ugreen_network_ipv6`. The update tools
overlay only the provided arguments (read-modify-write).

## Notes

- Interface changes can move or disconnect the NAS. `UpdateInterface`
  returns the new addresses so a caller can reconnect; the CLI prints
  them. There is no automatic redirect.
- The general settings object is sent back whole, so the proxy section is
  preserved verbatim. The SDK deliberately does not model the proxy: its
  stored password travels in the clear.
- The gateway list is per family; `SetGatewayOrder` rewrites `priority`
  to the index and keeps fields it does not model.
- `--dry-run` on an update reads the current state, so it needs
  credentials and network.
- The integration test (`UGREEN_TEST_NETWORK=1`) flips the benign
  clash-check switch and reverses the IPv4 gateway order, registering a
  `t.Cleanup` before each change that restores exactly the field it
  touched. There is no creatable resource, so the unique-prefix rule does
  not apply; interface writes are not exercised against a live NAS.

## Not yet modeled

The upstream notes cover more of the section than this slice:
`bond/selectable`, `bridge/selectable`, `bond/create|delete|status`,
`bridge/create|create_virtual|delete|status|status_virtual`,
`iface/has_firewall`, `iface/compare_network`, the Wi-Fi endpoints, and
the traffic-control `flow/*` endpoints. They land with a later slice;
creating or deleting bonds and bridges can cut connectivity, so they need
careful integration gating.
