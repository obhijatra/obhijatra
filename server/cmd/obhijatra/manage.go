// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package main

import (
	"bufio"
	"cmp"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/backup"
	"github.com/obhijatra/obhijatra/server/internal/disk"
	"github.com/obhijatra/obhijatra/server/internal/install"
	"github.com/obhijatra/obhijatra/server/internal/office"
	"github.com/obhijatra/obhijatra/server/internal/running"
	"github.com/obhijatra/obhijatra/server/internal/service"
	"github.com/obhijatra/obhijatra/server/internal/settings"
	"github.com/obhijatra/obhijatra/server/internal/site"
)

// byInstaller tells a program that this one has started it, and takes care of the service.
const byInstaller = settings.Prefix + "BY_INSTALLER"

// installer works on this computer.
func installer(out io.Writer, yes bool) (*install.Installer, error) {
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	i := &install.Installer{Machine: service.System{}, Out: out, Yes: yes, Self: self, Version: site.Version, Check: checkOptions, Patience: time.Minute}
	if st, err := os.Stdin.Stat(); err == nil && st.Mode()&os.ModeCharDevice != 0 {
		i.In = bufio.NewReader(os.Stdin)
	}
	i.Program = install.Capture(func(ctx context.Context, out, errs io.Writer, program string, args ...string) error {
		env := append(slices.DeleteFunc(os.Environ(), func(v string) bool { return strings.HasPrefix(v, settings.Prefix) }), byInstaller+"=1")
		if n := slices.Index(args, "--database"); n >= 0 && n+1 < len(args) {
			// Everybody on this computer can see with what a program was started, and the address holds a password.
			env = append(env, settings.Prefix+"DATABASE="+args[n+1])
			args = slices.Delete(slices.Clone(args), n, n+2)
		}
		c := exec.CommandContext(ctx, program, args...)
		service.Apart(c) // whoever types Ctrl-C tells this program, and it may need the other one for its way back
		c.Cancel = func() error {
			if c.Process.Signal(os.Interrupt) == nil {
				return nil
			}
			return c.Process.Kill()
		}
		c.WaitDelay = 30 * time.Second
		c.Stdout, c.Stderr = out, errs
		// What the server is told is in its file, and in nothing that this window happens to have.
		c.Env = env
		return c.Run()
	})
	i.Hand = func(ctx context.Context, program string, args ...string) error {
		// It hears Ctrl-C itself, and then puts everything back. Nobody may end it before that.
		c := exec.CommandContext(context.WithoutCancel(ctx), program, args...)
		c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
		var ended *exec.ExitError
		if err := c.Run(); errors.As(err, &ended) {
			return errors.New("the update did not go through") // the other program has said why
		} else if err != nil {
			return err
		}
		return nil
	}
	return i, nil
}

// toTheEnd lets this program and those that it starts go on when a connection breaks or somebody closes the window:
// half an update would be worse than one that nobody sees.
func toTheEnd() { signal.Ignore(syscall.SIGHUP, syscall.SIGPIPE) }

// checkOptions sees whether serve would take these options.
func checkOptions(o install.Options) (address string, open bool, err error) {
	was := kept
	defer func() { kept = was }()
	kept = o
	_, c, s := serveFlags("install")
	if err := s.check(c); err != nil {
		return "", false, err
	}
	here := strings.HasPrefix(s.listen, "127.") || strings.HasPrefix(s.listen, "localhost:") || strings.HasPrefix(s.listen, "[::1]:")
	if !here && !s.encrypts() && !s.insecure {
		return "", false, fmt.Errorf("other computers could reach %s without encryption. Use --domain or --office", s.listen)
	}
	return cmp.Or(c.PublicURL, "http://"+strings.Replace(s.listen, "127.0.0.1", "localhost", 1)), !here, nil
}

