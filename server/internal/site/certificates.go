// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package site

import (
	"context"
	"path/filepath"

	"golang.org/x/crypto/acme/autocert"

	"github.com/obhijatra/obhijatra/server/internal/crypto"
)

// Certificates keeps the website's free certificate, with its private keys, in the data folder. They
// are encrypted like every other secret there: a copy of the folder is not enough to pose as this
// server.
func (s *Site) Certificates() autocert.Cache {
	return certificates{autocert.DirCache(filepath.Join(s.Config.Data, "certificates")), s.Keys}
}

type certificates struct {
	files autocert.DirCache
	keys  *crypto.Keys
}

func (c certificates) Get(ctx context.Context, name string) ([]byte, error) {
	b, err := c.files.Get(ctx, name)
	if err != nil {
		return nil, err
	}
	if b, err = c.keys.DecryptSecret("certificates|"+name, b); err != nil {
		return nil, autocert.ErrCacheMiss // a new certificate costs less than a server that is not reachable
	}
	return b, nil
}

func (c certificates) Put(ctx context.Context, name string, b []byte) error {
	b, err := c.keys.EncryptSecret("certificates|"+name, b)
	if err != nil {
		return err
	}
	return c.files.Put(ctx, name, b)
}

func (c certificates) Delete(ctx context.Context, name string) error {
	return c.files.Delete(ctx, name)
}
