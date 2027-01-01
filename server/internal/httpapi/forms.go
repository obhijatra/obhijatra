// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"encoding/json"
	"errors"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/forms"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/xform"
)

// FormOut is a form with its counts.
type FormOut struct {
	ID        string `json:"id"`
	Project   string `json:"project"`
	XMLFormID string `json:"xml_form_id"`
	Name      string `json:"name"`
	// Status is draft (never published), open, closing or closed.
	Status string `json:"status"`
	// Access is project or listed; People counts who is on the list.
	Access     string               `json:"access"`
	People     int64                `json:"people"`
	Settings   FormSettings         `json:"settings"`
	Encryption store.FormEncryption `json:"encryption"`
	// VersionID, Version and PublishedAt describe the current version; empty before the first.
	VersionID   string `json:"version_id"`
	Version     string `json:"version"`
	PublishedAt int64  `json:"published_at"`
	// Draft is the unpublished version, if there is one.
	Draft *FormDraftNote `json:"draft"`
	// Records and LastAt leave out what was deleted or put aside, as lists, charts and exports do. They
	// are null for someone who may not see totals, or only those of some rows. The summary counts what
	// they may see.
	Records *int64 `json:"records"`
	LastAt  *int64 `json:"last_at"`
	// Kept counts what is there all the same, also put aside or in the bin: what deleting the form costs, and
	// what stands in the way of turning the encryption off. Null like Records.
	Kept      *int64 `json:"kept"`
	CreatedAt int64  `json:"created_at"`
	UpdatedAt int64  `json:"updated_at"`
	Revision  string `json:"revision"`
}

// FormDraftNote says that a form has a draft.
type FormDraftNote struct {
	ID         string `json:"id"`
	Version    string `json:"version"`
	SavedAt    int64  `json:"saved_at"`
	Unfinished bool   `json:"unfinished"`
}

// FormSettings are the settings of a form that need no new version.
type FormSettings struct {
	AutoSend      bool `json:"auto_send"`
	KeepSentDays  int  `json:"keep_sent_days"`
	AllowEditSent bool `json:"allow_edit_sent"`
}

// FormIn changes a form that still is as the page saw it.
type FormIn struct {
	Name     string       `json:"name"`
	Status   string       `json:"status"`
	Access   string       `json:"access"`
	Settings FormSettings `json:"settings"`
	Revision string       `json:"revision"`
}

// FormEncryptionIn chooses who can read new records of a form that still is as the page saw it.
type FormEncryptionIn struct {
	Mode       string   `json:"mode"`
	Recipients []string `json:"recipients,omitempty"`
	Holders    []string `json:"holders,omitempty"`
	Revision   string   `json:"revision"`
}

// FormNew adds a form with its first draft. Without a name it takes the title of the XForm.
type FormNew struct {
	Name  string      `json:"name"`
	Draft FormDraftIn `json:"draft"`
}

// FormDraftIn saves a draft. Files are uploaded first and named here by their hash; files of an
// earlier draft or version can be named again. The XForm and its CSV, XML and GeoJSON files are kept
// with their text composed (contracts/xform-profile.md, section 3), and then have another hash.
type FormDraftIn struct {
	// Base is the saved_at of the draft that was changed, or 0 when there was none.
	Base int64 `json:"base"`
	// From is the ID of the version in use with which a first draft begins. If another one has been published
	// since, the draft is refused with "draft_changed".
	From       string `json:"from,omitempty"`
	XForm      string `json:"xform"`
	Source     string `json:"source,omitempty"`
	SourceName string `json:"source_name,omitempty"`
	// Workbook is a JSON file. Without it, the form keeps its workbook while the XForm is the same.
	Workbook string `json:"workbook,omitempty"`
	// Unfinished says that the workbook is newer than the XForm, because the converter found mistakes in it. The
	// XForm is then the last one without mistakes, and the draft cannot be published.
	Unfinished bool            `json:"unfinished,omitempty"`
	Converter  forms.Converter `json:"converter"`
	Files      []FormFileIn    `json:"files"`
	Notes      string          `json:"notes"`
}

