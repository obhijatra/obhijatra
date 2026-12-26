// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package site

import "testing"

func TestAddressOfTheServer(t *testing.T) {
	for text, good := range map[string]bool{
		"https://survey.example.org":       true,
		"https://survey.example.org/":      true,
		"https://survey.example.org:8443":  true,
		"http://localhost:8080":            true,
		"http://survey.example.org":        false,
		"http://localhost.example.org":     false,
		"https://example.org/survey":       false,
		"https://example.org?x=1":          false,
		"https://example.org#x":            false,
		"https://rina:secret@example.org":  false,
		"https://":                         false,
		"survey.example.org":               false,
		"https://survey.example.org/%zz":   false,
		"javascript://survey.example.org/": false,
	} {
		if ValidAddress(text) != good {
			t.Errorf("%s: %v", text, !good)
		}
	}
}

func TestLargestFile(t *testing.T) {
	s := DefaultSettings()
	s.Name = "Test Trust"
	if s.Policy.MaxFileBytes != 499<<20 {
		t.Errorf("by default %d bytes", s.Policy.MaxFileBytes)
	}
	const tooFar = "policy.max_file_bytes"
	for size, field := range map[int64]string{499 << 20: "", 1 << 20: "", 1<<20 - 1: tooFar, 499<<20 + 1: tooFar, 0: tooFar} {
		s.Policy.MaxFileBytes = size
		if got, _ := s.Check(); got != field {
			t.Errorf("%d bytes: %q, want %q", size, got, field)
		}
	}
}
