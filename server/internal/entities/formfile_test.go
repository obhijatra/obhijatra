// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package entities

import (
	"bytes"
	"strings"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

func TestTheFileThatAFormReads(t *testing.T) {
	each(t, func(p *place) {
		kamal := p.person("Kamal", "collector", authz.Rows{Kind: "own"}, vals{"area": "Hat"})
		a := p.add("রিনা দাস", vals{"village": "Hat", "size": "4"}, kamal.Account)
		b := p.add(`Say "hello", all`, vals{"village": "Char", "phone": "=1+1"}, "")
		gone := p.add("Gone", vals{"village": "Hat"}, kamal.Account)
		p.must(p.DeleteRow(ctx, p.may(p.manager, authz.ListEdit), p.list.ID, gone.ID, ""))

		const head = "name,label,__version,village,phone,size\n"
		rowA := a.ID + ",রিনা দাস,1,Hat,,4\n"
		rowB := b.ID + `,"Say ""hello"", all",1,Char,=1+1,` + "\n"
		file := func(who authz.Principal) string {
			p.Helper()
			var out bytes.Buffer
			p.read(func(t *store.Tx) error {
				l, err := t.List(p.list.ID)
				if err != nil {
					return err
				}
				return p.WriteFormFile(t, who, l, &out)
			})
			return out.String()
		}
		check := func(who authz.Principal, rows ...string) {
			p.Helper()
			got := file(who)
			if !strings.HasPrefix(got, head) || len(got) != len(head+strings.Join(rows, "")) {
				p.Errorf("got %q", got)
			}
			for _, r := range rows {
				if !strings.Contains(got, r) {
					p.Errorf("%q is missing in %q", r, got)
				}
			}
		}
		link := authz.Principal{Kind: "link", Only: []authz.Cap{authz.SubmissionCreate}, OnlyProject: p.project,
			Grants: []authz.Grant{{Project: p.project, Caps: []authz.Cap{authz.SubmissionCreate}, Rows: authz.AllRows}}}
		check(kamal, rowA, rowB)
		check(link, rowA, rowB)
		p.set(store.ListSettings{Access: "owner"})
		check(kamal, rowA)
		check(link) // nobody's rows are not those of somebody without an account
		p.set(store.ListSettings{Access: "match", Property: "village", PersonProperty: "area"})
		check(kamal, rowA)
		check(link)
	})
}
