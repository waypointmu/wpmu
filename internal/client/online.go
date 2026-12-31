// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

// online.go: /online (Waypoint Online: sign-in, the account's relays) and /relay passphrase,
// address and cert, which say how this relay is reached from the account (docs/RELAY.md, "Through
// your account"). Network work and Argon2id run off the loop; what they say is posted back.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/waypointmu/waypointmu/lang/tf"
	"github.com/waypointmu/waypointmu/pkg/mpkg"
	"github.com/waypointmu/waypointmu/swp/account"
	"github.com/waypointmu/waypointmu/swp/auth"
	"github.com/waypointmu/waypointmu/swp/tlsutil"
	"github.com/waypointmu/waypointmu/swp/wire"
	"github.com/waypointmu/waypointmu/tfe"
	"github.com/waypointmu/wpmu/internal/online"
	"github.com/waypointmu/wpmu/internal/squatter"
)

const onlineUsage = `usage: /online [status | login [--code] | copy | paste | logout | disconnect | connect | relays | attach <name> [--again]]`

func onlineClient(home string) *online.Client {
	return online.New(filepath.Join(wpmuHome(home), "online"), online.Load())
}

// accountGate is squatter.Options.Account.
func accountGate(o *online.Client) func() (string, bool) {
	return func() (string, bool) {
		origin := ""
		if u, err := url.Parse(o.Config().Play); err == nil && u.Host != "" {
			origin = u.Scheme + "://" + u.Host
		}
		return origin, o.Allowed()
	}
}

// listedRelay is what online.List asks of this wpmu.
func (c *Client) listedRelay() (account.Relay, bool, bool) {
	l, running := c.sq.sq.Listing()
	if !running {
		return account.Relay{}, false, false
	}
	return account.Relay{ID: l.ID, Name: l.Name, Addresses: l.Addresses, Fingerprint: l.Fingerprint},
		true, len(l.Addresses) > 0 && wire.HasPassphrase(l.Dir)
}

// accountLoop keeps this wpmu's relay listed in the account, or not, until the client closes.
func (c *Client) accountLoop() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { <-c.done; cancel() }()
	c.account.List(ctx, c.listedRelay, func(msg string) {
		c.Post(func(*tfe.Interp) { c.privateLine("% online: " + msg) })
	})
}

// typedBy reports that the player asked for cmd themselves: signing in, the passphrase and what is
// published are not for scripts or paired devices.
func (c *Client) typedBy(args, cmd string) bool {
	if c.ownStartup || tf.PlayerTyped(c, args, cmd) {
		return true
	}
	c.echoLine(mpkg.NotTyped)
	return false
}

// background runs f off the loop and then, on the loop, what it returns.
func (c *Client) background(limit time.Duration, f func(ctx context.Context) func()) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), limit)
		defer cancel()
		done := f(ctx)
		c.Post(func(*tfe.Interp) { done(); c.afterTask() })
	}()
}

