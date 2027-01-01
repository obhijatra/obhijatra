// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Package install puts the server on a computer, brings it up to date and takes it back to the version before. It
// works from outside: the server runs as a service of the system, and this program stops it, changes it, starts
// it again and sees whether it answers.
//
// Two versions of the program work together here. The newer one replaces the older, and asks it to put the
// database back if that has to be. So every version keeps these commands as they are: version, inspect,
// register, backup, and restore with --replace. And "restore --undo" of a newer one understands the note that an
// older one left.
package install

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/backup"
	"github.com/obhijatra/obhijatra/server/internal/blob"
	"github.com/obhijatra/obhijatra/server/internal/changes"
	"github.com/obhijatra/obhijatra/server/internal/disk"
	"github.com/obhijatra/obhijatra/server/internal/running"
	"github.com/obhijatra/obhijatra/server/internal/service"
	"github.com/obhijatra/obhijatra/server/internal/settings"
	"github.com/obhijatra/obhijatra/server/internal/site"
)

// Options is what the server is told, by the names in the environment.
type Options map[string]string

// Names of options that this package needs itself.
const (
	optData     = settings.Prefix + "DATA"
	optKeys     = settings.Prefix + "KEYS"
	optBackups  = settings.Prefix + "BACKUPS"
	optLog      = settings.Prefix + "LOG"
	optDatabase = settings.Prefix + "DATABASE"
	optDomain   = settings.Prefix + "DOMAIN"
	optOffice   = settings.Prefix + "OFFICE"
	// OptNoBackup counts for one start only.
	OptNoBackup = settings.Prefix + "UPDATE_WITHOUT_BACKUP"
)

// ways are the options with which connections are encrypted. The first of each chooses the way, and the others only
// mean something together with it.
var ways = [][]string{
	{optDomain},
	{optOffice, settings.Prefix + "OFFICE_PAGE"},
	{settings.Prefix + "TLS_CERT", settings.Prefix + "TLS_KEY"},
	{settings.Prefix + "BEHIND_PROXY", settings.Prefix + "PROXY_ADDRESS"},
}

// Machine is what a computer can do; service.System is the real one.
type Machine interface {
	// Admin returns an error, with the command to type, if this is no administrator.
	Admin(command string) error
	Places() service.Places
	Installed() bool
	Register(service.Plan) error
	Start() error
	Stop() error
	Remove() error
	// Replace copies a program into the place of another in one step.
	Replace(program, with string) error
	// Move does the same with one that is then gone from where it was. It needs no room on the disk.
	Move(program, from string) error
}

// Installer does the work.
type Installer struct {
	Machine Machine
	Out     io.Writer
	// In is where a person answers questions, or nil if there is nobody.
	In *bufio.Reader
	// Yes answers every question that has a usual answer.
	Yes bool
	// Self is the program that runs now, and Version its version.
	Self, Version string
	// Program runs a program and returns what it says. What it says to the person goes to Out as well if told.
	Program func(ctx context.Context, tell io.Writer, program string, args ...string) (string, error)
	// Hand lets another program go on in this one's place, with the same person in front of it.
	Hand func(ctx context.Context, program string, args ...string) error
	// Check says what is wrong with the options, and otherwise where the server will be and whether other
	// computers can reach it.
	Check func(Options) (address string, open bool, err error)
	// Answers asks the server that has written this whether it is there.
	Answers func(context.Context, running.State) error
	// Used says whether a server has this data folder now, even if it does not answer.
	Used func(data string) bool
	// Patience is how long a service may take before the server in it says something.
	Patience time.Duration
}

func (i *Installer) say(format string, args ...any) { _, _ = fmt.Fprintf(i.Out, format+"\n", args...) }

// plan makes sense of the options.
func (i *Installer) plan(o Options) (service.Plan, string, error) {
	p := service.Plan{Places: i.Machine.Places()}
	for name, at := range map[string]*string{optData: &p.Data, optKeys: &p.Keys, optBackups: &p.Backups, optLog: &p.Log} {
		if o[name] == "" {
			o[name] = *at
		}
		if *at = o[name]; *at != "" && !filepath.IsAbs(*at) {
			return p, "", fmt.Errorf("%s: %s is not the full path of a folder", name, *at)
		}
	}
	address, open, err := i.Check(o)
	if err != nil {
		return p, "", err
	}
	p.Open = open
	for _, name := range ways[2] {
		if o[name] != "" {
			p.Reads = append(p.Reads, o[name])
		}
	}
	p.Settings, err = settings.Text(o)
	return p, address, err
}

// Install puts this program and these options in place, whatever was there before.
func (i *Installer) Install(ctx context.Context, chosen Options) error {
	if err := i.Machine.Admin("install"); err != nil {
		return err
	}
	places, there := i.Machine.Places(), i.Machine.Installed()
	was, err := settings.Read(places.Settings)
	if err != nil {
		return err
	}
	var old string
	older := false
	if there {
		if old, err = i.versionOf(ctx, places.Program); err != nil {
			i.say("The program that is installed does not work: %v", err)
		}
		if err := i.settle(ctx, places, cmp.Or(old, i.Version)); err != nil && !errors.Is(err, errUseless) {
			return err
		}
		if older = changes.Compare(i.Version, old) < 0; older {
			if err := i.refuse(ctx, cmp.Or(was[optData], places.Data), old); err != nil {
				return err
			}
		}
	}
	if was == nil && len(chosen) == 0 {
		if chosen, err = i.ask(ctx); err != nil {
			return err
		}
	}
	next := i.merge(was, chosen)
	plan, address, err := i.plan(next)
	if err != nil {
		return err
	}
	if err := i.unended(ctx, plan, next); err != nil {
		return err
	}
	if there && was != nil {
		if err := i.moved(ctx, was, next); err != nil {
			return err
		}
	}
	if older || there && old == "" {
		if fits, err := i.usable(ctx, next, plan); err != nil && (older || !fits) {
			return err
		}
	}
	if older {
		i.say("Version %s is installed and does not answer. This is version %s, which is older and can use the data.", old, i.Version)
		if ok, err := i.agree(ctx, "Put it in the place of the newer one?"); err != nil || !ok {
			return cmp.Or(err, errors.New("nothing was changed"))
		}
	}
	updating := old != "" && old != i.Version && !older // of an older version there is no way back to a newer one
	if updating {
		if err := i.announce(ctx, old, next); err != nil {
			return err
		}
	}
	return i.carryOut(ctx, step{plan: plan, address: address, was: was, there: there, old: old, updating: updating})
}

