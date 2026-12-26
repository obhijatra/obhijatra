// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package osp

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/store"
)

const (
	day = 24 * time.Hour
	// partLife is how long the partly received files of a package are kept without progress.
	partLife = 30 * day
	// removedLife is how long devices can be away and still be told what was removed. One that was
	// away longer starts from the beginning.
	removedLife = 90 * day
	// strayLife is how long a file nobody knows may lie among the incoming ones; it may belong to
	// a request that is still running.
	strayLife = day
)

// Run cleans now and then until ctx ends.
func (s *Server) Run(ctx context.Context) {
	tick := time.NewTicker(6 * time.Hour)
	defer tick.Stop()
	for {
		if err := s.Clean(ctx); err != nil && ctx.Err() == nil {
			s.Site.Log.Error("cleaning up after devices failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// Clean removes what broken-off uploads left behind, old notes about removed objects, and signing keys
// that no device counts on any more.
func (s *Server) Clean(ctx context.Context) error {
	s.nonces.clean()
	return errors.Join(s.cleanStale(ctx), s.cleanStrays(ctx), s.cleanRemoved(ctx),
		s.Site.DB.Write(ctx, (*store.Tx).ForgetSignKeys))
}

// cleanStale drops the partial files of packages that nothing was added to for a month.
func (s *Server) cleanStale(ctx context.Context) error {
	for {
		var stale []store.PackageKey
		err := s.Site.DB.Read(ctx, func(t *store.Tx) (err error) {
			stale, err = t.StalePackages(s.Site.Clock.Ms()-partLife.Milliseconds(), 100)
			return err
		})
		if err != nil || len(stale) == 0 {
			return err
		}
		for _, pkg := range stale {
			if err := s.dropParts(ctx, pkg); err != nil {
				return err
			}
		}
	}
}

func (s *Server) dropParts(ctx context.Context, pkg store.PackageKey) error {
	defer s.locks.lock(pkg)()
	fresh := false
	var blobs []store.PackageBlob
	err := s.Site.DB.Write(ctx, func(t *store.Tx) error {
		p, err := t.Package(pkg)
		if err != nil {
			return err
		}
		// The device may have come back while this one waited its turn.
		if fresh = p.UpdatedAt >= s.Site.Clock.Ms()-partLife.Milliseconds(); fresh {
			return nil
		}
		if blobs, err = t.PackageBlobs(pkg); err != nil {
			return err
		}
		return t.ForgetPartFiles(pkg)
	})
	if err != nil || fresh {
		return err
	}
	for _, b := range blobs {
		if err := os.Remove(s.partPath(pkg, b.SHA)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

// cleanStrays removes incoming files that no unfinished package counts on: those of requests that
// ended with the program, and of packages that were finished just before it did.
func (s *Server) cleanStrays(ctx context.Context) error {
	dir := s.Site.Blobs.Incoming()
	files, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, f := range files {
		info, err := f.Info()
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if s.Site.Clock().Sub(info.ModTime()) < strayLife {
			continue
		}
		if pkg, sha, ok := partName(f.Name()); ok {
			if used, err := s.partUsed(ctx, pkg, sha); err != nil {
				return err
			} else if used {
				continue
			}
		}
		if err := os.Remove(filepath.Join(dir, f.Name())); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return ctx.Err()
}

// partName reverses partPath.
func partName(name string) (pkg store.PackageKey, sha string, ok bool) {
	const id = 36
	rest, ok := strings.CutPrefix(name, partPrefix)
	if !ok || len(rest) != id+1+id+1+64 {
		return pkg, "", false
	}
	return store.PackageKey{Device: rest[:id], ID: rest[id+1 : 2*id+1]}, rest[2*id+2:], true
}

func (s *Server) partUsed(ctx context.Context, pkg store.PackageKey, sha string) (used bool, err error) {
	err = s.Site.DB.Read(ctx, func(t *store.Tx) error {
		bs, err := t.PackageBlobs(pkg)
		for _, b := range bs {
			used = used || b.SHA == sha && b.Have > 0
		}
		return err
	})
	return used, err
}

// cleanRemoved clears notes about objects removed long ago. Without this they would only grow.
func (s *Server) cleanRemoved(ctx context.Context) error {
	now := s.Site.Clock.Ms()
	return s.Site.DB.Write(ctx, func(t *store.Tx) error {
		if err := t.MarkChanges(now); err != nil {
			return err
		}
		floor, err := t.ForgetRemoved(now - removedLife.Milliseconds())
		if err != nil || floor == 0 {
			return err
		}
		return t.PutSetting(floorKey, floor, now)
	})
}
