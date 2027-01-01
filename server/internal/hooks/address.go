// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package hooks

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/site"
)

// The address of a webhook is typed by somebody who looks after one project. Without the checks here they could make
// the server ask computers that only the server can reach: its own database, a router, or the other servers of the
// organisation. What a name stands for can change at any moment, so what counts is the check when a connection is
// made; see guard.control. The one when the webhook is saved is there to help whoever types.

// guard decides to which computers messages may go: those on the internet, and those that an administrator named.
type guard struct {
	names  []string
	ranges []netip.Prefix
	// near are the addresses of this computer itself, and the networks that it is a part of. They can look like any
	// other on the internet, and still reach what only this computer should.
	near []netip.Prefix
}

// guard is made for each message, because both can change: what an administrator named, and where this computer is.
func (s *Service) guard() guard {
	g := guardFor(s.Site.Settings().Outside.HookHosts)
	addresses, err := s.cards()
	if err != nil {
		s.Site.Log.Warn("the addresses of this computer cannot be read, so webhooks go only to computers that an administrator has named", "error", err)
		g.near = prefixes("0.0.0.0/0", "::/0")
		return g
	}
	g.near = nearby(addresses)
	return g
}

// leastOf6 is the widest part of IPv6 that counts as one network. Offices get at most that much.
const leastOf6 = 48

// nearby returns what belongs to this computer. An IPv4 network can be shared with the servers of thousands of
// others, who are as far away as the rest of the internet, so there only its own address counts.
func nearby(addresses []net.Addr) (out []netip.Prefix) {
	for _, a := range addresses {
		p, err := netip.ParsePrefix(a.String())
		if err != nil {
			continue // not an address of the internet protocol
		}
		ip := p.Addr().WithZone("")
		bits := max(p.Bits(), leastOf6)
		if ip = ip.Unmap(); ip.Is4() {
			bits = 32
		}
		out = append(out, netip.PrefixFrom(ip, bits).Masked())
	}
	return out
}

// guardFor reads what the administrator named: names, addresses, or ranges of addresses.
func guardFor(hosts []string) guard {
	var g guard
	for _, h := range hosts {
		if p, err := netip.ParsePrefix(h); err == nil {
			g.ranges = append(g.ranges, p)
		} else if ip, err := netip.ParseAddr(h); err == nil {
			ip = ip.Unmap()
			g.ranges = append(g.ranges, netip.PrefixFrom(ip, ip.BitLen()))
		} else if name, ok := site.HostName(h); ok {
			g.names = append(g.names, plainHost(name))
		}
	}
	return g
}

// allows reports whether a message for the computer called host may go to ip.
func (g guard) allows(scheme, host string, ip netip.Addr) bool {
	ip = ip.WithZone("").Unmap()
	if never(ip) {
		return false
	}
	near := in(g.near, ip)
	if in(g.ranges, ip) || slices.Contains(g.names, plainHost(host)) && (ip.IsPrivate() || ip.IsLoopback() || near) {
		return true
	}
	return scheme == "https" && public(ip) && !near
}

// never is for addresses that are not open to anybody, whatever an administrator has named: those that mean
// something only on the cable of this computer, where clouds hand out their own secrets, and those that are no
// computer.
func never(ip netip.Addr) bool {
	if v4, ok := carried(ip); ok && v4.IsLinkLocalUnicast() {
		return true
	}
	return !ip.IsValid() || ip.IsLinkLocalUnicast() || ip.IsMulticast() || ip.IsUnspecified()
}

// carried returns the IPv4 address that a gateway makes out of an IPv6 address: with 6to4 or NAT64.
func carried(ip netip.Addr) (netip.Addr, bool) {
	b := ip.As16()
	switch {
	case sixToFour.Contains(ip):
		return netip.AddrFrom4([4]byte(b[2:6])), true
	case nat64.Contains(ip):
		return netip.AddrFrom4([4]byte(b[12:16])), true
	}
	return netip.Addr{}, false
}

