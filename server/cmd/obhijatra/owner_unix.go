// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

//go:build unix

package main

import (
	"errors"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"syscall"

	"github.com/obhijatra/obhijatra/server/internal/disk"
)

// asOwner goes on as the user that the data belongs to, if an administrator started this. What this program
// wrote as administrator, the server could not read afterwards. And a server needs no more rights than that. If
// there is no data yet, it will belong to the owner of the folder that it comes into.
func asOwner(data string) error {
	if os.Geteuid() != 0 {
		return nil
	}
	data, err := filepath.Abs(data)
	if err != nil {
		return err
	}
	st, err := os.Stat(disk.Nearest(data))
	if err != nil {
		return err
	}
	s, ok := st.Sys().(*syscall.Stat_t)
	if !ok || s.Uid == 0 {
		return nil
	}
	groups := []int{int(s.Gid)}
	if u, err := user.LookupId(strconv.FormatUint(uint64(s.Uid), 10)); err == nil {
		if more, err := u.GroupIds(); err == nil {
			for _, g := range more {
				if n, err := strconv.Atoi(g); err == nil && n != 0 {
					groups = append(groups, n)
				}
			}
		}
	}
	groups = groups[:min(len(groups), 16)] // macOS takes no more
	if err := errors.Join(syscall.Setgroups(groups), syscall.Setgid(int(s.Gid)), syscall.Setuid(int(s.Uid))); err != nil {
		return fmt.Errorf("the data in %s belongs to another user, and this program cannot work as that user: %w", data, err)
	}
	return nil
}
