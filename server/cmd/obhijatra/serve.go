// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package main

import (
	"cmp"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"runtime/debug"
	"strconv"
	"sync"
	"time"

	"golang.org/x/crypto/acme/autocert"

	"github.com/obhijatra/obhijatra/server/internal/backup"
	"github.com/obhijatra/obhijatra/server/internal/data"
	"github.com/obhijatra/obhijatra/server/internal/entities"
	"github.com/obhijatra/obhijatra/server/internal/forms"
	"github.com/obhijatra/obhijatra/server/internal/hooks"
	"github.com/obhijatra/obhijatra/server/internal/httpapi"
	"github.com/obhijatra/obhijatra/server/internal/live"
	"github.com/obhijatra/obhijatra/server/internal/logfile"
	"github.com/obhijatra/obhijatra/server/internal/office"
	"github.com/obhijatra/obhijatra/server/internal/openrosa"
	"github.com/obhijatra/obhijatra/server/internal/ops"
	"github.com/obhijatra/obhijatra/server/internal/osp"
	"github.com/obhijatra/obhijatra/server/internal/people"
	"github.com/obhijatra/obhijatra/server/internal/running"
	"github.com/obhijatra/obhijatra/server/internal/service"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/webui"
)

// onlyHere is where the server listens if nobody says anything else.
const onlyHere = "127.0.0.1:8080"

// serving is what serve is told besides where the data is.
type serving struct {
	listen, domain, cert, key, officePage, log string

	office          office.Names
	proxy, insecure bool
	proxies         addresses
	most, crowd     int
	noBackup        bool
}

// serveFlags are the options of serve, and of install, which keeps them for serve.
func serveFlags(name string) (*flag.FlagSet, *site.Config, *serving) {
	f, c := siteFlags(name)
	o := &serving{}
	f.StringVar(&o.listen, "listen", env("OBHIJATRA_LISTEN", onlyHere), "address to listen on (OBHIJATRA_LISTEN)")
	f.StringVar(&o.domain, "domain", env("OBHIJATRA_DOMAIN", ""), "domain name; gets a free certificate and serves https on port 443 (OBHIJATRA_DOMAIN)")
	f.Var(&o.office, "office", "for an office without internet: the address of this computer there, such as 192.168.1.10, and names if it has any, with commas. The server makes a certificate that people install once, and serves https on port 443 (OBHIJATRA_OFFICE)")
	f.StringVar(&o.officePage, "office-page", env("OBHIJATRA_OFFICE_PAGE", ":80"), "with --office: where, without encryption, a page explains how to install the certificate; \"off\" for no such page (OBHIJATRA_OFFICE_PAGE)")
	f.StringVar(&o.log, "log", env("OBHIJATRA_LOG", ""), "file for the log, which never grows beyond 50 MB; empty for the terminal or what the system does with it (OBHIJATRA_LOG)")
	f.StringVar(&o.cert, "tls-cert", env("OBHIJATRA_TLS_CERT", ""), "certificate file, if you have your own (OBHIJATRA_TLS_CERT)")
	f.StringVar(&o.key, "tls-key", env("OBHIJATRA_TLS_KEY", ""), "key file of that certificate (OBHIJATRA_TLS_KEY)")
	f.BoolVar(&o.proxy, "behind-proxy", env("OBHIJATRA_BEHIND_PROXY", "") == "1", "a proxy in front encrypts, and sends X-Forwarded-For and X-Forwarded-Proto (OBHIJATRA_BEHIND_PROXY=1)")
	f.Var(&o.proxies, "proxy-address", "address or network of that proxy, if it is on another computer; several with commas or by repeating the option (OBHIJATRA_PROXY_ADDRESS)")
	f.BoolVar(&o.insecure, "insecure-http", env("OBHIJATRA_INSECURE_HTTP", "") == "1", "let other computers connect without encryption; anyone on the network can then read passwords and answers (OBHIJATRA_INSECURE_HTTP=1)")
	number := func(name string, usual int) int {
		n, err := strconv.Atoi(env(name, strconv.Itoa(usual)))
		if err != nil {
			return 0 // refused with a message, as in siteFlags
		}
		return n
	}
	f.IntVar(&o.most, "max-connections", number("OBHIJATRA_MAX_CONNECTIONS", 4096), "connections open at the same time; one address gets at most a quarter of them (OBHIJATRA_MAX_CONNECTIONS)")
	f.IntVar(&o.crowd, "live-people", number("OBHIJATRA_LIVE_PEOPLE", live.DefaultMost), "participants in one live session at most (OBHIJATRA_LIVE_PEOPLE)")
	f.BoolVar(&o.noBackup, "update-without-backup", env("OBHIJATRA_UPDATE_WITHOUT_BACKUP", "") == "1", "when this version uses the data for the first time, do not copy the database first. Only for when there is no room for that: there is then no way back to the version before")
	return f, c, o
}