func (c *Client) cmdOnline(_ *tfe.Interp, args string) tfe.Value {
	f := strings.Fields(args)
	sub := "status"
	if len(f) > 0 {
		sub = strings.ToLower(f[0])
		f = f[1:]
	}
	o := c.account
	if sub == "status" {
		c.out(c.onlineStatus()...)
		return tfe.Int(1)
	}
	if sub == "help" || sub == "?" {
		c.out(onlineUsage)
		return tfe.Int(1)
	}
	if !c.typedBy(args, "online") {
		return tfe.Int(0)
	}
	switch sub {
	case "copy":
		if c.signIn == nil {
			c.out("% online: no code sign-in is waiting (/online login --code)")
			return tfe.Int(0)
		}
		if c.copyText(c.signInPage) == "none" {
			c.out("% online: nothing here can reach the clipboard; select the address with the terminal (/set mouse=off helps)")
		} else {
			c.out("% online: address copied")
		}
	case "paste":
		if c.signIn == nil {
			c.out("% online: no code sign-in is waiting (/online login --code)")
			return tfe.Int(0)
		}
		c.openDialog(c.signIn)
	case "login":
		return c.onlineLogin(len(f) > 0 && f[0] == "--code")
	case "logout":
		c.background(time.Minute, func(ctx context.Context) func() {
			err := o.SignOut(ctx)
			return func() {
				if err != nil {
					c.out("% online: " + err.Error())
					return
				}
				c.out("% online: signed out. Your relay is off the account; devices already paired stay paired (/relay unpair removes one).")
			}
		})
	case "disconnect":
		c.background(time.Minute, func(ctx context.Context) func() {
			err := o.Disconnect(ctx)
			return func() {
				c.out("% online: disconnected. No device can pair with this relay from your account. Devices already paired, and their connections, stay: /relay list, /relay unpair <name>.")
				if err != nil {
					c.out("% online: it may still show in the account's list: " + err.Error())
				}
			}
		})
	case "connect":
		if err := o.Connect(); err != nil {
			c.out("% online: " + err.Error())
			return tfe.Int(0)
		}
		c.out("% online: connected again.")
		c.out(c.accountRelayLines()...)
	case "relays":
		c.background(time.Minute, func(ctx context.Context) func() {
			list, err := o.Relays(ctx)
			return func() {
				if err != nil {
					c.out("% online: " + err.Error())
					return
				}
				if len(list) == 0 {
					c.out("% online: no relays in your account. On the relay: /online login, then /relay passphrase.")
					return
				}
				c.out("Relays in your account (/online attach <name>):")
				for _, r := range list {
					a := make([]string, len(r.Addresses))
					for i, s := range r.Addresses {
						a[i] = account.Clean(s)
					}
					c.out(fmt.Sprintf("  %-20s %s  heard from %s", account.Clean(r.Name), strings.Join(a, " "), r.UpdatedAt.Local().Format("2006-01-02 15:04")))
				}
			}
		})
	case "attach":
		return c.onlineAttach(f)
	default:
		c.out("% /online: unknown subcommand "+sub, onlineUsage)
		return tfe.Int(0)
	}
	return tfe.Int(1)
}

func (c *Client) onlineStatus() []string {
	o := c.account
	out := []string{"Waypoint Online: not signed in (/online login)"}
	if email, in := o.Who(); in {
		out[0] = "Waypoint Online: signed in as " + email
		if o.Disconnected() {
			out[0] += " (disconnected: /online connect)"
		}
	}
	return append(out, c.accountRelayLines()...)
}

// accountRelayLines say whether this relay is in the account, and what is missing when not.
func (c *Client) accountRelayLines() []string {
	l, running := c.sq.sq.Listing()
	if !running {
		return []string{"  this relay: off (/relay on)"}
	}
	var missing []string
	if _, in := c.account.Who(); !in {
		missing = append(missing, "/online login")
	}
	if !wire.HasPassphrase(l.Dir) {
		missing = append(missing, "/relay passphrase")
	}
	if len(l.Addresses) == 0 {
		missing = append(missing, "/relay address <host[:port]>")
	}
	if c.account.Disconnected() {
		missing = append(missing, "/online connect")
	}
	var out []string
	if len(missing) > 0 {
		out = append(out, "  this relay: not listed in the account. Still needed: "+strings.Join(missing, ", "))
	} else {
		out = append(out, "  this relay: listed as \""+l.Name+"\"")
	}
	named := c.sq.sq.Config().Address != "" || c.sq.sq.Config().PublicURL != ""
	if len(l.Addresses) > 0 {
		out = append(out, "  address published: "+strings.Join(l.Addresses, ", "))
		if !named {
			out = append(out, "    (private addresses of this computer only; /relay address <host[:port]> names one that reaches it from anywhere)")
		}
	}
	if !named {
		out = append(out, "  web client: cannot pair until /relay address <host[:port]> names this relay (with a certificate browsers trust)")
	}
	return out
}

