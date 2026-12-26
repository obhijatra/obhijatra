// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package export

import (
	"archive/zip"
	"compress/flate"
	"errors"
	"hash"
	"hash/crc32"
	"io"
	"os"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/site"
)

// packing is quick rather than tight: a Raspberry Pi has to do it while someone waits.
const packing = 2

// bundle writes a ZIP file with several entries at the same time. A ZIP can only hold one entry
// after another, so the first goes straight out and the others wait in temporary files, which are
// packed and encrypted like everything else on the disk.
type bundle struct {
	s     *site.Site
	zip   *zip.Writer
	first io.Writer
	later []*waiting
}

func newBundle(s *site.Site, w io.Writer) *bundle {
	z := zip.NewWriter(w)
	z.RegisterCompressor(zip.Deflate, func(w io.Writer) (io.WriteCloser, error) { return flate.NewWriter(w, packing) })
	return &bundle{s: s, zip: z}
}

// add starts an entry that is written to until the bundle is finished.
func (b *bundle) add(name string) (io.Writer, error) {
	if b.first == nil {
		w, err := b.entry(name)
		b.first = w
		return w, err
	}
	w, err := newWaiting(b.s, name)
	if err != nil {
		return nil, err
	}
	b.later = append(b.later, w)
	return w, nil
}

// entry starts an entry that is written at once, before any other. Everything added must be done.
func (b *bundle) entry(name string) (io.Writer, error) {
	return b.zip.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: b.now()})
}

func (b *bundle) now() time.Time { return b.s.Clock().UTC() }

// settle writes the waiting entries. After it only entry may be used.
func (b *bundle) settle() error {
	for _, w := range b.later {
		if err := w.copyTo(b.zip, b.now()); err != nil {
			return err
		}
	}
	return nil
}

// Close removes the temporary files.
func (b *bundle) Close() error {
	var all error
	for _, w := range b.later {
		all = errors.Join(all, w.file.Close(), os.Remove(w.file.Name()))
	}
	b.later = nil
	return all
}

// waiting is an entry in a temporary file, already packed.
type waiting struct {
	s      *site.Site
	name   string
	file   *os.File
	sealed io.WriteCloser
	packed *flate.Writer
	sum    hash.Hash32
	size   uint64
	small  uint64
}

func newWaiting(s *site.Site, name string) (*waiting, error) {
	f, err := os.CreateTemp(s.Blobs.Incoming(), "export-*")
	if err != nil {
		return nil, err
	}
	w := &waiting{s: s, name: name, file: f, sum: crc32.NewIEEE()}
	if w.sealed, err = s.Keys.StorageWriter(f); err == nil {
		w.packed, err = flate.NewWriter(packedCounter{w}, packing)
	}
	if err != nil {
		return nil, errors.Join(err, f.Close(), os.Remove(f.Name()))
	}
	return w, nil
}

type packedCounter struct{ w *waiting }

func (c packedCounter) Write(p []byte) (int, error) {
	n, err := c.w.sealed.Write(p)
	c.w.small += uint64(n)
	return n, err
}

func (w *waiting) Write(p []byte) (int, error) {
	n, err := w.packed.Write(p)
	_, _ = w.sum.Write(p[:n])
	w.size += uint64(n)
	return n, err
}

func (w *waiting) copyTo(z *zip.Writer, at time.Time) error {
	if err := errors.Join(w.packed.Close(), w.sealed.Close()); err != nil {
		return err
	}
	st, err := w.file.Stat()
	if err != nil {
		return err
	}
	src, size, err := w.s.Keys.StorageReader(w.file, st.Size())
	if err != nil {
		return err
	}
	dst, err := z.CreateRaw(&zip.FileHeader{Name: w.name, Method: zip.Deflate, Modified: at, CRC32: w.sum.Sum32(), CompressedSize64: w.small, UncompressedSize64: w.size})
	if err != nil {
		return err
	}
	_, err = io.Copy(dst, io.NewSectionReader(src, 0, size))
	return err
}
