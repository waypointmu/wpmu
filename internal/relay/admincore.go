// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

// admincore.go is what an administrator can do to the relay: the rules, once. The HTTP admin API
// (admin.go) and wpmu's own /relayadmin (internal/client) both call these.
//
// A device id is a bearer secret (whoever has it can reattach the device's held game sessions), and
// a session's key contains it. Neither leaves here: administrators see and address both by hash.

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sort"
	"strings"
)

// ErrNoBridge and ErrNoAccounts say which part of the relay is not configured.
var (
	ErrNoBridge   = errors.New("the bridge is off")
	ErrNoAccounts = errors.New("player accounts are not configured")
)

// DeviceHash is how a device is shown to, and named by, an administrator.
func DeviceHash(device string) string {
	if device == "" {
		return ""
	}
	return shortHash("wpmu-relay-device:" + device)
}

func sessionHash(key string) string { return shortHash("wpmu-relay-session:" + key) }

func shortHash(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:8])
}

// SessionList is every live game session as an administrator sees it, oldest first: ID and
// Device are hashes.
func (a *Admin) SessionList() ([]SessionInfo, error) {
	if a.b == nil {
		return nil, ErrNoBridge
	}
	ss := a.b.Sessions()
	for i := range ss {
		ss[i].ID, ss[i].Device = sessionHash(ss[i].ID), DeviceHash(ss[i].Device)
	}
	sort.Slice(ss, func(i, j int) bool {
		if !ss[i].Created.Equal(ss[j].Created) {
			return ss[i].Created.Before(ss[j].Created)
		}
		return ss[i].ID < ss[j].ID
	})
	return ss, nil
}

// KickSession closes the session with this hash.
func (a *Admin) KickSession(hash string) (int, error) {
	if a.b == nil {
		return 0, ErrNoBridge
	}
	for _, s := range a.b.Sessions() {
		if sessionHash(s.ID) == hash && a.b.KickID(s.ID) {
			return 1, nil
		}
	}
	return 0, nil
}

func (a *Admin) deviceFor(hash string) (string, bool) {
	for _, s := range a.b.Sessions() {
		if s.Device != "" && DeviceHash(s.Device) == hash {
			return s.Device, true
		}
	}
	return "", false
}

// KickDevice closes every session of the device with this hash.
func (a *Admin) KickDevice(hash string) (int, error) {
	if a.b == nil {
		return 0, ErrNoBridge
	}
	if device, ok := a.deviceFor(hash); ok {
		return a.b.Kick(device), nil
	}
	return 0, nil
}

// KickUser closes every session of an account and signs it out.
func (a *Admin) KickUser(name string) (int, error) {
	if a.b == nil {
		return 0, ErrNoBridge
	}
	if a.tokens != nil {
		a.tokens.Revoke(name)
	}
	return a.b.KickUser(name), nil
}

// SetIdentityCap sets or clears (0) the session cap of "u:<account>" or "d:<device hash>".
func (a *Admin) SetIdentityCap(identity string, max int) error {
	if a.b == nil {
		return ErrNoBridge
	}
	if !strings.HasPrefix(identity, "u:") && !strings.HasPrefix(identity, "d:") {
		return errors.New("identity must be u:<name> or d:<device>")
	}
	if max < 0 || max > 64 {
		return errors.New("maxSessions must be 0..64")
	}
	if hash, ok := strings.CutPrefix(identity, "d:"); ok {
		device, found := a.deviceFor(hash)
		if !found {
			return errors.New("no session belongs to that device")
		}
		identity = "d:" + device
	}
	a.b.SetCap(identity, max)
	return nil
}

// Limits are the bridge's runtime caps.
func (a *Admin) Limits() (Limits, error) {
	if a.b == nil {
		return Limits{}, ErrNoBridge
	}
	return a.b.Limits(), nil
}

// ApplyLimits checks and sets the runtime caps.
func (a *Admin) ApplyLimits(l Limits) error {
	if a.b == nil {
		return ErrNoBridge
	}
	for _, c := range []struct {
		name        string
		v, min, max int
	}{
		{"maxClients", l.MaxClients, 1, 4096}, {"maxPerIP", l.MaxPerIP, 0, 4096},
		{"maxSessions", l.MaxSessions, 1, 4096}, {"maxPerDevice", l.MaxPerDevice, 0, 64},
		{"holdTime", l.HoldTime, -1, maxHoldSeconds},
	} {
		if c.v < c.min || c.v > c.max {
			return errors.New(c.name + " must be " + itoaSigned(c.min) + ".." + itoa(c.max))
		}
	}
	a.b.SetLimits(l)
	return nil
}

func itoaSigned(n int) string {
	if n < 0 {
		return "-" + itoa(-n)
	}
	return itoa(n)
}

// Announce sends a message to every session on the relay and to the operator's console.
func (a *Admin) Announce(message string) (int, error) {
	if a.b == nil {
		return 0, ErrNoBridge
	}
	msg := strings.TrimSpace(message)
	if msg == "" || len(msg) > 500 {
		return 0, errors.New("a message of 1-500 characters is required")
	}
	n := a.b.Wall(msg)
	if a.onWall != nil {
		a.onWall(msg)
	}
	return n, nil
}

// Accounts lists the player accounts.
func (a *Admin) Accounts() ([]Player, error) {
	if a.players == nil {
		return nil, ErrNoAccounts
	}
	return a.players.List(), nil
}

// CreateAccount adds a player account.
func (a *Admin) CreateAccount(p Player, password string) (Player, error) {
	if a.players == nil {
		return Player{}, ErrNoAccounts
	}
	return a.players.Create(p, password)
}

// UpdateAccount changes an account (an empty password keeps the old one). A new password or a
// disabled account signs the player out; a disabled account's sessions are closed.
func (a *Admin) UpdateAccount(name string, p Player, password string) (Player, error) {
	if a.players == nil {
		return Player{}, ErrNoAccounts
	}
	out, err := a.players.Update(name, p, password)
	if err != nil {
		return Player{}, err
	}
	if a.tokens != nil && (password != "" || !out.Enabled) {
		a.tokens.Revoke(name)
	}
	if !out.Enabled && a.b != nil {
		a.b.KickUser(name)
	}
	return out, nil
}

// DeleteAccount removes an account, signs it out and closes its sessions.
func (a *Admin) DeleteAccount(name string) error {
	if a.players == nil {
		return ErrNoAccounts
	}
	if err := a.players.Delete(name); err != nil {
		return err
	}
	if a.tokens != nil {
		a.tokens.Revoke(name)
	}
	if a.b != nil {
		a.b.KickUser(name)
	}
	return nil
}

// Groups lists the account groups.
func (a *Admin) Groups() ([]Group, error) {
	if a.players == nil {
		return nil, ErrNoAccounts
	}
	return a.players.ListGroups(), nil
}

// SaveGroup creates or changes a group.
func (a *Admin) SaveGroup(g Group) (Group, error) {
	if a.players == nil {
		return Group{}, ErrNoAccounts
	}
	return a.players.PutGroup(g)
}

// RemoveGroup deletes a group.
func (a *Admin) RemoveGroup(name string) error {
	if a.players == nil {
		return ErrNoAccounts
	}
	return a.players.DeleteGroup(name)
}

// Config is the relay's configuration, for display.
func (a *Admin) Config() Config { return a.cfg }
