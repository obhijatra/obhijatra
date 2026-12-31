// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package store

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"net"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/obhijatra/obhijatra/server/internal/wire"
)

// PostgreSQL waits for a program that lost its network or its power, by default for more than two
// hours. All that time it keeps the lock that every change needs. So this server tells it on its own
// connections to notice sooner. What the operator puts in the address wins.

const (
	// One writer works while the next gets ready; more would only wait.
	writers = 2
	// PostgreSQL allows 100 connections in all unless told otherwise, and small hosted ones far fewer.
	mostReaders = 16
)

func openPostgres(c Config) (*DB, error) {
	own, err := pgx.ParseConfig(c.URL)
	if err != nil {
		return nil, fmt.Errorf("database address: %w", err)
	}
	readers, err := readersFor(c.Connections, runtime.NumCPU())
	if err != nil {
		return nil, err
	}
	// This holds for each host in the address, so that after a dead one the next still gets its turn. A
	// connect_timeout in the address wins, except 0: that means to wait without end.
	if own.ConnectTimeout == 0 {
		own.ConnectTimeout = c.limits.connect
	}
	// The settings below are for PostgreSQL's side of a dead connection. Without a limit on this side too,
	// a page that was in the middle can keep its place among the readers for a quarter of an hour. It is
	// set after connecting, which has the limit above.
	dial := own.DialFunc
	own.DialFunc = func(ctx context.Context, network, address string) (net.Conn, error) {
		conn, err := dial(ctx, network, address)
		if err == nil {
			wire.GiveUpAfter(conn, c.limits.dead)
		}
		return conn, err
	}
	// Sent after connecting: some connection poolers refuse such settings while connecting.
	watched := connector{Connector: stdlib.GetConnector(*own), limit: own.ConnectTimeout}
	watched.setting(own, "application_name", "obhijatra")
	watched.setting(own, "tcp_keepalives_idle", "30")
	watched.setting(own, "tcp_keepalives_interval", "10")
	watched.setting(own, "tcp_keepalives_count", "3")

	d := &DB{kind: Postgres, w: sql.OpenDB(watched), r: sql.OpenDB(watched), lock: newWriteLock(own, c.limits.idle)}
	// Readers have their own connections, so that waiting writers never use them up.
	d.w.SetMaxOpenConns(writers)
	d.w.SetMaxIdleConns(writers)
	d.r.SetMaxOpenConns(readers)
	d.r.SetMaxIdleConns(min(readers, runtime.NumCPU()))
	return d, nil
}

// readersFor returns how many connections are for reading when the operator asks for so many in all.
func readersFor(asked, processors int) (int, error) {
	switch {
	case asked == 0:
		return min(4*processors, mostReaders), nil
	case asked <= writers:
		return 0, fmt.Errorf("the number of database connections must be %d or more", writers+1)
	}
	return asked - writers, nil
}

// inAddress reports whether the operator's address sets a PostgreSQL setting, also through options:
// "-c name=value", "-cname=value" or "--name=value", in capitals or not. Names are compared as a whole,
// because deadlock_timeout is not lock_timeout.
func inAddress(own *pgx.ConnConfig, name string) bool {
	for set := range own.RuntimeParams {
		if strings.EqualFold(set, name) {
			return true
		}
	}
	for _, word := range strings.Fields(own.RuntimeParams["options"]) {
		set, _, _ := strings.Cut(word, "=")
		if long, found := strings.CutPrefix(set, "--"); found {
			set = strings.ReplaceAll(long, "-", "_")
		}
		if strings.EqualFold(strings.TrimPrefix(set, "-c"), name) {
			return true
		}
	}
	return false
}

// connector makes connections and gives each its settings.
type connector struct {
	driver.Connector
	limit time.Duration // for the settings; Connector has its own
	set   []string
}

func (c *connector) setting(own *pgx.ConnConfig, name, value string) {
	if !inAddress(own, name) {
		c.set = append(c.set, "SET "+name+" = "+value)
	}
}

