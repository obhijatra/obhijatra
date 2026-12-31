// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package osp

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/obhijatra/obhijatra/server/internal/blob"
)

// contentFormat names the document inside a package's content file (crypto-v1.md, section 3).
const contentFormat = "obhijatra-content/1"

// anyType is the media type of a file whose own type is not known.
const anyType = "application/octet-stream"

// ErrContent covers every way the content of a package can break the contract.
var ErrContent = errors.New("content does not follow the contract")

// Content is the plain content of a package.
type Content struct {
	Format   string        `json:"format"`
	Instance string        `json:"instance"`
	Files    []ContentFile `json:"files"`
	// Client describes the app that made the record.
	Client map[string]any `json:"client,omitempty"`
}

// ContentFile is one attachment of a record. SHA and Size are those of the plain file. Blob names the
// sealed one; or From names the earlier revision of the record that brought the same file.
type ContentFile struct {
	Name string `json:"name"`
	Type string `json:"type"`
	Size int64  `json:"size"`
	SHA  string `json:"sha256"`
	Blob string `json:"blob,omitempty"`
	From string `json:"from,omitempty"`
}

var mediaType = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9!#$&^_.+-]{0,63}/[A-Za-z0-9][A-Za-z0-9!#$&^_.+-]{0,63}$`)

// ParseContent reads the plain content of a package whose manifest lists the sealed files.
func ParseContent(plain []byte, sealed []Ref) (Content, error) {
	var c Content
	if err := strictJSON(plain, &c); err != nil {
		// The error text of the JSON package can hold answers, so it goes no further.
		return c, fmt.Errorf("%w: not the JSON expected", ErrContent)
	}
	switch {
	case c.Format != contentFormat:
		return c, fmt.Errorf("%w: unknown format", ErrContent)
	case c.Instance == "":
		return c, fmt.Errorf("%w: no record", ErrContent)
	case c.Files == nil:
		return c, fmt.Errorf("%w: no list of files", ErrContent)
	case len(c.Files) > maxFiles:
		return c, fmt.Errorf("%w: too many files", ErrContent)
	}
	sizes := map[string]int64{}
	for _, r := range sealed {
		sizes[r.SHA] = r.Size
	}
	names := map[string]bool{}
	for i := range c.Files {
		f := &c.Files[i]
		if f.Type == "" {
			f.Type = anyType
		}
		if err := f.check(sizes); err != nil {
			return c, fmt.Errorf("%w: file %d: %w", ErrContent, i+1, err)
		}
		if n := strings.ToLower(f.Name); names[n] {
			return c, fmt.Errorf("%w: file %d: name used twice", ErrContent, i+1)
		} else {
			names[n] = true
		}
	}
	return c, nil
}

func (f ContentFile) check(sealed map[string]int64) error {
	size, listed := sealed[f.Blob]
	switch {
	case !fileName(f.Name):
		return errors.New("name not allowed")
	case !mediaType.MatchString(f.Type):
		return errors.New("type not allowed")
	case !blob.ValidHash(f.SHA):
		return errors.New("hash not allowed")
	case f.From != "" && (f.Blob != "" || !instanceText(f.From) || f.Size < 0 || f.Size > maxFile):
		return errors.New("not a file of an earlier revision")
	case f.From != "":
		return nil
	case !listed:
		return errors.New("not in the manifest")
	case f.Size < 0 || f.Size >= size:
		// Sealing always adds to a file.
		return errors.New("size does not fit the sealed file")
	}
	return nil
}

func fileName(n string) bool {
	return n != "" && utf8.RuneCountInString(n) <= 200 && !strings.HasPrefix(n, ".") &&
		!strings.ContainsFunc(n, func(r rune) bool { return r == '/' || r == '\\' || unicode.IsControl(r) })
}
