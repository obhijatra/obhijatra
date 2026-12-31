// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Package store is the only place that talks to the database.
//
// The same SQL runs on SQLite and PostgreSQL. Write it in the common subset with ? placeholders and
// use the helpers in dialect.go where the two differ. Times are INTEGER milliseconds, booleans are
// INTEGER 0 or 1, IDs are TEXT.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

// ErrNotFound means the row does not exist or the caller may not see it. The two are not told apart.
var ErrNotFound = errors.New("not found")

// ErrConflict means the change clashes with what is stored (a taken name, a newer version).
var ErrConflict = errors.New("conflict")

// ErrBusy means that a change waited too long for its turn, or anything for a connection that works.
// Nothing was changed; trying again helps.
var ErrBusy = errors.New("the database is busy")

// ErrText means text that no database here can hold: a zero character, or bytes that are not UTF-8.
var ErrText = errors.New("text cannot be stored")

// ErrIDLength means an ID with more than MaxIDLength characters.
var ErrIDLength = errors.New("ID is too long")

// ErrFull means that the disk with the built-in database has no room left.
var ErrFull = errors.New("the disk with the database is full")

// MaxIDLength is the most characters an instance, entity, form or version ID may have, and the name of
// a shared list. Devices and form designers choose these, and PostgreSQL cannot index much longer ones.
const MaxIDLength = 255

// CheckIDs returns ErrIDLength if one of the IDs is too long. Every function that inserts an ID made
// elsewhere calls it.
func CheckIDs(ids ...string) error {
	for _, s := range ids {
		if utf8.RuneCountInString(s) > MaxIDLength {
			return ErrIDLength
		}
	}
	return nil
}

// DB is a database with one queue for writes and a pool for reads.
type DB struct {
	kind Kind
	w    *sql.DB
	r    *sql.DB
	log  *slog.Logger
	// turns holds a place for each connection in w. Waiting for a place can have a limit; waiting for
	// a connection cannot.
	turns  chan struct{}
	limits limits
	lock   writeLock // only on PostgreSQL

	mu   sync.Mutex
	said time.Time // when slow last wrote to the log
}

// limits say how long a change may wait for the ones before it.
type limits struct {
	slow  time.Duration // until the log says why
	busy  time.Duration // until it gives up with ErrBusy; also for reading, which waits only for a connection
	start time.Duration // the same while the program starts
	idle  time.Duration // until PostgreSQL ends a change whose program says nothing more
	// connect is the time until a new connection that gets no answer is given up. Without it the places
	// of the readers stay taken after the network is back.
	connect time.Duration
	// dead is the time until a connection is given up over which something was sent and nothing at all
	// is heard, not even from the system on the other side. A slow answer is not that. Only on Linux.
	dead time.Duration
}

// start is longer than idle: a program that starts again after its machine lost power waits until
// PostgreSQL has ended the change that was being saved.
var defaultLimits = limits{slow: 5 * time.Second, busy: 30 * time.Second, start: 2 * time.Minute, idle: time.Minute, connect: 10 * time.Second, dead: time.Minute}

// Kind returns which database this is.
func (d *DB) Kind() Kind { return d.kind }

// Close closes the database.
func (d *DB) Close() error { return errors.Join(d.r.Close(), d.w.Close()) }

// Tx is an open transaction. All its methods take ? placeholders.
type Tx struct {
	tx    *sql.Tx
	kind  Kind
	ctx   context.Context
	after []func(context.Context)
	only  bool // for reading
	// kept are the statements that have run before; see with.
	kept map[string]*sql.Stmt
}

// Reading says that nothing can be saved in this transaction: it is one of Read.
func (t *Tx) Reading() bool { return t.only }

// After makes Write call fn once the transaction has been saved, and before it returns. It is for work that
// follows from a change and may fail without undoing it. The context fn gets does not end when the person
// who asked for the change leaves. If the program ends before fn does, nobody calls it again.
func (t *Tx) After(fn func(context.Context)) { t.after = append(t.after, fn) }

