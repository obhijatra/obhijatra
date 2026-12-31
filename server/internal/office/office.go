// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Package office encrypts connections where there is no internet, and so nobody who gives out certificates. The
// server makes a certificate authority of its own, once. People install its certificate on their phones and
// computers, once. With it the server makes itself certificates that end after some time, and renews them.
//
// Whoever got hold of its key could pose as other websites to those devices. So there are two certificates. People
// install the first. Its key signs the second and is then thrown away. The second may only speak for addresses in
// private networks and names that exist only there, and it signs what the server shows. One would do if every device
// heeded limits in what people install, but Android does not (Chromium's trust_store_android.cc and Conscrypt's
// TrustManagerImpl.java, read on 31 December 2026).
package office

import (
	"bytes"
	"cmp"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/acme/autocert"

	"github.com/obhijatra/obhijatra/server/internal/clock"
)

const (
	entry = "office" // its name among the certificates
	// Phones do not let anybody replace this certificate unseen, so it has to last.
	years = 20
	// How long the server's own certificate counts, and how long before its end there is a new one. Its key is
	// only in memory, so there is a new one after each start too. A small computer that is switched off every
	// night and never hears the right time falls behind by months, and phones would then see a certificate that
	// has ended. Apple's devices accept 825 days at most (support.apple.com/103769, read on 27 December 2026).
	valid, early = 800 * 24 * time.Hour, 400 * 24 * time.Hour
	// Clocks in an office without internet are never quite right.
	slack = 7 * 24 * time.Hour
)

// Small computers have no clock of their own that goes on without power. This is a time that has passed for sure.
var earliest = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

// The networks that nobody on the internet has, and the ends of names that nobody there can have.
var (
	private = prefixes("10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "169.254.0.0/16", "100.64.0.0/10", "127.0.0.0/8", "fc00::/7", "fe80::/10", "::1/128")
	endings = []string{"local", "lan", "internal", "home.arpa", "localhost"}
)

func prefixes(all ...string) []netip.Prefix {
	out := make([]netip.Prefix, len(all))
	for i, x := range all {
		out[i] = netip.MustParsePrefix(x)
	}
	return out
}

// Private says whether an address is one that only an office or a home has.
func Private(a netip.Addr) bool {
	return slices.ContainsFunc(private, func(p netip.Prefix) bool { return p.Contains(a.Unmap().WithZone("")) })
}

// Names are addresses and names of the server in the office. The first is the one that people are given.
type Names []string

func (n *Names) String() string { return strings.Join(*n, ",") }

// Set reads an option. Nothing means that there is no office.
func (n *Names) Set(text string) (err error) {
	if *n = nil; text != "" {
		*n, err = ReadNames(text)
	}
	return err
}

// ReadNames reads "192.168.1.10, survey.lan".
func ReadNames(text string) (Names, error) {
	var out Names
	for part := range strings.SplitSeq(text, ",") {
		part = strings.ToLower(strings.TrimSpace(part))
		if a, err := netip.ParseAddr(part); err == nil {
			if !Private(a) {
				return nil, fmt.Errorf("%s is an address on the internet. For a server there, use --domain: every phone and browser accepts that by itself", part)
			}
			out = append(out, a.Unmap().String())
			continue
		}
		// Browsers take a name whose end begins with a digit for an address. No real one does.
		if !HostName(part) || strings.Trim(part[strings.LastIndex(part, ".")+1:][:1], "0123456789") == "" {
			return nil, fmt.Errorf("%q is not an address such as 192.168.1.10 or a name such as survey.lan", part)
		}
		// People's phones would believe the server for this name and everything below it. "cloud" and "office" are ends of
		// real names too.
		if !onlyHere(part) {
			return nil, fmt.Errorf("%q could be a name on the internet. In an office without internet the name ends in .lan, .local, .internal or .home.arpa, such as survey.lan. "+
				"For a name of your own on the internet, use --domain, or --tls-cert with a certificate for it", part)
		}
		out = append(out, part)
	}
	return out, nil
}

// HostName says whether this can be the name of a computer.
func HostName(s string) bool {
	for label := range strings.SplitSeq(s, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' ||
			strings.Trim(label, "abcdefghijklmnopqrstuvwxyz0123456789-") != "" {
			return false
		}
	}
	return len(s) <= 253
}

// Address is where people find the server, if it listens on this port.
func (n Names) Address(port string) string { return n.url("https", "443", port) }

// Page is where people without the certificate find a page that explains it, if the server shows it on this port.
func (n Names) Page(port string) string { return n.url("http", "80", port) }

func (n Names) url(scheme, usual, port string) string {
	host := n[0]
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	if port != "" && port != usual {
		host += ":" + port
	}
	return scheme + "://" + host
}

// Authority makes the server's certificates.
type Authority struct {
	names Names
	clock clock.Clock
	root  *x509.Certificate // the one that people install
	cert  *x509.Certificate // the one that may only speak for the office, with its key
	key   *ecdsa.PrivateKey
	// addresses returns those that this computer has now; tests put others in their place.
	addresses func() []netip.Addr

	mu   sync.Mutex
	leaf *tls.Certificate
}

// Open reads the authority from the cache, or makes it.
func Open(ctx context.Context, cache autocert.Cache, names Names, c clock.Clock) (*Authority, error) {
	if len(names) == 0 {
		return nil, errors.New("the office needs an address or a name for the server")
	}
	a := &Authority{names: names, clock: c, addresses: own}
	text, err := cache.Get(ctx, entry)
	if errors.Is(err, autocert.ErrCacheMiss) {
		if text, err = a.create(); err == nil {
			err = cache.Put(ctx, entry, text)
		}
		if err != nil {
			return nil, err
		}
	}
	if err == nil {
		err = a.read(text)
	}
	if err != nil {
		// A new one in its place would shut out every phone and computer, and nobody would know why.
		return nil, fmt.Errorf("the file %q in the folder certificates of the data is damaged: %w. It is in every backup, so put one back. "+
			"Or delete the file to begin with a new certificate, which then has to be installed on every phone and computer again", entry, err)
	}
	return a, nil
}

func (a *Authority) now() time.Time { return time.UnixMilli(max(a.clock.Ms(), earliest.UnixMilli())) }

func (a *Authority) create() ([]byte, error) {
	root := &x509.Certificate{
		// People meet this name in the settings of their phone, years later.
		Subject: pkix.Name{CommonName: "Obhijatra " + a.names[0]},
		// The clock may be ahead today and right tomorrow.
		NotBefore: earliest, NotAfter: a.now().AddDate(years, 0, 0),
		IsCA: true, BasicConstraintsValid: true, MaxPathLen: 1,
		KeyUsage:                    x509.KeyUsageCertSign,
		PermittedDNSDomainsCritical: true, PermittedDNSDomains: endings,
	}
	for _, p := range private {
		root.PermittedIPRanges = append(root.PermittedIPRanges, &net.IPNet{IP: p.Addr().AsSlice(), Mask: net.CIDRMask(p.Bits(), p.Addr().BitLen())})
	}
	first, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader) // nobody ever sees this one again
	if err != nil {
		return nil, err
	}
	rootDER, err := x509.CreateCertificate(rand.Reader, root, root, first.Public(), first)
	if err != nil {
		return nil, err
	}
	if root, err = x509.ParseCertificate(rootDER); err != nil {
		return nil, err
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	limited := &x509.Certificate{
		Subject:   pkix.Name{CommonName: "Obhijatra " + a.names[0] + ", only for this office"},
		NotBefore: root.NotBefore, NotAfter: root.NotAfter,
		IsCA: true, BasicConstraintsValid: true, MaxPathLenZero: true,
		KeyUsage:                    x509.KeyUsageCertSign,
		PermittedDNSDomainsCritical: true, PermittedDNSDomains: endings, PermittedIPRanges: root.PermittedIPRanges,
	}
	limitedDER, err := x509.CreateCertificate(rand.Reader, limited, root, key.Public(), first)
	if err != nil {
		return nil, err
	}
	secret, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, err
	}
	return slices.Concat(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: limitedDER}),
		pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: rootDER}),
		pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: secret})), nil
}

