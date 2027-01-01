// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Command obhijatra is the Obhijatra server.
package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/backup"
	"github.com/obhijatra/obhijatra/server/internal/licences"
	"github.com/obhijatra/obhijatra/server/internal/people"
	"github.com/obhijatra/obhijatra/server/internal/service"
	"github.com/obhijatra/obhijatra/server/internal/settings"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/webui"
)

const usage = `Obhijatra server

Usage: obhijatra <command> [options]

A server for everybody:
  install             put the server on this computer, so that it starts by itself; or change its options, or
                      bring it up to date with this program
  update              get the newest version and install it
  go-back             return to the version before
  status              show how the server is doing
  start, stop         start or stop the installed server
  uninstall           take the program away and leave the data

Commands:
  serve               run the server here and now
  setup-code          show a new code for setting up the first owner
  add-person          add somebody with a role for the whole server, or give such a role to somebody who is there
  reset-link          make a link with which someone chooses a new password
  backup              copy everything into one encrypted file, also while the server runs
  restore             put such a copy back, or test it
  after-restore       put devices and people right after the data was put back in another way
  change-signing-key  give the server a new key to sign messages for phones and browsers with
  version             show the version
  licences            show the terms of the libraries by others that are in this program

Run "obhijatra <command> -h" for the options of a command.
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	args := os.Args[1:]
	started, err := service.Run(func(ctx context.Context) error { return run(ctx, os.Stdout, args) })
	if !started && err == nil {
		if len(args) == 0 && service.OwnWindow() {
			args = []string{"install", "--window"} // somebody has clicked on the program
		}
		err = run(ctx, os.Stdout, args)
	}
	if err != nil && !errors.Is(err, flag.ErrHelp) {
		service.System{}.Ended(started, err)
		fmt.Fprintln(os.Stderr, "obhijatra:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, out io.Writer, args []string) error {
	if len(args) == 0 {
		_, err := fmt.Fprint(out, usage)
		return err
	}
	switch args[0] {
	case "version", "--version", "-v":
		_, err := fmt.Fprintln(out, "obhijatra", site.Version)
		return err
	case "licences":
		return showLicences(out)
	case "help", "--help", "-h":
		_, err := fmt.Fprint(out, usage)
		return err
	case "install", "update", "go-back", "uninstall":
		return manage(ctx, out, args[0], args[1:])
	case "start", "stop":
		return startOrStop(ctx, out, args[0], args[1:])
	}
	var err error
	if kept, err = settings.Read(settings.Path()); errors.Is(err, settings.ErrDenied) {
		return fmt.Errorf("%w. %w", err, service.System{}.Admin(args[0]))
	} else if err != nil {
		return err
	}
	switch args[0] {
	case "serve":
		return serve(ctx, args[1:])
	case "setup-code":
		return setupCode(ctx, out, args[1:])
	case "add-person":
		return addPerson(ctx, out, args[1:])
	case "reset-link":
		return resetLink(ctx, out, args[1:])
	case "backup":
		return makeBackup(ctx, out, args[1:])
	case "restore":
		return restore(ctx, out, args[1:])
	case "after-restore":
		return afterRestore(ctx, out, args[1:])
	case "change-signing-key":
		return changeSigningKey(ctx, out, args[1:])
	case "status":
		return status(ctx, out, args[1:])
	case "inspect":
		return inspect(ctx, out, args[1:])
	case "register":
		return register()
	}
	return fmt.Errorf("unknown command %q; run obhijatra help", args[0])
}

// showLicences prints the texts that have to go wherever the program goes: also to somebody who never opens the
// website.
func showLicences(out io.Writer) error {
	parts := []string{licences.Text}
	for _, name := range []string{"collect/licences.txt", "tools/*/licences.txt"} {
		texts, err := webui.Texts(name)
		if err != nil {
			return err
		}
		parts = append(parts, texts...)
	}
	_, err := io.WriteString(out, strings.Join(parts, "\n\n"))
	return err
}

// kept are the options of the server that is installed on this computer; run reads them.
var kept map[string]string

// env returns an option from the environment, or else the one that is kept for this computer.
func env(name, fallback string) string {
	v, set := os.LookupEnv(name)
	if !set {
		v = kept[name]
	}
	return cmp.Or(v, fallback)
}

// asOwner goes on as the user that the data belongs to, if an administrator typed the command.
func asOwner(c *site.Config) error {
	o, err := ownerOf(c)
	if err != nil {
		return err
	}
	return o.goOn(*c)
}

// openData opens the data as the user that it belongs to. With there it must be there already.
func openData(ctx context.Context, c *site.Config, there bool) (*site.Site, error) {
	if err := asOwner(c); err != nil {
		return nil, err
	}
	if there {
		if err := c.InUse(); err != nil {
			return nil, err
		}
	}
	return site.Open(ctx, *c)
}

// usualKeyFile is where the key file is if nobody names a place.
func usualKeyFile() string {
	conf, err := os.UserConfigDir()
	if err != nil {
		conf = "."
	}
	return filepath.Join(conf, "obhijatra", "keys.json")
}

// siteFlags are the options every command that opens the data needs.
func siteFlags(name string) (*flag.FlagSet, *site.Config) {
	f := flag.NewFlagSet(name, flag.ContinueOnError)
	c := &site.Config{}
	f.StringVar(&c.Data, "data", env("OBHIJATRA_DATA", "obhijatra-data"), "folder for the database and files (OBHIJATRA_DATA)")
	f.StringVar(&c.KeyFile, "keys", env("OBHIJATRA_KEYS", usualKeyFile()), "key file; keep it apart from the data (OBHIJATRA_KEYS)")
	f.StringVar(&c.Backups, "backups", env("OBHIJATRA_BACKUPS", ""), "folder for backups, best on another disk; empty for the folder obhijatra-backups next to the data (OBHIJATRA_BACKUPS)")
	f.StringVar(&c.DatabaseURL, "database", env("OBHIJATRA_DATABASE", ""), "postgres:// address; empty for the built-in database (OBHIJATRA_DATABASE)")
	most, err := strconv.Atoi(env("OBHIJATRA_DATABASE_CONNECTIONS", "0"))
	if err != nil {
		most = -1 // no number, which opening the database refuses with a message
	}
	f.IntVar(&c.DatabaseConnections, "database-connections", most, "most connections to a postgres:// address, 3 or more; 0 chooses by the number of processors, 18 at most (OBHIJATRA_DATABASE_CONNECTIONS)")
	keep := (*megabytes)(&c.KeepFree)
	if keep.Set(env("OBHIJATRA_KEEP_FREE", "2000")) != nil {
		c.KeepFree = -1 // refused with a message, as above
	}
	f.Var(keep, "keep-free", "megabytes of the disk with the data that stay free for the database; when less is left, records, files, uploads and imports have to wait. 0 turns this off (OBHIJATRA_KEEP_FREE)")
	f.StringVar(&c.PublicURL, "url", env("OBHIJATRA_URL", ""), "address people use, for example https://survey.example.org (OBHIJATRA_URL)")
	c.BeforeUpdate = backup.Updating
	return f, c
}

// megabytes is an option in megabytes that is kept in bytes.
type megabytes int64

func (m *megabytes) String() string { return strconv.FormatInt(int64(*m)/1_000_000, 10) }

// Set reads the option.
func (m *megabytes) Set(text string) error {
	n, err := strconv.ParseInt(text, 10, 64)
	if err != nil || n < 0 || n > math.MaxInt64/1_000_000 {
		return errors.New("not a number of megabytes")
	}
	*m = megabytes(n * 1_000_000)
	return nil
}

// checkURL refuses an address that devices or links could not use, such as one with a path. plain
// allows http, which only makes sense where someone has accepted that risk.
func checkURL(address string, plain bool) error {
	secure := address
	if host, ok := strings.CutPrefix(address, "http://"); ok && plain {
		secure = "https://" + host
	}
	if address != "" && !site.ValidAddress(secure) {
		return fmt.Errorf("-url (OBHIJATRA_URL) %q is not a server's address; it looks like https://survey.example.org, with nothing after the name except perhaps a port", address)
	}
	return nil
}

func setupCode(ctx context.Context, out io.Writer, args []string) error {
	f, c := siteFlags("setup-code")
	if err := f.Parse(args); err != nil {
		return err
	}
	s, err := openData(ctx, c, false)
	if err != nil {
		return err
	}
	defer s.Close()
	p := people.Service{Site: s}
	if need, err := p.SetupNeeded(ctx); err != nil {
		return err
	} else if !need {
		return errors.New("this server is already set up; an owner who cannot sign in can use: obhijatra reset-link <e-mail>")
	}
	code, err := p.SetupCode(ctx)
	if err != nil {
		return err
	}
	s.Log.Info("this code sets up the server that keeps its data here", "data", c.Where())
	_, err = fmt.Fprintln(out, code[:5]+"-"+code[5:])
	return err
}

var errSwitchedOff = errors.New("this person is switched off; someone who manages people must switch them on first")

// resetLink is the way back in for someone who is locked out or forgot their password, also when
// nobody else can help them. Whoever can run it on this machine controls the server anyway.
func resetLink(ctx context.Context, out io.Writer, args []string) error {
	f, c := siteFlags("reset-link")
	drop := f.Bool("without-second-step", false, "also switch off this person's authenticator app, when the phone and the recovery codes are lost")
	if err := f.Parse(args); err != nil {
		return err
	}
	if f.NArg() != 1 {
		return errors.New("usage: obhijatra reset-link [options] <e-mail>")
	}
	if err := checkURL(c.PublicURL, true); err != nil {
		return err
	}
	s, err := openData(ctx, c, true)
	if err != nil {
		return err
	}
	defer s.Close()
	token, until, asks, err := people.Service{Site: s}.ResetLink(ctx, f.Arg(0), *drop)
	switch {
	case errors.Is(err, store.ErrNotFound), errors.Is(err, people.ErrEmail):
		return fmt.Errorf("nobody has the address %s in %s; if that is not this server's data, use the same --data, --keys and --database as for serve", f.Arg(0), c.Where())
	case errors.Is(err, people.ErrDisabled):
		return errSwitchedOff
	case err != nil:
		return err
	}
	text := welcome(s, token, until)
	switch {
	case *drop:
		text += "This person no longer needs their authenticator app to sign in. They can add it again afterwards.\n"
	case asks:
		text += "This person will still be asked for a code from their authenticator app, or a recovery code. If both are lost, run this again with --without-second-step.\n"
	}
	_, err = io.WriteString(out, text)
	return err
}

// welcome says where a link for a password leads, and until when.
func welcome(s *site.Site, token string, until int64) string {
	address, hint := s.Address(), ""
	if address == "" {
		address = "http://localhost:8080"
		hint = "If the server has another address, put that in place of " + address + "\n"
	}
	return fmt.Sprintf("%s/welcome#%s\nThe link works once, until %s.\n%s", address, token, time.UnixMilli(until).Format("2 January 2006, 15:04"), hint)
}

// addPerson is for a server without anybody who can do this on the website, and for people who set up
// servers with a script. Roles in a project are given on the website.
func addPerson(ctx context.Context, out io.Writer, args []string) error {
	f, c := siteFlags("add-person")
	var roles []string
	for _, r := range authz.Builtin {
		if r.Scope == "site" {
			roles = append(roles, r.ID)
		}
	}
	name := f.String("name", "", "name of the person, if nobody has the e-mail address yet")
	role := f.String("role", "", "what the person may do on the whole server: "+strings.Join(roles, ", "))
	if err := f.Parse(args); err != nil {
		return err
	}
	if f.NArg() != 1 || *role == "" {
		return errors.New(`usage: obhijatra add-person --name "Rina Das" --role owner [options] <e-mail>`)
	}
	if !slices.Contains(roles, *role) {
		return fmt.Errorf("there is no role %q for the whole server; the roles are: %s", *role, strings.Join(roles, ", "))
	}
	if err := checkURL(c.PublicURL, true); err != nil {
		return err
	}
	s, err := openData(ctx, c, true)
	if err != nil {
		return err
	}
	defer s.Close()
	p := people.Service{Site: s}
	if need, err := p.SetupNeeded(ctx); err != nil {
		return err
	} else if need {
		return errors.New("this server is not set up yet: open its website and use the code that obhijatra setup-code shows")
	}
	a, token, until, err := p.AddHere(ctx, *name, f.Arg(0), *role)
	switch {
	case errors.Is(err, people.ErrEmail):
		return fmt.Errorf("%s is not an e-mail address", f.Arg(0))
	case errors.Is(err, people.ErrName):
		return fmt.Errorf("nobody has the address %s yet; to add a person, give their name too, with --name", f.Arg(0))
	case errors.Is(err, people.ErrRoleGiven):
		return fmt.Errorf("the person with the address %s has this role already; for a new password use: obhijatra reset-link %[1]s", f.Arg(0))
	case errors.Is(err, people.ErrDisabled):
		return errSwitchedOff
	case err != nil:
		return err
	}
	text := fmt.Sprintf("%s has the role %s. With this link they choose a password:\n%s", a.Name, *role, welcome(s, token, until))
	if a.PasswordHash != "" {
		text += "Until they use it, the password that they have goes on working.\n"
	}
	_, err = io.WriteString(out, text)
	return err
}

// changeSigningKey can run beside serve, which uses the new key from the next request on.
func changeSigningKey(ctx context.Context, out io.Writer, args []string) error {
	f, c := siteFlags("change-signing-key")
	stolen := f.Bool("stolen", false, "someone else may have the present key: stop using it at once. Every phone and browser must then be connected again with a new code")
	if err := f.Parse(args); err != nil {
		return err
	}
	if f.NArg() != 0 {
		return errors.New("usage: obhijatra change-signing-key [options]")
	}
	s, err := openData(ctx, c, true)
	if err != nil {
		return err
	}
	defer s.Close()
	change, err := s.ChangeSigningKey(ctx, *stolen)
	if errors.Is(err, site.ErrManyKeys) {
		return fmt.Errorf("%w, because they were not heard from since. Wait until some of them have connected. If the present key may be in other hands, use --stolen", err)
	}
	if err != nil {
		return err
	}
	text := fmt.Sprintf("The server %s has a new key. Its fingerprint begins with %s.\n", c.Where(), change.New[:12])
	if *stolen {
		text += fmt.Sprintf("The old key counts for nothing any more. Phones and browsers that are connected (%d) do not accept this server until they are connected again with a new code. "+
			"Make a code for each person on the website. What they have finished stays on the device, and is sent after that.\n", change.Devices)
	} else {
		text += fmt.Sprintf("Phones and browsers that are connected (%d) learn of it by themselves the next times they send or fetch something, also after a long time. Nobody has to do anything on them.\n", change.Devices)
	}
	if len(change.Codes) > 0 {
		text += "Codes for connecting a device that were not used yet do not work any more. Make new ones for: " + strings.Join(change.Codes, ", ") + ".\n"
	}
	text += "Make a backup now. An older one has only the old key: if you ever had to go back to it, devices that know the new key would have to be connected again.\n"
	_, err = io.WriteString(out, text)
	return err
}