// Read runs fn on one consistent snapshot. Writing inside it fails. It does not wait for changes, but
// ends with ErrBusy if there is no connection for it within half a minute, or a new one gets no answer.
func (d *DB) Read(ctx context.Context, fn func(*Tx) error) error {
	opts := &sql.TxOptions{ReadOnly: true}
	if d.kind == Postgres {
		opts.Isolation = sql.LevelRepeatableRead
	}
	began := time.Now()
	err := d.run(ctx, d.r, opts, began.Add(d.limits.busy), func(*Tx) error { return nil }, fn)
	if errors.Is(err, ErrBusy) {
		d.log.Warn("nothing could be read from the database: no connection was free and answered in time", "waited", time.Since(began).Round(time.Millisecond), "error", err)
	}
	return err
}

// Write runs fn in a transaction and commits it if fn returns nil. Only one runs at a time, on both
// databases, so fn may read, decide and write without a race. Never call Write inside fn: it would
// wait for itself. fn runs again when the database asks for that, so it must not change anything
// outside the transaction that a second run would trip over. A change that does not get its turn
// within half a minute ends with ErrBusy, whether others were before it or the connection is dead.
func (d *DB) Write(ctx context.Context, fn func(*Tx) error) error {
	var last *Tx
	err := d.write(ctx, d.limits.busy, func(t *Tx) error {
		last = t
		if err := t.Check(); err != nil {
			return err
		}
		return fn(t)
	})
	if err != nil {
		return err
	}
	for _, next := range last.after {
		next(context.WithoutCancel(ctx))
	}
	return nil
}

// checkKey finds the check that Checked put into a context.
type checkKey struct{}

// Checked returns a context for what one person asked for; check says, as an error, that they may no
// longer do it. Changes wait for each other, and in that time the person may be switched off or lose a
// role. So under this context Write runs check first in every transaction, where nothing can change any
// more before the change is saved. No service has to remember that: it only passes on its context.
func Checked(ctx context.Context, check func(*Tx) error) context.Context {
	return context.WithValue(ctx, checkKey{}, check)
}

// Also returns ctx with one more check, which runs after the one that ctx has.
func Also(ctx context.Context, check func(*Tx) error) context.Context {
	return Checked(ctx, func(t *Tx) error {
		if before, ok := ctx.Value(checkKey{}).(func(*Tx) error); ok {
			if err := before(t); err != nil {
				return err
			}
		}
		return check(t)
	})
}

// Unchecked is ctx without the check. It is for what the server does on its own account and must also do
// when the rights of the person have just ended: clearing up, and noting what happened. Say why at each
// call; a test knows them all.
func Unchecked(ctx context.Context) context.Context {
	return context.WithValue(ctx, checkKey{}, nil)
}

// Check runs the check of Checked, if there is one. Write does so by itself. Call it in Read when much is
// read for one person in many parts, so that they do not get the rest after they lost the right to it.
func (t *Tx) Check() error {
	check, ok := t.ctx.Value(checkKey{}).(func(*Tx) error)
	if !ok {
		return nil
	}
	return check(t)
}

// What has become of a change that slow looks for the cause of.
const (
	waits  int32 = iota
	turned       // it has had its turn
	left         // it ended without one, for example because its visitor left
)

func (d *DB) write(ctx context.Context, wait time.Duration, fn func(*Tx) error) error {
	const attempts = 5
	until := time.Now().Add(wait)
	var asker atomic.Int32
	slow := time.AfterFunc(d.limits.slow, func() { d.slow(&asker) })
	defer slow.Stop()
	defer asker.CompareAndSwap(waits, left) // slow may be asking the database at this moment
	select {
	case d.turns <- struct{}{}:
		defer func() { <-d.turns }()
	case <-time.After(wait):
		return fmt.Errorf("wait to write: %w", ErrBusy)
	case <-ctx.Done():
		return fmt.Errorf("wait to write: %w", context.Cause(ctx))
	}
	turn := func(t *Tx) error {
		if d.kind == Postgres {
			if err := d.lock.take(t, time.Until(until)); err != nil {
				return fmt.Errorf("wait to write: %w", err)
			}
		}
		asker.Store(turned)
		slow.Stop()
		return nil
	}
	var err error
	for range attempts {
		err = d.run(ctx, d.w, nil, until, turn, fn)
		if err == nil || !retryable(err) || time.Now().After(until) {
			return err
		}
	}
	return err
}

