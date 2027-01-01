// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package store

import (
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/id"
)

// ListSettings are a list's own settings.
type ListSettings struct {
	// Access says which rows people get who fill in forms but may not read lists: "all", "owner"
	// (rows assigned to them), "match" (rows whose Property equals the person's PersonProperty) or "both"
	// (rows for which either holds).
	Access         string `json:"access"`
	Property       string `json:"property"`
	PersonProperty string `json:"person_property"`
	// Several means that Property can hold several values, with spaces between: a row is for everybody whose
	// own value is one of them.
	Several bool `json:"several,omitempty"`
	// Approval makes the new rows of a record wait until the record is approved.
	Approval bool `json:"approval"`
	// Conflicts says which value counts when two people changed the same property without seeing each
	// other's change: "newest" (the one that arrived last) or "review" (the stored one, until a
	// person decides). The row is marked in both cases.
	Conflicts string `json:"conflicts"`
}

// several reports whether a property can hold several values.
func (s ListSettings) several(property string) bool { return s.Several && s.Property == property }

// DefaultListSettings are the settings of a new list.
func DefaultListSettings() ListSettings { return ListSettings{Access: "all", Conflicts: "newest"} }

// Rules returns the list's settings, with the usual value for anything never saved.
func (l List) Rules() (ListSettings, error) {
	s := DefaultListSettings()
	if len(l.Settings) == 0 {
		return s, nil
	}
	return s, json.Unmarshal(l.Settings, &s)
}

const listCols = `l.id, l.project_id, l.name, l.title, l.properties, l.settings, l.created_at, COALESCE(l.created_by, '')`

func scanList(scan func(...any) error) (List, error) {
	var l List
	var props, settings string
	if err := scan(&l.ID, &l.Project, &l.Name, &l.Title, &props, &settings, &l.CreatedAt, &l.CreatedBy); err != nil {
		return l, wrap(err)
	}
	l.Settings = json.RawMessage(settings)
	return l, json.Unmarshal([]byte(props), &l.Properties)
}

// LockLists makes this transaction the only one that changes lists and rows until it ends, so that
// what it reads next stays true. It holds the same lock as Changed, to which every such
// transaction comes in the end; taking it first means two of them can never wait for each other.
func (t *Tx) LockLists() error {
	_, err := t.Exec(`INSERT INTO counters (name, value) VALUES ('change', 0) ON CONFLICT (name) DO UPDATE SET value = counters.value`)
	return err
}

// CreateList adds a list. A taken name gives ErrConflict.
func (t *Tx) CreateList(l List) error {
	if err := CheckIDs(l.Name); err != nil {
		return err
	}
	_, err := t.Exec(`INSERT INTO lists (id, project_id, name, title, properties, settings, created_at, created_by)
		VALUES (?, ?, ?, ?, `+t.kind.JSONParam()+`, `+t.kind.JSONParam()+`, ?, ?)`,
		l.ID, l.Project, l.Name, l.Title, JSON(l.Properties), string(l.Settings), l.CreatedAt, null(l.CreatedBy))
	return err
}

// List returns one list.
func (t *Tx) List(id string) (List, error) {
	row := t.tx.QueryRowContext(t.ctx, t.kind.rebind(`SELECT `+listCols+` FROM lists l WHERE l.id = ? AND l.deleted_at IS NULL`), id)
	return scanList(row.Scan)
}

// AnyList returns one list, also a deleted one, and says whether it is.
func (t *Tx) AnyList(id string) (l List, deleted bool, err error) {
	row := t.tx.QueryRowContext(t.ctx, t.kind.rebind(`SELECT `+listCols+`, CASE WHEN l.deleted_at IS NULL THEN 0 ELSE 1 END FROM lists l WHERE l.id = ?`), id)
	l, err = scanList(func(into ...any) error { return row.Scan(append(into, &deleted)...) })
	return l, deleted, err
}

// Lists returns the lists of the given projects, or of every project, by title.
func (t *Tx) Lists(projects []string, all bool) ([]List, error) {
	out := []List{}
	q, args := `SELECT `+listCols+` FROM lists l JOIN projects p ON p.id = l.project_id WHERE l.deleted_at IS NULL AND p.deleted_at IS NULL`, []any(nil)
	if !all {
		if len(projects) == 0 {
			return out, nil
		}
		q += ` AND l.project_id IN (` + In(len(projects)) + `)`
		args = Args(projects)
	}
	err := t.Rows(q+` ORDER BY `+t.kind.Composed("l.title")+`, l.id`, args, func(scan func(...any) error) error {
		l, err := scanList(scan)
		out = append(out, l)
		return err
	})
	return out, err
}

// UpdateList saves a list's title, properties and settings.
func (t *Tx) UpdateList(l List) error {
	return t.MustChange(`UPDATE lists SET title = ?, properties = `+t.kind.JSONParam()+`, settings = `+t.kind.JSONParam()+` WHERE id = ? AND deleted_at IS NULL`,
		l.Title, JSON(l.Properties), string(l.Settings), l.ID)
}

// RemovedProperties returns the properties that were taken away while rows had values in them.
func (t *Tx) RemovedProperties(list string) (names []string, err error) {
	var v string
	if err := t.Row(`SELECT COALESCE(l.removed, '[]') FROM lists l WHERE l.id = ?`, []any{list}, &v); err != nil {
		return nil, err
	}
	return names, json.Unmarshal([]byte(v), &names)
}

// SetRemovedProperties replaces what RemovedProperties returns.
func (t *Tx) SetRemovedProperties(list string, names []string) error {
	return t.MustChange(`UPDATE lists SET removed = `+t.kind.JSONParam()+` WHERE id = ?`, JSON(names), list)
}

// DeleteList takes a list away. Its rows and their history stay in the database.
func (t *Tx) DeleteList(id string, now int64) error {
	return t.MustChange(`UPDATE lists SET deleted_at = ? WHERE id = ? AND deleted_at IS NULL`, now, id)
}

// ListCounts says how much a list holds.
type ListCounts struct {
	Rows, Conflicts, Held int64
	// Due are the waiting changes for which waiting is over, so that a person has to decide.
	Due int64
}

// ListCounts counts the rows, rows in conflict and waiting changes of the given lists.
func (t *Tx) ListCounts(lists []string, now int64) (map[string]ListCounts, error) {
	out := map[string]ListCounts{}
	if len(lists) == 0 {
		return out, nil
	}
	count := func(q string, set func(*ListCounts, int64), more ...any) error {
		return t.Rows(q, append(Args(lists), more...), func(scan func(...any) error) error {
			var id string
			var n int64
			err := scan(&id, &n)
			c := out[id]
			set(&c, n)
			out[id] = c
			return err
		})
	}
	in := ` IN (` + In(len(lists)) + `)`
	return out, errors.Join(
		count(`SELECT e.list_id, COUNT(*) FROM entities e WHERE e.list_id`+in+` AND e.deleted_at IS NULL GROUP BY e.list_id`,
			func(c *ListCounts, n int64) { c.Rows = n }),
		count(`SELECT e.list_id, COUNT(*) FROM entities e WHERE e.list_id`+in+` AND e.conflict = 1 AND e.deleted_at IS NULL GROUP BY e.list_id`,
			func(c *ListCounts, n int64) { c.Conflicts = n }),
		count(`SELECT h.list_id, COUNT(*) FROM entity_changes h WHERE h.list_id`+in+` AND `+heldShown+` GROUP BY h.list_id`,
			func(c *ListCounts, n int64) { c.Held = n }),
		count(`SELECT h.list_id, COUNT(*) FROM entity_changes h WHERE h.list_id`+in+` AND `+heldShown+` AND `+heldUntil+` <= ? GROUP BY h.list_id`,
			func(c *ListCounts, n int64) { c.Due = n }, now),
	)
}

// FormLists says which lists one version of a form reads (its attachments) and writes.
type FormLists struct {
	Form   string
	Name   string
	Reads  []string        // list IDs
	Writes json.RawMessage // the entity rules of the form's schema, or null
}

// FormLists describes the current and draft versions of a project's forms.
func (t *Tx) FormLists(project string) ([]FormLists, error) {
	rules, arg := t.kind.JSONText("v.schema", "entities")
	from := ` FROM forms f JOIN form_versions v ON v.form_id = f.id AND (v.id = f.current_version_id OR v.state = 'draft') `
	where := ` WHERE f.project_id = ? AND f.deleted_at IS NULL `
	var out []FormLists
	at := map[string]int{}
	err := t.Rows(`SELECT v.id, f.id, f.name, COALESCE(`+rules+`, 'null')`+from+where+` ORDER BY `+t.kind.Composed("f.name")+`, v.id`, []any{arg, project},
		func(scan func(...any) error) error {
			var version, writes string
			var f FormLists
			err := scan(&version, &f.Form, &f.Name, &writes)
			f.Writes = json.RawMessage(writes)
			at[version] = len(out)
			out = append(out, f)
			return err
		})
	if err != nil {
		return nil, err
	}
	return out, t.Rows(`SELECT ff.version_id, ff.list_id`+from+` JOIN form_files ff ON ff.version_id = v.id`+where+` AND ff.list_id IS NOT NULL`, []any{project},
		func(scan func(...any) error) error {
			var version, list string
			err := scan(&version, &list)
			if i, ok := at[version]; ok {
				out[i].Reads = append(out[i].Reads, list)
			}
			return err
		})
}