func (c *Client) onlineLogin(byCode bool) tfe.Value {
	if !byCode && !online.Remote() {
		if c.stopSignIn != nil {
			c.out("% online: a sign-in is already under way (/online login --code to use a code instead)")
			return tfe.Int(0)
		}
		a, err := c.account.BeginLoopback()
		if err != nil {
			c.out("% online: " + err.Error())
			return tfe.Int(0)
		}
		c.privateLine("% online: sign in in your browser: " + a.Page)
		if err := c.openPage(a.Page); err != nil {
			c.privateLine("% online: no browser could be opened here (" + err.Error() + "). Open that address in a browser on this computer, or cancel with /online login --code.")
		}
		ctx, stop := context.WithCancel(context.Background())
		given := false // given up for a code sign-in: what it ends with says nothing
		c.stopSignIn = func() { given = true; stop() }
		go func() {
			err := a.Wait(ctx)
			c.Post(func(*tfe.Interp) {
				stop()
				if !given {
					c.stopSignIn = nil
					c.signedIn(err)
				}
				c.afterTask()
			})
		}()
		return tfe.Int(1)
	}
	if c.readerMode() {
		c.out("% online: in reader mode, sign in from a shell: wpmu --online login")
		return tfe.Int(0)
	}
	if c.stopSignIn != nil {
		c.stopSignIn()
		c.stopSignIn = nil
	}
	a, err := c.account.BeginCode()
	if err != nil {
		c.out("% online: " + err.Error())
		return tfe.Int(0)
	}
	c.signInPage = a.Page
	c.privateLine("% online: open this address in any browser (/online copy puts it on the clipboard), sign in, and paste the line it shows into the box here:")
	c.privateLine(a.Page)
	c.privateLine("% online: that line signs in as you: paste it only here. Never send it to anyone, and never paste it because of a link somebody sent you.")
	if !online.Remote() {
		_ = c.openPage(a.Page)
	}
	code := &dlgField{kind: fPassword, label: "Code"}
	d := &dialog{title: "Sign in to Waypoint Online", width: 72, guard: true,
		note: "Paste the code from the page. The address to open is above. Esc closes this box: /online copy copies the address, /online paste brings the box back."}
	ok := &dlgField{kind: fButton, label: "Sign in", act: func() {
		text := code.value()
		if err := a.Check(text); err != nil {
			d.setNote(err.Error(), true)
			return
		}
		code.set("")
		c.signIn = nil
		c.closeDialog()
		c.background(time.Minute, func(ctx context.Context) func() {
			err := a.Redeem(ctx, text)
			return func() { c.signedIn(err) }
		})
	}}
	d.fields = []*dlgField{code, ok, {kind: fButton, label: "Cancel", act: func() { c.signIn = nil; c.closeDialog() }}}
	c.signIn = d
	if !c.openDialog(d) {
		c.signIn = nil
		c.out("% online: the window is too small for the box; or sign in from a shell: wpmu --online login")
		return tfe.Int(0)
	}
	return tfe.Int(1)
}

func (c *Client) openPage(page string) error {
	if underTest() {
		return errors.New("a test")
	}
	return online.OpenBrowser(page)
}

func (c *Client) signedIn(err error) {
	if err != nil {
		c.out("% online: " + err.Error())
		return
	}
	email, _ := c.account.Who()
	c.out("% online: signed in as " + email)
	c.out(c.accountRelayLines()...)
}

// ---- attaching to a relay in the account

type accountPaired struct {
	Target string `json:"target"` // as /attach takes it
}

func (c *Client) accountPairings() map[string]accountPaired {
	m := map[string]accountPaired{}
	if b, err := os.ReadFile(filepath.Join(c.attachDir(), "account.json")); err == nil {
		_ = json.Unmarshal(b, &m)
	}
	return m
}

func (c *Client) keepPairing(id, target string) {
	m := c.accountPairings()
	m[id] = accountPaired{Target: target}
	if b, err := json.Marshal(m); err == nil && os.MkdirAll(c.attachDir(), 0o700) == nil {
		_ = os.WriteFile(filepath.Join(c.attachDir(), "account.json"), b, 0o600)
	}
}

// attachTarget is a listed address as /attach takes it ("" when it is not one).
func attachTarget(address string) string {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "wss" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
		strings.ContainsAny(address, " \t\r\n") {
		return ""
	}
	if u.Path == "" || u.Path == "/tfsp" {
		port := u.Port()
		if port == "" {
			port = "443"
		}
		return net.JoinHostPort(u.Hostname(), port)
	}
	return address
}

