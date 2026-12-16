// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

var (
	ErrUserExists = errors.New("relay: that user already exists")
	ErrNoUser     = errors.New("relay: no such user")
	ErrBadName    = errors.New("relay: a user name is 1-64 printable characters")
)

// Player is one player account as the admin API shows it (never the password hash).
type Player struct {
	Name        string     `json:"name"`
	Group       string     `json:"group,omitempty"`
	Enabled     bool       `json:"enabled"`
	MaxSessions int        `json:"maxSessions,omitempty"` // 0: the relay's per-device limit
	HoldTime    int        `json:"holdTime,omitempty"`    // seconds kept after detach; -1 forever; 0 relay default
	Expires     *time.Time `json:"expires,omitempty"`
	Created     time.Time  `json:"created,omitempty"`
}

// Active says whether the account may connect now.
func (p Player) Active(now time.Time) bool {
	return p.Enabled && (p.Expires == nil || now.Before(*p.Expires))
}

type account struct {
	Name         string     `json:"name"`
	PasswordHash string     `json:"passwordHash,omitempty"`
	Group        string     `json:"group,omitempty"`
	Plan         string     `json:"plan,omitempty"` // legacy from an early build; read as Group
	Enabled      *bool      `json:"enabled,omitempty"`
	MaxSessions  int        `json:"maxSessions,omitempty"`
	HoldTime     int        `json:"holdTime,omitempty"`
	Expires      *time.Time `json:"expires,omitempty"`
	Created      time.Time  `json:"created,omitempty"`
}

func (a account) enabled() bool { return a.Enabled == nil || *a.Enabled }

func (a account) player() Player {
	return Player{Name: a.Name, Group: a.Group, Enabled: a.enabled(), MaxSessions: a.MaxSessions, HoldTime: a.HoldTime, Expires: a.Expires, Created: a.Created}
}

// Group is a set of defaults an account may belong to (for now: its session cap).
type Group struct {
	Name        string `json:"name"`
	MaxSessions int    `json:"maxSessions,omitempty"`
	HoldTime    int    `json:"holdTime,omitempty"`
}

type groupAccount struct {
	Name        string `json:"name"`
	MaxSessions int    `json:"maxSessions,omitempty"`
	HoldTime    int    `json:"holdTime,omitempty"`
}

type usersFile struct {
	Users  []account      `json:"users"`
	Groups []groupAccount `json:"groups,omitempty"`
}

// UserStore is the player account store the relay reads and administers. The core asks it for
// records and checks, and enforces the limits itself; a store supplies data, it does not decide
// policy. Users (the JSON file below) is the built-in implementation.
type UserStore interface {
	Load() error
	List() []Player
	Get(name string) (Player, bool)
	Create(p Player, password string) (Player, error)
	Update(name string, p Player, password string) (Player, error)
	Delete(name string) error
	Authenticate(name, password string) (Player, bool)
	MaxSessions(name string) int
	HoldTime(name string) int
	GroupHold(name string) int
	GroupMax(name string) int
	ListGroups() []Group
	PutGroup(g Group) (Group, error)
	DeleteGroup(name string) error
}

var _ UserStore = (*Users)(nil)

// Users is the JSON-file account store: the file is rewritten atomically on each change.
type Users struct {
	mu     sync.Mutex
	path   string
	by     map[string]account
	groups map[string]groupAccount
}

func NewUsers(path string) *Users {
	return &Users{path: path, by: map[string]account{}, groups: map[string]groupAccount{}}
}

// Load reads the file; a missing file is an empty store.
func (u *Users) Load() error {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.path == "" {
		return nil
	}
	b, err := os.ReadFile(u.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var f usersFile
	if err := json.Unmarshal(b, &f); err != nil {
		return fmt.Errorf("relay: users file %s: %w", u.path, err)
	}
	for _, a := range f.Users {
		if a.Group == "" && a.Plan != "" {
			a.Group = a.Plan
		}
		a.Plan = ""
		if a.Name != "" {
			u.by[a.Name] = a
		}
	}
	for _, g := range f.Groups {
		if g.Name != "" {
			u.groups[g.Name] = g
		}
	}
	return nil
}

func (u *Users) saveLocked() error {
	if u.path == "" {
		return errors.New("relay: no users file configured")
	}
	if err := os.MkdirAll(filepath.Dir(u.path), 0o700); err != nil {
		return err
	}
	f := usersFile{Users: make([]account, 0, len(u.by)), Groups: make([]groupAccount, 0, len(u.groups))}
	for _, a := range u.by {
		f.Users = append(f.Users, a)
	}
	sort.Slice(f.Users, func(i, j int) bool { return f.Users[i].Name < f.Users[j].Name })
	for _, g := range u.groups {
		f.Groups = append(f.Groups, g)
	}
	sort.Slice(f.Groups, func(i, j int) bool { return f.Groups[i].Name < f.Groups[j].Name })
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	tmp := u.path + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, u.path)
}

const maxHoldSeconds = 7 * 24 * 3600

func validHold(n int) bool { return n >= -1 && n <= maxHoldSeconds }