// FormFileIn is an attachment: an uploaded file or a shared list, by ID.
type FormFileIn struct {
	Name   string `json:"name"`
	SHA256 string `json:"sha256,omitempty"`
	List   string `json:"list,omitempty"`
}

// FormFileOut is an attachment of a version.
type FormFileOut struct {
	Name   string `json:"name"`
	Type   string `json:"type"`
	SHA256 string `json:"sha256,omitempty"`
	Size   int64  `json:"size,omitempty"`
	List   string `json:"list,omitempty"`
}

// FormVersionOut is a version without its content.
type FormVersionOut struct {
	ID          string          `json:"id"`
	Version     string          `json:"version"`
	State       string          `json:"state"`
	Title       string          `json:"title"`
	Notes       string          `json:"notes"`
	XForm       string          `json:"xform"`
	XFormSize   int64           `json:"xform_size"`
	Source      string          `json:"source,omitempty"`
	SourceName  string          `json:"source_name,omitempty"`
	Converter   forms.Converter `json:"converter"`
	SavedAt     int64           `json:"saved_at"`
	PublishedAt int64           `json:"published_at"`
	PublishedBy string          `json:"published_by"`
}

// FormVersionDetail is a version with its questions. Very long lists of choices are left out of the
// schema and marked with choices_cut; they are in the XForm.
type FormVersionDetail struct {
	Version     FormVersionOut `json:"version"`
	Files       []FormFileOut  `json:"files"`
	HasWorkbook bool           `json:"has_workbook"`
	Schema      *xform.Schema  `json:"schema"`
}

// FormDraftOut is a draft with what a designer should know before publishing it.
type FormDraftOut struct {
	Draft FormVersionDetail `json:"draft"`
	// SavedBy is who saved it last; the name is empty when nobody knows any more.
	SavedBy FormPersonOut `json:"saved_by"`
	// Unfinished says that the workbook is newer than the XForm, and with it than everything else here.
	Unfinished bool `json:"unfinished"`
	// Changes are the differences from the current version.
	Changes  []xform.Change       `json:"changes"`
	Missing  []forms.NeededFile   `json:"missing"`
	Warnings []forms.DraftWarning `json:"warnings"`
	// Blocks are reasons why it cannot be published: draft_unfinished, version_needed, version_taken, lists_unfit,
	// lists_encrypted, files_missing.
	Blocks []string `json:"blocks"`
}

// PublishIn publishes the draft that was saved at Base.
type PublishIn struct {
	Base           int64  `json:"base"`
	Notes          string `json:"notes"`
	AcceptWarnings bool   `json:"accept_warnings"`
	AcceptDangers  bool   `json:"accept_dangers"`
}

// FormPeopleIn says who may fill in a form: with access "listed" the people on the list, by ID. With
// access "project" that is everybody in the team, and the list stays as it is. Revision is that of what
// the page saw.
type FormPeopleIn struct {
	Access   string   `json:"access"`
	People   []string `json:"people"`
	Revision string   `json:"revision"`
}

// FormPeopleOut is the same with names.
type FormPeopleOut struct {
	Access   string          `json:"access"`
	People   []FormPersonOut `json:"people"`
	Revision string          `json:"revision"`
}

