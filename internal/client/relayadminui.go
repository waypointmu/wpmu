// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

// relayadminui.go: the /relayadmin window. It is a dialog (dialog.go) with a tab row; its forms and
// questions are dialogs over it, so Esc goes back to it. It reads the relay again every second.

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/wpmu/internal/relay"
)

const (
	raTabSessions = iota
	raTabUsers
	raTabGroups
	raTabLimits
	raTabWall
)

type raWindow struct {
	c    *Client
	adm  *relay.Admin
	addr string
	d    *dialog
	list *dlgField

	sessions []relay.SessionInfo
	users    []relay.Player
	groups   []relay.Group
	said     string // what the last action did; shown in place of the tab's summary
	saidErr  bool
}

// raOpen shows the window; false when it does not fit.
func (c *Client) raOpen(adm *relay.Admin, addr string) bool {
	if w := c.sq.ra.win; w != nil && w.open() {
		return true
	}
	w := &raWindow{c: c, adm: adm, addr: addr}
	w.d = &dialog{title: "Relay admin · " + addr, width: 100, guard: true,
		tabs: []string{"1 Sessions", "2 Users", "3 Groups", "4 Limits", "5 Wall"}}
	w.d.onTab = w.show
	w.d.onKey = w.key
	w.d.before = w.fill
	w.show(raTabSessions)
	if !c.openDialog(w.d) {
		return false
	}
	c.sq.ra.win = w
	go w.watch()
	return true
}

// open reports whether the window is up, on top or under one of its forms.
func (w *raWindow) open() bool {
	for d := w.c.dlg; d != nil; d = d.parent {
		if d == w.d {
			return true
		}
	}
	return false
}

// watch redraws the window once a second until it is closed.
func (w *raWindow) watch() {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	stop := make(chan struct{})
	for {
		select {
		case <-w.c.done:
			return
		case <-stop:
			return
		case <-t.C:
		}
		gone := make(chan bool, 1)
		w.c.Post(func(*gtfparser.Interp) {
			if !w.open() {
				gone <- true
				return
			}
			if w.c.dlg == w.d {
				w.c.dlgRefresh()
			}
			gone <- false
		})
		select {
		case <-w.c.done:
			return
		case g := <-gone:
			if g {
				return
			}
		}
	}
}

func (w *raWindow) show(tab int) {
	d := w.d
	d.tab = tab
	w.said, w.saidErr = "", false
	w.list = &dlgField{kind: fList}
	d.fields = []*dlgField{w.list}
	btn := func(label string, act func()) {
		d.fields = append(d.fields, &dlgField{kind: fButton, label: label, act: act})
	}
	switch tab {
	case raTabSessions:
		w.list.act = w.kick
		btn("Kick", w.kick)
		btn("Cap", w.cap)
	case raTabUsers:
		w.list.act = w.editUser
		btn("Add", w.addUser)
		btn("Edit", w.editUser)
		btn("Password", w.password)
		btn("On/Off", w.toggleUser)
		btn("Kick", w.kickUser)
		btn("Delete", w.deleteUser)
	case raTabGroups:
		w.list.act = w.editGroup
		btn("New", func() { w.groupForm(nil) })
		btn("Edit", w.editGroup)
		btn("Delete", w.deleteGroup)
	case raTabLimits:
		w.list.act = w.editLimits
		btn("Edit", w.editLimits)
	case raTabWall:
		w.list.act = w.wall
		btn("Write a message", w.wall)
	}
	d.focus = 0
}

