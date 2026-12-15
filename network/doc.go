// Package network is the resource package for the network domain of the
// UGOS Pro API: the control panel's Network section — interface read and
// write, DNS and gateway settings, and the IPv6 nominee.
//
// The endpoint names and payloads follow the control panel's web bundle
// and the `ugos-cli` network implementation, which was read against a
// live NAS on UGOS 1.20 (2026-11-07). Interface changes are
// read-modify-write: UpdateInterface reads the current interface, applies
// only the named fields, and sends the body the web UI's form for that
// kind of interface builds. Changing the interface that carries the
// session's address can move the NAS, so the update returns the addresses
// UGOS reports afterwards. See docs/domains/network.md.
package network
