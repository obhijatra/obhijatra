// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package store

import (
	"errors"
	"strings"

	"github.com/ncruces/go-sqlite3"
	"golang.org/x/text/unicode/norm"

	"github.com/obhijatra/obhijatra/server/internal/numeral"
)

// addFunctions gives a new SQLite connection what PostgreSQL has and SQLite does not: lower() for the
// letters of every language, composed(), which is normalize() there, and answer_number()
// and answer_amount(), which return what Numeric and Amount say.
func addFunctions(c *sqlite3.Conn) error {
	const flags = sqlite3.DETERMINISTIC | sqlite3.INNOCUOUS
	return errors.Join(
		c.CreateFunction("lower", 1, flags, func(ctx sqlite3.Context, arg ...sqlite3.Value) {
			if arg[0].Type() != sqlite3.NULL {
				ctx.ResultText(strings.ToLower(arg[0].Text()))
			}
		}),
		c.CreateFunction("composed", 1, flags, func(ctx sqlite3.Context, arg ...sqlite3.Value) {
			if arg[0].Type() != sqlite3.NULL {
				ctx.ResultText(norm.NFC.String(arg[0].Text()))
			}
		}),
		c.CreateFunction("answer_number", 1, flags, func(ctx sqlite3.Context, arg ...sqlite3.Value) {
			if n, ok := numeral.Parse(arg[0].Text()); ok {
				ctx.ResultFloat(n)
			}
		}),
		c.CreateFunction("answer_amount", 1, flags, func(ctx sqlite3.Context, arg ...sqlite3.Value) {
			if n, ok := numeral.Parse(arg[0].Text()); ok && !numeral.IsCode(arg[0].Text()) {
				ctx.ResultFloat(n)
			}
		}),
	)
}