// reachable is the first of the addresses that takes a connection (the first of them when none does).
func reachable(addresses []string) string {
	for _, a := range addresses {
		u, err := url.Parse(a)
		if err != nil {
			continue
		}
		port := u.Port()
		if port == "" {
			port = "443"
		}
		if conn, err := net.DialTimeout("tcp", net.JoinHostPort(u.Hostname(), port), 3*time.Second); err == nil {
			conn.Close()
			return a
		}
	}
	if len(addresses) > 0 {
		return addresses[0]
	}
	return ""
}

func (c *Client) onlineAttach(f []string) tfe.Value {
	again := len(f) > 1 && f[len(f)-1] == "--again"
	if again {
		f = f[:len(f)-1]
	}
	name := strings.Join(f, " ")
	if name == "" {
		c.out("% usage: /online attach <name> [--again]   (/online relays lists them)")
		return tfe.Int(0)
	}
	if c.att != nil || c.attPairing {
		c.out("% /online attach: already attached (/detach first)")
		return tfe.Int(0)
	}
	c.background(time.Minute, func(ctx context.Context) func() {
		list, err := c.account.Relays(ctx)
		var hit []account.Relay
		for _, r := range list {
			if r.ID == name || strings.EqualFold(account.Clean(r.Name), name) {
				hit = append(hit, r)
			}
		}
		var addresses []string
		at := ""
		if len(hit) == 1 {
			for _, a := range hit[0].Addresses[:min(len(hit[0].Addresses), squatter.MaxListed)] {
				if attachTarget(a) != "" {
					addresses = append(addresses, a)
				}
			}
			at = reachable(addresses)
		}
		return func() {
			switch {
			case err != nil:
				c.out("% online: " + err.Error())
			case len(hit) == 0:
				c.out("% online: no relay " + name + " in your account (/online relays)")
			case len(hit) > 1:
				ids := make([]string, len(hit))
				for i, r := range hit {
					ids[i] = account.Clean(r.ID)
				}
				c.out("% online: more than one relay is called " + name + "; use its id: " + strings.Join(ids, ", "))
			case at == "":
				c.out("% online: that relay has no address wpmu can use")
			case c.att != nil || c.attPairing:
				c.out("% /online attach: already attached (/detach first)")
			default:
				c.attachListed(hit[0], addresses, at, again)
			}
		}
	})
	return tfe.Int(1)
}

