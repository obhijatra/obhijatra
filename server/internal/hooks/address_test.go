// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package hooks

import (
	"context"
	"errors"
	"net/netip"
	"strings"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// closed has an address, or both ends, of every range that leads to no computer on the internet.
var closed = []string{
	"0.0.0.0", "0.255.255.255", // this network
	"10.0.0.0", "10.255.255.255", "172.16.0.0", "172.31.255.255", "192.168.0.0", "192.168.255.255", // private
	"100.64.0.0", "100.127.255.255", // shared
	"127.0.0.1", "127.255.255.255", // this computer
	"169.254.0.0", "169.254.169.254", "169.254.255.255", // link-local
	"192.0.0.1", "192.0.0.255", "192.88.99.1", // protocols
	"192.0.2.1", "198.51.100.1", "203.0.113.255", // documents
	"198.18.0.0", "198.19.255.255", // measuring
	"224.0.0.1", "239.255.255.255", // multicast
	"240.0.0.1", "255.255.255.255", // reserved, broadcast
	"::", "::1", "::7f00:1", // unspecified, this computer, an old way to carry IPv4
	"::ffff:127.0.0.1", "::ffff:10.1.2.3", "::ffff:169.254.169.254", // IPv4 in IPv6
	"64:ff9b::a00:1", "64:ff9b::808:808", "64:ff9b:1::1", // NAT64
	"100::1",                         // thrown away
	"2001::1", "2001:0:4136:e378::1", // Teredo
	"2001:2::1", "2001:10::1", "2001:20::1", "2001:1ff::1", // measuring, protocols
	"2001:db8::1", "3fff::1", "3fff:fff::1", // documents
	"2002:7f00:1::1", "2002:808:808::1", // 6to4
	"5f00::1",                                                          // segment routing
	"fc00::1", "fdff::1", "fe80::1", "fe80::1%1", "febf::1", "fec0::1", // private, link-local, site-local
	"ff02::1", "ff0e::1", // multicast
	"4000::1", "1000::1", // given to nobody
}

var open = []string{"8.8.8.8", "1.1.1.1", "9.255.255.255", "11.0.0.0", "100.63.255.255", "100.128.0.0", "126.255.255.255", "128.0.0.1", "169.253.1.1", "169.255.0.1",
	"172.15.255.255", "172.32.0.0", "192.0.1.1", "192.167.1.1", "192.169.0.0", "198.17.255.255", "198.20.0.0", "223.255.255.255", "::ffff:8.8.8.8",
	"2001:200::1", "2001:4860:4860::8888", "2400:cb00::1", "2606:4700:4700::1111", "2a00:1450::1", "3ffe::1"}

func TestWhereAMessageMayGo(t *testing.T) {
	nothing := guardFor(nil)
	for _, a := range closed {
		if nothing.allows("https", "example.org", netip.MustParseAddr(a)) {
			t.Errorf("%s is open", a)
		}
	}
	for _, a := range open {
		if ip := netip.MustParseAddr(a); !nothing.allows("https", "example.org", ip) || nothing.allows("http", "example.org", ip) {
			t.Errorf("%s: only https must be open", a)
		}
	}
}

func TestComputersThatAnAdministratorNamed(t *testing.T) {
	g := guardFor([]string{"db.office.example", "192.168.1.0/24", "10.0.0.5", "fd00::/8", "::1"})
	for _, x := range []struct {
		scheme, host, ip string
		want             bool
	}{
		// A name opens what is inside, for itself only.
		{"https", "db.office.example", "10.9.9.9", true},
		{"http", "db.office.example", "127.0.0.1", true},
		{"http", "DB.Office.Example.", "fc00::1", true},
		{"https", "db.office.example", "100.64.0.1", false},
		{"https", "db.office.example", "169.254.169.254", false},
		{"https", "x.db.office.example", "10.9.9.9", false},
		{"https", "office.example", "10.9.9.9", false},
		{"https", "db.office.example", "8.8.8.8", true},
		{"http", "db.office.example", "8.8.8.8", false}, // the name has moved to the internet, where everybody can read along
		// An address or a range opens itself, for every name.
		{"http", "192.168.1.7", "192.168.1.7", true},
		{"http", "any.example", "192.168.1.255", true},
		{"https", "any.example", "::ffff:192.168.1.7", true},
		{"https", "any.example", "192.168.2.1", false},
		{"https", "any.example", "10.0.0.5", true},
		{"https", "any.example", "10.0.0.6", false},
		{"https", "any.example", "fd12::1", true},
		{"https", "any.example", "fc12::1", false},
		{"https", "any.example", "::1", true},
		{"https", "any.example", "127.0.0.1", false},
	} {
		if got := g.allows(x.scheme, x.host, netip.MustParseAddr(x.ip)); got != x.want {
			t.Errorf("%s://%s at %s: %v", x.scheme, x.host, x.ip, got)
		}
	}

	all := guardFor([]string{"0.0.0.0/0", "::/0", "gateway.example"})
	for _, a := range []string{"169.254.169.254", "169.254.0.1", "::ffff:169.254.169.254", "fe80::1", "fe80::1%eth0", "64:ff9b::a9fe:a9fe", "2002:a9fe:a9fe::1", "0.0.0.0", "::", "224.0.0.1", "ff02::1"} {
		if all.allows("https", "gateway.example", netip.MustParseAddr(a)) {
			t.Errorf("%s must never be open", a)
		}
	}
	if !all.allows("http", "x.example", netip.MustParseAddr("64:ff9b::808:808")) {
		t.Error("a range that was named does not open itself")
	}
}

func TestReadingAnAddress(t *testing.T) {
	for _, good := range []string{"https://example.org", "https://example.org/", "http://10.0.0.5:8080/in?key=1", "https://[2606:4700::1]:443/x", "https://উদাহরণ.example/পথ"} {
		if _, err := readAddress(good); err != nil {
			t.Errorf("%s: %v", good, err)
		}
	}
	for bad, why := range map[string]string{
		"": "hook_address", "example.org": "hook_address", "//example.org": "hook_address", "ftp://example.org": "hook_address", "file:///etc/passwd": "hook_address",
		"gopher://example.org": "hook_address", "https:example.org": "hook_address", "https://": "hook_address", "https:///x": "hook_address", "https://example.org:": "hook_address",
		"https://example.org:0": "hook_address", "https://example.org:65536": "hook_address", "https://example.org:x": "hook_address", "https://example.org/#x": "hook_address",
		"https://exa mple.org": "hook_address", "https://example.org/\r\nHost: x": "hook_address", "https://[fe80::1%25eth0]/": "hook_address", "https://example.org/\x00": "hook_address",
		"https://" + strings.Repeat("a", 254): "hook_address", "https://example.org/" + strings.Repeat("a", 2000): "hook_address",
		"https://me:secret@example.org": "hook_address_password", "https://example.com@10.0.0.1": "hook_address_password",
	} {
		_, err := readAddress(bad)
		if r, ok := err.(Refused); !ok || r.Why != why { //nolint:errorlint // it is never wrapped
			t.Errorf("%q: %v", bad, err)
		}
	}
}

// What somebody types is checked at once, so that they can put it right.
func TestTheAddressWhenItIsSaved(t *testing.T) {
	s, _ := testkit.Open(t, "")
	testkit.Settings(t, s, func(n *site.Settings) { n.Outside.HookHosts = []string{"inside.example", "192.168.1.0/24"} })
	h := New(s)
	h.Lookup = names(map[string][]string{"example.org": {"8.8.8.8", "2606:4700::1"}, "inside.example": {"10.0.0.5"}, "evil.example": {"8.8.8.8", "127.0.0.1"}, "range.example": {"192.168.1.9"}})
	for address, want := range map[string]string{
		"https://example.org/x":    "",
		"http://example.org/x":     "url: hook_https",
		"https://inside.example":   "",
		"http://inside.example":    "",
		"http://range.example":     "",
		"https://evil.example":     "url: hook_inside",
		"http://evil.example":      "url: hook_https",
		"https://127.0.0.1":        "url: hook_inside",
		"https://[::1]:8443":       "url: hook_inside",
		"https://[::ffff:7f00:1]":  "url: hook_inside",
		"http://192.168.1.3":       "",
		"https://192.168.2.3":      "url: hook_inside",
		"https://169.254.169.254":  "url: hook_inside",
		"https://unknown.example":  "", // perhaps the server has no connection yet
		"http://unknown.example":   "url: hook_https",
		"https://2130706433":       "", // no name that this finds; the check when it connects sees 127.0.0.1
		"https://Example.ORG.:443": "",
	} {
		u, err := readAddress(address)
		if err == nil {
			err = h.mayGoTo(context.Background(), u)
		}
		if got := told(err); got != want {
			t.Errorf("%s: %q, want %q", address, got, want)
		}
	}
}

func told(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// names looks up computers in a list.
func names(known map[string][]string) func(context.Context, string) ([]netip.Addr, error) {
	return func(_ context.Context, host string) (out []netip.Addr, err error) {
		for _, a := range known[plainHost(host)] {
			out = append(out, netip.MustParseAddr(a))
		}
		if out == nil {
			err = errors.New("no such host")
		}
		return out, err
	}
}
