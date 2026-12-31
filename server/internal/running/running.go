// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Package running keeps a small file in the data folder that says how the server is doing, for the commands that
// start it, bring it up to date or ask after it. Services look different on every system; this file does not.
package running

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/disk"
)

// File is its name in the data folder.
const File = "running.json"

// What a server is doing.
const (
	Starting = "starting"
	Ready    = "ready"
	Failed   = "failed"
)

// State is what the file holds.
type State struct {
	State   string `json:"state"`
	Version string `json:"version"`
	// Started tells one start of the server from another, in milliseconds since 1970.
	Started int64 `json:"started"`
	// Listens is where the server answers on this computer, such as https://[::]:443.
	Listens string `json:"listens,omitempty"`
	// Address is where people find it, if that is another place.
	Address string `json:"address,omitempty"`
	// Proxied says that it expects a proxy in front.
	Proxied bool `json:"proxied,omitempty"`
	// Office is about the certificate of a server that makes its own.
	Office *Office `json:"office,omitempty"`
	// Trouble is why people cannot open the website although the server runs.
	Trouble string `json:"trouble,omitempty"`
	// Worries are what somebody has to do something about although people can work, such as a full disk.
	Worries []string `json:"worries,omitempty"`
	// Error is why it ended.
	Error string `json:"error,omitempty"`
}

// Office is what people need who install the certificate.
type Office struct {
	At          string `json:"at"`   // the address or name that people are given
	Page        string `json:"page"` // where a page explains it; empty if there is none
	Fingerprint string `json:"fingerprint"`
	Thumbprint  string `json:"thumbprint"` // which is all that Windows shows
}

// beat is how often a server that is starting shows that it is still there.
const beat = 2 * time.Second

// Silent is how long a server that is starting may be silent before it counts as gone.
const Silent = 15 * beat

// Note is the file of one server that runs.
type Note struct {
	path string
	mu   sync.Mutex
	now  State
	stop chan struct{}
	once sync.Once
	// late says that the file does not hold what it should. On Windows nobody can replace a file that somebody else,
	// such as a virus scanner, reads at that moment.
	late bool
}

// Begin says that a server starts. That can take long: a new version may have to copy the database first.
func Begin(data, version string) *Note {
	n := &Note{path: filepath.Join(data, File), stop: make(chan struct{}),
		now: State{State: Starting, Version: version, Started: time.Now().UnixMilli()}}
	n.write()
	go func() {
		t := time.NewTicker(beat)
		defer t.Stop()
		for {
			select {
			case <-n.stop:
				return
			case <-t.C:
				n.mu.Lock()
				if n.now.State == Starting || n.late {
					n.write()
				}
				n.mu.Unlock()
			}
		}
	}()
	return n
}

// write is best effort: a server that cannot write this file can still work.
func (n *Note) write() {
	b, err := json.Marshal(n.now)
	if err == nil {
		err = disk.WriteFile(n.path, append(b, '\n'), 0o600)
	}
	n.late = err != nil
}

// Ready says that the server answers. s has everything that is only known now.
func (n *Note) Ready(s State) {
	n.mu.Lock()
	defer n.mu.Unlock()
	s.State, s.Version, s.Started, s.Trouble, s.Worries = Ready, n.now.Version, n.now.Started, n.now.Trouble, n.now.Worries
	n.now = s
	n.write()
}

// Trouble says why people cannot open the website; "" when it is over.
func (n *Note) Trouble(why string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.now.Trouble = why
	n.write()
}

// Worries says what is wrong with a server that runs, for whoever looks after it.
func (n *Note) Worries(all []string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if !slices.Equal(all, n.now.Worries) {
		n.now.Worries = all
		n.write()
	}
}

// End says that the server has ended, and why if that was not wanted.
func (n *Note) End(err error) {
	n.once.Do(func() { close(n.stop) })
	n.mu.Lock()
	defer n.mu.Unlock()
	n.now.State = "" // so that a beat which waits for the lock writes no new note
	if err != nil {
		n.now.State, n.now.Error = Failed, err.Error()
	}
	for range 20 {
		if err != nil {
			n.write()
		} else {
			// Windows also takes no file away that somebody else reads. A note that stays looks like a server that
			// has ended without a word.
			gone := os.Remove(n.path)
			n.late = gone != nil && !errors.Is(gone, fs.ErrNotExist)
		}
		if !n.late {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// Read returns what the server in this data folder said last, and how long ago. Without a server the state is
// empty.
func Read(data string) (s State, ago time.Duration, err error) {
	path := filepath.Join(data, File)
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return s, 0, nil
	}
	if err != nil {
		return s, 0, err
	}
	st, err := os.Stat(path)
	if err != nil {
		return s, 0, err
	}
	return s, time.Since(st.ModTime()), json.Unmarshal(b, &s)
}

// ErrNoCertificate means that a server is there, but has no certificate for its name yet, so nobody can open the website.
var ErrNoCertificate = errors.New("it has no certificate yet")

// Answers asks the server whether it is there. That it was ready once says nothing about now: a server that is killed
// cannot take its note back.
func (s State) Answers(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.Listens+"/healthz", nil) // [::] leads here too
	if err != nil {
		return err
	}
	if s.Proxied {
		req.Header.Set("X-Forwarded-Proto", "https")
	}
	var name string // the server chooses its certificate by it
	if u, err := url.Parse(s.Address); err == nil && net.ParseIP(u.Hostname()) == nil {
		name = u.Hostname()
	}
	client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true, TLSClientConfig: &tls.Config{
		ServerName: name,
		// This connection stays on this computer and carries nothing, so it does not matter whom it reaches.
		InsecureSkipVerify: true, //nolint:gosec // see above
	}}}
	res, err := client.Do(req)
	var op *net.OpError
	if errors.As(err, &op) && op.Op == "remote error" { // the other side has refused the encryption, so there is one
		return fmt.Errorf("%w: %w", ErrNoCertificate, err)
	}
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return errors.New(res.Status)
	}
	return nil
}
