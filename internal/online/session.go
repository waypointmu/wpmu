// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package online

// The sign-in and what goes with it, in <data folder>/online/. Several wpmus may share the folder
// (a relay running headless, the commands typed elsewhere), so every change is made under one file
// lock: refresh tokens rotate, and two of them renewing at once would end the sign-in.

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/waypointmu/waypointmu/swp/account"
)

// ErrSignedOut: no usable sign-in.
var ErrSignedOut = errors.New("sign in to Waypoint Online first (/online login)")

type session struct {
	Refresh string `json:"refresh_token"`
	ID      string `json:"id"`
	Email   string `json:"email"`
}

type state struct {
	// Disconnected: the player took this computer's relay off the account (/online disconnect).
	Disconnected bool `json:"disconnected,omitempty"`
	// Listed are the ids of the relays this computer has in the account.
	Listed []string `json:"listed,omitempty"`
}

// Client is this computer's Waypoint Online.
type Client struct {
	cfg  Config
	dir  string
	http *http.Client

	mu      sync.Mutex
	access  string
	from    string // the refresh token access came with
	expires time.Time
}

// New uses the folder dir. It reads nothing and asks no server.
func New(dir string, cfg Config) *Client {
	return &Client{cfg: cfg, dir: dir, http: &http.Client{Timeout: 15 * time.Second,
		// a redirected POST would carry its token somewhere else
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

// Config is the addresses in use.
func (c *Client) Config() Config { return c.cfg }

func (c *Client) api() account.API {
	return account.API{Rest: c.cfg.Rest, Key: c.cfg.APIKey, HTTP: c.http}
}

func readFile(path string, v any) {
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, v)
	}
}

func (c *Client) write(name string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(c.dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(c.dir, "."+name+"-*") // mode 0600
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, werr := tmp.Write(b)
	if err := errors.Join(werr, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(c.dir, name))
}

func (c *Client) session() session {
	var s session
	readFile(filepath.Join(c.dir, "session.json"), &s)
	return s
}

func (c *Client) state() state {
	var s state
	readFile(filepath.Join(c.dir, "state.json"), &s)
	return s
}

func (c *Client) lock() (func(), error) {
	if err := os.MkdirAll(c.dir, 0o700); err != nil {
		return nil, err
	}
	return lockFile(filepath.Join(c.dir, "lock"))
}

func (c *Client) change(f func(*state)) error {
	unlock, err := c.lock()
	if err != nil {
		return err
	}
	defer unlock()
	s := c.state()
	f(&s)
	return c.write("state.json", s)
}

// Who is the signed-in account's address ("" and false when signed out). It asks no server.
func (c *Client) Who() (email string, signedIn bool) {
	s := c.session()
	return account.Clean(s.Email), s.Refresh != ""
}

// Disconnected reports /online disconnect.
func (c *Client) Disconnected() bool { return c.state().Disconnected }

// Listed are the ids of the relays this computer has in the account.
func (c *Client) Listed() []string { return c.state().Listed }

// Allowed reports whether this computer's relay may be listed and paired with from the account.
func (c *Client) Allowed() bool {
	return c.session().Refresh != "" && !c.state().Disconnected
}

type tokens struct {
	Access  string  `json:"access_token"`
	Refresh string  `json:"refresh_token"`
	Expires float64 `json:"expires_in"`
	User    struct {
		ID    string `json:"id"`
		Email string `json:"email"`
	} `json:"user"`
}

type refused struct{ status int }

func (r refused) Error() string { return fmt.Sprintf("the sign-in server said %d", r.status) }

func (c *Client) post(ctx context.Context, at, token string, body, out any) error {
	b, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, at, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if c.cfg.APIKey != "" {
		req.Header.Set("apikey", c.cfg.APIKey)
	}
	res, err := c.http.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return fmt.Errorf("Waypoint Online cannot be reached: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return refused{res.StatusCode}
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(out)
}

// keep writes a token answer. The caller holds the lock.
func (c *Client) keep(t tokens) error {
	if t.Access == "" || t.Refresh == "" {
		return errors.New("the sign-in server gave an answer wpmu does not understand")
	}
	s := session{Refresh: t.Refresh, ID: t.User.ID, Email: t.User.Email}
	if parts := strings.Split(t.Access, "."); len(parts) == 3 && (s.ID == "" || s.Email == "") {
		var cl struct {
			Sub   string `json:"sub"`
			Email string `json:"email"`
		}
		if b, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "=")); err == nil && json.Unmarshal(b, &cl) == nil {
			s.ID, s.Email = orStr(s.ID, cl.Sub), orStr(s.Email, cl.Email)
		}
	}
	if err := c.write("session.json", s); err != nil {
		return fmt.Errorf("the sign-in could not be kept: %w", err)
	}
	life := t.Expires
	if life <= 0 {
		life = 3600
	}
	c.mu.Lock()
	c.access, c.from, c.expires = t.Access, t.Refresh, time.Now().Add(time.Duration(life)*time.Second)
	c.mu.Unlock()
	return nil
}

func orStr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// token is a current access token, renewed when it is nearly spent.
func (c *Client) token(ctx context.Context) (string, error) {
	unlock, err := c.lock()
	if err != nil {
		return "", err
	}
	defer unlock()
	s := c.session()
	if s.Refresh == "" {
		return "", ErrSignedOut
	}
	c.mu.Lock()
	access, from, expires := c.access, c.from, c.expires
	c.mu.Unlock()
	if access != "" && from == s.Refresh && time.Until(expires) > time.Minute {
		return access, nil
	}
	var t tokens
	if err := c.post(ctx, c.cfg.Auth+"/token?grant_type=refresh_token", "", map[string]string{"refresh_token": s.Refresh}, &t); err != nil {
		var r refused
		// only the server saying no signs the player out; a network failure does not
		if errors.As(err, &r) && r.status >= 400 && r.status < 500 && r.status != 429 {
			_ = os.Remove(filepath.Join(c.dir, "session.json"))
			return "", ErrSignedOut
		}
		return "", err
	}
	if err := c.keep(t); err != nil {
		return "", err
	}
	return t.Access, nil
}

// redeem turns the refresh token a sign-in handed over into this computer's sign-in.
func (c *Client) redeem(ctx context.Context, refresh string) error {
	var t tokens
	if err := c.post(ctx, c.cfg.Auth+"/token?grant_type=refresh_token", "", map[string]string{"refresh_token": refresh}, &t); err != nil {
		return fmt.Errorf("the sign-in could not be finished: %w", err)
	}
	unlock, err := c.lock()
	if err != nil {
		return err
	}
	defer unlock()
	return c.keep(t)
}

// Relays is the account's list.
func (c *Client) Relays(ctx context.Context) ([]account.Relay, error) {
	t, err := c.token(ctx)
	if err != nil {
		return nil, err
	}
	return c.api().List(ctx, t)
}

// Publish lists r in the account.
func (c *Client) Publish(ctx context.Context, r account.Relay) error {
	t, err := c.token(ctx)
	if err != nil {
		return err
	}
	if c.state().Disconnected {
		return nil
	}
	if err := c.api().Publish(ctx, t, r); err != nil {
		return err
	}
	return c.change(func(s *state) {
		if !slices.Contains(s.Listed, r.ID) {
			s.Listed = append(s.Listed, r.ID)
		}
	})
}

// Unpublish takes the relay id off the account.
func (c *Client) Unpublish(ctx context.Context, id string) error {
	t, err := c.token(ctx)
	if err != nil {
		return err
	}
	if err := c.api().Unpublish(ctx, t, id); err != nil {
		return err
	}
	return c.change(func(s *state) { s.Listed = slices.DeleteFunc(s.Listed, func(x string) bool { return x == id }) })
}

func (c *Client) unpublishAll(ctx context.Context) error {
	var errs []error
	for _, id := range c.Listed() {
		errs = append(errs, c.Unpublish(ctx, id))
	}
	return errors.Join(errs...)
}

// Disconnect stops pairing from the account at once and takes this computer's relay off the list.
// The error is about the list only.
func (c *Client) Disconnect(ctx context.Context) error {
	if err := c.change(func(s *state) { s.Disconnected = true }); err != nil {
		return err
	}
	if _, in := c.Who(); !in {
		return nil
	}
	return c.unpublishAll(ctx)
}

// Connect undoes Disconnect.
func (c *Client) Connect() error { return c.change(func(s *state) { s.Disconnected = false }) }

// SignOut takes this computer's relay off the account and ends the sign-in. The server not
// answering does not keep the player signed in; the error says the listing may remain.
func (c *Client) SignOut(ctx context.Context) error {
	if _, in := c.Who(); !in {
		return ErrSignedOut
	}
	t, terr := c.token(ctx)
	var uerr error
	if terr == nil {
		uerr = c.unpublishAll(ctx)
		if t2, err := c.token(ctx); err == nil {
			t = t2
		}
	} else if len(c.Listed()) > 0 {
		uerr = terr
	}
	unlock, err := c.lock()
	if err != nil {
		return err
	}
	_ = os.Remove(filepath.Join(c.dir, "session.json"))
	unlock()
	c.mu.Lock()
	c.access, c.from = "", ""
	c.mu.Unlock()
	if terr == nil {
		_ = c.post(ctx, c.cfg.Auth+"/logout?scope=local", t, struct{}{}, nil)
	}
	if uerr != nil {
		return fmt.Errorf("signed out here, but your relay may still be listed in the account: %w", uerr)
	}
	return nil
}
