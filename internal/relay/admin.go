// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

import (
	"crypto/subtle"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// AuthUser is one administrator in the auth file.
type AuthUser struct {
	Name         string `json:"name"`
	Role         string `json:"role"`                   // "admin"
	PasswordHash string `json:"passwordHash,omitempty"` // bcrypt; preferred over Password
	Password     string `json:"password,omitempty"`     // plaintext, development only
}

// AuthFile is the auth.json schema (relay_auth_file).
type AuthFile struct {
	Users []AuthUser `json:"users"`
}

// Admin serves the admin API, authenticated against the auth file. It is a route of the relay
// server (relay.waypointmu.net), never the anonymous player channel.
type Admin struct {
	cfg     Config
	log     *slog.Logger
	users   []AuthUser
	players *Users
	tokens  *Tokens
	b       *Bridge // for health counts; nil when the bridge is off
	onWall  func(string)

	// admins is the operator presence: who has used the admin API recently. It is not a game
	// session — the Sessions table is game connections — but it answers "am I shown as here?".
	mu     sync.Mutex
	admins map[string]time.Time

	throttle throttle // failed sign-ins by address, admin and player
}

// adminOnlineWindow is how long a signed-in operator is shown as online.
const adminOnlineWindow = 10 * time.Minute

// seen records an authenticated admin and prunes old presence.
func (a *Admin) seen(name string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.admins == nil {
		a.admins = make(map[string]time.Time)
	}
	now := time.Now()
	a.admins[name] = now
	for n, t := range a.admins {
		if n != name && now.Sub(t) > adminOnlineWindow {
			delete(a.admins, n)
		}
	}
}

// adminList returns the operators online, marking the caller.
func (a *Admin) adminList(me string) []map[string]any {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	out := make([]map[string]any, 0, len(a.admins))
	for n, t := range a.admins {
		if n != me && now.Sub(t) > adminOnlineWindow {
			delete(a.admins, n)
			continue
		}
		out = append(out, map[string]any{"name": n, "lastSeen": t.UTC().Format(time.RFC3339), "me": n == me})
	}
	sort.Slice(out, func(i, j int) bool { return out[i]["name"].(string) < out[j]["name"].(string) })
	return out
}

// SetWall gives the admin a way to also announce to the local client's console.
func (a *Admin) SetWall(f func(string)) { a.onWall = f }

// SetPlayers gives the admin the player accounts and access tokens.
func (a *Admin) SetPlayers(players *Users, tokens *Tokens) {
	a.players, a.tokens = players, tokens
}

// NewAdmin builds the admin API, loading the auth file if one is configured.
func NewAdmin(cfg Config, log *slog.Logger) *Admin {
	if log == nil {
		log = slog.Default()
	}
	a := &Admin{cfg: cfg, log: log}
	if cfg.AuthFile != "" {
		if u, err := loadAuth(cfg.AuthFile); err != nil {
			log.Warn("relay: auth file not loaded", "path", cfg.AuthFile, "err", err)
		} else {
			for _, user := range u {
				// A plaintext password is a development convenience only.
				if user.PasswordHash == "" && !cfg.AllowLocal {
					log.Warn("relay: administrator ignored: a passwordHash (bcrypt) is required unless relay_allow_local is on", "name", user.Name)
					continue
				}
				a.users = append(a.users, user)
			}
		}
	}
	return a
}

// SetBridge attaches the bridge so /admin/health can report live connection counts.
func (a *Admin) SetBridge(b *Bridge) { a.b = b }

func loadAuth(path string) ([]AuthUser, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var f AuthFile
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, err
	}
	return f.Users, nil
}

// HashPassword returns a bcrypt hash for the auth file.
func HashPassword(pass string) (string, error) {
	h, err := bcrypt.GenerateFromPassword([]byte(pass), bcrypt.DefaultCost)
	return string(h), err
}

// Handler serves the admin endpoint.
func (a *Admin) Handler() http.Handler {
	return http.HandlerFunc(a.serve)
}

func (a *Admin) cors(w http.ResponseWriter, r *http.Request, methods string) bool {
	if origin := r.Header.Get("Origin"); origin != "" && a.originOK(origin) {
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Vary", "Origin")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
		w.Header().Set("Access-Control-Allow-Methods", methods)
	}
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return true
	}
	return false
}

