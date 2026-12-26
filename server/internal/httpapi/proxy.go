// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"net/http"
	"net/netip"
	"slices"
)

// Loopback is this computer: where a proxy in front is expected when nobody says otherwise.
var Loopback = []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8"), netip.MustParsePrefix("::1/128")}

// address reads an IP address, with or without a port. For anything else it returns the zero
// address, which is in no network.
func address(s string) netip.Addr {
	a, err := netip.ParseAddr(s)
	if err != nil {
		p, _ := netip.ParseAddrPort(s)
		a = p.Addr()
	}
	return a.Unmap().WithZone("")
}

// Within reports whether an address, with or without a port, is in one of these networks.
func Within(networks []netip.Prefix, at string) bool {
	return slices.ContainsFunc(networks, func(n netip.Prefix) bool { return n.Contains(address(at)) })
}

// proxied reports whether a request comes from a proxy that is believed.
func (a *API) proxied(r *http.Request) bool { return a.TrustProxy && Within(a.Proxies, r.RemoteAddr) }

// admit removes what only a proxy may say from requests that do not come from one. Behind a proxy it
// also refuses whoever did not come over https, unless they sit at this computer: passwords would
// cross the network for anyone to read.
func (a *API) admit(r *http.Request) error {
	here := address(r.RemoteAddr).IsLoopback()
	if v := r.Header.Values("X-Forwarded-For"); len(v) > 0 && !address(lastOf(r, "X-Forwarded-For")).IsLoopback() {
		here = false // a proxy on this computer brings somebody else
	}
	if !a.proxied(r) {
		r.Header.Del("X-Forwarded-For")
		r.Header.Del("X-Forwarded-Proto")
	}
	if a.TrustProxy && !here && !secure(r) {
		return Problem{Status: http.StatusForbidden, Code: "https_needed",
			Detail: "open the https address; the proxy in front must send X-Forwarded-Proto and be named with --proxy-address"}
	}
	return nil
}
