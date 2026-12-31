// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package store

import (
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
)

// BlobRefs returns the columns that are known to name stored files, as "table.column".
func BlobRefs() []string {
	var out []string
	for _, r := range blobRefs {
		out = append(out, r.table+"."+r.column)
	}
	return out
}

// WithLimits is c with short waits, so that a test does not take minutes.
func (c Config) WithLimits(slow, busy, start, idle time.Duration) Config {
	c.limits = limits{slow: slow, busy: busy, start: start, idle: idle, connect: defaultLimits.connect, dead: defaultLimits.dead}
	return c
}

// WithConnectLimit is c, after WithLimits, with another limit for new connections.
func (c Config) WithConnectLimit(connect time.Duration) Config {
	c.limits.connect = connect
	return c
}

// WithDeadLimit is c, after WithLimits, with another limit for connections on which nothing is heard.
func (c Config) WithDeadLimit(dead time.Duration) Config {
	c.limits.dead = dead
	return c
}

const InProject = inProject

// ByID is the statement of SubmissionsByID.
func ByID(k Kind, ids []string, scopes ...authz.Scope) (string, []any) { return k.byID(ids, scopes) }