// refuse returns an error if an older version than the one that is installed may not take its place.
func (i *Installer) refuse(ctx context.Context, data, old string) error {
	is := fmt.Sprintf("this is version %s, and the newer version %s is installed", i.Version, old)
	before, err := i.versionOf(ctx, i.Machine.Places().Previous)
	switch {
	case err == nil && before == i.Version:
		return fmt.Errorf("%s. To go back to the version before, use: %sobhijatra go-back", is, service.Sudo)
	case i.Used(data) || i.answers(ctx, data):
		if err == nil {
			is += fmt.Sprintf(" and runs. This brings back the one before, %s: %sobhijatra go-back", before, service.Sudo)
		} else {
			is += " and runs"
		}
		return fmt.Errorf("%s\nIf you want this older one all the same, first stop the server: %sobhijatra stop", is, service.Sudo)
	}
	return nil
}

// usable returns false and an error that says what to do if a newer version has changed the database. With true an
// error only means that nobody knows.
func (i *Installer) usable(ctx context.Context, o Options, p service.Plan) (bool, error) {
	is, err := i.look(ctx, i.Self, o)
	if err != nil || is.Fits {
		return true, err
	}
	text := fmt.Sprintf("a newer version of Obhijatra has changed the database, and this one (%s) cannot use it like that. Nothing was changed. Download the newest version, and run it with the word install", i.Version)
	backups, err := updates(p.Backups)
	if err != nil {
		return false, err
	}
	from, at, err := newest(backups, i.Version)
	if err != nil || from == "" {
		return false, errors.Join(errors.New(text), err)
	}
	database, same := "", ""
	if o[optDatabase] != "" {
		database, same = "--database <address of a new, empty database> ", " with the same --database"
	}
	this := Command(i.Self) // the one that is installed may be gone, and it has changed the database
	return false, fmt.Errorf("%s.\nIf you need this older version all the same, the database can go back to how it was on %s. What came after that is moved aside:\n\n  %s stop\n  %s restore --replace %s%s\n\nThen run this again%s",
		text, at.Format("2 January 2006 at 15:04"), this, this, database, quoted(from), same)
}

// Command is what somebody types to run the program that stands in this place.
func Command(program string) string { return typed(program, filepath.Separator == '\\') }

func typed(program string, windows bool) string {
	name := quoted(program)
	if windows && name != program {
		// PowerShell, which Windows opens as its terminal, takes a line that begins with a quotation mark for a text.
		return "& " + name
	}
	return service.Sudo + name
}

// quoted writes a path as somebody has to type it.
func quoted(path string) string {
	if strings.ContainsAny(path, " ()&") {
		return `"` + path + `"`
	}
	return path
}

// merge adds the options that somebody chose to those that were there. Whoever chooses another way to encrypt does
// not have to know how to take the old one back.
func (i *Installer) merge(was, chosen Options) Options {
	next := Options{}
	maps.Copy(next, was)
	delete(next, OptNoBackup) // it was meant for one update, and the power went before that could be written down
	if slices.ContainsFunc(ways, func(w []string) bool { return chosen[w[0]] != "" }) {
		for _, w := range ways {
			if chosen[w[0]] != "" || next[w[0]] == "" {
				continue
			}
			i.say("No longer used: %s=%s", w[0], next[w[0]])
			for _, name := range w {
				delete(next, name)
			}
		}
	}
	maps.Copy(next, chosen)
	return next
}

// moved returns an error if the options name another place for the data, and nothing is there. The server would
// start as if it were new, and everything would seem to be gone.
func (i *Installer) moved(ctx context.Context, was, next Options) error {
	if was[optData] == next[optData] && was[optDatabase] == next[optDatabase] {
		return nil
	}
	empty := func(o Options) (bool, error) {
		is, err := i.look(ctx, i.Self, o)
		return is.Empty, err
	}
	if nothing, err := empty(was); err == nil && nothing {
		return nil
	}
	how := fmt.Sprintf("copy the folder %s with everything in it to %s, so that its owner stays the same", was[optData], next[optData])
	refuse := func(why string) error {
		return fmt.Errorf("%s First stop it (%sobhijatra stop) and %s. Then run this again. If you want to begin with an empty server, uninstall this one first", why, service.Sudo, how)
	}
	nothing, err := empty(next)
	switch {
	case err != nil:
		return err
	case nothing && was[optDatabase] != next[optDatabase]:
		how = "put a backup into it: " + service.Sudo + "obhijatra restore --replace --database <address> <backup file>"
		fallthrough
	case nothing:
		return refuse("there is no data in the new place yet, so the server would start empty, and everything would seem to be gone.")
	case was[optData] != next[optData] && hasFiles(was[optData]) && !hasFiles(next[optData]):
		// A PostgreSQL database is there without them.
		return refuse("the photos and other files are not in the new folder yet, so they would all seem to be gone.")
	}
	return nil
}

// hasFiles looks for stored files. The folders for them are there from the first start on.
func hasFiles(data string) (found bool) {
	folder := filepath.Join(data, site.FilesFolder)
	arriving := blob.Look(folder, nil).Incoming()
	_ = filepath.WalkDir(folder, func(path string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return nil // the others count all the same
		case path == arriving:
			return filepath.SkipDir
		case d.Type().IsRegular():
			found = true
			return filepath.SkipAll
		}
		return nil
	})
	return found
}

// errUseless means that a program was put aside that does not work.
var errUseless = errors.New("what an earlier update left behind cannot be used")

