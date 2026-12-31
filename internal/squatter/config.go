// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package squatter

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/waypointmu/waypointmu/swp/wire"
)

// Variable names (ordinary tf variables, set in the rc file or with /set).
const (
	VarEnabled     = "squatter"
	VarPort        = "squatter_port"
	VarBind        = "squatter_bind"
	VarName        = "squatter_name"
	VarDir         = "squatter_dir"
	VarKind        = "squatter_kind"
	VarTLS         = "squatter_tls"
	VarCert        = "squatter_cert"
	VarKey         = "squatter_key"
	VarScrollback  = "squatter_scrollback"
	VarMaxClients  = "squatter_max_clients"
	VarMaxSessions = "squatter_max_sessions"
	VarPairTTL     = "squatter_pair_ttl"
	VarPairRole    = "squatter_pair_role"
	VarCommands    = "squatter_commands"
	VarGTF         = "squatter_gtf"
	VarNAWS        = "squatter_naws"
	VarWorldSave   = "squatter_world_save"
	VarLocal       = "squatter_local"
	VarZlink       = "squatter_zlink" // off|on: offer compression of large frames to clients that ask for it (wire feature "zlink")
	// behind a TLS proxy, or with a certificate the clients' systems trust: the address clients use
	VarPublicURL      = "squatter_public_url"
	VarTrustedProxies = "squatter_trusted_proxies" // addresses or prefixes whose X-Forwarded-For is believed
	// for the account listing (/relay address, /relay cert)
	VarAddress = "squatter_address"  // host[:port][/path] clients reach this relay at
	VarWebCert = "squatter_web_cert" // a trusted certificate (chain) shown to browsers asking for that host
	VarWebKey  = "squatter_web_key"

	// output variables, written by the squatter (never read back)
	VarState       = "squatter_state"
	VarPeers       = "squatter_peers"
	VarFingerprint = "squatter_fingerprint"
	VarAddr        = "squatter_addr"
	VarError       = "squatter_error"
)

// ConfigVars are the configuration variables, in the order /squatter status shows them.
var ConfigVars = []string{VarEnabled, VarPort, VarBind, VarName, VarDir, VarKind, VarTLS, VarCert, VarKey,
	VarScrollback, VarMaxClients, VarMaxSessions, VarPairTTL, VarPairRole, VarCommands, VarGTF, VarNAWS, VarWorldSave, VarLocal, VarZlink, VarPublicURL, VarTrustedProxies, VarAddress, VarWebCert, VarWebKey}

// Defaults.
const (
	DefaultPort        = 10328     // the relay's usual port
	DefaultBind        = "0.0.0.0" // every interface: the public address, a VPN (Tailscale) address and the LAN; plain ws:// (squatter_tls=off) defaults to loopback
	DefaultScrollback  = 20000
	DefaultMaxClients  = 8
	DefaultMaxSessions = 32
	DefaultPairTTL     = 5 * time.Minute
	DefaultPairRole    = "admin"
)

// NAWS policies (squatter_naws): which terminal width the game is told.
const (
	NAWSActive = "active" // the client (peer or local terminal) that last sent input
	NAWSMin    = "min"    // the smallest of all attached clients
	NAWSMax    = "max"    // the largest of all attached clients
	NAWSLocal  = "local"  // only gtf's own terminal (the behaviour before the gtf extension)
)

// Server kinds (squatter_kind).
const (
	KindTF = "tf" // the only value of squatter_kind: "tf-squatterd" on /tfsp
)

// Config is the effective configuration, read from the variables.
type Config struct {
	Enabled bool
	Port    int
	// PortExplicit says squatter_port was set (by the user or an administrator): then exactly that
	// port is used or the squatter does not start. Otherwise Port is only a default: when another
	// account on the machine already has it, a free one is used, and remembered for next time.
	PortExplicit   bool
	Bind           string
	Name           string
	Dir            string
	TLS            bool
	CertFile       string
	KeyFile        string
	Scrollback     int
	MaxClients     int
	MaxSessions    int
	PairTTL        time.Duration
	PairRole       string
	Commands       bool
	PublicURL      string // wss://name/path clients reach this relay at, through a proxy or not ("" none)
	TrustedProxies string // comma-separated addresses or CIDR prefixes
	Address        string // host[:port][/path] ("" none): published in the account, and the public URL when PublicURL is ""
	WebCert        string // shown to browsers that ask for Address's host
	WebKey         string
	GTF            bool   // negotiate the gtf extension (docs/SWP-GTF.md)
	NAWS           string // NAWSActive, NAWSMin, NAWSMax or NAWSLocal
	WorldSave      bool   // save the world file after a peer changed a world
	Zlink          bool   // announce wire feature "zlink": clients that offer it get large frames compressed (default off)
	Local          bool   // opt-in: also forward the client's own text (messages, script errors, script output, /recall) as system lines (default off: relay-local output stays local; terminal notes never go)
}

