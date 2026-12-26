// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Command obhijatra is the Obhijatra server.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"golang.org/x/crypto/acme/autocert"

	"github.com/obhijatra/obhijatra/server/internal/httpapi"
	"github.com/obhijatra/obhijatra/server/internal/people"
	"github.com/obhijatra/obhijatra/server/internal/site"
)

const usage = `Obhijatra server

Usage: obhijatra <command> [options]

Commands:
  serve       run the server
  setup-code  show a new code for setting up the first owner
  version     show the version

Run "obhijatra <command> -h" for the options of a command.
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, "obhijatra:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		fmt.Print(usage)
		return nil
	}
	switch args[0] {
	case "serve":
		return serve(ctx, args[1:])
	case "setup-code":
		return setupCode(ctx, args[1:])
	case "version", "--version", "-v":
		fmt.Println("obhijatra", site.Version)
		return nil
	case "help", "--help", "-h":
		fmt.Print(usage)
		return nil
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
	f.StringVar(&c.PublicURL, "url", os.Getenv("OBHIJATRA_URL"), "address people use, for example https://survey.example.org (OBHIJATRA_URL)")
	return f, c
}

func setupCode(ctx context.Context, args []string) error {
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
		return errors.New("this server already has an owner")
	}
	code, err := p.SetupCode(ctx)
	if err != nil {
		return err
	}
	fmt.Println(code[:5] + "-" + code[5:])
	return nil
}

func serve(ctx context.Context, args []string) error {
	f, c := siteFlags("serve")
	listen := f.String("listen", env("OBHIJATRA_LISTEN", "127.0.0.1:8080"), "address to listen on (OBHIJATRA_LISTEN)")
	domain := f.String("domain", os.Getenv("OBHIJATRA_DOMAIN"), "domain name; gets a free certificate and serves https on port 443 (OBHIJATRA_DOMAIN)")
	cert := f.String("tls-cert", os.Getenv("OBHIJATRA_TLS_CERT"), "certificate file, if you have your own (OBHIJATRA_TLS_CERT)")
	key := f.String("tls-key", os.Getenv("OBHIJATRA_TLS_KEY"), "key file of that certificate (OBHIJATRA_TLS_KEY)")
	proxy := f.Bool("behind-proxy", os.Getenv("OBHIJATRA_BEHIND_PROXY") == "1", "trust X-Forwarded-For and X-Forwarded-Proto from a proxy in front (OBHIJATRA_BEHIND_PROXY=1)")
	if err := f.Parse(args); err != nil {
		return err
	}
	if *domain != "" && c.PublicURL == "" {
		c.PublicURL = "https://" + *domain
	}
	s, err := site.Open(ctx, *c)
	if err != nil {
		return err
	}
	defer s.Close()
	h := buildHandler(s, *proxy)
	if err := announceSetup(ctx, s); err != nil {
		return err
	}

	srv := &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 64 << 10,
		ErrorLog: slog.NewLogLogger(s.Log.Handler(), slog.LevelDebug)}
	errs := make(chan error, 2)
	var extra *http.Server
	switch {
	case *domain != "":
		m := &autocert.Manager{Prompt: autocert.AcceptTOS, HostPolicy: autocert.HostWhitelist(*domain), Cache: autocert.DirCache(filepath.Join(c.Data, "certificates"))}
		srv.Addr, srv.TLSConfig = ":443", m.TLSConfig()
		extra = &http.Server{Addr: ":80", Handler: m.HTTPHandler(nil), ReadHeaderTimeout: 10 * time.Second}
		go func() { errs <- extra.ListenAndServe() }()
		go func() { errs <- srv.ListenAndServeTLS("", "") }()
		s.Log.Info("ready", "address", "https://"+*domain)
	default:
		l, err := (&net.ListenConfig{}).Listen(ctx, "tcp", *listen)
		if err != nil {
			return err
		}
		if *cert != "" {
			go func() { errs <- srv.ServeTLS(l, *cert, *key) }()
			s.Log.Info("ready", "address", "https://"+l.Addr().String())
		} else {
			go func() { errs <- srv.Serve(l) }()
			s.Log.Info("ready", "address", "http://"+l.Addr().String())
		}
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