// FormPersonOut is someone on the list of a form.
type FormPersonOut struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// UploadOut is the answer to an upload.
type UploadOut struct {
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

// maxSchema is the most JSON that the questions of a form take in one answer.
const maxSchema = 4 << 20

func init() {
	statuses := map[string]int{
		"invalid": 422, forms.ErrWarnings.Code: 409, forms.ErrDangers.Code: 409, forms.ErrFormIDTaken.Code: 409, forms.ErrFormIDChanged.Code: 409,
		forms.ErrDraftChanged.Code: 409, forms.ErrNoDraft.Code: 404, forms.ErrUnfinished.Code: 409, forms.ErrNotPublished.Code: 409, forms.ErrEncryptionFixed.Code: 409, forms.ErrListsEncrypted.Code: 409, forms.ErrListsEarlier.Code: 409, forms.ErrArchived.Code: 409, "files_missing": 422, "lists_unfit": 422,
	}
	problemHooks = append(problemHooks, func(err error) (Problem, bool) {
		var p forms.Problem
		if !errors.As(err, &p) || statuses[p.Code] == 0 {
			return Problem{}, false
		}
		return Problem{Status: statuses[p.Code], Code: p.Code, Detail: p.Detail, Fields: p.Fields}, true
	})
}

func (a *API) formRoutes() {
	fs := forms.Service{Site: a.Site}
	a.formReading(fs)
	a.formDrafts(fs)
	a.formManaging(fs)
	a.formDownloads()
}

// ofForm finds the project of the {form} in the address.
func ofForm(t *store.Tx, r *http.Request) (string, error) {
	form := r.PathValue("form")
	if !id.Valid(form) {
		return "", store.ErrNotFound
	}
	f, err := t.Form(form)
	return f.Project, err
}

func (a *API) formReading(fs forms.Service) {
	route(a, "GET /api/v1/projects/{project}/forms", Project(authz.FormRead, InPath).ForPrograms(Doc{Area: "forms", ID: "listForms",
		About: "The forms of a project."}), func(r *Req, _ None) (out []FormOut, err error) {
		out = []FormOut{}
		err = a.Site.DB.Read(r.Ctx(), func(t *store.Tx) error {
			list, err := t.FormSummaries(r.Project)
			if err != nil {
				return err
			}
			for _, f := range list {
				o, err := formOut(r, f)
				if err != nil {
					return err
				}
				out = append(out, o)
			}
			return nil
		})
		return out, err
	})
	route(a, "GET /api/v1/forms/{form}", Project(authz.FormRead, ofForm).ForPrograms(Doc{Area: "forms", ID: "getForm",
		About: "One form."}), func(r *Req, _ None) (FormOut, error) {
		return a.oneForm(r, r.Path("form"))
	})
	route(a, "GET /api/v1/forms/{form}/versions", Project(authz.FormRead, ofForm), func(r *Req, _ None) (out []FormVersionOut, err error) {
		out = []FormVersionOut{}
		err = a.Site.DB.Read(r.Ctx(), func(t *store.Tx) error {
			names, err := t.FormPublishers(r.Path("form"))
			if err != nil {
				return err
			}
			vs, err := t.FormVersions(r.Path("form"))
			if err != nil {
				return err
			}
			for _, v := range vs {
				o, err := formVersionOut(v, names)
				if err != nil {
					return err
				}
				out = append(out, o)
			}
			return nil
		})
		return out, err
	})
	route(a, "GET /api/v1/forms/{form}/versions/{version}", Project(authz.FormRead, ofForm), func(r *Req, _ None) (out FormVersionDetail, err error) {
		if !id.Valid(r.Path("version")) {
			return out, store.ErrNotFound
		}
		err = a.Site.DB.Read(r.Ctx(), func(t *store.Tx) error {
			_, v, schema, err := fs.Version(t, r.Path("version"))
			if err != nil {
				return err
			}
			if v.Form != r.Path("form") {
				return store.ErrNotFound
			}
			names, err := t.FormPublishers(v.Form)
			if err != nil {
				return err
			}
			files, err := t.FormFiles(v.ID)
			if err != nil {
				return err
			}
			has, err := t.HasWorkbook(v.ID)
			if err != nil {
				return err
			}
			version, err := formVersionOut(v, names)
			out = FormVersionDetail{version, formFilesOut(files), has, schema}
			return err
		})
		if err != nil {
			return out, err
		}
		out.Schema = out.Schema.Within(maxSchema)
		return out, nil
	})
}

func (a *API) formDrafts(fs forms.Service) {
	raw(a, "POST /api/v1/projects/{project}/uploads", Project(authz.FormEdit, InPath), func(r *Req) error {
		if err := r.atMost(a.Site.Settings().Policy.MaxFileBytes); err != nil {
			return err
		}
		sha, size, err := fs.Upload(r.Ctx(), r.Project, r.Body, formsBy(r))
		if err != nil {
			return err
		}
		return writeJSON(r.W, http.StatusOK, UploadOut{sha, size})
	})
	route(a, "POST /api/v1/projects/{project}/forms", Project(authz.FormEdit, InPath), func(r *Req, in FormNew) (FormOut, error) {
		f, err := fs.Create(r.Ctx(), r.Project, in.Name, in.Draft.draft(), formsBy(r))
		if err != nil {
			return FormOut{}, err
		}
		return a.oneForm(r, f.ID)
	})
	route(a, "GET /api/v1/forms/{form}/draft", Project(authz.FormEdit, ofForm), func(r *Req, _ None) (FormDraftOut, error) {
		return a.oneDraft(r, fs)
	})
	route(a, "PUT /api/v1/forms/{form}/draft", Project(authz.FormEdit, ofForm), func(r *Req, in FormDraftIn) (FormDraftOut, error) {
		if err := fs.SaveDraft(r.Ctx(), r.Path("form"), in.draft(), formsBy(r)); err != nil {
			return FormDraftOut{}, err
		}
		return a.oneDraft(r, fs)
	})
	route(a, "DELETE /api/v1/forms/{form}/draft", Project(authz.FormEdit, ofForm), func(r *Req, _ None) (None, error) {
		return None{}, fs.DiscardDraft(r.Ctx(), r.Path("form"), formsBy(r))
	})
	route(a, "POST /api/v1/forms/{form}/publish", Project(authz.FormPublish, ofForm), func(r *Req, in PublishIn) (FormOut, error) {
		p := forms.Publication{Draft: in.Base, Notes: in.Notes, AcceptWarnings: in.AcceptWarnings, AcceptDangers: in.AcceptDangers}
		if _, err := fs.Publish(r.Ctx(), r.Path("form"), p, formsBy(r)); err != nil {
			return FormOut{}, err
		}
		return a.oneForm(r, r.Path("form"))
	})
}

func (a *API) formManaging(fs forms.Service) {
	route(a, "PUT /api/v1/forms/{form}", Project(authz.FormPublish, ofForm), func(r *Req, in FormIn) (FormOut, error) {
		r.sawForm(in.Revision)
		c := forms.Change{Name: in.Name, Status: in.Status, Access: in.Access, Settings: forms.Settings(in.Settings)}
		if err := fs.Update(r.Ctx(), r.Path("form"), c, formsBy(r)); err != nil {
			return FormOut{}, err
		}
		return a.oneForm(r, r.Path("form"))
	})
	route(a, "GET /api/v1/forms/{form}/people", Project(authz.FormPublish, ofForm), func(r *Req, _ None) (FormPeopleOut, error) {
		return a.formPeople(r)
	})
	route(a, "PUT /api/v1/forms/{form}/people", Project(authz.FormPublish, ofForm), func(r *Req, in FormPeopleIn) (FormPeopleOut, error) {
		r.saw(in.Revision, func(t *store.Tx) (string, error) {
			people, err := formPeople(t, r.Path("form"))
			return people.Revision, err
		})
		if err := fs.SetPeople(r.Ctx(), r.Path("form"), in.Access, in.People, formsBy(r)); err != nil {
			return FormPeopleOut{}, err
		}
		return a.formPeople(r)
	})
	route(a, "PUT /api/v1/forms/{form}/encryption", Project(authz.FormPublish, ofForm).Confirmed(), func(r *Req, in FormEncryptionIn) (FormOut, error) {
		r.sawForm(in.Revision)
		e := store.FormEncryption{Mode: in.Mode, Recipients: in.Recipients, Holders: in.Holders}
		if err := fs.SetEncryption(r.Ctx(), r.Path("form"), e, formsBy(r)); err != nil {
			return FormOut{}, err
		}
		return a.oneForm(r, r.Path("form"))
	})
	route(a, "DELETE /api/v1/forms/{form}", Project(authz.FormDelete, ofForm).Confirmed(), func(r *Req, _ None) (None, error) {
		return None{}, fs.Delete(r.Ctx(), r.Path("form"), formsBy(r))
	})
}

// formDownloads serves the parts of a version. A draft's ID works here too, for those who may edit.
func (a *API) formDownloads() {
	const at = "GET /api/v1/forms/{form}/versions/{version}"
	raw(a, at+"/xform", Project(authz.FormRead, ofForm), func(r *Req) error {
		f, v, err := a.versionToDownload(r)
		if err != nil {
			return err
		}
		return a.download(r, v.XFormSHA, strings.TrimSuffix(f.XMLFormID+"-"+v.Version, "-")+".xml")
	})
	raw(a, at+"/source", Project(authz.FormRead, ofForm), func(r *Req) error {
		_, v, err := a.versionToDownload(r)
		if err != nil {
			return err
		}
		return a.download(r, v.SourceSHA, v.SourceName)
	})
	raw(a, at+"/workbook", Project(authz.FormRead, ofForm), func(r *Req) error {
		f, v, err := a.versionToDownload(r)
		if err != nil {
			return err
		}
		var workbook json.RawMessage
		err = a.Site.DB.Read(r.Ctx(), func(t *store.Tx) error {
			workbook, err = t.FormWorkbook(v.ID)
			return err
		})
		if err != nil {
			return err
		}
		asDownload(r.W, f.XMLFormID+".json")
		_, err = r.W.Write(workbook)
		return err
	})
	raw(a, at+"/files/{name}", Project(authz.FormRead, ofForm), func(r *Req) error {
		_, v, err := a.versionToDownload(r)
		if err != nil {
			return err
		}
		var files []store.FormFile
		err = a.Site.DB.Read(r.Ctx(), func(t *store.Tx) error {
			files, err = t.FormFiles(v.ID)
			return err
		})
		if err != nil {
			return err
		}
		for _, f := range files {
			if f.Name != r.Path("name") {
				continue
			}
			if f.List != "" {
				return Problem{Status: http.StatusConflict, Code: "file_is_list"}
			}
			return a.download(r, f.SHA, f.Name)
		}
		return store.ErrNotFound
	})
}

func (a *API) versionToDownload(r *Req) (f store.Form, v store.FormVersion, err error) {
	if !id.Valid(r.Path("version")) {
		return f, v, store.ErrNotFound
	}
	err = a.Site.DB.Read(r.Ctx(), func(t *store.Tx) error {
		if f, err = t.Form(r.Path("form")); err != nil {
			return err
		}
		v, err = t.FormVersion(r.Path("version"))
		return err
	})
	if err == nil && (v.Form != f.ID || v.State != "published" && !authz.Can(r.Who, authz.FormEdit, f.Project)) {
		err = store.ErrNotFound
	}
	return f, v, err
}

// download sends a stored file to be saved, never to be opened in the browser.
func (a *API) download(r *Req, sha, name string) error {
	f, err := a.Site.Blobs.Open(sha)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	asDownload(r.W, name)
	http.ServeContent(r.W, r.Request, "", time.Time{}, f)
	return nil
}

// Types a browser can show in a page without running anything. Everything else is just bytes.
var harmless = map[string]bool{
	"text/csv": true, "application/json": true, "image/png": true, "image/jpeg": true, "image/gif": true, "image/webp": true,
	"audio/mpeg": true, "audio/mp4": true, "audio/aac": true, "audio/wav": true, "audio/ogg": true, "audio/amr": true,
	"video/mp4": true, "video/webm": true, "video/3gpp": true,
}

func asDownload(w http.ResponseWriter, name string) {
	kind := forms.TypeOf(name)
	if !harmless[kind] {
		kind = "application/octet-stream"
	}
	name = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`/\:*?"<>|`, r) {
			return '_'
		}
		return r
	}, name)
	w.Header().Set("Content-Type", kind)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
}

