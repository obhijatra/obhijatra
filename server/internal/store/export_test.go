// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package store

import "time"

// WithLimits is c with short waits, so that a test does not take minutes.
func (c Config) WithLimits(slow, busy, start, idle time.Duration) Config {
	c.limits = limits{slow: slow, busy: busy, start: start, idle: idle}
	return c
}

const InProject = inProject
