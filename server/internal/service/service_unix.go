// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

//go:build linux || darwin

package service

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"github.com/obhijatra/obhijatra/server/internal/disk"
)

// Sudo is what goes before a command that only an administrator may use.
const Sudo = "sudo "

// Admin returns an error, with the command to type, if this is no administrator.
func (System) Admin(command string) error {
	if os.Geteuid() != 0 {
		return fmt.Errorf("%w: put sudo in front, as in: sudo obhijatra %s", ErrAdmin, command)
	}
	return nil
}

func programFolder(dir string) error { return os.MkdirAll(dir, 0o755) } // everybody may run it

func moveOver(from, to string) error { return os.Rename(from, to) }

func removePrograms(p Places) error {
	for _, name := range p.programs() {
		if err := os.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

// owner is the user that the server runs as.
type owner struct {
	name     string
	uid, gid int
	groups   []uint32 // the others that the user is in; the system starts the server with them
}

func lookup(u *user.User, err error) (*owner, error) {
	if err != nil {
		return nil, err
	}
	uid, err1 := strconv.Atoi(u.Uid)
	gid, err2 := strconv.Atoi(u.Gid)
	o := &owner{name: u.Username, uid: uid, gid: gid}
	if all, err := u.GroupIds(); err == nil {
		for _, g := range all {
			if n, err := strconv.ParseUint(g, 10, 32); err == nil {
				o.groups = append(o.groups, uint32(n))
			}
		}
	}
	o.groups = o.groups[:min(len(o.groups), 16)] // macOS takes no more
	return o, errors.Join(err1, err2)
}

// ownerOf returns who has a folder, or nil if it is not there or belongs to the administrator.
func ownerOf(dir string) (*owner, error) {
	st, err := os.Stat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	s, ok := st.Sys().(*syscall.Stat_t)
	if !ok || s.Uid == 0 {
		return nil, nil
	}
	return lookup(user.LookupId(strconv.FormatUint(uint64(s.Uid), 10)))
}

// folders makes those that are missing and gives them to the server's user. It leaves a folder alone that has
// something in it, except to see whether the server can work with it.
func folders(o *owner, dirs ...string) error {
	for _, dir := range dirs {
		var above []string // those that this makes on the way
		for d := filepath.Dir(dir); missing(d); d = filepath.Dir(d) {
			above = append(above, d)
		}
		if err := disk.MkdirAll(dir); err != nil {
			return err
		}
		for _, d := range above {
			if err := os.Chmod(d, 0o711); err != nil { //nolint:gosec // to go through, not to look around
				return err
			}
		}
		inside, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		// A disk that was just formatted for Linux is not quite empty.
		inside = slices.DeleteFunc(inside, func(e fs.DirEntry) bool { return e.Name() == "lost+found" })
		if len(inside) == 0 {
			_ = os.Chown(dir, o.uid, o.gid) // some disks know no owners; what counts is the test below
		}
		if o.may("-w", dir) && o.may("-x", dir) {
			continue
		}
		if err := o.reaches(dir); err != nil {
			return err
		}
		return fmt.Errorf("the server will run as the user %s, who cannot write in the folder %s. "+
			"Give it to that user first, with: sudo chown -R %s %q. A memory stick or disk that comes from Windows knows no owners: name that user when it is mounted (uid=%d), or format it for Linux", o.name, dir, o.name, dir, o.uid)
	}
	return nil
}

func missing(dir string) bool {
	_, err := os.Stat(dir)
	return errors.Is(err, fs.ErrNotExist)
}

// may asks the system whether the server's user can do something with a file or folder: read, write or go through.
func (o *owner) may(what, name string) bool {
	c := exec.Command("test", what, name) //nolint:noctx // it ends at once
	c.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: uint32(o.uid), Gid: uint32(o.gid), Groups: o.groups}}
	return c.Run() == nil
}

// reaches returns an error that names the first folder on the way that the server's user cannot go through.
func (o *owner) reaches(name string) error {
	var all []string
	for d := filepath.Dir(name); d != filepath.Dir(d); d = filepath.Dir(d) {
		all = append(all, d)
	}
	for _, d := range slices.Backward(all) {
		if o.may("-x", d) {
			continue
		}
		if strings.HasPrefix(name, "/media/") || strings.HasPrefix(name, "/run/media/") {
			return fmt.Errorf("the server will run as the user %s, who cannot get to %s. A disk that shows up there by itself is only for the person who is signed in at the screen. "+
				"Let the computer mount it in a folder of its own whenever it starts, such as /mnt/backup, and name that folder", o.name, name)
		}
		return fmt.Errorf("the server will run as the user %s, who cannot get to %s, because the folder %s is closed to others. Let them through, with: sudo chmod o+x %q", o.name, name, d, d)
	}
	return nil
}

// way returns every link on the way to a file and, as the last, the file itself or the first place that is not there.
// The folders above each are no links.
func way(name string) (places []string, err error) {
	at, left := "/", strings.Split(name, "/")
	for len(left) > 0 {
		next := filepath.Join(at, left[0])
		left = left[1:]
		to, err := os.Readlink(next)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return append(places, next), err
		case err != nil: // it is no link
			at = next
			continue
		case len(places) == 255: // as many as the system follows
			return nil, fmt.Errorf("%s is a link that leads round in a circle", name)
		}
		places = append(places, next)
		if filepath.IsAbs(to) {
			at = "/"
		}
		left = append(strings.Split(to, "/"), left...)
	}
	return append(places, at), nil
}

// readable returns an error if the server's user cannot read a file.
func (o *owner) readable(files []string) error {
	for _, name := range files {
		if o.may("-r", name) {
			continue
		}
		if missing(name) {
			return fmt.Errorf("there is no file %s", name)
		}
		// Programs that fetch certificates keep links, and the files that these lead to in another closed folder.
		places, err := way(name)
		if err != nil {
			return err
		}
		file := name
		for _, file = range places {
			if err := o.reaches(file); err != nil {
				return err
			}
		}
		return fmt.Errorf("the server will run as the user %s, who cannot read the file %s. Let it, with: sudo chgrp %d %q && sudo chmod g+r %q", o.name, name, o.gid, file, file)
	}
	return nil
}

// passable lets the server's user reach a folder that this program made for the administrator only.
func passable(o *owner, dirs ...string) error {
	for _, dir := range dirs {
		if err := errors.Join(os.Chown(dir, 0, o.gid), os.Chmod(dir, 0o750)); err != nil {
			return err
		}
	}
	return nil
}

// keep writes the settings: only the administrator changes them, and only the server's user reads them. On macOS
// the server's user is a person, whose group is that of everybody else: there the file is that person's own.
func keep(o *owner, file, text string) error {
	dir := filepath.Dir(file)
	if err := disk.MkdirAll(dir); err != nil {
		return err
	}
	if err := passable(o, dir); err != nil {
		return err
	}
	if err := disk.WriteFile(file, []byte(text), 0o600); err != nil {
		return err
	}
	if runtime.GOOS == "darwin" {
		return os.Chown(file, o.uid, o.gid)
	}
	return errors.Join(os.Chown(file, 0, o.gid), os.Chmod(file, 0o640))
}