func formsBy(r *Req) forms.By { return forms.By{Who: r.Who, IP: r.Origin.IP} }

func (in FormDraftIn) draft() forms.Draft {
	d := forms.Draft{Base: in.Base, From: in.From, XForm: in.XForm, Source: in.Source, SourceName: in.SourceName, Workbook: in.Workbook, Unfinished: in.Unfinished, Converter: in.Converter, Notes: in.Notes}
	for _, f := range in.Files {
		d.Files = append(d.Files, forms.File{Name: f.Name, SHA: f.SHA256, List: f.List})
	}
	return d
}

func formOut(r *Req, f store.FormSummary) (FormOut, error) {
	settings, err := forms.SettingsOf(f.Form)
	out := FormOut{
		ID: f.ID, Project: f.Project, XMLFormID: f.XMLFormID, Name: f.Name, Status: f.Status, Access: f.Access, People: f.People,
		Settings: FormSettings(settings), Encryption: f.Encryption, VersionID: f.CurrentVersion, Version: f.Version, PublishedAt: f.PublishedAt,
		CreatedAt: f.CreatedAt, UpdatedAt: f.UpdatedAt, Revision: formRevision(f.Form, settings),
	}
	if !authz.SeesNames(r.Who, f.Project) {
		out.Encryption.Holders = nil
	}
	if allTotals(r.Who, f.Project) {
		out.Records, out.LastAt, out.Kept = &f.Records, &f.LastAt, &f.Kept
	}
	if f.Draft != "" {
		out.Draft = &FormDraftNote{f.Draft, f.DraftVersion, f.DraftAt, f.Unfinished}
	}
	return out, err
}

