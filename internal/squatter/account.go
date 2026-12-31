// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package squatter

// The relay as the player's account lists it (docs/RELAY.md, "Through your account"): where it can
// be reached, the certificate a browser is shown for its name, and the answer to "may a device
// pair with the passphrase now". The listing itself is made by internal/online.

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/waypointmu/waypointmu/swp/wire"
)

// Address is squatter_address: the host, and optionally the port and path, clients reach this
// relay at.
type Address struct {
	Host string
	Port int // 0: not given
	Path string
}

// ParseAddress reads host[:port][/path], with or without wss:// in front.
func ParseAddress(s string) (Address, error) {
	bad := errors.New("an address is host, host:port or host:port/path, like mush.example.net or 203.0.113.7:10328")
	s = strings.TrimPrefix(strings.TrimSpace(s), "wss://")
	if s == "" || len(s) > 200 || strings.ContainsAny(s, "@?#%\\ ") || strings.Contains(s, "://") {
		return Address{}, bad
	}
	if ip := net.ParseIP(s); ip != nil && ip.To4() == nil {
		s = "[" + s + "]"
	}
	u, err := url.Parse("wss://" + s)
	if err != nil || u.Hostname() == "" {
		return Address{}, bad
	}
	a := Address{Host: strings.ToLower(u.Hostname()), Path: u.Path}
	for _, r := range a.Host {
		if !(r == '.' || r == '-' || r == '_' || r == ':' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9') {
			return Address{}, bad
		}
	}
	for _, r := range a.Path {
		if !(r == '/' || r == '.' || r == '-' || r == '_' || r == '~' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
			return Address{}, bad
		}
	}
	if p := u.Port(); p != "" {
		if a.Port, err = strconv.Atoi(p); err != nil || a.Port < 1 || a.Port > 65535 {
			return Address{}, bad
		}
	}
	if a.Path == "" || a.Path == "/" {
		a.Path = "/tfsp"
	}
	return a, nil
}

func wssURL(host string, port int, path string) string {
	return "wss://" + net.JoinHostPort(host, strconv.Itoa(port)) + path
}

// publicURL is the address clients are told to use: squatter_public_url, else squatter_address
// with, when it names no port, the bound port (a relay serving TLS itself) or 443 (behind a proxy).
// "" when neither is set.
func (c Config) publicURL(bound int) string {
	if c.PublicURL != "" || c.Address == "" {
		return c.PublicURL
	}
	a, err := ParseAddress(c.Address)
	if err != nil {
		return ""
	}
	if a.Port == 0 {
		if a.Port = bound; !c.TLS || bound == 0 {
			a.Port = 443
		}
	}
	return wssURL(a.Host, a.Port, a.Path)
}

func portOf(addr string) int {
	_, p, _ := net.SplitHostPort(addr)
	n, _ := strconv.Atoi(p)
	return n
}

// MaxListed is the most addresses a listing holds.
const MaxListed = 8

// listAddresses is what the account is told. An address the player named is published as named.
// Otherwise only what is private to them: a specific bind address, or with every interface the
// Tailscale and LAN addresses. A public address is never published unasked.
func (c Config) listAddresses(bound int) []string {
	if u := c.publicURL(bound); u != "" {
		return []string{u}
	}
	if !c.TLS || IsLoopback(c.Bind) {
		return nil
	}
	if !anyBind(c.Bind) {
		return []string{wssURL(strings.Trim(c.Bind, "[]"), bound, c.Path())}
	}
	var out []string
	for _, a := range ReachableAddrs() {
		if (a.Kind == "tailscale" || a.Kind == "lan") && len(out) < MaxListed {
			out = append(out, wssURL(a.IP, bound, c.Path()))
		}
	}
	return out
}

// Listing is the running relay as an account would list it.
type Listing struct {
	ID, Name    string
	Addresses   []string // none: there is nothing to publish
	Fingerprint string   // "" without TLS of its own
	Dir         string   // the state folder (the passphrase is there)
}

// Listing is the running relay's, and false when it is not listening. Any goroutine.
func (s *Squatter) Listing() (Listing, bool) {
	s.mu.Lock()
	r, cfg := s.run, s.cfg
	s.mu.Unlock()
	id, _ := s.holderID.Load().(string)
	if r == nil || id == "" {
		return Listing{}, false
	}
	name := strings.TrimSpace(strings.Map(func(c rune) rune {
		if unicode.IsControl(c) {
			return -1
		}
		return c
	}, strings.ToValidUTF8(cfg.Name, "")))
	if n := []rune(name); len(n) > 64 {
		name = string(n[:64])
	}
	if name == "" {
		name = "wpmu"
	}
	return Listing{ID: id, Name: name, Addresses: cfg.listAddresses(portOf(r.addr)), Fingerprint: r.fp, Dir: cfg.Dir}, true
}

