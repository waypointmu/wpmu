// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

// relayworlds.go: this wpmu as a relay shares its world list with its displays (waypointmu
// docs/design/27, ext.head feature worlds). One source of truth, edited from both sides: every
// attached display reads the worlds (with their group and game type, which travel as /worldset
// group= and game_type= so TF's world file format is untouched, and the session a connected one
// is) and hears every change, whoever made it: this terminal (/addworld, the /listworlds -g form,
// /renameworld, /unworld, /worldset group= or game_type=), a script, or a display. A display paired
// as admin may ask for edits; they run here as this terminal's would (the live rename included),
// write the world's line in the world file when asked or when squatter_world_save is on, and are
// broadcast before the display that asked is answered.

import (
	"errors"
	"github.com/waypointmu/wpmu/internal/registry"
	"os"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/waypointmu/front/remote"
	"github.com/waypointmu/waypointmu/head"
	"github.com/waypointmu/waypointmu/session"
	"github.com/waypointmu/waypointmu/swp/wire"
	"github.com/waypointmu/waypointmu/world"
	"github.com/waypointmu/wpmu/internal/squatter"
)

// relayWorldsState is the book as displays know it.
type relayWorldsState struct {
	host  *remote.WorldsHost
	rev   uint64            // the book's revision: one more per change told
	quiet bool              // a display's edit runs: it tells its one change itself when done
	ids   map[string]string // lower-cased name -> record id of the worlds told so far, so a delete can name the id it removed
}

// rememberWorldID keeps the id of the listed world called name.
func (c *Client) rememberWorldID(name, id string) {
	if id == "" {
		return
	}
	if c.rw.ids == nil {
		c.rw.ids = map[string]string{}
	}
	c.rw.ids[strings.ToLower(name)] = id
}

// relayWorldsHost is the ext.head worlds host (made once, for remoteHeadServer).
func (c *Client) relayWorldsHost() *remote.WorldsHost {
	if c.rw.host == nil {
		c.rw.host = &remote.WorldsHost{Book: relayBook{c}, Hub: func() *head.Hub { return c.heads }}
	}
	return c.rw.host
}

// relayBook is the world list as a remote.WorldBook (on the loop).
type relayBook struct{ c *Client }

// listed says whether a world is one displays see: named worlds, not /connect host port ones, and
// not DEFAULT (it holds defaults, not a game).
func listed(w gtfparser.WorldInfo) bool {
	return !w.Temp && !strings.HasPrefix(w.Name, "(") && !strings.EqualFold(w.Name, "default")
}

// relayWorld is one world as displays see it.
func (c *Client) relayWorld(w gtfparser.WorldInfo) wire.RelayWorld {
	r := wire.RelayWorld{TFWorld: tfWorld(w), ID: w.ID}
	c.rememberWorldID(w.Name, w.ID)
	r.MFile = "" // a macro file is code: never shown to displays
	r.Group, _ = c.ws.book.Setting(w.Name, world.GroupSetting)
	r.GameType, _ = c.ws.book.Setting(w.Name, world.GameTypeSetting)
	if s := c.sess(w.Name); s != nil && !s.dead() && s.squatID != "" {
		r.Session = s.squatID
	}
	return r
}

// Worlds implements remote.WorldBook: every listed world by name, and the groups they name.
func (b relayBook) Worlds() wire.WorldsList {
	c := b.c
	l := wire.WorldsList{Worlds: []wire.RelayWorld{}, Rev: c.rw.rev}
	seen := map[string]bool{}
	for _, w := range c.worldList(registry.WorldsForDisplays) {
		r := c.relayWorld(w)
		l.Worlds = append(l.Worlds, r)
		if g := r.Group; g != "" && !seen[strings.ToLower(g)] {
			seen[strings.ToLower(g)] = true
			l.Groups = append(l.Groups, g)
		}
	}
	sort.Slice(l.Groups, func(i, j int) bool { return strings.ToLower(l.Groups[i]) < strings.ToLower(l.Groups[j]) })
	return l
}

// relayWorldChanged tells every display a world changed (op put, delete or rename; name is the new
// name after a rename). While a display's edit runs it is quiet: the edit tells its change once,
// complete, when it is done.
func (c *Client) relayWorldChanged(op, name, oldName string) {
	if c.rw.quiet || c.heads == nil {
		return
	}
	ch := wire.WorldsChange{Op: op, Name: name, OldName: oldName, Author: c.worldAuthor}
	if op == wire.WorldsOpDelete {
		ch.ID = c.rw.ids[strings.ToLower(name)]
		delete(c.rw.ids, strings.ToLower(name))
	} else {
		w, ok := c.in.World(name)
		if !ok {
			return
		}
		if !listed(w) {
			return
		}
		r := c.relayWorld(w)
		ch.World, ch.ID = &r, r.ID
	}
	c.tellWorldChange(&ch)
}

