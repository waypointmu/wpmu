// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

// Package relay is wpmu's public relay mode: a raw telnet-over-WebSocket bridge that browser
// clients dial, plus the admin API that manages it. It is a mode of the engine, not a separate
// service (waypointmu docs/design/31-web-client.md). `wpmu --headless -f relaymode.tf` sets the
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

// Variable names (ordinary tf variables; relaymode.tf sets them).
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
)

// ConfigVars are the relay variables, in the order /relay status shows them.
var ConfigVars = []string{VarEnabled, VarBridge, VarPath, VarSubprotos, VarAnonymous, VarHoldTime,
	VarSessionTTL, VarMaxClients, VarMaxPerIP, VarMaxSessions, VarMaxPerDevice, VarAllow, VarAllowFile, VarAllowLocal, VarHostRestrict, VarHostAllow, VarAdminPath, VarAuthFile, VarUsersFile, VarTokenTTL,
	VarProxies, VarOrigins, VarLogLevel}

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
}

// DefaultConfig is the configuration with every variable unset.
func DefaultConfig() Config {
	return Config{
		Bridge:       true,
		Path:         DefaultPath,
		Subprotocols: splitList(DefaultSubprotocol),
		Anonymous:    true,
		HoldTime:     DefaultHoldTime,
		SessionTTL:   DefaultSessionTTL,
		MaxClients:   DefaultMaxClients,
		MaxPerIP:     DefaultMaxPerIP,
		MaxSessions:  DefaultMaxSessions,
		MaxPerDevice: DefaultMaxPerDevice,
		TokenTTL:     DefaultTokenTTL,
		AdminPath:    DefaultAdminPath,
		LogLevel:     DefaultLogLevel,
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
		_, n, err := net.ParseCIDR(cidr)
		if err != nil {
			*warn = append(*warn, fmt.Sprintf("%s: %q is not a CIDR; ignored", name, cidr))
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
	if !c.Anonymous && c.AuthFile == "" {
		return fmt.Errorf("%s=off needs %s: an authenticated relay has no anonymous players", VarAnonymous, VarAuthFile)
	}
	if !c.AllowAny && len(c.Allow) == 0 && c.AllowFile == "" {
		return fmt.Errorf("no targets: set %s=any, %s, or %s", VarAllow, VarAllow, VarAllowFile)
	}
	if c.HoldTime < 0 {
		return fmt.Errorf("%s must not be negative", VarHoldTime)
	}
	if c.SessionTTL <= 0 {
		return fmt.Errorf("%s must be positive", VarSessionTTL)
	}
	for _, o := range c.Origins {
		u, err := url.Parse(o)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			return fmt.Errorf("%s: %q is not an http(s) origin", VarOrigins, o)
		}
	}
	return nil
}
