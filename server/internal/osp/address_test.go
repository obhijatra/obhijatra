// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package osp

import (
	"net/http"
	"testing"
)

func TestAddress(t *testing.T) {
	for _, x := range []struct {
		remote, forwarded string
		proxy             bool
		want              string
	}{
		{"203.0.113.5:4000", "", false, "203.0.113.5"},
		{"203.0.113.5:4000", "198.51.100.1", false, "203.0.113.5"}, // anyone can send the header
		{"127.0.0.1:4000", "198.51.100.1", true, "198.51.100.1"},
		{"127.0.0.1:4000", "10.0.0.1, 198.51.100.1", true, "198.51.100.1"}, // the first was made up
		{"127.0.0.1:4000", "198.51.100.1, junk", true, "127.0.0.1"},
		{"127.0.0.1:4000", "", true, "127.0.0.1"},
		{"[2001:db8::1]:4000", "", false, "2001:db8::1"},
		{"@", "", false, "@"},
	} {
		s := Server{TrustProxy: x.proxy}
		r := &http.Request{RemoteAddr: x.remote, Header: http.Header{}}
		if x.forwarded != "" {
			r.Header.Set("X-Forwarded-For", x.forwarded)
		}
		if got := s.address(r); got != x.want {
			t.Errorf("%+v gives %s", x, got)
		}
	}
	for ip, want := range map[string]string{
		"203.0.113.5": "203.0.113.5", "::ffff:203.0.113.5": "::ffff:203.0.113.5", "2001:db8:1:2:3::4": "2001:db8:1:2::/64", "fe80::1%eth0": "fe80::/64", "@": "@",
	} {
		if got := crowd(ip); got != want {
			t.Errorf("%s counts as %s", ip, got)
		}
	}
}
