// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

// Package online is wpmu's side of Waypoint Online: signing in through the website, and the list
// of the player's own relays in their account. Tokens are never put in an address or a log; the
// only thing kept is the refresh token, in a file only the player can read.
package online

// Config is where Waypoint Online is. Every value is public.
type Config struct {
	Site   string `json:"site"` // the website: the sign-in page
	Play   string `json:"play"` // the web client: the one web origin a relay takes a browser's pairing from
	Rest   string `json:"rest"` // PostgREST
	Auth   string `json:"auth"` // GoTrue
	APIKey string `json:"apikey,omitempty"`
}

// Production is the live service.
var Production = Config{
	Site: "https://waypointmu.net",
	Play: "https://play.waypointmu.net",
	Rest: "https://api.waypointmu.net/rest/v1",
	Auth: "https://api.waypointmu.net/auth/v1",
}
