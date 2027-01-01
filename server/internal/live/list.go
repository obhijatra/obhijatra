// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package live

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"

	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// pageSize is the number of items in a page of a list.
const pageSize = 50

// ListQuery asks for a page of the list of an interaction.
type ListQuery struct {
	Interaction string
	// Part is a question of a survey for texts. For a choice the list has the own words of participants.
	Part  string
	Sort  string
	Group string
	// State and Star are for hosts: waiting, shown or dismissed.
	State  string
	Star   bool
	Cursor string
	// After is the number of the page that is there. It gets nothing if that is the newest.
	After int64
}

// check says what is wrong with a query.
func (q ListQuery) check(to audience) (offset int, err error) {
	if !id.Valid(q.Interaction) {
		return 0, store.ErrNotFound
	}
	if q.Sort != "" && oneOf("sort", q.Sort, "new", "old", "liked") != nil && (to != screens || q.Sort != starred) {
		return 0, wrong("sort", "choice")
	}
	if to != hosts && (q.State != "" || q.Star) || oneOf("state", q.State, "", "waiting", "shown", "dismissed") != nil {
		return 0, wrong("state", "choice")
	}
	if q.Cursor != "" {
		if offset, err = strconv.Atoi(q.Cursor); err != nil || offset < 0 || offset > maxItems {
			return 0, wrong("cursor", "cursor_invalid")
		}
	}
	return offset, nil
}

// list returns a page of items as JSON, or nothing if the page has the newest.
func (h *hub) list(ctx context.Context, to audience, q ListQuery) ([]byte, error) {
	offset, err := q.check(to)
	if err != nil {
		return nil, err
	}
	h.mu.Lock()
	i := h.find(q.Interaction)
	if i == nil {
		h.mu.Unlock()
		return nil, store.ErrNotFound
	}
	seen := h.render(i, to, h.s.Site.Clock.Ms())
	revs := h.changed[i.ID]
	blocked := h.blocked
	h.mu.Unlock()
	if seen == nil {
		return nil, store.ErrNotFound
	}
	changed := revs.shown
	if to == hosts {
		changed = revs.hosts
	}
	if q.After > 0 && q.After == changed {
		return nil, nil
	}
	if to != hosts && (seen.Totals == nil || seen.Totals.Few || seen.Results == "hidden" || seen.Totals.Parts[q.Part].Few) {
		return pack(List{Changed: changed, Items: []Item{}}), nil
	}
	if q.Sort == starred && i.content.Sort != starred {
		return nil, wrong("sort", "choice") // what hosts mark is theirs, unless they want it on the screen
	}
	if q.Group != "" && !slices.ContainsFunc(slices.Concat(i.content.Groups, i.content.Labels), func(l Label) bool { return l.ID == q.Group }) {
		return nil, wrong("group", "invalid")
	}
	key := fmt.Sprintf("%v|%+v", to, ListQuery{q.Interaction, q.Part, q.Sort, q.Group, q.State, q.Star, strconv.Itoa(offset), 0})
	// One after another: a thousand phones that ask at once get what the first one made.
	h.listing.Lock()
	defer h.listing.Unlock()
	if have, ok := h.lists[key]; ok && have.changed == changed {
		return have.body, nil
	}
	out := List{Changed: changed, Items: []Item{}}
	err = h.s.Site.DB.Read(ctx, func(t *store.Tx) (err error) {
		if listed(i.Kind) {
			out.Items, err = h.items(t, i, to, q, offset)
		} else {
			out.Items, err = h.texts(t, i, to, q.Part, offset, blocked)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	if len(out.Items) > pageSize {
		out.Items, out.Next = out.Items[:pageSize], strconv.Itoa(offset+pageSize)
	}
	if len(h.lists) >= maxLists {
		clear(h.lists)
	}
	body := pack(out)
	h.lists[key] = readyList{changed, body}
	return body, nil
}

func (h *hub) items(t *store.Tx, i *interaction, to audience, q ListQuery, offset int) ([]Item, error) {
	ask := store.LiveItemQuery{Interaction: i.ID, States: []string{"shown", "answered"}, Star: q.Star, Sort: q.Sort, Limit: pageSize + 1, Offset: offset}
	if ask.Sort == "" {
		ask.Sort = or(i.content.Sort, "liked")
	}
	if ask.Sort == starred {
		ask.Sort, ask.Star = "new", ask.Star || to == screens
	}
	if i.Kind == Questions {
		ask.Label = q.Group
	} else {
		ask.Group = q.Group
	}
	if to == hosts {
		switch q.State {
		case "":
			ask.States = append(ask.States, "waiting")
		case "waiting":
			ask.States, ask.Replies = []string{"waiting"}, true
		case "dismissed":
			ask.States = []string{"dismissed"}
		}
	}
	ms, err := t.LiveItems(ask)
	if err != nil {
		return nil, err
	}
	out, at, ids := make([]Item, len(ms)), map[string]int{}, make([]string, len(ms))
	for n, m := range ms {
		out[n], at[m.ID], ids[n] = h.item(i, m, to), n, m.ID
	}
	if i.Kind != Questions {
		return out, nil
	}
	rs, err := t.LiveReplies(ids)
	for _, r := range rs {
		if to == hosts || r.State == "shown" && !r.Private {
			it := &out[at[r.Parent]]
			it.Replies = append(it.Replies, reply(r, to))
		}
	}
	return out, err
}

// texts lists what participants wrote in a poll that has no items, without names. Their order is another one
// for each question and says nothing, so that nobody can tell which texts are from the same person.
func (h *hub) texts(t *store.Tx, i *interaction, to audience, part string, offset int, blocked Blocked) ([]Item, error) {
	out := []Item{}
	kind := i.Kind
	if part != "" {
		p, _ := i.content.part(part)
		kind = p.Kind
	}
	// The own words of participants in a choice are for hosts only.
	if kind != Text && (kind != Choice || to != hosts) || i.kept != nil {
		return out, nil
	}
	as, err := t.LiveAnswers(i.ID, "")
	if err != nil {
		return nil, err
	}
	place := make(map[string]string, len(as))
	for _, a := range as {
		place[a.Person] = string(mac(h.s.macKey, i.ID+"|"+part, a.Person))
	}
	slices.SortFunc(as, func(a, b store.LiveAnswer) int { return cmp.Compare(place[a.Person], place[b.Person]) })
	vs, err := values(as)
	if err != nil {
		return nil, err
	}
	for _, v := range vs {
		if part != "" {
			v = v.Parts[part]
		}
		text := v.Text
		if kind == Choice {
			text = v.Other
		}
		held := blocked.In(text)
		if text == "" || held && to != hosts {
			continue
		}
		if offset--; offset >= 0 {
			continue
		}
		if out = append(out, Item{Text: text, Held: held}); len(out) > pageSize {
			break
		}
	}
	return out, nil
}
