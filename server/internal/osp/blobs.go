// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package osp

import (
	"net/http"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/blob"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// blob sends a file of a form, or a part of it. A file the person may not have and one that does
// not exist get the same answer.
func (s *Server) blob(r *request) error {
	sha := r.PathValue("sha")
	if !blob.ValidHash(sha) {
		return store.ErrNotFound
	}
	may := false
	err := s.Site.DB.Read(r.Context(), func(t *store.Tx) (err error) {
		may, err = s.Forms.MayReadFile(t, r.who, sha)
		return err
	})
	if err != nil {
		return err
	}
	if !may {
		return store.ErrNotFound
	}
	f, err := s.Site.Blobs.Open(sha)
	if err != nil {
		// The database says that the file exists, so this is a fault here and never the device's.
		return err
	}
	defer f.Close()
	h := r.w.Header()
	h.Set("Content-Type", "application/octet-stream")
	h.Set("ETag", `"`+sha+`"`)
	w := &ranged{ResponseWriter: r.w}
	http.ServeContent(w, r.Request, "", time.Time{}, f)
	if w.refused {
		h.Del("ETag")
		return problem{Status: http.StatusRequestedRangeNotSatisfiable, Code: "range_invalid"}
	}
	return nil
}

// ranged holds back the plain text that ServeContent writes for a range outside the file, so that a
// problem document can be sent like for every other error. The header with the true size stays.
type ranged struct {
	http.ResponseWriter
	refused bool
}

func (w *ranged) WriteHeader(status int) {
	if w.refused = status == http.StatusRequestedRangeNotSatisfiable; !w.refused {
		w.ResponseWriter.WriteHeader(status)
	}
}

func (w *ranged) Write(b []byte) (int, error) {
	if w.refused {
		return len(b), nil
	}
	return w.ResponseWriter.Write(b)
}