// manage is about the server that is installed on this computer.
func manage(ctx context.Context, out io.Writer, what string, args []string) error {
	f, _, _ := serveFlags(what)
	if what != "install" {
		f = flag.NewFlagSet(what, flag.ContinueOnError)
	}
	yes := f.Bool("yes", false, "do not ask; the answer to every question is yes")
	window := f.Bool("window", false, "wait at the end, so that the window can be read before it closes")
	var hand []string // options for the version that is fetched
	var database string
	switch what {
	case "install":
		args, hand = withoutValue(f, args)
	case "update":
		f.Func("backups", "another folder for backups from now on, such as one with more room", func(at string) error {
			hand = append(hand, "--backups", at)
			return nil
		})
		f.BoolFunc("update-without-backup", "do not copy the database first. Only for when there is no room for that: there is then no way back to the version before", func(yes string) error {
			_, err := strconv.ParseBool(yes)
			hand = append(hand, "--update-without-backup="+yes)
			return err
		})
	case "go-back":
		f.StringVar(&database, "database", "", "a new, empty PostgreSQL database for the data from before the update, if the newer version has changed the present one")
	}
	if err := f.Parse(args); err != nil {
		return err
	}
	if f.NArg() != 0 {
		return fmt.Errorf("usage: obhijatra %s [options]", what)
	}
	i, err := installer(out, *yes)
	if err != nil {
		return err
	}
	toTheEnd()
	if *window {
		if (service.System{}).Admin(what) != nil {
			return service.Elevate("install --window")
		}
		defer func() {
			if err != nil {
				_, _ = fmt.Fprintln(out, "\n"+err.Error())
			}
			_, _ = fmt.Fprint(out, "\nPress Enter to close this window. ")
			_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
		}()
	}
	switch what {
	case "install":
		chosen, err2 := given(f, hand...)
		if err = err2; err == nil {
			err = i.Install(ctx, chosen)
		}
	case "update":
		err = i.Update(ctx, cmp.Or(os.Getenv("OBHIJATRA_RELEASES"), install.Releases), runtime.GOOS+"-"+runtime.GOARCH, append(hand, "--yes="+strconv.FormatBool(*yes))...)
	case "go-back":
		err = i.GoBack(ctx, database)
	case "uninstall":
		err = i.Uninstall(ctx)
	}
	return err
}

// withoutValue finds options such as "--behind-proxy=" and takes them out of what somebody typed. They are taken
// back, also those for which nothing would be no number or no yes or no.
func withoutValue(f *flag.FlagSet, args []string) (rest, back []string) {
	for _, a := range args {
		name, value, ok := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(a, "-"), "-"), "=")
		if ok && value == "" && strings.HasPrefix(a, "-") && f.Lookup(name) != nil && name != "yes" && name != "window" {
			back = append(back, name)
		} else {
			rest = append(rest, a)
		}
	}
	return rest, back
}

func optionName(flag string) string {
	return settings.Prefix + strings.ToUpper(strings.ReplaceAll(flag, "-", "_"))
}

// given turns the options that somebody typed into those that are kept, and those that they take back into empty ones.
func given(f *flag.FlagSet, back ...string) (install.Options, error) {
	o := install.Options{}
	for _, name := range back {
		o[optionName(name)] = ""
	}
	var err error
	f.Visit(func(x *flag.Flag) {
		name, value := optionName(x.Name), x.Value.String()
		switch x.Name {
		case "yes", "window":
			return
		case "data", "keys", "backups", "log", "tls-cert", "tls-key":
			if value != "" {
				full, err2 := filepath.Abs(value) // the service starts in another folder
				value, err = full, errors.Join(err, err2)
			}
		}
		if b, ok := x.Value.(interface{ IsBoolFlag() bool }); ok && b.IsBoolFlag() {
			value = map[string]string{"true": "1"}[value]
		}
		o[name] = value
	})
	return o, err
}

// startOrStop is the same on every system.
func startOrStop(ctx context.Context, out io.Writer, what string) error {
	if what == "start" {
		i, err := installer(out, true)
		if err != nil {
			return err
		}
		return i.Start(ctx)
	}
	y := service.System{}
	if err := y.Admin(what); err != nil {
		return err
	}
	if !y.Installed() {
		return errors.New("no server is installed on this computer")
	}
	if err := y.Stop(); err != nil {
		return err
	}
	_, err := fmt.Fprintln(out, "Stopped. It starts again with this computer, or with: "+service.Sudo+"obhijatra start")
	return err
}

