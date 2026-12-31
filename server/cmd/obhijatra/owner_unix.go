// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

//go:build unix

package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"syscall"

	"github.com/obhijatra/obhijatra/server/internal/disk"
	"github.com/obhijatra/obhijatra/server/internal/site"
)

// owner is the user that the data belongs to, for an administrator who typed a command. Nil is for everybody else,
// and for data that belongs to an administrator.
type owner struct {
	uid, gid uint32
	name     string
	groups   []int
}

// ownerOf finds out as which user a command has to go on. What this program wrote as administrator, the server could
// not read afterwards; and what a server wrote that runs as administrator, nobody else can read. If there is no
// data yet, it will belong to the owner of the folder that it comes into. A key file that nobody named is then
// that of the user.
func ownerOf(c *site.Config) (*owner, error) {
	if os.Geteuid() != 0 {
		return nil, nil
	}
	data, err := filepath.Abs(c.Data)
	if err != nil {
		return nil, err
	}
	st, err := idOf(disk.Nearest(data))
	if err != nil || st.Uid == 0 {
		return nil, err
	}
	// The folder alone says too little: somebody made it, and then started the server as administrator.
	for _, name := range []string{markFile, "lock", site.DatabaseFile, site.DatabaseFile + "-wal", site.DatabaseFile + "-shm"} {
		if of, err := idOf(filepath.Join(data, name)); err == nil && of.Uid == 0 {
			return nil, nil
		}
	}
	o := &owner{uid: st.Uid, gid: st.Gid, name: strconv.FormatUint(uint64(st.Uid), 10), groups: []int{int(st.Gid)}}
	u, err := user.LookupId(o.name)
	if err != nil {
		return o, nil //nolint:nilerr // a user without a name, as in containers
	}
	o.name = u.Username
	if more, err := u.GroupIds(); err == nil {
		for _, g := range more {
			if n, err := strconv.Atoi(g); err == nil && n != 0 {
				o.groups = append(o.groups, n)
			}
		}
	}
	o.groups = o.groups[:min(len(o.groups), 16)] // macOS takes no more
	if c.KeyFile == usualKeyFile() && u.HomeDir != "" {
		if err := errors.Join(os.Setenv("HOME", u.HomeDir), os.Unsetenv("XDG_CONFIG_HOME")); err != nil {
			return nil, err
		}
		c.KeyFile = usualKeyFile()
	}
	return o, nil
}

// markFile is in the data folder while the server that uses it runs as administrator, or last did.
const markFile = "administrator"

// markOwner notes that for the commands. The files say it only for as long as the server runs, if somebody
// started it as themselves first: the database and the lock stay theirs.
func markOwner(c site.Config) error {
	name := filepath.Join(c.Data, markFile)
	if os.Geteuid() == 0 {
		return os.WriteFile(name, nil, 0o600)
	}
	if err := os.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func idOf(name string) (*syscall.Stat_t, error) {
	st, err := os.Stat(name)
	if err != nil {
		return nil, err
	}
	s, ok := st.Sys().(*syscall.Stat_t)
	if !ok {
		return nil, errors.ErrUnsupported
	}
	return s, nil
}

// goOn continues as that user, for good.
func (o *owner) goOn(c site.Config) error {
	if o == nil {
		return nil
	}
	if err := errors.Join(syscall.Setgroups(o.groups), syscall.Setgid(int(o.gid)), syscall.Setuid(int(o.uid))); err != nil {
		return fmt.Errorf("the data in %s belongs to the user %s, and this program cannot go on as that user: %w", c.Data, o.name, err)
	}
	f, err := os.Open(c.KeyFile)
	if errors.Is(err, fs.ErrPermission) {
		return o.keys(c, err)
	}
	if err == nil {
		return f.Close()
	}
	return nil
}

func (o *owner) keys(c site.Config, err error) error {
	return fmt.Errorf("the data in %s belongs to the user %s, so this goes on as that user, who cannot use the key file %s. Name another place for it with --keys: %w", c.Data, o.name, c.KeyFile, err)
}

// keep looks whether that user can write a new key file. That comes last when a backup is put back, and with a
// large one a person would wait long for bad news.
func (o *owner) keep(c site.Config) error {
	if _, err := os.Stat(c.KeyFile); o == nil || err == nil {
		return nil
	}
	const writeAndEnter = 3
	if err := syscall.Access(disk.Nearest(filepath.Dir(c.KeyFile)), writeAndEnter); err != nil {
		return o.keys(c, err)
	}
	return nil
}

// ofAdministrator says that what this program writes belongs to an administrator.
func ofAdministrator() bool { return os.Geteuid() == 0 }