func validName(name string) bool {
	if name == "" || len(name) > 64 {
		return false
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

// List returns every account, sorted by name.
func (u *Users) List() []Player {
	u.mu.Lock()
	defer u.mu.Unlock()
	out := make([]Player, 0, len(u.by))
	for _, a := range u.by {
		out = append(out, a.player())
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Get returns one account.
func (u *Users) Get(name string) (Player, bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	a, ok := u.by[name]
	return a.player(), ok
}

// MaxSessions is the account's own session cap (0: the relay default).
func (u *Users) MaxSessions(name string) int {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.by[name].MaxSessions
}

// Create adds an account with a password.
func (u *Users) Create(p Player, password string) (Player, error) {
	name := strings.TrimSpace(p.Name)
	if !validName(name) {
		return Player{}, ErrBadName
	}
	if strings.TrimSpace(password) == "" {
		return Player{}, errors.New("relay: a password is required")
	}
	if !validHold(p.HoldTime) {
		return Player{}, errors.New("relay: holdTime is -1 (forever) or 0..604800 seconds")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return Player{}, err
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if _, ok := u.by[name]; ok {
		return Player{}, ErrUserExists
	}
	enabled := p.Enabled
	a := account{Name: name, PasswordHash: string(hash), Group: p.Group, Enabled: &enabled, MaxSessions: p.MaxSessions, HoldTime: p.HoldTime, Expires: p.Expires, Created: time.Now()}
	u.by[name] = a
	if err := u.saveLocked(); err != nil {
		delete(u.by, name)
		return Player{}, err
	}
	return a.player(), nil
}

// Update changes an account; an empty password keeps the old one.
func (u *Users) Update(name string, p Player, password string) (Player, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	a, ok := u.by[name]
	if !ok {
		return Player{}, ErrNoUser
	}
	if !validHold(p.HoldTime) {
		return Player{}, errors.New("relay: holdTime is -1 (forever) or 0..604800 seconds")
	}
	if strings.TrimSpace(password) != "" {
		hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if err != nil {
			return Player{}, err
		}
		a.PasswordHash = string(hash)
	}
	a.Group = p.Group
	a.MaxSessions = p.MaxSessions
	a.HoldTime = p.HoldTime
	a.Expires = p.Expires
	a.Enabled = &p.Enabled
	u.by[name] = a
	if err := u.saveLocked(); err != nil {
		return Player{}, err
	}
	return a.player(), nil
}

// Delete removes an account.
func (u *Users) Delete(name string) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	if _, ok := u.by[name]; !ok {
		return ErrNoUser
	}
	old := u.by[name]
	delete(u.by, name)
	if err := u.saveLocked(); err != nil {
		u.by[name] = old
		return err
	}
	return nil
}

// Authenticate checks a password and returns the active account.
func (u *Users) Authenticate(name, password string) (Player, bool) {
	u.mu.Lock()
	a, ok := u.by[name]
	u.mu.Unlock()
	if !ok {
		return Player{}, false
	}
	if bcrypt.CompareHashAndPassword([]byte(a.PasswordHash), []byte(password)) != nil {
		return Player{}, false
	}
	p := a.player()
	if !p.Active(time.Now()) {
		return Player{}, false
	}
	return p, true
}

// HoldTime is an account's own session preservation time (0: relay default; -1: forever).
func (u *Users) HoldTime(name string) int {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.by[name].HoldTime
}

// GroupHold is a group's preservation time (0: relay default; -1: forever).
func (u *Users) GroupHold(name string) int {
	if name == "" {
		return 0
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.groups[name].HoldTime
}

// GroupMax is a group's session cap (0: none).
func (u *Users) GroupMax(name string) int {
	if name == "" {
		return 0
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.groups[name].MaxSessions
}

// ListGroups returns every group, sorted by name.
func (u *Users) ListGroups() []Group {
	u.mu.Lock()
	defer u.mu.Unlock()
	out := make([]Group, 0, len(u.groups))
	for _, g := range u.groups {
		out = append(out, Group{Name: g.Name, MaxSessions: g.MaxSessions, HoldTime: g.HoldTime})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// PutGroup creates or changes a group.
func (u *Users) PutGroup(g Group) (Group, error) {
	name := strings.TrimSpace(g.Name)
	if !validName(name) {
		return Group{}, ErrBadName
	}
	if g.MaxSessions < 0 || g.MaxSessions > 64 {
		return Group{}, errors.New("relay: a group's max sessions is 0..64")
	}
	if !validHold(g.HoldTime) {
		return Group{}, errors.New("relay: holdTime is -1 (forever) or 0..604800 seconds")
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	u.groups[name] = groupAccount{Name: name, MaxSessions: g.MaxSessions, HoldTime: g.HoldTime}
	if err := u.saveLocked(); err != nil {
		return Group{}, err
	}
	return Group{Name: name, MaxSessions: g.MaxSessions, HoldTime: g.HoldTime}, nil
}

// DeleteGroup removes a group; accounts in it keep their membership name but lose its defaults.
func (u *Users) DeleteGroup(name string) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	if _, ok := u.groups[name]; !ok {
		return ErrNoUser
	}
	old := u.groups[name]
	delete(u.groups, name)
	if err := u.saveLocked(); err != nil {
		u.groups[name] = old
		return err
	}
	return nil
}