// Connect implements driver.Connector. The limits are needed here: database/sql replaces a broken
// connection in the background, where nobody's context ends, one after the other. All that time the
// places of the new ones count as taken.
func (c connector) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := c.connect(ctx)
	if pgconn.Timeout(err) && ctx.Err() == nil {
		// Only the words of err: callers would take its type for a limit of their own.
		return nil, fmt.Errorf("%w: a new connection got no answer: %v", ErrBusy, err)
	}
	return conn, err
}

func (c connector) connect(ctx context.Context) (driver.Conn, error) {
	made, err := c.Connector.Connect(ctx)
	if err != nil {
		return nil, err
	}
	conn := connection{made.(*stdlib.Conn)}
	if len(c.set) > 0 {
		ctx, cancel := context.WithTimeout(ctx, c.limit)
		defer cancel()
		if _, err := conn.ExecContext(ctx, strings.Join(c.set, "; "), nil); err != nil {
			_ = conn.Close()
			return nil, fmt.Errorf("settings of the connection: %w", err)
		}
	}
	return conn, nil
}

// silence is how long PostgreSQL may take to say that a connection still works, or what changes wait for.
const silence = 5 * time.Second

// connection is one that is replaced when it is dead.
type connection struct{ *stdlib.Conn }

// ResetSession implements driver.SessionResetter. It runs before a connection is used again, and pgx
// then asks one that was idle for a second for a sign of life. When the network has forgotten the
// connection there is no answer, and the system gives up only after a quarter of an hour.
func (c connection) ResetSession(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, silence)
	defer cancel()
	return c.Conn.ResetSession(ctx)
}

// lockNumber is the number of the PostgreSQL lock that every writer takes: "obhi" in ASCII.
const lockNumber = 0x6f626869

// writeLock makes writers queue on PostgreSQL as they do on SQLite. By default two PostgreSQL
// transactions do not see each other's changes, so both could decide on old facts. The lock ends with
// the transaction, and so do the settings that come with it: behind a pooler the next transaction on
// the connection may be another program's.
type writeLock struct {
	query   string
	limited bool // query takes the longest wait as its argument
}

func newWriteLock(own *pgx.ConnConfig, idle time.Duration) writeLock {
	l := writeLock{query: "SELECT "}
	if name := "idle_in_transaction_session_timeout"; !inAddress(own, name) {
		l.query += fmt.Sprintf("set_config('%s', '%d', true), ", name, idle.Milliseconds())
	}
	if name := "lock_timeout"; !inAddress(own, name) {
		l.query += "set_config('" + name + "', ?, true), "
		l.limited = true
	}
	l.query += fmt.Sprintf("pg_advisory_xact_lock(%d)", lockNumber)
	return l
}

func (l writeLock) take(t *Tx, wait time.Duration) error {
	var args []any
	if l.limited {
		args = []any{strconv.FormatInt(max(1, wait.Milliseconds()), 10)}
	}
	_, err := t.Exec(l.query, args...)
	return err
}

// lockHolder describes the connection that holds the lock, for the log. ErrNotFound means that
// PostgreSQL answered and none does.
func (d *DB) lockHolder() (about []any, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), silence)
	defer cancel()
	err = d.Read(ctx, func(t *Tx) error {
		var pid, seconds int64
		var program, from, state string
		err := t.Row(`SELECT a.pid, COALESCE(a.application_name, ''), COALESCE(host(a.client_addr), ''), COALESCE(a.state, ''),
			CAST(COALESCE(EXTRACT(EPOCH FROM clock_timestamp() - a.state_change), 0) AS BIGINT)
			FROM pg_locks l JOIN pg_stat_activity a ON a.pid = l.pid
			WHERE l.locktype = 'advisory' AND l.granted AND l.classid = 0 AND l.objid = ? AND l.objsubid = 1
			AND l.database = (SELECT oid FROM pg_database WHERE datname = current_database())`,
			[]any{lockNumber}, &pid, &program, &from, &state, &seconds)
		about = []any{"pid", pid, "program", program, "from", from, "state", state, "for", time.Duration(seconds) * time.Second}
		return err
	})
	if err != nil && ctx.Err() != nil {
		err = fmt.Errorf("no connection for reading was free and answered within %v", silence)
	}
	return about, err
}
