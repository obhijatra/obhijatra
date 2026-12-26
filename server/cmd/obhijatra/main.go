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
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/crypto/acme/autocert"

	"github.com/obhijatra/obhijatra/server/internal/httpapi"
	"github.com/obhijatra/obhijatra/server/internal/people"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

const usage = `Obhijatra server

Usage: obhijatra <command> [options]

Commands:
  serve       run the server
  setup-code  show a new code for setting up the first owner
  reset-link  make a link with which someone chooses a new password
  version     show the version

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
	case "version", "--version", "-v":
		_, err := fmt.Fprintln(out, "obhijatra", site.Version)
		return err
	case "help", "--help", "-h":
		_, err := fmt.Fprint(out, usage)
		return err
	}
	return fmt.Errorf("unknown command %q; run obhijatra help", args[0])
}

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

// siteFlags are the options every command that opens the data needs.
func siteFlags(name string) (*flag.FlagSet, *site.Config) {
	f := flag.NewFlagSet(name, flag.ContinueOnError)
	c := &site.Config{}
	conf, err := os.UserConfigDir()
	if err != nil {
		conf = "."
	}
	f.StringVar(&c.Data, "data", env("OBHIJATRA_DATA", "obhijatra-data"), "folder for the database and files (OBHIJATRA_DATA)")
	f.StringVar(&c.KeyFile, "keys", env("OBHIJATRA_KEYS", filepath.Join(conf, "obhijatra", "keys.json")), "key file; keep it apart from the data (OBHIJATRA_KEYS)")
	f.StringVar(&c.DatabaseURL, "database", os.Getenv("OBHIJATRA_DATABASE"), "postgres:// address; empty for the built-in database (OBHIJATRA_DATABASE)")
	most, err := strconv.Atoi(env("OBHIJATRA_DATABASE_CONNECTIONS", "0"))
	if err != nil {
		most = -1 // no number, which opening the database refuses with a message
	}
	f.IntVar(&c.DatabaseConnections, "database-connections", most, "most connections to a postgres:// address, 3 or more; 0 chooses by the number of processors, 18 at most (OBHIJATRA_DATABASE_CONNECTIONS)")
	f.StringVar(&c.PublicURL, "url", os.Getenv("OBHIJATRA_URL"), "address people use, for example https://survey.example.org (OBHIJATRA_URL)")
	return f, c
}

func setupCode(ctx context.Context, out io.Writer, args []string) error {
	f, c := siteFlags("setup-code")
	if err := f.Parse(args); err != nil {
		return err
	}
	s, err := site.Open(ctx, *c)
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
	_, err = fmt.Fprintln(out, code[:5]+"-"+code[5:])
	return err
}

// resetLink is the way back in for someone who is locked out or forgot their password, also when
// nobody else can help them. Whoever can run it on this machine controls the server anyway.
func resetLink(ctx context.Context, out io.Writer, args []string) error {
	f, c := siteFlags("reset-link")
	if err := f.Parse(args); err != nil {
		return err
	}
	if f.NArg() != 1 {
		return errors.New("usage: obhijatra reset-link [options] <e-mail>")
	}
	s, err := site.Open(ctx, *c)
	if err != nil {
		return err
	}
	defer s.Close()
	token, until, err := people.Service{Site: s}.ResetLink(ctx, f.Arg(0))
	switch {
	case errors.Is(err, store.ErrNotFound), errors.Is(err, people.ErrEmail):
		return fmt.Errorf("nobody on this server has the address %s", f.Arg(0))
	case errors.Is(err, people.ErrDisabled):
		return errors.New("this person is switched off; someone who manages people must switch them on first")
	case err != nil:
		return err
	}
	address := strings.TrimRight(cmp.Or(s.Settings().URL, c.PublicURL), "/")
	if address == "" {
		address = "http://localhost:8080"
		defer func() {
			_, _ = fmt.Fprintln(out, "If the server has another address, put that in place of", address)
		}()
	}
	_, err = fmt.Fprintf(out, "%s/welcome#%s\nThe link works once, until %s.\n", address, token, time.UnixMilli(until).Format("2 January 2006, 15:04"))
	return err
}

func serve(ctx context.Context, args []string) error {
	f, c := siteFlags("serve")
	listen := f.String("listen", env("OBHIJATRA_LISTEN", "127.0.0.1:8080"), "address to listen on (OBHIJATRA_LISTEN)")
	domain := f.String("domain", os.Getenv("OBHIJATRA_DOMAIN"), "domain name; gets a free certificate and serves https on port 443 (OBHIJATRA_DOMAIN)")
	cert := f.String("tls-cert", os.Getenv("OBHIJATRA_TLS_CERT"), "certificate file, if you have your own (OBHIJATRA_TLS_CERT)")
	key := f.String("tls-key", os.Getenv("OBHIJATRA_TLS_KEY"), "key file of that certificate (OBHIJATRA_TLS_KEY)")
	proxy := f.Bool("behind-proxy", os.Getenv("OBHIJATRA_BEHIND_PROXY") == "1", "trust X-Forwarded-For and X-Forwarded-Proto from a proxy in front (OBHIJATRA_BEHIND_PROXY=1)")
	insecure := f.Bool("insecure-http", os.Getenv("OBHIJATRA_INSECURE_HTTP") == "1", "let other computers connect without encryption; anyone on the network can then read passwords and answers (OBHIJATRA_INSECURE_HTTP=1)")
	most := f.Int("max-connections", 4096, "connections open at the same time; one address gets at most a quarter of them")
	if err := f.Parse(args); err != nil {
		return err
	}
	if *most < 16 {
		return errors.New("-max-connections must be at least 16")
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
	open := *domain == "" && *cert == "" && !*proxy && (at == nil || !at.IP.IsLoopback())
	if open && !*insecure {
		return fmt.Errorf("other computers can reach %s, and without encryption anyone on the network can read passwords and answers. "+
			"Use --domain, --tls-cert or --behind-proxy (server/README.md says how), or accept the risk with --insecure-http", *listen)
	}
	s, err := site.Open(ctx, *c)
	if err != nil {
		return err
	}
	defer s.Close()
	if open {
		s.Log.Warn("connections are not encrypted: anyone on the network can read passwords and answers", "option", "--insecure-http")
	}
	h := buildHandler(s, *proxy)
	if err := announceSetup(ctx, s); err != nil {
		return err
	}

	srv := &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 64 << 10,
		ErrorLog: slog.NewLogLogger(s.Log.Handler(), slog.LevelDebug)}
	each := *most / 4
	if *proxy {
		each = 0
	}
	l = limited(l, *most, each)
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
		s.Log.Info("ready", "address", "http://"+l.Addr().String())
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
func buildHandler(s *site.Site, behindProxy bool) http.Handler {
	api := httpapi.New(s)
	api.TrustProxy = behindProxy
	return api.Handler(map[string]http.Handler{})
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