// check finds what is wrong with the options as far as that can be seen without using them, and fills in what
// follows from them.
func (o *serving) check(c *site.Config) error {
	if o.most < 16 {
		return errors.New("-max-connections (OBHIJATRA_MAX_CONNECTIONS) must be at least 16")
	}
	if o.crowd < 1 {
		return errors.New("-live-people (OBHIJATRA_LIVE_PEOPLE) must be at least 1")
	}
	if err := checkURL(c.PublicURL, o.insecure); err != nil {
		return err
	}
	if e := env("OBHIJATRA_PROXY_ADDRESS", ""); len(o.proxies) == 0 && e != "" {
		if err := o.proxies.Set(e); err != nil {
			return fmt.Errorf("OBHIJATRA_PROXY_ADDRESS: %w", err)
		}
	}
	if e := env("OBHIJATRA_OFFICE", ""); len(o.office) == 0 && e != "" {
		names, err := office.ReadNames(e)
		if err != nil {
			return fmt.Errorf("OBHIJATRA_OFFICE: %w", err)
		}
		o.office = names
	}
	if len(o.proxies) > 0 && !o.proxy {
		return errors.New("--proxy-address only means something together with --behind-proxy")
	}
	if (o.cert == "") != (o.key == "") {
		return errors.New("--tls-cert and --tls-key belong together")
	}
	ways := 0
	for _, chosen := range []bool{o.domain != "", len(o.office) > 0, o.cert != "", o.proxy} {
		if chosen {
			ways++
		}
	}
	if ways > 1 {
		return errors.New("--domain, --office, --tls-cert and --behind-proxy are different ways to encrypt; choose one")
	}
	switch {
	case o.domain != "":
		o.listen = ":443"
		c.PublicURL = cmp.Or(c.PublicURL, "https://"+o.domain)
	case len(o.office) > 0:
		if o.listen == onlyHere {
			o.listen = ":443"
		}
		_, port, err := net.SplitHostPort(o.listen)
		if err != nil {
			return fmt.Errorf("-listen (OBHIJATRA_LISTEN): %w", err)
		}
		c.PublicURL = cmp.Or(c.PublicURL, o.office.Address(port))
	}
	return nil
}

// second is where the server also listens, without encryption: to prove a domain and send people on to https,
// or to explain an office's certificate.
func (o *serving) second() string {
	switch {
	case o.domain != "":
		return ":80"
	case len(o.office) > 0 && o.officePage != "off":
		return cmp.Or(o.officePage, ":80")
	}
	return ""
}

// encrypts says whether what goes over the network can be read there.
func (o *serving) encrypts() bool {
	return o.domain != "" || len(o.office) > 0 || o.cert != "" || o.proxy
}

// doors are the ports of the server.
type doors struct{ main, second net.Listener }

func (d *doors) Close() {
	if d.main != nil {
		_ = d.main.Close()
	}
	if d.second != nil {
		_ = d.second.Close()
	}
}

// usual says whether the second one is where a browser looks if somebody types no https:// in front of an address.
func (d *doors) usual() bool {
	if d.second == nil {
		return false
	}
	at, _ := d.second.Addr().(*net.TCPAddr)
	return at != nil && at.Port == 80
}

