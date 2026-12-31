// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package online

// Signing in, always on the website's account page, never by typing a password into wpmu.
//
// On this computer: wpmu listens on a loopback port and names /account/?key=KEY&port=PORT, KEY being
// random and good for this attempt. The page posts a refresh token to the port.
//
// Over SSH the browser is on another computer and cannot reach that port: /account/?key=KEY&code=1
// shows one line, the token locked with KEY, which the player pastes into wpmu. Change the format
// together with the website (app-signin.ts, signInCode).

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// Wait is how long a sign-in may take.
const Wait = 5 * time.Minute

const (
	signInPage   = "/account/"
	callbackPath = "/callback"
	codePrefix   = "wpmu1."
	codeAAD      = "wpmu-signin-v1"
)

// Attempt is one sign-in under way.
type Attempt struct {
	c    *Client
	key  string
	Page string // the address to open; it holds the attempt's key
	ln   net.Listener
}

func (c *Client) attempt() (*Attempt, url.Values, error) {
	if c.cfg.Site == "" || c.cfg.Auth == "" {
		return nil, nil, errors.New("Waypoint Online is not configured")
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return nil, nil, err
	}
	a := &Attempt{c: c, key: base64.RawURLEncoding.EncodeToString(b)}
	return a, url.Values{"key": {a.key}, "app": {"wpmu"}}, nil
}

// BeginCode starts a sign-in that ends with a pasted code.
func (c *Client) BeginCode() (*Attempt, error) {
	a, q, err := c.attempt()
	if err != nil {
		return nil, err
	}
	q.Set("code", "1")
	a.Page = c.cfg.Site + signInPage + "?" + q.Encode()
	return a, nil
}

// Check says why code is not this attempt's.
func (a *Attempt) Check(code string) error {
	_, err := openCode(a.key, code)
	return err
}

// Redeem finishes a code sign-in.
func (a *Attempt) Redeem(ctx context.Context, code string) error {
	refresh, err := openCode(a.key, code)
	if err != nil {
		return err
	}
	return a.c.redeem(ctx, refresh)
}

func openCode(key, code string) (string, error) {
	bad := errors.New("that is not the code from the page wpmu named (copy the whole line, from this attempt)")
	raw, err := base64.RawURLEncoding.DecodeString(key)
	if err != nil {
		return "", bad
	}
	rest, ok := strings.CutPrefix(strings.Join(strings.Fields(code), ""), codePrefix)
	if !ok {
		return "", bad
	}
	sealed, err := base64.RawURLEncoding.DecodeString(rest)
	if err != nil || len(sealed) < 12+16 || len(sealed) > 8<<10 {
		return "", bad
	}
	block, err := aes.NewCipher(raw)
	if err != nil {
		return "", bad
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", bad
	}
	plain, err := gcm.Open(nil, sealed[:12], sealed[12:], []byte(codeAAD))
	if err != nil {
		return "", bad
	}
	return string(plain), nil
}

// BeginLoopback starts a sign-in the browser on this computer finishes by itself; Wait waits for it.
func (c *Client) BeginLoopback() (*Attempt, error) {
	a, q, err := c.attempt()
	if err != nil {
		return nil, err
	}
	a.ln, err = net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("sign-in needs a port on this computer: %w", err)
	}
	q.Set("port", strconv.Itoa(a.ln.Addr().(*net.TCPAddr).Port))
	a.Page = c.cfg.Site + signInPage + "?" + q.Encode()
	return a, nil
}

// Wait waits for the page to hand the sign-in over, and finishes it.
func (a *Attempt) Wait(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, Wait)
	defer cancel()
	host := a.ln.Addr().String()
	site := ""
	if u, err := url.Parse(a.c.cfg.Site); err == nil {
		site = u.Scheme + "://" + u.Host
	}
	// back sends the browser to the website's page for how it went; nothing secret is in that address
	back := func(w http.ResponseWriter, r *http.Request, why string) {
		q := "?app=done"
		if why != "" {
			q = "?app=failed&why=" + why
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		http.Redirect(w, r, a.c.cfg.Site+signInPage+q, http.StatusSeeOther)
	}
	var used atomic.Bool
	got := make(chan url.Values, 1)
	done := make(chan string, 1)
	srv := &http.Server{ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 20 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// a form posted by the website's page, to this address, and nothing else
		if r.Method != http.MethodPost || r.URL.Path != callbackPath || r.Host != host || r.Header.Get("Origin") != site {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte("This address only takes the sign-in of wpmu."))
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
		if err := r.ParseForm(); err != nil || subtle.ConstantTimeCompare([]byte(r.PostForm.Get("key")), []byte(a.key)) != 1 {
			back(w, r, "expired")
			return
		}
		if !used.CompareAndSwap(false, true) {
			back(w, r, "used")
			return
		}
		got <- r.PostForm
		select {
		case why := <-done:
			back(w, r, why)
		case <-r.Context().Done():
		}
	})}
	go func() { _ = srv.Serve(a.ln) }()
	defer func() {
		wait, stop := context.WithTimeout(context.Background(), 2*time.Second)
		defer stop()
		if srv.Shutdown(wait) != nil {
			_ = srv.Close()
		}
	}()
	why := "refused"
	defer func() { done <- why }() // runs before the server is shut down
	var form url.Values
	select {
	case form = <-got:
	case <-ctx.Done():
		return errors.New("the sign-in was not finished in time; try again")
	}
	refresh := form.Get("refresh_token")
	if form.Get("error") != "" || refresh == "" {
		why = "cancelled"
		return errors.New("the sign-in was cancelled in the browser")
	}
	if err := a.c.redeem(ctx, refresh); err != nil {
		return err
	}
	why = ""
	return nil
}

// Cancel gives up a loopback attempt that is not being waited for.
func (a *Attempt) Cancel() {
	if a.ln != nil {
		_ = a.ln.Close()
	}
}

// Remote reports a shell on another computer, where no browser of the player's can be reached.
func Remote() bool { return os.Getenv("SSH_CONNECTION") != "" || os.Getenv("SSH_TTY") != "" }

// OpenBrowser opens page in the player's browser ($BROWSER when set), if this computer has one.
func OpenBrowser(page string) error {
	var cmd *exec.Cmd
	switch b := os.Getenv("BROWSER"); {
	case b != "":
		cmd = exec.Command(b, page)
	case runtime.GOOS == "darwin":
		cmd = exec.Command("open", page)
	case runtime.GOOS == "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", page)
	case os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "":
		return errors.New("there is no desktop here")
	default:
		cmd = exec.Command("xdg-open", page)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
