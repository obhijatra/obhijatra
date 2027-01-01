// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package main

import (
	"bufio"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/backup"
	"github.com/obhijatra/obhijatra/server/internal/changes"
	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/disk"
	"github.com/obhijatra/obhijatra/server/internal/install"
	"github.com/obhijatra/obhijatra/server/internal/osp"
	"github.com/obhijatra/obhijatra/server/internal/service"
	"github.com/obhijatra/obhijatra/server/internal/settings"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// stdin is where a person types; tests put something else in its place.
var stdin io.Reader = os.Stdin

// makeBackup can run beside serve.
func makeBackup(ctx context.Context, out io.Writer, args []string) error {
	f, c := siteFlags("backup")
	newCode := f.Bool("new-code", false, "first make a new code that opens the backups from now on, and show it. Older backups keep the code they have")
	lockTo := f.String("lock-to", "", "from now on, let the organisation's own secret key open the backups instead of a code; this is its public key, age1pq1…")
	if err := f.Parse(args); err != nil {
		return err
	}
	if f.NArg() != 0 || *newCode && *lockTo != "" {
		return errors.New("usage: obhijatra backup [--new-code | --lock-to age1pq1…] [options]")
	}
	s, err := openData(ctx, c, true)
	if err != nil {
		return err
	}
	defer s.Close()
	if *newCode || *lockTo != "" {
		lock, code, err := backup.NewLock(s.Clock.Ms())
		if *lockTo != "" {
			lock, err = backup.LockTo(*lockTo, s.Clock.Ms())
		}
		if err != nil {
			return err
		}
		err = s.DB.Write(ctx, func(t *store.Tx) error {
			return backup.SaveLock(t, lock, s.Clock.Ms(), backup.Asked{By: authz.System}, s.ID)
		})
		if err != nil {
			return err
		}
		text := "From now on the backups open with the secret key of " + lock.Fingerprint() + ".\n"
		if *newCode {
			text = fmt.Sprintf("The backup code is\n\n    %s\n\nWrite it down now and keep it apart from the backups. It is not shown again, and nobody can find it out later.\nIt opens the backups that are made from now on.\n\n", code)
		}
		text += `If somebody else may have both an old code and a backup that it opens, this does not lock them out: the server's key file is in that backup, and it opens later backups too. Keep all later backups away from them.

`
		if _, err := io.WriteString(out, text); err != nil {
			return err
		}
	}
	r := backup.New(s)
	made, err := r.Make(ctx, backup.Manual, backup.Asked{By: authz.System})
	if err != nil {
		return err
	}
	text := fmt.Sprintf("Made %s (%s).\nIt holds %s. ", filepath.Join(r.Folder(), made.Name), backup.Bytes(made.Bytes), made.Contents.Summary())
	if made.Tried {
		text += "It was read back, and all its rows were put into a new database once, to see that this works.\n"
	} else {
		text += "It was read back. There was no room to try putting it back.\n"
	}
	if bad := made.Contents.Missing + made.Contents.Damaged; bad > 0 {
		text += fmt.Sprintf("But %d of the server's stored files are missing or damaged, so they are not in it. Keep your older backups: they may still have them.\n", bad)
	}
	var plan backup.Plan
	if err := s.DB.Read(ctx, func(t *store.Tx) (err error) { plan, err = backup.ReadPlan(t); return err }); err != nil {
		return err
	}
	if plan.Lock == nil {
		text += "Nobody has chosen a code for the backups yet. So only a copy of the key file opens this one, and if that is lost, so is everything. Choose a code on the website under Server, or with: obhijatra backup --new-code\n"
	}
	_, err = io.WriteString(out, text)
	return err
}

// restore puts a backup back, or only tests it.
func restore(ctx context.Context, out io.Writer, args []string) error {
	f, c := siteFlags("restore")
	try := f.Bool("try", false, "only test the backup: put it back in a folder that is removed again. Nothing of the server's data is touched")
	withCode := f.Bool("with-code", false, "ask for the backup code also when the key file would open the backup, to see that the code is right")
	replace := f.Bool("replace", false, "there is data here already: move it aside, into a folder next to the new data. Nothing is deleted")
	back := f.Bool("undo", false, "a backup was being put back, and that broke off: bring back what was there before")
	secret := f.String("secret-key", "", "file with the organisation's own secret key, if the backup was made for one")
	if err := f.Parse(args); err != nil {
		return err
	}
	if *back && f.NArg() == 0 {
		return undoRestore(out, *c)
	}
	if f.NArg() != 1 || *back {
		return errors.New("usage: obhijatra restore [--try | --replace] [options] <backup file>\n   or: obhijatra restore --undo [options]")
	}
	// Both files may be some that only an administrator can read, but where the usual key file is depends on the user.
	user, err := ownerOf(c)
	if err != nil {
		return err
	}
	file := f.Arg(0)
	// The website shows only the names, so a name alone is enough for a file in the folder for backups.
	if _, err := os.Stat(file); err != nil && filepath.Base(file) == file {
		there := filepath.Join(c.BackupFolder(), file)
		if _, err := os.Stat(there); err == nil {
			file = there
		}
	}
	b, err := backup.Open(file)
	if err != nil {
		return err
	}
	defer b.Close()
	text := fmt.Sprintf("This backup was made on %s by Obhijatra %s.\n", moment(b.Info.MadeAt), cmp.Or(b.Info.Version, "(version not known)"))
	if !b.Info.Files {
		text += "It was made before an update and holds only the database, without photos and other files."
		if !*try {
			text += " They are taken from the data that is here now."
		}
		text += "\n"
	}
	if _, err := io.WriteString(out, text); err != nil {
		return err
	}
	with, err := unlock(out, b, *c, *secret, *withCode)
	if err != nil {
		return err
	}
	if *try {
		return tryBackup(ctx, out, b, with)
	}
	if err := user.goOn(*c); err != nil {
		return err
	}
	if err := user.keep(*c); err != nil {
		return err
	}
	l, err := c.Lock()
	if y := (service.System{}); errors.Is(err, site.ErrRunning) && y.Installed() {
		stop := service.Sudo + "obhijatra"
		if self, err2 := os.Executable(); err2 == nil {
			if _, err2 := os.Stat(y.Places().Program); err2 != nil {
				stop = install.Command(self)
			}
		}
		return fmt.Errorf("%w, with: %s stop", err, stop)
	}
	if err != nil {
		return err
	}
	defer l.Close()
	c.Locked, c.BeforeUpdate = true, nil // the backup itself is the way back
	c.ByInstaller = os.Getenv(byInstaller) != ""
	r, err := b.Restore(ctx, *c, *replace)
	err = user.denied(*c, err)
	switch {
	case errors.Is(err, backup.ErrThere):
		data := *c
		data.DatabaseURL = ""
		return fmt.Errorf("%w, in %s or in the key file %s. To put the backup in its place, add --replace: what is there now is moved aside and not deleted", err, data.Where(), c.KeyFile)
	case errors.Is(err, store.ErrInUse):
		return fmt.Errorf("the database %s is not empty. Make a new, empty one and name it with --database; the old one stays as it is", c.Where())
	case errors.Is(err, crypto.ErrWrongKey):
		return errors.New("the key file in this backup does not belong to its data")
	case errors.Is(err, backup.ErrHalfWay):
		return err
	case err != nil && c.DatabaseURL != "":
		return fmt.Errorf("%w. What was there before is unchanged. If you try again, name another new, empty database with --database: something may be in this one now", err)
	case err != nil:
		return err
	}
	if _, err := io.WriteString(out, restored(r, b, *c)); err != nil {
		return err
	}
	if err := putRight(ctx, out, *c); err != nil {
		return fmt.Errorf("the data is back, but the last step is missing, and the server does not start without it. Run: obhijatra after-restore. The error was: %w", err)
	}
	if !c.ByInstaller && (service.System{}).Installed() {
		i, err := installer(io.Discard, true)
		if err != nil {
			return err
		}
		version, fits := i.Installed(ctx, c.Data, c.KeyFile, c.DatabaseURL)
		_, err = io.WriteString(out, goOnWith(*c, kept, i.Self, version, fits))
		return err
	}
	return nil
}

// goOnWith says how the server that is installed with these options gets the data that was put back. It says nothing
// if the backup went to another place. self is this program, and version that of the installed one, if it works; fits
// says whether that can use the data.
func goOnWith(c site.Config, kept map[string]string, self, version string, fits bool) string {
	for name, at := range map[string]string{"DATA": c.Data, "KEYS": c.KeyFile} {
		if at, err := filepath.Abs(at); err != nil || at != kept[settings.Prefix+name] {
			return ""
		}
	}
	text := "\nThe server that is installed on this computer is stopped"
	database := ""
	switch {
	case c.DatabaseURL == kept[settings.Prefix+"DATABASE"]:
	case c.DatabaseURL == "":
		text += ", and its options still name the database from before"
		database = " --database="
	default:
		text += ", and its options still name the database from before"
		database = " --database <address of the new database>"
	}
	start := service.Sudo + "obhijatra start"
	if database != "" {
		start = service.Sudo + "obhijatra install" + database
	}
	this := install.Command(self) + " install" + database
	switch {
	case version == "":
		return text + ". Its program is gone or does not work. This puts version " + site.Version + " in its place, and starts it with the data that was put back:\n\n  " + this + "\n"
	case changes.Compare(version, site.Version) > 0:
		// Often this older one is here because the newer one does not run, and that has changed the database once already.
		return fmt.Sprintf("%s. Its program is the newer version %s, which changes the database for itself when it starts. To go on with this older version %s:\n\n  %s\n\nOr, only if the newer one works on this computer:\n\n  %s\n", text, version, site.Version, this, start)
	case !fits:
		return fmt.Sprintf("%s. Its program is version %s, and that cannot use what version %s has put back. This puts the newer one in its place, and starts it:\n\n  %s\n", text, version, site.Version, this)
	}
	return text + ". This starts it with the data that was put back:\n\n  " + start + "\n"
}

// moment writes a time for people. The website shows it in the time zone of the browser, so it needs its zone.
func moment(ms int64) string { return time.UnixMilli(ms).Format("2 January 2006, 15:04 (UTC-07:00)") }

// restored tells what is where now.
func restored(r backup.Report, b *backup.File, c site.Config) string {
	text := fmt.Sprintf("Put back %s: %s.\n", cmp.Or(r.Name, "a server without a name"), r.Summary())
	if r.Took > 0 {
		text += fmt.Sprintf("%d photos and other files that the backup does not have were taken from the data that was here before.\n", r.Took)
	}
	if r.Lost > 0 {
		text += fmt.Sprintf("%d photos or other files are missing: the backup does not have them", r.Lost)
		if len(r.Looked) > 0 {
			text += ", and they are not in " + strings.Join(r.Looked, " or ")
		}
		text += ".\n"
	}
	if r.Kept != "" {
		text += fmt.Sprintf("What was there before is in %s.", r.Kept)
		if r.Lost == 0 {
			text += " Delete that folder when you are sure that you do not need it any more."
		}
		text += "\n"
	}
	if r.Stays {
		text += "The photos and other files that were here before stay where they are, for the database that was in use until now.\n"
	}
	for _, name := range r.Unread {
		text += fmt.Sprintf("%s could not be read, and what was in it is not here now. The server makes or fetches the certificates that it needs. If it makes its own for an office, every phone and computer has to install the new one.\n", name)
	}
	if r.NewKeys {
		text += fmt.Sprintf("The key file %s was put back too. Keep a copy of it offline.\n", c.KeyFile)
	}
	if r.KeptKeys != "" {
		text += fmt.Sprintf("The key file that was there before is now %s.\n", r.KeptKeys)
	}
	if r.AuditBroken != "" {
		text += "The audit log had been changed or damaged outside Obhijatra before the backup was made: " + r.AuditBroken + ".\n"
	}
	if c.DatabaseURL != "" {
		text += fmt.Sprintf("The data is in the database %s now.", c.Where())
		if !c.ByInstaller {
			text += " Whoever starts the server by hand names it with --database from now on."
		}
		text += "\n"
	}
	switch {
	case r.Lock == nil:
		text += "Nobody had chosen a code for the backups when this one was made. Choose one on the website under Server, or with: obhijatra backup --new-code\n"
	case r.Lock.Kind == "key":
		text += fmt.Sprintf("The next backups open with the organisation's own secret key (its fingerprint is %s).\n", r.Lock.Fingerprint())
	case r.Lock.Since == b.Info.LockedSince:
		text += fmt.Sprintf("The next backups open with the code that was made on %s, the same as this one. A newer code does not count any more: if there was one, or if nobody has this one, make a new one now with: obhijatra backup --new-code\n", moment(r.Lock.Since))
	default:
		text += fmt.Sprintf("The next backups open with the code that was made on %s. If nobody has that code, make a new one with: obhijatra backup --new-code\n", moment(r.Lock.Since))
	}
	if ofAdministrator() {
		data := c
		data.DatabaseURL = ""
		text += "An administrator typed this command, so the data and the key file belong to the administrator now. If the server runs as another user, give them to that user before you start it: "
		if c.KeyFile == usualKeyFile() {
			text += fmt.Sprintf("that user cannot open the folder in which the key file %s is now, so first move it to a folder that the user can open. Then: chown -R <user> %q <the key file>. Start the server with --keys and the new place of the key file\n", c.KeyFile, data.Where())
		} else {
			text += fmt.Sprintf("chown -R <user> %q %q\n", data.Where(), c.KeyFile)
		}
	}
	return text + "Start options and a certificate file of your own (--tls-cert) are not in a backup. Set them again if this is another computer.\n\n"
}

// undoRestore is for a restore that broke off.
func undoRestore(out io.Writer, c site.Config) error {
	if err := asOwner(&c); err != nil {
		return err
	}
	l, err := c.Lock()
	if err != nil {
		return err
	}
	defer l.Close()
	done, err := backup.Undo(c)
	switch {
	case err != nil:
		return err
	case !done:
		return errors.New("no backup was being put back here, so there is nothing to undo")
	}
	text := "What was here before is in its place again.\n"
	if c.DatabaseURL != "" {
		text += "Start the server with the database that it had before.\n"
	}
	_, err = io.WriteString(out, text)
	return err
}

// unlock opens the backup with what is at hand, and asks only if that is not enough or if askCode is set. It
// returns what opened it: "file" for the server's key file, "code" or "key".
func unlock(out io.Writer, b *backup.File, c site.Config, secret string, askCode bool) (with string, err error) {
	if secret != "" {
		text, err := os.ReadFile(secret)
		if err != nil {
			return "", err
		}
		key, err := backup.ReadKey(string(text))
		if err != nil {
			return "", fmt.Errorf("there is no secret key in %s; it begins with AGE-SECRET-KEY-PQ-1", secret)
		}
		if err := b.UnlockWithKey(key); err != nil {
			return "", fmt.Errorf("the key in %s: %w", secret, err)
		}
		return "key", nil
	}
	if !askCode {
		keys, err := crypto.LoadKeys(c.KeyFile)
		if err == nil {
			if err = b.UnlockWithKeyFile(keys); err == nil {
				_, err := fmt.Fprintf(out, "It opens with the key file %s.\n", c.KeyFile)
				return "file", err
			}
		}
	}
	switch b.Info.Lock {
	case "code":
	case "key":
		return "", fmt.Errorf("this backup opens with the organisation's own secret key (its fingerprint is %s), named with --secret-key, or with a copy of the server's key file, named with --keys", b.Info.Fingerprint)
	default:
		return "", errors.New("only the key file of the server opens this backup, because nobody had chosen a code when it was made. Name a copy of that file with --keys")
	}
	in := bufio.NewReader(stdin)
	for range 3 {
		if _, err := fmt.Fprintf(out, "Type the backup code that was made on %s: ", moment(b.Info.LockedSince)); err != nil {
			return "", err
		}
		code, readErr := in.ReadString('\n')
		if _, err := fmt.Fprintln(out); err != nil {
			return "", err
		}
		switch err := b.UnlockWithCode(code); {
		case err == nil:
			return "code", nil
		case !errors.Is(err, backup.ErrLocked):
			return "", err
		case readErr != nil:
			return "", errors.New("no code that opens this backup")
		}
		if _, err := fmt.Fprintln(out, "That code does not open this backup. It has 24 letters and digits."); err != nil {
			return "", err
		}
	}
	return "", errors.New("no code that opens this backup")
}

func tryBackup(ctx context.Context, out io.Writer, b *backup.File, with string) error {
	dir, err := os.MkdirTemp("", "obhijatra-try-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	r, err := b.Try(ctx, dir, slog.Default())
	if errors.Is(err, store.ErrFull) || disk.IsFull(err) {
		variable := "TMPDIR"
		if runtime.GOOS == "windows" {
			variable = "TMP"
		}
		return fmt.Errorf("there is too little room in %s for trying this backup. That says nothing bad about the backup itself. Set %s to a folder on a disk with more room and try again: %w", filepath.Dir(dir), variable, err)
	}
	if err != nil {
		return err
	}
	text := fmt.Sprintf("This backup is complete and can be put back. It holds the data of %s: %s.\n", cmp.Or(r.Name, "a server without a name"), r.Summary())
	switch {
	case with != "file":
	case b.Info.Lock == "code":
		text += "The key file opened it, so this says nothing about whether you have the right code. To see that too, add --with-code.\n"
	case b.Info.Lock == "key":
		text += "The key file opened it, so this says nothing about the organisation's own key. To see that too, name it with --secret-key.\n"
	}
	if bad := r.Missing + r.Damaged; bad > 0 {
		text += fmt.Sprintf("%d of the server's files were already missing or damaged when it was made.\n", bad)
	}
	if r.AuditBroken != "" {
		text += "The audit log had been changed or damaged outside Obhijatra before the backup was made: " + r.AuditBroken + ".\n"
	}
	_, err = io.WriteString(out, text+"Nothing was changed.\n")
	return err
}

// afterRestore can run before serve is started again, or beside it. It is for a database that was put back
// in another way than with restore.
func afterRestore(ctx context.Context, out io.Writer, args []string) error {
	f, c := siteFlags("after-restore")
	if err := f.Parse(args); err != nil {
		return err
	}
	if f.NArg() != 0 {
		return errors.New("usage: obhijatra after-restore [options]")
	}
	if err := asOwner(c); err != nil {
		return err
	}
	c.AfterRestore = true
	if err := c.InUse(); err != nil {
		return err
	}
	step, err := c.Restore(nil)
	if err != nil {
		return err
	}
	if step == site.RestoreAfter {
		c.BeforeUpdate = nil // the backup that was put back is the way back
	} else if err := backup.NewPlace(*c); err != nil {
		return err
	}
	return putRight(ctx, out, *c)
}

func putRight(ctx context.Context, out io.Writer, c site.Config) error {
	c.AfterRestore = true
	s, err := site.Open(ctx, c)
	if err != nil {
		return err
	}
	defer s.Close()
	var done osp.Restored
	err = s.DB.Write(ctx, func(t *store.Tx) (err error) {
		done, err = osp.AfterRestore(t, s)
		return errors.Join(err, backup.Moved(t, s.Clock.Ms()))
	})
	if err != nil {
		return err
	}
	if err := backup.Restored(c); err != nil {
		return err
	}
	text := fmt.Sprintf(`The data in %s is ready for use again.

Done:
- Each phone and browser this server knows (%d) fetches everything again when it is next in contact, and sends again the records it still has.
- Everyone has to sign in again. Links and device codes that were not used yet do not work any more.
- Webhooks are stopped (%d), so that nothing goes to an address from before. What they have to say waits.
- Links with which others read results of live sessions have ended. Hosts can make new ones.

For you to do on the website, because the backup knows nothing of what happened after it was made:
1. People: switch off again whoever was switched off since then, and take away roles that were taken away. Go through the API keys too.
2. Devices: disconnect again every device that was disconnected since then, also phones with other survey apps.
3. People who connected a device since then see on it that it is not known here. Give each a new device code. When they have typed their old PIN, tell the device on the website to send its records again.
4. If the server's signing key was changed after the backup was made, the backup has only the old key. Every phone and browser then needs a new device code, as in 3.
5. Other survey apps do not send again what they have sent since then. If people used any, look on their phones for those records.
6. Links to forms: end again every link that was ended since then. A link with a limit counts only the records that are here.
7. Webhooks: look at each one's address and what it sends, and let it go on, or delete it.
8. Live sessions: end again every session that ended since then. Otherwise people can go on answering in it until its planned end, and if it has none, its names and answers are never deleted. What hosts did since then is undone too: put aside or delete texts, delete names and sessions, and set passcodes again.
`, c.Where(), done.Devices, done.Hooks)
	if done.OnOldKey > 0 {
		text += fmt.Sprintf(`
The backup was made during a change of the server's signing key: %d of the phones and browsers had not heard of the new key yet. This needs nothing from you. But before they have been in contact, do not change the key again, and do not connect them with a new device code: what waits on them would arrive here without them learning of it.
`, done.OnOldKey)
	}
	_, err = io.WriteString(out, text)
	return err
}
