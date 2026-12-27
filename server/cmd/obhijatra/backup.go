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
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/backup"
	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/osp"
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
	if err := c.InUse(); err != nil {
		return err
	}
	s, err := site.Open(ctx, *c)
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
	replace := f.Bool("replace", false, "there is data here already: move it aside, into a folder next to the new data. Nothing is deleted")
	secret := f.String("secret-key", "", "file with the organisation's own secret key, if the backup was made for one")
	if err := f.Parse(args); err != nil {
		return err
	}
	if f.NArg() != 1 {
		return errors.New("usage: obhijatra restore [--try | --replace] [options] <backup file>")
	}
	b, err := backup.Open(f.Arg(0))
	if err != nil {
		return err
	}
	defer b.Close()
	made := time.UnixMilli(b.Info.MadeAt).Format("2 January 2006, 15:04")
	if _, err := fmt.Fprintf(out, "This backup was made on %s by Obhijatra %s.\n", made, cmp.Or(b.Info.Version, "(version not known)")); err != nil {
		return err
	}
	if !b.Info.Files && !*try {
		if _, err := fmt.Fprintln(out, "It was made before an update and holds only the database. Photos and other files are taken from the data that is here now."); err != nil {
			return err
		}
	}
	if err := unlock(out, b, *c, *secret); err != nil {
		return err
	}
	if *try {
		return tryBackup(ctx, out, b, *c)
	}
	l, err := c.Lock()
	if err != nil {
		return err
	}
	defer l.Close()
	c.Locked, c.BeforeUpdate = true, nil // the backup itself is the way back
	r, err := b.Restore(ctx, *c, *replace)
	switch {
	case errors.Is(err, backup.ErrThere):
		return fmt.Errorf("%w, in %s or in the key file %s. To put the backup in its place, add --replace: what is there now is moved aside and not deleted", err, c.Where(), c.KeyFile)
	case errors.Is(err, store.ErrInUse):
		return fmt.Errorf("the database %s is not empty. Make a new, empty one and name it with --database; the old one stays as it is", c.Where())
	case errors.Is(err, crypto.ErrWrongKey):
		return errors.New("the key file in this backup does not belong to its data")
	case err != nil:
		return err
	}
	text := fmt.Sprintf("Put back %s: %s.\n", cmp.Or(r.Name, "a server without a name"), r.Summary())
	if r.Kept != "" {
		text += fmt.Sprintf("What was there before is in %s. Delete that folder when you are sure that you do not need it any more.\n", r.Kept)
	}
	if r.NewKeys {
		text += fmt.Sprintf("The key file %s was put back too. Keep a copy of it offline.\n", c.KeyFile)
	}
	if r.KeptKeys != "" {
		text += fmt.Sprintf("The key file that was there before is now %s.\n", r.KeptKeys)
	}
	if r.Lost > 0 {
		text += fmt.Sprintf("%d photos or other files are missing: the backup does not have them.\n", r.Lost)
	}
	if r.AuditBroken != "" {
		text += "The audit log had been changed outside Obhijatra before the backup was made: " + r.AuditBroken + ".\n"
	}
	if _, err := io.WriteString(out, text+"\n"); err != nil {
		return err
	}
	if err := putRight(ctx, out, *c); err != nil {
		return fmt.Errorf("the data is back, but one step is left. Run: obhijatra after-restore. The error was: %w", err)
	}
	return nil
}

