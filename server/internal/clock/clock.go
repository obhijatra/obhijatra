// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Package clock lets tests control time.
package clock

import "time"

// Clock tells the time.
type Clock func() time.Time

// System is the machine's clock.
func System() time.Time { return time.Now() }

// Ms returns milliseconds since 1970, the unit used in the database and in every contract.
func (c Clock) Ms() int64 { return c().UnixMilli() }