// open takes the ports. It comes first, because only an administrator may have those under 1024.
func (o *serving) open(ctx context.Context) (*doors, error) {
	d := &doors{}
	var err error
	if d.main, err = (&net.ListenConfig{}).Listen(ctx, "tcp", o.listen); err != nil {
		return d, taken(err, o.listen, o.domain == "", "--listen")
	}
	if !o.encrypts() && !o.insecure && reachable(d.main) {
		return d, fmt.Errorf("other computers can reach %s, and without encryption anyone on the network can read passwords and answers. "+
			"Use --domain, --office or --tls-cert, or --behind-proxy if a web server in front encrypts (server/README.md says how), or accept the risk with --insecure-http", o.listen)
	}
	if at := o.second(); at != "" {
		if d.second, err = (&net.ListenConfig{}).Listen(ctx, "tcp", at); err != nil {
			return d, taken(err, at, o.domain == "", "--office-page")
		}
	}
	return d, nil
}

// taken says what to do if another program has the port. With a domain it has to be this one.
func taken(err error, at string, any bool, option string) error {
	_, port, err2 := net.SplitHostPort(at)
	if err2 != nil || !service.Taken(err) {
		return err
	}
	or := ""
	if any {
		or = fmt.Sprintf(", or choose another port for this server with %s", option)
	}
	return fmt.Errorf("another program on this computer has the port %s already, often another web server. End that program%s. The system says: %w", port, or, err)
}

// reachable asks the listener, not the option: names and ":8080" show only there whom they let in.
func reachable(l net.Listener) bool {
	at, _ := l.Addr().(*net.TCPAddr)
	return at == nil || !at.IP.IsLoopback()
}

func serve(ctx context.Context, args []string) (err error) {
	f, c, o := serveFlags("serve")
	if err := f.Parse(args); err != nil {
		return err
	}
	if f.NArg() != 0 {
		return errors.New("usage: obhijatra serve [options]")
	}
	if err := o.check(c); err != nil {
		return err
	}
	d, listening := o.open(ctx)
	defer d.Close()
	if _, err := os.Stat(c.Data); err != nil && listening != nil {
		return listening // and leave nothing behind
	}
	if err := asOwner(c); err != nil {
		return errors.Join(listening, err)
	}
	if o.log != "" {
		stopLog, err2 := logTo(o.log)
		if err2 != nil {
			return err2
		}
		defer stopLog()
		defer func() {
			if err != nil {
				slog.Error("the server has ended", "error", err)
			}
		}()
	}
	lock, err := c.Lock()
	if err != nil {
		return cmp.Or(listening, err)
	}
	defer lock.Close()
	c.Locked = true
	note := running.Begin(c.Data, site.Version)
	defer func() { note.End(err) }()
	// Whoever stops a server that is still starting wants that, and it is no fault that somebody has to hear of.
	asked, started := ctx, false
	defer func() {
		if !started && asked.Err() != nil {
			slog.Info("stopped while it was starting", "error", err)
			err = nil
		}
	}()
	if listening != nil {
		return listening
	}
	if o.noBackup {
		c.BeforeUpdate = nil
	}
	s, err := site.Open(ctx, *c)
	if err != nil {
		return err
	}
	defer s.Close()
	_ = s.Room() // the log tells the operator if there is too little
	if !o.encrypts() && reachable(d.main) {
		s.Log.Warn("connections are not encrypted: anyone on the network can read passwords and answers", "option", "--insecure-http")
	}
	if o.proxy && len(o.proxies) == 0 {
		o.proxies = httpapi.Loopback
		if reachable(d.main) {
			s.Log.Warn("other computers can reach this port, but only a proxy on this computer is believed; everyone else must come over https. "+
				"If the proxy is on another computer, name it, and let nobody but the proxy reach the port", "option", "--proxy-address")
		}
	}
	devices := osp.New(s, forms.Service{Site: s}, data.New(s), entities.Service{Site: s})
	if err := devices.Start(ctx); err != nil {
		return err
	}
	apps, err := openrosa.New(s, data.New(s))
	if err != nil {
		return err
	}
	audience := live.New(s)
	audience.Most = o.crowd
	backups := backup.New(s)
	chores := ops.New(s.Clock, s.Log, ops.Jobs(s, devices.Clean, audience.Clean))
	w := &web{site: s, options: o, doors: d, trouble: note.Trouble, hangUp: audience.Stop}
	if err := w.encrypt(ctx); err != nil {
		return err
	}
	s.Spelled = w.tls != nil && !d.usual()
	if err := s.Announce(ctx, w.made...); err != nil {
		return err
	}
	stopMail := func() {}
	h := buildHandler(s, devices, apps, audience, func(api *httpapi.API) {
		stopMail = api.Mail.Stop
		api.Backups, api.Chores, api.TrustProxy, api.Proxies = backups, chores, o.proxy, o.proxies
		if w.office != nil {
			api.Office = func() httpapi.OfficeOut {
				out := *w.office
				out.Elsewhere = elsewhere(o.office)
				return out
			}
		}
		if w.watched != nil {
			api.Certificate = w.watched.about
		}
	})
	defer stopMail()
	if err := announceSetup(ctx, s); err != nil {
		return err
	}

	ctx, stopCleaning := context.WithCancel(ctx)
	var cleaning sync.WaitGroup
	cleaning.Go(func() { chores.Run(ctx) })
	cleaning.Go(func() { backups.Run(ctx) })
	cleaning.Go(func() { hooks.New(s).Run(ctx) })
	cleaning.Go(func() {
		for {
			note.Worries(worries(ctx, s))
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Minute):
			}
		}
	})
	// Before the database is closed.
	defer cleaning.Wait()
	defer stopCleaning()
	return w.run(ctx, h, func(address string) {
		started = true
		s.Log.Info("ready", "address", cmp.Or(w.shown, address))
		state := running.State{Listens: address, Address: c.PublicURL, Proxied: o.proxy}
		if w.office != nil {
			state.Office = &running.Office{At: o.office[0], Page: w.office.Page, Fingerprint: w.office.Fingerprint, Thumbprint: w.office.Thumbprint}
			if elsewhere(o.office) {
				s.Log.Warn("this computer does not have the address that people are given, so nobody can open the website there. "+
					"Give the computer this address again in the router, or name the right one", "address", o.office[0], "option", "--office")
			}
		}
		note.Ready(state)
	})
}

