// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package osp

import (
	"compress/gzip"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/data"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

const (
	defaultItems = 500
	maxItems     = 1000
	// pageBytes ends a page. A slow connection then loses little when it breaks.
	pageBytes = 256 << 10
	// batch is how many changes are looked up at a time.
	batch = 100
	// maxScan ends a page after this many changes, even if none concerned the device.
	maxScan = 5000
	// messageDays is how long messages are part of a complete state.
	messageDays = 90
)

// stage is a part of a complete state. They are sent in this order: a form comes after the lists
// and rows it needs, so that nobody fills it in with half a list.
type stage int

const (
	following stage = iota
	stageSite
	stageAccount
	stageProjects
	stageLists
	stageRows
	stageForms
	stageRecords
	stageMessages
	// The two parts of catching up on lists that a form has begun to use. In the middle of a complete state
	// they come before the forms that are still to be sent; see cursor.Forms.
	fillLists
	fillRows
)

type page struct {
	V      int    `json:"v"`
	Site   string `json:"site"`
	Device string `json:"device"`
	Reset  bool   `json:"reset"`
	More   bool   `json:"more"`
	Cursor string `json:"cursor"`
	Time   int64  `json:"time"`
	Items  []item `json:"items"`
}

type item struct {
	Kind string          `json:"kind"`
	ID   string          `json:"id"`
	Op   string          `json:"op"`
	Data json.RawMessage `json:"data,omitempty"`
}

// pull sends what the device may see and has not seen (contract, section 4).
func (s *Server) pull(r *request) error {
	q := r.URL.Query()
	limit := defaultItems
	if v := q.Get("limit"); v != "" {
		var err error
		if limit, err = strconv.Atoi(v); err != nil || limit < 1 || limit > maxItems {
			return problem{Status: http.StatusBadRequest, Code: "limit_invalid"}
		}
	}
	p := puller{s: s, r: r}
	read := func(t *store.Tx) error {
		p.t = t
		if err := p.chooseKey(q.Get("cursor")); err != nil {
			return err
		}
		err := p.build(q.Get("cursor"), limit, false)
		if errors.Is(err, errAgain) {
			err = p.build("", limit, true)
		}
		return err
	}
	err := s.Site.DB.Read(r.Context(), read)
	if errors.Is(err, errOlder) {
		if err = s.foundOlder(r.Context(), p.cur); err == nil {
			err = s.Site.DB.Read(r.Context(), read)
		}
	}
	if err != nil {
		return err
	}
	// Saved before the device sees the first page signed with its new key, since it then forgets the old one.
	if len(p.undelivered)+len(p.received) > 0 || p.signer.KID() != r.device.SignKID {
		err := s.Site.DB.Write(r.Context(), func(t *store.Tx) error {
			if err := t.SetSignKey(r.device.ID, p.signer.KID()); err != nil {
				return err
			}
			for _, id := range p.undelivered {
				if err := t.CommandDelivered(id, p.now); err != nil {
					return err
				}
			}
			for _, id := range p.received {
				if err := t.MessageReceived(id, p.account.ID, p.now); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	if start := s.start.Load(); start != nil {
		p.cur.Start = *start
	}
	out := page{V: 1, Site: s.Site.ID, Device: r.device.ID, Reset: p.reset, More: p.more, Time: p.now, Items: p.items}
	if out.Cursor, err = s.writeCursor(r.device.ID, p.cur); err != nil {
		return err
	}
	return s.sendPage(r, out, p.signer)
}

// chooseKey finds the key to sign the page with.
func (p *puller) chooseKey(cursor string) (err error) {
	p.signer, err = p.s.trusted(p.t, p.r, cursor)
	return err
}

// trusted returns the newest key that the device trusts: the one noted for it, or the one that its cursor
// shows it to have. From then on it gets nothing signed with an older one.
func (s *Server) trusted(t *store.Tx, r *request, text string) (signer *crypto.Signer, err error) {
	if r.device, err = t.Device(r.device.ID); err != nil {
		return nil, err
	}
	if r.keys, err = s.Site.SignKeys(t); err != nil {
		return nil, err
	}
	if c, err := s.readCursor(r.device.ID, text); err == nil {
		return r.keys.For(r.device.SignKID, c.Key), nil
	}
	return r.signer(), nil
}

// pullWipe answers a device that was revoked, or whose person was: it hears nothing but an open order
// to wipe itself. The cursor comes back exactly as it was sent, so nothing is missed if the account
// opens again.
func (s *Server) pullWipe(r *request) error {
	out := page{V: 1, Site: s.Site.ID, Device: r.device.ID, Cursor: r.URL.Query().Get("cursor"), Time: s.Site.Clock.Ms(), Items: []item{}}
	var wipe store.Command
	var signer *crypto.Signer
	err := s.Site.DB.Read(r.Context(), func(t *store.Tx) (err error) {
		if signer, err = s.trusted(t, r, out.Cursor); err != nil {
			return err
		}
		cs, err := t.PendingCommands(r.device.ID)
		for _, c := range cs {
			if c.Type == commandWipe {
				wipe = c
			}
		}
		return err
	})
	if err != nil {
		return err
	}
	if wipe.ID == "" {
		return unauthorised(r.cut)
	}
	i, err := commandItem(wipe)
	if err != nil {
		return err
	}
	out.Items = append(out.Items, i)
	if wipe.DeliveredAt == 0 || signer.KID() != r.device.SignKID {
		err := s.Site.DB.Write(r.Context(), func(t *store.Tx) error {
			return errors.Join(t.SetSignKey(r.device.ID, signer.KID()), t.CommandDelivered(wipe.ID, out.Time))
		})
		if err != nil {
			return err
		}
	}
	return s.sendPage(r, out, signer)
}

func commandItem(c store.Command) (item, error) {
	data := map[string]any{}
	if err := json.Unmarshal(c.Payload, &data); err != nil {
		return item{}, err
	}
	data["type"] = c.Type
	b, err := json.Marshal(data)
	return item{Kind: "command", ID: c.ID, Op: "put", Data: b}, err
}

func (s *Server) sendPage(r *request, out page, signer *crypto.Signer) error {
	body, err := json.Marshal(out)
	if err != nil {
		return err
	}
	sig, err := signer.Sign(crypto.KindPage, map[string]any{"sha256": crypto.Hex(body), "j": r.claims.J, "device": r.device.ID, "iat": out.Time})
	if err != nil {
		return err
	}
	h := r.w.Header()
	h.Set("Obhijatra-Page", sig)
	h.Set("Content-Type", "application/json; charset=utf-8")
	h.Set("Vary", "Accept-Encoding")
	if accept := r.Header.Get("Accept-Encoding"); len(body) < 1024 || !strings.Contains(accept, "gzip") || strings.Contains(accept, "gzip;q=0") {
		_, _ = r.w.Write(body) // a device that is gone by now asks again
		return nil
	}
	h.Set("Content-Encoding", "gzip")
	z := gzip.NewWriter(r.w)
	_, _ = z.Write(body)
	_ = z.Close()
	return nil
}

// errAgain means that the cursor no longer fits, and the device must start from the beginning.
var errAgain = errors.New("start again")

// puller builds one page from one snapshot of the database.
type puller struct {
	s   *Server
	r   *request
	t   *store.Tx
	now int64
	// signer signs the page: with the key the device trusts.
	signer *crypto.Signer

	who      authz.Principal
	account  store.Account
	reach    store.Reach
	projects []store.DeviceProject
	active   map[string]bool
	head     int64
	// visible caches the lists the person may see.
	visible *listSet

	cur         cursor
	reset, more bool
	undelivered []string
	// received are the messages that this request shows the device to have.
	received []string
	limit    int
	size     int
	items    []item
	sent     map[string]bool
	// ahead are the rows that this page may still ask for, in their order. read are those of them that were
	// read last, and rows their items; see row.
	ahead []string
	read  map[string]bool
	rows  map[string]json.RawMessage
}

func (p *puller) build(text string, limit int, again bool) error {
	p.now, p.limit, p.size, p.items, p.sent, p.visible, p.undelivered, p.received = p.s.Site.Clock.Ms(), limit, 0, []item{}, map[string]bool{}, nil, nil, nil
	if err := p.person(); err != nil {
		return err
	}
	if err := p.start(text, again); err != nil {
		return err
	}
	if err := p.commands(); err != nil {
		return err
	}
	return p.fillPage()
}

// person reads the person's rights again, in the same snapshot as everything on the page.
func (p *puller) person() (err error) {
	if p.account, err = p.t.Account(p.r.device.Account); err != nil {
		return err
	}
	if p.who, err = p.t.Principal(p.account, p.now); err != nil {
		return err
	}
	p.who.Kind, p.who.Device = "device", p.r.device.ID
	ids, all := authz.Projects(p.who)
	if p.projects, err = p.t.DeviceProjects(ids, all); err != nil {
		return err
	}
	p.reach = store.Reach{Account: p.account.ID}
	p.active = map[string]bool{}
	for _, x := range p.projects {
		if x.Active {
			p.active[x.ID] = true
			p.reach.Projects = append(p.reach.Projects, x.ID)
		}
	}
	slices.Sort(p.reach.Projects)
	return nil
}

// start finds the place the device is at, or the beginning.
func (p *puller) start(text string, again bool) (err error) {
	if p.head, err = p.t.ChangeHead(); err != nil {
		return err
	}
	all, err := epochs(p.t)
	var floor int64
	if err := errors.Join(err, p.t.Setting(floorKey, &floor)); err != nil {
		return err
	}
	epoch := all[len(all)-1]
	may, err := rights(p.who, p.account.PermVersion, p.projects)
	if err != nil {
		return err
	}
	if !again {
		p.cur, err = p.s.readCursor(p.r.device.ID, text)
		if err == nil {
			if older, err := p.older(p.cur, all); err != nil {
				return err
			} else if older {
				return errOlder
			}
		}
		again = err != nil || p.cur.Rights != may || p.cur.Epoch != epoch || p.cur.Seq > p.head || p.cur.Seq < floor
	}
	if p.reset = again; again {
		// The changes made while the complete state is being sent all have a higher number, and follow it.
		p.cur = cursor{Seq: p.head, Rights: may, Epoch: epoch, Stage: stageSite}
	}
	p.cur.Key = p.signer.KID()
	if p.cur.Stage != following {
		return nil
	}
	// A device asks for what comes after the page that it has saved. So it has all that came before.
	p.received, err = p.t.NewlyReceived(p.reach, p.cur.Seq, p.messagesFrom())
	return err
}

// messagesFrom is the time after which messages are part of a complete state.
func (p *puller) messagesFrom() int64 { return p.now - messageDays*24*time.Hour.Milliseconds() }

// commands puts every order the device has not reported on at the top, on every page, until it has.
// They come on top of the limit, so they can never stop the rest.
func (p *puller) commands() error {
	cs, err := p.t.PendingCommands(p.r.device.ID)
	if err != nil {
		return err
	}
	for _, c := range cs {
		i, err := commandItem(c)
		if err != nil {
			return err
		}
		p.add(i)
		if c.DeliveredAt == 0 {
			p.undelivered = append(p.undelivered, c.ID)
		}
	}
	p.limit += len(cs)
	return nil
}

func (p *puller) full() bool { return len(p.items) >= p.limit || p.size >= pageBytes }

func (p *puller) put(kind, id string, data any) error {
	raw, ok := data.(json.RawMessage)
	if !ok {
		b, err := json.Marshal(data)
		if err != nil {
			return err
		}
		raw = b
	}
	p.add(item{Kind: kind, ID: id, Op: "put", Data: raw})
	return nil
}

func (p *puller) add(i item) {
	p.items = append(p.items, i)
	p.size += len(i.Data) + len(i.ID) + 50
	p.sent[i.Kind+"|"+i.ID] = true
}

func (p *puller) fillPage() error {
	for scanned := 0; ; {
		if p.full() || scanned >= maxScan {
			p.more = true
			return nil
		}
		// Somebody may have published a form with another list since the lists were sent.
		if p.cur.Stage == following || p.cur.Stage == stageForms {
			if busy, err := p.checkLists(); err != nil {
				return err
			} else if busy {
				continue
			}
		}
		if p.cur.Stage != following {
			if err := p.send(); err != nil {
				return err
			}
			continue
		}
		n, end, err := p.follow()
		if err != nil || end {
			p.more = false
			return err
		}
		scanned += n
	}
}

// send adds the next objects of the present stage, and moves on when it has no more.
func (p *puller) send() error {
	ids, end, err := p.next()
	if err != nil {
		return err
	}
	for _, id := range ids {
		if p.full() {
			return nil
		}
		if err := p.sendOne(id); err != nil {
			return err
		}
		p.cur.After = id
	}
	if !end {
		return nil
	}
	p.cur.After = ""
	switch p.cur.Stage {
	case stageMessages:
		p.cur.Stage = following
	case fillRows:
		p.cur.hold(union(p.cur.Lists, p.cur.Fill))
		p.cur.Stage, p.cur.Fill = following, nil
		if p.cur.Forms != nil {
			p.cur.Stage, p.cur.After, p.cur.Forms = stageForms, *p.cur.Forms, nil
		}
	default:
		p.cur.Stage++
	}
	return nil
}

// next lists the IDs of the present stage that follow the last one sent, in the order of the IDs.
// An object added meanwhile with a lower ID is not lost: its change comes after the last stage.
func (p *puller) next() (ids []string, end bool, err error) {
	// All that still fits on the page at once: with several lists, each query sorts them all.
	room := p.limit - len(p.items)
	switch p.cur.Stage {
	case stageSite:
		return []string{p.s.Site.ID}, true, nil
	case stageAccount:
		return []string{p.account.ID}, true, nil
	case stageProjects:
		return p.rest(p.reach.Projects), true, nil
	case stageForms:
		if ids, err = p.forms(); err != nil {
			return nil, false, err
		}
		return p.rest(ids), true, nil
	case stageLists, fillLists:
		lists, err := p.sending()
		return p.rest(lists), true, err
	case stageRows, fillRows:
		lists, err := p.sending()
		if err != nil || len(lists) == 0 {
			return nil, true, err
		}
		ids, err = p.s.Lists.RowsFor(p.t, p.who, lists, p.cur.After, room)
		p.ahead, p.read = ids, nil
		return ids, len(ids) < room, err
	case stageRecords:
		ids, err = p.t.OwnSubmissions(p.account.ID, p.cur.After, room)
		return ids, len(ids) < room, err
	case stageMessages:
		ms, err := p.t.DeviceMessages(p.reach, p.messagesFrom(), p.cur.After, "", room)
		for _, m := range ms {
			ids = append(ids, m.ID)
		}
		return ids, len(ids) < room, err
	}
	return nil, false, errAgain
}

func (p *puller) rest(ids []string) []string {
	i, found := slices.BinarySearch(ids, p.cur.After)
	if found {
		i++
	}
	return ids[i:]
}

// sending returns the lists the present stage is about, without those taken away meanwhile.
func (p *puller) sending() (listSet, error) {
	visible, err := p.lists()
	if err != nil {
		return nil, err
	}
	if p.cur.Fill != nil {
		return visible.both(p.cur.Fill), nil
	}
	if p.cur.Stage == stageLists && p.cur.After == "" {
		p.cur.hold(visible)
	}
	held, ok := p.cur.held(visible)
	if !ok {
		return nil, errAgain
	}
	return visible.both(held), nil
}

func (p *puller) sendOne(id string) error {
	var data any
	ok := true
	var err error
	switch p.cur.Stage {
	case stageSite:
		data, err = p.site()
	case stageAccount:
		data = p.accountItem()
	case stageProjects:
		data = p.projectItem(id)
	case stageForms:
		data, ok, err = p.s.Forms.ForDevice(p.t, p.who, id)
	case stageLists, fillLists:
		data, err = p.s.Lists.ListForDevice(p.t, id)
	case stageRows, fillRows:
		var row json.RawMessage
		row, _, err = p.row(id)
		data, ok = row, row != nil
	case stageRecords:
		data, ok, err = p.record(id)
	case stageMessages:
		data, ok, err = p.message(id)
	}
	if errors.Is(err, store.ErrNotFound) || err == nil && !ok {
		return nil
	}
	if err != nil {
		return err
	}
	return p.put(p.cur.Stage.kind(), id, data)
}

// rowsAtOnce is how many rows are read together. A page has hundreds, and to ask for each by itself took
// most of its time. A row can be as large as entities.MaxRow, so not all of a page are read at once.
const rowsAtOnce = 50

// row returns the item of a row, which is nil when the person may not have it any more. known is false when
// their devices can never have had it.
func (p *puller) row(id string) (data json.RawMessage, known bool, err error) {
	if !p.read[id] {
		ids := []string{id}
		if i := slices.Index(p.ahead, id); i >= 0 {
			ids = p.ahead[i:min(i+rowsAtOnce, len(p.ahead))]
		}
		if p.rows, err = p.s.Lists.RowsForDevice(p.t, p.who, ids); err != nil {
			return nil, false, err
		}
		p.read = make(map[string]bool, len(ids))
		for _, id := range ids {
			p.read[id] = true
		}
	}
	data, known = p.rows[id]
	return data, known, nil
}

func (g stage) kind() string {
	switch g {
	case stageSite:
		return "site"
	case stageAccount:
		return "account"
	case stageProjects:
		return "project"
	case stageForms:
		return "form"
	case stageLists, fillLists:
		return "list"
	case stageRows, fillRows:
		return "entity"
	case stageRecords:
		return "submission"
	}
	return "message"
}

// checkLists compares the lists the person may see with those the device has, whenever a form or a
// list has changed. Rows of a list that a form begins to use are old, so no change announces them.
// busy means that the page has to be looked at again.
func (p *puller) checkLists() (busy bool, err error) {
	changed, err := p.t.ChangedSince(p.cur.Seq, "form", "list")
	if err != nil || !changed {
		return false, err
	}
	visible, err := p.lists()
	if err != nil {
		return false, err
	}
	held, ok := p.cur.held(visible)
	if !ok {
		return false, errAgain
	}
	for _, gone := range held.without(visible) {
		if p.full() {
			return true, nil
		}
		p.add(item{Kind: "list", ID: gone, Op: "delete"})
		p.cur.hold(p.cur.Lists.without(listSet{gone}))
	}
	fresh := visible.without(held)
	if len(fresh) == 0 {
		return false, nil
	}
	if len(fresh) > maxLists {
		return false, errAgain
	}
	if after := p.cur.After; p.cur.Stage == stageForms {
		p.cur.Forms = &after
	}
	p.cur.Fill, p.cur.Stage, p.cur.After = fresh, fillLists, ""
	return true, nil
}

// follow adds the next changes. n is how many were looked at; end means that there are no more.
func (p *puller) follow() (n int, end bool, err error) {
	cs, err := p.t.Changes(p.reach, p.cur.Seq, batch)
	if err != nil {
		return 0, false, err
	}
	var rows []string
	for _, c := range cs {
		if c.Kind == "entity" {
			rows = append(rows, c.Object)
		}
	}
	p.ahead, p.read = rows, nil
	listOf, err := p.t.RowLists(rows)
	if err != nil {
		return 0, false, err
	}
	for i, c := range cs {
		if p.full() {
			return i, false, nil
		}
		if !p.sent[c.Kind+"|"+c.Object] {
			if err := p.change(c, listOf[c.Object]); err != nil {
				return i, false, err
			}
		}
		p.cur.Seq = c.Seq
	}
	if len(cs) < batch {
		p.cur.Seq = p.head
		return len(cs), true, nil
	}
	return len(cs), false, nil
}

// change adds the present state of one changed object, or that it is gone for this person.
func (p *puller) change(c store.Change, list string) (err error) {
	if c.Project != "" && c.Account == "" && !p.active[c.Project] {
		// Closing a project starts its devices again, which takes everything in it away.
		return nil
	}
	var data any
	ok := c.Op == "put"
	switch c.Kind {
	case "site":
		data, err = p.site()
	case "account":
		if c.Object != p.account.ID {
			return nil
		}
		data = p.accountItem()
	case "project":
		if !p.active[c.Object] {
			return nil
		}
		data = p.projectItem(c.Object)
	case "form":
		if ok {
			data, ok, err = p.s.Forms.ForDevice(p.t, p.who, c.Object)
		}
	case "list":
		// Lists taken away were dealt with in checkLists.
		if held, err := p.has(c.Object); err != nil || !held {
			return err
		}
		data, err = p.s.Lists.ListForDevice(p.t, c.Object)
	case "entity":
		if list != "" {
			if held, err := p.has(list); err != nil || !held {
				return err
			}
		}
		row, known, err := p.row(c.Object)
		if err != nil || !known {
			return err
		}
		data, ok = row, row != nil
	case "submission":
		if ok {
			data, ok, err = p.record(c.Object)
		}
	case "message":
		if ok {
			if data, ok, err = p.message(c.Object); err == nil && !ok {
				return nil // for others in the project
			}
		}
	default:
		return nil
	}
	if errors.Is(err, store.ErrNotFound) {
		ok, err = false, nil
	}
	if err != nil {
		return err
	}
	if !ok {
		p.add(item{Kind: c.Kind, ID: c.Object, Op: "delete"})
		return nil
	}
	return p.put(c.Kind, c.Object, data)
}

// has reports whether the device has a list.
func (p *puller) has(list string) (bool, error) {
	if p.cur.Many == "" {
		return p.cur.Lists.has(list), nil
	}
	visible, err := p.lists()
	return visible.has(list), err
}

func (p *puller) forms() ([]string, error) {
	ids, err := p.s.Forms.VisibleTo(p.t, p.who)
	if err != nil {
		return nil, err
	}
	in, err := p.t.FormProjects(ids)
	return p.open(ids, in), err
}

// lists returns the lists the person may see, in projects that are open.
func (p *puller) lists() (listSet, error) {
	if p.visible != nil {
		return *p.visible, nil
	}
	forms, err := p.forms()
	if err != nil {
		return nil, err
	}
	ids, err := p.s.Lists.VisibleLists(p.t, p.who, forms)
	if err != nil {
		return nil, err
	}
	in, err := p.t.ListProjects(ids)
	if err != nil {
		return nil, err
	}
	l := listSet(p.open(ids, in))
	p.visible = &l
	return l, nil
}

// open sorts IDs and leaves out those in archived projects.
func (p *puller) open(ids []string, project map[string]string) []string {
	out := []string{}
	for _, id := range ids {
		if p.active[project[id]] {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func (p *puller) site() (any, error) {
	st := p.s.Site.Settings()
	d, err := p.s.Site.Descriptor(p.r.keys, p.signer)
	p.cur.Key = p.r.keys.Current.KID()
	return map[string]any{"name": st.Name, "languages": st.Languages, "policy": st.Policy, "descriptor": d}, err
}

func (p *puller) accountItem() any {
	props := p.account.Properties
	if props == nil {
		props = map[string]string{}
	}
	return map[string]any{"id": p.account.ID, "name": p.account.Name, "capabilities": authz.Caps(p.who, ""), "properties": props}
}

func (p *puller) projectItem(id string) any {
	i := slices.IndexFunc(p.projects, func(x store.DeviceProject) bool { return x.ID == id })
	x := p.projects[i]
	return map[string]any{"name": x.Name, "description": x.Description, "colour": x.Colour, "capabilities": authz.Caps(p.who, id)}
}

// record is the state of one of the person's own records.
func (p *puller) record(id string) (any, bool, error) {
	x, ok, err := p.s.Records.ForDevice(p.t, p.who, id)
	if err != nil || !ok {
		return nil, false, err
	}
	settled, err := p.s.Lists.Settled(p.t, id)
	if x.Lists = data.ListsWaiting; settled {
		x.Lists = data.ListsDone
	}
	return x, true, err
}

func (p *puller) message(id string) (any, bool, error) {
	ms, err := p.t.DeviceMessages(p.reach, 0, "", id, 1)
	if err != nil || len(ms) == 0 {
		return nil, false, err
	}
	m := ms[0]
	return map[string]any{"title": m.Title, "body": m.Body, "from": m.From, "at": m.At}, true, nil
}