// slow says in the log why changes wait, at most once a minute however many there are. asker is what has
// become of the change that asks: that nobody holds the lock means a dead connection only while it waits.
func (d *DB) slow(asker *atomic.Int32) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if time.Since(d.said) < time.Minute {
		return
	}
	d.said = time.Now()
	why := "changes to the database wait for one that has not ended"
	var about []any
	if d.kind == Postgres {
		var err error
		about, err = d.lockHolder()
		for again := 0; errors.Is(err, ErrNotFound) && asker.Load() == waits && again < 2; again++ {
			// In a long queue there is none for a moment between two changes.
			time.Sleep(d.limits.slow / 10)
			about, err = d.lockHolder()
		}
		const unknown = "changes to the database wait, and this server could not find out for what"
		became := asker.Load()
		switch {
		case err == nil:
		case !errors.Is(err, ErrNotFound):
			why, about = unknown, []any{"error", err}
		case became == waits:
			why, about = "changes to the database wait, but not for another change; this program's own connection to the database seems not to answer", nil
		case became == turned:
			why, about = "changes to the database waited for one that has ended by now", nil
		default:
			why, about = unknown, []any{"error", "the change that waited was given up before PostgreSQL answered"}
		}
	}
	d.log.Warn(why, about...)
}

// run runs turn and then fn in one transaction. All before fn must be done at the time until. The limits
// that PostgreSQL knows are not enough for that: over a dead connection it hears of nothing.
func (d *DB) run(ctx context.Context, db *sql.DB, opts *sql.TxOptions, until time.Time, turn, fn func(*Tx) error) (err error) {
	ctx, giveUp := context.WithCancelCause(ctx)
	defer giveUp(nil)
	limit := time.AfterFunc(time.Until(until), func() { giveUp(ErrBusy) })
	defer limit.Stop()
	defer func() {
		gaveUp := context.Cause(ctx)
		switch {
		case err == nil || gaveUp == nil:
		case errors.Is(gaveUp, ErrBusy):
			// Without the words of err, which say "canceled": callers take that for a visitor who left.
			err = fmt.Errorf("begin: %w", ErrBusy)
		case !errors.Is(err, gaveUp):
			// The databases have their own words for a caller who gave up, such as "interrupted".
			err = fmt.Errorf("%w: %w", gaveUp, err)
		}
	}()
	tx, err := db.BeginTx(ctx, opts)
	if err != nil {
		return fmt.Errorf("begin: %w", wrap(err))
	}
	done := false
	defer func() {
		if !done {
			_ = tx.Rollback()
		}
	}()
	t := &Tx{tx: tx, kind: d.kind, ctx: ctx, only: opts != nil && opts.ReadOnly, kept: map[string]*sql.Stmt{}}
	if err := turn(t); err != nil {
		return err
	}
	if !limit.Stop() {
		return ErrBusy // it ends ctx at this moment
	}
	if err := fn(t); err != nil {
		return err
	}
	done = true
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", wrap(err))
	}
	return nil
}

// Exec runs a statement and returns how many rows it changed.
func (t *Tx) Exec(query string, args ...any) (n int64, err error) {
	if err := checkText(args); err != nil {
		return 0, err
	}
	err = t.with(query, len(args) > 0, func(s runner) error {
		res, err := s.ExecContext(t.ctx, args...)
		if err == nil {
			n, err = res.RowsAffected()
		}
		return err
	})
	return n, wrap(err)
}

