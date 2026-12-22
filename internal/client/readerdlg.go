// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import "github.com/waypointmu/gtfparser"

// readerdlg.go: the dialogs on the common path, as plain words for reader mode (a drawn window cannot
// be followed by a reader). Done: the world manager (/listworlds -g) and the add-world form (/addworld
// with no arguments), which are commands and a list; relay pairing is text already (/relay pair prints
// the code and where to type it). The other dialogs are left (reader.go lists them in the QA hand-off).

// readerWorldsDialog answers wpmu_dialog("worlds") and wpmu_dialog("worlds-add") in reader mode.
func (c *Client) readerWorldsDialog(name string) gtfparser.Value {
	switch name {
	case "worlds":
		c.out("Worlds (the world manager is a drawn window; these commands do the same):")
		c.in.Exec("/listworlds")
		c.out("/connect NAME connects. /addworld NAME HOST PORT adds a world (add -x for TLS; NAME CHAR PASS HOST PORT logs in for you).",
			"/addworld -T... changes how login works; /help addworld lists everything. /worldset edits one setting of a world.")
	default:
		c.out("Adding a world is a command in reader mode: /addworld NAME HOST PORT  (with TLS: /addworld -x NAME HOST PORT;",
			"with a character: /addworld NAME CHAR PASS HOST PORT). Then /connect NAME. /listworlds shows what you have.")
	}
	return gtfparser.Int(1)
}
