// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package hooks

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/store"
)

// KindTest is the message that a person sends to try a webhook.
const KindTest = "test"

// body is what another program receives (contracts/webhooks-v1.md, section 2).
type body struct {
	Type      string `json:"type"`
	Timestamp string `json:"timestamp"`
	Data      about  `json:"data"`
}

type about struct {
	Project projectAbout `json:"project"`
	Form    *formAbout   `json:"form,omitempty"`
	Record  *recordAbout `json:"record,omitempty"`
}

type projectAbout struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type formAbout struct {
	ID        string `json:"id"`
	XMLFormID string `json:"xml_form_id,omitempty"`
	Name      string `json:"name,omitempty"`
	Version   string `json:"version,omitempty"`
}

type recordAbout struct {
	ID string `json:"id"`
	// The rest is missing for a record that is gone.
	*recordNow
}

type recordNow struct {
	Instance    string `json:"instance"`
	Rev         int64  `json:"rev"`
	Title       string `json:"title,omitempty"`
	Review      string `json:"review"`
	Source      string `json:"source"`
	ReceivedAt  int64  `json:"received_at"`
	UpdatedAt   int64  `json:"updated_at"`
	CompletedAt int64  `json:"completed_at"`
	DeletedAt   int64  `json:"deleted_at,omitempty"`
	// FilesMissing is how many files the answers name that have not arrived yet.
	FilesMissing int64 `json:"files_missing,omitempty"`
	Sealed       bool  `json:"sealed,omitempty"`

	Answers json.RawMessage `json:"answers,omitempty"`
}

// write makes the body of a message, with the record as it is now.
func (s *Service) write(t *store.Tx, h store.Hook, m store.HookMessage) ([]byte, error) {
	p, err := t.Project(h.Project)
	if err != nil {
		return nil, err
	}
	out := body{m.Kind, time.UnixMilli(m.CreatedAt).UTC().Format("2006-01-02T15:04:05.000Z"), about{Project: projectAbout{p.ID, p.Name}}}
	if m.Kind != KindTest {
		out.Data.Form, out.Data.Record = &formAbout{ID: m.Form}, &recordAbout{ID: m.Submission}
		if err := s.addRecord(t, h, m, &out.Data); err != nil {
			return nil, err
		}
	}
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	err = e.Encode(out)
	return bytes.TrimSuffix(b.Bytes(), []byte("\n")), err
}

func (s *Service) addRecord(t *store.Tx, h store.Hook, m store.HookMessage, out *about) error {
	r, f, err := s.Records.HookRecord(t, h.Project, m.Submission)
	if errors.Is(err, store.ErrNotFound) {
		return nil // it is gone by now; the message about that is not far away
	}
	if err != nil {
		return err
	}
	v, err := t.FormVersion(r.Version)
	if err != nil {
		return err
	}
	out.Form = &formAbout{f.ID, f.XMLFormID, f.Name, v.Version}
	out.Record.recordNow = &recordNow{Instance: r.CurrentInstance, Rev: r.Rev, Review: r.Review, Source: r.Source, ReceivedAt: r.ReceivedAt, UpdatedAt: r.UpdatedAt,
		CompletedAt: r.CompletedAt, DeletedAt: r.DeletedAt, FilesMissing: r.FilesMissing, Sealed: r.Mode == "e2ee"}
	set, err := ReadSettings(h)
	if err != nil || set.Answers == AnswersNone || r.Data == nil || r.DeletedAt != 0 || r.Quarantine != "" {
		return err
	}
	if set.Answers == AnswersAll {
		// The title is made from answers, and nobody can tell from which.
		out.Record.Title, out.Record.Answers = r.Title, r.Data
		return nil
	}
	sh, err := s.Records.Shape(t, r.Form)
	if err != nil {
		return err
	}
	out.Record.Answers, err = sh.Only(r.Version, r.Data, set.Fields)
	return err
}

// secretPrefix begins the secret of a webhook, as the Standard Webhooks specification says.
const secretPrefix = "whsec_"

// secretKeeps is how long a secret goes on signing after there is a new one.
const secretKeeps = 24 * time.Hour

// secret is a key that a webhook signs with.
type secret struct {
	Key []byte `json:"key"`
	// Until is 0 for the present one.
	Until int64 `json:"until"`
}

func (k secret) text() string { return secretPrefix + base64.StdEncoding.EncodeToString(k.Key) }

// sign returns the value of webhook-signature: a signature with each secret that counts now.
func sign(secrets []secret, id string, now time.Time, content []byte) string {
	var out []string
	for _, k := range secrets {
		if k.Until != 0 && k.Until <= now.UnixMilli() {
			continue
		}
		mac := hmac.New(sha256.New, k.Key)
		mac.Write([]byte(id + "." + strconv.FormatInt(now.Unix(), 10) + "."))
		mac.Write(content)
		out = append(out, "v1,"+base64.StdEncoding.EncodeToString(mac.Sum(nil)))
	}
	return strings.Join(out, " ")
}