// attachListed attaches to a listed relay, pairing with its passphrase the first time. On the loop.
func (c *Client) attachListed(r account.Relay, addresses []string, at string, again bool) {
	// A pinned certificate proves the relay wherever it is listed. One paired by name is proved only
	// at that name: the account saying it is somewhere else is not believed without the passphrase.
	p, paired := c.accountPairings()[r.ID]
	pin := c.knownEngines()[strings.ToLower(p.Target)]
	if paired && pin == "" {
		paired = false
		for _, a := range addresses {
			if strings.EqualFold(attachTarget(a), p.Target) {
				at, paired = a, true
			}
		}
	}
	if paired && !again {
		if pin != "" && r.Fingerprint != "" && tlsutil.Normalize(pin) != tlsutil.Normalize(r.Fingerprint) {
			c.out("% online: the account lists another certificate for this relay than the one you paired with. Still checking against yours; if the relay's was replaced on purpose: /online attach " + account.Clean(r.Name) + " --again")
		}
		target := attachTarget(at)
		if pin != "" {
			c.rememberEngine(target, pin) // the same relay at its present address: still pinned
		}
		c.keepPairing(r.ID, target)
		c.cmdAttach(c.in, target)
		return
	}
	if c.readerMode() {
		c.out("% online: the passphrase box cannot be used in reader mode; pair with a code instead (/relay pair on the relay, then /attach host:port code)")
		return
	}
	key, err := auth.LoadOrCreateKey(filepath.Join(c.attachDir(), "device.key"))
	if err != nil {
		c.out("% online: device key: " + err.Error())
		return
	}
	host, _ := os.Hostname()
	pass := &dlgField{kind: fPassword, label: "Passphrase"}
	d := &dialog{title: "Relay passphrase: " + account.Clean(r.Name), width: 66, guard: true,
		note: "The relay's own passphrase (set there with /relay passphrase). It is not sent; asked once."}
	ok := &dlgField{kind: fButton, label: "Pair", act: func() {
		text := pass.value()
		if text == "" {
			return
		}
		pass.set("")
		c.closeDialog()
		c.attPairing = true
		c.out("% online: pairing with " + account.Clean(r.Name) + " ...")
		c.background(2*time.Minute, func(ctx context.Context) func() {
			var p wire.Paired
			var err error
			used := ""
			// the one that answered first, then the rest, but only while the passphrase is unused
			for _, a := range append([]string{at}, addresses...) {
				used = a
				p, err = wire.PairPassphrase(ctx, a, wire.PassphraseOptions{Key: key, Passphrase: text,
					DeviceName: "wpmu on " + host, Fingerprint: r.Fingerprint})
				if !errors.Is(err, wire.ErrUnreached) {
					break
				}
			}
			return func() {
				c.attPairing = false
				var pe *wire.ProtoError
				switch {
				case errors.As(err, &pe):
					c.out("% online: pairing failed: " + account.Clean(pe.Message))
				case err != nil:
					c.out("% online: pairing failed: " + err.Error())
				default:
					target := attachTarget(used)
					c.rememberEngine(target, p.Fingerprint)
					c.keepPairing(r.ID, target)
					c.out("% online: paired.")
					c.cmdAttach(c.in, target)
				}
			}
		})
	}}
	d.fields = []*dlgField{pass, ok, {kind: fButton, label: "Cancel", act: c.closeDialog}}
	if !c.openDialog(d) {
		c.out("% online: the window is too small for the passphrase box")
	}
}

// ---- /relay passphrase, address, cert

func (c *Client) relayPassphrase(rest string) tfe.Value {
	dir := c.sq.sq.Config().Dir
	switch strings.ToLower(rest) {
	case "":
	case "off":
		if err := wire.RemovePassphrase(dir); err != nil {
			c.out("% /relay: " + err.Error())
			return tfe.Int(0)
		}
		c.out("% squatter: passphrase removed. The relay leaves your account's list; devices already paired stay paired.")
		return tfe.Int(1)
	default:
		c.out("% usage: /relay passphrase [off]   (it is asked for in a box, never typed on the command line)")
		return tfe.Int(0)
	}
	if c.readerMode() {
		c.out("% /relay: in reader mode, set it from a shell: wpmu --relay-passphrase")
		return tfe.Int(0)
	}
	one := &dlgField{kind: fPassword, label: "Passphrase"}
	two := &dlgField{kind: fPassword, label: "Again"}
	d := &dialog{title: "Relay passphrase", width: 66, guard: true,
		note: fmt.Sprintf("At least %d characters; several words are best. Your devices ask for it once. It stays on this computer.", wire.MinPassphrase)}
	ok := &dlgField{kind: fButton, label: "Set", act: func() {
		p := one.value()
		if err := wire.CheckPassphrase(p); err != nil {
			d.setNote(err.Error(), true)
			return
		}
		if p != two.value() {
			d.setNote("The two do not match.", true)
			return
		}
		one.set("")
		two.set("")
		c.closeDialog()
		c.background(time.Minute, func(context.Context) func() {
			err := wire.SetPassphrase(dir, p)
			return func() {
				if err != nil {
					c.out("% /relay: " + err.Error())
					return
				}
				c.out("% squatter: passphrase set. Devices already paired stay paired.")
				c.out(c.accountRelayLines()...)
			}
		})
	}}
	d.fields = []*dlgField{one, two, ok, {kind: fButton, label: "Cancel", act: c.closeDialog}}
	if !c.openDialog(d) {
		c.out("% /relay: the window is too small for the box; or: wpmu --relay-passphrase")
		return tfe.Int(0)
	}
	return tfe.Int(1)
}

