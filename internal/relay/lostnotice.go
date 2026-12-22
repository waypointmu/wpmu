// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

import (
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)

// What the person running this relay is told when a game connection was lost: the relay stopped
// without carrying the game over (a crash), so the game dropped the player. The text the history
// spill kept is still on disk, and a window that comes back for the game is sent it (the `lost`
// frame, the kept text, then the close StatusLost, held.go serveLost).

// LostNotice is one such event for the owner.
type LostNotice struct {
	Session LostSession
	// Kept is the bytes of text kept: on a window's return, what was sent to it; when the loss was
	// first noticed, the offset the record knew of.
	Kept int64
	// Gap is "before" or "after" when what the window missed is not all there (serveLost); "" else.
	Gap string
	// Served is true when a returning window was just sent the kept text.
	Served bool
}

// lostHook is the Bridge's callback for LostNotice (nil: nobody is told).
type lostHook struct {
	mu sync.Mutex
	f  func(LostNotice)
}

// SetLostHook sets the function called, off the relay's own goroutines' locks, when a lost game is
// found at start and when a window is sent the text kept for one. nil turns it off.
func (b *Bridge) SetLostHook(f func(LostNotice)) {
	b.lostHook.mu.Lock()
	b.lostHook.f = f
	b.lostHook.mu.Unlock()
}

func (b *Bridge) tellLost(n LostNotice) {
	b.lostHook.mu.Lock()
	f := b.lostHook.f
	b.lostHook.mu.Unlock()
	if f != nil {
		f(n)
	}
}

// LostLine is the line the owner reads, in the client's own "% ..." style.
func LostLine(n LostNotice) string {
	ls := n.Session
	game := ls.World
	addr := net.JoinHostPort(ls.Host, strconv.Itoa(ls.Port))
	if game == "" {
		game = addr
	} else if ls.Host != "" {
		game += " (" + addr + ")"
	}
	who := ""
	if ls.Owner != "" {
		who = " for " + ls.Owner
	}
	at := ""
	if !ls.LostAt.IsZero() {
		at = " at " + ls.LostAt.Local().Format(time.DateTime)
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "%% relay: the game connection to %s%s was lost%s: the relay stopped without handing it over, so the game dropped it. ", game, who, at)
	switch {
	case n.Served && n.Kept > 0:
		fmt.Fprintf(&sb, "Here is what was kept: %d bytes of text were sent to the window that came back", n.Kept)
	case n.Served:
		sb.WriteString("The window that came back had already seen everything that was kept")
	case n.Kept > 0:
		fmt.Fprintf(&sb, "Here is what was kept: the text up to offset %d is on disk and is sent to a window that comes back", n.Kept)
	default:
		sb.WriteString("Nothing of its text was kept")
	}
	switch n.Gap {
	case "before":
		sb.WriteString("; some of the older text it missed is gone")
	case "after":
		sb.WriteString("; the last of the text was never written to disk")
	}
	sb.WriteString(". Connect again to play on.")
	return sb.String()
}
