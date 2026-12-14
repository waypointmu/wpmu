// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

import (
	"context"
	"fmt"
	"net"
)

// The relay dials whatever a browser asks it to. That is an SSRF surface: a hosted relay must not
// become a way to reach this machine, a private LAN, a VPN, or a cloud metadata endpoint. The
// policy is a small destination firewall evaluated on the address the name resolves to (so DNS
// rebinding cannot skip it):
//
//  1. relay_host_restrict      — extra CIDRs, a hard block (first match wins)
//  2. relay_host_allow         — CIDRs to allow anyway (a dev's private test game)
//  3. relay_allow_local        — allows loopback (127/8, ::1) only: a local dev relay, not VPNs
//  4. the default special-use list — loopback, private, CGNAT/Tailscale, link-local, ULA,
//     multicast, documentation/reserved ranges
//
// A public address not matched by 1–4 is allowed.
type Policy struct {
	AllowLoopback bool
	Allow         []*net.IPNet
	Block         []*net.IPNet
}

// defaultBlocked is the special-use address space a relay must never dial by default. CGNAT
// (100.64.0.0/10, Tailscale and carrier NAT) and the private/ULA/link-local ranges are the common
// local VPNs; metadata (169.254.169.254) lives in link-local.
var defaultBlocked = mustCIDRs(
	"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16",
	"172.16.0.0/12", "192.0.0.0/24", "192.0.2.0/24", "192.168.0.0/16", "198.18.0.0/15",
	"198.51.100.0/24", "203.0.113.0/24", "224.0.0.0/4", "240.0.0.0/4", "255.255.255.255/32",
	"::/128", "::1/128", "64:ff9b::/96", "100::/64", "2001:db8::/32", "fc00::/7", "fe80::/10", "ff00::/8",
)

func mustCIDRs(cidrs ...string) []*net.IPNet {
	out := make([]*net.IPNet, 0, len(cidrs))
	for _, c := range cidrs {
		_, n, err := net.ParseCIDR(c)
		if err != nil {
			panic("relay: bad built-in CIDR " + c)
		}
		out = append(out, n)
	}
	return out
}

// forbidden reports whether p refuses ip.
func (p Policy) forbidden(ip net.IP) bool {
	if ip == nil {
		return true
	}
	for _, n := range p.Block {
		if n.Contains(ip) {
			return true
		}
	}
	for _, n := range p.Allow {
		if n.Contains(ip) {
			return false
		}
	}
	if p.AllowLoopback && ip.IsLoopback() {
		return false
	}
	for _, n := range defaultBlocked {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

// CheckHost resolves host and returns the address to dial, refusing anything p forbids. It
// returns the checked address so the caller dials exactly that IP (no DNS rebinding).
func CheckHost(ctx context.Context, host string, p Policy) (string, error) {
	ips, err := net.DefaultResolver.LookupIP(ctx, "ip", host)
	if err != nil {
		return "", fmt.Errorf("relay: %s: %w", host, err)
	}
	var first net.IP
	for _, ip := range ips {
		if first == nil {
			first = ip
		}
		if p.forbidden(ip) {
			why := "a restricted address"
			switch {
			case ip.IsLoopback() && !p.AllowLoopback:
				why = "loopback (a local relay sets relay_allow_local on)"
			case len(p.Block) > 0 && inCIDRs(ip, p.Block):
				why = "blocked by relay_host_restrict"
			case len(p.Allow) == 0 && (ip.IsPrivate() || ip.IsLinkLocalUnicast()):
				why = "a private, link-local or VPN address (relay_host_allow can permit one)"
			}
			return "", fmt.Errorf("relay: %s resolves to %s (%s)", host, why, ip)
		}
	}
	for _, ip := range ips {
		if v4 := ip.To4(); v4 != nil {
			return v4.String(), nil
		}
	}
	if first == nil {
		return "", fmt.Errorf("relay: %s resolves to no address", host)
	}
	return first.String(), nil
}

func inCIDRs(ip net.IP, nets []*net.IPNet) bool {
	for _, n := range nets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}
