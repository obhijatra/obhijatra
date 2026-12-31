// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package forms

import (
	"container/list"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/xform"
)

// Known reports whether the schema of a published version is in the cache.
func Known(version string) bool { return schemas.get(version) != nil }

func TestCache(t *testing.T) {
	c := &cache{limit: 10, at: map[string]*list.Element{}, order: list.New()}
	a, b := &xform.Schema{ID: "a"}, &xform.Schema{ID: "b"}
	c.put("a", a, 4)
	c.put("b", b, 4)
	c.put("a", b, 4) // already there
	if c.get("a") != a || c.get("b") != b || c.get("c") != nil || c.size != 8 {
		t.Errorf("%+v", c)
	}
	c.get("a")
	c.put("c", b, 4)
	if c.get("a") != a || c.get("b") != nil || c.get("c") != b || c.size != 8 {
		t.Error("the one used longest ago should go")
	}
	c.put("huge", a, 100)
	if c.get("huge") != a || c.order.Len() != 1 || len(c.at) != 1 || c.size != 100 {
		t.Error("a huge form should stay alone")
	}
	c.put("a", a, 4)
	if c.get("huge") != nil || c.get("a") != a || c.size != 4 {
		t.Error("a huge form should go when another is used")
	}
}
