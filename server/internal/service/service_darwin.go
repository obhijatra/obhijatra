// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package service

import (
	"cmp"
	"encoding/xml"
	"errors"
	"os"
	"os/user"
	"path/filepath"
	"strings"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/disk"
	"github.com/obhijatra/obhijatra/server/internal/settings"
)

const (
	name  = "io.github.obhijatra.server"
	plist = "/Library/LaunchDaemons/" + name + ".plist"
	home  = settings.Folder
)

// LogHint says where the log is.
const LogHint = home + "/log/obhijatra.log"

// Places returns where everything is unless somebody chooses otherwise.
func (System) Places() Places {
	return Places{
		Program: "/usr/local/bin/obhijatra", Previous: "/usr/local/bin/obhijatra-previous", Settings: settings.Installed(),
		Data: home + "/data", Keys: home + "/keys/keys.json", Backups: home + "/backups", Log: LogHint, Errors: home + "/log/last-error.txt",
	}
}

// Installed says whether the service is there.
func (System) Installed() bool {
	_, err := os.Stat(plist)
	return err == nil
}

// Register makes the service, or changes it. It runs as the owner of the data, or else as the person who
// installs it: macOS has no simple way to make a user for a program.
func (System) Register(p Plan) error {
	o, err := ownerOf(p.Data)
	if err != nil {
		return err
	}
	if o == nil {
		me := os.Getenv("SUDO_USER")
		if me == "" || me == "root" {
			return errors.New("sign in as the person whose rights the server gets, and run this with sudo in front. As root it would have more rights than it needs")
		}
		if o, err = lookup(user.Lookup(me)); err != nil {
			return err
		}
	}
	if err := keep(o, p.Places.Settings, p.Settings); err != nil {
		return err
	}
	if err := folders(o, p.Data, filepath.Dir(p.Keys), p.Backups, filepath.Dir(cmp.Or(p.Log, LogHint))); err != nil {
		return err
	}
	if err := o.readable(p.Reads); err != nil {
		return err
	}
	if err := disk.WriteFile(plist, []byte(plistText(p, o.name)), 0o644); err != nil {
		return err
	}
	if p.Open {
		// Without this macOS asks somebody at the screen, if its firewall is on.
		const firewall = "/usr/libexec/ApplicationFirewall/socketfilterfw"
		_ = command(firewall, "--add", p.Program)
		_ = command(firewall, "--unblockapp", p.Program)
	}
	return nil
}

func plistText(p Plan, user string) string {
	text := func(s string) string {
		var b strings.Builder
		_ = xml.EscapeText(&b, []byte(s))
		return "<string>" + b.String() + "</string>"
	}
	return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<!-- Written by "obhijatra install". An update writes it anew. -->
<plist version="1.0">
<dict>
	<key>Label</key>` + text(name) + `
	<key>ProgramArguments</key><array>` + text(p.Program) + `<string>serve</string></array>
	<key>UserName</key>` + text(user) + `
	<key>RunAtLoad</key><true/>
	<key>KeepAlive</key><dict><key>SuccessfulExit</key><false/></dict>
	<key>ThrottleInterval</key><integer>5</integer>
	<key>ExitTimeOut</key><integer>90</integer>
	<key>Umask</key><integer>63</integer>
</dict>
</plist>
`
}

// Ended keeps why the server ended, if macOS has started it.
func (s System) Ended(_ bool, err error) {
	if os.Getenv("XPC_SERVICE_NAME") == name {
		keepError(s.Places().Errors, err)
	}
}

func loaded() bool { return command("launchctl", "print", "system/"+name) == nil }

// Start starts the service and does not wait until the server answers.
func (s System) Start() error {
	if err := s.Stop(); err != nil {
		return err
	}
	if err := command("launchctl", "enable", "system/"+name); err != nil {
		return err
	}
	return command("launchctl", "bootstrap", "system", plist)
}

// Stop returns when the server has ended.
func (System) Stop() error {
	if !loaded() {
		return nil
	}
	err := command("launchctl", "bootout", "system/"+name)
	for range 1000 { // it can come back before the server has ended
		if !loaded() {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return cmp.Or(err, errors.New("the server does not stop"))
}

// Remove takes the service and the programs away. The data stays.
func (s System) Remove() error {
	return errors.Join(s.Stop(), os.Remove(plist), removePrograms(s.Places()))
}
