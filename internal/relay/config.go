// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

// Package relay is wpmu's public relay mode: a raw telnet-over-WebSocket bridge that browser
// clients dial, plus the admin API that manages it. It is a mode of the engine, not a separate
// service (waypointmu docs/design/31-web-client.md). `wpmu --headless -f <your relay file>` sets the
// relay_* variables this package reads.
package relay

import (
	"fmt"
	"net"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Variable names (ordinary tf variables; a relay file sets them).
const (
	VarEnabled      = "relay"
	VarBridge       = "relay_bridge"
	VarPath         = "relay_bridge_path"
	VarSubprotos    = "relay_subprotocols"
	VarAnonymous    = "relay_anonymous"
	VarHoldTime     = "relay_hold_time"
	VarSessionTTL   = "relay_session_ttl"
	VarMaxClients   = "relay_max_clients"
	VarMaxPerIP     = "relay_max_per_ip"
	VarMaxSessions  = "relay_max_sessions"
	VarMaxPerDevice = "relay_max_per_device"
	VarAllow        = "relay_allow"
	VarAllowFile    = "relay_allowlist_file"
	VarAllowLocal   = "relay_allow_local"
	VarHostRestrict = "relay_host_restrict"
	VarHostAllow    = "relay_host_allow"
	VarAdminPath    = "relay_admin_path"
	VarAuthFile     = "relay_auth_file"
	VarUsersFile    = "relay_users_file"
	VarTokenTTL     = "relay_token_ttl"
	VarProxies      = "relay_trusted_proxies"
	VarOrigins      = "relay_origin_allow"
	VarLogLevel     = "relay_log_level"
	VarForward      = "relay_forward"
	VarForwardTgts  = "relay_forward_targets"
	VarForwardWS    = "relay_forward_ws_path"
	VarEventLog     = "relay_event_log"
	VarAuth         = "relay_auth"
	VarJWKS         = "relay_jwks"
	VarJWTAud       = "relay_jwt_aud"
	VarJWTIss       = "relay_jwt_iss"
	VarDesktop      = "relay_desktop"
	VarAnonWorlds   = "relay_anon_worlds"
	VarID           = "relay_id"
	VarPublicIP     = "relay_public_ip"
	VarUpdateURL    = "relay_update_url"
	VarHeartbeat    = "relay_heartbeat"
	VarRecheck      = "relay_recheck"
	VarMapAllow     = "relay_map_allow"
	VarCaptcha      = "relay_captcha"
	VarCaptchaKey   = "relay_captcha_secret"
	VarCaptchaURL   = "relay_captcha_url"
	VarGuestIdle    = "relay_guest_idle"

	VarHistorySpill = "relay_history_spill"       // off|on: write the rest of a signed-in player's game text to disk (spill.go)
	VarHistoryDir   = "relay_history_dir"         // where, mode 0700
	VarHistoryMax   = "relay_history_max_bytes"   // per session
	VarHistoryTotal = "relay_history_total_bytes" // across sessions
	VarHistoryDays  = "relay_history_max_days"    // lost sessions and orphans are kept this long

	VarHistoryUpload     = "relay_history_upload"             // off|on: send the sealed history to the data layer through the declared history map (historyup.go)
	VarHistoryCheckpoint = "relay_history_checkpoint_seconds" // how often the unsent text of each signed-in session is uploaded
	VarHistoryMasterKey  = "relay_history_master_key_file"    // optional: a file holding a key that wraps keys.json
	VarControl           = "relay_control"                    // off|on: one controller at a time for a player's own windows, and admin view (lock.go, adminview.go)
	VarControlLease      = "relay_control_lease"              // seconds a controller may go unheard before control returns (default 45)
	VarControlGrace      = "relay_control_grace"              // seconds a controller that dropped keeps control for its device (default 30)
	VarControlIdle       = "relay_control_idle"               // seconds an attached but silent controller keeps control (default 600; 0 never)
)

// DefaultCaptchaURL is Cloudflare Turnstile's verification endpoint.
const DefaultCaptchaURL = "https://challenges.cloudflare.com/turnstile/v0/siteverify"

// DefaultGuestIdle is how long a guest may go without typing before their games and their pass end,
// when the groups map does not say.
const DefaultGuestIdle = time.Hour

// Auth modes (relay_auth). Unset or local is the relay as it has been: its own users file and
// access tokens. jwt takes sign-ins from an auth server and asks the declared maps about them.
const (
	AuthLocal = "local"
	AuthJWT   = "jwt"
)

// ConfigVars are the relay variables, in the order /relay status shows them.
var ConfigVars = []string{VarEnabled, VarBridge, VarPath, VarSubprotos, VarAnonymous, VarHoldTime,
	VarSessionTTL, VarMaxClients, VarMaxPerIP, VarMaxSessions, VarMaxPerDevice, VarAllow, VarAllowFile, VarAllowLocal, VarHostRestrict, VarHostAllow, VarAdminPath, VarAuthFile, VarUsersFile, VarTokenTTL,
	VarProxies, VarOrigins, VarLogLevel, VarForward, VarForwardTgts, VarForwardWS, VarEventLog,
	VarAuth, VarJWKS, VarJWTAud, VarJWTIss, VarDesktop, VarAnonWorlds, VarID, VarPublicIP, VarUpdateURL, VarHeartbeat, VarRecheck, VarMapAllow,
	VarCaptcha, VarCaptchaKey, VarCaptchaURL, VarGuestIdle,
	VarHistorySpill, VarHistoryDir, VarHistoryMax, VarHistoryTotal, VarHistoryDays,
	VarHistoryUpload, VarHistoryCheckpoint, VarHistoryMasterKey,
	VarControl, VarControlLease, VarControlGrace, VarControlIdle}

// Defaults.
const (
	DefaultPath         = "/telnet"
	DefaultAdminPath    = "/admin"
	DefaultSubprotocol  = "telnet.mudstandards.org,telnet"
	DefaultMaxClients   = 128
	DefaultMaxPerIP     = 8
	DefaultMaxSessions  = 256
	DefaultMaxPerDevice = 3
	DefaultTokenTTL     = 24 * time.Hour
	DefaultLogLevel     = "info"
	DefaultForwardWS    = "/wsclient"
)

// Forward modes: how the player's address is handed to a game (relay_forward). Only the targets in
// relay_forward_targets get it; off by default, because a game that does not expect the header may
// refuse the connection.
const (
	ForwardOff    = "off"
	ForwardProxy1 = "proxy1" // PROXY protocol v1 text line, sent on the raw TCP socket before TLS
	ForwardProxy2 = "proxy2" // PROXY protocol v2 binary header, same place
	ForwardXFF    = "xff"    // X-Forwarded-For on a WebSocket upgrade to the game's web port
)

// DefaultHoldTime is how long an idle game connection is kept for a resume.
const DefaultHoldTime = 10 * time.Minute

// DefaultSessionTTL is the lifetime of an anonymous token.
const DefaultSessionTTL = time.Hour

// Config is the effective relay configuration.
type Config struct {
	Enabled      bool
	Bridge       bool
	Path         string   // the bridge endpoint, e.g. /telnet
	Subprotocols []string // offered to the browser, in preference order
	Anonymous    bool     // no pairing, no account
	HoldTime     time.Duration
	SessionTTL   time.Duration
	MaxClients   int
	MaxPerIP     int
	MaxSessions  int           // total game sessions held by the bridge
	MaxPerDevice int           // game sessions one device may have'',
	AllowAny     bool          // relay_allow=any: dial any target (the SSRF guard still applies)
	Allow        []string      // explicit host:port targets when not AllowAny
	AllowFile    string        // JSON allowlist, read at start
	AllowLocal   bool          // relay_allow_local: allow loopback only (a local dev relay)
	RestrictNets []*net.IPNet  // relay_host_restrict: extra networks never dialed (hard block)
	AllowNets    []*net.IPNet  // relay_host_allow: networks to permit despite the default block
	AdminPath    string        // the admin endpoint, e.g. /admin
	AuthFile     string        // JSON administrators and password hashes
	UsersFile    string        // JSON player accounts (name, password hash, plan, limits)
	TokenTTL     time.Duration // how long a player's access token lasts

	// TrustedProxies (relay_trusted_proxies) are reverse proxies whose X-Forwarded-For names the player.
	TrustedProxies []*net.IPNet

	Origins  []string // allowed Origin values for the browser page
	LogLevel string

	// Forward is how the player's address is passed on (ForwardOff, ForwardProxy1, ForwardProxy2 or
	// ForwardXFF). ForwardTargets are the host:port games that receive it; in xff mode the game is
	// reached at ws(s)://host:port+ForwardWSPath.
	Forward        string
	ForwardTargets []string
	ForwardWSPath  string
	EventLog       string // JSON-lines event log file; empty writes none

	Auth            string        // AuthLocal or AuthJWT
	JWKS            string        // where the auth server publishes its public keys
	JWTAud, JWTIss  string        // required audience; issuer, checked when set
	Desktop         bool          // signed-in clients that are not one of our pages may connect
	AnonCatalogOnly bool          // relay_anon_worlds=catalog: guests reach only catalog worlds
	AllowCatalog    bool          // relay_allow=catalog: dial only what the worlds map lists
	ID              string        // this relay's name in heartbeats and events
	UpdateURL       string        // where releases are fetched from; empty is DefaultUpdateURL
	PublicIP        string        // the address games see this relay as, for the event log (behind NAT)
	Heartbeat       time.Duration // how often the heartbeat map is sent to; 0 never
	Recheck         time.Duration // how often a signed-in session's account is asked about again
	MapAllow        []string      // host:port that maps and the key fetch may reach over http or privately
	StrictSub       bool          // an accounts answer must name the player it was asked about
	Captcha         bool          // a new guest must pass the CAPTCHA (relay_captcha=turnstile, the default)
	CaptchaSecret   string        // the Turnstile secret key
	CaptchaURL      string        // where a CAPTCHA answer is verified
	// History spill (spill.go); off by default.
	HistorySpill bool
	HistoryDir   string
	HistoryMax   int64
	HistoryTotal int64
	HistoryDays  int
	// History upload (historyup.go); off by default, and it needs the spill and a declared history map.
	HistoryUpload     bool
	HistoryCheckpoint time.Duration
	HistoryMasterKey  string
	// Control (lock.go, adminview.go); off by default. Zero timers take the defaults, a zero
	// ControlIdle is "never" only when set explicitly through the variable.
	Control      bool
	ControlLease time.Duration
	ControlGrace time.Duration
	ControlIdle  time.Duration
	GuestIdle    time.Duration // a guest's idle limit when the groups map does not give one; 0 never
}

// DataDir is the data folder for a home folder (the client sets it, as the squatter's is set).
var DataDir = func(home string) string { return filepath.Join(home, ".wpmu") }

// DefaultConfig is the configuration with every variable unset.
func DefaultConfig() Config {
	return Config{
		Bridge:        true,
		Path:          DefaultPath,
		Subprotocols:  splitList(DefaultSubprotocol),
		Anonymous:     true,
		HoldTime:      DefaultHoldTime,
		SessionTTL:    DefaultSessionTTL,
		MaxClients:    DefaultMaxClients,
		MaxPerIP:      DefaultMaxPerIP,
		MaxSessions:   DefaultMaxSessions,
		MaxPerDevice:  DefaultMaxPerDevice,
		TokenTTL:      DefaultTokenTTL,
		AdminPath:     DefaultAdminPath,
		LogLevel:      DefaultLogLevel,
		Forward:       ForwardOff,
		ForwardWSPath: DefaultForwardWS,
		Auth:          AuthLocal,
		JWTAud:        "authenticated",
		Recheck:       5 * time.Minute,
		StrictSub:     true,
		Captcha:       true,
		CaptchaURL:    DefaultCaptchaURL,
		GuestIdle:     DefaultGuestIdle,
		HistoryMax:    DefaultHistoryMax,
		HistoryTotal:  DefaultHistoryTotal,
		HistoryDays:   DefaultHistoryDays,

		HistoryCheckpoint: DefaultHistoryCheckpoint,
		ControlLease:      45 * time.Second,
		ControlGrace:      30 * time.Second,
		ControlIdle:       10 * time.Minute,
	}
}

func isOn(s string) (on, ok bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1", "on", "yes", "true", "y":
		return true, true
	case "0", "off", "no", "false", "n", "":
		return false, true
	}
	return false, false
}

