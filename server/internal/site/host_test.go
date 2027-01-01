// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package site

import (
	"strings"
	"testing"
)

func TestHostNames(t *testing.T) {
	long := strings.Repeat("a", 63)
	for text, want := range map[string]string{
		"example.org": "example.org", "Example.ORG": "example.org", "example.org.": "example.org.", "db": "db", "my_db.office": "my_db.office", "3com.example": "3com.example",
		"উদাহরণ.বাংলা": "xn--d5b6ci4b4b3a.xn--54b7fta0cc", "xn--54b7fta0cc": "xn--54b7fta0cc", "BÜCHER.example": "xn--bcher-kva.example", "1.2.3.4.example": "1.2.3.4.example",
		long + ".org": long + ".org",
		"":            "", ".": "", "a..b": "", ".example.org": "", "203.0.114.300": "", "2130706433": "", "0x7f000001": "", "127.1": "", "a.0x1": "", "0x": "",
		"exa mple.org": "", "example.org/x": "", "a:b": "", "a%20b": "", "a,b": "", "*.example.org": "", "\x00": "", "a\u200bb..c": "",
		long + "a.org": "", strings.Repeat("a.", 126) + "ab": "",
	} {
		got, ok := HostName(text)
		if ok != (want != "") || ok && got != want {
			t.Errorf("%q: %q %v, want %q", text, got, ok, want)
		}
	}
}

func TestComputersInTheSettings(t *testing.T) {
	for text, want := range map[string]bool{
		"db.office.example": true, "DB": true, "দপ্তর.example": true, "10.0.0.5": true, "192.168.1.0/24": true, "::1": true, "fd00::/8": true,
		"": false, "192.168.1.5/24": false, "10.0.0": false, "10.0.0.500": false, "fe80::1%eth0": false, "https://db": false, "db:8080": false, "a b": false,
	} {
		if got := validHost(text); got != want {
			t.Errorf("%q: %v", text, got)
		}
	}
}
