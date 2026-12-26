// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package recent

import (
	"strconv"
	"testing"
)

func TestTheOldestKeyGoesFirst(t *testing.T) {
	m := New[int](3)
	for i := range 3 {
		m.Change(strconv.Itoa(i), func(v *int) { *v = i + 10 })
	}
	m.Change("0", func(v *int) { *v++ }) // used again, so "1" is now the oldest
	m.Change("new", func(v *int) { *v = 99 })
	if m.Len() != 3 || m.Get("0") != 11 || m.Get("1") != 0 || m.Get("2") != 12 || m.Get("new") != 99 {
		t.Fatal(m.Len(), m.Get("0"), m.Get("1"), m.Get("2"), m.Get("new"))
	}
	m.Forget("2")
	m.Forget("never there")
	if m.Len() != 2 || m.Get("2") != 0 {
		t.Fatal("not forgotten")
	}
}
