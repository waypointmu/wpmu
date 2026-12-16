// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

// relayadmin.go: /relayadmin, the administrator's commands for the relay this wpmu serves. It calls
// the same relay.Admin the HTTP admin API does (internal/relay/admincore.go). The window is in
// relayadminui.go.
//
// It is the operator's alone: a line typed at this keyboard, or one of their startup files or -c
// commands. A trigger, hook, package, attached display or remote control is refused. Passwords are
// never arguments: they are read by a prompt that takes the keys before the input line does.

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/lang/tf"
	"github.com/waypointmu/wpmu/internal/relay"
)

const relayAdminRefused = "% /relayadmin: only the operator can use it: type it at this wpmu's own keyboard (or put it in your startup file). Scripts, packages, triggers and attached clients cannot."

// raState is /relayadmin's state, on the client goroutine.
type raState struct {
	win    *raWindow // the open window, if any
	secret *raSecret // a password being typed, if any
	listed []relay.SessionInfo
}

func (c *Client) raAllowed(args string) bool {
	if c.sq == nil || c.rc.injecting || c.capture != nil {
		return false
	}
	return tf.PlayerTyped(c, args, "relayadmin") || c.ownStartup
}

// raRelay is the admin of the relay this wpmu is serving now, or nil and why not.
func (c *Client) raRelay() (*relay.Admin, string, []string) {
	tag, addr := c.sq.sq.ServingExtra()
	if adm, ok := tag.(*relay.Admin); ok && adm != nil {
		return adm, addr, nil
	}
	if isOn(c.in.Var(relay.VarEnabled)) && addr != "" {
		return nil, "", []string{
			"% /relayadmin: relay is set on, but this listener was started without it.",
			"%   /relay off, then /relay on, serves it (that drops the clients attached now).",
		}
	}
	return nil, "", []string{
		"% /relayadmin: no relay is running in this wpmu. To turn it on:",
		"%   /set wp_multi_user=on",
		"%   /set relay_allow=any                             (or the host:port list it may dial)",
		"%   /set relay_users_file=~/.wpmu/relay-users.json   (only if you want player accounts)",
		"%   /relay on                                    (off first, if it is already on)",
		"% or start wpmu with your relay file: wpmu -f <your relay file>",
	}
}

var relayAdminHelp = []string{
	"% /relayadmin                      the window (visual mode); Esc closes it",
	"% /relayadmin sessions             game connections through the relay, numbered",
	"% /relayadmin kick <n>             disconnect session n of that list",
	"% /relayadmin kick device <n>      disconnect everything from session n's device",
	"% /relayadmin kick user <name>     disconnect an account and sign it out",
	"% /relayadmin cap <n> <max>        sessions session n's account or device may have (0: default)",
	"% /relayadmin users                player accounts",
	"% /relayadmin user add <name> [group]      asks for the password; it is not shown or kept",
	"% /relayadmin user passwd <name>           asks for the new password",
	"% /relayadmin user disable|enable <name>   disabling also disconnects the account",
	"% /relayadmin user del <name> yes          delete it and disconnect it",
	"% /relayadmin user set <name> group=<g> max=<n> hold=<seconds|-1> expires=<YYYY-MM-DD|never>",
	"% /relayadmin groups               account groups",
	"% /relayadmin group set <name> max=<n> hold=<seconds|-1>",
	"% /relayadmin group del <name> yes",
	"% /relayadmin limits               the relay's limits",
	"% /relayadmin limits set clients=<n> per-ip=<n> sessions=<n> per-device=<n> hold=<seconds|-1>",
	"% /relayadmin wall <text>          a message to every session on the relay",
	"% Limits and caps last until wpmu restarts; accounts and groups are saved.",
}

func (c *Client) cmdRelayAdmin(_ *gtfparser.Interp, args string) gtfparser.Value {
	if !c.raAllowed(args) {
		c.echoLine(relayAdminRefused)
		return gtfparser.Int(0)
	}
	f := strings.Fields(args)
	if len(f) > 0 && (f[0] == "help" || f[0] == "?") {
		c.out(relayAdminHelp...)
		return gtfparser.Int(1)
	}
	adm, addr, why := c.raRelay()
	if adm == nil {
		c.out(why...)
		return gtfparser.Int(0)
	}
	if len(f) == 0 {
		if c.ui.Visual && !c.cfg.Headless && !c.ownStartup && c.raOpen(adm, addr) {
			return gtfparser.Int(1)
		}
		c.raPrintSessions(adm)
		c.out("% /relayadmin help lists the commands.")
		return gtfparser.Int(1)
	}
	if err := c.raRun(adm, args, f); err != nil {
		c.out("% /relayadmin: " + strings.TrimPrefix(err.Error(), "relay: "))
		return gtfparser.Int(0)
	}
	return gtfparser.Int(1)
}