// elsewhere says that this computer does not have the address that people are given: the router gave it another, or
// somebody made a mistake when typing. A container has addresses of its own.
func elsewhere(names office.Names) bool {
	return os.Getenv("OBHIJATRA_CONTAINER") == "" && !names.Here()
}

// aboutBackups are the words of the command status for what is wrong with them.
var aboutBackups = map[string]string{
	"none":    "people have given answers here, and no backup is made, because nobody has chosen a code for the backups. Choose one on the website, under Server",
	"failed":  "the last backup did not work. The website says why, under Server",
	"old":     "there has been no good backup for too long. Look on the website, under Server",
	"missing": "photos or other files are missing in the last backup. Look on the website, under Server",
}

// worries are what somebody who looks after the server has to do something about, although people can work with it.
func worries(ctx context.Context, s *site.Site) []string {
	var out []string
	if s.Room() != nil {
		out = append(out, "the disk with the data is nearly full, so nothing more is taken in from phones, and no uploads or imports. Make room on it")
	}
	var why string
	err := s.DB.Read(ctx, func(t *store.Tx) error {
		p, err := backup.ReadPlan(t)
		if err == nil {
			why, err = p.Worry(t, s.Clock())
		}
		return err
	})
	if about := aboutBackups[why]; err == nil && about != "" {
		out = append(out, about)
	}
	return out
}

// logTo sends the log to a file until the result is called.
func logTo(name string) (func(), error) {
	l, err := logfile.Open(name)
	if err != nil {
		return nil, err
	}
	was := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(l, nil)))
	// What Go says when the program breaks goes past the log.
	if f, err := os.OpenFile(name+".crash", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600); err == nil {
		_ = debug.SetCrashOutput(f, debug.CrashOptions{})
		_ = f.Close()
	}
	return func() {
		slog.SetDefault(was)
		_ = debug.SetCrashOutput(nil, debug.CrashOptions{})
		_ = l.Close()
	}, nil
}

// web is the server on the network.
type web struct {
	site    *site.Site
	options *serving
	doors   *doors
	tls     *tls.Config  // nil without encryption
	plain   http.Handler // for the second port
	shown   string       // the address for people, if it is not where the server listens
	office  *httpapi.OfficeOut
	made    [][]byte // the authorities that the server made itself
	watched *watched // which certificate it is, or nil without one of our own
	trouble func(string)
	hangUp  func() // ends what pages follow, or the server would wait for them when it stops
}

