// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"

	gnet "github.com/waypointmu/waypointmu/net"
	"github.com/waypointmu/waypointmu/net/certpin"
	"github.com/waypointmu/waypointmu/net/route"
	"github.com/waypointmu/waypointmu/net/telnet"
)

// lookupWait is how long a name lookup may take before tf says
// "Hostname lookup for X in progress." (tf's CONN_WAIT).
const lookupWait = 400 * time.Millisecond

// Dialer opens a connection to a world. It reports progress through tr (which
// may be nil) the way tf's connection code does, and returns a *DialError when
// the connection cannot be made.
type Dialer interface {
	Dial(ctx context.Context, w World, tr *DialTrace) (*gnet.Conn, error)
}

// DialTrace receives the connection's progress; every field is optional.
type DialTrace struct {
	Lookup    func()                 // the name lookup is taking a while
	Try       func(addr string)      // about to connect to "ip port"
	Failed    func(addr, why string) // connecting to that address failed, another will be tried
	Connected func(addr string)      // the connection was made to "ip port"
	// TLS is the certificate policy of a TLS world (tlscheck.go); nil verifies.
	TLS *certpin.Check
	// Env is the environment the connection starts with (reader bit, colours, client name), filled in
	// by the client before the dial: the game's first TTYPE is answered from it. Nil: the dialer's own.
	Env *telnet.Env
	// Mode asks for the kind to be found out (route.Probe's Mode); empty dials as the world's TLS flag says.
	Mode string
	Path string // of a WebSocket address
	// Kind is told what connected, before the connection is returned.
	Kind func(kind string)
}

func (t *DialTrace) lookup() {
	if t != nil && t.Lookup != nil {
		t.Lookup()
	}
}

func (t *DialTrace) try(a string) {
	if t != nil && t.Try != nil {
		t.Try(a)
	}
}

func (t *DialTrace) failed(a, why string) {
	if t != nil && t.Failed != nil {
		t.Failed(a, why)
	}
}

func (t *DialTrace) connected(a string) {
	if t != nil && t.Connected != nil {
		t.Connected(a)
	}
}

// DialError says why a connection could not be made.
type DialError struct {
	Lookup bool   // the host name could not be resolved
	Addr   string // "ip port" of the last address tried (not for lookup errors)
	Why    string // strerror-style text, e.g. "Connection refused"
	// Host ("host port") and Tried are set when more than one address was tried:
	// each address with why it failed ("::1 4101: Connection refused"), in order.
	Host  string
	Tried []string
	// Cert is set when the server's TLS certificate was refused (verify or pin failed).
	Cert *certpin.Error
}

// Error is "127.0.0.1 4101: Connection refused", or with several addresses tried
// "localhost 4101: ::1 Connection refused, 127.0.0.1 Connection refused".
func (e *DialError) Error() string {
	if e.Lookup {
		return e.Why
	}
	if len(e.Tried) > 1 {
		parts := make([]string, len(e.Tried))
		for i, t := range e.Tried {
			addr, why, _ := strings.Cut(t, ": ")
			ip, _, _ := strings.Cut(addr, " ")
			parts[i] = ip + " " + why
		}
		return e.Host + ": " + strings.Join(parts, ", ")
	}
	return e.Addr + ": " + e.Why
}

// NetDialer dials over TCP/TLS.
type NetDialer struct {
	Env func() *telnet.Env
	// Without lists telnet options to refuse on the new connection (MXP, always: the terminal client does not support it).
	Without func() []byte
	// Tap, when set, gives the developer-tools tap for a new connection to a world.
	Tap func(world string) telnet.Tap
}

// Dial implements Dialer. Every address the world's host resolves to is tried,
// raced as RFC 8305 says (the engine's dialer: the families interleaved, the next
// address a quarter second after the last or as soon as it fails), so a name
// that resolves to ::1 and 127.0.0.1 reaches a game listening on either. Each
// attempt is "Trying to connect" as in tf, each one that fails before the last
// is tf's ICONFAIL, and the last failure is the error. A TLS world handshakes
// with its host name (SNI, verification, pins), never the address.
func (d NetDialer) Dial(ctx context.Context, w World, tr *DialTrace) (*gnet.Conn, error) {
	var tp gnet.Transport = gnet.TCP{Timeout: 15 * time.Second}
	if w.SSL {
		ck := &certpin.Check{Mode: certpin.ModeVerify, Host: w.Host}
		if tr != nil && tr.TLS != nil {
			ck = tr.TLS
		}
		tp = gnet.TLS{Timeout: 15 * time.Second, ServerName: w.Host, Check: ck}
	}
	env := telnet.NewEnv()
	if d.Env != nil {
		env = d.Env()
	} else if tr != nil && tr.Env != nil {
		env = tr.Env
	}
	gnet.ApplyCharset(env, w.Charset) // the world's charset, until the game negotiates one
	if tr != nil && tr.Mode != "" {
		tp = probeTransport{mode: tr.Mode, path: tr.Path, check: tr.TLS, kind: tr.Kind}
	}
	var without []byte
	if d.Without != nil {
		without = d.Without()
	}
	var tap telnet.Tap
	if d.Tap != nil {
		tap = d.Tap(w.Name)
	}
	a := &attempts{tr: tr}
	dctx := gnet.WithDialTrace(ctx, a.trace())
	conn, err := gnet.Dial(dctx, tp, w.Host, w.Port, gnet.Options{Env: env, Without: without, Tap: tap})
	if err == nil {
		a.flush()
		tr.connected(a.won)
		return conn, nil
	}
	return nil, a.dialError(w, err)
}