func raUsage(s string) error { return fmt.Errorf("usage: /relayadmin %s", s) }

func (c *Client) raRun(adm *relay.Admin, args string, f []string) error {
	switch strings.ToLower(f[0]) {
	case "sessions":
		c.raPrintSessions(adm)
		return nil
	case "kick":
		return c.raKick(adm, f[1:])
	case "cap":
		if len(f) != 3 {
			return raUsage("cap <n> <max>")
		}
		s, err := c.raListed(adm, f[1])
		if err != nil {
			return err
		}
		n, err := strconv.Atoi(f[2])
		if err != nil {
			return raUsage("cap <n> <max>")
		}
		id := raIdentity(s)
		if id == "" {
			return fmt.Errorf("that session has no account or device to cap")
		}
		if err := adm.SetIdentityCap(id, n); err != nil {
			return err
		}
		c.out(fmt.Sprintf("%% relay: %s may have %s", raWho(s), raCapWords(n)))
		return nil
	case "users":
		us, err := adm.Accounts()
		if err != nil {
			return err
		}
		if len(us) == 0 {
			c.out("% relay: no accounts. /relayadmin user add <name> makes one.")
			return nil
		}
		c.out("  " + raUserHeader)
		for _, u := range us {
			c.out("  " + raUserRow(u))
		}
		return nil
	case "user":
		return c.raUser(adm, f[1:])
	case "groups":
		gs, err := adm.Groups()
		if err != nil {
			return err
		}
		if len(gs) == 0 {
			c.out("% relay: no groups. /relayadmin group set <name> max=<n> makes one.")
			return nil
		}
		c.out("  " + raGroupHeader)
		for _, g := range gs {
			c.out("  " + raGroupRow(g))
		}
		return nil
	case "group":
		return c.raGroup(adm, f[1:])
	case "limits":
		return c.raLimits(adm, f[1:])
	case "wall":
		msg := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(args), f[0]))
		if msg == "" {
			return raUsage("wall <text>")
		}
		c.raAnnounce(adm, msg, func(s string, _ bool) { c.out("% relay: " + s) })
		return nil
	}
	return fmt.Errorf("unknown subcommand %s (/relayadmin help lists them)", f[0])
}

// raAnnounce sends a wall off the client goroutine (it writes to sockets, and tells this console
// through the client goroutine) and reports back on it.
func (c *Client) raAnnounce(adm *relay.Admin, msg string, done func(string, bool)) {
	go func() {
		n, err := adm.Announce(msg)
		c.Post(func(*gtfparser.Interp) {
			if err != nil {
				done(err.Error(), true)
			} else {
				done(fmt.Sprintf("message sent to %s.", raCount(n, "session")), false)
			}
			c.afterTask()
		})
	}()
}

func raCount(n int, what string) string {
	if n == 1 {
		return "1 " + what
	}
	return fmt.Sprintf("%d %ss", n, what)
}

func raCapWords(n int) string {
	if n == 0 {
		return "the default number of sessions"
	}
	return raCount(n, "session")
}

func raIdentity(s relay.SessionInfo) string {
	switch {
	case s.User != "":
		return "u:" + s.User
	case s.Device != "":
		return "d:" + s.Device
	}
	return ""
}

// raWho names a session's owner: the account, or the start of the device's hash.
func raWho(s relay.SessionInfo) string {
	switch {
	case s.User != "":
		return s.User
	case s.Device != "":
		return "anon " + s.Device[:min(6, len(s.Device))]
	}
	return "anon"
}

func raAge(d time.Duration) string {
	switch {
	case d < time.Minute:
		return strconv.Itoa(max(int(d/time.Second), 0)) + "s"
	case d < time.Hour:
		return strconv.Itoa(int(d/time.Minute)) + "m"
	case d < 48*time.Hour:
		return strconv.Itoa(int(d/time.Hour)) + "h"
	}
	return strconv.Itoa(int(d/(24*time.Hour))) + "d"
}

// raFit cuts or pads s to n columns.
func raFit(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:max(n-1, 0)]) + "…"
	}
	return s + strings.Repeat(" ", n-len(r))
}

func raSessionHeader(gameW int) string {
	return fmt.Sprintf("%2s %s %s %s %4s %4s %3s", "#", raFit("WHO", 15), raFit("GAME", gameW), raFit("STATE", 8), "AGE", "IDLE", "CAP")
}