// settle finishes what a power cut in the middle of an update left behind.
func (i *Installer) settle(ctx context.Context, p service.Places, now string) error {
	from := p.Waiting()
	if !there(from) {
		return nil
	}
	switch v, err := i.versionOf(ctx, from); {
	case err != nil:
		i.say("What an earlier update left behind cannot be used: %v", err)
		return errUseless
	case v == now:
		return os.Remove(from)
	}
	return i.Machine.Move(p.Previous, from)
}

// half is a restore that has not ended.
type half struct {
	// Step is how far it is, or "" if there is none.
	Step string `json:"step"`
	// ByInstaller says that a step of this package began it.
	ByInstaller bool   `json:"by_installer"`
	Version     string `json:"version"`
	// Database is the PostgreSQL database into which it goes.
	Database string `json:"database"`
}

func begun(data string) (h half, err error) {
	h.Step, err = (site.Config{Data: data}).Restore(&h)
	return h, err
}

// unended returns an error if a person was putting a backup back, and that has not ended. To undo it here would take
// away what they have just put back. next are the options with which "install" is running, or nil if this is another
// command.
func (i *Installer) unended(ctx context.Context, p service.Plan, next Options) error {
	h, err := begun(p.Data)
	if h.Step == "" || h.ByInstaller {
		return err
	}
	into := h.Database
	kept, err := settings.Read(p.Places.Settings)
	if err != nil {
		return err
	}
	command := service.Sudo + "obhijatra"
	// A version that is older than the one that has put the backup back may not know its tables.
	can := func(version string) bool { return h.Version == "" || changes.Compare(version, h.Version) >= 0 }
	v, err := i.versionOf(ctx, p.Program)
	if err != nil || can(i.Version) && (!can(v) || changes.Compare(v, i.Version) > 0) {
		command = Command(i.Self) // the one that is installed is gone, or cannot do it, or would change the database for itself
	}
	// Without an option these commands work on what the installed server uses. The backup may go to another place.
	where, database, after := "", "", ""
	for option, at := range map[string]string{optData: p.Data, optKeys: p.Keys} {
		if kept[option] != at {
			where = " --data " + quoted(p.Data) + " --keys " + quoted(p.Keys)
		}
	}
	uses := func(o Options) string {
		if o[optDatabase] == "" {
			return ""
		}
		return site.Config{DatabaseURL: o[optDatabase]}.Where()
	}
	switch {
	case into == uses(kept):
	case into == "":
		database = " --database="
	default:
		database = " --database <address of the database " + into + ">"
		after = ", without the name of that other database: it stays half done. To put the backup back later, make one more new, empty database"
	}
	again := "Then run this again"
	switch {
	case next == nil && database != "":
		again = fmt.Sprintf("Then this starts the server with it:\n\n  %s install%s", command, database)
	case next == nil || into == uses(next):
	case into == "":
		again += ", this time with --database="
	default:
		again += ", this time with --database <address of the database " + into + ">"
	}
	undo := fmt.Sprintf("If what was here before that should come back instead:\n\n  %s restore --undo%s\n\nThen run this again%s", command, where, after)
	if h.Step == site.RestoreAfter {
		if !can(i.Version) && (err != nil || !can(v)) {
			return fmt.Errorf("a backup was put back in %s with version %s, and only its last step is missing. This is version %s, which is older and may not be able to do it. Download version %s or a newer one, and run that with the word install: it says how to go on.\n\n%s", p.Data, h.Version, i.Version, h.Version, undo)
		}
		return fmt.Errorf("a backup was put back in %s, and only its last step is missing. This does it:\n\n  %s after-restore%s%s\n\n%s\n\n%s", p.Data, command, where, database, again, undo)
	}
	once := "with the same command as before"
	if into != "" {
		once = "into one more new, empty database"
	}
	switch {
	case next == nil:
		again = "At its end it says how to go on"
	case into != "":
		again = "Then run this again, this time with --database <address of that new database>"
	}
	return fmt.Errorf("a backup was being put back in %s, and that broke off. Put it back once more, %s. %s.\n\n%s", p.Data, once, again, undo)
}

// mend undoes a restore that a step of this package began and that broke off, and returns true if there was one. Before
// that no version can use the data.
func (i *Installer) mend(ctx context.Context, p service.Plan) (bool, error) {
	if h, err := begun(p.Data); h.Step == "" || err != nil {
		return false, err
	} else if !h.ByInstaller {
		return false, i.unended(ctx, p, nil)
	}
	if _, err := i.Program(ctx, nil, i.Self, "restore", "--undo", "--data", p.Data, "--keys", p.Keys); err != nil {
		return false, fmt.Errorf("a backup was being put back, and that broke off. It cannot be undone: %w", err)
	}
	i.say("A backup was being put back, and that broke off. What was here before that is in its place again.")
	return true, nil
}

// brokenOff returns an error if somebody has typed Ctrl-C. It is asked just before the first change.
func brokenOff(ctx context.Context) error {
	if ctx.Err() == nil {
		return nil
	}
	return errors.New("somebody broke it off, and nothing was changed")
}

// step is one change of an installed server.
type step struct {
	plan            service.Plan
	address         string
	was             Options
	there, updating bool
	other           bool   // another program was there, whatever its version
	old             string // its version, or "" if it does not even say that
}

