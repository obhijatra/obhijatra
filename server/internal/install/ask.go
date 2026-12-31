// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package install

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/office"
)

var errNoAnswer = errors.New("no answer, so nothing was changed")

// line returns what somebody types, or an error if they break it off instead.
func (i *Installer) line(ctx context.Context) (string, error) {
	type line struct {
		text string
		err  error
	}
	typed := make(chan line, 1)
	go func() {
		text, err := i.In.ReadString('\n')
		typed <- line{text, err}
	}()
	select {
	case <-ctx.Done():
	case l := <-typed:
		if ctx.Err() == nil {
			return strings.TrimSpace(l.text), l.err
		}
	}
	i.say("")
	return "", errNoAnswer
}

// question asks until check is content. An empty answer means the usual one.
func (i *Installer) question(ctx context.Context, text, usual string, check func(string) error) (string, error) {
	if usual != "" {
		text += " [" + usual + "]"
	}
	for {
		_, _ = fmt.Fprint(i.Out, text+" ")
		answer, err := i.line(ctx)
		if err != nil && answer == "" { // the window was closed: that is no yes to the usual answer
			return "", errNoAnswer
		}
		answer = cmp.Or(answer, usual)
		wrong := check(answer)
		if wrong == nil {
			return answer, nil
		}
		if err != nil {
			return "", wrong
		}
		i.say("%v", wrong)
	}
}

// agree asks a question whose usual answer is yes.
func (i *Installer) agree(ctx context.Context, text string) (bool, error) {
	if i.Yes || i.In == nil {
		return true, nil
	}
	a, err := i.question(ctx, text+" Type yes or no.", "yes", yesOrNo)
	return isYes(a), err
}

// confirm asks a question that nobody may pass over.
func (i *Installer) confirm(ctx context.Context, text string) (bool, error) {
	if i.Yes {
		return true, nil
	}
	if i.In == nil {
		return false, errors.New("this needs a yes: add --yes")
	}
	a, err := i.question(ctx, text, "", func(string) error { return nil })
	return isYes(a), err
}

func isYes(a string) bool { a = strings.ToLower(a); return a == "yes" || a == "y" }

func yesOrNo(a string) error {
	if l := strings.ToLower(a); isYes(a) || l == "no" || l == "n" {
		return nil
	}
	return errors.New("please type yes or no")
}

// ask finds out what somebody wants who gave no options.
func (i *Installer) ask(ctx context.Context) (Options, error) {
	if i.Yes || i.In == nil {
		return Options{}, nil // only this computer, which is safe
	}
	i.say(`This installs Obhijatra %s on this computer. The server then starts by itself whenever the computer is switched on.

Who will use it?

  1  Only this computer, to try it out.
  2  People in this office or at home, on the same network. It needs no internet.
  3  People everywhere, over the internet. That needs a name for the server, such as survey.example.org.
`, i.Version)
	who, err := i.question(ctx, "Type 1, 2 or 3:", "", func(a string) error {
		if a != "1" && a != "2" && a != "3" {
			return errors.New("please type 1, 2 or 3")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	out := Options{}
	switch who {
	case "2":
		out[optOffice], err = i.askOffice(ctx)
	case "3":
		out[optDomain], err = i.askDomain(ctx)
	}
	if err != nil {
		return nil, err
	}
	i.say("\nOnce you have chosen a code for it on the website, a copy of everything is made each night. It is safest on another disk or a memory stick, because then it is still there when this disk breaks.")
	out[optBackups], err = i.question(ctx, "Folder for these backups:", i.Machine.Places().Backups, func(a string) error {
		if !filepath.IsAbs(a) {
			return fmt.Errorf("that is not the full path of a folder; it looks like %s", i.Machine.Places().Backups)
		}
		return nil
	})
	i.say("")
	return out, err
}

func (i *Installer) askOffice(ctx context.Context) (string, error) {
	var usual string
	if all := office.Addresses(); len(all) > 0 {
		usual = all[0].String()
		i.say("\nThis computer has the address %s in your network.", usual)
		for _, a := range all[1:] {
			i.say("It also has the address %s.", a)
		}
	}
	i.say("\nPeople will type the address of this computer, so it must stay the same. Your router can see to that: the setting is often called \"DHCP reservation\" or \"static address\".")
	return i.question(ctx, "Address for people to type:", usual, func(a string) error {
		_, err := office.ReadNames(a)
		return err
	})
}

func (i *Installer) askDomain(ctx context.Context) (string, error) {
	i.say("\nThe name has to lead to this computer already: whoever sells you the name lets you enter this computer's address for it.\n" +
		"The ports 80 and 443 have to be open from the internet. A port is a numbered door of a computer; the firewall of your provider or your router opens it.")
	name, err := i.question(ctx, "Name of the server:", "", func(a string) error {
		if a = strings.ToLower(a); !office.HostName(a) || net.ParseIP(a) != nil || !strings.Contains(a, ".") {
			return fmt.Errorf("%s is not a name such as survey.example.org", strconv.Quote(a))
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	name = strings.ToLower(name)
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if _, err := net.DefaultResolver.LookupHost(ctx, name); err != nil {
		i.say("The name %s does not lead anywhere yet. The server can be installed all the same, and gets its certificate as soon as the name leads here.", name)
	}
	return name, nil
}