func raSessionRow(n int, s relay.SessionInfo, now time.Time, gameW int) string {
	game := fmt.Sprintf("%s:%d", s.Host, s.Port)
	if s.TLS {
		game += " tls"
	}
	state := "held"
	if s.Attached {
		state = "attached"
	}
	cap := "-"
	if s.Limit > 0 {
		cap = strconv.Itoa(s.Limit)
	}
	return fmt.Sprintf("%2d %s %s %s %4s %4s %3s", n, raFit(raWho(s), 15), raFit(game, gameW), raFit(state, 8), raAge(now.Sub(s.Created)), raAge(now.Sub(s.Last)), cap)
}

func (c *Client) raPrintSessions(adm *relay.Admin) {
	ss, err := adm.SessionList()
	if err != nil {
		c.out("% /relayadmin: " + err.Error())
		return
	}
	c.sq.ra.listed = ss
	if len(ss) == 0 {
		c.out("% relay: no game sessions.")
		return
	}
	gameW := min(max(c.ui.W-47, 16), 40)
	c.out(" " + raSessionHeader(gameW))
	for i, s := range ss {
		c.out(" " + raSessionRow(i+1, s, c.cfg.Now(), gameW))
	}
}

// raListed is session n of the list last printed, so a number means what the operator saw.
func (c *Client) raListed(adm *relay.Admin, arg string) (relay.SessionInfo, error) {
	n, err := strconv.Atoi(arg)
	if err != nil {
		return relay.SessionInfo{}, fmt.Errorf("%s is not a session number (/relayadmin sessions lists them)", arg)
	}
	if c.sq.ra.listed == nil {
		return relay.SessionInfo{}, fmt.Errorf("list them first: /relayadmin sessions")
	}
	if n < 1 || n > len(c.sq.ra.listed) {
		return relay.SessionInfo{}, fmt.Errorf("there is no session %d in the last list", n)
	}
	return c.sq.ra.listed[n-1], nil
}

func (c *Client) raKick(adm *relay.Admin, f []string) error {
	var n int
	var err error
	switch {
	case len(f) == 1:
		var s relay.SessionInfo
		if s, err = c.raListed(adm, f[0]); err == nil {
			n, err = adm.KickSession(s.ID)
		}
	case len(f) == 2 && f[0] == "device":
		var s relay.SessionInfo
		if s, err = c.raListed(adm, f[1]); err == nil {
			if s.Device == "" {
				return fmt.Errorf("that session has no device; /relayadmin kick %s closes it", f[1])
			}
			n, err = adm.KickDevice(s.Device)
		}
	case len(f) == 2 && f[0] == "user":
		n, err = adm.KickUser(f[1])
	default:
		return raUsage("kick <n> | kick device <n> | kick user <name>")
	}
	if err != nil {
		return err
	}
	c.out("% relay: disconnected " + raCount(n, "session") + ".")
	return nil
}

const raUserHeader = "NAME             GROUP        STATE     MAX     HOLD     EXPIRES"

func raHold(n int) string {
	switch {
	case n < 0:
		return "forever"
	case n == 0:
		return "default"
	}
	return strconv.Itoa(n) + "s"
}

func raMax(n int) string {
	if n == 0 {
		return "default"
	}
	return strconv.Itoa(n)
}

func raUserRow(u relay.Player) string {
	state, group, exp := "enabled", u.Group, "never"
	if !u.Enabled {
		state = "disabled"
	} else if !u.Active(time.Now()) {
		state = "expired"
	}
	if group == "" {
		group = "-"
	}
	if u.Expires != nil {
		exp = u.Expires.Format("2006-01-02")
	}
	return fmt.Sprintf("%s %s %s %s %s %s", raFit(u.Name, 16), raFit(group, 12), raFit(state, 9), raFit(raMax(u.MaxSessions), 7), raFit(raHold(u.HoldTime), 8), exp)
}

const raGroupHeader = "NAME             MAX SESSIONS  HOLD"

func raGroupRow(g relay.Group) string {
	return fmt.Sprintf("%s %s %s", raFit(g.Name, 16), raFit(raMax(g.MaxSessions), 13), raHold(g.HoldTime))
}

func raAccount(adm *relay.Admin, name string) (relay.Player, error) {
	us, err := adm.Accounts()
	if err != nil {
		return relay.Player{}, err
	}
	for _, u := range us {
		if u.Name == name {
			return u, nil
		}
	}
	return relay.Player{}, relay.ErrNoUser
}

