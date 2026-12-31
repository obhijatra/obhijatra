// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package install

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/changes"
	"github.com/obhijatra/obhijatra/server/internal/service"
	"github.com/obhijatra/obhijatra/server/internal/settings"
)

// Releases is where the newest version is. An organisation can keep a copy of the files somewhere else.
const Releases = "https://github.com/obhijatra/obhijatra/releases/latest/download"

// Release is the file release.json, which the release workflow makes.
type Release struct {
	Version string          `json:"version"`
	Files   map[string]File `json:"files"` // by system and processor, such as linux-arm64
}

// File is one program of a release.
type File struct {
	Name   string `json:"name"`
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"sha256"`
}

var (
	plainName    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	plainVersion = regexp.MustCompile(`^\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?$`)
)

// Update fetches the newest version for this system and lets it install itself, with these options.
func (i *Installer) Update(ctx context.Context, from, system string, options ...string) error {
	if err := i.Machine.Admin("update"); err != nil {
		return err
	}
	if !i.Machine.Installed() {
		return errors.New("no server is installed on this computer")
	}
	p := i.Machine.Places()
	old, err := i.versionOf(ctx, p.Program)
	if err != nil {
		return notWorking(err)
	}
	r, err := latest(ctx, from)
	if err != nil {
		return fmt.Errorf("the newest version cannot be found: %w. Without internet: get the program on another computer, bring it here, and run its install command", err)
	}
	if changes.Compare(r.Version, old) <= 0 {
		i.say("Version %s is installed, and there is no newer one.", old)
		return nil
	}
	f, ok := r.Files[system]
	if !ok || !plainName.MatchString(f.Name) {
		return fmt.Errorf("version %s has no program for this kind of computer (%s)", r.Version, system)
	}
	// The one that is fetched would name itself and its own options, and neither is there any more after this.
	o, err := settings.Read(p.Settings)
	if err != nil {
		return err
	}
	p.Data, p.Keys = cmp.Or(o[optData], p.Data), cmp.Or(o[optKeys], p.Keys)
	if err := i.unended(ctx, service.Plan{Places: p}, nil); err != nil {
		return err
	}
	i.say("Fetching version %s (%d MB).", r.Version, f.Bytes/1_000_000)
	name := filepath.Join(filepath.Dir(p.Program), "obhijatra-new"+filepath.Ext(p.Program))
	defer os.Remove(name)
	if err := fetch(ctx, from+"/"+f.Name, name, f); err != nil {
		return err
	}
	if v, err := i.versionOf(ctx, name); err != nil || v != r.Version {
		return fmt.Errorf("the program that was fetched is not version %s: %w", r.Version, cmp.Or(err, errors.New(v)))
	}
	return i.Hand(ctx, name, append([]string{"install"}, options...)...)
}

func get(ctx context.Context, address string) (io.ReadCloser, error) {
	u, err := url.Parse(address)
	if err != nil {
		return nil, err
	}
	if u.Scheme != "https" && u.Hostname() != "localhost" {
		return nil, fmt.Errorf("%s does not begin with https://", address)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	client := &http.Client{CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 10 || r.URL.Scheme != "https" && r.URL.Hostname() != "localhost" {
			return errors.New("it leads to a place without encryption")
		}
		return nil
	}}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		_ = res.Body.Close()
		return nil, fmt.Errorf("%s: %s", address, res.Status)
	}
	return res.Body, nil
}

func latest(ctx context.Context, from string) (r Release, err error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	body, err := get(ctx, from+"/release.json")
	if err != nil {
		return r, err
	}
	defer body.Close()
	if err := json.NewDecoder(io.LimitReader(body, 1<<20)).Decode(&r); err != nil {
		return r, err
	}
	if !plainVersion.MatchString(r.Version) {
		return r, errors.New("release.json names no version")
	}
	return r, nil
}

// fetch saves a file and makes sure that it is the one that the release describes.
func fetch(ctx context.Context, address, name string, want File) error {
	ctx, cancel := context.WithTimeout(ctx, time.Hour)
	defer cancel()
	body, err := get(ctx, address)
	if err != nil {
		return err
	}
	defer body.Close()
	_ = os.Remove(name)
	out, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o755) //nolint:gosec // a program
	if err != nil {
		return err
	}
	sum := sha256.New()
	n, err := io.Copy(io.MultiWriter(out, sum), io.LimitReader(body, want.Bytes+1))
	if err = errors.Join(err, out.Sync(), out.Close()); err != nil {
		return err
	}
	if got := hex.EncodeToString(sum.Sum(nil)); n != want.Bytes || !strings.EqualFold(got, want.SHA256) {
		return errors.New("what arrived is not the file that the release describes. Try again; if it stays like that, do not install it")
	}
	return nil
}
