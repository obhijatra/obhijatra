// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package service

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"slices"
	"strings"

	"github.com/obhijatra/obhijatra/server/internal/disk"
	"github.com/obhijatra/obhijatra/server/internal/settings"
)

const (
	name = "obhijatra"
	home = "/var/lib/obhijatra"
	unit = "/etc/systemd/system/obhijatra.service"
)

// LogHint says where the log is.
const LogHint = "journalctl -u obhijatra"

// Places returns where everything is unless somebody chooses otherwise.
func (System) Places() Places {
	return Places{
		Program: "/usr/local/bin/obhijatra", Previous: "/usr/local/bin/obhijatra-previous", Settings: settings.Installed(),
		Data: home + "/data", Keys: home + "/keys/keys.json", Backups: home + "/backups",
	}
}

// Installed says whether the service is there.
func (System) Installed() bool {
	_, err := os.Stat(unit)
	return err == nil
}

// Register makes the service, or changes it.
func (System) Register(p Plan) error {
	if st, err := os.Stat("/run/systemd/system"); err != nil || !st.IsDir() {
		return errors.New("this computer does not use systemd, so Obhijatra cannot make itself start with it. Let your own service manager run: obhijatra serve (server/README.md describes the options)")
	}
	o, err := ownerOf(p.Data)
	if err != nil {
		return err
	}
	if o == nil {
		if o, err = account(); err != nil {
			return err
		}
	}
	above := []string{}
	if _, err := os.Stat(home); err != nil {
		above = append(above, home)
	}
	if err := folders(o, append(above, p.Data, filepath.Dir(p.Keys), p.Backups)...); err != nil {
		return err
	}
	if err := o.readable(p.Reads); err != nil {
		return err
	}
	if err := keep(o, p.Places.Settings, p.Settings); err != nil {
		return err
	}
	if err := disk.WriteFile(unit, []byte(unitText(p, o.name)), 0o644); err != nil {
		return err
	}
	return errors.Join(command("systemctl", "daemon-reload"), command("systemctl", "enable", "--quiet", name))
}

// account returns the user that the server gets if the data does not have one yet.
func account() (*owner, error) {
	o, err := lookup(user.Lookup(name))
	var unknown user.UnknownUserError
	if !errors.As(err, &unknown) {
		return o, err
	}
	shell := "/usr/sbin/nologin"
	if _, err := os.Stat(shell); err != nil {
		shell = "/bin/false"
	}
	if _, err := exec.LookPath("useradd"); err != nil {
		return nil, fmt.Errorf("make a user called %s first: this computer has no useradd", name)
	}
	if err := command("useradd", "--system", "--user-group", "--no-create-home", "--home-dir", home, "--shell", shell, name); err != nil {
		return nil, err
	}
	return lookup(user.Lookup(name))
}

func unitText(p Plan, user string) string {
	// The server has no business in people's own folders, unless something of its own was put there.
	places := append([]string{p.Data, p.Keys, p.Backups, p.Log}, p.Reads...)
	for _, name := range slices.Clone(places) {
		if name != "" {
			on, _ := way(name) // a link can lead there too
			places = append(places, on...)
		}
	}
	private := !slices.ContainsFunc(places, func(dir string) bool {
		return slices.ContainsFunc([]string{"/home/", "/root/", "/run/user/"}, func(own string) bool { return strings.HasPrefix(dir, own) })
	})
	protect := "yes"
	if !private {
		protect = "no"
	}
	return `# Written by "obhijatra install". An update writes it anew: put your own changes in a file that
# "systemctl edit obhijatra" makes.
[Unit]
Description=Obhijatra survey server
Documentation=https://github.com/obhijatra/obhijatra
Wants=network-online.target
After=network-online.target postgresql.service
StartLimitIntervalSec=0

[Service]
ExecStart=` + p.Program + ` serve
User=` + user + `
Restart=on-failure
RestartSec=5
TimeoutStopSec=90
UMask=0077
AmbientCapabilities=CAP_NET_BIND_SERVICE
CapabilityBoundingSet=CAP_NET_BIND_SERVICE
NoNewPrivileges=yes
ProtectSystem=full
ProtectHome=` + protect + `
PrivateTmp=yes
PrivateDevices=yes
ProtectClock=yes
ProtectControlGroups=yes
ProtectHostname=yes
ProtectKernelLogs=yes
ProtectKernelModules=yes
ProtectKernelTunables=yes
ProtectProc=invisible
RestrictAddressFamilies=AF_INET AF_INET6 AF_UNIX AF_NETLINK
RestrictNamespaces=yes
RestrictRealtime=yes
RestrictSUIDSGID=yes
LockPersonality=yes
SystemCallArchitectures=native
SystemCallFilter=@system-service

[Install]
WantedBy=multi-user.target
`
}

// Ended does nothing: systemd keeps what a service says.
func (System) Ended(bool, error) {}

// Start starts the service and does not wait until the server answers.
func (System) Start() error { return command("systemctl", "restart", name) }

// Stop returns when the server has ended.
func (System) Stop() error { return command("systemctl", "stop", name) }

// Remove takes the service and the programs away. The data stays.
func (y System) Remove() error {
	return errors.Join(command("systemctl", "disable", "--now", "--quiet", name), os.Remove(unit), command("systemctl", "daemon-reload"), removePrograms(y.Places()))
}
