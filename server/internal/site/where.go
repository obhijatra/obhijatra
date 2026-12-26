// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package site

import (
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
)

// file is the built-in database.
func (c Config) file() string { return filepath.Join(c.Data, "obhijatra.db") }

func missing(file string) bool {
	_, err := os.Stat(file)
	return errors.Is(err, fs.ErrNotExist)
}

// Where names the data for a person at the keyboard: the full path of the folder, or the address of the
// database without the user and the password in it.
func (c Config) Where() string {
	if c.DatabaseURL != "" {
		if u, err := url.Parse(c.DatabaseURL); err == nil && u.Host != "" {
			return u.Scheme + "://" + u.Host + u.Path
		}
		return "the database named by --database"
	}
	return full(c.Data)
}

func full(path string) string {
	if p, err := filepath.Abs(path); err == nil {
		return p
	}
	return path
}

// InUse returns an error if there is no server here yet. Open would make a new, empty one, and a
// question about people would get a wrong answer from that.
func (c Config) InUse() error {
	switch {
	case c.DatabaseURL == "" && missing(c.file()):
		return fmt.Errorf("there is no Obhijatra data in %s; use the same --data, --keys and --database as for serve", c.Where())
	case missing(c.KeyFile):
		return fmt.Errorf("there is no key file %s; use the same --data, --keys and --database as for serve", full(c.KeyFile))
	}
	return nil
}