// raParseExpires reads a date (the account works through that day) or "never".
func raParseExpires(v string) (*time.Time, error) {
	v = strings.TrimSpace(v)
	if v == "" || v == "never" {
		return nil, nil
	}
	t, err := time.ParseInLocation("2006-01-02", v, time.Local)
	if err != nil {
		return nil, fmt.Errorf("a date is YYYY-MM-DD, or never")
	}
	t = t.Add(24*time.Hour - time.Second)
	return &t, nil
}

func (c *Client) raUser(adm *relay.Admin, f []string) error {
	if len(f) < 2 {
		return raUsage("user add|passwd|disable|enable|del|set <name>")
	}
	verb, name := strings.ToLower(f[0]), f[1]
	if verb == "add" {
		if len(f) > 3 {
			return fmt.Errorf("usage: /relayadmin user add <name> [group]. Do not type the password here: it is asked for, unseen")
		}
		if _, err := raAccount(adm, name); err == nil {
			return relay.ErrUserExists
		} else if err != relay.ErrNoUser {
			return err
		}
		p := relay.Player{Name: name, Enabled: true}
		if len(f) == 3 {
			p.Group = f[2]
		}
		return c.raAskPassword("new account "+name, func(pw string) error {
			if _, err := adm.CreateAccount(p, pw); err != nil {
				return err
			}
			c.out("% relay: account " + name + " created.")
			return nil
		})
	}
	u, err := raAccount(adm, name)
	if err != nil {
		return err
	}
	switch verb {
	case "passwd":
		if len(f) != 2 {
			return fmt.Errorf("usage: /relayadmin user passwd <name>. Do not type the password here: it is asked for, unseen")
		}
		return c.raAskPassword(name, func(pw string) error {
			u, err := raAccount(adm, name)
			if err != nil {
				return err
			}
			if _, err := adm.UpdateAccount(name, u, pw); err != nil {
				return err
			}
			c.out("% relay: password changed for " + name + ".")
			return nil
		})
	case "disable", "enable":
		u.Enabled = verb == "enable"
		if _, err := adm.UpdateAccount(name, u, ""); err != nil {
			return err
		}
		c.out("% relay: account " + name + " " + verb + "d.")
	case "del", "delete":
		if len(f) != 3 || f[2] != "yes" {
			c.out("% relay: this deletes " + name + " and disconnects them. To do it: /relayadmin user del " + name + " yes")
			return nil
		}
		if err := adm.DeleteAccount(name); err != nil {
			return err
		}
		c.out("% relay: account " + name + " deleted.")
	case "set":
		for _, kv := range f[2:] {
			k, v, _ := strings.Cut(kv, "=")
			var err error
			switch k {
			case "group":
				u.Group = v
			case "max":
				u.MaxSessions, err = strconv.Atoi(v)
				if err == nil && (u.MaxSessions < 0 || u.MaxSessions > 64) {
					return fmt.Errorf("max is 0..64")
				}
			case "hold":
				u.HoldTime, err = strconv.Atoi(v)
			case "expires":
				u.Expires, err = raParseExpires(v)
			default:
				return raUsage("user set <name> group=<g> max=<n> hold=<seconds|-1> expires=<YYYY-MM-DD|never>")
			}
			if err != nil {
				return fmt.Errorf("%s: %q is not a valid value", k, v)
			}
		}
		if _, err := adm.UpdateAccount(name, u, ""); err != nil {
			return err
		}
		c.out("  " + raUserHeader)
		if u, err := raAccount(adm, name); err == nil {
			c.out("  " + raUserRow(u))
		}
	default:
		return raUsage("user add|passwd|disable|enable|del|set <name>")
	}
	return nil
}

func (c *Client) raGroup(adm *relay.Admin, f []string) error {
	if len(f) < 2 {
		return raUsage("group set|del <name>")
	}
	name := f[1]
	gs, err := adm.Groups()
	if err != nil {
		return err
	}
	switch strings.ToLower(f[0]) {
	case "set":
		g := relay.Group{Name: name}
		for _, x := range gs {
			if x.Name == name {
				g = x
			}
		}
		for _, kv := range f[2:] {
			k, v, _ := strings.Cut(kv, "=")
			n, err := strconv.Atoi(v)
			if err != nil {
				return fmt.Errorf("%s: %q is not a number", k, v)
			}
			switch k {
			case "max":
				g.MaxSessions = n
			case "hold":
				g.HoldTime = n
			default:
				return raUsage("group set <name> max=<n> hold=<seconds|-1>")
			}
		}
		if _, err := adm.SaveGroup(g); err != nil {
			return err
		}
		c.out("% relay: group " + name + " saved.")
	case "del", "delete":
		if len(f) != 3 || f[2] != "yes" {
			c.out("% relay: accounts in " + name + " would lose its defaults. To do it: /relayadmin group del " + name + " yes")
			return nil
		}
		if err := adm.RemoveGroup(name); err != nil {
			return fmt.Errorf("no such group")
		}
		c.out("% relay: group " + name + " deleted.")
	default:
		return raUsage("group set|del <name>")
	}
	return nil
}

