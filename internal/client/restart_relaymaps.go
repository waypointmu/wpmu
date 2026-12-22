// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"encoding/json"
	"strings"
)

// The relay's lookup maps (/relaymap, relaymaps.go and relayshapes.go) across /restart.
//
// What is carried is the declarations, as the operator typed them, and the new process declares them
// again: it reads the -k and -s variables from the restored interpreter, as /relaymap does the first
// time. So the section holds no secret the operator did not already hold the same way:
//   - a -k variable (an API key, a connection string) is carried by NAME only; its value is in the
//     engine section as the TF variable it always was, and nowhere else;
//   - the cache, the cached records, the answers and the last error are NOT carried (a map starts
//     cold and is filled by the first lookups), and neither is anything a map fetched;
//   - text the operator typed into a declaration (a -H header, a URL) is carried as typed: it was in
//     the operator's command or recipe file already, and the state file is local, mode 0600, for
//     the same user, machine and process lineage as the engine section that holds the variables.
// The section is optional: with no maps declared it is not written, and an older binary that does not
// know it skips it (the maps are then declared again by hand, as before).

const secRelayMaps = "relaymaps"

func init() { RegisterRestartSection(secRelayMaps, &relayMapsCarrier{}) }

// relayDeclRec is one successful /relaymap declaration: the role it declared ("users" for a user-source
// map) and the arguments as typed.
type relayDeclRec struct {
	Role string `json:"role"`
	Args string `json:"args"`
}

type relayMapsSection struct {
	Decls []relayDeclRec `json:"decls,omitempty"`
}

// keepRelayDecl remembers a declaration that was accepted. A role has one map, so a later declaration
// of the same role replaces the earlier; a user source can have several, in search order.
func (c *Client) keepRelayDecl(role, args string) {
	if role != "users" {
		for i, d := range c.relayDecls {
			if d.Role == role {
				c.relayDecls = append(c.relayDecls[:i], c.relayDecls[i+1:]...)
				break
			}
		}
	}
	c.relayDecls = append(c.relayDecls, relayDeclRec{Role: role, Args: strings.TrimSpace(args)})
}

type relayMapsCarrier struct{}

func (*relayMapsCarrier) Version() int   { return 1 }
func (*relayMapsCarrier) Required() bool { return false }

func (*relayMapsCarrier) RestartPlan(*Client) (carried, ends []RestartItem) { return nil, nil }
func (*relayMapsCarrier) RestartQuiesce(*Client) error                      { return nil }
func (*relayMapsCarrier) RestartRollback(*Client)                           {}

func (*relayMapsCarrier) RestartSave(c *Client, _ *RestartWriter) (any, error) {
	return relayMapsSection{Decls: c.relayDecls}, nil
}

func (*relayMapsCarrier) RestartRestore(c *Client, ctx *RestoreContext, _ int, data json.RawMessage) error {
	var sec relayMapsSection
	if err := json.Unmarshal(data, &sec); err != nil {
		return nil // optional state: unreadable means the maps are declared again by hand
	}
	if ctx.Probe || len(sec.Decls) == 0 || c.relayMaps == nil {
		return nil // rehearsal: declaring a map starts a fetch
	}
	for _, d := range sec.Decls {
		c.cmdRelayMap(c.in, d.Args)
	}
	return nil
}
