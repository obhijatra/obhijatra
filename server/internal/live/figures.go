// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package live

import (
	"context"
	"encoding/json"

	"github.com/obhijatra/obhijatra/server/internal/store"
)

// Figures says in numbers how many took part in a session and what they did, also after single answers were deleted.
func (s *Service) Figures(ctx context.Context, session string) (out store.LiveFigures, err error) {
	return out, s.Site.DB.Read(ctx, func(t *store.Tx) error {
		l, err := t.LiveSession(session)
		if err != nil {
			return err
		}
		out, err = figures(t, l)
		return err
	})
}

func figures(t *store.Tx, l store.LiveSession) (out store.LiveFigures, err error) {
	if len(l.Figures) > 0 {
		err = json.Unmarshal(l.Figures, &out)
		return out, err
	}
	return t.LiveFigures(l.ID)
}