var (
	sixToFour = netip.MustParsePrefix("2002::/16")
	nat64     = netip.MustParsePrefix("64:ff9b::/96")

	// Of IPv6, only this part is given out to computers on the internet.
	internet6 = netip.MustParsePrefix("2000::/3")

	// special are the parts of the rest, and of IPv4, that lead to no computer on the internet, or around the check:
	// from the registers of special-purpose addresses that IANA keeps.
	special = prefixes(
		"0.0.0.0/8",       // this network
		"10.0.0.0/8",      // private
		"100.64.0.0/10",   // shared between a provider and its customers
		"127.0.0.0/8",     // this computer
		"169.254.0.0/16",  // link-local
		"172.16.0.0/12",   // private
		"192.0.0.0/24",    // for protocols
		"192.0.2.0/24",    // for documents
		"192.88.99.0/24",  // gateways to 6to4
		"192.168.0.0/16",  // private
		"198.18.0.0/15",   // for measuring
		"198.51.100.0/24", // for documents
		"203.0.113.0/24",  // for documents
		"224.0.0.0/4",     // multicast
		"240.0.0.0/4",     // reserved, and broadcast
		"2001::/23",       // for protocols; Teredo (2001::/32), which carries IPv4 addresses, is a part of it
		"2001:db8::/32",   // for documents
		"2002::/16",       // 6to4, which carries IPv4 addresses
		"3fff::/20",       // for documents
	)
)

func public(ip netip.Addr) bool {
	return (ip.Is4() || internet6.Contains(ip)) && !in(special, ip)
}

func prefixes(texts ...string) (out []netip.Prefix) {
	for _, t := range texts {
		out = append(out, netip.MustParsePrefix(t))
	}
	return out
}

func in(ranges []netip.Prefix, ip netip.Addr) bool {
	return slices.ContainsFunc(ranges, func(p netip.Prefix) bool { return p.Contains(ip) })
}

// plainHost is a name in small letters, without the dot that may end it.
func plainHost(host string) string { return strings.TrimSuffix(strings.ToLower(host), ".") }

// maxAddress is how long the address of a webhook may be.
const maxAddress = 2000

// readAddress reads an address as somebody typed it.
func readAddress(text string) (*url.URL, error) {
	no := Refused{"url", "hook_address"}
	if len(text) > maxAddress || strings.ContainsFunc(text, func(r rune) bool { return r <= ' ' || r == 0x7f }) {
		return nil, no
	}
	u, err := url.Parse(text)
	if err != nil || u.Scheme != "https" && u.Scheme != "http" || u.Opaque != "" || u.Fragment != "" {
		return nil, no
	}
	if u.User != nil {
		return nil, Refused{"url", "hook_address_password"} // it has a place among the headers, where it is not shown
	}
	if p := u.Port(); p != "" {
		if n, err := strconv.Atoi(p); err != nil || n < 1 || n > 65535 {
			return nil, no
		}
	}
	host, ok := hostOf(u.Hostname())
	if !ok || strings.HasSuffix(u.Host, ":") {
		return nil, no
	}
	if p := u.Port(); p != "" {
		u.Host = net.JoinHostPort(host, p)
	} else if u.Host = host; strings.Contains(host, ":") {
		u.Host = "[" + host + "]"
	}
	return u, nil
}

// hostOf returns the name of a computer as the internet writes it, or its address. What nobody could ever reach is
// refused here, such as 203.0.114.300.
func hostOf(text string) (string, bool) {
	if ip, err := netip.ParseAddr(text); err == nil {
		return text, ip.Zone() == ""
	}
	return site.HostName(text)
}

// lookWait is how long to wait for the addresses of a name while somebody waits for the page.
const lookWait = 5 * time.Second

// mayGoTo says what is wrong with an address, as far as that can be known before a message is sent. A name that
// cannot be found now is let through: the server may be set up before it has a connection.
func (s *Service) mayGoTo(ctx context.Context, u *url.URL) error {
	g, host := s.guard(), u.Hostname()
	ctx, cancel := context.WithTimeout(ctx, lookWait)
	defer cancel()
	ips, err := s.find(ctx, host)
	if err != nil {
		if u.Scheme == "http" && !slices.Contains(g.names, plainHost(host)) {
			return Refused{"url", "hook_https"}
		}
		return nil
	}
	for _, ip := range ips {
		switch {
		case g.allows(u.Scheme, host, ip):
		case g.allows("https", host, ip):
			return Refused{"url", "hook_https"}
		default:
			return Refused{"url", "hook_inside"}
		}
	}
	return nil
}

var errNoAddress = errors.New("the name has no address")

// find returns the addresses of a computer.
func (s *Service) find(ctx context.Context, host string) ([]netip.Addr, error) {
	if ip, err := netip.ParseAddr(host); err == nil {
		return []netip.Addr{ip}, nil
	}
	ips, err := s.Lookup(ctx, host)
	if err == nil && len(ips) == 0 {
		err = errNoAddress
	}
	return ips, err
}
