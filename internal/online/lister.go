// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package online

// Keeping this computer's relay listed, or not. It runs in the wpmu that is the relay.

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/waypointmu/waypointmu/swp/account"
)

const (
	listPoll  = 3 * time.Second // how soon a command typed elsewhere takes effect
	listAgain = 10 * time.Minute
	listRetry = time.Minute
)

// Relay is what the lister asks: the relay as it would be listed, whether this process is running
// one, and whether it should be listed (a passphrase is set and it has an address).
type Relay func() (r account.Relay, running, want bool)

// List keeps the relay listed as get says until ctx ends. A relay stays listed when wpmu quits.
// say is told when the state changes.
func (c *Client) List(ctx context.Context, get Relay, say func(string)) {
	var mine, sig, said string
	var next time.Time
	tell := func(msg string) {
		if msg != said {
			said = msg
			if msg != "" {
				say(msg)
			}
		}
	}
	t := time.NewTicker(listPoll)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		r, running, want := get()
		if ctx.Err() != nil {
			return
		}
		allowed := c.Allowed()
		switch {
		case running && want && allowed:
			s := r.ID + "\x00" + r.Name + "\x00" + strings.Join(r.Addresses, " ") + "\x00" + r.Fingerprint
			// taken off by a command in another process: put it back when allowed again
			if s == sig && !time.Now().After(next) && slices.Contains(c.Listed(), r.ID) {
				continue
			}
			if s == sig && !time.Now().After(next) && mine == "" {
				continue // it failed: wait
			}
			sig = s
			err := c.Publish(ctx, r)
			switch {
			case errors.Is(err, ErrSignedOut):
				mine = ""
				tell("Your Waypoint Online sign-in has ended: your relay is no longer paired with from the account (/online login).")
				next = time.Now().Add(listRetry)
			case err != nil:
				mine, next = "", time.Now().Add(listRetry)
				tell("Your relay could not be listed in your account: " + err.Error())
			default:
				mine, next = r.ID, time.Now().Add(listAgain)
				tell("Your relay \"" + account.Clean(r.Name) + "\" is listed in your account at " + strings.Join(r.Addresses, ", "))
			}
		default:
			// off the list: what this process listed, or what was left listed for the relay it runs
			id := mine
			if id == "" && running {
				id = r.ID
			}
			sig = ""
			if id == "" || !slices.Contains(c.Listed(), id) {
				mine = ""
				continue
			}
			if time.Now().Before(next) && mine == "" {
				continue
			}
			if err := c.Unpublish(ctx, id); err != nil {
				mine, next = "", time.Now().Add(listRetry)
				tell("Your relay could not be taken off your account: " + err.Error())
				continue
			}
			mine = ""
			tell("Your relay is no longer listed in your account.")
		}
	}
}