func (i *Installer) carryOut(ctx context.Context, s step) (err error) {
	if err := brokenOff(ctx); err != nil {
		return err
	}
	p := s.plan
	backups, err := updates(p.Backups)
	if err != nil {
		return err
	}
	own := same(i.Self, p.Program)
	s.other = s.there && !own && there(p.Program) // somebody, or a virus scanner, may have taken it away
	if s.other {
		if err := i.Machine.Replace(p.Waiting(), p.Program); err != nil {
			return err
		}
	}
	defer func() {
		if err != nil {
			err = i.undo(ctx, s, backups, err)
		}
	}()
	if s.there {
		i.say("Stopping the server.")
		if err := i.Machine.Stop(); err != nil {
			return err
		}
		if _, err := i.mend(ctx, p); err != nil {
			return err
		}
	}
	if !own {
		if err := i.Machine.Replace(p.Program, i.Self); err != nil {
			return err
		}
	}
	if err := i.Machine.Register(p); err != nil {
		return err
	}
	noCopy := strings.Contains(p.Settings, OptNoBackup+"=")
	if s.updating && !noCopy {
		i.say("Starting version %s. It copies the database first, which can take some minutes.", i.Version)
	} else {
		i.say("Starting the server.")
	}
	state, err := i.start(ctx, p.Data, i.Version)
	if err != nil {
		return err
	}
	// The server runs. Nothing that goes wrong from here on is a reason to go back.
	if noCopy {
		p.Settings = without(p.Settings, OptNoBackup)
		if err := i.Machine.Register(p); err != nil {
			i.say("Take the line with %s out of the file %s, or no update will ever copy the database again. This could not be done: %v", OptNoBackup, p.Places.Settings, err)
		}
	}
	switch {
	case s.updating:
		if err := i.Machine.Move(p.Previous, p.Waiting()); err != nil {
			i.say("Version %s could not be kept, so there is no way back to it: %v", s.old, err)
		}
	case s.other:
		_ = os.Remove(p.Waiting()) // the same version, or none that works
	}
	i.report(ctx, s, state)
	return nil
}

// Register writes the service as this version knows it, with the options that are kept.
func (i *Installer) Register() error {
	if err := i.Machine.Admin("register"); err != nil {
		return err
	}
	o, err := settings.Read(i.Machine.Places().Settings)
	if err != nil {
		return err
	}
	if o == nil {
		return errors.New("no server is installed on this computer")
	}
	p, _, err := i.plan(o)
	if err != nil {
		return err
	}
	return i.Machine.Register(p)
}