func (a *API) oneForm(r *Req, form string) (out FormOut, err error) {
	err = a.Site.DB.Read(r.Ctx(), func(t *store.Tx) error {
		f, err := t.FormSummary(form)
		if err != nil {
			return err
		}
		out, err = formOut(r, f)
		return err
	})
	return out, err
}

func (a *API) oneDraft(r *Req, fs forms.Service) (FormDraftOut, error) {
	var c forms.Check
	err := a.Site.DB.Read(r.Ctx(), func(t *store.Tx) error {
		f, err := t.Form(r.Path("form"))
		if err != nil {
			return err
		}
		c, err = fs.Check(t, f)
		return err
	})
	if err != nil {
		return FormDraftOut{}, err
	}
	version, err := formVersionOut(c.Draft, nil)
	detail := FormVersionDetail{version, formFilesOut(c.Files), c.HasWorkbook, c.Schema.Within(maxSchema)}
	return FormDraftOut{detail, FormPersonOut{c.Draft.UpdatedBy, c.SavedBy}, c.Draft.Unfinished, c.Changes, c.Missing, c.Warnings, c.Blocks}, err
}

func (a *API) formPeople(r *Req) (out FormPeopleOut, err error) {
	err = a.Site.DB.Read(r.Ctx(), func(t *store.Tx) error {
		out, err = formPeople(t, r.Path("form"))
		return err
	})
	return out, err
}

