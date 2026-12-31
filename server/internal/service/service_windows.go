// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package service

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"

	"github.com/obhijatra/obhijatra/server/internal/disk"
	"github.com/obhijatra/obhijatra/server/internal/settings"
)

const (
	name = "Obhijatra"
	// Windows makes this account by itself, for this service alone. It has no password.
	account = `NT SERVICE\` + name
)

var program = filepath.Join(cmp.Or(os.Getenv("ProgramFiles"), `C:\Program Files`), name)

// LogHint says where the log is.
var LogHint = filepath.Join(settings.Folder, "log", "obhijatra.log")

// Places returns where everything is unless somebody chooses otherwise.
func (System) Places() Places {
	in := func(parts ...string) string { return filepath.Join(append([]string{settings.Folder}, parts...)...) }
	return Places{
		Program: filepath.Join(program, "obhijatra.exe"), Previous: filepath.Join(program, "obhijatra-previous.exe"), Settings: settings.Installed(),
		Data: in("data"), Keys: in("keys", "keys.json"), Backups: in("backups"), Log: LogHint, Errors: in("log", "last-error.txt"),
	}
}

// Taken says whether an error means that another program has the port. The web server of Windows itself does not share
// it, and then Windows speaks of missing rights.
func Taken(err error) bool {
	return errors.Is(err, windows.WSAEADDRINUSE) || errors.Is(err, windows.WSAEACCES)
}

// Sudo is what goes before a command that only an administrator may use. Here the whole window has to be one of an
// administrator.
const Sudo = ""

// Admin returns an error, with the command to type, if this is no administrator.
func (System) Admin(command string) error {
	if !windows.GetCurrentProcessToken().IsElevated() {
		return fmt.Errorf("%w: search for \"Terminal\" in the Start menu, click it with the right button, choose \"Run as administrator\", and type there: obhijatra %s", ErrAdmin, command)
	}
	return nil
}

func programFolder(dir string) error { return os.MkdirAll(dir, 0o755) }

// olds returns the programs that aside has moved away.
func olds(program string) []string {
	all, _ := filepath.Glob(program + ".old*")
	return all
}

// aside gives a program another name. Windows allows that while it runs, but lets nobody delete it or replace it then.
func aside(program string) (string, error) {
	for _, before := range olds(program) {
		_ = os.Remove(before)
	}
	// One that runs is still there: "obhijatra update" has moved itself aside, and now puts something back.
	left, old := olds(program), program+".old"
	for n := 2; slices.Contains(left, old); n++ {
		old = fmt.Sprint(program, ".old", n)
	}
	return old, os.Rename(program, old)
}

// moveOver works while the program runs.
func moveOver(from, to string) error {
	old, err := aside(to)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := os.Rename(from, to); err != nil {
		return errors.Join(err, os.Rename(old, to))
	}
	_ = os.Remove(old) // the next time, if it is running now
	return nil
}

func open() (*mgr.Mgr, *mgr.Service, error) {
	m, err := mgr.Connect()
	if err != nil {
		return nil, nil, err
	}
	s, err := m.OpenService(name)
	if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
		return m, nil, nil
	}
	if err != nil {
		return nil, nil, errors.Join(err, m.Disconnect())
	}
	return m, s, nil
}

// with calls f with the service, or with nil if there is none.
func with(f func(*mgr.Mgr, *mgr.Service) error) error {
	m, s, err := open()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	if s != nil {
		defer s.Close()
	}
	return f(m, s)
}

// Installed says whether the service is there.
func (System) Installed() bool {
	var there bool
	_ = with(func(_ *mgr.Mgr, s *mgr.Service) error { there = s != nil; return nil })
	return there
}

// Register makes the service, or changes it.
func (System) Register(p Plan) error {
	dirs := []string{p.Data, filepath.Dir(p.Keys), p.Backups, filepath.Dir(cmp.Or(p.Log, LogHint))}
	for _, dir := range dirs { // before there is a service that would then be half finished
		if _, err := os.Stat(filepath.VolumeName(dir) + `\`); err != nil {
			return fmt.Errorf("the folder %s cannot be used: %w", dir, err)
		}
	}
	if err := with(func(m *mgr.Mgr, s *mgr.Service) (err error) {
		c := mgr.Config{
			ServiceType: windows.SERVICE_WIN32_OWN_PROCESS, StartType: mgr.StartAutomatic, ErrorControl: mgr.ErrorNormal,
			ServiceStartName: account, DisplayName: "Obhijatra", Description: "The Obhijatra survey server",
			SidType: windows.SERVICE_SID_TYPE_UNRESTRICTED,
		}
		if s == nil {
			if s, err = m.CreateService(name, p.Program, c, "serve"); err != nil {
				return err
			}
			defer s.Close()
		} else {
			c.BinaryPathName = windows.ComposeCommandLine([]string{p.Program, "serve"})
			if err := s.UpdateConfig(c); err != nil {
				return err
			}
		}
		return again(s)
	}); err != nil {
		return err
	}
	// The service has to be there already: its account comes with it.
	if err := folder(settings.Folder, "RX"); err != nil {
		return err
	}
	for _, dir := range dirs {
		if err := folder(dir, "M"); err != nil {
			return err
		}
	}
	for _, file := range p.Reads {
		if err := command("icacls", file, "/grant", account+":R"); err != nil {
			return fmt.Errorf("the service cannot be allowed to read %s: %w", file, err)
		}
	}
	if err := disk.WriteFile(p.Places.Settings, []byte(strings.ReplaceAll(p.Settings, "\n", "\r\n")), 0o600); err != nil {
		return err
	}
	return errors.Join(onPath(filepath.Dir(p.Program), true), firewall(p))
}

// folder makes a folder that only administrators and the service can open. One that is there already keeps the
// rights that it has, and the service gets its own.
func folder(dir, rights string) error {
	args := []string{dir, "/grant:r", account + ":(OI)(CI)" + rights}
	if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) || dir == settings.Folder {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
		const system, administrators = "*S-1-5-18", "*S-1-5-32-544"
		args = append(args, system+":(OI)(CI)F", administrators+":(OI)(CI)F", "/inheritance:r")
	}
	if err := command("icacls", args...); err != nil {
		return fmt.Errorf("the service cannot be given the folder %s: %w", dir, err)
	}
	return nil
}

func firewall(p Plan) error {
	_ = command("netsh", "advfirewall", "firewall", "delete", "rule", "name="+name) // an error if there was none
	if !p.Open {
		return nil
	}
	return command("netsh", "advfirewall", "firewall", "add", "rule", "name="+name, "dir=in", "action=allow", "protocol=TCP", "program="+p.Program, "profile=any")
}

// onPath lets people type "obhijatra" in a new window, or no longer.
func onPath(dir string, wanted bool) error {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\Session Manager\Environment`, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	now, kind, err := k.GetStringValue("Path")
	if err != nil {
		return err
	}
	all := strings.Split(now, ";")
	there := func(x string) bool { return strings.EqualFold(strings.TrimRight(x, `\`), dir) }
	if slices.ContainsFunc(all, there) == wanted {
		return nil
	}
	if wanted {
		all = append(slices.DeleteFunc(all, func(x string) bool { return x == "" }), dir)
	} else {
		all = slices.DeleteFunc(all, there)
	}
	if kind == registry.EXPAND_SZ {
		err = k.SetExpandStringValue("Path", strings.Join(all, ";"))
	} else {
		err = k.SetStringValue("Path", strings.Join(all, ";"))
	}
	if err != nil {
		return err
	}
	// Tell the programs that are running, such as the Start menu.
	const everybody, settingChange, ifHung = 0xffff, 0x1a, 2
	what, err := windows.UTF16PtrFromString("Environment")
	if err != nil {
		return err
	}
	_, _, _ = windows.NewLazySystemDLL("user32.dll").NewProc("SendMessageTimeoutW").Call(everybody, settingChange, 0, uintptr(unsafe.Pointer(what)), ifHung, 1000, 0)
	return nil
}

// pause is how long Windows waits before it starts a server that has failed again.
const pause = 5 * time.Second

// again lets Windows do that whenever the server fails.
func again(s *mgr.Service) error {
	start := mgr.RecoveryAction{Type: mgr.ServiceRestart, Delay: pause}
	return errors.Join(s.SetRecoveryActions([]mgr.RecoveryAction{start, start, start}, 60), s.SetRecoveryActionsOnNonCrashFailures(true))
}

// Start starts the service and does not wait until the server answers.
func (y System) Start() error {
	if err := y.Stop(); err != nil {
		return err
	}
	return with(func(_ *mgr.Mgr, s *mgr.Service) error {
		if s == nil {
			return errors.New("the service is not installed")
		}
		return errors.Join(again(s), s.Start()) // the power may have gone in the middle of Stop
	})
}

// Stop returns when the server has ended and stays so. After a failure Windows starts it again, whatever anybody says
// in the pause before that: in the middle of an update that would be the version that has just failed. So it takes that
// back until the pause is over. After that Windows does it again, also for a server that starts with the computer.
func (System) Stop() error {
	return with(func(_ *mgr.Mgr, s *mgr.Service) (err error) {
		if s == nil {
			return nil
		}
		var over time.Time
		defer func() {
			if !over.IsZero() {
				err = errors.Join(err, again(s))
			}
		}()
		for range 1000 {
			now, err := s.Query()
			if err != nil {
				return err
			}
			switch now.State {
			case svc.Stopped:
				failed := now.Win32ExitCode != 0 && now.Win32ExitCode != uint32(windows.ERROR_SERVICE_NEVER_STARTED)
				if failed && over.IsZero() {
					switch planned, err := s.RecoveryActions(); {
					case err != nil:
						return err
					case len(planned) > 0:
						over = time.Now().Add(pause + time.Second)
						if err := s.ResetRecoveryActions(); err != nil {
							return err
						}
					}
				}
				if !failed || time.Now().After(over) {
					return nil
				}
			case svc.Running:
				if _, err := s.Control(svc.Stop); err != nil && !errors.Is(err, windows.ERROR_SERVICE_NOT_ACTIVE) && !errors.Is(err, windows.ERROR_SERVICE_CANNOT_ACCEPT_CTRL) {
					return err
				}
			}
			time.Sleep(100 * time.Millisecond)
		}
		return errors.New("the server does not stop")
	})
}

// removePrograms cannot delete the one that runs now. Windows does that when it starts the next time, by the name that
// it has now: so it gets another one, or else the program would be gone that somebody installs until then.
func removePrograms(p Places) error {
	var errs error
	var left []string
	for _, name := range p.programs() {
		if err := os.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
			_, err = aside(name)
			errs = errors.Join(errs, err)
		}
		left = append(left, olds(name)...)
	}
	for _, name := range append(left, filepath.Dir(p.Program)) {
		err := os.Remove(name)
		if err == nil || errors.Is(err, fs.ErrNotExist) {
			continue
		}
		at, err := windows.UTF16PtrFromString(name)
		if err == nil {
			err = windows.MoveFileEx(at, nil, windows.MOVEFILE_DELAY_UNTIL_REBOOT)
		}
		errs = errors.Join(errs, err)
	}
	return errs
}

// Remove takes the service and the programs away. The data stays.
func (y System) Remove() error {
	p := y.Places()
	return errors.Join(y.Stop(), firewall(Plan{}), onPath(filepath.Dir(p.Program), false), with(func(_ *mgr.Mgr, s *mgr.Service) error {
		if s == nil {
			return nil
		}
		return s.Delete()
	}), removePrograms(p))
}

// Run calls f if Windows has started this program as a service, and cancels its context when Windows wants it to
// end.
func Run(f func(context.Context) error) (bool, error) {
	if is, err := svc.IsWindowsService(); err != nil || !is {
		return false, err
	}
	h := &handler{f: f}
	return true, errors.Join(svc.Run(name, h), h.err)
}

type handler struct {
	f   func(context.Context) error
	err error
}

// Execute is called by Windows.
func (h *handler) Execute(_ []string, asks <-chan svc.ChangeRequest, tell chan<- svc.Status) (bool, uint32) {
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	ended := make(chan error, 1)
	go func() { ended <- h.f(ctx) }()
	// It counts as running at once. Windows would not wait for an update that copies the database first; whoever
	// wants to know more reads what package running says.
	running := svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	tell <- running
	for {
		select {
		case h.err = <-ended:
			tell <- svc.Status{State: svc.StopPending}
			if h.err != nil && ctx.Err() == nil {
				return true, 1 // Windows starts it again
			}
			return false, 0
		case ask := <-asks:
			switch ask.Cmd {
			case svc.Interrogate:
				tell <- ask.CurrentStatus
			case svc.Stop, svc.Shutdown:
				tell <- svc.Status{State: svc.StopPending, WaitHint: 60_000}
				stop()
			}
		}
	}
}

// Ended keeps why the server ended, if Windows has started it, which Run says.
func (y System) Ended(started bool, err error) {
	if started {
		keepError(y.Places().Errors, err)
	}
}

// Apart keeps a program from hearing what somebody types in this window, such as Ctrl-C.
func Apart(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP}
}

// OwnWindow says that somebody clicked on the program: its window closes when it ends.
func OwnWindow() bool {
	var ids [2]uint32
	n, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetConsoleProcessList").Call(uintptr(unsafe.Pointer(&ids[0])), uintptr(len(ids)))
	return n == 1
}

// Elevate starts this program again as administrator, after Windows has asked the person.
func Elevate(args string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	verb, err1 := windows.UTF16PtrFromString("runas")
	file, err2 := windows.UTF16PtrFromString(self)
	with, err3 := windows.UTF16PtrFromString(args)
	if err := errors.Join(err1, err2, err3); err != nil {
		return err
	}
	return windows.ShellExecute(0, verb, file, with, nil, windows.SW_SHOWNORMAL)
}