// DataDir is wpmu's data folder for a home folder; the squatter keeps its state in squatter/ there.
// wpmu sets it to its own lookup (~/.wpmu, %APPDATA%\WaypointMU on Windows, $WPMU_HOME).
var DataDir = func(home string) string { return filepath.Join(home, ".wpmu") }

// DefaultConfig is the configuration with every variable unset.
func DefaultConfig(home string) Config {
	name, _ := os.Hostname()
	if name == "" {
		name = "gtf"
	}
	return Config{Port: DefaultPort, Bind: DefaultBind, Name: name, Dir: filepath.Join(DataDir(home), "squatter"),
		TLS: true, Scrollback: DefaultScrollback, MaxClients: DefaultMaxClients,
		MaxSessions: DefaultMaxSessions, PairTTL: DefaultPairTTL, PairRole: DefaultPairRole, Commands: true,
		GTF: true, NAWS: NAWSActive, WorldSave: true}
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

// ConfigFromVars builds a Config from the variable values (get returns "" for an unset variable).
// A bad value keeps the default and yields a warning.
func ConfigFromVars(get func(string) string, home string) (Config, []string) {
	c := DefaultConfig(home)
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
	strVar := func(name string, dst *string) {
		if v := strings.TrimSpace(get(name)); v != "" {
			*dst = v
		}
	}
	boolVar(VarEnabled, &c.Enabled)
	intVar(VarPort, &c.Port, 0, 65535)
	if v := strings.TrimSpace(get(VarPort)); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 && n <= 65535 {
			c.PortExplicit = true
		}
	}
	strVar(VarBind, &c.Bind)
	strVar(VarName, &c.Name)
	if v := strings.TrimSpace(get(VarDir)); v != "" {
		if strings.HasPrefix(v, "~/") {
			v = filepath.Join(home, v[2:])
		}
		c.Dir = v
	}
	if v := strings.ToLower(strings.TrimSpace(get(VarKind))); v != "" && v != KindTF {
		warn = append(warn, fmt.Sprintf("%s: %q is not supported; the relay serves /tfsp", VarKind, v))
	}
	boolVar(VarTLS, &c.TLS)
	if strings.TrimSpace(get(VarBind)) == "" && !c.TLS {
		c.Bind = "127.0.0.1" // plain ws:// is only allowed on loopback
	}
	strVar(VarCert, &c.CertFile)
	strVar(VarKey, &c.KeyFile)
	intVar(VarScrollback, &c.Scrollback, 100, 1000000)
	intVar(VarMaxClients, &c.MaxClients, 1, 64)
	intVar(VarMaxSessions, &c.MaxSessions, 1, 1000)
	if v := strings.TrimSpace(get(VarPairTTL)); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 10 || n > 7*24*3600 {
			warn = append(warn, fmt.Sprintf("%s: %q is not a number of seconds from 10 to 604800; keeping %d", VarPairTTL, v, int(c.PairTTL.Seconds())))
		} else {
			c.PairTTL = time.Duration(n) * time.Second
		}
	}
	if v := strings.ToLower(strings.TrimSpace(get(VarPairRole))); v != "" {
		if ValidRole(v) {
			c.PairRole = v
		} else {
			warn = append(warn, fmt.Sprintf("%s: %q is not viewer, operator or admin; keeping %s", VarPairRole, v, c.PairRole))
		}
	}
	if v := strings.TrimSpace(get(VarPublicURL)); v != "" {
		if _, err := wire.HostBinding(v); err != nil {
			warn = append(warn, fmt.Sprintf("%s: %q is not a wss:// address; ignored", VarPublicURL, v))
		} else {
			c.PublicURL = v
		}
	}
	if v := strings.TrimSpace(get(VarTrustedProxies)); v != "" {
		if _, err := proxyPrefixes(v); err != nil {
			warn = append(warn, fmt.Sprintf("%s: %v; ignored", VarTrustedProxies, err))
		} else {
			c.TrustedProxies = v
		}
	}
	if v := strings.TrimSpace(get(VarAddress)); v != "" {
		if _, err := ParseAddress(v); err != nil {
			warn = append(warn, fmt.Sprintf("%s: %q is not host[:port]; ignored", VarAddress, v))
		} else {
			c.Address = v
		}
	}
	for _, f := range []struct {
		name string
		dst  *string
	}{{VarWebCert, &c.WebCert}, {VarWebKey, &c.WebKey}} {
		strVar(f.name, f.dst)
		if strings.HasPrefix(*f.dst, "~/") {
			*f.dst = filepath.Join(home, (*f.dst)[2:])
		}
	}
	boolVar(VarCommands, &c.Commands)
	boolVar(VarGTF, &c.GTF)
	boolVar(VarWorldSave, &c.WorldSave)
	boolVar(VarLocal, &c.Local)
	boolVar(VarZlink, &c.Zlink)
	if v := strings.ToLower(strings.TrimSpace(get(VarNAWS))); v != "" {
		switch v {
		case NAWSActive, NAWSMin, NAWSMax, NAWSLocal:
			c.NAWS = v
		case "primary": // aliases (05, "Whose size the game is told, as built")
			c.NAWS = NAWSActive
		case "smallest":
			c.NAWS = NAWSMin
		case "largest":
			c.NAWS = NAWSMax
		default:
			warn = append(warn, fmt.Sprintf("%s: %q is not active, min, max or local; keeping %s", VarNAWS, v, c.NAWS))
		}
	}
	return c, warn
}