func (c *Client) raLimits(adm *relay.Admin, f []string) error {
	l, err := adm.Limits()
	if err != nil {
		return err
	}
	if len(f) > 0 {
		if f[0] != "set" || len(f) < 2 {
			return raUsage("limits [set clients=<n> per-ip=<n> sessions=<n> per-device=<n> hold=<seconds|-1>]")
		}
		fields := map[string]*int{"clients": &l.MaxClients, "per-ip": &l.MaxPerIP, "sessions": &l.MaxSessions, "per-device": &l.MaxPerDevice, "hold": &l.HoldTime}
		for _, kv := range f[1:] {
			k, v, _ := strings.Cut(kv, "=")
			p := fields[k]
			n, err := strconv.Atoi(v)
			if p == nil || err != nil {
				return raUsage("limits set clients=<n> per-ip=<n> sessions=<n> per-device=<n> hold=<seconds|-1>")
			}
			*p = n
		}
		if err := adm.ApplyLimits(l); err != nil {
			return err
		}
	}
	for _, row := range raLimitRows(l) {
		c.out("  " + row)
	}
	return nil
}

func raLimitRows(l relay.Limits) []string {
	hold := strconv.Itoa(l.HoldTime) + " seconds"
	if l.HoldTime < 0 {
		hold = "forever"
	}
	return []string{
		fmt.Sprintf("%-28s %d", "Browsers connected at once", l.MaxClients),
		fmt.Sprintf("%-28s %d", "Connections per address", l.MaxPerIP),
		fmt.Sprintf("%-28s %d", "Game sessions in all", l.MaxSessions),
		fmt.Sprintf("%-28s %d", "Game sessions per device", l.MaxPerDevice),
		fmt.Sprintf("%-28s %s", "A lost session is held", hold),
	}
}

// ---- the password prompt

type raSecret struct {
	what  string
	text  []rune
	first string
	done  func(pw string) error
}

// raAskPassword reads a password twice from the keyboard without showing it, then calls done.
func (c *Client) raAskPassword(what string, done func(pw string) error) error {
	if c.cfg.Headless || c.ownStartup {
		return fmt.Errorf("a password has to be typed at the keyboard")
	}
	c.sq.ra.secret = &raSecret{what: what, done: done}
	c.out("% Password for " + what + " (not shown; Enter when done, Esc cancels):")
	return nil
}

// raSecretKeys takes every key while a password is being asked for, before the input line, the
// history or any binding sees it. Keys that are not the player's are dropped.
func (c *Client) raSecretKeys(s string) bool {
	if c.sq == nil || c.sq.ra.secret == nil {
		return false
	}
	if c.rc.injecting {
		return true
	}
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\x1b[200~", ""), "\x1b[201~", "")
	for s != "" {
		p := c.sq.ra.secret
		if p == nil {
			return true // what follows the answer in the same read is dropped, not shown
		}
		var k string
		k, s = nextKey(s)
		switch k {
		case "\x1b", "\x03", "\x07":
			c.sq.ra.secret = nil
			c.out("% relay: cancelled.")
		case "\x7f", "\b":
			if len(p.text) > 0 {
				p.text = p.text[:len(p.text)-1]
			}
		case "\x15":
			p.text = nil
		case "\n":
		case "\r":
			pw := string(p.text)
			p.text = nil
			switch {
			case strings.TrimSpace(pw) == "":
				c.out("% A password is required (Esc cancels):")
			case p.first == "":
				p.first = pw
				c.out("% The same password again:")
			case p.first != pw:
				p.first = ""
				c.out("% The two were different. Password for " + p.what + " (Esc cancels):")
			default:
				c.sq.ra.secret = nil
				if err := p.done(pw); err != nil {
					c.out("% /relayadmin: " + strings.TrimPrefix(err.Error(), "relay: "))
				}
			}
		default:
			if k[0] >= 0x20 {
				p.text = append(p.text, []rune(k)...)
			}
		}
	}
	return true
}