// fill reads the relay into the tab's rows, before every draw. The selection stays on the same
// session or name when rows come and go.
func (w *raWindow) fill() {
	c, f, d := w.c, w.list, w.d
	sel := w.selKey()
	f.height = max(c.ui.OutRows()-10, 3)
	inner := min(d.width, c.ui.W) - 4
	f.rows, f.header, f.hint = nil, "", ""
	sum := ""
	var err error
	switch d.tab {
	case raTabSessions:
		gameW := min(max(inner-43, 12), 48)
		f.header = raSessionHeader(gameW)
		f.hint = "No game sessions right now."
		if w.sessions, err = w.adm.SessionList(); err == nil {
			att, anon := 0, 0
			for i, s := range w.sessions {
				f.rows = append(f.rows, raSessionRow(i+1, s, c.cfg.Now(), gameW))
				if s.Attached {
					att++
				}
				if s.User == "" {
					anon++
				}
			}
			sum = fmt.Sprintf("%s: %d attached, %d held, %d anonymous.  k kick  c cap", raCount(len(w.sessions), "session"), att, len(w.sessions)-att, anon)
		}
	case raTabUsers:
		f.header = raUserHeader
		f.hint = "No accounts yet. Press a to add one."
		if w.users, err = w.adm.Accounts(); err == nil {
			for _, u := range w.users {
				f.rows = append(f.rows, raUserRow(u))
			}
			sum = raCount(len(w.users), "account") + ".  a add  e edit  p password  t on/off  k kick  d delete"
		}
	case raTabGroups:
		f.header = raGroupHeader
		f.hint = "No groups yet. Press n to make one."
		if w.groups, err = w.adm.Groups(); err == nil {
			for _, g := range w.groups {
				f.rows = append(f.rows, raGroupRow(g))
			}
			sum = raCount(len(w.groups), "group") + ".  n new  e edit  d delete"
		}
	case raTabLimits:
		f.header = "LIMIT                        NOW"
		var l relay.Limits
		if l, err = w.adm.Limits(); err == nil {
			cfg := w.adm.Config()
			yes := map[bool]string{true: "yes", false: "no"}
			f.rows = append(raLimitRows(l),
				fmt.Sprintf("%-28s %s", "Anonymous play", yes[cfg.Anonymous]),
				fmt.Sprintf("%-28s %s", "Any game may be dialled", yes[cfg.AllowAny]),
				fmt.Sprintf("%-28s %s", "A sign-in lasts", raAge(cfg.TokenTTL)))
			sum = "Changes last until wpmu restarts.  e edit"
		}
	case raTabWall:
		f.rows = []string{
			"A message to every game session on the relay.",
			"Players with the page open see it at once; a held session",
			"gets it when its player comes back.",
		}
		sum = "Enter or w to write one."
	}
	for i := range f.rows {
		if k := w.rowKey(i); k != "" && k == sel {
			f.sel = i
			break
		}
	}
	switch {
	case err != nil:
		d.setNote(err.Error(), true)
	case w.said != "":
		d.setNote(w.said, w.saidErr)
	default:
		d.setNote(sum, false)
	}
}

func (w *raWindow) rowKey(i int) string {
	switch {
	case w.d.tab == raTabSessions && i < len(w.sessions):
		return w.sessions[i].ID
	case w.d.tab == raTabUsers && i < len(w.users):
		return w.users[i].Name
	case w.d.tab == raTabGroups && i < len(w.groups):
		return w.groups[i].Name
	}
	return ""
}

func (w *raWindow) selKey() string {
	if w.list.sel < len(w.list.rows) {
		return w.rowKey(w.list.sel)
	}
	return ""
}

func (w *raWindow) say(msg string, isErr bool) {
	w.said, w.saidErr = strings.TrimPrefix(msg, "relay: "), isErr
	if w.c.dlg == w.d {
		w.c.dlgRefresh()
	}
}

// key takes the window's own keys: tabs by number or arrow, and each tab's letters.
func (w *raWindow) key(k string) bool {
	d := w.d
	f := d.focused()
	onList := f != nil && f.kind == fList
	switch k {
	case "1", "2", "3", "4", "5":
		w.show(int(k[0] - '1'))
		return true
	case "\x1b[C", "\x1bOC":
		if onList {
			w.show((d.tab + 1) % len(d.tabs))
			return true
		}
	case "\x1b[D", "\x1bOD":
		if onList {
			w.show((d.tab + len(d.tabs) - 1) % len(d.tabs))
			return true
		}
	}
	acts := [...]map[string]func(){
		raTabSessions: {"k": w.kick, "c": w.cap},
		raTabUsers:    {"a": w.addUser, "e": w.editUser, "p": w.password, "t": w.toggleUser, "k": w.kickUser, "d": w.deleteUser},
		raTabGroups:   {"n": func() { w.groupForm(nil) }, "e": w.editGroup, "d": w.deleteGroup},
		raTabLimits:   {"e": w.editLimits},
		raTabWall:     {"w": w.wall},
	}
	if a := acts[d.tab][k]; a != nil {
		a()
		return true
	}
	return false
}

// ---- questions and forms

