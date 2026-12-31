// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Package settings is the file in which a server that was installed for the whole computer keeps its options. Every
// command reads it, so that nobody has to type the same options again, and to look at the wrong data is hard.
package settings

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Prefix begins the names of all options.
const Prefix = "OBHIJATRA_"

// PathOption names another file, or none if it is set and empty.
const PathOption = Prefix + "SETTINGS"

const heading = `# The options of the Obhijatra server on this computer. Change them with "obhijatra install" and the option,
# or here; then start the server again. Passwords can be in here: keep this file to yourself.
`

// Path returns where the file is, or "" for none.
func Path() string {
	if p, set := os.LookupEnv(PathOption); set {
		return p
	}
	return Installed()
}

// Installed returns where the file of a server is that was installed for the whole computer.
func Installed() string { return filepath.Join(Folder, "settings.env") }

// ErrDenied means that the file is there and only an administrator can read it.
var ErrDenied = errors.New("the options of the server on this computer can only be read by an administrator")

// Read returns the options in the file. If there is none it returns nil.
func Read(path string) (map[string]string, error) {
	if path == "" {
		return nil, nil
	}
	f, err := os.Open(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, nil
	case errors.Is(err, fs.ErrPermission):
		return nil, fmt.Errorf("%w (%s)", ErrDenied, path)
	case err != nil:
		return nil, err
	}
	defer f.Close()
	out := map[string]string{}
	lines := bufio.NewScanner(f)
	for n := 1; lines.Scan(); n++ {
		line := strings.TrimSpace(strings.TrimPrefix(lines.Text(), "\ufeff"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, value, ok := strings.Cut(line, "=")
		if name = strings.TrimSpace(name); !ok || !strings.HasPrefix(name, Prefix) {
			return nil, fmt.Errorf("%s, line %d: this is not an option; it looks like %sDATA=/a/folder", path, n, Prefix)
		}
		out[name] = strings.TrimSpace(value)
	}
	return out, lines.Err()
}

// Text is what the file holds. Options without a value are left out.
func Text(all map[string]string) (string, error) {
	text := heading
	for _, name := range slices.Sorted(maps.Keys(all)) {
		value := all[name]
		if strings.ContainsAny(value, "\r\n") || value != strings.TrimSpace(value) {
			return "", fmt.Errorf("the value of %s cannot be kept: it begins or ends with a space, or has a line break", name)
		}
		if value != "" {
			text += name + "=" + value + "\n"
		}
	}
	return text, nil
}