func (a *Admin) serve(w http.ResponseWriter, r *http.Request) {
	if a.cors(w, r, "GET, PUT, POST, DELETE, OPTIONS") {
		return
	}
	if len(a.users) == 0 {
		http.Error(w, "no administrators configured", http.StatusForbidden)
		return
	}
	ip := clientIP(r, a.cfg.TrustedProxies)
	if a.throttle.refuse(w, ip) {
		return
	}
	user, ok := a.authenticate(r)
	if !ok {
		if _, _, tried := r.BasicAuth(); tried {
			a.throttle.failed(ip)
		}
		w.Header().Set("WWW-Authenticate", `Basic realm="waypointmu-relay"`)
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	a.seen(user)
	path := strings.TrimRight(r.URL.Path, "/")
	switch {
	case path == a.cfg.AdminPath || path == a.cfg.AdminPath+"/health":
		a.health(w, user)
	case path == a.cfg.AdminPath+"/sessions":
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		a.sessions(w, user)
	case path == a.cfg.AdminPath+"/limits":
		a.limits(w, r)
	case path == a.cfg.AdminPath+"/kick":
		a.kick(w, r)
	case path == a.cfg.AdminPath+"/caps":
		a.caps(w, r)
	case path == a.cfg.AdminPath+"/wall":
		a.wall(w, r)
	case path == a.cfg.AdminPath+"/users":
		a.usersList(w, r)
	case path == a.cfg.AdminPath+"/groups":
		a.groupsList(w, r)
	case strings.HasPrefix(path, a.cfg.AdminPath+"/groups/"):
		a.groupOne(w, r, strings.TrimPrefix(path, a.cfg.AdminPath+"/groups/"))
	case strings.HasPrefix(path, a.cfg.AdminPath+"/users/"):
		a.userOne(w, r, strings.TrimPrefix(path, a.cfg.AdminPath+"/users/"))
	default:
		http.NotFound(w, r)
	}
}

// AuthHandler is the public player sign-in endpoint mounted at /auth (not under the admin path).
func (a *Admin) AuthHandler() http.Handler { return http.HandlerFunc(a.auth) }

func (a *Admin) auth(w http.ResponseWriter, r *http.Request) {
	if a.cors(w, r, "POST, OPTIONS") {
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if a.players == nil || a.tokens == nil {
		http.Error(w, "player accounts are not configured", http.StatusServiceUnavailable)
		return
	}
	var req struct {
		Name     string `json:"name"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	ip := clientIP(r, a.cfg.TrustedProxies)
	if a.throttle.refuse(w, ip) {
		return
	}
	p, ok := a.players.Authenticate(strings.TrimSpace(req.Name), req.Password)
	if !ok {
		a.throttle.failed(ip)
		http.Error(w, "wrong user or password", http.StatusUnauthorized)
		return
	}
	tok := a.tokens.Issue(p.Name)
	writeJSON(w, map[string]any{"token": tok, "expiresIn": int(a.cfg.TokenTTL.Seconds()), "user": p})
}

func (a *Admin) limits(w http.ResponseWriter, r *http.Request) {
	if a.b == nil {
		http.Error(w, "the bridge is off", http.StatusServiceUnavailable)
		return
	}
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, a.b.Limits())
	case http.MethodPut:
		var l Limits
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14)).Decode(&l); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		check := func(name string, v, min, max int) bool {
			if v < min || v > max {
				http.Error(w, name+" must be "+itoa(min)+".."+itoa(max), http.StatusBadRequest)
				return false
			}
			return true
		}
		if !check("maxClients", l.MaxClients, 1, 4096) || !check("maxPerIP", l.MaxPerIP, 0, 4096) ||
			!check("maxSessions", l.MaxSessions, 1, 4096) || !check("maxPerDevice", l.MaxPerDevice, 0, 64) ||
			!check("holdTime", l.HoldTime, -1, maxHoldSeconds) {
			return
		}
		a.b.SetLimits(l)
		writeJSON(w, a.b.Limits())
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (a *Admin) sessions(w http.ResponseWriter, me string) {
	if a.b == nil {
		http.Error(w, "the bridge is off", http.StatusServiceUnavailable)
		return
	}
	ss := a.b.Sessions()
	counts := map[string]int{"sessions": len(ss)}
	attached, anon, known := 0, 0, 0
	for _, s := range ss {
		if s.Attached {
			attached++
		}
		if s.User == "" {
			anon++
		} else {
			known++
		}
	}
	counts["attached"] = attached
	counts["anonymous"] = anon
	counts["users"] = known
	writeJSON(w, map[string]any{"sessions": ss, "counts": counts, "limits": a.b.Limits(), "admin": me, "admins": a.adminList(me)})
}

// caps sets or clears an identity's own session cap ("u:<name>" or "d:<device>").
func (a *Admin) caps(w http.ResponseWriter, r *http.Request) {
	if a.b == nil {
		http.Error(w, "the bridge is off", http.StatusServiceUnavailable)
		return
	}
	if r.Method != http.MethodPut {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Identity    string `json:"identity"`
		MaxSessions int    `json:"maxSessions"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14)).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if !strings.HasPrefix(req.Identity, "u:") && !strings.HasPrefix(req.Identity, "d:") {
		http.Error(w, "identity must be u:<name> or d:<device>", http.StatusBadRequest)
		return
	}
	if req.MaxSessions < 0 || req.MaxSessions > 64 {
		http.Error(w, "maxSessions must be 0..64", http.StatusBadRequest)
		return
	}
	a.b.SetCap(req.Identity, req.MaxSessions)
	writeJSON(w, map[string]any{"identity": req.Identity, "maxSessions": req.MaxSessions})
}

// wall announces a message to every client connected to the relay.
func (a *Admin) wall(w http.ResponseWriter, r *http.Request) {
	if a.b == nil {
		http.Error(w, "the bridge is off", http.StatusServiceUnavailable)
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Message string `json:"message"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14)).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	msg := strings.TrimSpace(req.Message)
	if msg == "" || len(msg) > 500 {
		http.Error(w, "a message of 1-500 characters is required", http.StatusBadRequest)
		return
	}
	n := a.b.Wall(msg)
	if a.onWall != nil {
		a.onWall(msg)
	}
	writeJSON(w, map[string]any{"sent": n})
}

func (a *Admin) kick(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if a.b == nil {
		http.Error(w, "the bridge is off", http.StatusServiceUnavailable)
		return
	}
	q := r.URL.Query()
	n := 0
	switch {
	case q.Get("id") != "":
		if a.b.KickID(q.Get("id")) {
			n = 1
		}
	case q.Get("device") != "":
		n = a.b.Kick(q.Get("device"))
	case q.Get("user") != "":
		if a.tokens != nil {
			a.tokens.Revoke(q.Get("user"))
		}
		n = a.b.KickUser(q.Get("user"))
	default:
		http.Error(w, "give id, device or user", http.StatusBadRequest)
		return
	}
	writeJSON(w, map[string]any{"closed": n})
}

type userRequest struct {
	Name        string     `json:"name"`
	Password    string     `json:"password"`
	Group       string     `json:"group"`
	Enabled     *bool      `json:"enabled"`
	MaxSessions int        `json:"maxSessions"`
	HoldTime    int        `json:"holdTime"`
	Expires     *time.Time `json:"expires"`
}

func (r userRequest) player(name string) Player {
	enabled := true
	if r.Enabled != nil {
		enabled = *r.Enabled
	}
	return Player{Name: name, Group: r.Group, Enabled: enabled, MaxSessions: r.MaxSessions, HoldTime: r.HoldTime, Expires: r.Expires}
}

func (a *Admin) usersList(w http.ResponseWriter, r *http.Request) {
	if a.players == nil {
		http.Error(w, "player accounts are not configured", http.StatusServiceUnavailable)
		return
	}
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, a.players.List())
	case http.MethodPost:
		var req userRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14)).Decode(&req); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		p, err := a.players.Create(req.player(req.Name), req.Password)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeJSON(w, p)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (a *Admin) userOne(w http.ResponseWriter, r *http.Request, name string) {
	if a.players == nil {
		http.Error(w, "player accounts are not configured", http.StatusServiceUnavailable)
		return
	}
	switch r.Method {
	case http.MethodPut:
		var req userRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14)).Decode(&req); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		p, err := a.players.Update(name, req.player(name), req.Password)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if a.tokens != nil && (req.Password != "" || !p.Enabled) {
			a.tokens.Revoke(name)
		}
		if !p.Enabled && a.b != nil {
			a.b.KickUser(name)
		}
		writeJSON(w, p)
	case http.MethodDelete:
		if err := a.players.Delete(name); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if a.tokens != nil {
			a.tokens.Revoke(name)
		}
		if a.b != nil {
			a.b.KickUser(name)
		}
		writeJSON(w, map[string]any{"deleted": name})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (a *Admin) groupsList(w http.ResponseWriter, r *http.Request) {
	if a.players == nil {
		http.Error(w, "player accounts are not configured", http.StatusServiceUnavailable)
		return
	}
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, a.players.ListGroups())
	case http.MethodPost:
		var g Group
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14)).Decode(&g); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		out, err := a.players.PutGroup(g)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeJSON(w, out)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (a *Admin) groupOne(w http.ResponseWriter, r *http.Request, name string) {
	if a.players == nil {
		http.Error(w, "player accounts are not configured", http.StatusServiceUnavailable)
		return
	}
	switch r.Method {
	case http.MethodPut:
		var g Group
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14)).Decode(&g); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		g.Name = name
		out, err := a.players.PutGroup(g)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeJSON(w, out)
	case http.MethodDelete:
		if err := a.players.DeleteGroup(name); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeJSON(w, map[string]any{"deleted": name})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [8]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

func (a *Admin) originOK(origin string) bool {
	if len(a.cfg.Origins) == 0 {
		return true
	}
	for _, o := range a.cfg.Origins {
		if o == "*" || o == origin {
			return true
		}
	}
	return false
}

func (a *Admin) authenticate(r *http.Request) (string, bool) {
	name, pass, ok := r.BasicAuth()
	if !ok {
		return "", false
	}
	for _, u := range a.users {
		if subtle.ConstantTimeCompare([]byte(u.Name), []byte(name)) == 1 && checkPassword(u, pass) {
			return u.Name, true
		}
	}
	return "", false
}

func checkPassword(u AuthUser, pass string) bool {
	if u.PasswordHash != "" {
		return bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(pass)) == nil
	}
	return subtle.ConstantTimeCompare([]byte(u.Password), []byte(pass)) == 1
}

func (a *Admin) health(w http.ResponseWriter, user string) {
	body := map[string]any{
		"admin":     user,
		"admins":    a.adminList(user),
		"bridge":    a.cfg.Bridge,
		"anonymous": a.cfg.Anonymous,
		"holdTime":  a.cfg.HoldTime.Seconds(),
		"allowAny":  a.cfg.AllowAny,
		"tokenTtl":  a.cfg.TokenTTL.Seconds(),
	}
	if a.b != nil {
		l := a.b.Limits()
		body["maxClients"] = l.MaxClients
		body["maxPerIP"] = l.MaxPerIP
		body["maxSessions"] = l.MaxSessions
		body["maxPerDevice"] = l.MaxPerDevice
		body["clients"] = a.b.count()
		body["sessions"] = len(a.b.Sessions())
	} else {
		body["maxClients"] = a.cfg.MaxClients
		body["maxPerIP"] = a.cfg.MaxPerIP
		body["maxSessions"] = a.cfg.MaxSessions
		body["maxPerDevice"] = a.cfg.MaxPerDevice
	}
	writeJSON(w, body)
}

// HealthHandler is the public relay liveness endpoint (GET /health), for the client's "relay live"
// indicator. It needs no admin credentials and exposes only counts.
func HealthHandler(b *Bridge) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Vary", "Origin")
		w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		body := map[string]any{"ok": true, "relay": true}
		if b != nil {
			body["sessions"] = len(b.Sessions())
			body["clients"] = b.count()
		}
		_ = json.NewEncoder(w).Encode(body)
	})
}
