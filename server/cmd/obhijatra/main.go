// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Command obhijatra is the Obhijatra server.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/crypto/acme/autocert"

	"github.com/obhijatra/obhijatra/server/internal/backup"
	"github.com/obhijatra/obhijatra/server/internal/data"
	"github.com/obhijatra/obhijatra/server/internal/entities"
	"github.com/obhijatra/obhijatra/server/internal/forms"
	"github.com/obhijatra/obhijatra/server/internal/httpapi"
	"github.com/obhijatra/obhijatra/server/internal/licences"
	"github.com/obhijatra/obhijatra/server/internal/live"
	"github.com/obhijatra/obhijatra/server/internal/ops"
	"github.com/obhijatra/obhijatra/server/internal/osp"
	"github.com/obhijatra/obhijatra/server/internal/people"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/webui"
)

const usage = `Obhijatra server

Usage: obhijatra <command> [options]

Commands:
  serve               run the server
  setup-code          show a new code for setting up the first owner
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
	if err := run(ctx, os.Stdout, os.Args[1:]); err != nil && !errors.Is(err, flag.ErrHelp) {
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
	case "serve":
		return serve(ctx, args[1:])
	case "setup-code":
		return setupCode(ctx, out, args[1:])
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
	case "version", "--version", "-v":
		_, err := fmt.Fprintln(out, "obhijatra", site.Version)
		return err
	case "licences":
		return showLicences(out)
	case "help", "--help", "-h":
		_, err := fmt.Fprint(out, usage)
		return err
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

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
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
	f.StringVar(&c.Backups, "backups", os.Getenv("OBHIJATRA_BACKUPS"), "folder for backups, best on another disk; empty for the folder obhijatra-backups next to the data (OBHIJATRA_BACKUPS)")
	f.StringVar(&c.DatabaseURL, "database", os.Getenv("OBHIJATRA_DATABASE"), "postgres:// address; empty for the built-in database (OBHIJATRA_DATABASE)")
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
	f.StringVar(&c.PublicURL, "url", os.Getenv("OBHIJATRA_URL"), "address people use, for example https://survey.example.org (OBHIJATRA_URL)")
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
		return errors.New("this person is switched off; someone who manages people must switch them on first")
	case err != nil:
		return err
	}
	address := s.Address()
	if address == "" {
		address = "http://localhost:8080"
		defer func() {
			_, _ = fmt.Fprintln(out, "If the server has another address, put that in place of", address)
		}()
	}
	text := fmt.Sprintf("%s/welcome#%s\nThe link works once, until %s.\n", address, token, time.UnixMilli(until).Format("2 January 2006, 15:04"))
	switch {
	case *drop:
		text += "This person no longer needs their authenticator app to sign in. They can add it again afterwards.\n"
	case asks:
		text += "This person will still be asked for a code from their authenticator app, or a recovery code. If both are lost, run this again with --without-second-step.\n"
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

func serve(ctx context.Context, args []string) error {
	f, c := siteFlags("serve")
	listen := f.String("listen", env("OBHIJATRA_LISTEN", "127.0.0.1:8080"), "address to listen on (OBHIJATRA_LISTEN)")
	domain := f.String("domain", os.Getenv("OBHIJATRA_DOMAIN"), "domain name; gets a free certificate and serves https on port 443 (OBHIJATRA_DOMAIN)")
	cert := f.String("tls-cert", os.Getenv("OBHIJATRA_TLS_CERT"), "certificate file, if you have your own (OBHIJATRA_TLS_CERT)")
	key := f.String("tls-key", os.Getenv("OBHIJATRA_TLS_KEY"), "key file of that certificate (OBHIJATRA_TLS_KEY)")
	proxy := f.Bool("behind-proxy", os.Getenv("OBHIJATRA_BEHIND_PROXY") == "1", "a proxy in front encrypts, and sends X-Forwarded-For and X-Forwarded-Proto (OBHIJATRA_BEHIND_PROXY=1)")
	proxies := addresses{}
	f.Var(&proxies, "proxy-address", "address or network of that proxy, if it is on another computer; several with commas or by repeating the option (OBHIJATRA_PROXY_ADDRESS)")
	insecure := f.Bool("insecure-http", os.Getenv("OBHIJATRA_INSECURE_HTTP") == "1", "let other computers connect without encryption; anyone on the network can then read passwords and answers (OBHIJATRA_INSECURE_HTTP=1)")
	most := f.Int("max-connections", 4096, "connections open at the same time; one address gets at most a quarter of them")
	crowd := f.Int("live-people", live.DefaultMost, "participants in one live session at most")
	noBackup := f.Bool("update-without-backup", false, "when this version uses the data for the first time, do not copy the database first. Only for when there is no room for that: there is then no way back to the version before")
	if err := f.Parse(args); err != nil {
		return err
	}
	if *crowd < 1 {
		return errors.New("-live-people must be at least 1")
	}
	if *most < 16 {
		return errors.New("-max-connections must be at least 16")
	}
	if err := checkURL(c.PublicURL, *insecure); err != nil {
		return err
	}
	if e := os.Getenv("OBHIJATRA_PROXY_ADDRESS"); len(proxies) == 0 && e != "" {
		if err := proxies.Set(e); err != nil {
			return fmt.Errorf("OBHIJATRA_PROXY_ADDRESS: %w", err)
		}
	}
	if len(proxies) > 0 && !*proxy {
		return errors.New("--proxy-address only means something together with --behind-proxy")
	}
	address := *listen
	if *domain != "" {
		address = ":443"
		if c.PublicURL == "" {
			c.PublicURL = "https://" + *domain
		}
	}
	l, err := (&net.ListenConfig{}).Listen(ctx, "tcp", address)
	if err != nil {
		return err
	}
	defer l.Close()
	// Ask the listener, not the option: names and ":8080" show only here whom they let in.
	at, _ := l.Addr().(*net.TCPAddr)
	reachable := at == nil || !at.IP.IsLoopback()
	open := *domain == "" && *cert == "" && !*proxy && reachable
	if open && !*insecure {
		return fmt.Errorf("other computers can reach %s, and without encryption anyone on the network can read passwords and answers. "+
			"Use --domain or --tls-cert, or --behind-proxy if a web server in front encrypts (server/README.md says how), or accept the risk with --insecure-http", *listen)
	}
	lock, err := c.Lock()
	if err != nil {
		return err
	}
	defer lock.Close()
	c.Locked = true
	if *noBackup {
		c.BeforeUpdate = nil
	}
	s, err := site.Open(ctx, *c)
	if err != nil {
		return err
	}
	defer s.Close()
	if err := markOwner(*c); err != nil {
		return err
	}
	_ = s.Room() // the log tells the operator if there is too little
	if open {
		s.Log.Warn("connections are not encrypted: anyone on the network can read passwords and answers", "option", "--insecure-http")
	}
	if *proxy && len(proxies) == 0 {
		proxies = httpapi.Loopback
		if reachable {
			s.Log.Warn("other computers can reach this port, but only a proxy on this computer is believed; everyone else must come over https. "+
				"If the proxy is on another computer, name it, and let nobody but the proxy reach the port", "option", "--proxy-address")
		}
	}
	devices := osp.New(s, forms.Service{Site: s}, data.New(s), entities.Service{Site: s})
	if err := devices.Start(ctx); err != nil {
		return err
	}
	audience := live.New(s)
	audience.Most = *crowd
	backups := backup.New(s)
	chores := ops.New(s.Clock, s.Log, ops.Jobs(s, devices.Clean, audience.Clean))
	h := buildHandler(s, devices, audience, backups, chores, *proxy, proxies)
	if err := announceSetup(ctx, s); err != nil {
		return err
	}

	ctx, stopCleaning := context.WithCancel(ctx)
	var cleaning sync.WaitGroup
	cleaning.Go(func() { chores.Run(ctx) })
	cleaning.Go(func() { backups.Run(ctx) })
	// Before the database is closed.
	defer cleaning.Wait()
	defer stopCleaning()

	srv := webServer(h, s.Log)
	srv.RegisterOnShutdown(audience.Stop) // or the server would wait for pages that follow a session
	each := *most / 4
	l = limited(l, *most, each, proxies...)
	errs := make(chan error, 2)
	var extra *http.Server
	switch {
	case *domain != "":
		m := &autocert.Manager{Prompt: autocert.AcceptTOS, HostPolicy: autocert.HostWhitelist(*domain), Cache: s.Certificates()}
		srv.TLSConfig = m.TLSConfig()
		// Port 80 only proves the domain and sends people on to https.
		l80, err := (&net.ListenConfig{}).Listen(ctx, "tcp", ":80")
		if err != nil {
			return err
		}
		extra = &http.Server{Handler: m.HTTPHandler(nil), ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 10 * time.Second}
		go func() { errs <- extra.Serve(limited(l80, *most, each)) }()
		go func() { errs <- srv.ServeTLS(l, "", "") }()
		s.Log.Info("ready", "address", "https://"+*domain)
	case *cert != "":
		go func() { errs <- srv.ServeTLS(l, *cert, *key) }()
		s.Log.Info("ready", "address", "https://"+l.Addr().String())
	default:
		go func() { errs <- srv.Serve(l) }()
		s.Log.Info("ready", "address", httpapi.PlainAddress(l.Addr().String()))
	}
	select {
	case err := <-errs:
		return err
	case <-ctx.Done():
	}
	s.Log.Info("stopping")
	//nolint:contextcheck // the parent context is already over
	stopCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if extra != nil {
		_ = extra.Shutdown(stopCtx)
	}
	return srv.Shutdown(stopCtx)
}

// buildHandler joins the parts of the server.
func buildHandler(s *site.Site, devices *osp.Server, audience *live.Service, backups *backup.Runner, chores *ops.Scheduler, behindProxy bool, proxies []netip.Prefix) http.Handler {
	api := httpapi.NewWith(s, audience)
	api.Backups, api.Chores = backups, chores
	api.TrustProxy, api.Proxies = behindProxy, proxies
	devices.TrustProxy, audience.TrustProxy = behindProxy, behindProxy
	return api.Handler(map[string]http.Handler{"/osp/": devices, "/live/v1/": audience.Handler()})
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
