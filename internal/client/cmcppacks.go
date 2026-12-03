// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

// cmcppacks.go shows what the engine's CMCP core (waypointmu/cmcp) holds of a game's content: the
// packs it wants or has (/cmcp packs), the player's answer to a consent question (/cmcp pack, F5,
// F6) and the theme a screen is drawn in (spec 19.10). Fetching, hashing, signatures, origin
// pinning, consent rules and the cache are the core's.

import (
	"fmt"
	"sort"
	"strings"

	"github.com/itsnotyoutoday/cmcp/sdks/go/pack"
	"github.com/itsnotyoutoday/cmcp/sdks/go/session"
	"github.com/itsnotyoutoday/cmcp/sdks/go/theme"
	"github.com/itsnotyoutoday/waypointmu/cmcp"
	cmcpui "github.com/itsnotyoutoday/waypointmu/front/tui/cmcpcell"
)

// cmcpPacks are the layout packs session s's core holds, by id (nil when there is no core).
func (s *Session) cmcpPacks() map[string]*pack.Pack {
	if s.cm == nil {
		return nil
	}
	return s.cm.Packs()
}

// packDecide answers a consent prompt (id "" = the one pending).
func (c *Client) packDecide(s *Session, id string, allow bool) bool {
	if s.cm == nil || !s.cm.Decide(id, allow) {
		return false
	}
	c.scheduleRender()
	return true
}

// cmcpPacksList is /cmcp packs.
func (c *Client) cmcpPacksList(s *Session) []string {
	out := []string{fmt.Sprintf("%% consent mode: %s; cache: %d KiB", c.consentMode(), c.cmcpStore().Cache().Size()/1024)}
	if s == nil || s.cm == nil {
		return append(out, "% no packs for this world")
	}
	for _, j := range s.cm.Jobs() {
		out = append(out, fmt.Sprintf("%% %s %s  %s  (%s)", j.Ref.ID, j.Ref.Version, j.State, j.Why))
	}
	ids := make([]string, 0, len(s.cm.Packs()))
	for id := range s.cm.Packs() {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		out = append(out, "% active: "+id)
	}
	return out
}

// semverGT reports a > b by semver precedence (spec 19.10).
func semverGT(a, b string) bool { return cmcp.SemverGT(a, b) }

// cmcpResolveTheme applies the fallback chain of spec 19.10 to a selected theme id: a downloaded pack
// (verified, consented, with a cell part) when it beats the embedded copy (higher version, or
// %cmcp_dev_force_theme_download), else the embedded theme of that id, else plain. It asks the core to
// fetch the announced pack the first time the selection needs it.
func (c *Client) cmcpResolveTheme(s *Session, u *session.UI, id string) cmcpui.Theme {
	if s.cm == nil {
		return cmcpui.ThemeByName(id)
	}
	reg := s.cm.ThemeRegistry()
	force := onVar(c.in.Var("cmcp_dev_force_theme_download"))
	reg.SetForce(force)
	if u.Welcome != nil {
		for _, p := range u.Welcome.Packs {
			if p.Kind != "theme" || !strings.EqualFold(p.ID, id) || s.cm.Themes()[id] != nil || s.cm.ThemeAsked(id) {
				continue
			}
			// the selected theme is announced: fetch it when it beats the embedded copy (higher version,
			// or %cmcp_dev_force_theme_download); only the cell rendition is requested (spec 19.1)
			if b := theme.Builtin(id); b == nil || force || semverGT(p.Version, b.Version) {
				s.cm.AskTheme(id)
			}
		}
	}
	want, src := reg.Resolve(id)
	if src == theme.SourcePack {
		if dl := s.cm.Themes()[want]; dl != nil {
			return cmcpui.ThemeFromPack(dl)
		}
	}
	return cmcpui.ThemeByName(want)
}

// cmcpThemesList is /cmcp themes: the embedded themes, the announced theme packs and which one is used.
func (c *Client) cmcpThemesList(s *Session) []string {
	out := []string{"% embedded: " + strings.Join(theme.BuiltinIDs(), " ")}
	if s == nil || s.cm == nil {
		return out
	}
	u := s.cm.UI()
	if u.Welcome != nil {
		for _, p := range u.Welcome.Packs {
			if p.Kind == "theme" {
				st := "announced"
				if s.cm.Themes()[p.ID] != nil {
					st = "downloaded"
				}
				out = append(out, fmt.Sprintf("%% announced: %s %s (%s)", p.ID, p.Version, st))
			}
		}
	}
	id := c.cmcpThemeFor(s, u, "")
	src := "embedded"
	if dl := s.cm.Themes()[id]; dl != nil {
		src = "downloaded " + dl.Version
	} else if theme.Builtin(id) == nil {
		src = "plain (no such theme)"
	}
	out = append(out, "% active: "+id+" ("+src+"); %cmcp_theme_mode="+orStr(c.in.Var("cmcp_theme_mode"), "ship"))
	return out
}