// unlock opens the backup with what is at hand, and asks only if that is not enough.
func unlock(out io.Writer, b *backup.File, c site.Config, secret string) error {
	if secret != "" {
		text, err := os.ReadFile(secret)
		if err != nil {
			return err
		}
		key, err := backup.ReadKey(string(text))
		if err != nil {
			return fmt.Errorf("there is no secret key in %s; it begins with AGE-SECRET-KEY-PQ-1", secret)
		}
		if err := b.UnlockWithKey(key); err != nil {
			return fmt.Errorf("the key in %s: %w", secret, err)
		}
		return nil
	}
	keys, err := crypto.LoadKeys(c.KeyFile)
	if err == nil {
		if err = b.UnlockWithKeyFile(keys); err == nil {
			_, err := fmt.Fprintf(out, "It opens with the key file %s.\n", c.KeyFile)
			return err
		}
	}
	switch b.Info.Lock {
	case "code":
	case "key":
		return fmt.Errorf("this backup opens with the organisation's own secret key (its fingerprint is %s), named with --secret-key, or with a copy of the server's key file, named with --keys", b.Info.Fingerprint)
	default:
		return errors.New("only the key file of the server opens this backup, because nobody had chosen a code when it was made. Name a copy of that file with --keys")
	}
	since := time.UnixMilli(b.Info.LockedSince).Format("2 January 2006")
	in := bufio.NewReader(stdin)
	for range 3 {
		if _, err := fmt.Fprintf(out, "Type the backup code that was made on %s: ", since); err != nil {
			return err
		}
		code, readErr := in.ReadString('\n')
		if _, err := fmt.Fprintln(out); err != nil {
			return err
		}
		switch err := b.UnlockWithCode(code); {
		case err == nil:
			return nil
		case !errors.Is(err, backup.ErrLocked):
			return err
		case readErr != nil:
			return errors.New("no code that opens this backup")
		}
		if _, err := fmt.Fprintln(out, "That code does not open this backup. It has 24 letters and digits."); err != nil {
			return err
		}
	}
	return errors.New("no code that opens this backup")
}

func tryBackup(ctx context.Context, out io.Writer, b *backup.File, c site.Config) error {
	dir, err := os.MkdirTemp("", "obhijatra-try-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	r, err := b.Try(ctx, dir, slog.Default())
	if err != nil {
		return err
	}
	text := fmt.Sprintf("This backup is complete and can be put back. It holds the data of %s: %s.\n", cmp.Or(r.Name, "a server without a name"), r.Summary())
	if bad := r.Missing + r.Damaged; bad > 0 {
		text += fmt.Sprintf("%d of the server's files were already missing or damaged when it was made.\n", bad)
	}
	if r.AuditBroken != "" {
		text += "The audit log had been changed outside Obhijatra before the backup was made: " + r.AuditBroken + ".\n"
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
	if err := c.InUse(); err != nil {
		return err
	}
	return putRight(ctx, out, *c)
}

func putRight(ctx context.Context, out io.Writer, c site.Config) error {
	s, err := site.Open(ctx, c)
	if err != nil {
		return err
	}
	defer s.Close()
	var done osp.Restored
	err = s.DB.Write(ctx, func(t *store.Tx) (err error) {
		done, err = osp.AfterRestore(t, s)
		return err
	})
	if err != nil {
		return err
	}
	text := fmt.Sprintf(`The data in %s is ready for use again.

Done:
- Each phone and browser this server knows (%d) fetches everything again when it is next in contact, and sends again the records it still has.
- Everyone has to sign in again. Links and device codes that were not used yet do not work any more.

For you to do on the website, because the backup knows nothing of what happened after it was made:
1. People: switch off again whoever was switched off since then, and take away roles that were taken away. Go through the API keys too.
2. Devices: disconnect again every device that was disconnected since then.
3. People who connected a device since then see on it that it is not known here. Give each a new device code. When they have typed their old PIN, tell the device on the website to send its records again.
4. If the server's signing key was changed after the backup was made, the backup has only the old key. Every phone and browser then needs a new device code, as in 3.
`, c.Where(), done.Devices)
	if done.OnOldKey > 0 {
		text += fmt.Sprintf(`
The backup was made during a change of the server's signing key: %d of the phones and browsers had not heard of the new key yet. This needs nothing from you. But before they have been in contact, do not change the key again, and do not connect them with a new device code: what waits on them would arrive here without them learning of it.
`, done.OnOldKey)
	}
	_, err = io.WriteString(out, text)
	return err
}