// ListsOfForms returns the lists that the current versions of these forms have as attachments.
func (t *Tx) ListsOfForms(forms []string) ([]string, error) {
	var out []string
	for chunk := range slices.Chunk(forms, 500) {
		err := t.Rows(`SELECT DISTINCT ff.list_id FROM forms f JOIN form_files ff ON ff.version_id = f.current_version_id
			JOIN lists l ON l.id = ff.list_id WHERE f.id IN (`+In(len(chunk))+`) AND l.deleted_at IS NULL`, Args(chunk),
			func(scan func(...any) error) error {
				var id string
				err := scan(&id)
				out = append(out, id)
				return err
			})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// ListInOpenForm reports whether this person could fill in a form that uses the list, provided they
// may send records in its project.
func (t *Tx) ListInOpenForm(list, account string) (bool, error) {
	var n int
	err := t.Row(`SELECT COUNT(*) FROM form_files ff JOIN forms f ON f.current_version_id = ff.version_id JOIN projects p ON p.id = f.project_id
		WHERE ff.list_id = ? AND f.deleted_at IS NULL AND f.status IN ('open', 'closing') AND p.status = 'active'
		AND (f.access = 'project' OR EXISTS (SELECT 1 FROM form_access a WHERE a.form_id = f.id AND a.account_id = ?))`, []any{list, account}, &n)
	return n > 0, err
}

// ProjectRightsChanged makes the devices of everyone with a role in a project, or on the whole site,
// ask again for everything they may see.
func (t *Tx) ProjectRightsChanged(project string) error {
	_, err := t.Exec(`UPDATE accounts SET perm_version = perm_version + 1
		WHERE id IN (SELECT g.account_id FROM grants g WHERE g.project_id = ? OR g.project_id IS NULL)`, project)
	return err
}

// RowMakers gives the names of those who made the rows of a list, by their IDs.
func (t *Tx) RowMakers(list string) (map[string]string, error) {
	out := map[string]string{}
	err := t.Rows(`SELECT id, name FROM accounts WHERE id IN (SELECT created_by FROM entities WHERE list_id = ?)`, []any{list}, func(scan func(...any) error) error {
		var id, name string
		err := scan(&id, &name)
		out[id] = name
		return err
	})
	return out, err
}

// Entity is a row of a list. Properties without a value are left out of Data.
type Entity struct {
	// ID is the row's ID in forms and records. Only its list has it once: a list in another project, or one
	// that is made after this one was deleted, can hold a row with the same.
	ID string
	// Key is the row's ID on this server and in what devices pull. SaveEntities gives it to a new row.
	Key       string
	List      string
	Label     string
	Version   int64
	Data      map[string]string
	Conflict  bool
	Owner     string
	OwnerName string // filled when reading
	CreatedAt int64
	CreatedBy string
	UpdatedAt int64
	DeletedAt int64
}

// Clash is one property that two people changed without seeing each other's change.
type Clash struct {
	Property string `json:"property"`
	Stored   string `json:"stored"`
	Arrived  string `json:"arrived"`
}

// EntityVersion is one step in the history of a row: how it was afterwards, and why.
type EntityVersion struct {
	Version int64
	// Action is create, update, assign, settle, delete or restore.
	Action string
	// Base is the version the change was made to; Trunk the newest version from this server that
	// whoever made it had seen. Trunk is older when a device made several changes in a row offline;
	// Branch is then the ID it gave them.
	Base       int64
	Trunk      int64
	Branch     string
	Label      string
	Data       map[string]string
	Changed    []string
	Clashes    []Clash
	Conflict   bool
	Source     string // record, person or import
	Submission string
	Account    string
	Name       string // of Account, filled when reading
	Device     string
	Owner      string
	OwnerName  string // filled when reading
	At         int64
	// Parallel means that there are versions between Trunk and this one that do not belong to Branch.
	// EachEntityVersion fills it in.
	Parallel bool
}

// EntityWrite is a row's new state with the history entry that explains it.
type EntityWrite struct {
	Row  Entity
	Step EntityVersion
	// Was is the version that the row had before; 0 for a new row.
	Was int64
}

// VersionAfter is the version that follows one, with what VersionFloor returned.
func VersionAfter(version, floor int64) int64 {
	if version < floor {
		return floor + 1
	}
	return version + 1
}

// Rows per statement. SQLite takes at most 32,766 parameters.
const writeBatch = 200

// SaveEntities writes rows of one list, adds to their history and lets devices know. Each row may
// appear once. The caller must have read the rows after LockLists.
func (t *Tx) SaveEntities(l List, writes []EntityWrite) error {
	for chunk := range slices.Chunk(slices.Clone(writes), writeBatch) {
		var put, gone []string
		for i := range chunk {
			w := &chunk[i]
			if w.Was == 0 {
				w.Row.Key = id.New()
			}
			if w.Row.DeletedAt > 0 {
				gone = append(gone, w.Row.Key)
			} else {
				put = append(put, w.Row.Key)
			}
		}
		if err := t.writeEntities(l, chunk); err != nil {
			return err
		}
		if err := errors.Join(t.changeMany("entity", put, l.Project, "put"), t.changeMany("entity", gone, l.Project, "delete")); err != nil {
			return err
		}
	}
	return nil
}

// SaveEntity is SaveEntities for one row, which has a key already. Call EntitiesChanged for it before the
// transaction ends.
func (t *Tx) SaveEntity(l List, w EntityWrite) error { return t.writeEntities(l, []EntityWrite{w}) }

// EntitiesChanged lets devices know of rows, named by their keys. None may be there twice.
func (t *Tx) EntitiesChanged(project string, keys []string) error {
	for chunk := range slices.Chunk(keys, writeBatch) {
		if err := t.changeMany("entity", chunk, project, "put"); err != nil {
			return err
		}
	}
	return nil
}

func (t *Tx) writeEntities(l List, writes []EntityWrite) error {
	rules, err := l.Rules()
	if err != nil {
		return err
	}
	if err := t.insertEntities(l, rules, writes); err != nil {
		return err
	}
	return t.insertEntityVersions(writes)
}

func (t *Tx) insertEntities(l List, rules ListSettings, writes []EntityWrite) error {
	var values []string
	var args []any
	words := entityWords{list: l.ID}
	for _, w := range writes {
		r := w.Row
		if err := CheckIDs(r.ID); err != nil {
			return err
		}
		f := findable(l, rules, r)
		if rules.Several {
			words.add(r.Key, w.Was > 0, r.Data[rules.Property])
		}
		if w.Was > 0 {
			err := t.MustChange(`UPDATE entities SET label = ?, version = ?, data = `+t.kind.JSONParam()+`, conflict = ?, owner_id = ?, updated_at = ?, deleted_at = ?, sort = ?, search = ?, search_cut = ?, search_full = ?, match_value = ? WHERE id = ? AND version = ?`,
				r.Label, r.Version, JSON(orEmpty(r.Data)), flag(r.Conflict), null(r.Owner), r.UpdatedAt, nullInt(r.DeletedAt), f.sort, f.search, flag(f.full != ""), null(f.full), null(f.match), r.Key, w.Was)
			if errors.Is(err, ErrNotFound) {
				return ErrConflict
			}
			if err != nil {
				return err
			}
			continue
		}
		values = append(values, `(?, ?, ?, ?, ?, `+t.kind.JSONParam()+`, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
		args = append(args, r.Key, l.ID, r.ID, r.Label, r.Version, JSON(orEmpty(r.Data)), flag(r.Conflict), null(r.Owner), r.CreatedAt, null(r.CreatedBy), r.UpdatedAt,
			f.sort, f.search, flag(f.full != ""), null(f.full), null(f.match))
	}
	if len(values) > 0 {
		_, err := t.Exec(`INSERT INTO entities (id, list_id, entity_id, label, version, data, conflict, owner_id, created_at, created_by, updated_at, sort, search, search_cut, search_full, match_value)
			VALUES `+strings.Join(values, ", "), args...)
		if err != nil {
			return err
		}
	}
	return words.save(t)
}

// entityWords are the values that rows of one list have in the property that can hold several.
type entityWords struct {
	list string
	old  []string // rows that may have some already
	args []any    // of (list_id, word, entity)
}

func (w *entityWords) add(key string, old bool, value string) {
	if old {
		w.old = append(w.old, key)
	}
	for _, word := range wordsOf(severalIn(value)) {
		w.args = append(w.args, w.list, word, key)
	}
}

// wordsOf are what stands between the spaces of a text, each of them once and as entity_words has it.
func wordsOf(text string) []string {
	words := strings.Split(text, " ")
	for i, word := range words {
		words[i] = firstLetters(word, matchLetters)
	}
	slices.Sort(words)
	return slices.DeleteFunc(slices.Compact(words), func(word string) bool { return word == "" })
}

func (w *entityWords) save(t *Tx) error {
	for chunk := range slices.Chunk(w.old, 500) {
		if _, err := t.Exec(`DELETE FROM entity_words WHERE entity IN (`+In(len(chunk))+`)`, Args(chunk)...); err != nil {
			return err
		}
	}
	for chunk := range slices.Chunk(w.args, 3*1000) {
		_, err := t.Exec(`INSERT INTO entity_words (list_id, word, entity) VALUES `+strings.TrimSuffix(strings.Repeat("(?, ?, ?), ", len(chunk)/3), ", "), chunk...)
		if err != nil {
			return err
		}
	}
	return nil
}

// severalLetters is how much of a property counts that can hold several values. Without a limit one large row
// could bring half a million of them.
const severalLetters = 1000

// severalIn is a property that can hold several values, composed and with a space before and after each of them. A
// value that is cut off at the end has no space after it, so that it is not taken for a shorter one.
func severalIn(value string) string {
	return firstLetters(" "+norm.NFC.String(value)+" ", severalLetters)
}

// severalInSQL is severalIn for a text in the database.
func (k Kind) severalInSQL(text string) string {
	return `substr(' ' || ` + k.Composed(text) + ` || ' ', 1, ` + strconv.Itoa(severalLetters) + `)`
}

// amongSeveral is how one value, which is composed, stands in severalIn. It is empty for a value of spaces alone.
func amongSeveral(value string) string {
	if value = strings.Trim(value, " "); value == "" {
		return ""
	}
	return " " + value + " "
}

func (t *Tx) insertEntityVersions(writes []EntityWrite) error {
	var values []string
	var args []any
	for _, w := range writes {
		v := w.Step
		var clashes any
		if len(v.Clashes) > 0 {
			clashes = JSON(v.Clashes)
		}
		values = append(values, `(?, ?, ?, ?, ?, ?, ?, `+t.kind.JSONParam()+`, `+t.kind.JSONParam()+`, `+t.kind.JSONParam()+`, ?, ?, ?, ?, ?, ?, ?)`)
		args = append(args, w.Row.Key, w.Row.Version, v.Action, v.Base, v.Trunk, null(v.Branch), w.Row.Label, JSON(orEmpty(w.Row.Data)), JSON(v.Changed), clashes,
			flag(w.Row.Conflict), v.Source, null(v.Submission), null(v.Account), null(v.Device), null(w.Row.Owner), v.At)
	}
	_, err := t.Exec(`INSERT INTO entity_versions (entity, version, action, base_version, trunk_version, branch_id, label, data, changed, clashes, conflict, source, submission_id, account_id, device_id, owner_id, at)
		VALUES `+strings.Join(values, ", "), args...)
	return err
}

// changeMany is Changed or Removed for many objects at once.
func (t *Tx) changeMany(kind string, objects []string, project, op string) error {
	if len(objects) == 0 {
		return nil
	}
	var last int64
	err := t.Row(`INSERT INTO counters (name, value) VALUES ('change', ?)
		ON CONFLICT (name) DO UPDATE SET value = counters.value + excluded.value RETURNING value`, []any{len(objects)}, &last)
	if err != nil {
		return err
	}
	var args []any
	for i, o := range objects {
		args = append(args, kind, o, project, op, last-int64(len(objects)-1-i))
	}
	_, err = t.Exec(`INSERT INTO changes (kind, object_id, project_id, op, seq) VALUES `+strings.TrimSuffix(strings.Repeat("(?, ?, ?, ?, ?), ", len(objects)), ", ")+`
		ON CONFLICT (kind, object_id) DO UPDATE SET project_id = excluded.project_id, account_id = excluded.account_id, op = excluded.op, seq = excluded.seq`, args...)
	return err
}

// PostgreSQL takes at most 2,704 bytes in an entry of an index.
const (
	sortLetters  = 100
	matchLetters = 200
	searchBytes  = 1800
)

// finding is what is kept with a row to find it by.
type finding struct {
	sort, search string
	full         string // empty unless search was cut
	match        string
}

func findable(l List, rules ListSettings, e Entity) finding {
	label := Fold(e.Label)
	var b strings.Builder
	b.WriteString(label)
	for _, p := range l.Properties {
		if v := e.Data[p]; v != "" {
			b.WriteByte('\n')
			b.WriteString(Fold(v))
		}
	}
	f := finding{sort: firstLetters(label, sortLetters), search: b.String(), match: matchable(e.Data[rules.Property])}
	if len(f.search) > searchBytes {
		f.full = f.search
		f.search = strings.ToValidUTF8(f.full[:searchBytes], "")
	}
	return f
}

// matchable is what match_value holds of a value: its start, the same however the word was typed.
func matchable(value string) string { return firstLetters(norm.NFC.String(value), matchLetters) }

func firstLetters(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

// Fold brings text into the form it is searched in: small letters, one spelling for each character,
// European digits for Bangla ones, single spaces, and no invisible joiners.
func Fold(s string) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case r >= '\u200b' && r <= '\u200d', r == '\u00ad', r == '\ufeff':
			return -1
		case r >= '\u09e6' && r <= '\u09ef':
			return '0' + r - '\u09e6'
		}
		return r
	}, norm.NFKC.String(s))
	return strings.Join(strings.Fields(strings.ToLower(s)), " ")
}

// refreshBatch is how many rows one statement brings up to date.
const refreshBatch = 500

// RefreshRows brings the text in which rows are searched up to date after the list's properties changed.
// match_value stays: the property that decides who gets a row cannot be taken away.
func (t *Tx) RefreshRows(l List) error {
	after := ""
	for {
		var last string
		var stale []any
		err := t.Rows(`SELECT e.id, e.label, e.data, e.search, COALESCE(e.search_full, '')
			FROM entities e WHERE e.list_id = ? AND e.id > ? ORDER BY e.id LIMIT ?`, []any{l.ID, after, refreshBatch},
			func(scan func(...any) error) error {
				var e Entity
				var data, search, full string
				if err := scan(&last, &e.Label, &data, &search, &full); err != nil {
					return err
				}
				if err := json.Unmarshal([]byte(data), &e.Data); err != nil {
					return err
				}
				if f := findable(l, ListSettings{}, e); f.search != search || f.full != full {
					stale = append(stale, last, f.search, flag(f.full != ""), null(f.full))
				}
				return nil
			})
		if err != nil || last == "" {
			return err
		}
		if n := len(stale) / 4; n > 0 {
			// One statement for each row held up all other changes for many seconds in a long list.
			_, err := t.Exec(`WITH n (id, search, cut, whole) AS (VALUES `+strings.TrimSuffix(strings.Repeat("(?, ?, CAST(? AS INTEGER), ?), ", n), ", ")+`)
				UPDATE entities SET search = n.search, search_cut = n.cut, search_full = n.whole FROM n WHERE entities.id = n.id`, stale...)
			if err != nil {
				return err
			}
		}
		after = last
	}
}

// RefreshMatch brings up to date by what rows are found for a person, after another property began to decide who
// gets a row, or after it began or ceased to hold several values.
func (t *Tx) RefreshMatch(l List) error {
	rules, err := l.Rules()
	if err != nil {
		return err
	}
	if _, err := t.Exec(`DELETE FROM entity_words WHERE list_id = ?`, l.ID); err != nil || rules.Property == "" {
		return err
	}
	text, path := t.kind.JSONText("data", rules.Property)
	value := `NULLIF(substr(` + t.kind.Composed(text) + `, 1, ` + strconv.Itoa(matchLetters) + `), '')`
	if _, err = t.Exec(`UPDATE entities SET match_value = `+value+` WHERE list_id = ? AND match_value IS DISTINCT FROM `+value, path, l.ID, path); err != nil || !rules.Several {
		return err
	}
	for after, n := "", refreshBatch; n == refreshBatch; {
		words := entityWords{list: l.ID}
		n = 0
		err := t.Rows(`SELECT id, COALESCE(`+text+`, '') FROM entities WHERE list_id = ? AND id > ? ORDER BY id LIMIT ?`, []any{path, l.ID, after, refreshBatch},
			func(scan func(...any) error) error {
				var value string
				err := scan(&after, &value)
				words.add(after, false, value)
				n++
				return err
			})
		if err := errors.Join(err, words.save(t)); err != nil {
			return err
		}
	}
	return nil
}

// RowAccess says which rows of a list someone may see. The zero value means none.
type RowAccess struct {
	ok     bool
	limits []rowLimit // any one is enough; none means every row
}

// rowLimit is rows of one owner, or rows with a value in a property. An empty value allows nothing. value is
// composed; what rows hold is so too, but not in versions from before that was the rule.
type rowLimit struct {
	owner, property, value string
	word                   string // see byWords
}

// EveryRow is no limit.
func EveryRow() RowAccess { return RowAccess{ok: true} }

// OwnRows is the rows assigned to a person.
func OwnRows(account string) RowAccess {
	return RowAccess{ok: true, limits: []rowLimit{{owner: account}}}
}

// MatchingRows is the rows with this value in a property.
func MatchingRows(property, value string) RowAccess {
	return RowAccess{ok: true, limits: []rowLimit{{property: property, value: norm.NFC.String(value)}}}
}

// ScopeRows turns the outcome of a permission check into the rows it allows.
func ScopeRows(s authz.Scope) RowAccess {
	a := RowAccess{ok: s.OK()}
	for _, r := range s.Rows() {
		switch r.Kind {
		case "own":
			a.limits = append(a.limits, rowLimit{owner: s.Who().Account})
		case "match":
			a.limits = append(a.limits, rowLimit{property: r.Field, value: norm.NFC.String(s.Who().Properties[r.Property])})
		default:
			a.limits = append(a.limits, rowLimit{})
		}
	}
	return a
}

// All reports whether every row is allowed.
func (a RowAccess) All() bool { return a.ok && len(a.limits) == 0 }

// Allows reports whether a row of a list is allowed.
func (a RowAccess) Allows(l List, e Entity) bool {
	if a.All() {
		return true
	}
	return a.ok && slices.ContainsFunc(a.limits, func(m rowLimit) bool {
		return m.owner != "" && m.owner == e.Owner || m.value != "" && slices.Contains(l.Properties, m.property) && m.in(l, e.Data[m.property])
	})
}

// in reports whether the value that a row of a list has is the one that is asked for, or has it among others.
func (m rowLimit) in(l List, value string) bool {
	rules, err := l.Rules()
	if err != nil || !rules.several(m.property) {
		return err == nil && norm.NFC.String(value) == m.value
	}
	one := amongSeveral(m.value)
	return one != "" && strings.Contains(severalIn(value), one)
}

// Or is the rows of which one or the other allows.
func (a RowAccess) Or(b RowAccess) RowAccess {
	switch {
	case !a.ok || b.All():
		return b
	case !b.ok || a.All():
		return a
	}
	return RowAccess{ok: true, limits: slices.Concat(a.limits, b.limits)}
}

// versionsShown is how many of the newest versions of a row MovedAwayBy looks at.
const versionsShown = 100

// errEnough ends a query whose other rows are not needed.
var errEnough = errors.New("enough")

// MovedAwayBy reports whether a row of a list is outside of what someone may see only because of records of their
// own: they sent all changes since the last version that they might see, or all there ever were. Of a row
// with very many such changes it says no. looked is at how many versions it had to look, and read how many bytes
// they have, more or less.
func (t *Tx) MovedAwayBy(account string, l List, may RowAccess, key string) (moved bool, looked, read int, err error) {
	rules, err := l.Rules()
	if err != nil {
		return false, 0, 0, err
	}
	shown, args := may.version(t.kind, rules)
	args = append(args, account, key, versionsShown)
	err = t.Rows(`SELECT CASE WHEN `+shown+` THEN 1 ELSE 0 END, CASE WHEN v.source = 'record' AND v.account_id = ? THEN 1 ELSE 0 END, `+t.kind.jsonSize("v.data")+`
		FROM entity_versions v WHERE v.entity = ? ORDER BY v.version DESC LIMIT ?`, args, func(scan func(...any) error) error {
		var seen, own bool
		var size int
		if err := scan(&seen, &own, &size); err != nil {
			return err
		}
		looked++
		read += size
		if moved = seen || own; seen || !own {
			return errEnough
		}
		return nil
	})
	if errors.Is(err, errEnough) {
		return moved, looked, read, nil
	}
	return moved && looked < versionsShown, looked, read, err
}

// EverAllowed returns those of some rows of a list, by their keys, of which any version was allowed.
func (t *Tx) EverAllowed(l List, may RowAccess, keys []string) (map[string]bool, error) {
	out := map[string]bool{}
	rules, err := l.Rules()
	if err != nil {
		return nil, err
	}
	shown, args := may.version(t.kind, rules)
	for chunk := range slices.Chunk(keys, 500) {
		err := t.Rows(`SELECT DISTINCT v.entity FROM entity_versions v WHERE v.entity IN (`+In(len(chunk))+`) AND `+shown, append(Args(chunk), args...), func(scan func(...any) error) error {
			var key string
			err := scan(&key)
			out[key] = true
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// version is a condition on a version v of a row that is true if it was allowed. A property counts also
// after the list has lost it.
func (a RowAccess) version(k Kind, rules ListSettings) (string, []any) {
	if a.All() {
		return `1 = 1`, nil
	}
	w := where{}
	for _, m := range a.limits {
		switch {
		case m.owner != "":
			w.add(`v.owner_id = ?`, m.owner)
		case m.value != "" && rules.several(m.property):
			w.addSeveral(k, "v.data", m.property, m.value)
		case m.value != "":
			text, path := k.JSONText("v.data", m.property)
			w.add(k.Composed(text)+` = ?`, path, m.value)
		}
	}
	if len(w.conds) == 0 {
		return `1 = 0`, nil
	}
	return `COALESCE(` + strings.Join(w.conds, ` OR `) + `, FALSE)`, w.args
}

func (a RowAccess) add(w *where, k Kind, l List, rules ListSettings) {
	if a.All() {
		return
	}
	or := where{}
	for _, m := range a.limits {
		switch {
		case !a.ok:
		case m.owner != "":
			or.add(`e.owner_id = ?`, m.owner)
		case m.value == "" || !slices.Contains(l.Properties, m.property):
		case rules.several(m.property):
			or.addWordOf(k, l, m)
		default:
			or.addValue(k, rules, m.property, m.value)
		}
	}
	if len(or.conds) == 0 {
		w.add(`1 = 0`)
		return
	}
	w.add(`(`+strings.Join(or.conds, ` OR `)+`)`, or.args...)
}

type where struct {
	conds []string
	args  []any
}

func (w *where) add(cond string, args ...any) {
	w.conds = append(w.conds, cond)
	w.args = append(w.args, args...)
}

// addValue asks for a value in a property, however it was typed. What it asks first can be answered from an
// index, so that few rows need to be opened to look at the value itself.
func (w *where) addValue(k Kind, rules ListSettings, property, value string) {
	text, path := k.JSONText("e.data", property)
	same := k.Composed(text) + ` = ?`
	value = norm.NFC.String(value)
	switch {
	case value == "":
		w.add(text+` IS NULL`, path)
	case property == rules.Property:
		w.add(`(e.match_value = ? AND `+same+`)`, matchable(value), path, value)
	default:
		w.add(`((e.search_cut = 1 OR e.search LIKE ? ESCAPE '\') AND `+same+`)`, likeText(firstLetters(Fold(value), matchLetters)), path, value)
	}
}

// addSeveral asks for a value among those that a property holds.
func (w *where) addSeveral(k Kind, data, property, value string) {
	one := amongSeveral(value)
	if one == "" {
		return
	}
	text, path := k.JSONText(data, property)
	w.add(k.position(k.severalInSQL(text), `?`)+` > 0`, path, one)
}

// addWordOf is addSeveral for the rows of a list, which are found by a word of the value (see byWords).
func (w *where) addWordOf(k Kind, l List, m rowLimit) {
	one := where{}
	if one.addSeveral(k, "e.data", m.property, m.value); len(one.conds) == 0 {
		return
	}
	w.add(`(e.id IN (SELECT s.entity FROM entity_words s WHERE s.list_id = ? AND s.word = ?) AND `+one.String()+`)`,
		append([]any{l.ID, m.word}, one.args...)...)
}

// byWords chooses for each limit on a property with several values the word by which entity_words finds its rows.
func (t *Tx) byWords(l List, rules ListSettings, may RowAccess) (RowAccess, error) {
	may.limits = slices.Clone(may.limits)
	for i := range may.limits {
		m := &may.limits[i]
		if !rules.several(m.property) || !slices.Contains(l.Properties, m.property) {
			continue
		}
		var err error
		if m.word, err = t.rarestWord(l, m.value); err != nil {
			return may, err
		}
	}
	return may, nil
}

// rarestWord is the word of a value that the fewest rows of a list have. The rows with the whole value are among them,
// and each of them is opened to look. The names of many villages begin with the same word: by that one, half of the
// list would be opened for every page. Counting ends soon after the number of the rarest word is reached.
func (t *Tx) rarestWord(l List, value string) (string, error) {
	words := wordsOf(value)
	if len(words) == 0 {
		return "", nil
	}
	rarest := words[0]
	for most := 1000; len(words) > 1; most *= 10 {
		fewest := most
		for _, word := range words {
			var n int
			err := t.Row(`SELECT COUNT(*) FROM (SELECT s.entity FROM entity_words s WHERE s.list_id = ? AND s.word = ? LIMIT ?) found`, []any{l.ID, word, most}, &n)
			if err != nil {
				return "", err
			}
			if n < fewest {
				rarest, fewest = word, n
			}
		}
		if fewest < most {
			break
		}
	}
	return rarest, nil
}

// addWord asks for a folded word in the label or the values.
func (w *where) addWord(word string) {
	like := likeText(word)
	w.add(`(e.search LIKE ? ESCAPE '\' OR (e.search_cut = 1 AND e.search_full LIKE ? ESCAPE '\'))`, like, like)
}

var likeSigns = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func likeText(s string) string { return `%` + likeSigns.Replace(s) + `%` }

func (w *where) String() string { return strings.Join(w.conds, ` AND `) }

// EntityQuery chooses rows of a list for display or export.
type EntityQuery struct {
	// Words must all appear in the label or the values, in any order. They must be folded.
	Words []string
	// Values are properties and the whole value they must have, however it was typed.
	Values map[string]string
	// Owner is an account ID, or "none" for rows nobody has.
	Owner    string
	Conflict bool
	Deleted  bool
	// Newest puts the newest change first; otherwise rows come in the order of their labels.
	Newest bool
	After  EntityCursor
	// Limit 0 means every row.
	Limit int
}

// EntityCursor is the place in the order after which a page starts.
type EntityCursor struct {
	Key  string `json:"i"`
	Sort string `json:"s,omitempty"`
	At   int64  `json:"t,omitempty"`
}

const entityCols = `e.id, e.entity_id, e.list_id, e.label, e.version, e.data, e.conflict, COALESCE(e.owner_id, ''), COALESCE(o.name, ''), e.created_at, COALESCE(e.created_by, ''), e.updated_at, COALESCE(e.deleted_at, 0), e.sort`

const entityFrom = ` FROM entities e LEFT JOIN accounts o ON o.id = e.owner_id `

func scanEntity(scan func(...any) error) (Entity, EntityCursor, error) {
	var e Entity
	var data, sort string
	if err := scan(&e.Key, &e.ID, &e.List, &e.Label, &e.Version, &data, &e.Conflict, &e.Owner, &e.OwnerName, &e.CreatedAt, &e.CreatedBy, &e.UpdatedAt, &e.DeletedAt, &sort); err != nil {
		return e, EntityCursor{}, wrap(err)
	}
	return e, EntityCursor{Key: e.Key, Sort: sort, At: e.UpdatedAt}, json.Unmarshal([]byte(data), &e.Data)
}

// EachEntity calls each for the rows that a query finds among those allowed. The cursor given with a
// row continues after it.
func (t *Tx) EachEntity(l List, may RowAccess, q EntityQuery, each func(Entity, EntityCursor) error) error {
	rules, err := l.Rules()
	if err != nil {
		return err
	}
	w := where{}
	w.add(`e.list_id = ?`, l.ID)
	if q.Deleted {
		w.add(`e.deleted_at IS NOT NULL`)
	} else {
		w.add(`e.deleted_at IS NULL`)
	}
	if may, err = t.byWords(l, rules, may); err != nil {
		return err
	}
	may.add(&w, t.kind, l, rules)
	if q.Conflict {
		w.add(`e.conflict = 1`)
	}
	switch q.Owner {
	case "":
	case "none":
		w.add(`e.owner_id IS NULL`)
	default:
		w.add(`e.owner_id = ?`, q.Owner)
	}
	for _, p := range l.Properties {
		if v, ok := q.Values[p]; ok {
			w.addValue(t.kind, rules, p, v)
		}
	}
	for _, word := range q.Words {
		w.addWord(word)
	}
	order := ` ORDER BY e.sort, e.id`
	if q.Newest || q.Deleted {
		order = ` ORDER BY e.updated_at DESC, e.id DESC`
	}
	if q.After.Key != "" {
		if q.Newest || q.Deleted {
			w.add(`(e.updated_at, e.id) < (?, ?)`, q.After.At, q.After.Key)
		} else {
			w.add(`(e.sort, e.id) > (?, ?)`, q.After.Sort, q.After.Key)
		}
	}
	sql := `SELECT ` + entityCols + entityFrom + `WHERE ` + w.String() + order
	if q.Limit > 0 {
		sql += ` LIMIT ?`
		w.args = append(w.args, q.Limit)
	}
	return t.Rows(sql, w.args, func(scan func(...any) error) error {
		e, c, err := scanEntity(scan)
		if err != nil {
			return err
		}
		return each(e, c)
	})
}

// EntitiesByID returns rows of a list, deleted ones too. IDs without a row are left out.
func (t *Tx) EntitiesByID(list string, ids []string) (map[string]Entity, error) {
	out := make(map[string]Entity, len(ids))
	return out, t.entities(`e.list_id = ? AND e.entity_id`, []any{list}, ids, func(e Entity) { out[e.ID] = e })
}

// EntitiesByKey returns rows of any list by their keys, deleted ones too.
func (t *Tx) EntitiesByKey(keys []string) (map[string]Entity, error) {
	out := make(map[string]Entity, len(keys))
	return out, t.entities(`e.id`, nil, keys, func(e Entity) { out[e.Key] = e })
}

func (t *Tx) entities(where string, args []any, ids []string, each func(Entity)) error {
	for chunk := range slices.Chunk(ids, 500) {
		err := t.Rows(`SELECT `+entityCols+entityFrom+`WHERE `+where+` IN (`+In(len(chunk))+`)`, append(slices.Clone(args), Args(chunk)...), func(scan func(...any) error) error {
			e, _, err := scanEntity(scan)
			each(e)
			return err
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// EntityByID returns one row of a list, also a deleted one.
func (t *Tx) EntityByID(list, id string) (Entity, error) {
	found, err := t.EntitiesByID(list, []string{id})
	if e, ok := found[id]; ok || err != nil {
		return e, err
	}
	return Entity{}, ErrNotFound
}

// fewRows is how many rows are read at once to put them in order.
const fewRows = 1000

// EntityKeys pages through the keys of a list's rows in their order.
func (t *Tx) EntityKeys(l List, may RowAccess, after string, limit int) ([]string, error) {
	rules, err := l.Rules()
	if err != nil {
		return nil, err
	}
	if may, err = t.byWords(l, rules, may); err != nil {
		return nil, err
	}
	// Each limit is asked for by itself: rows for which one holds can be read from an index, but for those for
	// which one or another holds the databases go through the list.
	each := []RowAccess{may}
	if may.ok && len(may.limits) > 1 {
		each = nil
		for _, m := range may.limits {
			each = append(each, RowAccess{ok: true, limits: []rowLimit{m}})
		}
	}
	var out []string
	for _, may := range each {
		keys, err := t.entityKeys(l, rules, may, after, limit)
		if err != nil {
			return nil, err
		}
		out = append(out, keys...)
	}
	slices.Sort(out)
	out = slices.Compact(out)
	return out[:min(limit, len(out))], nil
}

func (t *Tx) entityKeys(l List, rules ListSettings, may RowAccess, after string, limit int) ([]string, error) {
	var out []string
	read := func(key, from string, w where, rest string, more ...any) error {
		return t.Rows(`SELECT `+key+` FROM `+from+` WHERE `+w.String()+rest, append(w.args, more...), func(scan func(...any) error) error {
			var key string
			err := scan(&key)
			out = append(out, key)
			return err
		})
	}
	w := where{}
	if len(may.limits) == 1 && may.limits[0].word != "" {
		m := may.limits[0]
		// The same as what add says, in the order of the words.
		w.add(`s.list_id = ? AND s.word = ? AND s.entity > ? AND e.id = s.entity AND e.deleted_at IS NULL`, l.ID, m.word, after)
		w.addSeveral(t.kind, "e.data", m.property, m.value)
		err := read(`s.entity`, `entity_words s CROSS JOIN entities e`, w, ` ORDER BY s.entity LIMIT ?`, limit)
		return out, err
	}
	w.add(`e.list_id = ?`, l.ID)
	w.add(`e.deleted_at IS NULL`)
	may.add(&w, t.kind, l, rules)
	if t.kind == SQLite && len(may.limits) > 0 {
		// Asked for an order, SQLite goes through the whole list to find the few rows of one person.
		if err := read(`e.id`, `entities e`, w, ` LIMIT ?`, fewRows+1); err != nil || len(out) <= fewRows {
			return slices.DeleteFunc(out, func(key string) bool { return key <= after }), err
		}
		out = nil
	}
	w.add(`e.id > ?`, after)
	err := read(`e.id`, `entities e`, w, ` ORDER BY e.id LIMIT ?`, limit)
	return out, err
}

// EachEntityValue calls each with the ID and one value of every row of a list. The property "label"
// is the label. Rows without a value are left out.
func (t *Tx) EachEntityValue(list, property string, each func(id, value string) error) error {
	value, args := t.valueOf(property)
	return t.Rows(`SELECT e.entity_id, COALESCE(`+value+`, '') FROM entities e WHERE e.list_id = ? AND e.deleted_at IS NULL`, append(args, list), func(scan func(...any) error) error {
		var id, value string
		if err := scan(&id, &value); err != nil || value == "" {
			return err
		}
		return each(id, value)
	})
}

// ValuesSince returns the same value of the rows that were changed after a change (ChangeHead), by their
// ID. It is empty for those without a value and for deleted ones.
func (t *Tx) ValuesSince(list, property string, after int64) (map[string]string, error) {
	value, args := t.valueOf(property)
	out := map[string]string{}
	return out, t.Rows(`SELECT e.entity_id, CASE WHEN e.deleted_at IS NULL THEN COALESCE(`+value+`, '') ELSE '' END
		FROM changes c JOIN entities e ON e.id = c.object_id WHERE c.seq > ? AND c.kind = 'entity' AND e.list_id = ?`, append(args, after, list), func(scan func(...any) error) error {
		var id, value string
		err := scan(&id, &value)
		out[id] = value
		return err
	})
}

// valueOf is a property of a row e, or its label, as SQL with the arguments it needs.
func (t *Tx) valueOf(property string) (string, []any) {
	if property == "label" {
		return `e.label`, []any{}
	}
	text, path := t.kind.JSONText("e.data", property)
	return text, []any{path}
}

// EntitiesWithValue counts the rows, not deleted, that have a value in a property.
func (t *Tx) EntitiesWithValue(list, property string) (int64, error) {
	text, path := t.kind.JSONText("e.data", property)
	var n int64
	err := t.Row(`SELECT COUNT(*) FROM entities e WHERE e.list_id = ? AND e.deleted_at IS NULL AND COALESCE(`+text+`, '') <> ''`, []any{list, path}, &n)
	return n, err
}

const versionCols = `v.version, v.action, COALESCE(v.base_version, 0), COALESCE(v.trunk_version, 0), COALESCE(v.branch_id, ''), v.label, v.data, v.changed, COALESCE(v.clashes, '[]'), v.conflict,
	v.source, COALESCE(v.submission_id, ''), COALESCE(v.account_id, ''), COALESCE(a.name, ''), COALESCE(v.device_id, ''), COALESCE(v.owner_id, ''), COALESCE(o.name, ''), v.at, `

// parallel fills in EntityVersion.Parallel. It may have to go through all versions of a row.
const parallel = `EXISTS (SELECT 1 FROM entity_versions w WHERE w.entity = v.entity AND w.version > v.trunk_version AND w.version < v.version AND (v.branch_id IS NULL OR w.branch_id IS NULL OR w.branch_id <> v.branch_id))`

func (t *Tx) eachEntityVersion(each func(EntityVersion), parallel, rest string, args ...any) error {
	return t.Rows(`SELECT `+versionCols+parallel+` FROM entity_versions v LEFT JOIN accounts a ON a.id = v.account_id LEFT JOIN accounts o ON o.id = v.owner_id WHERE `+rest, args,
		func(scan func(...any) error) error {
			var v EntityVersion
			var data, changed, clashes string
			if err := scan(&v.Version, &v.Action, &v.Base, &v.Trunk, &v.Branch, &v.Label, &data, &changed, &clashes, &v.Conflict,
				&v.Source, &v.Submission, &v.Account, &v.Name, &v.Device, &v.Owner, &v.OwnerName, &v.At, &v.Parallel); err != nil {
				return err
			}
			if err := errors.Join(json.Unmarshal([]byte(data), &v.Data), json.Unmarshal([]byte(changed), &v.Changed), json.Unmarshal([]byte(clashes), &v.Clashes)); err != nil {
				return err
			}
			each(v)
			return nil
		})
}

// EachEntityVersion calls each for the versions of a row, named by its key, before a version (0 = from
// the newest), newest first.
func (t *Tx) EachEntityVersion(key string, before int64, limit int, each func(EntityVersion)) error {
	if before > 0 {
		return t.eachEntityVersion(each, parallel, `v.entity = ? AND v.version < ? ORDER BY v.version DESC LIMIT ?`, key, before, limit)
	}
	return t.eachEntityVersion(each, parallel, `v.entity = ? ORDER BY v.version DESC LIMIT ?`, key, limit)
}

// EntityVersion returns one version of a row, which is named by its key. Parallel is not filled in.
func (t *Tx) EntityVersion(key string, version int64) (out EntityVersion, err error) {
	err = t.eachEntityVersion(func(v EntityVersion) { out = v }, `0`, `v.entity = ? AND v.version = ?`, key, version)
	if err == nil && out.Version == 0 {
		err = ErrNotFound
	}
	return out, err
}

// EntityChange is what a record asks for in one row of a list. All of them are kept, whatever became of
// them.
type EntityChange struct {
	ID         string
	List       string
	Row        string
	Submission string
	Rev        int64
	// Again means that a revision to which this one goes back names the row too; see the migration.
	Again bool
	// Alone means that the change came with an edit of a record that is not here; filled when reading.
	Alone bool
	// State is ChangeWaiting, ChangeDone, ChangeDropped or ChangePassed. Reason says why it waits, or in
	// some cases why it was dropped; see the migration.
	State    string
	Reason   string
	Create   bool
	Update   bool
	Base     int64
	Trunk    int64  // as in EntityVersion, but 0 for a row that the device made itself
	Branch   string // as in EntityVersion
	Label    string
	Data     map[string]string
	Account  string
	Name     string // of Account; EachHeldEntity fills it in
	RowLabel string // what the row is called now, empty when there is none; also filled in there
	NewLabel string // what a person calls the row that a change without a label makes; not kept here
	Device   string
	MadeAt   int64
	HeldAt   int64 // when it came
	// ExpiresAt is when waiting is over and a person has to decide; 0 means it may take as long as it needs.
	ExpiresAt int64
	// Version is the version of the row that the change made, once it is done. Touched are the properties
	// in which it differed from what the device showed, "label" among them; for one that was passed over,
	// those in which it differed from what the record had asked for before.
	Version int64
	Touched []string
}

// What became of an EntityChange.
const (
	ChangeWaiting = "waiting"
	ChangeDone    = "done"
	ChangeDropped = "dropped"
	ChangePassed  = "passed"
)

// AddEntityChange keeps a change that has just come in.
func (t *Tx) AddEntityChange(c EntityChange) error {
	if err := CheckIDs(c.Row); err != nil {
		return err
	}
	_, err := t.Exec(`INSERT INTO entity_changes (id, list_id, entity_id, submission_id, rev, again, state, reason, may_create, may_update, base_version, trunk_version, branch_id, label, data,
		account_id, device_id, made_at, held_at, expires_at, version, touched)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, `+t.kind.JSONParam()+`, ?, ?, ?, ?, ?, ?, `+t.kind.JSONParam()+`)`,
		c.ID, c.List, c.Row, null(c.Submission), c.Rev, flag(c.Again), c.State, c.Reason, flag(c.Create), flag(c.Update), c.Base, c.Trunk, null(c.Branch), c.Label, JSON(orEmpty(c.Data)),
		null(c.Account), null(c.Device), c.MadeAt, c.HeldAt, nullInt(c.ExpiresAt), nullInt(c.Version), JSON(c.Touched))
	return err
}

// SetEntityChange notes what became of a change, or why it goes on waiting.
func (t *Tx) SetEntityChange(c EntityChange) error {
	return t.MustChange(`UPDATE entity_changes SET state = ?, reason = ?, expires_at = ?, version = ?, touched = `+t.kind.JSONParam()+` WHERE id = ?`,
		c.State, c.Reason, nullInt(c.ExpiresAt), nullInt(c.Version), JSON(c.Touched), c.ID)
}

// notWanted finds new rows of records that are rejected or in the bin. Nobody needs to act on them, yet
// they are kept in case the record is approved after all.
const notWanted = `h.reason = 'approval' AND EXISTS (SELECT 1 FROM submissions s WHERE s.id = h.submission_id AND (s.review = 'rejected' OR s.deleted_at IS NOT NULL))`

// heldShown finds the changes about which people decide in the list. Those that wait for a decision about
// their record are not among them.
const heldShown = `h.state = 'waiting' AND h.reason <> 'record' AND NOT (` + notWanted + `)`

// heldUntil is expires_at, or NULL while the row waits for the approval of its record: that can take
// longer than any phone needs to send, and what builds on the row waits as long as the row does. A change
// with the reason 'approval' waits unless a person dropped it. Asked for state = 'waiting' here, PostgreSQL
// went through all that waits in the list, once for each change.
const heldUntil = `CASE WHEN h.reason = 'create' AND EXISTS (SELECT 1 FROM entity_changes m LEFT JOIN submissions s ON s.id = m.submission_id WHERE m.list_id = h.list_id AND m.entity_id = h.entity_id
	AND m.reason = 'approval' AND m.state <> 'dropped' AND COALESCE(s.review, '') <> 'rejected' AND s.deleted_at IS NULL) THEN NULL ELSE h.expires_at END`

// What is read of a change: changeHead leaves out what it wants to have in the row, which can be long, and
// changeShown adds what people are shown with it.
const (
	changeCols = `SELECT h.id, h.list_id, h.entity_id, COALESCE(h.submission_id, ''), h.rev, h.again, h.state, h.reason, h.may_create, h.may_update, h.base_version, h.trunk_version,
		COALESCE(h.branch_id, ''), COALESCE(h.account_id, ''), COALESCE(h.device_id, ''), h.made_at, h.held_at, COALESCE(h.version, 0), `
	changeWant = `EXISTS (SELECT 1 FROM submission_revisions r WHERE r.submission_id = h.submission_id AND r.rev = 1 AND r.replaces IS NOT NULL), h.label, h.data, h.touched, `
	changeHead = changeCols + `0, '', '{}', '[]', 0, '', '' FROM entity_changes h WHERE `

	changeWhole = changeCols + changeWant + `COALESCE(h.expires_at, 0), '', '' FROM entity_changes h WHERE `
	changeShown = changeCols + changeWant + `COALESCE(` + heldUntil + `, 0), COALESCE(a.name, ''), COALESCE(e.label, '')
		FROM entity_changes h LEFT JOIN accounts a ON a.id = h.account_id LEFT JOIN entities e ON e.list_id = h.list_id AND e.entity_id = h.entity_id WHERE `
)

func (t *Tx) eachEntityChange(each func(EntityChange) error, what, rest string, args ...any) error {
	return t.Rows(what+rest, args, func(scan func(...any) error) error {
		var c EntityChange
		var data, touched string
		if err := scan(&c.ID, &c.List, &c.Row, &c.Submission, &c.Rev, &c.Again, &c.State, &c.Reason, &c.Create, &c.Update, &c.Base, &c.Trunk,
			&c.Branch, &c.Account, &c.Device, &c.MadeAt, &c.HeldAt, &c.Version, &c.Alone, &c.Label, &data, &touched, &c.ExpiresAt, &c.Name, &c.RowLabel); err != nil {
			return err
		}
		if err := errors.Join(json.Unmarshal([]byte(data), &c.Data), json.Unmarshal([]byte(touched), &c.Touched)); err != nil {
			return err
		}
		return each(c)
	})
}

func (t *Tx) entityChanges(what, rest string, args ...any) (out []EntityChange, err error) {
	err = t.eachEntityChange(func(c EntityChange) error { out = append(out, c); return nil }, what, rest, args...)
	return out, err
}

func (t *Tx) entityChange(what, rest string, args ...any) (EntityChange, error) {
	cs, err := t.entityChanges(what, rest+` LIMIT 1`, args...)
	switch {
	case err != nil:
		return EntityChange{}, err
	case len(cs) == 0:
		return EntityChange{}, ErrNotFound
	}
	return cs[0], nil
}

// EachHeldEntity calls each for the changes that a list waits with and people may decide about, oldest
// first, after the one with ID after.
func (t *Tx) EachHeldEntity(list, after string, limit int, each func(EntityChange) error) error {
	return t.eachEntityChange(each, changeShown, `h.list_id = ? AND h.id > ? AND `+heldShown+` ORDER BY h.id LIMIT ?`, list, after, limit)
}

// HeldEntity returns one of the changes that EachHeldEntity finds.
func (t *Tx) HeldEntity(list, id string) (EntityChange, error) {
	return t.entityChange(changeShown, `h.id = ? AND h.list_id = ? AND `+heldShown, id, list)
}

// firstOfBranch finds changes that a device made to a version of a row that came from this server, or to
// a row as it had made it itself. All others were made on top of a change of its own, and the one that is
// the first counts from there.
const firstOfBranch = `(h.branch_id IS NULL OR h.base_version <= CASE WHEN h.trunk_version > 0 THEN h.trunk_version ELSE 1 END)`

const changeBefore = `SELECT 1 FROM entity_changes b WHERE b.state IN ('done', 'dropped', 'passed') AND b.again = 0 AND b.list_id = `

// waitsForOther finds changes that wait for their row or for the change before them.
const waitsForOther = `h.state = 'waiting' AND h.reason IN ('create', 'earlier')`

// ReadyChanges returns the IDs of up to limit changes to a row that is here that do not have to wait any longer,
// in the order in which the device made them. More can become ready when these are dealt with; see
// ChangesOnTop. looked is how many that wait it has looked at. It does not look at more than 10,000.
func (t *Tx) ReadyChanges(list, row string, limit int) (ids []string, looked int, err error) {
	err = t.Rows(`SELECT h.id, CASE WHEN `+firstOfBranch+` OR EXISTS (`+changeBefore+`h.list_id AND b.entity_id = h.entity_id AND b.branch_id = h.branch_id AND b.base_version = h.base_version - 1) THEN 1 ELSE 0 END
		FROM entity_changes h WHERE h.list_id = ? AND h.entity_id = ? AND `+waitsForOther+` ORDER BY h.base_version, h.id LIMIT 10000`, []any{list, row}, func(scan func(...any) error) error {
		var id string
		var ready bool
		if err := scan(&id, &ready); err != nil {
			return err
		}
		if looked++; ready {
			ids = append(ids, id)
		}
		if len(ids) == limit {
			return errEnough
		}
		return nil
	})
	if errors.Is(err, errEnough) {
		err = nil
	}
	return ids, looked, err
}

// ChangesOnTop returns the IDs of those that a device made to a row right after this one, which has been dealt
// with, and that waited for it. Of very many it returns the first.
func (t *Tx) ChangesOnTop(c EntityChange) (ids []string, err error) {
	err = t.Rows(`SELECT h.id FROM entity_changes h WHERE h.list_id = ? AND h.entity_id = ? AND h.branch_id = ? AND h.base_version = ? AND `+waitsForOther+` ORDER BY h.id LIMIT 1000`,
		[]any{c.List, c.Row, c.Branch, c.Base + 1}, func(scan func(...any) error) error {
			var id string
			err := scan(&id)
			ids = append(ids, id)
			return err
		})
	return ids, err
}

// EntityChange returns one change.
func (t *Tx) EntityChange(id string) (EntityChange, error) {
	return t.entityChange(changeWhole, `h.id = ?`, id)
}

// ChangeBefore reports whether the change that a device made to a row just before this one, which is not
// the first of its branch, has been dealt with. ReadyChanges applies the same rule.
func (t *Tx) ChangeBefore(c EntityChange) (bool, error) {
	return t.exists(changeBefore+`? AND b.entity_id = ? AND b.branch_id = ? AND b.base_version = ?`, c.List, c.Row, c.Branch, c.Base-1)
}

// BranchChanges lists the changes to a row that a device made in one run, in the order in which it made
// them. Of very many it returns the last.
func (t *Tx) BranchChanges(list, row, branch string) ([]EntityChange, error) {
	if branch == "" {
		return nil, nil
	}
	out, err := t.entityChanges(changeWhole, `h.list_id = ? AND h.entity_id = ? AND h.branch_id = ? ORDER BY h.base_version DESC, h.id DESC LIMIT 1000`, list, row, branch)
	slices.Reverse(out)
	return out, err
}

// DoneChanged returns, for each change from a record that was made to a row, the properties that it changed;
// see EntityChange.Touched. Here and below, a row to which more than 10,000 things have happened is no row that
// anybody works with, and not all of them are read.
func (t *Tx) DoneChanged(list, row string) (touched [][]string, err error) {
	err = t.Rows(`SELECT h.touched FROM entity_changes h WHERE h.list_id = ? AND h.entity_id = ? AND h.state = 'done' LIMIT 10000`, []any{list, row}, func(scan func(...any) error) error {
		var v string
		if err := scan(&v); err != nil {
			return err
		}
		var one []string
		err := json.Unmarshal([]byte(v), &one)
		touched = append(touched, one)
		return err
	})
	return touched, err
}

// ChangesThatMake lists the changes with which devices made a row themselves, without what they want.
func (t *Tx) ChangesThatMake(list, row string) ([]EntityChange, error) {
	return t.entityChanges(changeHead, `h.list_id = ? AND h.entity_id = ? AND h.may_create = 1 AND h.base_version = 0 ORDER BY h.id LIMIT 10000`, list, row)
}

// MadeByUpdate reports whether a row began with a change to it, which a person carried out while the record
// that makes the row had not arrived.
func (t *Tx) MadeByUpdate(row Entity) (bool, error) {
	return t.exists(`SELECT 1 FROM (SELECT w.version, w.submission_id FROM entity_versions w WHERE w.entity = ? ORDER BY w.version LIMIT 1) v
		JOIN entity_changes h ON h.submission_id = v.submission_id AND h.version = v.version
		WHERE h.entity_id = ? AND h.list_id = ? AND h.state = 'done' AND (h.may_create = 0 OR h.base_version > 0)`, row.Key, row.ID, row.List)
}

// ChangesAsked lists what the revisions of a record have asked for in a row, in their order, without what the
// changes want.
func (t *Tx) ChangesAsked(submission, list, row string) ([]EntityChange, error) {
	out, err := t.entityChanges(changeHead, `h.submission_id = ? AND h.entity_id = ? AND h.list_id = ? ORDER BY h.rev DESC, h.id DESC LIMIT 10000`, submission, row, list)
	slices.Reverse(out)
	return out, err
}

// EachChangeAsked calls each for the same, the newest first, with what the changes want.
func (t *Tx) EachChangeAsked(submission, list, row string, each func(EntityChange) error) error {
	return t.eachEntityChange(each, changeWhole, `h.submission_id = ? AND h.entity_id = ? AND h.list_id = ? ORDER BY h.rev DESC, h.id DESC`, submission, row, list)
}

// RevisionOrigin says from which revision of a record another was made.
type RevisionOrigin struct {
	Rev                int64
	Instance, Replaces string
}

// RevisionOrigins lists the origins of all revisions of a record, in their order.
func (t *Tx) RevisionOrigins(submission string) (out []RevisionOrigin, err error) {
	err = t.Rows(`SELECT r.rev, r.instance_id, COALESCE(r.replaces, '') FROM submission_revisions r WHERE r.submission_id = ? ORDER BY r.rev`, []any{submission}, func(scan func(...any) error) error {
		var r RevisionOrigin
		err := scan(&r.Rev, &r.Instance, &r.Replaces)
		out = append(out, r)
		return err
	})
	return out, err
}

// heldBack finds the changes of a record that wait for a decision about it, or that were dropped because it was
// refused.
const heldBack = `h.submission_id = ? AND h.state IN ('waiting', 'dropped') AND h.reason = 'record'`

// ChangesHeldBack lists the changes of one revision that wait for a decision about the record or the revision,
// or that were dropped because the record was refused, in the order in which it asked for them.
func (t *Tx) ChangesHeldBack(submission string, rev int64) ([]EntityChange, error) {
	return t.entityChanges(changeWhole, heldBack+` AND h.rev = ? ORDER BY h.id`, submission, rev)
}

const toApprove = `h.submission_id = ? AND h.state = 'waiting' AND h.reason = 'approval'`

// ChangesToApprove lists the new rows that wait for the approval of a record.
func (t *Tx) ChangesToApprove(submission string) ([]EntityChange, error) {
	return t.entityChanges(changeWhole, toApprove+` ORDER BY h.rev, h.id`, submission)
}

// ChangedRow names a row of a list for which other changes may have waited.
type ChangedRow struct{ List, Row string }

func (t *Tx) dropChanges(reason, which string, args ...any) (rows []ChangedRow, err error) {
	err = t.Rows(`UPDATE entity_changes AS h SET state = 'dropped', reason = ? WHERE `+which+` RETURNING list_id, entity_id`, append([]any{reason}, args...), func(scan func(...any) error) error {
		var r ChangedRow
		err := scan(&r.List, &r.Row)
		rows = append(rows, r)
		return err
	})
	return rows, err
}

// DropChanges drops the changes of a record that wait, for whatever reason.
func (t *Tx) DropChanges(submission string) ([]ChangedRow, error) {
	return t.dropChanges("", `h.submission_id = ? AND h.state = 'waiting'`, submission)
}

// DropRefused drops those that ChangesHeldBack finds, of all revisions. It still finds them.
func (t *Tx) DropRefused(submission string) ([]ChangedRow, error) {
	return t.dropChanges("record", heldBack, submission)
}

// DropHeldBack drops them for good, those of one revision.
func (t *Tx) DropHeldBack(submission string, rev int64) ([]ChangedRow, error) {
	return t.dropChanges("", heldBack+` AND h.rev = ?`, submission, rev)
}

// DropLost drops what waits of revisions that do not count, for whatever reason, until TakeBack.
func (t *Tx) DropLost(submission string, revs []int64) ([]ChangedRow, error) {
	args := []any{submission, 0}
	for _, r := range revs {
		args = append(args, r)
	}
	return t.dropChanges("replaced", `h.submission_id = ? AND (h.state = 'waiting' OR h.state = 'dropped' AND h.reason = 'record') AND h.rev IN (`+In(len(args)-1)+`)`, args...)
}

// TakeBack has the changes of a revision wait for a decision again whose place another had taken. If the other
// was carried out, that stays as it is.
func (t *Tx) TakeBack(submission string, rev int64) error {
	_, err := t.Exec(`UPDATE entity_changes SET state = 'waiting', reason = 'record' WHERE submission_id = ? AND rev = ? AND (state = 'dropped' AND reason = 'replaced'
		OR state = 'passed' AND NOT EXISTS (SELECT 1 FROM entity_changes o WHERE o.submission_id = entity_changes.submission_id AND o.entity_id = entity_changes.entity_id
			AND o.list_id = entity_changes.list_id AND o.state = 'done'))`, submission, rev)
	return err
}

// DropUnapproved drops those that ChangesToApprove finds of all revisions but one, which has replaced them.
func (t *Tx) DropUnapproved(submission string, but int64) ([]ChangedRow, error) {
	return t.dropChanges("replaced", toApprove+` AND h.rev <> ?`, submission, but)
}

// DropToApprove drops all of them, for good.
func (t *Tx) DropToApprove(submission string) ([]ChangedRow, error) {
	return t.dropChanges("", toApprove, submission)
}

// CountHeldBack counts the changes of a record that wait for a person's word about the record or a revision.
func (t *Tx) CountHeldBack(submission string) (n int, err error) {
	err = t.Row(`SELECT COUNT(*) FROM entity_changes WHERE submission_id = ? AND state = 'waiting' AND reason = 'record'`, []any{submission}, &n)
	return n, err
}

// ChangesWait reports whether a change of a record still waits. New rows of a rejected record do not.
func (t *Tx) ChangesWait(submission string) (bool, error) {
	return t.exists(`SELECT 1 FROM entity_changes h WHERE h.submission_id = ? AND h.state = 'waiting' AND NOT (`+notWanted+`)`, submission)
}

// RowDeleted hands the changes that wait for something about a row to people, now that the row is deleted.
func (t *Tx) RowDeleted(list, row string, now int64) error {
	_, err := t.Exec(`UPDATE entity_changes SET reason = 'deleted', expires_at = ? WHERE list_id = ? AND entity_id = ? AND state = 'waiting' AND reason IN ('create', 'earlier', 'exists', 'large', 'outside')`, now, list, row)
	return err
}

// DropChangesTo drops everything that waits for a list, and returns how much that was and of which records.
func (t *Tx) DropChangesTo(list string) (n int64, submissions []string, err error) {
	err = t.Rows(`SELECT h.submission_id, COUNT(*) FROM entity_changes h WHERE h.list_id = ? AND h.state = 'waiting' AND h.submission_id IS NOT NULL GROUP BY h.submission_id ORDER BY h.submission_id`, []any{list},
		func(scan func(...any) error) error {
			var id string
			var some int64
			err := scan(&id, &some)
			submissions, n = append(submissions, id), n+some
			return err
		})
	if err != nil {
		return 0, nil, err
	}
	_, err = t.Exec(`UPDATE entity_changes SET state = 'dropped' WHERE list_id = ? AND state = 'waiting'`, list)
	return n, submissions, err
}

// ForgetChanges removes the answers in changes that never reached a list. That there was a change stays,
// for the sake of those that build on it.
func (t *Tx) ForgetChanges(submission string) error {
	_, err := t.Exec(`UPDATE entity_changes SET label = '', data = `+t.kind.JSONParam()+` WHERE submission_id = ? AND state <> 'done'`, `{}`, submission)
	return err
}

// MoveChanges gives another record what a revision has asked of shared lists, now that the revision is the
// one with the number as of that record. Move the earlier revisions first. line are the revisions that it goes
// back to; see EntityChange.Again.
func (t *Tx) MoveChanges(from string, rev int64, into string, as int64, line []int64) error {
	if _, err := t.Exec(`UPDATE entity_versions SET submission_id = ? WHERE submission_id = ?
			AND entity IN (SELECT e.id FROM entity_changes h JOIN entities e ON e.list_id = h.list_id AND e.entity_id = h.entity_id
				WHERE h.submission_id = ? AND h.rev = ? AND h.state = 'done')`, into, from, from, rev); err != nil {
		return err
	}
	args := []any{into, as, into, 0}
	for _, r := range line {
		args = append(args, r)
	}
	back := In(len(args) - 3)
	if _, err := t.Exec(`UPDATE entity_changes SET submission_id = ?, rev = ?, again = CASE WHEN EXISTS (SELECT 1 FROM entity_changes b
				WHERE b.submission_id = ? AND b.list_id = entity_changes.list_id AND b.entity_id = entity_changes.entity_id
					AND b.rev IN (`+back+`)) THEN 1 ELSE again END
			WHERE submission_id = ? AND rev = ?`, append(args, from, rev)...); err != nil {
		return err
	}
	_, err := t.Exec(`UPDATE entity_records SET submission_id = ?, rev = ? WHERE submission_id = ? AND rev = ?`, into, as, from, rev)
	return err
}

// ChangeInList is a change with the name of its list.
type ChangeInList struct {
	EntityChange
	ListName string
}

// ChangesPassed lists the changes of a record that were passed over, in the order of the revisions.
func (t *Tx) ChangesPassed(submission string, limit int) ([]ChangeInList, error) {
	return t.changesInLists(`h.submission_id = ? AND h.state = 'passed'`, `h.rev, h.id`, limit, submission)
}

// ChangesOfLost lists, for the rows that one of the revisions lost has changed, what of the record was carried out
// there, in that order, and what revision rev asks for. It goes from row to row.
func (t *Tx) ChangesOfLost(submission string, rev int64, lost []int64, limit int) ([]ChangeInList, error) {
	args := []any{submission, rev}
	for _, r := range lost {
		args = append(args, r)
	}
	return t.changesInLists(`h.submission_id = ? AND (h.state = 'done' OR h.rev = ?) AND EXISTS (SELECT 1 FROM entity_changes o WHERE o.submission_id = h.submission_id
		AND o.entity_id = h.entity_id AND o.list_id = h.list_id AND o.state = 'done' AND o.rev IN (`+In(len(lost))+`))`, `h.entity_id, h.list_id, h.version, h.id`, limit, args...)
}

func (t *Tx) changesInLists(which, order string, limit int, args ...any) ([]ChangeInList, error) {
	names := map[string]string{}
	err := t.Rows(`SELECT l.id, l.name FROM lists l WHERE l.id IN (SELECT h.list_id FROM entity_changes h WHERE `+which+`)`, args, func(scan func(...any) error) error {
		var id, name string
		err := scan(&id, &name)
		names[id] = name
		return err
	})
	if err != nil || len(names) == 0 {
		return nil, err
	}
	var out []ChangeInList
	err = t.eachEntityChange(func(c EntityChange) error {
		out = append(out, ChangeInList{c, names[c.List]})
		return nil
	}, changeWhole, which+` ORDER BY `+order+` LIMIT ?`, append(args, limit)...)
	return out, err
}

// EntityRecord returns the problems found when the changes to lists of a revision were read, or
// ErrNotFound if they have not been.
func (t *Tx) EntityRecord(submission string, rev int64) (problems []string, err error) {
	var v string
	if err := t.Row(`SELECT problems FROM entity_records WHERE submission_id = ? AND rev = ?`, []any{submission, rev}, &v); err != nil {
		return nil, err
	}
	return problems, json.Unmarshal([]byte(v), &problems)
}

// SaveEntityRecord notes that the changes to lists of a revision have been read.
func (t *Tx) SaveEntityRecord(submission string, rev int64, problems []string, now int64) error {
	_, err := t.Exec(`INSERT INTO entity_records (submission_id, rev, problems, at) VALUES (?, ?, `+t.kind.JSONParam()+`, ?)`, submission, rev, JSON(problems), now)
	return err
}
