// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package export

import (
	"archive/zip"
	"context"
	"errors"
	"io"
	"slices"
	"strings"

	"github.com/obhijatra/obhijatra/server/internal/blob"
	"github.com/obhijatra/obhijatra/server/internal/data"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// writeMedia writes a ZIP with one folder per record. The folder has the record's ID, which is also
// in the first column of the other exports.
func (j *Job) writeMedia(ctx context.Context, out io.Writer) error {
	z := zip.NewWriter(out)
	var lost []string
	err := j.s.Data.Each(ctx, j.query, func(rows []store.SubmissionRow) error {
		ids := make([]string, len(rows))
		for i, r := range rows {
			ids[i] = r.ID
		}
		var files map[string][]store.SubmissionFile
		err := j.s.Data.Site.DB.Read(ctx, func(t *store.Tx) (err error) {
			files, err = t.CurrentFiles(ids)
			return err
		})
		if err != nil {
			return err
		}
		for _, r := range rows {
			chosen, err := j.chosenFiles(r, files[r.ID])
			if err != nil {
				return err
			}
			names := &nameList{seen: map[string]bool{}}
			for _, f := range chosen {
				path := r.ID + "/" + names.take(entryName(f.Name))
				err := j.copyFile(ctx, z, path, f)
				if errors.Is(err, blob.ErrNotFound) {
					lost = append(lost, path)
					continue
				}
				if err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if len(lost) > 0 {
		// Said openly, rather than leaving someone to find out later.
		w, err := z.Create("missing-files.txt")
		if err != nil {
			return err
		}
		if _, err := io.WriteString(w, "These files are named by records but are not on the server:\n"+strings.Join(lost, "\n")+"\n"); err != nil {
			return err
		}
	}
	return z.Close()
}

// chosenFiles leaves out the files of questions that were not chosen.
func (j *Job) chosenFiles(r store.SubmissionRow, files []store.SubmissionFile) ([]store.SubmissionFile, error) {
	if len(j.o.Fields) == 0 || len(files) == 0 || r.Data == nil {
		return files, nil
	}
	m, err := data.Decode(r.Data)
	if err != nil {
		return nil, err
	}
	questions := []string{}
	for _, f := range j.shape.Fields {
		if j.wanted(f) {
			questions = append(questions, f.Path)
		}
	}
	names := j.shape.FileNames(m, questions)
	return slices.DeleteFunc(files, func(f store.SubmissionFile) bool { return !slices.Contains(names, f.Name) }), nil
}

func (j *Job) copyFile(ctx context.Context, z *zip.Writer, path string, f store.SubmissionFile) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	src, err := j.s.Data.Site.Blobs.Open(f.SHA)
	if err != nil {
		return err
	}
	defer func() { _ = src.Close() }()
	// Photos, sound and video are packed already.
	w, err := z.CreateHeader(&zip.FileHeader{Name: path, Method: zip.Store, Modified: j.s.Data.Site.Clock().UTC()})
	if err != nil {
		return err
	}
	_, err = io.Copy(w, src)
	return err
}

// entryName makes sure, once more, that a name cannot lead out of its folder, and that every
// system can unpack it.
func entryName(name string) string {
	name = strings.TrimLeft(strings.Map(func(r rune) rune {
		if r < ' ' || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '_'
		}
		return r
	}, name), ".")
	name = strings.TrimRight(name, " .")
	if name == "" {
		return "file"
	}
	return name
}