// accountPairing is wire.ServerConfig.AccountPairing for a listener of cfg.
func (s *Squatter) accountPairing(cfg Config) func() (wire.AccountPairing, bool) {
	return func() (wire.AccountPairing, bool) {
		if s.account == nil {
			return wire.AccountPairing{}, false
		}
		origin, ok := s.account()
		return wire.AccountPairing{Dir: cfg.Dir, Role: cfg.PairRole, BrowserOrigin: origin}, ok
	}
}

// CheckWebCert loads the certificate of /relay cert and says what a browser would not accept in it
// for host. The error is for a pair that cannot be used at all.
func CheckWebCert(certFile, keyFile, host string, now time.Time) (tls.Certificate, []string, error) {
	cert, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return cert, nil, err
	}
	var problems []string
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		return cert, nil, err
	}
	if net.ParseIP(host) != nil {
		problems = append(problems, "the relay's address is a number: a browser names no certificate for one, so use a host name with /relay address")
	}
	if err := leaf.VerifyHostname(host); err != nil {
		names := slices.Clone(leaf.DNSNames)
		for _, ip := range leaf.IPAddresses {
			names = append(names, ip.String())
		}
		problems = append(problems, fmt.Sprintf("it is not for %s (it names %s)", host, strings.Join(names, ", ")))
	}
	if now.After(leaf.NotAfter) {
		problems = append(problems, "it expired on "+leaf.NotAfter.Format("2006-01-02"))
	}
	if now.Before(leaf.NotBefore) {
		problems = append(problems, "it is not valid before "+leaf.NotBefore.Format("2006-01-02"))
	}
	inter := x509.NewCertPool()
	for _, der := range cert.Certificate[1:] {
		if c, err := x509.ParseCertificate(der); err == nil {
			inter.AddCert(c)
		}
	}
	// judged on a day it is valid, so that this says only whether it is trusted
	if _, err := leaf.Verify(x509.VerifyOptions{Intermediates: inter, CurrentTime: leaf.NotBefore.Add(time.Hour)}); err != nil {
		problems = append(problems, "it does not lead to an authority this computer trusts (self-signed, or the chain file is missing the intermediate certificates)")
	}
	return cert, problems, nil
}

// webCert serves /relay cert to browsers that ask for the relay's name, and reads the files again
// when they change (a renewal).
type webCert struct {
	cert, key, host string

	mu     sync.Mutex
	loaded *tls.Certificate
	stamp  string
	looked time.Time
}

// get is tls.Config.GetCertificate: nil leaves the relay's own certificate, which paired apps pin.
// Apps send no ALPN, browsers always do.
func (w *webCert) get(h *tls.ClientHelloInfo) (*tls.Certificate, error) {
	if !strings.EqualFold(h.ServerName, w.host) || !slices.ContainsFunc(h.SupportedProtos, func(p string) bool { return p == "h2" || p == "http/1.1" }) {
		return nil, nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.loaded == nil || time.Since(w.looked) > 10*time.Second {
		w.looked = time.Now()
		var stamp strings.Builder
		for _, f := range []string{w.cert, w.key} {
			if st, err := os.Stat(f); err == nil {
				fmt.Fprintf(&stamp, "%d/%d ", st.ModTime().UnixNano(), st.Size())
			}
		}
		if s := stamp.String(); w.loaded == nil || s != w.stamp {
			// a pair caught halfway through being replaced does not load: the old one stays
			if c, err := tls.LoadX509KeyPair(w.cert, w.key); err == nil {
				w.loaded, w.stamp = &c, s
			}
		}
	}
	return w.loaded, nil
}

// addWebCert arranges for tcfg to show /relay cert's certificate to browsers.
func addWebCert(tcfg *tls.Config, cfg Config) error {
	if cfg.WebCert == "" && cfg.WebKey == "" {
		return nil
	}
	if cfg.WebCert == "" || cfg.WebKey == "" {
		return fmt.Errorf("%s and %s must be set together", VarWebCert, VarWebKey)
	}
	a, err := ParseAddress(cfg.Address)
	if err != nil {
		return fmt.Errorf("%s needs %s (the name the certificate is for)", VarWebCert, VarAddress)
	}
	if _, err := tls.LoadX509KeyPair(cfg.WebCert, cfg.WebKey); err != nil {
		return fmt.Errorf("%s: %w", VarWebCert, err)
	}
	tcfg.GetCertificate = (&webCert{cert: cfg.WebCert, key: cfg.WebKey, host: a.Host}).get
	return nil
}
