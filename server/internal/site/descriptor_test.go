// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package site_test

import (
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/site"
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
