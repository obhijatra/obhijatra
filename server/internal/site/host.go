// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package site

import (
	"net/netip"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/idna"
)

// HostName returns the name of a computer as the internet writes it: in small letters, and letters outside ASCII,
// as in a name that ends in .বাংলা, in the way that is used for them there. A name that ends in a number is none:
// some programs read it as an address, and others do not.
func HostName(text string) (string, bool) {
	name := strings.ToLower(text)
	if strings.ContainsFunc(name, func(r rune) bool { return r >= utf8.RuneSelf }) {
		var err error
		if name, err = idna.Lookup.ToASCII(name); err != nil {
			return "", false
		}
	}
	parts := strings.Split(strings.TrimSuffix(name, "."), ".")
	for _, p := range parts {
		if p == "" || len(p) > 63 || strings.Trim(p, "abcdefghijklmnopqrstuvwxyz0123456789-_") != "" {
			return "", false
		}
	}
	last := parts[len(parts)-1]
	number := strings.Trim(last, "0123456789") == "" || strings.HasPrefix(last, "0x") && strings.Trim(last[2:], "0123456789abcdef") == ""
	return name, len(name) <= 253 && !number
}

// validHost says whether text names a computer or a range of addresses.
func validHost(text string) bool {
	if ip, err := netip.ParseAddr(text); err == nil {
		return ip.Zone() == ""
	}
	if p, err := netip.ParsePrefix(text); err == nil {
		return p == p.Masked()
	}
	_, ok := HostName(text)
	return ok
}
