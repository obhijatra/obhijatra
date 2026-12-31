// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package crypto

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"filippo.io/age"

	"github.com/obhijatra/obhijatra/server/internal/disk"
)

// Keys are the server's own secrets, kept in one small file outside the data folder.
type Keys struct {
	master  []byte
	storage *age.X25519Identity
}

type keyFile struct {
	Format  string `json:"format"`
	About   string `json:"about"`
	Master  []byte `json:"master"`
	Storage string `json:"storage"`
}

const (
	keyFormat = "obhijatra-keys/1"
	keyAbout  = "These keys open this server's database, files and backups. Without them the data is lost. Keep a copy offline; never keep it next to a backup."
)

// NewKeys makes new random keys.
func NewKeys() (*Keys, error) {
	m := make([]byte, 32)
	if _, err := rand.Read(m); err != nil {
		return nil, err
	}
	s, err := age.GenerateX25519Identity()
	if err != nil {
		return nil, err
	}
	return &Keys{master: m, storage: s}, nil
}

// ErrKeyFile means the file is there but is not a complete key file.
var ErrKeyFile = errors.New("not a complete Obhijatra key file")

// LoadKeys reads the key file.
func LoadKeys(path string) (*Keys, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseKeys(b)
}

// ParseKeys reads the content of a key file.
func ParseKeys(b []byte) (*Keys, error) {
	var f keyFile
	if err := json.Unmarshal(b, &f); err != nil || f.Format != keyFormat || len(f.Master) != 32 {
		return nil, ErrKeyFile
	}
	s, err := age.ParseX25519Identity(f.Storage)
	if err != nil {
		return nil, ErrKeyFile
	}
	return &Keys{master: f.Master, storage: s}, nil
}

// File returns the content of the key file.
func (k *Keys) File() []byte {
	b, err := json.MarshalIndent(keyFile{keyFormat, keyAbout, k.master, k.storage.String()}, "", "  ")
	if err != nil {
		panic(err)
	}
	return append(b, '\n')
}

// Save writes the key file, readable only by this user. It never replaces an existing file, and a
// file with this name is always complete: a full disk or a power cut leaves none.
func (k *Keys) Save(path string) error {
	dir := filepath.Dir(path)
	if err := disk.MkdirAll(dir); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".keys-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, werr := tmp.Write(k.File())
	if err := errors.Join(werr, tmp.Sync(), tmp.Close()); err != nil {
		return err
	}
	if err := rename(tmp.Name(), path); err != nil {
		return err
	}
	return disk.SyncDir(dir)
}

// rename gives a file a name that must be free. Unlike os.Rename, a link cannot replace the file that
// another start of the server made a moment ago. Some disks, such as memory sticks, have no links.
func rename(from, to string) error {
	err := os.Link(from, to)
	if err == nil {
		return os.Remove(from)
	}
	if _, there := os.Lstat(to); !errors.Is(there, fs.ErrNotExist) {
		return &fs.PathError{Op: "save", Path: to, Err: fs.ErrExist}
	}
	return os.Rename(from, to)
}

func (k *Keys) derive(info string, n int) []byte {
	b, err := hkdf.Key(sha256.New, k.master, nil, info, n)
	if err != nil {
		panic(err)
	}
	return b
}

// Database returns the key for the SQLite file.
func (k *Keys) Database() []byte { return k.derive("obhijatra/db/v1", 64) }

// MAC returns a key for keyed hashes of the given purpose.
func (k *Keys) MAC(purpose string) []byte { return k.derive("obhijatra/mac/v1/"+purpose, 32) }

// Backup returns the key that opens every backup this server has made. It follows from the key file, so a
// copy of that is enough to put a backup back.
func (k *Keys) Backup() *Sealer {
	s, err := ParseSealer(bech32("AGE-SECRET-KEY-PQ-", k.derive("obhijatra/backup/v1", 32)))
	if err != nil {
		panic(err) // any 32 bytes are a key
	}
	return s
}

// EncryptSecret encrypts a small secret for one place in the database. where is "table|column|row".
func (k *Keys) EncryptSecret(where string, secret []byte) ([]byte, error) {
	g, err := k.gcm()
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, g.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return g.Seal(nonce, nonce, secret, []byte(where)), nil
}