// runner is a statement that can run.
type runner interface {
	ExecContext(ctx context.Context, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, args ...any) *sql.Row
}

// once is a statement that the database reads anew each time.
type once struct {
	tx    *sql.Tx
	query string
}

func (o once) ExecContext(ctx context.Context, args ...any) (sql.Result, error) {
	return o.tx.ExecContext(ctx, o.query, args...)
}

func (o once) QueryContext(ctx context.Context, args ...any) (*sql.Rows, error) {
	return o.tx.QueryContext(ctx, o.query, args...)
}

func (o once) QueryRowContext(ctx context.Context, args ...any) *sql.Row {
	return o.tx.QueryRowContext(ctx, o.query, args...)
}

// maxKept is how many statements a transaction keeps.
const maxKept = 100

// with runs a statement. SQLite takes longer to read most of ours than to do what they say, so a transaction
// keeps them until it ends. The driver of PostgreSQL does so by itself.
func (t *Tx) with(query string, again bool, run func(runner) error) error {
	if t.kind == Postgres || !again {
		return run(once{t.tx, t.kind.rebind(query)})
	}
	s, known := t.kept[query]
	if !known {
		var err error
		if s, err = t.tx.PrepareContext(t.ctx, query); err != nil {
			return wrap(err)
		}
	}
	// While one of its rows is looked at, the same statement cannot run a second time.
	delete(t.kept, query)
	defer func() {
		if _, twice := t.kept[query]; twice || len(t.kept) >= maxKept {
			_ = s.Close()
			return
		}
		t.kept[query] = s
	}()
	return run(s)
}

// MustChange is Exec that returns ErrNotFound when no row changed.
func (t *Tx) MustChange(query string, args ...any) error {
	n, err := t.Exec(query, args...)
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// Row reads one row into dest, or returns ErrNotFound.
func (t *Tx) Row(query string, args []any, dest ...any) error {
	if err := checkText(args); err != nil {
		return err
	}
	return wrap(t.with(query, true, func(s runner) error { return s.QueryRowContext(t.ctx, args...).Scan(dest...) }))
}

// Rows calls each for every row. Scan inside each with the function it is given.
func (t *Tx) Rows(query string, args []any, each func(scan func(dest ...any) error) error) error {
	if err := checkText(args); err != nil {
		return err
	}
	return t.with(query, true, func(s runner) error {
		rows, err := s.QueryContext(t.ctx, args...)
		if err != nil {
			return wrap(err)
		}
		defer rows.Close()
		for rows.Next() {
			if err := each(rows.Scan); err != nil {
				return err
			}
		}
		return wrap(rows.Err())
	})
}

// checkText refuses on both databases what PostgreSQL cannot store. SQLite would keep it, and the
// data could then never be moved.
func checkText(args []any) error {
	for _, a := range args {
		if s, ok := a.(string); ok && (strings.IndexByte(s, 0) >= 0 || !utf8.ValidString(s)) {
			return ErrText
		}
	}
	return nil
}

// Context returns the context the transaction runs under.
func (t *Tx) Context() context.Context { return t.ctx }

// Kind returns which database the transaction runs on.
func (t *Tx) Kind() Kind { return t.kind }

// Next returns the next value of a named counter. The counter row stays locked until the transaction
// ends, so values become visible to readers in order and without gaps.
func (t *Tx) Next(name string) (int64, error) {
	var v int64
	err := t.Row(`INSERT INTO counters (name, value) VALUES (?, 1)
		ON CONFLICT (name) DO UPDATE SET value = counters.value + 1 RETURNING value`, []any{name}, &v)
	return v, err
}

// In returns "?, ?, ?" for n values, for use inside IN (...). n must be at least 1.
func In(n int) string { return strings.TrimSuffix(strings.Repeat("?, ", n), ", ") }

// Args turns a slice of strings into arguments.
func Args(s []string) []any {
	out := make([]any, len(s))
	for i, v := range s {
		out[i] = v
	}
	return out
}
