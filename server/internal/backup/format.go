// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Package backup copies everything a server holds into one encrypted file while the server runs, checks the
// copy by reading it back, and puts it back. The file is described in contracts/backup-v1.md.
package backup

import (
	_ "embed" // the page in every backup
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// Format is the version of the format, and in every backup.
const Format = "obhijatra-backup/1"

// Why a backup was made.
const (
	Scheduled    = "scheduled"
	Manual       = "manual"
	BeforeUpdate = "before-update"
)

// The files in a backup, which is a ZIP file. Only the first two can be read by anyone.
const (
	readMeName = "READ ME FIRST.txt"
	infoName   = "backup.json"
	codeName   = "code.age"
	keysName   = "keys.age"
	dataName   = "data.tar.age"
)

// The files in data.tar, in this order.
const (
	aboutName  = "about.json"
	rowsPrefix = "rows/"
	certPrefix = "certificates/"
	filePrefix = "files/"
	endName    = "end.json"
)

//go:embed readme.txt
var readMe string

// Info is what anyone who has the file can read, and once more inside, where it cannot be changed.
type Info struct {
	Format string `json:"format"`
	// Site is the server's ID.
	Site string `json:"site"`
	// Place marks the data folder. A server that was put back on a second computer has the same ID and another mark.
	Place  string `json:"place"`
	MadeAt int64  `json:"made_at"`
	// Version is the version of Obhijatra that the data was last used with.
	Version string `json:"version"`
	Kind    string `json:"kind"`
	// Files says that photos and all other files are in the backup, and not only the database.
	Files bool `json:"files"`
	// Lock says what opens the backup besides the server's key file: "code", "key" or "".
	Lock string `json:"lock"`
	// LockedSince is when that code or key was chosen. Older backups open with an older one.
	LockedSince int64 `json:"locked_since,omitempty"`
	// Fingerprint is that of the organisation's own key.
	Fingerprint string `json:"fingerprint,omitempty"`
}

// fits says that the texts can be shown: anybody can write this part of a file.
func (i Info) fits() bool {
	for _, text := range []string{i.Format, i.Site, i.Place, i.Version, i.Kind, i.Lock, i.Fingerprint} {
		if len(text) > 100 || strings.ContainsFunc(text, func(c rune) bool { return c < ' ' || c > '~' }) {
			return false
		}
	}
	return true
}

// about begins data.tar.
type about struct {
	Info
	Database string        `json:"database"`
	Steps    []int         `json:"steps"`
	Tables   []store.Table `json:"tables"`
}

// maxNamed is how many missing or damaged files a backup names.
const maxNamed = 1000

// Contents counts what is in a backup. It ends data.tar, so that a file that breaks off is noticed.
type Contents struct {
	Rows      map[string]int64 `json:"rows"`
	Files     int64            `json:"files"`
	FileBytes int64            `json:"file_bytes"`
	// Missing files were in the database and not on the disk. Damaged ones were there and held something
	// else than they should. A backup without them is better than none.
	Missing int64 `json:"missing"`
	Damaged int64 `json:"damaged"`
	// Named are the first of both.
	Named []string `json:"named,omitempty"`
}

// whole says that every file was there and right.
func (c Contents) whole() bool { return c.Missing+c.Damaged == 0 }

func (c *Contents) name(sha string) {
	if len(c.Named) < maxNamed {
		c.Named = append(c.Named, sha)
	}
}

// Lock is what opens the backups of a server besides its key file. The server keeps only what it needs for
// locking.
type Lock struct {
	// Kind is "code" for a code that the server has made, or "key" for the organisation's own key.
	Kind  string `json:"kind"`
	Since int64  `json:"since"`
	// Recipient is the public key. Whoever knows it can make a backup that looks real, so nobody is told.
	Recipient string `json:"recipient"`
	// Secret is, with a code, the secret key, encrypted with the code.
	Secret []byte `json:"secret,omitempty"`
}

// codeLength is 120 bits.
const codeLength = 24

// NewLock makes a new code and a lock that it opens. The code is shown once and kept nowhere.
func NewLock(now int64) (l Lock, code string, err error) {
	key, err := crypto.NewSealer()
	if err != nil {
		return l, "", err
	}
	plain := id.Code(codeLength)
	secret, err := crypto.WithCode(plain, []byte(key.Secret()))
	if err != nil {
		return l, "", err
	}
	var groups []string
	for i := 0; i < codeLength; i += 4 {
		groups = append(groups, plain[i:i+4])
	}
	return Lock{Kind: "code", Since: now, Recipient: key.Recipient(), Secret: secret}, strings.Join(groups, "-"), nil
}

// ErrRecipient means a text that is not a public key for backups.
var ErrRecipient = errors.New("not a public key; it begins with age1pq1")

// LockTo makes a lock from the organisation's own public key.
func LockTo(recipient string, now int64) (Lock, error) {
	recipient = strings.TrimSpace(recipient)
	if !crypto.ValidRecipient(recipient) {
		return Lock{}, ErrRecipient
	}
	return Lock{Kind: "key", Since: now, Recipient: recipient}, nil
}

// Fingerprint is that of an own key; a code has none.
func (l Lock) Fingerprint() string {
	if l.Kind != "key" {
		return ""
	}
	return crypto.Fingerprint(l.Recipient)
}

var secretKey = regexp.MustCompile(`AGE-SECRET-KEY-PQ-1[A-Z0-9]{58}`)

// ReadKey finds the secret key in the text of a key file.
func ReadKey(text string) (*crypto.Sealer, error) {
	var lines []string
	for line := range strings.Lines(text) {
		if line = strings.TrimSpace(line); !strings.HasPrefix(line, "#") {
			lines = append(lines, line)
		}
	}
	return crypto.ParseSealer(secretKey.FindString(strings.ToUpper(strings.Join(lines, ""))))
}

// A row is written as a list: null, a number, a text, or an object with bytes in base64.
type rawBytes struct {
	B []byte `json:"b"`
}

func encodeRow(e *json.Encoder, row []any) error {
	for i, v := range row {
		switch v := v.(type) {
		case []byte:
			row[i] = rawBytes{v}
		case string:
			if !utf8.ValidString(v) {
				row[i] = rawBytes{[]byte(v)}
			}
		}
	}
	return e.Encode(row)
}

var errRow = errors.New("a row holds something that is no value")

// decodeRow reads what encodeRow wrote. d must have UseNumber.
func decodeRow(d *json.Decoder) ([]any, error) {
	var row []any
	if err := d.Decode(&row); err != nil {
		return nil, err
	}
	for i, v := range row {
		switch v := v.(type) {
		case nil, string:
		case json.Number:
			n, err := v.Int64()
			if err != nil {
				return nil, errRow
			}
			row[i] = n
		case map[string]any:
			text, ok := v["b"].(string)
			b, err := base64.StdEncoding.DecodeString(text)
			if !ok || err != nil {
				return nil, errRow
			}
			row[i] = b
		default:
			return nil, errRow
		}
	}
	return row, nil
}

func readJSON(r io.Reader, most int64, into any) error {
	b, err := io.ReadAll(io.LimitReader(r, most+1))
	if err != nil {
		return err
	}
	if int64(len(b)) > most {
		return fmt.Errorf("longer than %d bytes", most)
	}
	return json.Unmarshal(b, into)
}
