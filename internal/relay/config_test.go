// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

import (
	"strings"
	"testing"
	"time"
)

func TestDefaults(t *testing.T) {
	c, warn := ConfigFromVarsMap(nil)
	if len(warn) != 0 {
		t.Fatalf("warnings: %v", warn)
	}
	if c.Enabled {
		t.Fatal("relay is on by default")
	}
	if !c.Bridge || c.Path != DefaultPath || c.AdminPath != DefaultAdminPath {
		t.Fatalf("paths: bridge=%v path=%q admin=%q", c.Bridge, c.Path, c.AdminPath)
	}
	if got := strings.Join(c.Subprotocols, ","); got != DefaultSubprotocol {
		t.Fatalf("subprotocols: %q", got)
	}
	if !c.Anonymous || c.HoldTime != DefaultHoldTime || c.SessionTTL != DefaultSessionTTL {
		t.Fatalf("anonymous=%v hold=%v ttl=%v", c.Anonymous, c.HoldTime, c.SessionTTL)
	}
	if c.MaxClients != DefaultMaxClients || c.MaxPerIP != DefaultMaxPerIP || c.LogLevel != DefaultLogLevel {
		t.Fatalf("limits: clients=%d perip=%d log=%q", c.MaxClients, c.MaxPerIP, c.LogLevel)
	}
	if err := c.Validate(); err != nil {
		t.Fatalf("disabled relay must validate: %v", err)
	}
}

func TestEnabledAny(t *testing.T) {
	c, warn := ConfigFromVarsMap(map[string]string{
		VarEnabled:    "on",
		VarAllow:      "any",
		VarHoldTime:   "600",
		VarSessionTTL: "3600",
		VarOrigins:    "https://play.waypointmu.net",
	})
	if len(warn) != 0 {
		t.Fatalf("warnings: %v", warn)
	}
	if !c.Enabled || !c.AllowAny || len(c.Allow) != 0 {
		t.Fatalf("enabled=%v any=%v allow=%v", c.Enabled, c.AllowAny, c.Allow)
	}
	if c.HoldTime != 10*time.Minute || c.SessionTTL != time.Hour {
		t.Fatalf("hold=%v ttl=%v", c.HoldTime, c.SessionTTL)
	}
	if err := c.Validate(); err != nil {
		t.Fatalf("validate: %v", err)
	}
}

func TestAllowList(t *testing.T) {
	c, _ := ConfigFromVarsMap(map[string]string{
		VarEnabled: "on",
		VarAllow:   "mud.example.org:4201, other.example.org:4202",
	})
	if c.AllowAny {
		t.Fatal("any set")
	}
	if got := strings.Join(c.Allow, ","); got != "mud.example.org:4201,other.example.org:4202" {
		t.Fatalf("allow: %q", got)
	}
	if err := c.Validate(); err != nil {
		t.Fatalf("validate: %v", err)
	}
}

func TestWarningsKeepDefaults(t *testing.T) {
	c, warn := ConfigFromVarsMap(map[string]string{
		VarEnabled:  "maybe",
		VarHoldTime: "soon",
		VarPath:     "telnet",
		VarLogLevel: "loud",
	})
	if len(warn) != 4 {
		t.Fatalf("want 4 warnings, got %v", warn)
	}
	if c.Enabled {
		t.Fatal("enabled changed by a bad value")
	}
	if c.HoldTime != DefaultHoldTime || c.Path != DefaultPath || c.LogLevel != DefaultLogLevel {
		t.Fatalf("defaults not kept: hold=%v path=%q log=%q", c.HoldTime, c.Path, c.LogLevel)
	}
}

func TestValidateErrors(t *testing.T) {
	base := func() Config {
		c := DefaultConfig()
		c.Enabled = true
		c.AllowAny = true
		return c
	}
	t.Run("same path", func(t *testing.T) {
		c := base()
		c.AdminPath = c.Path
		if err := c.Validate(); err == nil {
			t.Fatal("same path accepted")
		}
	})
	t.Run("no targets", func(t *testing.T) {
		c := base()
		c.AllowAny = false
		if err := c.Validate(); err == nil {
			t.Fatal("no targets accepted")
		}
	})
	t.Run("anonymous off without auth", func(t *testing.T) {
		c := base()
		c.Anonymous = false
		if err := c.Validate(); err == nil {
			t.Fatal("anonymous off without auth accepted")
		}
	})
	t.Run("bad origin", func(t *testing.T) {
		c := base()
		c.Origins = []string{"play.waypointmu.net"}
		if err := c.Validate(); err == nil {
			t.Fatal("origin without a scheme accepted")
		}
	})
	t.Run("bridge without subprotocols", func(t *testing.T) {
		c := base()
		c.Subprotocols = nil
		if err := c.Validate(); err == nil {
			t.Fatal("empty subprotocols accepted")
		}
	})
}

func TestExpandHome(t *testing.T) {
	c, _ := ConfigFromVarsMap(map[string]string{
		VarEnabled:   "on",
		VarAllow:     "any",
		VarAuthFile:  "~/relay/auth.json",
		VarDB:        "~/relay/relay.db",
		VarAllowFile: "~/relay/allow.json",
	})
	if c.AuthFile != "/home/relay/auth.json" || c.DBPath != "/home/relay/relay.db" || c.AllowFile != "/home/relay/allow.json" {
		t.Fatalf("home not expanded: %q %q %q", c.AuthFile, c.DBPath, c.AllowFile)
	}
}

func TestAllowLocalAndRestrict(t *testing.T) {
	c, warn := ConfigFromVarsMap(map[string]string{
		"relay_allow_local":   "on",
		"relay_host_restrict": "10.0.0.0/8, 192.0.2.0/24, not-a-cidr",
		"relay_host_allow":    "10.1.0.0/16",
	})
	if !c.AllowLocal {
		t.Fatal("relay_allow_local not parsed")
	}
	if len(c.RestrictNets) != 2 {
		t.Fatalf("restrict nets = %d, want 2", len(c.RestrictNets))
	}
	if len(warn) == 0 {
		t.Fatal("bad CIDR not warned about")
	}
	if len(c.AllowNets) != 1 {
		t.Fatalf("allow nets = %d, want 1", len(c.AllowNets))
	}
	if !c.Policy().AllowLoopback {
		t.Fatal("policy lost AllowLocal")
	}
}