// proxyPrefixes reads squatter_trusted_proxies.
func proxyPrefixes(list string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, f := range strings.FieldsFunc(list, func(r rune) bool { return r == ',' || r == ' ' }) {
		if p, err := netip.ParsePrefix(f); err == nil {
			out = append(out, p)
			continue
		}
		a, err := netip.ParseAddr(f)
		if err != nil {
			return nil, fmt.Errorf("%q is not an address or a prefix", f)
		}
		out = append(out, netip.PrefixFrom(a, a.BitLen()))
	}
	return out, nil
}

// ParsePairArgs reads what /relay pair and wpmu --pair take: [viewer|operator|admin] [time], in
// either order. A time is like 90s, 5m or 1h. "" and 0 are the configured role and time.
func ParsePairArgs(args []string) (role string, ttl time.Duration, err error) {
	bad := errors.New("usage: [viewer|operator|admin] [time, like 90s, 5m or 1h]")
	for _, a := range args {
		a = strings.ToLower(a)
		if d, derr := time.ParseDuration(a); derr == nil {
			if ttl != 0 || d < 10*time.Second || d > 7*24*time.Hour {
				return "", 0, errors.New("a code lasts from 10s to 168h")
			}
			ttl = d
		} else if role == "" && ValidRole(a) {
			role = a
		} else {
			return "", 0, bad
		}
	}
	return role, ttl, nil
}

// ValidRole reports whether r is a device role.
func ValidRole(r string) bool { return r == "viewer" || r == "operator" || r == "admin" }

// IsLoopback reports whether a bind address only accepts connections from this machine.
func IsLoopback(bind string) bool {
	if bind == "localhost" {
		return true
	}
	ip := net.ParseIP(strings.Trim(bind, "[]"))
	return ip != nil && ip.IsLoopback()
}

// Path is the WebSocket endpoint.
func (c Config) Path() string {
	return "/tfsp"
}

// Validate checks combinations that must not be started.
func (c Config) Validate() error {
	if !c.TLS && !IsLoopback(c.Bind) {
		return fmt.Errorf("%s=off (plain ws://) is only allowed with a loopback %s (now %q)", VarTLS, VarBind, c.Bind)
	}
	if (c.CertFile == "") != (c.KeyFile == "") {
		return fmt.Errorf("%s and %s must be set together", VarCert, VarKey)
	}
	return nil
}

// ConfigFromVarsMap is ConfigFromVars over a map (for tests and tools).
func ConfigFromVarsMap(m map[string]string) (Config, []string) {
	return ConfigFromVars(func(n string) string { return m[n] }, "/home")
}