// encrypt gets the certificate ready that the options ask for.
func (w *web) encrypt(ctx context.Context) error {
	o := w.options
	w.watched = &watched{clock: w.site.Clock, renews: o.cert == "", domain: o.domain, log: w.site.Log, tell: w.trouble}
	switch {
	case o.domain != "":
		m := &autocert.Manager{Prompt: autocert.AcceptTOS, HostPolicy: autocert.HostWhitelist(o.domain), Cache: w.site.Certificates()}
		w.tls, w.plain, w.shown = m.TLSConfig(), m.HTTPHandler(nil), "https://"+o.domain
	case len(o.office) > 0:
		a, err := office.Open(ctx, w.site.Authority(), o.office, w.site.Clock)
		if err != nil {
			return err
		}
		w.tls, w.shown = a.TLSConfig(), w.site.Config.PublicURL
		w.made = append(w.made, a.Certificate())
		i := a.Info()
		w.office = &httpapi.OfficeOut{Name: i.Name, Fingerprint: i.Fingerprint, Thumbprint: i.Thumbprint, Until: i.Until}
		if o.second() == "" {
			break
		}
		if _, port, err := net.SplitHostPort(o.second()); err == nil {
			w.office.Page = o.office.Page(port)
		}
		about, err := json.Marshal(map[string]string{"address": w.shown, "name": i.Name})
		if err != nil {
			return err
		}
		w.plain = webui.Office(w.shown, about, a.Certificate())
	case o.cert != "":
		files := &ownFiles{cert: o.cert, key: o.key, log: w.site.Log}
		if err := files.load(); err != nil {
			return err
		}
		w.tls = &tls.Config{MinVersion: tls.VersionTLS12, GetCertificate: files.certificate}
	default:
		w.watched = nil
		return nil
	}
	w.tls.GetCertificate = w.watched.watch(w.tls.GetCertificate)
	return nil
}

// run answers until the context ends.
func (w *web) run(ctx context.Context, h http.Handler, ready func(address string)) error {
	most, each := w.options.most, w.options.most/4
	srv := webServer(h, w.site.Log)
	srv.TLSConfig = w.tls
	srv.RegisterOnShutdown(w.hangUp)
	main := limited(w.doors.main, most, each, w.options.proxies...)
	errs := make(chan error, 2)
	var second *http.Server
	if w.doors.second != nil && w.plain != nil {
		second = &http.Server{Handler: w.plain, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 10 * time.Second, ErrorLog: srv.ErrorLog}
		go func() { errs <- second.Serve(limited(w.doors.second, most, each)) }()
	}
	if w.tls != nil {
		go func() { errs <- srv.ServeTLS(main, "", "") }()
		ready("https://" + main.Addr().String())
	} else {
		go func() { errs <- srv.Serve(main) }()
		ready(httpapi.PlainAddress(main.Addr().String()))
	}
	select {
	case err := <-errs:
		return err
	case <-ctx.Done():
	}
	w.site.Log.Info("stopping")
	//nolint:contextcheck // the parent context is already over
	stopCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if second != nil {
		_ = second.Shutdown(stopCtx)
	}
	return srv.Shutdown(stopCtx)
}

// buildHandler joins the parts of the server.
func buildHandler(s *site.Site, devices *osp.Server, apps *openrosa.Server, audience *live.Service, with func(*httpapi.API)) http.Handler {
	api := httpapi.NewWith(s, audience)
	with(api)
	devices.TrustProxy, apps.TrustProxy, audience.TrustProxy = api.TrustProxy, api.TrustProxy, api.TrustProxy
	return api.Handler(map[string]http.Handler{
		"/osp/": devices, openrosa.Path + "/": apps, "/live/v1/": audience.Handler(), "/public/v1/": api.Links.Handler(),
	})
}

func announceSetup(ctx context.Context, s *site.Site) error {
	p := people.Service{Site: s}
	need, err := p.SetupNeeded(ctx)
	if err != nil || !need {
		return err
	}
	code, err := p.SetupCode(ctx)
	if err != nil {
		return err
	}
	s.Log.Info("this server is new: open it in a browser and enter this code to set it up", "code", code[:5]+"-"+code[5:])
	return nil
}
