// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

//go:build unix

package main

import (
	"context"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func init() {
	folder := os.Getenv("TEST_FOLDER")
	say := func(what string) error { return os.WriteFile(filepath.Join(folder, what), nil, 0o600) }
	hears := func(do func(context.Context) error) error {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		toTheEnd()
		return do(ctx)
	}
	// "obhijatra update" of the version that is installed.
	parts["update"] = func() error {
		return hears(func(ctx context.Context) error {
			i, err := installer(os.Stdout, true)
			if err != nil {
				return err
			}
			if err := os.Setenv("TEST_PART", "install"); err != nil {
				return err
			}
			return i.Hand(ctx, i.Self)
		})
	}
	// "obhijatra install" of the new one, which hears that somebody breaks it off, and has to ask another program for
	// its way back.
	parts["install"] = func() error {
		return hears(func(ctx context.Context) error {
			i, err := installer(os.Stdout, true)
			if err != nil {
				return err
			}
			if err := say("begun"); err != nil {
				return err
			}
			select {
			case <-ctx.Done():
			case <-time.After(700 * time.Millisecond):
			}
			if err := os.Setenv("TEST_PART", "restore"); err != nil {
				return err
			}
			if _, err := i.Program(context.WithoutCancel(ctx), os.Stdout, i.Self); err != nil {
				return err
			}
			return say("the way back is done")
		})
	}
	parts["restore"] = func() error {
		if err := say("restoring"); err != nil {
			return err
		}
		for range 10 {
			time.Sleep(100 * time.Millisecond)
			if _, err := io.WriteString(os.Stdout, "Put back.\n"); err != nil {
				return err
			}
		}
		return nil
	}
}

// TestNobodyEndsItHalfWay presses Ctrl-C, twice, and closes the window during an update.
func TestNobodyEndsItHalfWay(t *testing.T) {
	for name, with := range map[string]syscall.Signal{"Ctrl-C": syscall.SIGINT, "the window is closed": syscall.SIGHUP} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			folder := t.TempDir()
			there := func(what string) {
				t.Helper()
				for end := time.Now().Add(20 * time.Second); ; time.Sleep(10 * time.Millisecond) {
					if _, err := os.Stat(filepath.Join(folder, what)); err == nil {
						return
					} else if time.Now().After(end) {
						t.Fatal("never came as far as:", what)
					}
				}
			}
			c := exec.CommandContext(t.Context(), os.Args[0]) //nolint:gosec // this test itself
			c.Env = append(os.Environ(), "TEST_PART=update", "TEST_FOLDER="+folder)
			c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} // a window of its own
			window, err := c.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := c.Start(); err != nil {
				t.Fatal(err)
			}
			for _, when := range []string{"begun", "restoring"} {
				there(when)
				if err := syscall.Kill(-c.Process.Pid, with); err != nil {
					t.Fatal(err)
				}
				if with == syscall.SIGHUP {
					_ = window.Close() // nobody reads what it says any more
				}
			}
			there("the way back is done")
			if err := c.Wait(); err != nil {
				t.Error(err)
			}
		})
	}
}
