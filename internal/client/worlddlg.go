// SPDX-License-Identifier: GPL-3.0-or-later

package client

// worlddlg.go: the world dialogs (dialog.go). /addworld with no arguments opens a form for a new
// world; /listworlds -g opens the world manager (list, connect, add, edit, delete, save). With any
// other arguments both commands are TinyFugue's, unchanged. Worlds are defined exactly as addworld()
// does (gtfparser DefineWorld) and saved to the world file WORLDFILE names (worlds.tf in the data
// folder unless the player changed it) in the line format /saveworld writes, which TinyFugue reads:
// the form's "Save to" box updates that world's line in the file (appending it when new) and leaves
// the rest of the file alone; the manager's Save writes every world, as /saveworld does.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/itsnotyoutoday/gtfparser"
	"github.com/itsnotyoutoday/waypointmu/session"
	"github.com/itsnotyoutoday/waypointmu/world"
)

// worldsDialogOK says whether the dialogs can be shown: wpmu draws its own screen.
func (c *Client) worldsDialogOK(cmd string) bool {
	if c.ui == nil || !c.ui.Visual || c.cfg.Headless {
		c.termNote("% " + cmd + " needs visual mode (/visual on).")
		return false
	}
	return true
}

// gameTypeChoices are the game type values the form offers: auto first.
func gameTypeChoices() []string {
	out := []string{"auto"}
	for _, k := range session.GameKinds {
		out = append(out, k.Type)
	}
	return append(out, session.GameTypeOther)
}

// openWorldForm opens the form: for a new world (old == nil) or to edit one.
func (c *Client) openWorldForm(old *gtfparser.WorldInfo) bool {
	title, ok := "Add world", "Add"
	if old != nil {
		title, ok = "Edit world "+old.Name, "Save"
	}
	file := filepath.Base(worldFilePath(c))
	d := &dialog{title: title, width: 66}
	text := func(label, hint, v string) *dlgField {
		f := &dlgField{kind: fText, label: label, hint: hint}
		f.set(v)
		return f
	}
	var w gtfparser.WorldInfo
	if old != nil {
		w = *old
	}
	pass := &dlgField{kind: fPassword, label: "Password"}
	pass.set(w.Password)
	gt := &dlgField{kind: fChoice, label: "Game type", choices: gameTypeChoices()}
	if old != nil {
		if v, _ := c.ws.book.Setting(old.Name, world.GameTypeSetting); v != "" {
			for i, ch := range gt.choices {
				if strings.EqualFold(ch, v) {
					gt.ci = i
				}
			}
		}
	}
	d.fields = []*dlgField{
		text("Name", "no spaces", w.Name),
		text("Host", "e.g. game.example.org", w.Host),
		text("Port", "e.g. 4201", w.Port),
		text("Character", "optional: logs you in", w.Character),
		pass,
		text("Type", "tiny, lp, diku, aber, lpp, telnet (login style)", w.Type),
		gt,
		{kind: fCheck, label: "TLS (encrypted connection)", on: w.SSL},
		{kind: fCheck, label: "Save to " + file, on: true},
		{kind: fButton, label: ok, act: func() { c.submitWorldForm(d, old) }},
		{kind: fButton, label: "Cancel", act: func() { c.closeDialog() }},
	}
	return c.openDialog(d)
}

