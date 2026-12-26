// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package osp

import (
	"time"

	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/xform"
)

// SetStep lets a test fail between the steps of storing a package.
func (s *Server) SetStep(fn func(string) error) { s.step = fn }

// SetReader replaces the reader of records.
func (s *Server) SetReader(fn func(*xform.Schema, []byte) (*xform.Record, error)) { s.readRecord = fn }

// PartPath tells where a partly received file lies.
func (s *Server) PartPath(pkg store.PackageKey, sha string) string { return s.partPath(pkg, sha) }

// SetFinishTime replaces how long opening one package may take.
func (s *Server) SetFinishTime(d time.Duration) { s.finishTime = d }