// ask opens a yes-or-no box; Cancel has the focus.
func (w *raWindow) ask(title, question string, buttons ...*dlgField) {
	c := w.c
	d := &dialog{title: title, width: 62, note: question, guard: true}
	for _, b := range buttons {
		act := b.act
		b.kind = fButton
		b.act = func() { c.closeDialog(); act() }
		d.fields = append(d.fields, b)
	}
	d.fields = append(d.fields, &dlgField{kind: fButton, label: "Cancel", act: c.closeDialog})
	d.focus = len(d.fields) - 1
	c.openDialog(d)
}

// form opens fields with Save and Cancel. save returns what was done, or why it was not.
func (w *raWindow) form(title, button string, fields []*dlgField, save func() (string, error)) {
	c := w.c
	d := &dialog{title: title, width: 66, guard: true}
	wipe := func() {
		for _, f := range fields {
			if f.kind == fPassword {
				f.text, f.cur = nil, 0
			}
		}
	}
	d.fields = append(fields, &dlgField{kind: fButton, label: button, act: func() {
		msg, err := save()
		if err != nil {
			d.setNote(strings.TrimPrefix(err.Error(), "relay: "), true)
			return
		}
		wipe()
		c.closeDialog()
		w.say(msg, false)
	}}, &dlgField{kind: fButton, label: "Cancel", act: func() { wipe(); c.closeDialog() }})
	d.onEsc = func() { wipe(); c.closeDialog() }
	c.openDialog(d)
}

func raText(label, value, hint string) *dlgField {
	f := &dlgField{kind: fText, label: label, hint: hint}
	f.set(value)
	return f
}

func raNumber(f *dlgField) (int, error) {
	v := strings.TrimSpace(f.value())
	if v == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("%s: a number, please", f.label)
	}
	return n, nil
}

// ---- sessions

func (w *raWindow) session() (relay.SessionInfo, bool) {
	if w.list.sel < len(w.sessions) {
		return w.sessions[w.list.sel], true
	}
	w.say("No session is selected.", true)
	return relay.SessionInfo{}, false
}

func (w *raWindow) closed(n int, err error) {
	if err != nil {
		w.say(err.Error(), true)
		return
	}
	w.say("Disconnected "+raCount(n, "session")+".", false)
}

func (w *raWindow) kick() {
	s, ok := w.session()
	if !ok {
		return
	}
	bs := []*dlgField{{label: "Kick this session", act: func() { w.closed(w.adm.KickSession(s.ID)) }}}
	switch {
	case s.User != "":
		bs = append(bs, &dlgField{label: "All of " + s.User, act: func() { w.closed(w.adm.KickUser(s.User)) }})
	case s.Device != "":
		bs = append(bs, &dlgField{label: "All of this device", act: func() { w.closed(w.adm.KickDevice(s.Device)) }})
	}
	w.ask("Kick", fmt.Sprintf("Disconnect %s from %s:%d? The game connection is closed.", raWho(s), s.Host, s.Port), bs...)
}

func (w *raWindow) cap() {
	s, ok := w.session()
	if !ok {
		return
	}
	id := raIdentity(s)
	if id == "" {
		w.say("That session has no account or device to cap.", true)
		return
	}
	f := raText("Sessions", strconv.Itoa(s.Limit), "0 = the default")
	w.form("Most sessions for "+raWho(s), "Save", []*dlgField{f}, func() (string, error) {
		n, err := raNumber(f)
		if err != nil {
			return "", err
		}
		if err := w.adm.SetIdentityCap(id, n); err != nil {
			return "", err
		}
		return raWho(s) + " may have " + raCapWords(n) + ".", nil
	})
}

// ---- accounts

func (w *raWindow) user() (relay.Player, bool) {
	if w.list.sel < len(w.users) {
		return w.users[w.list.sel], true
	}
	w.say("No account is selected.", true)
	return relay.Player{}, false
}

func (w *raWindow) groupChoice(current string) *dlgField {
	f := &dlgField{kind: fChoice, label: "Group", choices: []string{"no group"}}
	gs, _ := w.adm.Groups()
	for _, g := range gs {
		f.choices = append(f.choices, g.Name)
	}
	if current != "" {
		for i, n := range f.choices {
			if i > 0 && n == current {
				f.ci = i
			}
		}
		if f.ci == 0 { // a group that was deleted: kept unless changed
			f.choices = append(f.choices, current)
			f.ci = len(f.choices) - 1
		}
	}
	return f
}