// submitWorldForm checks the form and defines (and maybe saves) the world.
func (c *Client) submitWorldForm(d *dialog, old *gtfparser.WorldInfo) {
	get := func(l string) string { return strings.TrimSpace(d.field(l).value()) }
	w := gtfparser.WorldInfo{Name: get("Name"), Host: get("Host"), Port: get("Port"), Character: get("Character"),
		Password: d.field("Password").value(), Type: get("Type"), SSL: d.field("TLS (encrypted connection)").on}
	fail := func(focus, msg string) {
		d.setNote(msg, true)
		for i, f := range d.fields {
			if f.label == focus {
				d.focus = i
			}
		}
	}
	switch {
	case w.Name == "":
		fail("Name", "A world needs a name.")
		return
	case strings.ContainsAny(w.Name, " \t") || strings.HasPrefix(w.Name, "("):
		fail("Name", "The name may not contain spaces or start with (.")
		return
	case strings.EqualFold(w.Name, "default") && (w.Host != "" || w.Port != ""):
		fail("Host", "The DEFAULT world has no host or port.")
		return
	case (w.Host == "") != (w.Port == ""):
		fail("Port", "Give both a host and a port, or neither.")
		return
	case strings.ContainsAny(w.Host, " \t"):
		fail("Host", "The host may not contain spaces.")
		return
	case strings.ContainsAny(w.Port, " \t"):
		fail("Port", "The port may not contain spaces.")
		return
	case strings.ContainsAny(w.Type, " \t"):
		fail("Type", "The type may not contain spaces.")
		return
	}
	if old == nil {
		if _, exists := c.in.World(w.Name); exists {
			fail("Name", "A world "+w.Name+" exists already: edit it in /listworlds -g.")
			return
		}
	} else {
		w.MFile, w.SrcHost, w.NoProxy, w.Echo = old.MFile, old.SrcHost, old.NoProxy, old.Echo
		renamed := !strings.EqualFold(old.Name, w.Name)
		if renamed {
			if _, exists := c.in.World(w.Name); exists {
				fail("Name", "A world "+w.Name+" exists already.")
				return
			}
		}
		// addworld() keeps a field it is given empty: clearing one, or renaming, defines the world
		// afresh, which needs it not to be in use
		cleared := old.Host != "" && w.Host == "" || old.Port != "" && w.Port == "" ||
			old.Character != "" && w.Character == "" || old.Password != "" && w.Password == "" || old.Type != "" && w.Type == ""
		if renamed || cleared {
			if !c.in.RemoveWorld(old.Name) {
				fail("Name", "Disconnect from "+old.Name+" first to rename it or clear a field.")
				return
			}
		}
	}
	if !c.in.DefineWorld(w) {
		d.setNote("The world was refused (see the output).", true)
		if old != nil {
			c.in.DefineWorld(*old) // put it back as it was
		}
		return
	}
	gt := d.field("Game type").choice()
	cur := ""
	if old != nil {
		cur, _ = c.ws.book.Setting(old.Name, world.GameTypeSetting)
	}
	if !strings.EqualFold(gt, orStr(cur, "auto")) || old != nil && !strings.EqualFold(old.Name, w.Name) && gt != "auto" {
		c.cmdWorldset(c.in, w.Name+" "+world.GameTypeSetting+"="+gt)
	}
	verb := "Added"
	if old != nil {
		verb = "Updated"
	}
	msg := fmt.Sprintf("%% %s world %s", verb, w.Name)
	if d.field("Save to " + filepath.Base(worldFilePath(c))).on {
		path, err := c.saveWorldLine(w, old)
		if err != nil {
			d.setNote("Not saved: "+err.Error(), true)
			return
		}
		msg += " and saved it to " + path
	}
	c.echoLine(msg + ".")
	c.closeDialog()
	if m := c.dlg; m != nil && m.title == worldManagerTitle {
		c.refreshWorldManager(m, w.Name)
		m.setNote(strings.TrimPrefix(msg, "% ")+".", false)
	}
}