// status says how the server is doing, and ends with an error if it is not well: also for programs that watch it.
func status(ctx context.Context, out io.Writer, args []string) error {
	f, c := siteFlags("status")
	answering := f.Bool("answering", false, "only look whether the server answers. For programs that start it again if it does not: with a full disk that would not help")
	if err := f.Parse(args); err != nil {
		return err
	}
	s, ago, err := running.Read(c.Data)
	if err != nil {
		return err
	}
	when := func(ms int64) string { return time.UnixMilli(ms).Format("2 January 2006, 15:04") }
	switch {
	case s.State == running.Failed:
		return fmt.Errorf("the server is not running. It ended with this: %s", s.Error)
	case s.State == running.Starting && ago < running.Silent:
		return errors.New("the server is starting. After an update that can take some minutes")
	case s.State != running.Ready:
		return fmt.Errorf("the server that keeps its data in %s is not running", c.Where())
	}
	if err := answers(ctx, s); err != nil {
		if s.Trouble != "" {
			return fmt.Errorf("the server runs, but it has no certificate for its domain yet, so nobody can open the website. The domain has to lead to this computer, "+
				"and the ports 80 and 443 have to be open from the internet. What went wrong last: %s", s.Trouble)
		}
		return fmt.Errorf("the server says that it runs, but it does not answer: %w", err)
	}
	if *answering {
		return nil
	}
	text := fmt.Sprintf("Obhijatra %s has been running since %s.\n\n  Address:      %s\n  Data:         %s\n", s.Version, when(s.Started), cmp.Or(s.Address, s.Listens), c.Where())
	if free, err := disk.Free(c.Data); err == nil {
		text += fmt.Sprintf("  Free space:   %s\n", backup.Bytes(free))
	}
	text += "  Last backup:  " + lastBackup(c.BackupFolder(), when) + "\n"
	if s.Office != nil {
		text += fmt.Sprintf("  Certificate:  %s\n  On Windows:   %s\n", s.Office.Fingerprint, s.Office.Thumbprint)
		if s.Office.Page != "" {
			text += "  Explained at: " + s.Office.Page + "\n"
		}
	}
	if _, err := io.WriteString(out, text); err != nil {
		return err
	}
	if s.Office != nil && elsewhere(office.Names{s.Office.At}) {
		s.Worries = append(s.Worries, fmt.Sprintf("this computer does not have the address %s now, so nobody can open the website there. "+
			"Give the computer this address again in the router, or tell the server the right one with --office", s.Office.At))
	}
	if len(s.Worries) > 0 {
		return fmt.Errorf("the server runs, but something needs you:\n- %s", strings.Join(s.Worries, "\n- "))
	}
	return nil
}

func lastBackup(folder string, when func(int64) string) string {
	files, err := os.ReadDir(folder)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err.Error()
	}
	var at int64
	for _, f := range files {
		if b, err := backup.Open(filepath.Join(folder, f.Name())); err == nil {
			if b.Info.Files {
				at = max(at, b.Info.MadeAt)
			}
			_ = b.Close()
		}
	}
	if at == 0 {
		return "none in " + folder
	}
	return when(at) + ", in " + folder
}

// answers asks the server on this computer whether it is there.
func answers(ctx context.Context, s running.State) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.Listens+"/healthz", nil) // [::] leads here too
	if err != nil {
		return err
	}
	if s.Proxied {
		req.Header.Set("X-Forwarded-Proto", "https")
	}
	var name string // the server chooses its certificate by it
	if u, err := url.Parse(s.Address); err == nil && net.ParseIP(u.Hostname()) == nil {
		name = u.Hostname()
	}
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{
		ServerName: name,
		// This connection stays on this computer and carries nothing, so it does not matter whom it reaches.
		InsecureSkipVerify: true, //nolint:gosec // see above
	}}}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return errors.New(res.Status)
	}
	return nil
}

// inspect is for another version of this program; see package install.
func inspect(ctx context.Context, out io.Writer, args []string) error {
	f, c := siteFlags("inspect")
	since := f.String("since", "0", "count the records that arrived since then, in milliseconds since 1970")
	if err := f.Parse(args); err != nil {
		return err
	}
	at, err := strconv.ParseInt(*since, 10, 64)
	if err != nil {
		return err
	}
	if err := asOwner(c); err != nil {
		return err
	}
	var i install.Inspection
	if i.Fits, i.Empty, i.Records, err = site.Inspect(ctx, *c, at); err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(i)
}

// register writes the service as this version knows it. It is for another version too.
func register() error {
	i, err := installer(io.Discard, true)
	if err != nil {
		return err
	}
	return i.Register()
}