func (a *Authority) read(text []byte) error {
	pair, err := tls.X509KeyPair(text, text)
	if err != nil {
		return err
	}
	key, ok := pair.PrivateKey.(*ecdsa.PrivateKey)
	if !ok || len(pair.Certificate) != 2 {
		return errors.New("it holds something else")
	}
	if a.root, err = x509.ParseCertificate(pair.Certificate[1]); err != nil {
		return err
	}
	a.cert, a.key = pair.Leaf, key
	return a.cert.CheckSignatureFrom(a.root)
}

// onlyHere says whether a name can only be one in an office or a home.
func onlyHere(name string) bool {
	return slices.ContainsFunc(endings, func(d string) bool { return name == d || strings.HasSuffix(name, "."+d) })
}

func covers(name string) bool {
	if ip, err := netip.ParseAddr(name); err == nil {
		return Private(ip)
	}
	return onlyHere(name)
}

// computer returns the names under which this computer may be found without anybody setting one up. Those that
// could be somebody's on the internet are left out later.
func computer() []string {
	name, err := os.Hostname()
	name = strings.ToLower(name)
	if err != nil || !HostName(name) {
		return nil
	}
	short, _, _ := strings.Cut(name, ".")
	return []string{name, short + ".local"}
}

// own returns this computer's addresses in private networks.
func own() []netip.Addr {
	all, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}
	var out []netip.Addr
	for _, x := range all {
		if p, err := netip.ParsePrefix(x.String()); err == nil && Private(p.Addr()) {
			out = append(out, p.Addr().Unmap())
		}
	}
	return out
}

