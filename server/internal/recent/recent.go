// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Package recent keeps a small value per key in memory for the keys used most recently. It never
// grows beyond a fixed number of keys, so visitors who invent new ones cannot fill the memory.
package recent

import (
	"container/list"
	"sync"
)

// Map holds at most a fixed number of keys. The one that was not used for longest goes first.
type Map[V any] struct {
	max   int
	mu    sync.Mutex
	keys  map[string]*list.Element
	order *list.List // newest at the front
}

type entry[V any] struct {
	key   string
	value V
}

// New returns a map for at most max keys.
func New[V any](max int) *Map[V] {
	return &Map[V]{max: max, keys: map[string]*list.Element{}, order: list.New()}
}

// Get returns the value of key, or the zero value.
func (m *Map[V]) Get(key string) (v V) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if e := m.keys[key]; e != nil {
		return e.Value.(*entry[V]).value
	}
	return v
}

// Change lets fn change the value of key while nobody else can. A new key starts with the zero value.
func (m *Map[V]) Change(key string, fn func(*V)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e := m.keys[key]
	if e == nil {
		if len(m.keys) >= m.max {
			m.drop(m.order.Back())
		}
		e = m.order.PushFront(&entry[V]{key: key})
		m.keys[key] = e
	}
	m.order.MoveToFront(e)
	fn(&e.Value.(*entry[V]).value)
}

// Take removes key and returns its value, or the zero value.
func (m *Map[V]) Take(key string) (v V) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if e := m.keys[key]; e != nil {
		v = e.Value.(*entry[V]).value
		m.drop(e)
	}
	return v
}

// Forget removes key.
func (m *Map[V]) Forget(key string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if e := m.keys[key]; e != nil {
		m.drop(e)
	}
}

// Len returns how many keys there are.
func (m *Map[V]) Len() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.keys)
}

func (m *Map[V]) drop(e *list.Element) {
	delete(m.keys, e.Value.(*entry[V]).key)
	m.order.Remove(e)
}
