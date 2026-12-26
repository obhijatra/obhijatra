// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package osp

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// What an office should look at on a device. The wording is in strings/devices.*.json, under
// "problem_" and the code.
const (
	// The records in its keeping.
	problemUnsent  = "unsent_long"     // it has held finished records for longer than sendWithin
	problemMissing = "records_missing" // it numbered records that never arrived
	problemNumbers = "numbers_wrong"   // it used a number twice, as a copy of a phone would
	problemRefused = "records_refused" // the server refused some of its records for good
	problemAddress = "old_address"     // it holds back switching off an earlier address of the server
	// The device itself. These say nothing about one that is cut off.
	problemUnseen  = "not_seen"       // it was silent for so long that its app does not open any more
	problemClock   = "clock_wrong"    // more than 2 days wrong
	problemSpace   = "low_space"      // hardly room for photos
	problemOld     = "app_old"        // may not begin new records
	problemCommand = "command_failed" // it could not do what it was last told
)

const (
	sendWithin = 7 * 24 * time.Hour
	// lowSpace is room for about fifty photos.
	lowSpace = 200 << 20
	// RefusedWithin is how long a refused record counts as a problem. The person has long dealt with
	// older ones, or never will.
	RefusedWithin = 30 * 24 * time.Hour
)

// Problems lists what is wrong with a device, the records first. refused counts packages refused
// within RefusedWithin, commands are its latest orders, newest first, and host is the server's present one.
func Problems(d store.Device, refused int64, commands []store.Command, p site.Policy, host string, now int64) []string {
	out := []string{}
	add := func(wrong bool, code string) {
		if wrong {
			out = append(out, code)
		}
	}
	// The device wrote the time by its own clock.
	waited := now + d.ClockSkew - d.Checkin.OldestUnsent
	add(d.Checkin.Unsent > 0 && d.Checkin.OldestUnsent > 0 && waited > sendWithin.Milliseconds(), problemUnsent)
	add(d.ChainGaps > 0, problemMissing)
	add(d.ChainBreaks > 0, problemNumbers)
	add(refused > 0, problemRefused)
	add(leftBehind(d, host, now), problemAddress)
	if d.Status != "active" {
		return out
	}
	seen := max(d.LastSeenAt, d.EnrolledAt)
	add(now-seen > int64(p.MaxOfflineDays)*24*time.Hour.Milliseconds(), problemUnseen)
	add(far(d.ClockSkew), problemClock)
	add(d.Checkin.At > 0 && d.Checkin.FreeBytes > 0 && d.Checkin.FreeBytes < lowSpace, problemSpace)
	add(olderThan(d.App, p.MinApp), problemOld)
	add(len(commands) > 0 && commands[0].Result == "failed", problemCommand)
	return out
}

// leftBehind reports whether an earlier address of the server must stay in use for this device. A browser
// ties its keys and records to the address it was opened from, so what it holds there is lost with that
// address. One that was not heard of for a week may hold more than it said.
func leftBehind(d store.Device, host string, now int64) bool {
	switch {
	case d.Platform != "web" || host == "" || d.Host == "" || d.Host == host || d.RefuseRecords:
		return false
	case d.Checkin.Unsent > 0:
		return true
	}
	return d.Status == "active" && (d.Checkin.Drafts > 0 || now-d.Checkin.At > sendWithin.Milliseconds())
}

// TellOfOldAddress warns the operator in the log while browsers still need an earlier address of the
// server (contracts/osp-v1.md, "The site item, and changing keys or address").
func TellOfOldAddress(ctx context.Context, s *site.Site) {
	host := s.Host()
	if host == "" {
		return
	}
	left, addresses := 0, []string{}
	err := s.DB.Read(ctx, func(t *store.Tx) error {
		left, addresses = 0, nil
		ds, err := t.BrowsersElsewhere(host)
		for _, d := range ds {
			if !leftBehind(d, host, s.Clock.Ms()) {
				continue
			}
			if left++; !slices.Contains(addresses, d.Host) {
				addresses = append(addresses, d.Host)
			}
		}
		return err
	})
	if err != nil {
		s.Log.Error("cannot find out whether browsers still need an earlier address of this server", "error", err)
	}
	if left > 0 {
		s.Log.Warn("browsers still hold records or drafts at an earlier address of this server, or were not heard of for a week. "+
			"A browser cannot take them along, so they are lost if that address stops working. "+
			"Keep it in use, and look on the website under Devices who has to be asked", "browsers", left, "address", strings.Join(addresses, ", "))
	}
}

// olderThan compares versions such as 0.10.2 number by number. One that cannot be read is not older:
// the app is the one that acts on it.
func olderThan(version, least string) bool {
	a, b := numbers(version), numbers(least)
	if a == nil || b == nil {
		return false
	}
	for i := range max(len(a), len(b)) {
		var x, y int
		if i < len(a) {
			x = a[i]
		}
		if i < len(b) {
			y = b[i]
		}
		if x != y {
			return x < y
		}
	}
	return false
}

func numbers(version string) []int {
	version, _, _ = strings.Cut(version, "-") // 0.2.0-beta
	var out []int
	for part := range strings.SplitSeq(version, ".") {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return nil
		}
		out = append(out, n)
	}
	return out
}
