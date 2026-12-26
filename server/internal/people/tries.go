// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package people

import (
	"time"

	"github.com/obhijatra/obhijatra/server/internal/recent"
)

const (
	loginTries = 10
	loginLock  = 15 * time.Minute
)

// tries counts wrong passwords in a row.
type tries struct{ n, until int64 }

// wrongTries holds what the database does not: tries from one network for one address, and tries for
// addresses nobody has, so that they behave like the others. A key is a keyed hash, which includes
// the password hash, so that a new password also ends the waits that came before it.
var wrongTries = recent.New[tries](20_000)

// waitAfter returns how long to wait after the nth wrong try in a row: 15 minutes after the tenth and
// after every five more. For one network that grows to 30 minutes and then an hour, but no further: a
// whole office or mobile network can stand behind one address.
func waitAfter(n int64, grows bool) time.Duration {
	switch {
	case n < loginTries || n%5 != 0:
		return 0
	case grows:
		return loginLock << min((n-loginTries)/5, 2)
	}
	return loginLock
}

// countWrong counts one wrong try, or reports false when key has to wait and the try does not count.
func countWrong(key string, now int64, grows bool) (counted bool) {
	wrongTries.Change(key, func(v *tries) {
		if v.until > now {
			return
		}
		counted = true
		v.n++
		if w := waitAfter(v.n, grows); w > 0 {
			v.until = now + w.Milliseconds()
		}
	})
	return counted
}
