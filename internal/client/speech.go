// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"github.com/itsnotyoutoday/gtfparser"
	"github.com/itsnotyoutoday/waypointmu/perm"
	"github.com/itsnotyoutoday/waypointmu/speech"
)

// speech.go: speech to text is not supported in wpmu, only in the WaypointMU Client (owner ruling;
// waypointmu docs/design/18-input-emoji-speech.md, B8). wpmu links no recognizer: /speech,
// wpmu.speech and Mudlet's stt table answer "not available" through a Manager with no backend.

const speechWhy = "speech to text is not available in wpmu; it works in the WaypointMU Client"

// speechMgr is a recognizer with no backend, made on first use.
func (c *Client) speechMgr() *speech.Manager {
	if c.speechM == nil {
		c.speechM = speech.New(speech.Options{Why: speechWhy})
	}
	return c.speechM
}

// /speech: says why wpmu cannot listen.
func (c *Client) cmdSpeech(_ *gtfparser.Interp, _ string) gtfparser.Value {
	c.termNote("% Speech to text is not available in wpmu; it works in the WaypointMU Client.")
	return gtfparser.Int(0)
}

// luaHost gives Lua wpmu.speech (lang/lua.SpeechHost): always unavailable here.
func (h *luaHost) Speech() *speech.Manager { return h.c.speechMgr() }

// SpeechPrincipal is who owner is in world's context (scope.go); never consulted for listening
// here (nothing can start), but the interface needs it.
func (h *luaHost) SpeechPrincipal(world, owner string) perm.Principal {
	return h.c.principal(world, owner)
}