func (c *Client) tellWorldChange(ch *wire.WorldsChange) {
	c.rw.rev++
	ch.Rev = c.rw.rev
	c.relayWorldsHost().Changed(*ch)
}

// relayWorldEvent is the engine's world event as a change for displays (squatWorldEvent).
func (c *Client) relayWorldEvent(e gtfparser.Event) {
	if len(e.Args) < 2 {
		return
	}
	switch {
	case e.Kind == "renameworld":
		c.relayWorldChanged(wire.WorldsOpRename, e.Args[1], e.Args[0])
	case e.Args[0] == "remove":
		c.relayWorldChanged(wire.WorldsOpDelete, e.Args[1], "")
	case e.Args[0] == "add" || e.Args[0] == "update":
		c.relayWorldChanged(wire.WorldsOpPut, e.Args[1], "")
	}
}

// validGroup checks a group name a display gives.
func validGroup(g string) error {
	if len(g) > 64 || !utf8.ValidString(g) || strings.ContainsAny(g, "\"\\") || strings.TrimSpace(g) != g {
		return errors.New("bad group name (up to 64 characters, no quotes, backslashes or leading or trailing spaces)")
	}
	for _, r := range g {
		if r < 0x20 || r == 0x7f {
			return errors.New("bad group name (no control characters)")
		}
	}
	return nil
}

// EditWorld implements remote.WorldBook: a display's edit, applied as this terminal's would.
func (b relayBook) EditWorld(e remote.WorldEdit) (remote.WorldEditResult, error) {
	c := b.c
	var res remote.WorldEditResult
	se := squatter.WorldEdit{Op: e.Op, Name: e.Name, NewName: e.NewName, BaseRev: e.BaseRev, Author: e.Author}
	var gt string
	if e.Op == wire.WorldsOpPut {
		if err := squatter.ValidateWorld(e.World.TFWorld); err != nil {
			return res, err
		}
		if err := squatter.ValidatePassword(e.Password); err != nil {
			return res, err
		}
		if err := validGroup(e.World.Group); err != nil {
			return res, err
		}
		gt = strings.ToLower(strings.TrimSpace(e.World.GameType))
		if gt == "auto" {
			gt = ""
		}
		if !session.ValidGameType(gt) {
			return res, errors.New("unknown game type " + e.World.GameType + " (known: " + session.GameTypeNames() + ")")
		}
		se.World, se.Password, se.ClearPassword = e.World.TFWorld, e.Password, e.ClearPassword
	} else if e.Op == wire.WorldsOpRename {
		if err := squatter.ValidateWorldName(e.NewName); err != nil {
			return res, err
		}
	}
	if e.ID != "" && e.Op != wire.WorldsOpPut {
		// the record id names the world; the name is only for peers that have no ids
		w, ok := c.worldByID(e.ID)
		if !ok {
			return res, remote.ErrWorldNotFound
		}
		e.Name, se.Name = w.Name, w.Name
	}
	var old *gtfparser.WorldInfo
	if w, ok := c.in.World(e.Name); ok {
		old = &w
	}

	c.worldAuthor, c.rw.quiet = e.Author, true
	r, err := squatter.ApplyWorldEdit(engineWorlds{c.in}, se)
	if err == nil && e.Op == wire.WorldsOpPut {
		c.setRelayWorldSettings(e.Name, e.World.Group, gt)
	}
	c.worldAuthor, c.rw.quiet = "", false
	if err != nil {
		var wc *squatter.WorldConflict
		switch {
		case errors.As(err, &wc):
			conflict := &remote.WorldConflict{}
			if wc.Current != nil {
				if w, ok := c.in.World(wc.Current.Name); ok {
					cur := c.relayWorld(w)
					conflict.Current = &cur
				}
			}
			return res, conflict
		case errors.Is(err, squatter.ErrWorldMissing):
			return res, remote.ErrWorldNotFound
		case errors.Is(err, squatter.ErrWorldExists):
			return res, remote.ErrWorldExists
		case errors.Is(err, squatter.ErrWorldBusy):
			return res, remote.ErrWorldBusy
		}
		return res, err
	}

	ch := wire.WorldsChange{Op: e.Op, Name: e.Name, Created: r.Created, Author: e.Author}
	if old != nil {
		ch.ID = old.ID // delete has nothing left to read it from; a rename keeps it
	}
	if e.Op == wire.WorldsOpDelete {
		delete(c.rw.ids, strings.ToLower(e.Name))
	}
	if e.Op == wire.WorldsOpRename {
		ch.Name, ch.OldName = e.NewName, e.Name
	}
	var now *gtfparser.WorldInfo
	if e.Op != wire.WorldsOpDelete {
		if w, ok := c.in.World(ch.Name); ok {
			now = &w
			rw := c.relayWorld(w)
			ch.World, ch.ID = &rw, rw.ID
		}
	}
	c.tellWorldChange(&ch)
	res.Change = ch
	c.auditRelayWorld(e, r)

	if e.Save || (c.sq != nil && c.sq.sq.Config().WorldSave) {
		res.Saved, res.SaveError = c.saveRelayWorldLine(e.Op, e.Name, now, old)
	}
	return res, nil
}