// worldLine is a world as /saveworld writes it (gtfparser's format, TinyFugue's).
func worldLine(w gtfparser.WorldInfo) string {
	need := 2
	switch {
	case w.SrcHost != "":
		need = 9
	case w.NoProxy || w.SSL || w.Echo:
		need = 8
	case w.MFile != "":
		need = 7
	case w.Character != "" || w.Password != "":
		need = 6
	case w.Host != "" || w.Port != "":
		need = 4
	}
	q := func(s string) string { return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"` }
	var b strings.Builder
	b.WriteString("/test addworld(" + q(w.Name) + ", " + q(w.Type))
	for i, v := range []string{w.Host, w.Port, w.Character, w.Password, w.MFile} {
		if need < i+3 {
			break
		}
		b.WriteString(", " + q(v))
	}
	if need >= 8 {
		f := ""
		if w.NoProxy {
			f += "p"
		}
		if w.SSL {
			f += "x"
		}
		if w.Echo {
			f += "e"
		}
		b.WriteString(", " + q(f))
	}
	if need >= 9 {
		b.WriteString(", " + q(w.SrcHost))
	}
	return b.String() + ")"
}

// lineWorld is the world a world file line defines: /test addworld("name", ...) as /saveworld
// writes it, or /addworld [options] name ... as typed; "" for any other line.
func lineWorld(l string) string {
	t := strings.TrimSpace(l)
	low := strings.ToLower(t)
	switch {
	case strings.HasPrefix(low, "/test addworld("):
		rest := strings.TrimSpace(t[len("/test addworld("):])
		if !strings.HasPrefix(rest, `"`) {
			return ""
		}
		var b strings.Builder
		for i := 1; i < len(rest); i++ {
			switch rest[i] {
			case '\\':
				if i+1 < len(rest) {
					i++
					b.WriteByte(rest[i])
				}
			case '"':
				return b.String()
			default:
				b.WriteByte(rest[i])
			}
		}
	case strings.HasPrefix(low, "/addworld "):
		for _, word := range strings.Fields(t)[1:] {
			if !strings.HasPrefix(word, "-") {
				return word
			}
		}
	}
	return ""
}

// saveWorldLine writes w into the world file: the line defining it (or old, when renamed) is
// replaced, else w is appended; every other line stays. It returns the file's path.
func (c *Client) saveWorldLine(w gtfparser.WorldInfo, old *gtfparser.WorldInfo) (string, error) {
	path := worldFilePath(c)
	if c.in.Restriction() >= gtfparser.RestrictFile {
		return path, fmt.Errorf("file writes are restricted")
	}
	b, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return path, err
	}
	names := []string{w.Name}
	if old != nil {
		names = append(names, old.Name)
	}
	match := func(l string) bool {
		n := lineWorld(l)
		for _, x := range names {
			if n != "" && strings.EqualFold(n, x) {
				return true
			}
		}
		return false
	}
	var out []string
	done := false
	text := strings.TrimRight(string(b), "\n")
	if text != "" {
		for _, l := range strings.Split(text, "\n") {
			if match(l) {
				if !done {
					out = append(out, worldLine(w))
					done = true
				}
				continue
			}
			out = append(out, l)
		}
	}
	if !done {
		out = append(out, worldLine(w))
	}
	return path, writeFileAtomic(path, []byte(strings.Join(out, "\n")+"\n"))
}

// writeFileAtomic writes a file readable only by its owner (it holds passwords), through a temporary
// file renamed over it.
func writeFileAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".worlds-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// ---- the world manager: /listworlds -g ----

const worldManagerTitle = "Worlds"

// managerWorlds are the worlds the manager lists: the named ones, by name (DEFAULT included).
func (c *Client) managerWorlds() []gtfparser.WorldInfo {
	var out []gtfparser.WorldInfo
	for _, w := range c.in.Worlds() {
		if !w.Temp && !strings.HasPrefix(w.Name, "(") {
			out = append(out, w)
		}
	}
	sortWorlds(out)
	return out
}

func sortWorlds(ws []gtfparser.WorldInfo) {
	for i := 1; i < len(ws); i++ {
		for j := i; j > 0 && strings.ToLower(ws[j].Name) < strings.ToLower(ws[j-1].Name); j-- {
			ws[j], ws[j-1] = ws[j-1], ws[j]
		}
	}
}

// worldRow is a world in the manager's list: name, type, address, character, and whether it is
// connected.
func (c *Client) worldRow(w gtfparser.WorldInfo, width int) string {
	addr := w.Host
	if w.Port != "" {
		addr += " " + w.Port
	}
	if w.SSL {
		addr += " tls"
	}
	mark := "  "
	if c.in.Exec("/test is_open(\"" + strings.ReplaceAll(w.Name, `"`, `\"`) + "\")").Truth() {
		mark = "● "
	}
	return trunc(worldRowFmt(mark, w.Name, w.Type, addr, w.Character), width)
}

func worldRowFmt(mark, name, typ, addr, char string) string {
	return fmt.Sprintf("%-2s%-16s %-10s %-28s %s", mark, trunc(name, 16), trunc(typ, 10), trunc(addr, 28), char)
}

func trunc(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	if n <= 1 {
		return string(r[:n])
	}
	return string(r[:n-1]) + "…"
}

