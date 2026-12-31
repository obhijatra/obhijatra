// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package site_test

import (
	"strings"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// Devices move to the address in the descriptor, so it is one that was set on this server or none.
func TestDescriptorHoldsOnlyAnAddressThatWasSet(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		for _, c := range []struct {
			settings, option string
			want             any
		}{
			{"", "", nil},
			{"", "https://option.example.org/", "https://option.example.org"},
			{"https://settings.example.org/", "https://option.example.org", "https://settings.example.org"},
		} {
			s.Config.PublicURL = c.option
			testkit.Settings(t, s, func(n *site.Settings) { n.URL = c.settings })
			keys, err := s.ReadSignKeys(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			d, err := s.Descriptor(keys, keys.Current)
			if err != nil {
				t.Fatal(err)
			}
			var got map[string]any
			if err := crypto.Verify(d, crypto.KindSite, keys.Current.JWK(), &got); err != nil {
				t.Fatal(err)
			}
			if got["url"] != c.want {
				t.Errorf("settings %q, --url %q: the descriptor says %v", c.settings, c.option, got["url"])
			}
		}
	})
}

// Whoever starts the server with a certificate that it made itself, or no longer with one, tells every device. The
// same start again tells them nothing new, and neither does the first start of a server that never had one.
func TestAnnounce(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		says := func() (tls string, iat float64, change int64) {
			t.Helper()
			keys, err := s.ReadSignKeys(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			d, err := s.Descriptor(keys, keys.Current)
			if err != nil {
				t.Fatal(err)
			}
			var got struct {
				TLS []string `json:"tls"`
				IAT float64  `json:"iat"`
			}
			if err := crypto.Verify(d, crypto.KindSite, keys.Current.JWK(), &got); err != nil {
				t.Fatal(err)
			}
			if err := s.DB.Read(t.Context(), func(x *store.Tx) error { change, err = x.ChangeHead(); return err }); err != nil {
				t.Fatal(err)
			}
			return strings.Join(got.TLS, " "), got.IAT, change
		}
		announce := func(changes bool, want string, authorities ...[]byte) {
			t.Helper()
			_, iat, change := says()
			c.Add(-time.Second) // a clock that was put back changes nothing
			if err := s.Announce(t.Context(), authorities...); err != nil {
				t.Fatal(err)
			}
			tls, iat2, change2 := says()
			if tls != want {
				t.Errorf("tls is %q, not %q", tls, want)
			}
			if (change2 > change) != changes || (iat2 > iat) != changes {
				t.Error("devices are told:", change2 > change, iat2 > iat, "and should be:", changes)
			}
		}
		announce(false, "")
		announce(true, "b2ZmaWNl", []byte("office"))
		announce(false, "b2ZmaWNl", []byte("office"))
		announce(true, "YW5vdGhlcg", []byte("another"))
		announce(true, "")
		announce(false, "")
	})
}
