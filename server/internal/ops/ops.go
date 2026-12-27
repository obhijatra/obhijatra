// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Package ops does the server's housekeeping: small jobs that run now and then as long as it is up.
package ops

import (
	"context"
	"fmt"
	"log/slog"
	"runtime/debug"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/clock"
	"github.com/obhijatra/obhijatra/server/internal/data"
	"github.com/obhijatra/obhijatra/server/internal/forms"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// Job is something to do every so often. It must be safe to break off when ctx ends.
type Job struct {
	Name  string
	Every time.Duration
	// Do returns how many things it cleared away or put right.
	Do func(ctx context.Context) (int, error)
}

// step is how often Run looks whether a job is due, and how long after the start the first ones run:
// the server first has to answer the people who are waiting for it.
const step = time.Minute

// Jobs are those that every server needs. devices clears up after devices: packages that never
// became complete, old files in the incoming folder, and old notes about what was removed. audience ends
// live sessions and deletes their answers when their time is over.
func Jobs(s *site.Site, devices func(context.Context) error, audience func(context.Context) (int, error)) []Job {
	return []Job{
		{"uploads that no form uses", time.Hour, forms.Service{Site: s}.CleanUploads},
		{"files that nothing uses", time.Hour, s.CleanFiles},
		{"ended sessions and old codes", time.Hour, func(ctx context.Context) (int, error) {
			var n int64
			err := s.DB.Write(ctx, func(t *store.Tx) (err error) {
				now, idle := s.Clock(), time.Duration(s.Settings().SessionIdleMinutes)*time.Minute
				n, err = t.CleanAccess(now.UnixMilli(), now.Add(-idle).UnixMilli())
				return err
			})
			return int(n), err
		}},
		{"edits that waited for their record", time.Hour, data.New(s).JoinWaiting},
		{"answers that nobody will ask for again", time.Hour, func(ctx context.Context) (int, error) {
			var n int64
			err := s.DB.Write(ctx, func(t *store.Tx) (err error) {
				n, err = t.CleanAttempts(s.Clock().Add(-24 * time.Hour).UnixMilli())
				return err
			})
			return int(n), err
		}},
		{"live sessions whose time is over", 5 * time.Minute, audience},
		{"what devices left behind", 6 * time.Hour, func(ctx context.Context) (int, error) { return 0, devices(ctx) }},
	}
}

// Scheduler runs jobs one at a time, so that they never slow the server down together.
type Scheduler struct {
	clock clock.Clock
	log   *slog.Logger
	jobs  []Job
	next  []time.Time // when each job is due; zero means now
}

// New returns a scheduler for these jobs.
func New(c clock.Clock, log *slog.Logger, jobs []Job) *Scheduler {
	return &Scheduler{clock: c, log: log, jobs: jobs, next: make([]time.Time, len(jobs))}
}

// Run does each job soon after the start and then at its intervals, until ctx ends. When it returns,
// nothing is running any more.
func (s *Scheduler) Run(ctx context.Context) {
	tick := time.NewTicker(step)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			s.due(ctx)
		}
	}
}

// due does the jobs whose time has come.
func (s *Scheduler) due(ctx context.Context) {
	for i, j := range s.jobs {
		if ctx.Err() != nil {
			return
		}
		// A job that is further away than its interval was planned before the clock was put right.
		if wait := s.next[i].Sub(s.clock()); wait > 0 && wait <= j.Every {
			continue
		}
		n, err := do(ctx, j)
		switch {
		case err != nil && ctx.Err() == nil:
			s.log.Error("housekeeping failed; it will be tried again", "job", j.Name, "error", err)
		case n > 0:
			s.log.Info("housekeeping", "job", j.Name, "done", n)
		}
		s.next[i] = s.clock().Add(j.Every)
	}
}

// do keeps a mistake in one job from stopping the server.
func do(ctx context.Context, j Job) (n int, err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("%v\n%s", p, debug.Stack())
		}
	}()
	return j.Do(ctx)
}