// ErrWrongKey means a stored secret that these keys cannot open.
var ErrWrongKey = errors.New("stored secret cannot be opened: wrong key file or damaged data")

// DecryptSecret reverses EncryptSecret. It fails if the value was moved from another place.
func (k *Keys) DecryptSecret(where string, b []byte) ([]byte, error) {
	g, err := k.gcm()
	if err != nil {
		return nil, err
	}
	if len(b) < g.NonceSize() {
		return nil, errors.New("stored secret is damaged")
	}
	out, err := g.Open(nil, b[:g.NonceSize()], b[g.NonceSize():], []byte(where))
	if err != nil {
		return nil, ErrWrongKey
	}
	return out, nil
}

func (k *Keys) gcm() (cipher.AEAD, error) {
	c, err := aes.NewCipher(k.derive("obhijatra/secrets/v1", 32))
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(c)
}

// StorageWriter encrypts a file for storage on this server.
func (k *Keys) StorageWriter(dst io.Writer) (io.WriteCloser, error) {
	return age.Encrypt(dst, k.storage.Recipient())
}

// StorageReader opens a stored file for reading at any position. size is that of the encrypted file.
func (k *Keys) StorageReader(src io.ReaderAt, size int64) (io.ReaderAt, int64, error) {
	return age.DecryptReaderAt(src, size, k.storage)
}

// Sealer opens content sealed to this site.
type Sealer struct{ id *age.HybridIdentity }

// NewSealer makes a new sealing key.
func NewSealer() (*Sealer, error) {
	i, err := age.GenerateHybridIdentity()
	return &Sealer{i}, err
}

// ParseSealer reads a key written by Sealer.Secret.
func ParseSealer(secret string) (*Sealer, error) {
	i, err := age.ParseHybridIdentity(secret)
	if err != nil {
		return nil, errors.New("sealing key is damaged")
	}
	return &Sealer{i}, nil
}

// Secret returns the private key as text.
func (s *Sealer) Secret() string { return s.id.String() }

// Recipient returns the public key as text ("age1pq1…").
func (s *Sealer) Recipient() string { return s.id.Recipient().String() }

// ErrSealed means that none of the keys opens the content.
var ErrSealed = errors.New("sealed for somebody else")

// Open decrypts a sealed stream with any of the keys.
func Open(src io.Reader, keys ...*Sealer) (io.Reader, error) {
	ids := make([]age.Identity, len(keys))
	for i, k := range keys {
		ids[i] = k.id
	}
	r, err := age.Decrypt(src, ids...)
	if errors.As(err, new(*age.NoIdentityMatchError)) {
		return nil, fmt.Errorf("cannot open sealed content: %w", ErrSealed)
	}
	if err != nil {
		return nil, fmt.Errorf("cannot open sealed content: %w", err)
	}
	return r, nil
}

// SealWriter returns a writer that encrypts to the recipients and writes the result to dst. It must be
// closed.
func SealWriter(dst io.Writer, recipients ...string) (io.WriteCloser, error) {
	rs := make([]age.Recipient, len(recipients))
	for i, r := range recipients {
		p, err := age.ParseHybridRecipient(r)
		if err != nil {
			return nil, fmt.Errorf("recipient: %w", err)
		}
		rs[i] = p
	}
	return age.Encrypt(dst, rs...)
}

// Seal encrypts b to the recipients.
func Seal(b []byte, recipients ...string) ([]byte, error) {
	var out bytes.Buffer
	w, err := SealWriter(&out, recipients...)
	if err != nil {
		return nil, err
	}
	if _, err := w.Write(b); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// Fingerprint is the short text by which people compare a public sealing key (contracts/osp-v1.md,
// section 4), for example "k7qd 2m4x p3ab 6wzt n5hc".
func Fingerprint(recipient string) string {
	sum := sha256.Sum256([]byte(recipient))
	text := strings.ToLower(base32.StdEncoding.EncodeToString(sum[:]))
	return strings.Join([]string{text[:4], text[4:8], text[8:12], text[12:16], text[16:20]}, " ")
}

// ValidRecipient reports whether s is a public sealing key.
func ValidRecipient(s string) bool {
	_, err := age.ParseHybridRecipient(s)
	return err == nil
}
