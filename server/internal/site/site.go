// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Package site opens everything one server needs: database, files, keys and settings.
package site

import (
	"cmp"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/netip"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/audit"
	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/blob"
	"github.com/obhijatra/obhijatra/server/internal/clock"
	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/disk"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// Config is what the operator chooses when starting the server.
type Config struct {
	// Data is the folder for the database and files.
	Data string
	// KeyFile holds the server's secrets. Keep it apart from Data.
	KeyFile string
	// Backups is the folder for backups; see BackupFolder. Empty means a folder next to Data.
	Backups string
	// DatabaseURL is a postgres:// address, or empty for the built-in database.
	DatabaseURL string
	// DatabaseConnections is the most connections to open to that address, 3 or more; 0 leaves it to
	// the server.
	DatabaseConnections int
	// PublicURL is the address people use, for example https://survey.example.org.
	PublicURL string
	// KeepFree is how many bytes of the disk with Data stay free; see Site.Room. 0 leaves it to the operator.
	KeepFree int64
	// Locked says that the caller holds Lock.
	Locked bool
	// AfterRestore lets Open open data that was put back from a backup, for osp.AfterRestore.
	AfterRestore bool
	// ByInstaller says that a backup is put back as a step of an update or of the way back from one. If that breaks
	// off, package install may undo it. What a person began, only a person may.
	ByInstaller bool
	// BeforeUpdate is called before this version of the program first uses data that another version has used,
	// and before it changes any tables. If it returns an error, everything stays as it is. Nil means nothing.
	BeforeUpdate func(context.Context, Update) error
	Clock        clock.Clock
	Log          *slog.Logger
}

// Site is an open server.
type Site struct {
	DB     *store.DB
	Blobs  *blob.Store
	Keys   *crypto.Keys
	Clock  clock.Clock
	Log    *slog.Logger
	Config Config
	// ID never changes once made.
	ID string
	// Spelled says that people have to type https:// in front of the address, because nothing sends them there from
	// the port that a browser may try first.
	Spelled bool
	// Free is disk.Free. Tests put their own in its place.
	Free func(dir string) (int64, error)

	sealers     []*crypto.Sealer
	authorities []string // see Announce

	signing  sync.Mutex
	signers  map[string]*crypto.Signer // those read so far, by ID
	newest   *crypto.Signer            // of those, made at newestAt
	newestAt int64

	mu       sync.RWMutex
	settings Settings
	reading  sync.Mutex // held while the settings are read from the database and put in use

	full    atomic.Bool // what Room said last
	unknown sync.Once   // FreeSpace has said that it does not work

	hooks chan struct{} // see WakeHooks

	open  context.Context // ends when the site is closed
	close context.CancelFunc
}

// Settings are chosen by an administrator on the website.
type Settings struct {
	Name string `json:"name"`
	// URL is the address in links and QR codes, and the one devices move to. Empty means Config.PublicURL.
	URL string `json:"url"`
	// Languages offered on this server, in order. The first is the default.
	Languages []string `json:"languages"`
	// SecondStep says who must use an authenticator app: "nobody", "managers" or "everyone".
	SecondStep string `json:"second_step"`
	// SessionIdleMinutes signs a browser out after this long without use.
	SessionIdleMinutes int `json:"session_idle_minutes"`
	// SessionHours signs a browser out after this long in any case.
	SessionHours int     `json:"session_hours"`
	Policy       Policy  `json:"policy"`
	Outside      Outside `json:"outside"`
}

// Outside says which doors for other programs are open. All are closed until an administrator opens them.
type Outside struct {
	// SurveyApps lets other survey apps fetch forms and send records (contracts/openrosa-v1.md).
	SurveyApps bool `json:"survey_apps"`
	// HookHosts are the computers inside the own network that webhooks may reach: names, addresses, or ranges
	// such as 192.168.1.0/24 (contracts/webhooks-v1.md, section 5).
	HookHosts []string `json:"hook_hosts"`
}

// maxHookHosts is how many computers can be named.
const maxHookHosts = 50

// Policy is sent to every device (contracts/osp-v1.md, section 4).
type Policy struct {
	PINMin         int    `json:"pin_min"`
	LockAfterS     int    `json:"lock_after_s"`
	MaxOfflineDays int    `json:"max_offline_days"`
	MediaNetwork   string `json:"media_network"`
	// MaxFileBytes is the largest file a record may hold, before it is sealed.
	MaxFileBytes int64  `json:"max_file_bytes"`
	MinApp       string `json:"min_app"`
}

// MaxFile is the highest limit for one file, 499 MiB: sealed, it must stay within the 500 MiB that no
// file may exceed (contracts/osp-v1.md, section 8).
const MaxFile = 499 << 20

// DefaultSettings are used until an administrator changes them.
func DefaultSettings() Settings {
	return Settings{
		Languages: []string{"en", "bn"}, SecondStep: "nobody", SessionIdleMinutes: 60, SessionHours: 12,
		Policy:  Policy{PINMin: 6, LockAfterS: 900, MaxOfflineDays: 30, MediaNetwork: "any", MaxFileBytes: MaxFile, MinApp: "0.1.0"},
		Outside: Outside{HookHosts: []string{}},
	}
}

// Check reports the first thing wrong with the settings, as a field name and a reason.
func (s Settings) Check() (field, reason string) {
	switch {
	case strings.TrimSpace(s.Name) == "" || len([]rune(s.Name)) > 100:
		return "name", "length"
	case s.URL != "" && !ValidAddress(s.URL):
		return "url", "address"
	case len(s.Languages) == 0:
		return "languages", "required"
	case s.SecondStep != "nobody" && s.SecondStep != "managers" && s.SecondStep != "everyone":
		return "second_step", "choice"
	case s.SessionIdleMinutes < 5 || s.SessionIdleMinutes > 1440:
		return "session_idle_minutes", "range"
	case s.SessionHours < 1 || s.SessionHours > 720:
		return "session_hours", "range"
	case s.Policy.PINMin < 4 || s.Policy.PINMin > 12:
		return "policy.pin_min", "range"
	case s.Policy.LockAfterS < 30 || s.Policy.LockAfterS > 86400:
		return "policy.lock_after_s", "range"
	case s.Policy.MaxOfflineDays < 1 || s.Policy.MaxOfflineDays > 365:
		return "policy.max_offline_days", "range"
	case s.Policy.MediaNetwork != "any" && s.Policy.MediaNetwork != "wifi":
		return "policy.media_network", "choice"
	case s.Policy.MaxFileBytes < 1<<20 || s.Policy.MaxFileBytes > MaxFile:
		return "policy.max_file_bytes", "range"
	case len(s.Outside.HookHosts) > maxHookHosts:
		return "outside.hook_hosts", "too_many"
	case slices.ContainsFunc(s.Outside.HookHosts, func(h string) bool { return !validHost(h) }):
		return "outside.hook_hosts", "host"
	}
	return "", ""
}

var hostName = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)*$`)

// validHost says whether text names a computer or a range of addresses. A name of digits only would be read
// as an address by some programs, so it is none.
func validHost(text string) bool {
	if _, err := netip.ParseAddr(text); err == nil {
		return true
	}
	if p, err := netip.ParsePrefix(text); err == nil {
		return p == p.Masked()
	}
	return len(text) <= 253 && hostName.MatchString(text) && strings.ContainsFunc(text, func(r rune) bool { return r >= 'a' && r <= 'z' })
}

// ValidAddress says whether text can be the server's address: https (or http on this computer), a
// host and perhaps a port. Devices sign the path of every request, so there is no path before it.
func ValidAddress(text string) bool {
	u, err := url.Parse(text)
	if err != nil || u.Host == "" || u.User != nil || strings.TrimSuffix(text, "/") != u.Scheme+"://"+u.Host {
		return false
	}
	return u.Scheme == "https" || u.Scheme == "http" && u.Hostname() == "localhost"
}

// Version is the program's version, set when a release is built.
var Version = "0.1.0-dev"

// Open opens or creates a site.
func Open(ctx context.Context, c Config) (*Site, error) {
	if c.Clock == nil {
		c.Clock = clock.System
	}
	if c.Log == nil {
		c.Log = slog.Default()
	}
	if c.KeepFree < 0 {
		return nil, errors.New("-keep-free (OBHIJATRA_KEEP_FREE) must be a number of megabytes, 0 or more")
	}
	if err := disk.MkdirAll(c.Data); err != nil {
		return nil, err
	}
	if err := c.restored(); err != nil {
		return nil, err
	}
	hasFile := c.DatabaseURL == "" && !missing(c.file())

	keys, err := crypto.LoadKeys(c.KeyFile)
	fresh := errors.Is(err, fs.ErrNotExist)
	switch {
	case fresh && hasFile:
		return nil, missingKeys(c)
	case fresh:
		keys, err = crypto.NewKeys()
	case errors.Is(err, crypto.ErrKeyFile) && !hasFile:
		return nil, fmt.Errorf("%s is %w. Put your copy of the key file back. Only if this server has never been used, delete the file and start again", c.KeyFile, err)
	case errors.Is(err, crypto.ErrKeyFile):
		return nil, fmt.Errorf("%s is %w. Put your copy of the key file back", c.KeyFile, err)
	}
	if err == nil && fresh && c.DatabaseURL == "" {
		// The database file is made with these keys, so they must be safe before it exists.
		err = keys.Save(c.KeyFile)
	}
	if err != nil {
		return nil, fmt.Errorf("key file: %w", err)
	}
	db, err := store.Connect(ctx, store.Config{URL: c.DatabaseURL, Connections: c.DatabaseConnections, Path: c.file(), Key: keys.Database(), Log: c.Log})
	if errors.Is(err, store.ErrKey) {
		return nil, wrongKeys(c)
	}
	if err != nil {
		return nil, err
	}
	s := &Site{DB: db, Keys: keys, Clock: c.Clock, Log: c.Log, Config: c, settings: DefaultSettings(), signers: map[string]*crypto.Signer{}, Free: disk.Free, hooks: make(chan struct{}, 1)}
	s.open, s.close = context.WithCancel(context.WithoutCancel(ctx))
	if s.Blobs, err = blob.Open(filepath.Join(c.Data, FilesFolder), keys); err == nil {
		s.Blobs.Now, s.Blobs.Room = c.Clock, s.Room
		err = s.update(ctx, fresh && c.DatabaseURL != "")
	}
	if err != nil {
		_ = s.Close()
		switch {
		case !errors.Is(err, crypto.ErrWrongKey):
			return nil, err
		case fresh:
			return nil, missingKeys(c)
		}
		return nil, wrongKeys(c)
	}
	if fresh {
		c.Log.Info("made a new key file; keep a copy offline", "file", c.KeyFile)
	}
	return s, nil
}

func missingKeys(c Config) error {
	return fmt.Errorf("the key file %s is missing, and this server's data cannot be opened without it. Put the key file back", c.KeyFile)
}

func wrongKeys(c Config) error {
	return fmt.Errorf("the key file %s does not belong to this server's data, or the data is damaged. Put the right key file back", c.KeyFile)
}

// WakeHooks says that there are new messages for other programs. Many parts of the server make them, and
// only one sends them.
func (s *Site) WakeHooks() {
	select {
	case s.hooks <- struct{}{}:
	default: // it knows already
	}
}

// HooksWoken gets something after each WakeHooks, or after several at once.
func (s *Site) HooksWoken() <-chan struct{} { return s.hooks }

// Close closes the database.
func (s *Site) Close() error {
	s.close()
	return s.DB.Close()
}

// prepare loads what the database holds, or makes it on the first start. With saveKeys it also saves
// the key file, last of all: a database that already has keys is found out before that.
func (s *Site) prepare(t *store.Tx, saveKeys bool) error {
	now := s.Clock.Ms()
	s.ID = ""
	if err := t.Setting("site.id", &s.ID); err != nil {
		return err
	}
	if s.ID == "" {
		s.ID = id.New()
		if err := t.PutSetting("site.id", s.ID, now); err != nil {
			return err
		}
	}
	var err error
	if s.settings, err = savedSettings(t); err != nil {
		return err
	}
	if err := s.noteVersion(t, now); err != nil {
		return err
	}
	if err := s.readyMadeRoles(t, now); err != nil {
		return err
	}
	if err := s.loadSigner(t, now); err != nil {
		return err
	}
	if err := s.loadSealers(t, now); err != nil {
		return err
	}
	if saveKeys {
		if err := s.Keys.Save(s.Config.KeyFile); err != nil {
			return fmt.Errorf("key file: %w", err)
		}
	}
	return nil
}

// readyMadeRoles saves the ready-made roles as this version of the program has them. Where that changes
// what the role allows, everyone who holds it is marked, as when an administrator changes a role:
// their devices then start again and show neither too much nor too little.
func (s *Site) readyMadeRoles(t *store.Tx, now int64) error {
	for i, r := range authz.Builtin {
		old, err := t.Role(r.ID)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return err
		}
		known := err == nil
		err = t.PutRole(store.Role{ID: r.ID, Scope: r.Scope, Name: r.Name, Description: r.About, Caps: r.Caps, Builtin: true, CreatedAt: int64(i)})
		if err != nil {
			return err
		}
		if !known || slices.Equal(slices.Sorted(slices.Values(old.Caps)), slices.Sorted(slices.Values(r.Caps))) {
			continue
		}
		holders, err := t.RoleHolders(r.ID)
		if err != nil {
			return err
		}
		for _, account := range holders {
			if err := t.RightsChanged(account); err != nil {
				return err
			}
		}
		err = audit.Append(t, now, authz.System, audit.Event{Action: "role.saved", ObjectKind: "role", ObjectID: r.ID, Details: map[string]any{"capabilities": r.Caps, "version": Version}})
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *Site) loadSealers(t *store.Tx, now int64) error {
	keys, err := t.SiteKeys("seal")
	if err != nil {
		return err
	}
	s.sealers = nil
	for _, k := range keys {
		secret, err := s.Keys.DecryptSecret("site_keys|secret|"+k.KID, k.Secret)
		if err != nil {
			return err
		}
		sealer, err := crypto.ParseSealer(string(secret))
		if err != nil {
			return err
		}
		s.sealers = append(s.sealers, sealer)
	}
	if len(s.sealers) > 0 {
		return nil
	}
	sealer, err := crypto.NewSealer()
	if err != nil {
		return err
	}
	s.sealers = []*crypto.Sealer{sealer}
	return s.saveKey(t, "seal", crypto.Hash64([]byte(sealer.Recipient())), sealer.Recipient(), []byte(sealer.Secret()), now)
}

func (s *Site) saveKey(t *store.Tx, purpose, kid, public string, secret []byte, now int64) error {
	enc, err := s.Keys.EncryptSecret("site_keys|secret|"+kid, secret)
	if err != nil {
		return err
	}
	return t.CreateSiteKey(store.SiteKey{KID: kid, Purpose: purpose, Public: public, Secret: enc, CreatedAt: now})
}

// Sealers open content that devices sealed to this site, newest key first.
func (s *Site) Sealers() []*crypto.Sealer { return s.sealers }

// Recipients are the public keys devices seal to.
func (s *Site) Recipients() []string { return []string{s.sealers[0].Recipient()} }

// Settings returns the current settings.
func (s *Site) Settings() Settings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.settings
}

// savedSettings reads the settings from the database. What was never saved has its default.
func savedSettings(t *store.Tx) (Settings, error) {
	n := DefaultSettings()
	err := t.Setting("site.settings", &n)
	return n, err
}

// SaveSettings saves the settings that change returns, in one transaction with whatever else change
// does, and uses them from then on. change gets the settings as they are saved now.
func (s *Site) SaveSettings(ctx context.Context, change func(t *store.Tx, old Settings) (Settings, error)) error {
	complete := false
	err := s.DB.Write(ctx, func(t *store.Tx) error {
		complete = false // this may be a second run
		old, err := savedSettings(t)
		if err != nil {
			return err
		}
		n, err := change(t, old)
		if err != nil {
			return err
		}
		if f, why := n.Check(); f != "" {
			return errors.New("setting " + f + ": " + why)
		}
		if err := t.PutSetting("site.settings", n, s.Clock.Ms()); err != nil {
			return err
		}
		if err := s.Describe(t); err != nil {
			return err
		}
		complete = true
		return nil
	})
	if !complete {
		return err
	}
	// Also after an error: PostgreSQL may have saved the change when the visitor leaves at that moment.
	if err != nil || s.useSaved(context.WithoutCancel(ctx)) != nil {
		go s.useSavedLater(err != nil)
	}
	return err
}

// useSaved makes the settings in the database the ones in use. It does not wait for other changes, only
// for others who do the same: what was read first must not replace what was read after it.
func (s *Site) useSaved(ctx context.Context) error {
	s.reading.Lock()
	defer s.reading.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return s.DB.Read(ctx, func(t *store.Tx) error {
		n, err := savedSettings(t)
		if err != nil {
			return err
		}
		s.mu.Lock()
		s.settings = n
		s.mu.Unlock()
		return nil
	})
}

// useSavedLater is useSaved for when the database cannot be read at once, or (underway) when a change may
// still be on its way into it. The next change gets its turn only when that one has ended, so it waits for
// a turn first. It does not give up while the site is open: the database could otherwise ask for a second
// step and the server not.
func (s *Site) useSavedLater(underway bool) {
	for wait := time.Second; ; wait = min(2*wait, time.Minute) {
		var err error
		if underway {
			err = s.DB.Write(s.open, func(*store.Tx) error { return nil })
			underway = err != nil
		}
		if err == nil {
			err = s.useSaved(s.open)
		}
		if err == nil || s.open.Err() != nil {
			return
		}
		s.Log.Error("the settings may have changed, but cannot be read again yet; the earlier ones stay in use until that works", "error", err)
		select {
		case <-time.After(wait):
		case <-s.open.Done():
			return
		}
	}
}

// Address is the server's address as an administrator or the operator has set it, without a slash at the
// end, or empty.
func (s *Site) Address() string {
	return strings.TrimRight(cmp.Or(s.Settings().URL, s.Config.PublicURL), "/")
}

// Host is the part of Address that names the server: its name, and the port if there is one. It is empty
// when no address was set.
func (s *Site) Host() string {
	_, host, _ := strings.Cut(s.Address(), "://")
	return host
}

// describedKey holds when what Descriptor says last changed.
const describedKey = "site.described"

// Describe has every device hear what Descriptor says now. Call it with each change to that. Devices
// ignore a description older than the one they have, so its time only ever goes forward, also when the
// clock was put back.
func (s *Site) Describe(t *store.Tx) error {
	var before int64
	if err := t.Setting(describedKey, &before); err != nil {
		return err
	}
	now := s.Clock.Ms()
	return errors.Join(t.PutSetting(describedKey, max(now, before+1), now), t.Changed("site", s.ID, "", ""))
}

// announcedKey holds a hash of the authorities that were in Descriptor last, or nothing if there were none.
const announcedKey = "site.announced"

// Announce puts the authorities, as DER, that the server made itself and shows a certificate of, into Descriptor.
// Every device hears of them if they are not the same as at the last start. Call it before anybody asks for
// Descriptor.
func (s *Site) Announce(ctx context.Context, authorities ...[]byte) error {
	s.authorities = nil
	for _, a := range authorities {
		s.authorities = append(s.authorities, base64.RawURLEncoding.EncodeToString(a))
	}
	what := ""
	if len(authorities) > 0 {
		what = crypto.Hash64([]byte(strings.Join(s.authorities, " ")))
	}
	return s.DB.Write(ctx, func(t *store.Tx) error {
		var before string
		if err := t.Setting(announcedKey, &before); err != nil || before == what {
			return err
		}
		return errors.Join(t.PutSetting(announcedKey, what, s.Clock.Ms()), s.Describe(t))
	})
}

// Descriptor is the site's signed description of itself for devices that trust the key by. While that is
// not the newest, it also names the newest, and the device trusts both from then on. Devices move to the
// address in it, so that is only ever an address that was set here. The one in a request is chosen by
// whoever sent the request on, and signing that would let a single bad network move phones away for good.
func (s *Site) Descriptor(keys SignKeys, by *crypto.Signer) (string, error) {
	d := map[string]any{
		"v": 1, "id": s.ID, "name": s.Settings().Name,
		"jwk": by.JWK(), "seal": s.Recipients(), "iat": keys.described,
	}
	if by != keys.Current {
		d["next_jwk"] = keys.Current.JWK()
	}
	if u := s.Address(); u != "" {
		d["url"] = u
	}
	if len(s.authorities) > 0 {
		d["tls"] = s.authorities
	}
	return by.Sign(crypto.KindSite, d)
}