func groupOf(f *dlgField) string {
	if f.ci == 0 {
		return ""
	}
	return f.choice()
}

func raTwice(a, b *dlgField) (string, error) {
	pw := a.value()
	if strings.TrimSpace(pw) == "" {
		return "", fmt.Errorf("a password is required")
	}
	if pw != b.value() {
		return "", fmt.Errorf("the two passwords are different")
	}
	return pw, nil
}

func (w *raWindow) addUser() {
	name := raText("Name", "", "")
	p1 := &dlgField{kind: fPassword, label: "Password"}
	p2 := &dlgField{kind: fPassword, label: "Again"}
	group := w.groupChoice("")
	maxf, hold := raText("Sessions", "", "blank = group or relay default"), raText("Hold", "", "seconds, -1 forever, blank = default")
	w.form("New account", "Create", []*dlgField{name, p1, p2, group, maxf, hold}, func() (string, error) {
		pw, err := raTwice(p1, p2)
		if err != nil {
			return "", err
		}
		p := relay.Player{Name: strings.TrimSpace(name.value()), Enabled: true, Group: groupOf(group)}
		if p.MaxSessions, err = raNumber(maxf); err != nil {
			return "", err
		}
		if p.HoldTime, err = raNumber(hold); err != nil {
			return "", err
		}
		out, err := w.adm.CreateAccount(p, pw)
		if err != nil {
			return "", err
		}
		return "Account " + out.Name + " created.", nil
	})
}

func (w *raWindow) editUser() {
	u, ok := w.user()
	if !ok {
		return
	}
	group := w.groupChoice(u.Group)
	maxf, hold := raText("Sessions", strconv.Itoa(u.MaxSessions), "0 = group or relay default"), raText("Hold", strconv.Itoa(u.HoldTime), "seconds, -1 forever, 0 = default")
	exp := raText("Expires", "", "YYYY-MM-DD, blank = never")
	if u.Expires != nil {
		exp.set(u.Expires.Format("2006-01-02"))
	}
	w.form("Edit "+u.Name, "Save", []*dlgField{group, maxf, hold, exp}, func() (string, error) {
		p, err := raAccount(w.adm, u.Name)
		if err != nil {
			return "", err
		}
		p.Group = groupOf(group)
		if p.MaxSessions, err = raNumber(maxf); err != nil {
			return "", err
		}
		if p.MaxSessions < 0 || p.MaxSessions > 64 {
			return "", fmt.Errorf("sessions is 0..64")
		}
		if p.HoldTime, err = raNumber(hold); err != nil {
			return "", err
		}
		if p.Expires, err = raParseExpires(exp.value()); err != nil {
			return "", err
		}
		if _, err := w.adm.UpdateAccount(u.Name, p, ""); err != nil {
			return "", err
		}
		return "Account " + u.Name + " saved.", nil
	})
}

func (w *raWindow) password() {
	u, ok := w.user()
	if !ok {
		return
	}
	p1 := &dlgField{kind: fPassword, label: "New password"}
	p2 := &dlgField{kind: fPassword, label: "Again"}
	w.form("Password for "+u.Name, "Change", []*dlgField{p1, p2}, func() (string, error) {
		pw, err := raTwice(p1, p2)
		if err != nil {
			return "", err
		}
		p, err := raAccount(w.adm, u.Name)
		if err != nil {
			return "", err
		}
		if _, err := w.adm.UpdateAccount(u.Name, p, pw); err != nil {
			return "", err
		}
		return "Password changed for " + u.Name + ".", nil
	})
}

func (w *raWindow) toggleUser() {
	u, ok := w.user()
	if !ok {
		return
	}
	set := func(on bool) {
		p, err := raAccount(w.adm, u.Name)
		if err == nil {
			p.Enabled = on
			_, err = w.adm.UpdateAccount(u.Name, p, "")
		}
		switch {
		case err != nil:
			w.say(err.Error(), true)
		case on:
			w.say("Account "+u.Name+" enabled.", false)
		default:
			w.say("Account "+u.Name+" disabled.", false)
		}
	}
	if !u.Enabled {
		set(true)
		return
	}
	w.ask("Disable", "Disable "+u.Name+"? They are disconnected and cannot sign in until enabled again.", &dlgField{label: "Disable", act: func() { set(false) }})
}

