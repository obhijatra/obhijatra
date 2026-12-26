// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package osp

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// cursor is a device's place in what it may see. The device keeps it without understanding it, and
// it comes back signed by us, so the server stores nothing per device.
type cursor struct {
	// Seq is the last change the device has been told of.
	Seq int64 `json:"s"`
	// Rights stands for everything the person was allowed to see. When it changes, the device
	// starts again.
	Rights string `json:"r"`
	// Epoch changes when the database is restored from a backup and old numbers mean nothing.
	Epoch string `json:"e,omitempty"`
	// Start names the start of the server after which this was made; see restore.go.
	Start string `json:"b,omitempty"`
	// Stage is the part of a complete state being sent, and After the last object sent of it.
	// Stage 0 means that the device has everything and follows the changes.
	Stage stage  `json:"g,omitempty"`
	After string `json:"a,omitempty"`
	// Lists are the shared lists whose rows the device has. Many stands for them when there are more
	// than maxLists; the device then starts again when any list is added or taken away.
	Lists listSet `json:"l,omitempty"`
	Many  string  `json:"m,omitempty"`
	// Key is the newest of the server's signing keys that the device trusts once it has this cursor: the
	// one that signed the page, or a newer one that the page told of. The database notes the same, but
	// may be put back to a time when the device knew only an older key.
	Key string `json:"k,omitempty"`
	// Fill are lists the device needs since a form began to use them, and is getting now.
	Fill listSet `json:"f,omitempty"`
	// Forms is the last form sent of a complete state, or empty, while Fill is sent in the middle of it.
	// The other forms follow after that.
	Forms *string `json:"o,omitempty"`
}

// maxLists keeps the cursor short enough for a web address.
const maxLists = 100

var errCursor = errors.New("cursor is not ours")

func (s *Server) cursorSum(device string, b []byte) []byte {
	h := hmac.New(sha256.New, s.Site.Keys.MAC("osp-cursor"))
	_, _ = h.Write([]byte(device + "|"))
	_, _ = h.Write(b)
	return h.Sum(nil)[:16]
}

func (s *Server) writeCursor(device string, c cursor) (string, error) {
	b, err := json.Marshal(c)
	if err != nil {
		return "", err
	}
	return b64.EncodeToString(append(s.cursorSum(device, b), b...)), nil
}

func (s *Server) readCursor(device, text string) (c cursor, err error) {
	b, err := b64.DecodeString(text)
	if err != nil || len(b) < 16 || !hmac.Equal(b[:16], s.cursorSum(device, b[16:])) {
		return c, errCursor
	}
	return c, json.Unmarshal(b[16:], &c)
}

// listSet is a sorted set of list IDs, written with 16 bytes for each.
type listSet []string

// MarshalJSON writes the IDs as one base64url text.
func (l listSet) MarshalJSON() ([]byte, error) {
	var b []byte
	for _, v := range l {
		x, err := hex.DecodeString(strings.ReplaceAll(v, "-", ""))
		if err != nil || len(x) != 16 {
			return nil, errors.New("list ID is not a UUID")
		}
		b = append(b, x...)
	}
	return json.Marshal(b64.EncodeToString(b))
}

// UnmarshalJSON reverses MarshalJSON.
func (l *listSet) UnmarshalJSON(j []byte) error {
	var text string
	if err := json.Unmarshal(j, &text); err != nil {
		return err
	}
	b, err := b64.DecodeString(text)
	if err != nil || len(b)%16 != 0 {
		return errCursor
	}
	*l = nil
	for ; len(b) > 0; b = b[16:] {
		h := hex.EncodeToString(b[:16])
		*l = append(*l, h[:8]+"-"+h[8:12]+"-"+h[12:16]+"-"+h[16:20]+"-"+h[20:])
	}
	return nil
}

func (l listSet) has(v string) bool {
	_, ok := slices.BinarySearch(l, v)
	return ok
}

// without returns what is in l and not in m.
func (l listSet) without(m listSet) listSet {
	return slices.DeleteFunc(slices.Clone(l), m.has)
}

// both returns what is in l and in m.
func (l listSet) both(m listSet) listSet {
	return slices.DeleteFunc(slices.Clone(l), func(v string) bool { return !m.has(v) })
}

func union(a, b listSet) listSet {
	out := append(slices.Clone(a), b...)
	slices.Sort(out)
	return slices.Compact(out)
}

// rights condenses what decides which objects a person may see: their grants as they are now, with
// expired ones gone, their properties, and which of their projects are closed.
func rights(who authz.Principal, version int64, projects []store.DeviceProject) (string, error) {
	var closed []string
	for _, p := range projects {
		if !p.Active {
			closed = append(closed, p.ID)
		}
	}
	b, err := json.Marshal([]any{version, who.Grants, who.Properties, closed})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return b64.EncodeToString(sum[:12]), nil
}

// hold notes that the device has these lists.
func (c *cursor) hold(l listSet) {
	if c.Lists, c.Many = l, ""; len(l) > maxLists {
		c.Lists, c.Many = nil, l.sum()
	}
}

// held returns the lists the device has, out of those the person may see now or did before. ok is
// false when that cannot be told any more.
func (c *cursor) held(visible listSet) (l listSet, ok bool) {
	if c.Many == "" {
		return c.Lists, true
	}
	return visible, c.Many == visible.sum()
}

func (l listSet) sum() string {
	sum := sha256.Sum256([]byte(strings.Join(l, " ")))
	return b64.EncodeToString(sum[:12])
}
