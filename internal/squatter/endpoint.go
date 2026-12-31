// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package squatter

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/waypointmu/waypointmu/swp/auth"
	"github.com/waypointmu/waypointmu/swp/tlsutil"
)

// A headless wpmu has no screen for /pair's output. While a squatter listens it publishes where it
// is in its state directory (endpoint.json, 0600), so `wpmu --pair` in another shell can make a
// pairing code for it: the code goes into the same pairing.json the running engine reads on every
// login (swp/auth re-reads it), and the address and fingerprint come from the endpoint file.

// EndpointFile is the endpoint record's name in the squatter's state directory.
const EndpointFile = "endpoint.json"

// Endpoint is what a listening squatter publishes.
type Endpoint struct {
	PID         int       `json:"pid"`
	URL         string    `json:"url"`
	Addr        string    `json:"addr"`
	Fingerprint string    `json:"fingerprint,omitempty"`
	PairRole    string    `json:"pairRole"`
	PairTTL     int       `json:"pairTtl"` // seconds
	Since       time.Time `json:"since"`
}

func writeEndpoint(cfg Config, r *running) {
	ep := Endpoint{PID: os.Getpid(), URL: pairURL(cfg, r.addr), Addr: r.addr, Fingerprint: r.fp, PairRole: cfg.PairRole,
		PairTTL: int(cfg.PairTTL.Seconds()), Since: time.Now().UTC()}
	b, _ := json.MarshalIndent(ep, "", "  ")
	tmp := filepath.Join(cfg.Dir, EndpointFile+".tmp")
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err == nil {
		_ = os.Rename(tmp, filepath.Join(cfg.Dir, EndpointFile))
	}
}

// removeEndpoint deletes the record when it is this process's.
func removeEndpoint(dir string) {
	if dir == "" {
		return
	}
	if ep, err := ReadEndpoint(dir); err == nil && ep.PID == os.Getpid() {
		_ = os.Remove(filepath.Join(dir, EndpointFile))
	}
}

// ReadEndpoint reads a squatter's endpoint record.
func ReadEndpoint(dir string) (Endpoint, error) {
	var ep Endpoint
	b, err := os.ReadFile(filepath.Join(dir, EndpointFile))
	if err != nil {
		return ep, err
	}
	return ep, json.Unmarshal(b, &ep)
}

// Alive reports whether the process that wrote the record still runs.
func (ep Endpoint) Alive() bool {
	if ep.PID <= 0 {
		return false
	}
	p, err := os.FindProcess(ep.PID)
	if err != nil {
		return false
	}
	if runtime.GOOS == "windows" {
		return true // FindProcess opened it: it runs
	}
	err = p.Signal(syscall.Signal(0))
	return err == nil || errors.Is(err, syscall.EPERM)
}

// pairURL is the address a client should pair with.
func pairURL(cfg Config, addr string) string {
	if u := cfg.publicURL(portOf(addr)); u != "" {
		return u
	}
	host, _ := os.Hostname()
	if host == "" {
		host = "<this-host>"
	}
	if IsLoopback(cfg.Bind) {
		host = "localhost"
	} else if !anyBind(cfg.Bind) {
		host = cfg.Bind
	} else if a := bestAddr(); a != "" {
		host = a // listening on every interface: the address a remote client should use
	}
	scheme := "wss"
	if !cfg.TLS {
		scheme = "ws"
	}
	_, port, _ := net.SplitHostPort(addr)
	if strings.Contains(host, ":") {
		host = "[" + host + "]" // an IPv6 literal
	}
	return fmt.Sprintf("%s://%s:%s%s", scheme, host, port, cfg.Path())
}

// PairOffline makes a pairing code in a squatter's state directory without its process: what
// `wpmu --pair` does for a headless engine. role "" is the running squatter's squatter_pair_role
// (admin when none runs). running reports whether a listening squatter published the directory;
// without one the code still works once a squatter using this directory starts, until it expires.
func PairOffline(dir, role string, ttl time.Duration) (info PairInfo, running bool, err error) {
	ep, eerr := ReadEndpoint(dir)
	running = eerr == nil && ep.Alive()
	asked := ttl
	ttl = DefaultPairTTL
	if role == "" {
		role = DefaultPairRole
		if running && ep.PairRole != "" {
			role = ep.PairRole
		}
	}
	if !ValidRole(role) {
		return PairInfo{}, running, fmt.Errorf("role must be viewer, operator or admin")
	}
	if running && ep.PairTTL > 0 {
		ttl = time.Duration(ep.PairTTL) * time.Second
	}
	if asked > 0 {
		ttl = asked
	}
	if st, serr := os.Stat(dir); serr != nil || !st.IsDir() {
		return PairInfo{}, running, fmt.Errorf("no squatter state in %s (start wpmu with squatter=on first, or give --dir)", dir)
	}
	as, err := auth.Open(dir)
	if err != nil {
		return PairInfo{}, running, err
	}
	code, exp, err := as.NewPairingRole(ttl, role)
	if err != nil {
		return PairInfo{}, running, err
	}
	info = PairInfo{Code: code, Role: role, Expires: exp}
	if running {
		info.Fingerprint, info.URL = ep.Fingerprint, ep.URL
	} else if cert, cerr := tlsutil.Load(filepath.Join(dir, "tls", tlsutil.CertFile), filepath.Join(dir, "tls", tlsutil.KeyFile)); cerr == nil {
		info.Fingerprint = tlsutil.CertFingerprint(cert) // the identity the next start will use
	}
	return info, running, nil
}
