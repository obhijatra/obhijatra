// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package office

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/acme/autocert"
)

type memory map[string][]byte

func (m memory) Get(_ context.Context, name string) ([]byte, error) {
	if b, ok := m[name]; ok {
		return b, nil
	}
	return nil, autocert.ErrCacheMiss
}
func (m memory) Put(_ context.Context, name string, b []byte) error { m[name] = b; return nil }
func (m memory) Delete(_ context.Context, name string) error        { delete(m, name); return nil }

func open(t *testing.T, m memory, names string, now *time.Time) *Authority {
	t.Helper()
	n, err := ReadNames(names)
	if err != nil {
		t.Fatal(err)
	}
	a, err := Open(t.Context(), m, n, func() time.Time { return *now })
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// trusts checks what the server shows as an Android phone does on which somebody installed the certificate: the
// limits in that one do not count, only those in the certificates that the server sends.
func trusts(installed []byte, shown *tls.Certificate, name string, now time.Time) error {
	root, err := x509.ParseCertificate(installed)
	if err != nil {
		return err
	}
	root.PermittedDNSDomains, root.PermittedIPRanges = nil, nil
	roots, between := x509.NewCertPool(), x509.NewCertPool()
	roots.AddCert(root)
	for _, der := range shown.Certificate[1:] {
		c, err := x509.ParseCertificate(der)
		if err != nil {
			return err
		}
		between.AddCert(c)
	}
	_, err = shown.Leaf.Verify(x509.VerifyOptions{Roots: roots, Intermediates: between, DNSName: name, CurrentTime: now})
	return err
}

func TestReadNames(t *testing.T) {
	n, err := ReadNames(" 192.168.1.10, Survey.LAN,fd00::5")
	if err != nil || !slices.Equal(n, Names{"192.168.1.10", "survey.lan", "fd00::5"}) {
		t.Fatal(n, err)
	}
	if a := n.Address("443"); a != "https://192.168.1.10" {
		t.Error(a)
	}
	if a := (Names{"fd00::5"}).Address("8443"); a != "https://[fd00::5]:8443" {
		t.Error(a)
	}
	for _, bad := range []string{"", "8.8.8.8", "https://survey.lan", "a b", "survey..lan", "-x.lan", "*.lan", "192.168.1.10:443", "2001:db8::1",
		"192.168.1.300", "192.168.1", "1921.68.1.10", "192.168.01.10", "survey.0x1", "cloud", "office", "survey.example.org", "survey.office"} {
		if n, err := ReadNames(bad); err == nil {
			t.Errorf("%q: %v", bad, n)
		}
	}
}

func TestPhonesTrustTheServerForYears(t *testing.T) {
	now := time.Date(2027, 1, 5, 9, 0, 0, 0, time.UTC)
	m := memory{}
	a := open(t, m, "192.168.1.10,survey.lan", &now)
	installed := a.Certificate()
	first := a.Info()
	if first.Address != "https://192.168.1.10" || first.Name != "Obhijatra 192.168.1.10" || len(first.Fingerprint) != 95 || first.Until != now.AddDate(20, 0, 0).UnixMilli() {
		t.Errorf("%+v", first)
	}
	for _, name := range []string{"192.168.1.10", "survey.lan", "localhost", "127.0.0.1", "::1"} {
		c, err := a.certificate(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := trusts(installed, c, name, now); err != nil {
			t.Error(name, err)
		}
		if d := c.Leaf.NotAfter.Sub(c.Leaf.NotBefore); d > 825*24*time.Hour {
			t.Error("Apple's devices refuse this:", d)
		}
	}
	was, _ := a.certificate("")
	if again, _ := a.certificate("survey.lan"); again != was {
		t.Error("a new certificate for no reason")
	}
	if other, _ := a.certificate("example.org"); other != was {
		t.Error("a new certificate for a name that is not the server's")
	}

	// Without a restart it gets a new one in time, also after the clock jumped.
	for range 12 {
		now = now.Add(399 * 24 * time.Hour)
		c, err := a.certificate("192.168.1.10")
		if err != nil {
			t.Fatal(err)
		}
		if err := trusts(installed, c, "192.168.1.10", now); err != nil {
			t.Fatal(now, err)
		}
		// A phone whose clock is right, while the server's is more than a year behind.
		if err := trusts(installed, c, "192.168.1.10", now.Add(399*24*time.Hour)); err != nil {
			t.Fatal(now, err)
		}
	}
	now = now.Add(-4000 * 24 * time.Hour)
	if c, err := a.certificate(""); err != nil || trusts(installed, c, "survey.lan", now) != nil {
		t.Error("a clock that was put back:", err)
	}

	// After a restart, also under another name, phones still trust it.
	b := open(t, m, "10.0.0.7,data.survey.lan", &now)
	if got := b.Info(); got.Fingerprint != first.Fingerprint || got.Address != "https://10.0.0.7" {
		t.Errorf("%+v", got)
	}
	c, _ := b.certificate("data.survey.lan")
	if err := trusts(installed, c, "data.survey.lan", now); err != nil {
		t.Error(err)
	}
}

// A computer that has just been switched on can think that it is 1970.
func TestWithoutAClock(t *testing.T) {
	now := time.Unix(5, 0)
	a := open(t, memory{}, "192.168.1.10", &now)
	c, err := a.certificate("")
	if err != nil {
		t.Fatal(err)
	}
	if err := trusts(a.Certificate(), c, "192.168.1.10", time.Date(2027, 6, 1, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Error(err)
	}
}

// Someone who stole everything that the server has gets nowhere with it outside the office.
func TestOnlyForTheOffice(t *testing.T) {
	now := time.Date(2027, 1, 5, 9, 0, 0, 0, time.UTC)
	a := open(t, memory{}, "192.168.1.10", &now)
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	for name, good := range map[string]bool{
		"192.168.1.99": true, "other.lan": true, "bank.example.org": false, "lan.example.org": false, "8.8.8.8": false, "2001:db8::1": false,
	} {
		about := &x509.Certificate{NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
		if ip := net.ParseIP(name); ip != nil {
			about.IPAddresses = []net.IP{ip}
		} else {
			about.DNSNames = []string{name}
		}
		der, err := x509.CreateCertificate(rand.Reader, about, a.cert, key.Public(), a.key)
		if err != nil {
			t.Fatal(err)
		}
		leaf, err := x509.ParseCertificate(der)
		if err != nil {
			t.Fatal(err)
		}
		err = trusts(a.Certificate(), &tls.Certificate{Certificate: [][]byte{der, a.cert.Raw}, Leaf: leaf}, name, now)
		var invalid x509.CertificateInvalidError
		if good && err != nil || !good && (!errors.As(err, &invalid) || invalid.Reason != x509.CANotAuthorizedForThisName) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// Nor can they sign as the certificate that people installed.
	if key := a.key.Public().(*ecdsa.PublicKey); key.Equal(a.root.PublicKey) {
		t.Error("the server kept the key of what people install")
	}
}

// Whatever a computer is called, the authority does not speak for the names on the internet that end like that.
func TestTheNameOfTheComputer(t *testing.T) {
	now := time.Date(2027, 1, 5, 9, 0, 0, 0, time.UTC)
	a := open(t, memory{}, "192.168.1.10", &now)
	for _, c := range []*x509.Certificate{a.root, a.cert} {
		if !slices.Equal(c.PermittedDNSDomains, endings) || len(c.PermittedIPRanges) != len(private) {
			t.Error(c.Subject, c.PermittedDNSDomains, c.PermittedIPRanges)
		}
	}
	c, err := a.certificate("")
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range c.Leaf.DNSNames {
		if !onlyHere(n) {
			t.Error(n)
		}
	}
}

// A clock can also be ahead, until somebody puts it right.
func TestTheClockWasAhead(t *testing.T) {
	now := time.Date(2028, 1, 5, 9, 0, 0, 0, time.UTC)
	a := open(t, memory{}, "192.168.1.10", &now)
	if _, err := a.certificate(""); err != nil {
		t.Fatal(err)
	}
	now = now.AddDate(-1, 0, 0)
	c, err := a.certificate("")
	if err != nil {
		t.Fatal(err)
	}
	if err := trusts(a.Certificate(), c, "192.168.1.10", now); err != nil {
		t.Error(err)
	}
}

// With a new authority in place of a damaged one, every phone would refuse the server.
func TestDamaged(t *testing.T) {
	now := time.Date(2027, 1, 5, 9, 0, 0, 0, time.UTC)
	m := memory{}
	open(t, m, "192.168.1.10", &now)
	whole := m[entry]
	for _, damaged := range [][]byte{{}, whole[:len(whole)/2], whole[:len(whole)-40]} {
		m[entry] = damaged
		if _, err := Open(t.Context(), m, Names{"192.168.1.10"}, func() time.Time { return now }); err == nil || !strings.Contains(err.Error(), "backup") {
			t.Error(err)
		}
		if !slices.Equal(m[entry], damaged) {
			t.Error("the file was replaced")
		}
	}
}

func TestHere(t *testing.T) {
	if !(Names{"127.0.0.1"}).Here() || !(Names{"survey.lan"}).Here() {
		t.Error("this computer is here")
	}
	if (Names{"10.99.99.99"}).Here() {
		t.Error("an address that this computer does not have")
	}
}

func TestTheAddressChanges(t *testing.T) {
	now := time.Date(2027, 1, 5, 9, 0, 0, 0, time.UTC)
	a := open(t, memory{}, "192.168.1.10", &now)
	at := []netip.Addr{netip.MustParseAddr("192.168.1.10")}
	a.addresses = func() []netip.Addr { return at }
	was, _ := a.certificate("192.168.1.10")
	if c, _ := a.certificate("192.168.1.77"); c != was {
		t.Error("a certificate for an address that is not this computer's")
	}
	at[0] = netip.MustParseAddr("192.168.1.77")
	c, _ := a.certificate("192.168.1.77")
	if err := trusts(a.Certificate(), c, "192.168.1.77", now); err != nil {
		t.Error(err)
	}
}

func TestOverTheNetwork(t *testing.T) {
	a := open(t, memory{}, "192.168.1.10", new(time.Now()))
	l, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{ReadHeaderTimeout: time.Second, TLSConfig: a.TLSConfig(),
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, r.Proto) })}
	go func() { _ = srv.ServeTLS(l, "", "") }()
	defer srv.Close()
	ca, err := x509.ParseCertificate(a.Certificate())
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(ca)
	_, port, _ := net.SplitHostPort(l.Addr().String())
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots}, ForceAttemptHTTP2: true}}
	for _, host := range []string{"127.0.0.1", "localhost"} {
		req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://"+net.JoinHostPort(host, port), nil)
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(res.Body)
		_ = res.Body.Close()
		if !strings.HasPrefix(string(b), "HTTP/2") {
			t.Error(string(b))
		}
	}
}