// setRelayWorldSettings stores a world's group and game type ("" removes them) as /worldset would.
func (c *Client) setRelayWorldSettings(name, group, gameType string) {
	b := c.ws.book
	changed := false
	set := func(n, v string) {
		cur, _ := b.Setting(name, n)
		if cur == v {
			return
		}
		changed = true
		if v == "" {
			b.Unset(name, n)
		} else if err := b.Set(name, n, v); err != nil {
			c.privateLine("% squatter: " + name + " " + n + ": " + err.Error())
		}
	}
	set(world.GroupSetting, group)
	before, _ := b.Setting(name, world.GameTypeSetting)
	set(world.GameTypeSetting, gameType)
	if after, _ := b.Setting(name, world.GameTypeSetting); after != before {
		c.gameTypeWorldSetting(name)
	}
	if changed {
		c.saveWorldsets()
	}
}

// setWorldGroup gives a world its group ("" none), as /worldset group= does, and tells attached
// displays (the world form).
func (c *Client) setWorldGroup(name, group string) {
	b := c.ws.book
	if cur, _ := b.Setting(name, world.GroupSetting); cur == group {
		return
	}
	if group == "" {
		b.Unset(name, world.GroupSetting)
	} else if err := b.Set(name, world.GroupSetting, group); err != nil {
		c.out("% Group: " + err.Error())
		return
	}
	c.saveWorldsets()
	c.relayWorldChanged(wire.WorldsOpPut, name, "")
}

// saveRelayWorldLine writes the edited world's line in the world file (or drops a deleted
// world's), leaving the rest of the file alone, as the /listworlds -g form does.
func (c *Client) saveRelayWorldLine(op, name string, now, old *gtfparser.WorldInfo) (bool, string) {
	var err error
	switch {
	case op == wire.WorldsOpDelete:
		_, err = c.dropWorldLine(name)
	case now != nil:
		_, err = c.saveWorldLine(*now, old)
	default:
		return false, "the world is gone"
	}
	if err != nil {
		if os.IsPermission(err) || strings.Contains(err.Error(), "restricted") {
			return false, "the world file could not be written: " + err.Error()
		}
		c.privateLine("% squatter: could not save " + worldFilePath(c) + ": " + err.Error())
		return false, "the world file could not be written"
	}
	return true, ""
}

// dropWorldLine removes a world's line from the world file; the rest of the file stays.
func (c *Client) dropWorldLine(name string) (string, error) {
	path := worldFilePath(c)
	if c.in.Restriction() >= gtfparser.RestrictFile {
		return path, errors.New("file writes are restricted")
	}
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return path, nil
	}
	if err != nil {
		return path, err
	}
	var out []string
	text := strings.TrimRight(string(b), "\n")
	if text == "" {
		return path, nil
	}
	drop := false
	for _, l := range strings.Split(text, "\n") {
		if n := lineWorld(l); n != "" && strings.EqualFold(n, name) {
			drop = true
			continue
		}
		out = append(out, l)
	}
	if !drop {
		return path, nil
	}
	data := ""
	if len(out) > 0 {
		data = strings.Join(out, "\n") + "\n"
	}
	return path, writeFileAtomic(path, []byte(data))
}

// auditRelayWorld prints one line on this terminal for a display's change: who and what.
func (c *Client) auditRelayWorld(e remote.WorldEdit, r squatter.WorldResult) {
	var what string
	switch e.Op {
	case wire.WorldsOpPut:
		what = "updated world " + e.Name
		if r.Created {
			what = "added world " + e.Name
		}
		if len(r.Changed) > 0 {
			what += " [" + strings.Join(r.Changed, ",") + "]"
		}
	case wire.WorldsOpDelete:
		what = "removed world " + e.Name
	case wire.WorldsOpRename:
		what = "renamed world " + e.Name + " to " + e.NewName
	}
	c.privateLine("% squatter: " + e.Author + " (admin) " + what)
}