func formPeople(t *store.Tx, form string) (FormPeopleOut, error) {
	out := FormPeopleOut{People: []FormPersonOut{}}
	f, err := t.Form(form)
	if err != nil {
		return out, err
	}
	people, err := t.FormPeople(form)
	for _, p := range people {
		out.People = append(out.People, FormPersonOut(p))
	}
	out.Access, out.Revision = f.Access, peopleRevision(f.Access, out.People)
	return out, err
}

// sawForm is saw for what is set for the form in the address.
func (r *Req) sawForm(revision string) {
	r.saw(revision, func(t *store.Tx) (string, error) {
		f, err := t.Form(r.Path("form"))
		if err != nil {
			return "", err
		}
		settings, err := forms.SettingsOf(f)
		return formRevision(f, settings), err
	})
}

func formVersionOut(v store.FormVersion, names map[string]string) (FormVersionOut, error) {
	out := FormVersionOut{
		ID: v.ID, Version: v.Version, State: v.State, Title: v.Title, Notes: v.Notes, XForm: v.XFormSHA, XFormSize: v.XFormSize,
		Source: v.SourceSHA, SourceName: v.SourceName, SavedAt: v.UpdatedAt, PublishedAt: v.PublishedAt, PublishedBy: names[v.PublishedBy],
	}
	return out, json.Unmarshal(v.Converter, &out.Converter)
}

func formFilesOut(files []store.FormFile) []FormFileOut {
	out := []FormFileOut{}
	for _, f := range files {
		out = append(out, FormFileOut{f.Name, f.Type, f.SHA, f.Size, f.List})
	}
	return out
}
