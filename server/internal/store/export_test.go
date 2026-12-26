// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package store

import "time"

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