// Here says whether this computer has the address that people are given. Of a name it cannot know.
func (n Names) Here() bool {
	a, err := netip.ParseAddr(n[0])
	return err != nil || slices.Contains(own(), a)
}

// Addresses returns those of this computer under which others in the office may reach it, the likely one first.
func Addresses() []netip.Addr {
	out := slices.DeleteFunc(own(), func(a netip.Addr) bool { return !a.Is4() || a.IsLoopback() || a.IsLinkLocalUnicast() })
	// Programs that run other systems on this computer like to take addresses from 172.16.0.0/12.
	slices.SortStableFunc(out, func(a, b netip.Addr) int {
		virtual := prefixes("172.16.0.0/12")[0]
		rank := func(x netip.Addr) int {
			if virtual.Contains(x) {
				return 1
			}
			return 0
		}
		return cmp.Compare(rank(a), rank(b))
	})
	return out
}

// TLSConfig is for the web server. If the router gives this computer another address, the certificate follows.
func (a *Authority) TLSConfig() *tls.Config {
	return &tls.Config{
		MinVersion: tls.VersionTLS12, NextProtos: []string{"h2", "http/1.1"},
		GetCertificate: func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
			want := strings.ToLower(strings.TrimSuffix(hello.ServerName, "."))
			if want == "" && hello.Conn != nil {
				if at, err := netip.ParseAddrPort(hello.Conn.LocalAddr().String()); err == nil {
					want = at.Addr().Unmap().WithZone("").String()
				}
			}
			return a.certificate(want)
		},
	}
}

// certificate returns one that covers the name if the authority may do so, and one for the usual names otherwise.
func (a *Authority) certificate(want string) (*tls.Certificate, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.now()
	if l := a.leaf; l != nil && now.After(l.Leaf.NotBefore) && now.Before(l.Leaf.NotAfter.Add(-early)) &&
		(want == "" || l.Leaf.VerifyHostname(want) == nil || !covers(want) || !a.mine(want)) {
		return l, nil
	}
	leaf, err := a.issue(now)
	if err == nil {
		a.leaf = leaf
	}
	return a.leaf, err
}

// mine says whether a new certificate would have the name that the present one does not have.
func (a *Authority) mine(want string) bool {
	ip, err := netip.ParseAddr(want)
	return err == nil && slices.Contains(a.addresses(), ip)
}

func (a *Authority) issue(now time.Time) (*tls.Certificate, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	t := &x509.Certificate{
		Subject:   pkix.Name{CommonName: a.names[0]},
		NotBefore: now.Add(-slack), NotAfter: now.Add(valid),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}
	all := append(slices.Clone(a.names), computer()...)
	for _, x := range append(a.addresses(), netip.MustParseAddr("127.0.0.1"), netip.IPv6Loopback()) {
		all = append(all, x.WithZone("").String())
	}
	all = append(all, "localhost")
	seen := map[string]bool{}
	for _, n := range all {
		if seen[n] || !covers(n) {
			continue
		}
		seen[n] = true
		if ip := net.ParseIP(n); ip != nil {
			t.IPAddresses = append(t.IPAddresses, ip)
		} else {
			t.DNSNames = append(t.DNSNames, n)
		}
	}
	der, err := x509.CreateCertificate(rand.Reader, t, a.cert, key.Public(), a.key)
	if err != nil {
		return nil, err
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, err
	}
	return &tls.Certificate{Certificate: [][]byte{der, a.cert.Raw}, PrivateKey: key, Leaf: leaf}, nil
}

// Info is what people need to compare and to know about the certificate that they install.
type Info struct {
	Address     string `json:"address"`
	Name        string `json:"name"`
	Fingerprint string `json:"fingerprint"` // SHA-256, as phones and browsers show it
	Thumbprint  string `json:"thumbprint"`  // SHA-1, which is all that Windows shows
	Until       int64  `json:"until"`
}

// Info describes the certificate.
func (a *Authority) Info() Info {
	return Info{Address: a.names.Address(""), Name: a.root.Subject.CommonName, Fingerprint: Fingerprint(a.root.Raw), Thumbprint: thumbprint(a.root.Raw), Until: a.root.NotAfter.UnixMilli()}
}

// Fingerprint writes the SHA-256 of a certificate as phones and browsers do.
func Fingerprint(der []byte) string {
	sum := sha256.Sum256(der)
	return pairs(sum[:], ":")
}

// thumbprint writes the SHA-1 as Windows does. Nobody can make another certificate with the same one: what is
// broken is that somebody can make two that have one in common.
func thumbprint(der []byte) string {
	sum := sha1.Sum(der)
	return strings.ToLower(pairs(sum[:], ""))
}

func pairs(b []byte, between string) string {
	text := []byte(strings.ToUpper(hex.EncodeToString(b)))
	return string(bytes.Join(slices.Collect(slices.Chunk(text, 2)), []byte(between)))
}

// Certificate is the file to install, as DER.
func (a *Authority) Certificate() []byte { return a.root.Raw }
