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
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"filippo.io/age"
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

// LoadKeys reads the key file.
func LoadKeys(path string) (*Keys, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var f keyFile
	if err := json.Unmarshal(b, &f); err != nil || f.Format != keyFormat || len(f.Master) != 32 {
		return nil, fmt.Errorf("%s is not an Obhijatra key file", path)
	}
	s, err := age.ParseX25519Identity(f.Storage)
	if err != nil {
		return nil, fmt.Errorf("%s: storage key: %w", path, err)
	}
	return &Keys{master: f.Master, storage: s}, nil
}

// Save writes the key file, readable only by this user. It never replaces an existing file.
func (k *Keys) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(keyFile{keyFormat, keyAbout, k.master, k.storage.String()}, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, werr := f.Write(append(b, '\n'))
	return errors.Join(werr, f.Sync(), f.Close())
}

// LoadOrCreateKeys reads the key file, or makes one if there is none. created reports which.
func LoadOrCreateKeys(path string) (k *Keys, created bool, err error) {
	k, err = LoadKeys(path)
	if !errors.Is(err, fs.ErrNotExist) {
		return k, false, err
	}
	if k, err = NewKeys(); err != nil {
		return nil, false, err
	}
	return k, true, k.Save(path)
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
		return nil, errors.New("stored secret cannot be opened: wrong key file or damaged data")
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

// Open decrypts a sealed stream with any of the keys.
func Open(src io.Reader, keys ...*Sealer) (io.Reader, error) {
	ids := make([]age.Identity, len(keys))
	for i, k := range keys {
		ids[i] = k.id
	}
	r, err := age.Decrypt(src, ids...)
	if err != nil {
		return nil, fmt.Errorf("cannot open sealed content: %w", err)
	}
	return r, nil
}

// Seal encrypts b to the recipients.
func Seal(b []byte, recipients ...string) ([]byte, error) {
	rs := make([]age.Recipient, len(recipients))
	for i, r := range recipients {
		p, err := age.ParseHybridRecipient(r)
		if err != nil {
			return nil, fmt.Errorf("recipient: %w", err)
		}
		rs[i] = p
	}
	var out bytes.Buffer
	w, err := age.Encrypt(&out, rs...)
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

// ValidRecipient reports whether s is a public sealing key.
func ValidRecipient(s string) bool {
	_, err := age.ParseHybridRecipient(s)
	return err == nil
}
