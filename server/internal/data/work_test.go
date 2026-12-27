// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// The race detector makes this many times slower, and there is nothing in it for the detector.

//go:build !race

package data_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/data"
	"github.com/obhijatra/obhijatra/server/internal/entities"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// within runs what one phone or person does. Nobody else can save meanwhile, and gives up after 30 seconds. On a
// computer that has nothing else to do each of these takes a few seconds at most.
func (h *household) within(what string, fn func()) {
	h.t.Helper()
	began := time.Now()
	fn()
	if took := time.Since(began); took > 20*time.Second {
		h.t.Errorf("%s: everybody else has waited for %.1f s", what, took.Seconds())
	}
}

// crowd names 50 people 100 times each.
func crowd() (people []string) {
	for range 50 {
		person := id.Random()
		for range 100 {
			people = append(people, person)
		}
	}
	return people
}

// A record of less than 1 MB names people over and over and is corrected again and again, in a list that takes
// new rows only from approved records.
func TestCorrectionsOfARecordWithManyPeople(t *testing.T) {
	households(t, func(h *household) {
		h.approval()
		people, sub := crowd(), ""
		h.within("the record", func() { sub = h.arrives(h.version, h.change("uuid:1", "", 1, "Salma", people...)) })
		for n := 2; n <= 5; n++ {
			xml := h.change(fmt.Sprint("uuid:", n), fmt.Sprint("uuid:", n-1), 1, "Salma", people...)
			h.within(fmt.Sprint("correction ", n-1), func() { h.arrives(h.version, xml) })
		}
		h.within("approval", func() {
			h.must(h.svc.Review(ctx, h.scope(h.manager, authz.SubmissionReview), sub, 5, "approved", "", data.Origin{}))
		})
	})
}

// The same corrections overtake their record. When it comes, they all become part of it in one go. So no more
// than some of what they ask for can wait for that; the record says that the rest is left out.
func TestManyCorrectionsBeforeTheirRecord(t *testing.T) {
	households(t, func(h *household) {
		people, early := crowd(), ""
		for n := 2; n <= 9; n++ {
			xml := h.change(fmt.Sprint("uuid:", n), fmt.Sprint("uuid:", n-1), 1, "Selina", people...)
			h.within(fmt.Sprint("correction ", n-1), func() { early = h.sends(xml, "", "quarantined original_missing") })
		}
		h.must(h.s.DB.Read(ctx, func(t *store.Tx) error {
			n, err := t.CountHeldBack(early)
			want(h.t, "waiting changes", n, entities.MaxHeldBack)
			return err
		}))
		var sub string
		h.within("the record", func() { sub = h.arrives(h.version, h.change("uuid:1", "", 1, "Salma", people...)) })
		rec, err := h.svc.Get(ctx, h.scope(h.manager, authz.SubmissionRead), sub)
		h.must(err)
		want(h.t, "one record", fmt.Sprint(len(rec.Revisions), " ", rec.CurrentInstance), "9 uuid:9")
		h.is("Salma", 2, "people 50")
	})
}