// attempts turns the engine's dial trace into tf's messages. A failure is held
// until the next event shows it was not the last (then it is ICONFAIL): the
// last one is the connection's CONFAIL.
type attempts struct {
	tr      *DialTrace
	held    string // "ip port" of the failure not yet reported
	heldWhy string
	last    string // "ip port" of the last attempt started
	won     string // "ip port" that connected
	tried   []string
}

func (a *attempts) trace() *gnet.DialTrace {
	return &gnet.DialTrace{
		LookupSlow: a.tr.lookup,
		LookupWait: lookupWait,
		Try: func(addr string) {
			a.flush()
			a.last = addr
			a.tr.try(addr)
		},
		Failed: func(addr string, err error) {
			a.flush()
			a.held, a.heldWhy = addr, strerror(err)
			a.tried = append(a.tried, addr+": "+a.heldWhy)
		},
		Connected: func(addr string) {
			a.flush()
			a.won = addr
		},
	}
}

// flush reports the held failure as one that was not the last.
func (a *attempts) flush() {
	if a.held != "" {
		a.tr.failed(a.held, a.heldWhy)
		a.held = ""
	}
}

// dialError is err as tf reports it.
func (a *attempts) dialError(w World, err error) *DialError {
	if de, ok := errors.AsType[*net.DNSError](err); ok {
		return &DialError{Lookup: true, Why: lookupWhy(de)}
	}
	if a.held != "" { // no address connected: the last failure is the error
		de := &DialError{Addr: a.held, Why: a.heldWhy}
		if len(a.tried) > 1 {
			de.Host, de.Tried = w.Host+" "+w.Port, a.tried
		}
		return de
	}
	// an address answered and the TLS handshake failed there: another address would not
	// change a certificate's verdict
	addr := a.won
	if addr == "" {
		addr = a.last
	}
	if addr == "" {
		addr = w.Host + " " + w.Port
	}
	if ce, ok := certpin.AsError(err); ok {
		return &DialError{Addr: addr, Why: capitalize(ce.Error()), Cert: ce}
	}
	return &DialError{Addr: addr, Why: strerror(err)}
}

// viaAddr is " at 127.0.0.1 4101", the address a host name connected to ("" when
// the host is that address, or none is known).
func viaAddr(host, addr string) string {
	ip, _, _ := strings.Cut(addr, " ")
	if ip == "" || ip == strings.Trim(host, "[]") {
		return ""
	}
	return " at " + addr
}

// lookupWhy is tf's wording (hstrerror) for a failed name lookup.
func lookupWhy(err error) string {
	if de, ok := errors.AsType[*net.DNSError](err); ok {
		switch {
		case de.IsNotFound:
			return "Unknown host"
		case de.IsTimeout || de.IsTemporary:
			return "Host name lookup failure"
		}
	}
	return capitalize(err.Error())
}

// strerror renders a connection error the way libc's strerror does.
func strerror(err error) string {
	if en, ok := errors.AsType[syscall.Errno](err); ok {
		return capitalize(en.Error())
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "Operation timed out"
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return "Operation timed out"
	}
	msg := err.Error()
	if i := strings.LastIndex(msg, ": "); i >= 0 {
		msg = msg[i+2:]
	}
	return capitalize(msg)
}

func capitalize(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	if n == 0 {
		return s
	}
	return string(unicode.ToUpper(r)) + s[n:]
}

// probeTransport finds out what a port speaks (route.Connect), with the world's certificate policy.
type probeTransport struct {
	mode, path string
	check      *certpin.Check
	kind       func(string)
}

func (probeTransport) Name() string { return "probe" }

func (t probeTransport) Dial(ctx context.Context, host, port string) (net.Conn, error) {
	n, err := strconv.Atoi(port)
	if err != nil {
		return nil, fmt.Errorf("bad port %q", port)
	}
	found, err := route.Connect(ctx, route.Probe{Host: host, Port: n, Mode: t.mode, Path: t.path,
		Dial: func(ctx context.Context, host string, _ int, useTLS, first bool) (net.Conn, error) {
			if !first { // a question to the port: not news
				ctx = gnet.WithDialTrace(ctx, &gnet.DialTrace{})
			}
			if !useTLS {
				return gnet.TCP{Timeout: 15 * time.Second}.Dial(ctx, host, port)
			}
			ck := t.check
			if ck == nil {
				ck = &certpin.Check{Mode: certpin.ModeVerify, Host: host}
			}
			return gnet.TLS{Timeout: 15 * time.Second, ServerName: host, Check: ck}.Dial(ctx, host, port)
		}})
	if err != nil {
		return nil, err
	}
	if t.kind != nil {
		t.kind(found.Kind)
	}
	return probed{found}, nil
}

// probed hands the telnet layer the connection itself and what was already read from it.
type probed struct{ found route.Found }

func (p probed) Read(b []byte) (int, error)         { return p.found.Conn.Read(b) }
func (p probed) Write(b []byte) (int, error)        { return p.found.Conn.Write(b) }
func (p probed) Close() error                       { return p.found.Conn.Close() }
func (p probed) LocalAddr() net.Addr                { return p.found.Conn.LocalAddr() }
func (p probed) RemoteAddr() net.Addr               { return p.found.Conn.RemoteAddr() }
func (p probed) SetDeadline(t time.Time) error      { return p.found.Conn.SetDeadline(t) }
func (p probed) SetReadDeadline(t time.Time) error  { return p.found.Conn.SetReadDeadline(t) }
func (p probed) SetWriteDeadline(t time.Time) error { return p.found.Conn.SetWriteDeadline(t) }

func (p probed) Heard() (net.Conn, []byte, string) {
	name := "tcp"
	if p.found.Kind == route.KindTLS {
		name = "tls"
	}
	return p.found.Conn, p.found.Heard, name
}