// splitList splits a comma or whitespace separated list.
func splitList(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool {
		return r == ',' || r == ' ' || r == '\t' || r == '\n'
	})
}

// expandHome turns a leading ~/ into home.
func expandHome(home, p string) string {
	if strings.HasPrefix(p, "~/") && home != "" {
		return filepath.Join(home, p[2:])
	}
	return p
}

// ConfigFromVars builds a Config from the variable values (get returns "" for an unset variable).
// A bad value keeps the default and yields a warning.
func ConfigFromVars(get func(string) string, home string) (Config, []string) {
	c := DefaultConfig()
	var warn []string
	boolVar := func(name string, dst *bool) {
		if v := get(name); strings.TrimSpace(v) != "" {
			if on, ok := isOn(v); ok {
				*dst = on
			} else {
				warn = append(warn, fmt.Sprintf("%s: %q is not on or off; keeping %v", name, v, *dst))
			}
		}
	}
	intVar := func(name string, dst *int, min, max int) {
		if v := strings.TrimSpace(get(name)); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < min || n > max {
				warn = append(warn, fmt.Sprintf("%s: %q is not a number from %d to %d; keeping %d", name, v, min, max, *dst))
				return
			}
			*dst = n
		}
	}
	secondsVar := func(name string, dst *time.Duration, min, max int) {
		if v := strings.TrimSpace(get(name)); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < min || n > max {
				warn = append(warn, fmt.Sprintf("%s: %q is not a number of seconds from %d to %d; keeping %d", name, v, min, max, int(dst.Seconds())))
				return
			}
			*dst = time.Duration(n) * time.Second
		}
	}
	pathVar := func(name string, dst *string) {
		if v := strings.TrimSpace(get(name)); v != "" {
			if !strings.HasPrefix(v, "/") {
				warn = append(warn, fmt.Sprintf("%s: %q must start with /; keeping %s", name, v, *dst))
				return
			}
			*dst = v
		}
	}

	boolVar(VarEnabled, &c.Enabled)
	boolVar(VarBridge, &c.Bridge)
	pathVar(VarPath, &c.Path)
	if v := strings.TrimSpace(get(VarSubprotos)); v != "" {
		c.Subprotocols = splitList(v)
	}
	boolVar(VarAnonymous, &c.Anonymous)
	secondsVar(VarHoldTime, &c.HoldTime, 0, 24*3600)
	secondsVar(VarSessionTTL, &c.SessionTTL, 60, 7*24*3600)
	intVar(VarMaxClients, &c.MaxClients, 1, 4096)
	intVar(VarMaxPerIP, &c.MaxPerIP, 0, 4096)
	intVar(VarMaxSessions, &c.MaxSessions, 1, 4096)
	intVar(VarMaxPerDevice, &c.MaxPerDevice, 0, 64)
	if v := strings.TrimSpace(get(VarAllow)); v != "" {
		if strings.EqualFold(v, "any") {
			c.AllowAny = true
			c.Allow = nil
		} else if strings.EqualFold(v, "catalog") {
			c.AllowCatalog = true
			c.Allow = nil
		} else {
			c.AllowAny = false
			c.Allow = splitList(v)
		}
	}
	if v := strings.TrimSpace(get(VarAllowFile)); v != "" {
		c.AllowFile = expandHome(home, v)
	}
	boolVar(VarAllowLocal, &c.AllowLocal)
	c.RestrictNets = appendCIDRs(c.RestrictNets, VarHostRestrict, get(VarHostRestrict), &warn)
	c.AllowNets = appendCIDRs(c.AllowNets, VarHostAllow, get(VarHostAllow), &warn)
	pathVar(VarAdminPath, &c.AdminPath)
	if v := strings.TrimSpace(get(VarAuthFile)); v != "" {
		c.AuthFile = expandHome(home, v)
	}
	if v := strings.TrimSpace(get(VarUsersFile)); v != "" {
		c.UsersFile = expandHome(home, v)
	}
	secondsVar(VarTokenTTL, &c.TokenTTL, 60, 90*24*3600)
	c.TrustedProxies = appendCIDRs(c.TrustedProxies, VarProxies, get(VarProxies), &warn)
	if v := strings.TrimSpace(get(VarOrigins)); v != "" {
		c.Origins = splitList(v)
	}
	if v := strings.ToLower(strings.TrimSpace(get(VarLogLevel))); v != "" {
		switch v {
		case "debug", "info", "warn", "error":
			c.LogLevel = v
		default:
			warn = append(warn, fmt.Sprintf("%s: %q is not debug, info, warn or error; keeping %s", VarLogLevel, v, c.LogLevel))
		}
	}
	if v := strings.ToLower(strings.TrimSpace(get(VarForward))); v != "" {
		switch v {
		case ForwardOff, ForwardProxy1, ForwardProxy2, ForwardXFF:
			c.Forward = v
		default:
			warn = append(warn, fmt.Sprintf("%s: %q is not off, proxy1, proxy2 or xff; keeping %s", VarForward, v, c.Forward))
		}
	}
	if v := strings.TrimSpace(get(VarForwardTgts)); v != "" {
		c.ForwardTargets = splitList(v)
	}
	pathVar(VarForwardWS, &c.ForwardWSPath)
	if v := strings.TrimSpace(get(VarEventLog)); v != "" {
		c.EventLog = expandHome(home, v)
	}
	if v := strings.ToLower(strings.TrimSpace(get(VarAuth))); v != "" {
		switch v {
		case AuthLocal, AuthJWT:
			c.Auth = v
		default:
			// Fail closed: a mistyped mode must not leave a relay open to everyone.
			c.Auth = v
		}
	}
	c.JWKS = strings.TrimSpace(get(VarJWKS))
	if v := strings.TrimSpace(get(VarJWTAud)); v != "" {
		c.JWTAud = v
	}
	c.JWTIss = strings.TrimSpace(get(VarJWTIss))
	boolVar(VarDesktop, &c.Desktop)
	if v := strings.ToLower(strings.TrimSpace(get(VarAnonWorlds))); v != "" {
		switch v {
		case "any":
		case "catalog":
			c.AnonCatalogOnly = true
		default:
			c.AnonCatalogOnly = true
			warn = append(warn, fmt.Sprintf("%s: %q is not any or catalog; using catalog", VarAnonWorlds, v))
		}
	}
	c.ID = strings.TrimSpace(get(VarID))
	c.PublicIP = strings.TrimSpace(get(VarPublicIP))
	c.UpdateURL = strings.TrimSpace(get(VarUpdateURL))
	var beat, recheck time.Duration
	secondsVar(VarHeartbeat, &beat, 1, 3600)
	c.Heartbeat = beat
	recheck = c.Recheck
	secondsVar(VarRecheck, &recheck, 1, 86400)
	c.Recheck = recheck
	c.MapAllow = splitList(get(VarMapAllow))
	if v := strings.ToLower(strings.TrimSpace(get(VarCaptcha))); v != "" {
		switch v {
		case "turnstile":
		case "off":
			c.Captcha = false
		default:
			warn = append(warn, fmt.Sprintf("%s: %q is not turnstile or off; using turnstile", VarCaptcha, v))
		}
	}
	c.CaptchaSecret = strings.TrimSpace(get(VarCaptchaKey))
	if v := strings.TrimSpace(get(VarCaptchaURL)); v != "" {
		c.CaptchaURL = v
	}
	idle := c.GuestIdle
	secondsVar(VarGuestIdle, &idle, 0, 30*24*3600)
	c.GuestIdle = idle
	boolVar(VarHistorySpill, &c.HistorySpill)
	c.HistoryDir = filepath.Join(DataDir(home), "relay-history")
	if v := strings.TrimSpace(get(VarHistoryDir)); v != "" {
		c.HistoryDir = expandHome(home, v)
	}
	sizeVar := func(name string, dst *int64) {
		if v := strings.TrimSpace(get(name)); v != "" {
			n, err := parseBytes(v)
			if err != nil || n < 1<<10 {
				warn = append(warn, fmt.Sprintf("%s: %q is not a size of at least 1 KiB; keeping %d", name, v, *dst))
				return
			}
			*dst = n
		}
	}
	sizeVar(VarHistoryMax, &c.HistoryMax)
	sizeVar(VarHistoryTotal, &c.HistoryTotal)
	intVar(VarHistoryDays, &c.HistoryDays, 1, 3650)
	boolVar(VarHistoryUpload, &c.HistoryUpload)
	secondsVar(VarHistoryCheckpoint, &c.HistoryCheckpoint, 1, 24*3600)
	if v := strings.TrimSpace(get(VarHistoryMasterKey)); v != "" {
		c.HistoryMasterKey = expandHome(home, v)
	}
	if c.HistoryUpload && !c.HistorySpill {
		warn = append(warn, fmt.Sprintf("%s is on but %s is off: nothing is uploaded (the upload reads the disk spill)", VarHistoryUpload, VarHistorySpill))
	}
	boolVar(VarControl, &c.Control)
	secondsVar(VarControlLease, &c.ControlLease, 5, 3600)
	secondsVar(VarControlGrace, &c.ControlGrace, 0, 3600)
	secondsVar(VarControlIdle, &c.ControlIdle, 0, 7*24*3600)
	return c, warn
}