func without(text, option string) string {
	var lines []string
	for line := range strings.Lines(text) {
		if !strings.HasPrefix(line, option+"=") {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "")
}

func there(name string) bool {
	_, err := os.Stat(name)
	return err == nil
}

func same(a, b string) bool {
	x, err1 := os.Stat(a)
	y, err2 := os.Stat(b)
	return err1 == nil && err2 == nil && os.SameFile(x, y)
}

// undo puts back what was there before a step that did not work, and returns the error for the person.
func (i *Installer) undo(ctx context.Context, s step, before []string, cause error) error {
	ctx = context.WithoutCancel(ctx) // half a way back would be worse than either
	if errors.Is(cause, context.Canceled) {
		cause = errors.New("somebody broke it off")
	}
	if !s.there || s.was == nil {
		_ = i.Machine.Stop()
		return fmt.Errorf("the server does not start: %w\nThe log says more: %s\nWhen that is put right, run obhijatra install again", cause, service.LogHint)
	}
	i.say("That did not work: %v\nPutting back what was there before.", cause)
	fail := func(err error) error {
		more := "The log says more: " + service.LogHint
		switch {
		case errors.Is(err, errOtherDatabase): // it says itself what to do
		case s.updating && there(s.plan.Waiting()):
			more += "\nThe version before is still here. This brings it back: " + service.Sudo + "obhijatra go-back"
		default:
			more += "\nWhen the reason is gone, this puts it right: " + service.Sudo + "obhijatra install"
			if there(s.plan.Previous) {
				// Nobody knows here whether an earlier update went well. If it did, going back would cost what came in since.
				more += "\nOnly if this version has never run on this computer, go back to the one before and its data: " + service.Sudo + "obhijatra go-back"
			} else {
				more += "\nOr download the version that worked here before, and run that with the word install. It says what to do if it cannot use the data"
			}
		}
		return fmt.Errorf("%w\nPutting back what was there before did not work either, and the server does not run now: %w\n%s", cause, err, more)
	}
	// What stopped the step can stop this too, such as a folder that is not there any more. Often the server starts
	// all the same.
	var wrong []error
	note := func(err error) {
		if err != nil {
			wrong = append(wrong, err)
		}
	}
	note(i.Machine.Stop())
	back, _, err := i.plan(i.merge(s.was, nil))
	if err != nil {
		return fail(err)
	}
	// go-back looks for the copy that was made just now in the folder of the options. So they name that folder until the
	// program from before is in its place: before that, this can fail, and the power can go.
	first := back
	if made, _ := copies(s, before); s.other && len(made) > 0 && back.Backups != s.plan.Backups {
		p, _, err := i.plan(i.merge(s.was, Options{optBackups: s.plan.Backups}))
		if err == nil && i.twice(func() error { return i.Machine.Register(p) }) == nil {
			first = p
		}
	}
	if first.Backups == back.Backups {
		note(i.Machine.Register(back))
	}
	restored := false
	switch {
	case s.other && s.old == "":
		note(os.Remove(back.Waiting())) // that one did not work before either
	case s.other:
		program := func() error {
			did, err := i.oldProgram(ctx, first, s, before)
			restored = restored || did // the second try may find it done by the first, even if that one ended with an error
			return err
		}
		if err := i.twice(program); err != nil {
			return fail(errors.Join(append(wrong, err)...))
		}
		if first.Backups != back.Backups {
			note(i.Machine.Register(back))
		}
		_, err := i.Program(ctx, nil, back.Program, "register")
		note(err)
	}
	if err := i.twice(func() error { _, err := i.start(ctx, back.Data, ""); return err }); err != nil {
		return fail(errors.Join(append(wrong, err)...))
	}
	switch {
	case len(wrong) > 0 && restored:
		return fmt.Errorf("%w\nThe server runs again. %s\nThis could not be put back as it was: %w", cause, signIn, errors.Join(wrong...))
	case len(wrong) > 0:
		return fmt.Errorf("%w\nThe server runs again, but this could not be put back as it was: %w", cause, errors.Join(wrong...))
	case restored:
		return fmt.Errorf("the version before runs as before, with its database. %s\nThe reason: %w", signIn, cause)
	}
	return fmt.Errorf("nothing was changed, and the server runs as before. The reason: %w", cause)
}

// signIn is what a database that was put back costs, even if nothing else is missing from it: see store.EndAccess.
const signIn = "Everyone has to sign in again. Links and device codes that were not used yet do not work any more, and neither do links to results of live sessions."

// twice tries again after a moment. It is for a way back, when something else has gone wrong already, and nobody is
// there who would type the command once more.
func (i *Installer) twice(do func() error) error {
	err := do()
	if err == nil {
		return nil
	}
	_ = i.Machine.Stop() // it may have started all the same
	time.Sleep(i.Patience / 60)
	if err = do(); err != nil {
		_ = i.Machine.Stop()
	}
	return err
}

// oldProgram puts the program from before in its place again after a step that failed, and returns true if it began to put
// the database from before back for that.
func (i *Installer) oldProgram(ctx context.Context, p service.Plan, s step, before []string) (bool, error) {
	old := p.Waiting()
	if !there(old) {
		return false, nil // it is in its place again
	}
	if v, err := i.versionOf(ctx, p.Program); err == nil && v != i.Version {
		return false, os.Remove(old) // the new one never took its place
	}
	made, err := copies(s, before)
	if err != nil {
		return false, err
	}
	restored, err := i.fit(ctx, p, old, s.old, "", made)
	if err != nil {
		return restored, err
	}
	return restored, i.Machine.Move(p.Program, old)
}

// copies returns the backups that a step has made.
func copies(s step, before []string) ([]string, error) {
	now, err := updates(s.plan.Backups)
	return slices.DeleteFunc(now, func(f string) bool { return slices.Contains(before, f) }), err
}

// fit makes the data fit a version from before, and returns true if it began to put a backup back for that. The newer
// version is still in its place then: if the power goes in between, the one in place can always use the data. A new
// PostgreSQL database takes them if database names it.
func (i *Installer) fit(ctx context.Context, p service.Plan, program, version, database string, backups []string) (bool, error) {
	if _, err := i.mend(ctx, p); err != nil {
		return false, err // an earlier try of this may have broken off
	}
	is, err := i.inspect(ctx, program, 0)
	if err != nil || is.Fits {
		return false, err
	}
	from, _, err := newest(backups, version)
	if err != nil {
		return false, err
	}
	if from == "" {
		return false, fmt.Errorf("the database was changed, and there is no backup from before that in %s", p.Backups)
	}
	args := []string{"restore", "--replace"}
	if strings.Contains(p.Settings, "\n"+optDatabase+"=") {
		if database == "" {
			return false, errOtherDatabase
		}
		args = append(args, "--database", database)
	}
	i.say("Putting back the database from before the update.")
	_, err = i.Program(ctx, i.Out, program, append(args, from)...)
	return true, err
}

var errOtherDatabase = errors.New("the newer version has changed the PostgreSQL database, and the version before cannot use it like that. The server may not empty a database that it did not make. " +
	"So make a new, empty one, and then type: " + service.Sudo + "obhijatra go-back --database <address of the new database>")

// updates returns the backups that were made before updates.
func updates(folder string) ([]string, error) {
	return filepath.Glob(filepath.Join(glob(folder), "obhijatra-*-before-update*.zip"))
}

// glob takes the special meaning from the characters in a path.
func glob(path string) string {
	if filepath.Separator == '\\' {
		return strings.ReplaceAll(path, "[", "[[]") // there is no way to escape on Windows
	}
	return strings.NewReplacer(`\`, `\\`, "*", `\*`, "?", `\?`, "[", `\[`).Replace(path)
}

// newest returns the last backup with the data of a version, or of any, and when it was made.
func newest(files []string, version string) (string, time.Time, error) {
	var out string
	var at int64
	for _, f := range files {
		b, err := backup.Open(f)
		if err != nil {
			continue // one that broke off
		}
		if err := b.Close(); err != nil {
			return "", time.Time{}, err
		}
		if (version == "" || b.Info.Version == version) && b.Info.MadeAt >= at {
			out, at = f, b.Info.MadeAt
		}
	}
	return out, time.UnixMilli(at), nil
}

// look is inspect for options that nobody has kept yet.
func (i *Installer) look(ctx context.Context, program string, o Options) (out site.Found, err error) {
	text, err := i.Program(ctx, nil, program, "inspect", "--data", o[optData], "--keys", o[optKeys], "--database", o[optDatabase])
	if err != nil {
		return out, err
	}
	return out, json.Unmarshal([]byte(text), &out)
}

func (i *Installer) inspect(ctx context.Context, program string, since int64) (out site.Found, err error) {
	text, err := i.Program(ctx, nil, program, "inspect", "--since", fmt.Sprint(since))
	if err != nil {
		return out, err
	}
	return out, json.Unmarshal([]byte(text), &out)
}

// Installed returns the version of the program that is installed, or "" if it is gone or does not work, and whether it
// can use the data that is there.
func (i *Installer) Installed(ctx context.Context, data, keys, database string) (version string, fits bool) {
	program := i.Machine.Places().Program
	version, err := i.versionOf(ctx, program)
	if err != nil {
		return "", false
	}
	is, err := i.look(ctx, program, Options{optData: data, optKeys: keys, optDatabase: database})
	return version, err == nil && is.Fits
}

func (i *Installer) versionOf(ctx context.Context, program string) (string, error) {
	text, err := i.Program(ctx, nil, program, "version")
	if err != nil && there(program) && ctx.Err() == nil {
		time.Sleep(i.Patience / 60) // a virus scanner may be reading it, and much hangs on this answer
		text, err = i.Program(ctx, nil, program, "version")
	}
	if err != nil {
		return "", err
	}
	v, ok := strings.CutPrefix(strings.TrimSpace(text), "obhijatra ")
	if !ok {
		return "", fmt.Errorf("%s does not say which version it is", program)
	}
	return v, nil
}

// start starts the service and waits until the server answers or gives up. Without a version any will do.
func (i *Installer) start(ctx context.Context, data, version string) (running.State, error) {
	began := time.Now()
	if err := i.Machine.Start(); err != nil {
		return running.State{}, err
	}
	return i.wait(ctx, data, version, began.UnixMilli())
}

// wait does that for a server that was started at some time or after it.
func (i *Installer) wait(ctx context.Context, data, version string, from int64) (running.State, error) {
	began := time.Now()
	told := began
	var first int64
	var last time.Time // when it said something
	for {
		s, ago, err := running.Read(data)
		switch {
		// On Windows it can be that nobody can read the file while the server writes it.
		case err != nil && time.Since(began) > i.Patience:
			return s, err
		case err != nil:
		// It has taken its note back. Windows may show none for a moment while the server writes a new one.
		case s.State == "" && first != 0:
			if time.Since(last) > time.Second {
				return s, errors.New("it was stopped while it was starting")
			}
		case s.Started < from || version != "" && s.Version != version:
			if why := lastWords(i.Machine.Places().Errors, time.UnixMilli(from)); why != "" {
				return s, errors.New(why)
			}
			if time.Since(began) > i.Patience {
				return s, fmt.Errorf("the service was started, but no server has said anything for %s%s", i.Patience, full(data))
			}
		case s.State == running.Ready:
			return s, nil
		case s.State == running.Failed:
			return s, errors.New(s.Error)
		// The system may have ended it, because memory is short for example, and starts it again and again.
		case ago > running.Silent, first != 0 && s.Started != first:
			return s, fmt.Errorf("the server has ended without a word%s", full(data))
		default:
			first, last = s.Started, time.Now()
		}
		if time.Since(told) > 30*time.Second {
			told = time.Now()
			i.say("Still at it, for %s now.", time.Since(began).Round(time.Second))
		}
		select {
		case <-ctx.Done():
			return s, ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// free is disk.Free; tests put their own in its place.
var free = disk.Free

// full says it if there is no room: then a server cannot even write down why it ends.
func full(data string) string {
	if left, err := free(data); err != nil || left > 1<<20 {
		return ""
	}
	return fmt.Sprintf(". The disk with %s is full", data)
}

// answers says whether a server runs with this data.
func (i *Installer) answers(ctx context.Context, data string) bool {
	s, _, err := running.Read(data)
	return err == nil && s.State == running.Ready && i.Answers(ctx, s) == nil
}

// Start starts the server that is installed, and waits until it answers.
func (i *Installer) Start(ctx context.Context) error {
	if err := i.Machine.Admin("start"); err != nil {
		return err
	}
	if !i.Machine.Installed() {
		return errors.New("no server is installed on this computer")
	}
	o, err := settings.Read(i.Machine.Places().Settings)
	if err != nil {
		return err
	}
	data := cmp.Or(o[optData], i.Machine.Places().Data)
	if i.answers(ctx, data) {
		i.say("The server is running already.")
		return nil
	}
	s, ago, err := running.Read(data)
	starting := err == nil && s.State == running.Starting && ago < running.Silent && i.Used(data)
	if starting {
		i.say("The server is starting already.")
		_, err = i.wait(ctx, data, "", s.Started)
	}
	if !starting || err != nil && ctx.Err() == nil {
		_, err = i.start(ctx, data, "")
	}
	switch {
	case err != nil && ctx.Err() != nil:
		return fmt.Errorf("the server goes on starting without this window. How is it doing? %sobhijatra status", service.Sudo)
	case err != nil:
		return fmt.Errorf("the server does not start: %w\nThe log says more: %s", err, service.LogHint)
	}
	i.say("The server is running. More about it: %sobhijatra status", service.Sudo)
	return nil
}

// lastWords returns why a service ended before it could write a log, if it said so since then.
func lastWords(file string, since time.Time) string {
	st, err := os.Stat(file)
	if err != nil || st.ModTime().Before(since) {
		return ""
	}
	text, _ := os.ReadFile(file)
	return strings.TrimSpace(string(text))
}

func (i *Installer) announce(ctx context.Context, old string, o Options) error {
	i.say("Version %s is installed. This is version %s.", old, i.Version)
	for _, e := range changes.Between(old, i.Version) {
		i.say("\n%s\n\n%s", e.Title, e.Text)
	}
	i.say("\nThe server stops for the update, and nobody can use it for some minutes. Phones go on collecting, and send afterwards.")
	switch {
	case o[OptNoBackup] != "":
		i.say("You chose that the database is not copied first. If the new version changes it and then does not start, there is no way back except a backup of your own.")
	case o[optDatabase] != "":
		i.say("The database is copied first. If the new version does not start, everything goes back to how it is now, except when it has changed the tables in PostgreSQL already: then the server stays off until you have given it a new database, and you are told how. After that, everyone has to sign in again.")
	default:
		i.say("The database is copied first. If the new version does not start, everything goes back to how it is now. If it has changed the database already, everyone then has to sign in again.")
	}
	ok, err := i.agree(ctx, "Update now?")
	if err == nil && !ok {
		err = errors.New("nothing was changed")
	}
	return err
}

func (i *Installer) report(ctx context.Context, s step, state running.State) {
	if s.updating {
		i.say("\nVersion %s is running. If something is wrong with it, this brings version %s back: %sobhijatra go-back", i.Version, s.old, service.Sudo)
		return
	}
	i.say("\nObhijatra %s is running, and starts by itself with this computer.\n\n  Address:      %s", i.Version, s.address)
	// It says so on the error channel if the server is set up already.
	if code, err := i.Program(ctx, nil, s.plan.Program, "setup-code"); err == nil {
		i.say("  Set-up code:  %s\n\nOpen the address in a browser and enter the code. After that, choose a code for the backups under Server: until then no backup is made.", strings.TrimSpace(code))
	}
	if o := state.Office; o != nil {
		if o.Page != "" {
			i.say("\nPhones and computers have to know this server first. Open %s on each of them: the page there explains it.", o.Page)
		}
		i.say("The certificate that they install has this fingerprint:\n\n  %s\n  On Windows: %s", o.Fingerprint, o.Thumbprint)
	}
	i.say("\nHow is it doing?  "+service.Sudo+"obhijatra status\nThe log:          %s\nThe data:         %s\nThe key file:     %s\nThe backups:      %s", service.LogHint, s.plan.Data, s.plan.Keys, s.plan.Backups)
}

// GoBack returns to the version before. If the newer one has changed a PostgreSQL database, it needs a new and empty
// one.
func (i *Installer) GoBack(ctx context.Context, database string) error {
	if err := i.Machine.Admin("go-back"); err != nil {
		return err
	}
	places := i.Machine.Places()
	o, err := settings.Read(places.Settings)
	if err != nil {
		return err
	}
	if o == nil || !i.Machine.Installed() {
		return errors.New("no server is installed on this computer")
	}
	p, _, err := i.plan(o)
	if err != nil {
		return err
	}
	now, err := i.versionOf(ctx, p.Program)
	if err != nil {
		return notWorking(err)
	}
	if err := i.settle(ctx, places, now); err != nil && !errors.Is(err, errUseless) {
		return err
	}
	if !there(p.Previous) {
		return fmt.Errorf("the version before is not here any more: %s\nIf version %s does not run, download the one that you want back, and run that with the word install", p.Previous, now)
	}
	old, err := i.versionOf(ctx, p.Previous)
	if err != nil {
		return fmt.Errorf("the version before is here, but does not work: %w", err)
	}
	if err := i.unended(ctx, p, nil); err != nil {
		return err
	}
	if h, _ := begun(p.Data); h.Step != "" {
		if err := brokenOff(ctx); err != nil {
			return err
		}
		if err := i.Machine.Stop(); err != nil {
			return err
		}
		if _, err := i.mend(ctx, p); err != nil {
			return err
		}
		// If somebody says no to the rest, the server runs all the same.
		if _, err := i.start(ctx, p.Data, now); err != nil {
			i.say("Version %s does not start: %v", now, err)
		}
	}
	if old == now {
		return i.finish(ctx, p, o, database, now)
	}
	data, err := i.inspect(ctx, p.Previous, 0)
	if err != nil {
		return err
	}
	if database != "" && (data.Fits || o[optDatabase] == "") {
		return errors.New("no other database is needed here. Leave out --database")
	}
	back := change{from: now, to: old, plan: p, next: p}
	if data.Fits {
		i.say("Version %s can use the data as it is now. Nothing is lost.", old)
		if ok, err := i.agree(ctx, fmt.Sprintf("Go back from version %s to %s?", now, old)); err != nil || !ok {
			return cmp.Or(err, errors.New("nothing was changed"))
		}
		return i.swap(ctx, back)
	}
	if back.backups, err = updates(p.Backups); err != nil {
		return err
	}
	from, at, err := newest(back.backups, old)
	switch {
	case err != nil:
		return err
	case from == "":
		return fmt.Errorf("version %s has changed the database, and there is no backup from before that in %s. Without one there is no way back", now, p.Backups)
	case o[optDatabase] != "" && database == "":
		return errOtherDatabase
	}
	records, sessions := "it cannot be counted now how many", "nor how many of these"
	if since, err := i.inspect(ctx, p.Program, at.UnixMilli()); err == nil {
		records, sessions = fmt.Sprint(since.Records), fmt.Sprint(since.Sessions)
	}
	i.say("Version %s has changed the database, and version %s cannot use it like that. So the database is put back as it was before the update, on %s.\n"+
		"Everything that was done since then is not in it: records that arrived (%s), live sessions that people took part in (%s), people, forms, decisions. Everyone has to sign in again. "+
		"Phones send again the records that they still have, but not what was answered in live sessions.",
		now, old, at.Format("2 January 2006 at 15:04"), records, sessions)
	if database == "" {
		i.say("Before that, everything is copied into one more backup.")
	} else {
		i.say("It goes into the new database. The present one stays as it is.")
	}
	if ok, err := i.confirm(ctx, fmt.Sprintf("To go back from version %s to %s, type yes:", now, old)); err != nil || !ok {
		return cmp.Or(err, errors.New("nothing was changed"))
	}
	if database == "" {
		if back.copy, err = i.copyNow(ctx, p); err != nil {
			if err := brokenOff(ctx); err != nil {
				return err
			}
			i.say("That backup failed: %v\nWhat is here now is not deleted, but moved into a folder next to the data.", err)
			if ok, err := i.confirm(ctx, "To go back without that backup, type yes:"); err != nil || !ok {
				return cmp.Or(err, errors.New("nothing was changed"))
			}
		}
	} else {
		o[optDatabase], back.database = database, database
		if back.next, _, err = i.plan(o); err != nil {
			return err
		}
	}
	return i.swap(ctx, back)
}

// change is one way back: from a newer version to the one before.
type change struct {
	from, to string
	plan     service.Plan // with which the newer one runs
	next     service.Plan // with which the one before will run
	database string       // the new one, if it needs one
	backups  []string
	copy     string // the backup with the data of now, if there is one
}

// copyNow makes a backup and returns its file. More copies follow later, so nobody can call it the newest.
func (i *Installer) copyNow(ctx context.Context, p service.Plan) (string, error) {
	all := filepath.Join(glob(p.Backups), "obhijatra-*.zip")
	before, err := filepath.Glob(all)
	if err != nil {
		return "", err
	}
	if _, err := i.Program(ctx, i.Out, p.Program, "backup"); err != nil {
		return "", err
	}
	now, err := filepath.Glob(all)
	if err != nil {
		return "", err
	}
	file, _, err := newest(slices.DeleteFunc(now, func(f string) bool { return slices.Contains(before, f) }), "")
	if err == nil && file == "" {
		err = errors.New("there is no new file in " + p.Backups)
	}
	return file, err
}

// finish does the last steps of going back to a version whose program is in its place already, because the power went
// before its new database was written into the options.
func (i *Installer) finish(ctx context.Context, p service.Plan, o Options, database, version string) error {
	is, err := i.inspect(ctx, p.Program, 0)
	if err != nil {
		return err
	}
	if is.Fits {
		if i.answers(ctx, p.Data) {
			return fmt.Errorf("version %s is installed, and no older one is here", version)
		}
		// Only its start was missing.
		if err := brokenOff(ctx); err != nil {
			return err
		}
		return i.last(context.WithoutCancel(ctx), p, version)
	}
	if o[optDatabase] == "" {
		// Somebody has installed an older version by hand, when the newer one was gone.
		_, err := i.usable(ctx, o, p)
		return err
	}
	if database == "" {
		return errOtherDatabase
	}
	text, err := i.Program(ctx, nil, p.Program, "inspect", "--database", database)
	if err == nil {
		err = json.Unmarshal([]byte(text), &is)
	}
	if err != nil {
		return err
	}
	if is.Empty || !is.Fits {
		return errors.New("the data of this server is not in that database. Name the one that you named the first time")
	}
	if err := brokenOff(ctx); err != nil {
		return err
	}
	o[optDatabase] = database
	if p, _, err = i.plan(o); err != nil {
		return err
	}
	return i.last(context.WithoutCancel(ctx), p, version)
}

// last is the end of the way back: the version from before is in its place and starts.
func (i *Installer) last(ctx context.Context, p service.Plan, version string) error {
	if err := errors.Join(i.Machine.Stop(), i.Machine.Register(p)); err != nil {
		return err
	}
	if _, err := i.start(ctx, p.Data, version); err != nil {
		return err
	}
	_, _ = os.Remove(p.Previous), os.Remove(p.Newer())
	i.say("Version %s is running.", version)
	return nil
}

func (i *Installer) swap(ctx context.Context, c change) error {
	if err := brokenOff(ctx); err != nil {
		return err
	}
	ctx = context.WithoutCancel(ctx)
	p := c.plan
	newer := p.Newer()
	if err := i.Machine.Replace(newer, p.Program); err != nil {
		return errors.Join(errors.New("nothing was changed"), err)
	}
	err := i.Machine.Stop()
	put := false
	if err == nil {
		put, err = i.fit(ctx, p, p.Previous, c.to, c.database, c.backups)
		put = put && err == nil
	}
	if err == nil {
		err = i.Machine.Replace(p.Program, p.Previous)
	}
	if err == nil {
		err = i.Machine.Register(c.next)
	}
	if err == nil {
		_, err = i.Program(ctx, nil, p.Program, "register")
	}
	if err == nil {
		_, err = i.start(ctx, p.Data, c.to)
	}
	if err == nil {
		// It is the present one now, and going back twice leads nowhere.
		_, _ = os.Remove(p.Previous), os.Remove(newer)
		i.say("Version %s is running.", c.to)
		return nil
	}
	// Whatever the database is like now, the newer version can use it.
	_ = i.Machine.Stop()
	if err2 := i.Machine.Move(p.Program, newer); err2 != nil {
		return fmt.Errorf("%w\nVersion %s cannot be put back either, and the server does not run now: %w\nIt is in %s", err, c.from, err2, newer)
	}
	err2 := i.Machine.Register(p)
	mended, err3 := i.mend(ctx, p)
	about := ""
	switch {
	case !put || mended:
	case c.database != "":
		about = "\nIt has the database from before, and nothing in it is missing. To try again, make one more new, empty database: the data is in that one already."
	case c.copy != "":
		about = fmt.Sprintf("\nBut its data is as it was before the update. What came after that is in a backup. This puts it back:\n\n  %[1]sobhijatra stop\n  %[1]sobhijatra restore --replace %[2]s\n  %[1]sobhijatra start", service.Sudo, quoted(c.copy))
	default:
		about = "\nBut its data is as it was before the update. What came after that is in the newest folder before-restore-… in " + p.Data + ". Do not delete it."
	}
	if _, err4 := i.start(ctx, p.Data, c.from); err4 != nil {
		return fmt.Errorf("%w\nVersion %s is in its place again, but does not start any more either: %w\nThe log says more: %s%s", err, c.from, errors.Join(err2, err3, err4), service.LogHint, about)
	}
	return fmt.Errorf("version %s runs again, because this went wrong: %w%s", c.from, err, about)
}

// notWorking says how to go on without the program that should do it.
func notWorking(err error) error {
	return fmt.Errorf("the program that is installed does not work: %w\nDownload it again, and run the new one with the word install. The data and the options stay", err)
}

// Uninstall takes the program away and leaves the data.
func (i *Installer) Uninstall(ctx context.Context) error {
	if err := i.Machine.Admin("uninstall"); err != nil {
		return err
	}
	if !i.Machine.Installed() {
		return errors.New("no server is installed on this computer")
	}
	places := i.Machine.Places()
	o, err := settings.Read(places.Settings)
	if err != nil {
		return err
	}
	if o == nil {
		o = Options{}
	}
	p, _, err := i.plan(o)
	if err != nil {
		return err
	}
	i.say("The server stops, and does not start with this computer any more. The data, the key file and the backups stay where they are.")
	if ok, err := i.agree(ctx, "Take Obhijatra away from this computer?"); err != nil || !ok {
		return cmp.Or(err, errors.New("nothing was changed"))
	}
	if err := brokenOff(ctx); err != nil {
		return err
	}
	if err := i.Machine.Remove(); err != nil {
		return err
	}
	i.say("\nObhijatra is no longer installed. Still here:\n\n  the data      %s\n  the key file  %s\n  the backups   %s\n  the options   %s\n\n"+
		"To use them again, install Obhijatra again. Delete them only when you are sure that nobody needs the answers any more: without the key file, nobody can ever read the data or a backup that has no code.",
		p.Data, p.Keys, p.Backups, places.Settings)
	return nil
}

// careless writes as well as it can. The window can be gone, and that is no reason for the other program to end.
type careless struct{ io.Writer }

func (c careless) Write(b []byte) (int, error) {
	_, _ = c.Writer.Write(b)
	return len(b), nil
}

// Capture is what Installer.Program does on a real computer.
func Capture(run func(ctx context.Context, out, errs io.Writer, program string, args ...string) error) func(context.Context, io.Writer, string, ...string) (string, error) {
	return func(ctx context.Context, tell io.Writer, program string, args ...string) (string, error) {
		var out, errs bytes.Buffer
		var to io.Writer = &out
		if tell != nil {
			to = io.MultiWriter(&out, careless{tell})
		}
		if err := run(ctx, to, &errs, program, args...); err != nil {
			said := strings.TrimSpace(errs.String())
			if i := strings.LastIndex(said, "obhijatra: "); i >= 0 {
				said = said[i+len("obhijatra: "):]
			}
			return out.String(), fmt.Errorf("%s", cmp.Or(said, err.Error()))
		}
		return out.String(), nil
	}
}
