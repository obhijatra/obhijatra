// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"io"
	"runtime"
	"strings"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/licences"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// ServerOut is how the server is doing, for whoever looks after it.
type ServerOut struct {
	Version string `json:"version"`
	// System is the kind of computer the program is made for, such as "linux/arm64".
	System  string `json:"system"`
	Started int64  `json:"started"`
	Address string `json:"address"`
	// Database is "sqlite", which is part of the program, or "postgres".
	Database      string `json:"database"`
	DatabaseBytes int64  `json:"database_bytes"`
	Files         int64  `json:"files"`
	FileBytes     int64  `json:"file_bytes"`
	// Free is null when the server does not know how much room is left on the disk with the data.
	Free *int64 `json:"free"`
	// KeepFree is how much of it must stay free. With less, nothing more is taken in.
	KeepFree int64 `json:"keep_free"`
	Full     bool  `json:"full"`
	// Arriving counts records of which only a part has arrived; ArrivingSince is when the oldest began.
	Arriving      int64    `json:"arriving"`
	ArrivingSince int64    `json:"arriving_since"`
	Chores        []Chore  `json:"chores"`
	Clock         ClockOut `json:"clock"`
	// Certificate is null when something in front of the server encrypts, or nothing does.
	Certificate *CertificateOut `json:"certificate"`
	// Office is null unless the server made its certificate itself, for an office without internet.
	Office *OfficeOut `json:"office"`
}

// CertificateOut is about the certificate that the website is encrypted with.
type CertificateOut struct {
	Until int64 `json:"until"`
	// Renews says that the server gets the next one itself. Otherwise the operator puts it in place of this one.
	Renews bool `json:"renews"`
	// Late says that there should have been a new one by now.
	Late bool `json:"late"`
}

// OfficeOut is what people need who install the certificate of a server in an office without internet.
type OfficeOut struct {
	// Page is where a page explains how, without encryption; empty if there is none.
	Page string `json:"page"`
	// Elsewhere says that the server's computer does not have the address that people are given.
	Elsewhere bool `json:"elsewhere"`
	// Name is what the certificate is called in the settings of a phone.
	Name string `json:"name"`
	// Fingerprint is the SHA-256 of the certificate, and Thumbprint the SHA-1, which is all that Windows shows.
	Fingerprint string `json:"fingerprint"`
	Thumbprint  string `json:"thumbprint"`
	Until       int64  `json:"until"`
}

// Chore is a small job that the server does now and then.
type Chore struct {
	ID string `json:"id"`
	// At is when it was done last, 0 for not yet since the start.
	At     int64 `json:"at"`
	Failed bool  `json:"failed"`
}

// ClockOut is the clock of the server, by which backups are made.
type ClockOut struct {
	Now int64 `json:"now"`
	// Time is the time of day there, such as 14:05.
	Time string `json:"time"`
	// Zone is what it is ahead of the time in Greenwich, such as +06:00.
	Zone string `json:"zone"`
}

func (a *API) clockOut() ClockOut {
	now := a.Site.Clock()
	return ClockOut{Now: now.UnixMilli(), Time: now.Format("15:04"), Zone: now.Format("-07:00")}
}

func (a *API) serverRoutes() {
	route(a, "GET /api/v1/server", Site(authz.SiteManage), func(r *Req, _ None) (out ServerOut, err error) {
		s := a.Site
		out = ServerOut{Version: site.Version, System: runtime.GOOS + "/" + runtime.GOARCH, Started: a.started, Address: s.Address(),
			Database: "sqlite", KeepFree: s.Config.KeepFree, Full: s.Room() != nil, Chores: []Chore{}, Clock: a.clockOut()}
		if a.Office != nil {
			out.Office = new(a.Office())
		}
		if a.Certificate != nil {
			if c := a.Certificate(); c.Until != 0 {
				out.Certificate = &c
			}
		}
		if s.DB.Kind() == store.Postgres {
			out.Database = "postgres"
		}
		if free, known := s.FreeSpace(); known {
			out.Free = &free
		}
		if a.Chores != nil {
			for _, d := range a.Chores.Done() {
				out.Chores = append(out.Chores, Chore{d.ID, d.At, d.Failed})
			}
		}
		return out, s.DB.Read(r.Ctx(), func(t *store.Tx) (err error) {
			if out.DatabaseBytes, err = t.Size(); err != nil {
				return err
			}
			if out.Files, out.FileBytes, err = t.BlobBytes(); err != nil {
				return err
			}
			out.Arriving, out.ArrivingSince, err = t.Arriving()
			return err
		})
	})
	// For everyone who uses the program, because the authors of the libraries ask for that.
	raw(a, "GET /api/v1/licences", SignedIn(), func(r *Req) error {
		r.W.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, err := io.Copy(r.W, strings.NewReader(licences.Text))
		return err
	})
}