// Policy is the dial firewall this configuration enforces.
func (c Config) Policy() Policy {
	return Policy{AllowLoopback: c.AllowLocal, Allow: c.AllowNets, Block: c.RestrictNets}
}

// appendCIDRs parses a comma/space list of CIDRs, warning about each bad one.
func appendCIDRs(dst []*net.IPNet, name, value string, warn *[]string) []*net.IPNet {
	for _, cidr := range splitList(value) {
		if strings.EqualFold(cidr, "none") || strings.EqualFold(cidr, "off") {
			continue
		}
		if ip := net.ParseIP(cidr); ip != nil { // one address
			if ip.To4() != nil {
				cidr += "/32"
			} else {
				cidr += "/128"
			}
		}
		_, n, err := net.ParseCIDR(cidr)
		if err != nil {
			*warn = append(*warn, fmt.Sprintf("%s: %q is not an address or a CIDR; ignored", name, cidr))
			continue
		}
		dst = append(dst, n)
	}
	return dst
}

// ConfigFromVarsMap is ConfigFromVars over a map (for tests and tools).
func ConfigFromVarsMap(m map[string]string) (Config, []string) {
	return ConfigFromVars(func(n string) string { return m[n] }, "/home")
}

// Validate checks combinations that must not be started.
func (c Config) Validate() error {
	if !c.Enabled {
		return nil
	}
	if c.Path == c.AdminPath {
		return fmt.Errorf("%s and %s must differ (both are %q)", VarPath, VarAdminPath, c.Path)
	}
	if c.Bridge && len(c.Subprotocols) == 0 {
		return fmt.Errorf("%s is on but %s is empty", VarBridge, VarSubprotos)
	}
	switch c.Auth {
	case "", AuthLocal:
		if c.AllowCatalog {
			return fmt.Errorf("%s=catalog needs %s=jwt", VarAllow, VarAuth)
		}
	case AuthJWT:
		if c.JWKS == "" {
			return fmt.Errorf("%s=jwt needs %s: where the sign-in server publishes its keys", VarAuth, VarJWKS)
		}
		if len(c.Origins) == 0 {
			return fmt.Errorf("%s=jwt needs %s: the address of your website, which is where players connect from", VarAuth, VarOrigins)
		}
	default:
		return fmt.Errorf("%s: %q is not local or jwt", VarAuth, c.Auth)
	}
	if c.Heartbeat > 0 && c.ID == "" {
		return fmt.Errorf("%s needs %s: the name this relay reports as", VarHeartbeat, VarID)
	}
	if !c.Anonymous && c.AuthFile == "" && c.Auth != AuthJWT {
		return fmt.Errorf("%s=off needs %s: an authenticated relay has no anonymous players", VarAnonymous, VarAuthFile)
	}
	if !c.AllowAny && !c.AllowCatalog && len(c.Allow) == 0 && c.AllowFile == "" {
		return fmt.Errorf("no targets: set %s=any, %s, or %s", VarAllow, VarAllow, VarAllowFile)
	}
	if c.HoldTime < 0 {
		return fmt.Errorf("%s must not be negative", VarHoldTime)
	}
	if c.SessionTTL <= 0 {
		return fmt.Errorf("%s must be positive", VarSessionTTL)
	}
	if c.Forward != ForwardOff && len(c.ForwardTargets) == 0 {
		return fmt.Errorf("%s=%s forwards to no game: set %s", VarForward, c.Forward, VarForwardTgts)
	}
	for _, t := range c.ForwardTargets {
		if _, _, err := net.SplitHostPort(t); err != nil {
			return fmt.Errorf("%s: %q is not host:port", VarForwardTgts, t)
		}
	}
	for _, o := range c.Origins {
		u, err := url.Parse(o)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			return fmt.Errorf("%s: %q is not an http(s) origin", VarOrigins, o)
		}
	}
	return nil
}
