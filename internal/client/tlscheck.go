// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"path/filepath"
	"strings"
	"sync"

	"github.com/itsnotyoutoday/gtfparser"
	"github.com/itsnotyoutoday/waypointmu/net/certpin"
)

// tlscheck.go is the certificate policy of TLS worlds. TinyFugue never checks a certificate;
// wpmu does, by default. The per-world setting is /worldset <world> tls=verify|pin|insecure:
//
//	verify    (default; "strict" too) the chain and host name must verify against the system roots
//	pin       trust on first use: the certificate is remembered (tls-pins.json in the data folder)
//	          and a different one later is refused
//	insecure  no check (a warning on every connection)
//
// A refused certificate is reported with its SHA-256 fingerprint and the two commands that
// accept it; tls=pin after a refusal pins exactly the certificate that was shown.

// tlsVar is the /worldset variable.
const tlsVar = "tls"

type tlsState struct {
	once  sync.Once
	store *certpin.Store
}

// pins returns the pin store (opened on first use; an unreadable file is reported once and
// an empty store used, so that pinning still works for this run).
func (c *Client) pins() *certpin.Store {
	c.tls.once.Do(func() {
		path := ""
		if c.cfg.HomeDir != "" {
			path = filepath.Join(dataDir(c.cfg.HomeDir), certpin.FileName)
		}
		st, err := certpin.Open(path)
		if err != nil {
			c.Post(func(*gtfparser.Interp) { c.echoLine("% " + err.Error()) })
		}
		c.tls.store = st
	})
	return c.tls.store
}

// tlsMode is a world's certificate policy (an unreadable value is verify).
func (c *Client) tlsMode(world string) certpin.Mode {
	v, _ := c.ws.book.Setting(world, tlsVar)
	m, err := certpin.ParseMode(v)
	if err != nil {
		return certpin.ModeVerify
	}
	return m
}

// tlsCheck is the check for a connection to w. Call it on the loop; the dialer runs it.
func (c *Client) tlsCheck(w World) *certpin.Check {
	ck := c.pins().Check(c.tlsMode(w.Name), w.Name, w.Host, w.Port)
	if first := ck.OnFirstUse; first != nil {
		name := w.Name
		ck.OnFirstUse = func(fp string) {
			first(fp)
			c.Post(func(*gtfparser.Interp) {
				c.worldNote(name, "% Pinned the TLS certificate of "+name+": SHA-256 "+fp+". A different certificate will be refused.")
			})
		}
	}
	return &ck
}

// worldNote prints a line on a world's screen (the current one if the world has none).
func (c *Client) worldNote(world, line string) {
	if s := c.sessions[world]; s != nil && s.scr != nil {
		c.echoTo(s.scr, "", line)
		return
	}
	c.echoLine(line)
}

// tlsRefused reports a refused certificate after CONFAIL: what was received and how to accept it.
func (c *Client) tlsRefused(s *Session, ce *certpin.Error) {
	name := s.World.Name
	if ce.Fingerprint != "" {
		c.pins().Offer(name, ce.Fingerprint)
	}
	q := worldArg(name)
	for _, l := range certpin.Explain(ce, name, "/worldset "+q+" tls=pin", "/worldset "+q+" tls=insecure") {
		c.echoTo(s.scr, "", "% "+l)
	}
}

// tlsInsecureNote is the warning on every connection with checking off.
func (c *Client) tlsInsecureNote(s *Session) {
	c.echoTo(s.scr, "", "% Warning: the TLS certificate of "+s.World.Name+" is not checked (tls=insecure); the connection could be intercepted.")
}

// worldArg quotes a world name for a command line if it needs it.
func worldArg(name string) string {
	if strings.ContainsAny(name, " \t\"") {
		return `"` + strings.ReplaceAll(name, `"`, `\"`) + `"`
	}
	return name
}

// tlsSettingChanged applies a /worldset tls change: the value is checked, pin pins the
// certificate the user was last shown, and verify or insecure forget the pin.
func (c *Client) tlsSettingChanged(world string, removed bool, value string) error {
	st := c.pins()
	if removed {
		if had, _ := st.Delete(world); had && !c.ws.loading {
			c.out("% Removed the pinned TLS certificate of " + world + ".")
		}
		return nil
	}
	m, err := certpin.ParseMode(value)
	if err != nil {
		return err
	}
	if c.ws.loading {
		return nil
	}
	switch m {
	case certpin.ModePin:
		w, _ := c.in.World(world)
		ok, err := st.PinOffered(world, w.Host, w.Port)
		switch {
		case err != nil:
			c.out("% /worldset: " + err.Error())
		case ok:
			p, _ := st.Get(world)
			c.out("% Pinned the TLS certificate of " + world + ": SHA-256 " + p.Fingerprint + ".")
		default:
			if p, ok := st.Get(world); ok {
				c.out("% " + world + " is pinned to SHA-256 " + p.Fingerprint + ".")
			} else {
				c.out("% The TLS certificate of " + world + " will be pinned on the next connection.")
			}
		}
	default:
		if had, _ := st.Delete(world); had {
			c.out("% Removed the pinned TLS certificate of " + world + ".")
		}
		if m == certpin.ModeInsecure {
			c.out("% Warning: TLS certificates of " + world + " will not be checked; the connection could be intercepted.")
		}
	}
	return nil
}
