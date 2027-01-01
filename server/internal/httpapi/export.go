// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/export"
	"github.com/obhijatra/obhijatra/server/internal/id"
)

// ExportIn says what to export and how.
type ExportIn export.Options

// ExportOut is an export that is ready to be downloaded from .../exports/{id} for ten minutes. It
// is made while it is downloaded, so that the browser shows it like any other download.
type ExportOut struct {
	ID string `json:"id"`
	// Name is a name for the file.
	Name string `json:"name"`
}

const (
	exportWait = 10 * time.Minute
	// Asking twice for the same is quick, so few need to be kept; one may be as large as its
	// conditions.
	exportsKept    = 200
	exportsPerson  = 10
	maxExportAsked = 64 << 10
	// A Raspberry Pi has four cores and other work to do.
	exportsAtOnce       = 4
	exportsAtOncePerson = 2
)

// exportDesk remembers what people asked for until they download it, and counts running exports.
type exportDesk struct {
	mu      sync.Mutex
	asked   []askedExport // oldest first
	running map[string]int
	total   int
}

type askedExport struct {
	id, account, form string
	options           export.Options
	until             int64
}

func (d *exportDesk) keep(x askedExport, now int64) {
	d.mu.Lock()
	defer d.mu.Unlock()
	own := 0
	for _, o := range d.asked {
		if o.account == x.account {
			own++
		}
	}
	left := d.asked[:0]
	for _, o := range d.asked {
		if o.until <= now {
			continue
		}
		if o.account == x.account && own >= exportsPerson {
			own--
			continue
		}
		left = append(left, o)
	}
	if len(left) >= exportsKept {
		left = left[1:]
	}
	d.asked = append(left, x)
}

func (d *exportDesk) find(id, account, form string, now int64) (export.Options, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, o := range d.asked {
		if o.id == id && o.account == account && o.form == form && o.until > now {
			return o.options, true
		}
	}
	return export.Options{}, false
}

// begin takes a place for a running export; end gives it back.
func (d *exportDesk) begin(account string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.total >= exportsAtOnce || d.running[account] >= exportsAtOncePerson {
		return false
	}
	d.total++
	d.running[account]++
	return true
}

func (d *exportDesk) end(account string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.total--
	if d.running[account]--; d.running[account] == 0 {
		delete(d.running, account)
	}
}

func (a *API) exportRoutes(exports export.Service) {
	const base = "/api/v1/forms/{form}/exports"
	may := Project(authz.SubmissionExport, recordFormProject)
	desk := &exportDesk{running: map[string]int{}}
	route(a, "POST "+base, may.ForPrograms(Doc{Area: "exports", ID: "askForExport",
		About: "Asks for an export and says under which ID the same key can download it during the next ten minutes. Nothing is made until then."}), func(r *Req, in ExportIn) (ExportOut, error) {
		j, err := exports.Prepare(r.Ctx(), r.Scope, r.Path("form"), export.Options(in))
		if err != nil {
			return ExportOut{}, err
		}
		if b, err := json.Marshal(in); err != nil || len(b) > maxExportAsked {
			return ExportOut{}, Problem{Status: http.StatusRequestEntityTooLarge, Code: "too_large"}
		}
		now := a.Site.Clock.Ms()
		x := askedExport{id.New(), whoAsks(r), r.Path("form"), export.Options(in), now + exportWait.Milliseconds()}
		desk.keep(x, now)
		return ExportOut{x.id, j.Name}, nil
	})
	raw(a, "GET "+base+"/{export}", may.ForPrograms(Doc{Area: "exports", ID: "downloadExport",
		About: "Downloads an export, which is made while it is sent: an answer that breaks off is not complete. As csv, a form with repeats comes as a ZIP file with a table for each.",
		Sends: export.Types()}), func(r *Req) error {
		o, ok := desk.find(r.Path("export"), whoAsks(r), r.Path("form"), a.Site.Clock.Ms())
		if !ok {
			return Problem{Status: http.StatusNotFound, Code: "not_found"}
		}
		if !desk.begin(whoAsks(r)) {
			return Problem{Status: http.StatusTooManyRequests, Code: "too_many_exports"}
		}
		defer desk.end(whoAsks(r))
		// Rights and the form may have changed since the person asked.
		j, err := exports.Prepare(r.Ctx(), r.Scope, r.Path("form"), o)
		if err != nil {
			return err
		}
		attachment(r.W, j.Name, j.Type)
		if r.Method == http.MethodHead {
			return nil
		}
		if err := j.Log(r.Ctx(), r.Origin.IP); err != nil {
			return err
		}
		return j.Write(r.Ctx(), r.W)
	})
}

// whoAsks tells people and keys of an account apart.
func whoAsks(r *Req) string {
	return r.Who.Kind + "|" + r.Who.Account + "|" + r.Who.Device + "|" + r.Who.Via
}
