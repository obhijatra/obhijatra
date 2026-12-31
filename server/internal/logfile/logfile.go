// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Package logfile keeps the server's log in a file that does not grow for ever, on systems that do not keep the
// log of a service themselves.
package logfile

import (
	"errors"
	"io/fs"
	"os"
	"strconv"
	"sync"
)

// The present file and the older ones, name.1 to name.4, take up to 50 MB together.
const (
	most  = 10 << 20
	older = 4
)

// File is a log.
type File struct {
	name string
	most int64

	mu   sync.Mutex
	f    *os.File
	size int64
}

// Open goes on with a log or begins one.
func Open(name string) (*File, error) {
	l := &File{name: name, most: most}
	return l, l.open()
}

func (l *File) open() error {
	f, err := os.OpenFile(l.name, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	st, err := f.Stat()
	if err != nil {
		return errors.Join(err, f.Close())
	}
	l.f, l.size = f, st.Size()
	return nil
}

func (l *File) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f != nil && l.size+int64(len(p)) > l.most && l.size > 0 {
		// If a file cannot be moved, such as while somebody reads it on Windows, the log goes on where it is.
		_ = l.f.Close()
		l.f = nil
		_ = l.turn()
	}
	if l.f == nil {
		if err := l.open(); err != nil {
			return 0, err
		}
	}
	n, err := l.f.Write(p)
	l.size += int64(n)
	return n, err
}

func (l *File) turn() error {
	numbered := func(n int) string {
		if n == 0 {
			return l.name
		}
		return l.name + "." + strconv.Itoa(n)
	}
	for n := older; n > 0; n-- {
		if err := os.Rename(numbered(n-1), numbered(n)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

// Close ends the log.
func (l *File) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f == nil {
		return nil
	}
	err := l.f.Close()
	l.f = nil
	return err
}
