// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package forms

import (
	"container/list"
	"sync"

	"github.com/obhijatra/obhijatra/server/internal/xform"
)

// schemas keeps the schemas of published versions that were used last. Every record that arrives
// needs one, and reading a long form from the database each time would be slow on a small server.
// Version IDs are unique everywhere, so one cache serves the whole program.
var schemas = &cache{limit: 16 << 20, at: map[string]*list.Element{}, order: list.New()}

type cache struct {
	mu    sync.Mutex
	limit int // bytes of stored schema; in memory they take a few times more
	size  int
	at    map[string]*list.Element
	order *list.List // last used first
}

type cached struct {
	id     string
	schema *xform.Schema
	size   int
}

func (c *cache) get(id string) *xform.Schema {
	c.mu.Lock()
	defer c.mu.Unlock()
	e := c.at[id]
	if e == nil {
		return nil
	}
	c.order.MoveToFront(e)
	return e.Value.(*cached).schema
}

func (c *cache) put(id string, s *xform.Schema, size int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.at[id] != nil {
		return
	}
	c.at[id] = c.order.PushFront(&cached{id, s, size})
	c.size += size
	// One form over the limit is still kept while it is the one in use.
	for c.size > c.limit && c.order.Len() > 1 {
		last := c.order.Remove(c.order.Back()).(*cached)
		delete(c.at, last.id)
		c.size -= last.size
	}
}