// openWorldManager opens the manager.
func (c *Client) openWorldManager() bool {
	d := &dialog{title: worldManagerTitle, width: 78}
	sh := c.ui.OutRows()
	list := &dlgField{kind: fList, height: max(min(len(c.managerWorlds())+1, sh-9, 14), 3),
		hint: "No worlds yet: press a to add one.", header: worldRowFmt("", "NAME", "TYPE", "ADDRESS", "CHARACTER")}
	sel := func() (gtfparser.WorldInfo, bool) {
		ws := c.managerWorlds()
		if list.sel < len(ws) {
			return ws[list.sel], true
		}
		return gtfparser.WorldInfo{}, false
	}
	connect := func() {
		if w, ok := sel(); ok {
			if w.Host == "" {
				d.setNote(w.Name+" has no address to connect to.", true)
				return
			}
			c.closeAllDialogs()
			c.in.Exec("/connect " + w.Name)
		}
	}
	edit := func() {
		if w, ok := sel(); ok {
			c.openWorldForm(&w)
		}
	}
	del := func() {
		w, ok := sel()
		if !ok {
			return
		}
		c.confirm("Delete world", "Delete "+w.Name+"? (Save writes the change to the world file.)", "Delete", func() {
			if c.in.RemoveWorld(w.Name) {
				d.setNote("Deleted "+w.Name+". Save to remove it from the world file too.", false)
			} else {
				d.setNote("Disconnect from "+w.Name+" before deleting it.", true)
			}
			c.refreshWorldManager(d, "")
		})
	}
	save := func() {
		n := c.in.Exec("/saveworld").Int()
		d.setNote(fmt.Sprintf("Saved %d worlds to %s.", n, worldFilePath(c)), false)
	}
	list.act = connect
	d.fields = []*dlgField{
		list,
		{kind: fButton, label: "Connect", act: connect},
		{kind: fButton, label: "Add", act: func() { c.openWorldForm(nil) }},
		{kind: fButton, label: "Edit", act: edit},
		{kind: fButton, label: "Delete", act: del},
		{kind: fButton, label: "Save", act: save},
		{kind: fButton, label: "Close", act: func() { c.closeDialog() }},
	}
	d.letters = func(r rune) bool {
		switch r {
		case 'c', 'C':
			connect()
		case 'a', 'A':
			c.openWorldForm(nil)
		case 'e', 'E':
			edit()
		case 'd', 'D', 0x7f:
			del()
		case 's', 'S':
			save()
		case 'q', 'Q':
			c.closeDialog()
		default:
			return false
		}
		return true
	}
	c.refreshWorldManager(d, "")
	d.setNote("Enter connect · a add · e edit · d delete · s save to "+filepath.Base(worldFilePath(c)), false)
	return c.openDialog(d)
}

// refreshWorldManager lists the worlds again, selecting name when given.
func (c *Client) refreshWorldManager(d *dialog, name string) {
	list := d.fields[0]
	ws := c.managerWorlds()
	list.rows = list.rows[:0]
	for i, w := range ws {
		list.rows = append(list.rows, c.worldRow(w, 74))
		if name != "" && strings.EqualFold(w.Name, name) {
			list.sel = i
		}
	}
	list.sel = max(min(list.sel, len(ws)-1), 0)
}

// confirm asks a yes/no question in a small dialog over the current one.
func (c *Client) confirm(title, question, yes string, then func()) {
	d := &dialog{title: title, width: max(min(len(question)+6, 70), 40)}
	d.note = question
	d.fields = []*dlgField{
		{kind: fButton, label: yes, act: func() { c.closeDialog(); then() }},
		{kind: fButton, label: "Cancel", act: func() { c.closeDialog() }},
	}
	d.focus = 1 // the safe answer
	c.openDialog(d)
}

// installWorldDialogs wraps /listworlds for -g; /addworld's form is in installAddworld.
func (c *Client) installWorldDialogs() {
	base, ok := c.in.Command("listworlds")
	if !ok {
		return
	}
	c.in.RegisterCommand("listworlds", func(in *gtfparser.Interp, args string) gtfparser.Value {
		if strings.TrimSpace(args) != "-g" {
			return base(in, args)
		}
		if !c.worldsDialogOK("/listworlds -g") || !c.openWorldManager() {
			if c.ui != nil && c.ui.Visual {
				c.termNote("% /listworlds -g: the window is too small for the world manager.")
			}
			return gtfparser.Int(0)
		}
		return gtfparser.Int(int64(len(c.managerWorlds())))
	})
}