// relayAddress is /relay address [host[:port] | off].
func (c *Client) relayAddress(f []string, set func(nameValue ...string)) tfe.Value {
	switch {
	case len(f) == 0:
		c.out(c.accountRelayLines()...)
		return tfe.Int(1)
	case len(f) != 1:
		c.out("% usage: /relay address [host[:port] | off]")
		return tfe.Int(0)
	}
	v := f[0]
	if strings.EqualFold(v, "off") {
		v = ""
	} else if _, err := squatter.ParseAddress(v); err != nil {
		c.out("% /relay: " + err.Error())
		return tfe.Int(0)
	}
	set(squatter.VarAddress, v)
	c.out(c.accountRelayLines()...)
	if v != "" {
		c.out("  (to keep it: /set " + squatter.VarAddress + "=" + v + " in your startup file)")
		if c.sq.sq.Config().PublicURL != "" {
			c.out("  note: " + squatter.VarPublicURL + " is set and is used instead")
		}
		c.webCertNotes(c.sq.sq.Config())
	}
	return tfe.Int(1)
}

// webCertNotes says what a browser would not accept in the certificate of /relay cert.
func (c *Client) webCertNotes(cfg squatter.Config) {
	a, err := squatter.ParseAddress(cfg.Address)
	if err != nil || cfg.WebCert == "" {
		return
	}
	_, problems, err := squatter.CheckWebCert(cfg.WebCert, cfg.WebKey, a.Host, c.cfg.Now())
	if err != nil {
		c.out("% /relay cert: " + err.Error())
	}
	for _, p := range problems {
		c.out("% /relay cert: browsers will refuse the certificate: " + p)
	}
}

// relayCert is /relay cert [<chain.pem> <key.pem> | off].
func (c *Client) relayCert(f []string, set func(nameValue ...string)) tfe.Value {
	cfg := c.sq.sq.Config()
	if len(f) == 1 && strings.EqualFold(f[0], "off") {
		set(squatter.VarWebCert, "", squatter.VarWebKey, "")
		c.out("% squatter: browsers are shown the relay's own certificate again")
		return tfe.Int(1)
	}
	if len(f) != 2 {
		if cfg.WebCert == "" {
			c.out("% squatter: no certificate for browsers. /relay cert <chain.pem> <key.pem> | off   (or put a TLS proxy in front and set only /relay address)")
			return tfe.Int(1)
		}
		c.out("% squatter: certificate for browsers: " + cfg.WebCert)
		c.webCertNotes(cfg)
		return tfe.Int(1)
	}
	a, err := squatter.ParseAddress(cfg.Address)
	if err != nil {
		c.out("% /relay cert: first /relay address <name>, the name the certificate is for")
		return tfe.Int(0)
	}
	files := [2]string{f[0], f[1]}
	for i, p := range files {
		if strings.HasPrefix(p, "~/") {
			p = filepath.Join(c.cfg.HomeDir, p[2:])
		}
		if abs, err := filepath.Abs(p); err == nil {
			p = abs
		}
		files[i] = p
	}
	if _, _, err := squatter.CheckWebCert(files[0], files[1], a.Host, c.cfg.Now()); err != nil {
		c.out("% /relay cert: " + err.Error())
		return tfe.Int(0)
	}
	set(squatter.VarWebCert, files[0], squatter.VarWebKey, files[1])
	cfg = c.sq.sq.Config()
	c.webCertNotes(cfg)
	c.out("% squatter: browsers asking for "+a.Host+":"+strconv.Itoa(portOrDefault(a.Port, c.sq.sq.Addr()))+" are shown that certificate; paired apps keep seeing the relay's own, so no pairing changes.",
		"  (to keep it: /set "+squatter.VarWebCert+"="+files[0]+" and /set "+squatter.VarWebKey+"="+files[1]+" in your startup file; renewed files are read again by themselves)")
	return tfe.Int(1)
}

func portOrDefault(port int, addr string) int {
	if port != 0 {
		return port
	}
	_, p, _ := net.SplitHostPort(addr)
	n, _ := strconv.Atoi(p)
	return n
}