func (w *raWindow) kickUser() {
	u, ok := w.user()
	if !ok {
		return
	}
	w.ask("Kick", "Disconnect every session of "+u.Name+" and sign them out?", &dlgField{label: "Kick", act: func() { w.closed(w.adm.KickUser(u.Name)) }})
}

func (w *raWindow) deleteUser() {
	u, ok := w.user()
	if !ok {
		return
	}
	w.ask("Delete", "Delete the account "+u.Name+"? Their sessions are disconnected. This cannot be undone.", &dlgField{label: "Delete", act: func() {
		if err := w.adm.DeleteAccount(u.Name); err != nil {
			w.say(err.Error(), true)
			return
		}
		w.say("Account "+u.Name+" deleted.", false)
	}})
}

// ---- groups

func (w *raWindow) group() (relay.Group, bool) {
	if w.list.sel < len(w.groups) {
		return w.groups[w.list.sel], true
	}
	w.say("No group is selected.", true)
	return relay.Group{}, false
}

func (w *raWindow) editGroup() {
	if g, ok := w.group(); ok {
		w.groupForm(&g)
	}
}

func (w *raWindow) groupForm(old *relay.Group) {
	var fields []*dlgField
	name := raText("Name", "", "")
	g := relay.Group{}
	title := "New group"
	if old != nil {
		g, title = *old, "Edit group "+old.Name
	} else {
		fields = append(fields, name)
	}
	maxf, hold := raText("Sessions", strconv.Itoa(g.MaxSessions), "0 = none"), raText("Hold", strconv.Itoa(g.HoldTime), "seconds, -1 forever, 0 = default")
	fields = append(fields, maxf, hold)
	w.form(title, "Save", fields, func() (string, error) {
		n := g.Name
		if old == nil {
			n = strings.TrimSpace(name.value())
			for _, x := range w.groups {
				if x.Name == n {
					return "", fmt.Errorf("that group already exists")
				}
			}
		}
		var err error
		out := relay.Group{Name: n}
		if out.MaxSessions, err = raNumber(maxf); err != nil {
			return "", err
		}
		if out.HoldTime, err = raNumber(hold); err != nil {
			return "", err
		}
		if out, err = w.adm.SaveGroup(out); err != nil {
			return "", err
		}
		return "Group " + out.Name + " saved.", nil
	})
}

func (w *raWindow) deleteGroup() {
	g, ok := w.group()
	if !ok {
		return
	}
	w.ask("Delete", "Delete the group "+g.Name+"? Accounts keep the name but lose its defaults.", &dlgField{label: "Delete", act: func() {
		if err := w.adm.RemoveGroup(g.Name); err != nil {
			w.say(err.Error(), true)
			return
		}
		w.say("Group "+g.Name+" deleted.", false)
	}})
}

// ---- limits and wall

func (w *raWindow) editLimits() {
	l, err := w.adm.Limits()
	if err != nil {
		w.say(err.Error(), true)
		return
	}
	fs := []*dlgField{
		raText("Browsers at once", strconv.Itoa(l.MaxClients), ""),
		raText("Per address", strconv.Itoa(l.MaxPerIP), "0 = no limit"),
		raText("Game sessions", strconv.Itoa(l.MaxSessions), ""),
		raText("Per device", strconv.Itoa(l.MaxPerDevice), "0 = no limit"),
		raText("Hold (seconds)", strconv.Itoa(l.HoldTime), "-1 = forever"),
	}
	w.form("Relay limits", "Save", fs, func() (string, error) {
		var n [5]int
		for i, f := range fs {
			var err error
			if n[i], err = raNumber(f); err != nil {
				return "", err
			}
		}
		if err := w.adm.ApplyLimits(relay.Limits{MaxClients: n[0], MaxPerIP: n[1], MaxSessions: n[2], MaxPerDevice: n[3], HoldTime: n[4]}); err != nil {
			return "", err
		}
		return "Limits saved.", nil
	})
}

func (w *raWindow) wall() {
	f := raText("Message", "", "")
	w.form("Message to everyone on the relay", "Send", []*dlgField{f}, func() (string, error) {
		msg := strings.TrimSpace(f.value())
		if msg == "" || len(msg) > 500 {
			return "", fmt.Errorf("a message of 1-500 characters, please")
		}
		w.c.raAnnounce(w.adm, msg, func(s string, isErr bool) {
			w.say(strings.ToUpper(s[:1])+s[1:], isErr)
		})
		return "Sending…", nil
	})
}
