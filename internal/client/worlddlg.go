// SPDX-License-Identifier: GPL-3.0-or-later

package client

// worlddlg.go: the world dialogs (dialog.go): a form for a new world (worlds-add) and the world
// manager (worlds: list, connect, add, edit, delete, save). TF opens them by name with
// wpmu_dialog(name) or /wpmu_dialog name; cairn-gtf's cairn-worlds.tf makes /addworld typed with no
// arguments open the form and /listworlds -g the manager (wpmu_typed() tells a typed line from a
// script). With any other arguments, and from scripts, both commands are TinyFugue's, unchanged. Worlds are defined exactly as addworld()
// does (gtfparser DefineWorld) and saved to the world file WORLDFILE names (worlds.tf in the data
// folder unless the player changed it) in the line format /saveworld writes, which TinyFugue reads:
// the form's "Save to" box updates that world's line in the file (appending it when new) and leaves
// the rest of the file alone; the manager's Save writes every world, as /saveworld does.

import (
	"fmt"
	"github.com/waypointmu/wpmu/internal/registry"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/waypointmu/waypointmu/session"
	"github.com/waypointmu/waypointmu/swp/wire"
	"github.com/waypointmu/waypointmu/tfe"
	"github.com/waypointmu/waypointmu/world"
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

// tfTypeOther is the Type choice for a type the list does not have (TF allows any).
const tfTypeOther = "Other..."

// tfTypeField is the form's Type choice: the types the library knows, then Other... (the world's own
// type when the list lacks it, in the Other type field).
func tfTypeField(cur string) *dlgField {
	f := &dlgField{kind: fChoice, label: "Type"}
	for _, t := range world.TFTypes {
		f.choices = append(f.choices, t.Label)
	}
	f.choices = append(f.choices, tfTypeOther)
	f.ci = len(f.choices) - 1
	if t, ok := world.TFTypeInfo(cur); ok {
		for i, x := range world.TFTypes {
			if x.Type == t.Type {
				f.ci = i
			}
		}
	}
	f.desc = func(choice string) string {
		if choice == tfTypeOther {
			return "A type of your own (TF allows any): give it below; the library's hooks match it as a pattern (tiny.* is tiny)."
		}
		for _, t := range world.TFTypes {
			if t.Label == choice {
				return t.Summary
			}
		}
		return ""
	}
	return f
}

// followGameType makes a new world's Type follow its Game type (world.DefaultTFType) until the
// player chooses a Type.
func followGameType(typ, gt *dlgField) {
	touched := false
	typ.changed = func() { touched = true }
	gt.changed = func() {
		if touched {
			return
		}
		want := world.DefaultTFType(gt.choice())
		for i, t := range world.TFTypes {
			if t.Type == want {
				typ.ci = i
			}
		}
	}
}

// otherType is what the Other type field starts with: the world's type when the list lacks it.
func otherType(t string) string {
	if _, ok := world.TFTypeInfo(t); ok {
		return ""
	}
	return t
}

// formTFType is the type the form gives: the chosen one, or the Other type field's.
func formTFType(d *dialog) string {
	ch := d.field("Type").choice()
	if ch == tfTypeOther {
		return strings.TrimSpace(d.field("Other type").value())
	}
	for _, t := range world.TFTypes {
		if t.Label == ch {
			return t.Type
		}
	}
	return ""
}

// displayNameSetting is the per-world setting (/worldset <world> name="Typhon Accords") that keeps
// the name the player typed when it is not a name TinyFugue can have: TF world names carry no
// spaces and nothing a macro cannot quote. The TF name is what commands, the world file and
// /listworlds use; the display name is what wpmu's own screens (the world manager, the form's
// title) show. Free-form worldset names are allowed (world.Book.Set), so no library change.
const displayNameSetting = "name"

// tfWorldName is the TinyFugue world name of a display name. Keep it in step with
// config.TFWorldName (waypointmu app/config/worldfile.go), which the desktop client uses: blanks
// and % $ \ ; " ' ` become "_", the ends trimmed. (wpmu does not import the desktop's app/config.)
func tfWorldName(name string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || r == '%' || r == '$' || r == '\\' || r == ';' || r == '"' || r == '\'' || r == '`' {
			return '_'
		}
		return r
	}, strings.TrimSpace(name))
}

// worldDisplay is the name wpmu's screens show for world name: its display name, else the name.
//
// A world typed as /addworld "Typhon Accords" has no setting: the engine keeps the name with the
// world (and in the world file). It counts only while it still is that world's name, so one left
// over from before a rename does not.
func (c *Client) worldDisplay(name string) string {
	if v, ok := c.ws.book.Setting(name, displayNameSetting); ok && v != "" {
		return v
	}
	if w, ok := c.in.World(name); ok {
		if v := w.Opts[displayNameSetting]; v != "" && (strings.EqualFold(spacedWorldName(v), w.Name) || strings.EqualFold(tfWorldName(v), w.Name)) {
			return v
		}
	}
	return name
}

// worldByDisplay is the world whose display name is exactly d, when there is one and only one and
// no world is itself named d (a TF name always wins). "" otherwise.
func (c *Client) worldByDisplay(d string) string {
	if d == "" {
		return ""
	}
	if _, ok := c.in.World(d); ok {
		return ""
	}
	found := ""
	for _, w := range c.ws.book.SettingWorlds() {
		if v, _ := c.ws.book.Setting(w, displayNameSetting); v == d {
			if found != "" {
				return ""
			}
			found = w
		}
	}
	if found != "" {
		if _, ok := c.in.World(found); !ok {
			return ""
		}
	}
	return found
}

// setWorldDisplay keeps display as name's display name; one equal to the TF name is not kept.
func (c *Client) setWorldDisplay(name, display string) {
	b := c.ws.book
	if display == name {
		display = ""
	}
	if cur, _ := b.Setting(name, displayNameSetting); cur == display {
		return
	}
	if display == "" {
		b.Unset(name, displayNameSetting)
	} else if err := b.Set(name, displayNameSetting, display); err != nil {
		c.out("% Name: " + err.Error())
		return
	}
	c.saveWorldsets()
	c.relayWorldChanged(wire.WorldsOpPut, name, "")
}

// validDisplayName refuses what a world setting cannot hold: control characters, over 64 characters.
func validDisplayName(d string) error {
	if utf8.RuneCountInString(d) > 64 || !utf8.ValidString(d) {
		return fmt.Errorf("The name may have 64 characters at most.")
	}
	for _, r := range d {
		if r < 0x20 || r == 0x7f {
			return fmt.Errorf("The name may not contain control characters.")
		}
	}
	return nil
}

// installConnectDisplay lets /connect take a world's display name when it is exact and unambiguous
// ("/connect Typhon Accords"); anything else reaches TinyFugue's /connect as typed.
func (c *Client) installConnectDisplay() {
	base, ok := c.in.Command("connect")
	if !ok {
		return
	}
	c.in.RegisterCommand("connect", func(in *tfe.Interp, args string) tfe.Value {
		if w := c.worldByDisplay(strings.TrimSpace(args)); w != "" {
			args = w
		}
		return base(in, args)
	})
}

// openWorldForm opens the form: for a new world (old == nil) or to edit one.
func (c *Client) openWorldForm(old *tfe.WorldInfo) bool {
	title, ok := "Add world", "Add"
	if old != nil {
		title, ok = "Edit world "+c.worldDisplay(old.Name), "Save"
	}
	file := filepath.Base(worldFilePath(c))
	d := &dialog{title: title, width: 66}
	text := func(label, hint, v string) *dlgField {
		f := &dlgField{kind: fText, label: label, hint: hint}
		f.set(v)
		return f
	}
	var w tfe.WorldInfo
	if old != nil {
		w = *old
	}
	pass := &dlgField{kind: fPassword, label: "Password"}
	pass.set(w.Password)
	gt := &dlgField{kind: fChoice, label: "Game type", choices: gameTypeChoices()}
	gt.ci = c.formGameType(old)
	typ := tfTypeField(w.Type)
	if old == nil {
		followGameType(typ, gt)
	}
	group := ""
	if old != nil {
		group, _ = c.ws.book.Setting(old.Name, world.GroupSetting)
	}
	d.fields = []*dlgField{
		text("Name", "spaces are fine", c.worldDisplay(w.Name)),
		text("Host", "e.g. game.example.org", w.Host),
		text("Port", "e.g. 4201", w.Port),
		text("Character", "optional: logs you in", w.Character),
		pass,
		typ,
		text("Other type", "when Type is Other...", otherType(w.Type)),
		gt,
		text("Group", "optional: World managers list it there", group),
		{kind: fCheck, label: "TLS (encrypted connection)", on: w.SSL},
		{kind: fCheck, label: "Save to " + file, on: true},
		{kind: fButton, label: ok, act: func() { c.submitWorldForm(d, old) }},
		{kind: fButton, label: "Cancel", act: func() { c.closeDialog() }},
	}
	return c.openDialog(d)
}

// formGameType is the Game type choice the form opens with: the world's setting, else what
// /addworld -g gave the world, else auto.
func (c *Client) formGameType(old *tfe.WorldInfo) int {
	if old == nil {
		return 0
	}
	v, _ := c.ws.book.Setting(old.Name, world.GameTypeSetting)
	if v == "" {
		v = old.Opts[world.GameTypeSetting]
	}
	for i, ch := range gameTypeChoices() {
		if strings.EqualFold(ch, v) {
			return i
		}
	}
	return 0
}

// submitWorldForm checks the form and defines (and maybe saves) the world.
func (c *Client) submitWorldForm(d *dialog, old *tfe.WorldInfo) {
	get := func(l string) string { return strings.TrimSpace(d.field(l).value()) }
	display := get("Name")
	tfName := tfWorldName(display)
	retyped := old == nil || display != c.worldDisplay(old.Name)
	if !retyped {
		tfName = old.Name // not retyped: the TF name stays as it is (a world file may hold any name)
	}
	if tfName == display {
		display = ""
	}
	openedGameType := c.formGameType(old)
	// an edit starts from the world as it is, so what the form does not show (charset, -o options,
	// the other flags, the macro file) stays
	var w tfe.WorldInfo
	if old != nil {
		w = *old
		if cur, ok := c.in.World(old.Name); ok {
			w = cur
		}
		w.Opts = maps.Clone(w.Opts)
	}
	typ := formTFType(d)
	if old != nil && strings.EqualFold(typ, w.Type) {
		typ = w.Type // the list's spelling is not a change
	}
	w.Name, w.Host, w.Port, w.Character = tfName, get("Host"), get("Port"), get("Character")
	w.Password, w.Type, w.SSL = d.field("Password").value(), typ, d.field("TLS (encrypted connection)").on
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
	case strings.HasPrefix(w.Name, "("):
		fail("Name", "A name starting with ( is reserved for temporary worlds such as (unnamed1): choose another.")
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
	case d.field("Type").choice() == tfTypeOther && w.Type == "":
		fail("Other type", "Give the type, or choose one of the list.")
		return
	case strings.ContainsAny(w.Type, " \t"):
		fail("Other type", "The type may not contain spaces.")
		return
	}
	if err := validDisplayName(orStr(display, w.Name)); err != nil {
		fail("Name", err.Error())
		return
	}
	group := get("Group")
	if err := validGroup(group); err != nil {
		fail("Group", "The group may not contain quotes, backslashes or control characters (64 at most).")
		return
	}
	if old == nil {
		if _, exists := c.in.World(w.Name); exists {
			fail("Name", clashMsg(c, orStr(display, w.Name), w.Name, "exists already: edit it in /listworlds -g"))
			return
		}
	} else {
		renamed := old.Name != w.Name
		if renamed && !strings.EqualFold(old.Name, w.Name) {
			if _, exists := c.in.World(w.Name); exists {
				fail("Name", clashMsg(c, orStr(display, w.Name), w.Name, "exists already"))
				return
			}
		}
		if renamed {
			// a rename keeps the connection: the world and everything kept by its name move
			if _, err := c.in.RenameWorld(old.Name, w.Name); err != nil {
				fail("Name", "Could not rename "+old.Name+": "+err.Error())
				return
			}
		}
	}
	// what /addworld -g and -n put on the world follows a change made here
	gt := d.field("Game type")
	gtChanged := gt.ci != openedGameType
	if gtChanged && w.Opts[world.GameTypeSetting] != "" {
		setOpt(w.Opts, world.GameTypeSetting, gt.choice(), "auto")
	}
	if retyped && w.Opts[displayNameSetting] != "" {
		setOpt(w.Opts, displayNameSetting, display, "")
	}
	define := c.in.DefineWorld
	if old != nil && !strings.EqualFold(w.Name, "default") {
		// every field as given, an empty one cleared, the connection and history kept
		define = func(w tfe.WorldInfo) bool { _, err := c.in.PutWorld(w); return err == nil }
	}
	if !define(w) {
		d.setNote("The world was refused (see the output).", true)
		if old != nil { // put it back as it was
			if old.Name != w.Name {
				c.in.RenameWorld(w.Name, old.Name)
			}
			c.in.PutWorld(*old)
		}
		return
	}
	if gtChanged {
		c.cmdWorldset(c.in, w.Name+" "+world.GameTypeSetting+"="+gt.choice())
	}
	c.setWorldGroup(w.Name, group)
	if retyped {
		c.setWorldDisplay(w.Name, display)
	}
	verb := "Added"
	if old != nil {
		verb = "Updated"
	}
	msg := fmt.Sprintf("%% %s world %s", verb, w.Name)
	if display != "" {
		msg = fmt.Sprintf("%% Saved as %s (shown as %s)", w.Name, display)
	}
	if d.field("Save to " + filepath.Base(worldFilePath(c))).on {
		path, err := c.saveWorldLine(w, old)
		if err != nil {
			d.setNote("Not saved: "+err.Error(), true)
			return
		}
		if display != "" {
			msg += " in " + path
		} else {
			msg += " and saved it to " + path
		}
	}
	c.echoLine(msg + ".")
	c.closeDialog()
	if m := c.dlg; m != nil && m.title == worldManagerTitle {
		c.refreshWorldManager(m, w.Name)
		m.setNote(strings.TrimPrefix(msg, "% ")+".", false)
	}
}

// clashMsg says that the TF name tf (of the name the player typed) is taken, and by which world.
func clashMsg(c *Client, typed, tf, what string) string {
	if typed == tf {
		return "A world " + tf + " " + what + "."
	}
	other := c.worldDisplay(tf)
	if ow, ok := c.in.World(tf); ok {
		other = ow.Name
		if d := c.worldDisplay(ow.Name); d != ow.Name {
			other += " (shown as " + d + ")"
		}
	}
	return typed + " becomes the TinyFugue name " + tf + ", which clashes with the world " + other + "."
}

// worldLine is a world as /saveworld writes it (gtfparser's format, TinyFugue's).
func worldLine(w tfe.WorldInfo) string {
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
		return addworldName("", t[len("/addworld "):])
	}
	return ""
}

// setOpt sets a world option, or removes it when value is none.
func setOpt(opts map[string]string, name, value, none string) {
	if value == none {
		delete(opts, name)
		return
	}
	opts[name] = value
}

// worldNote reports whether a world file line belongs to the world defined after it: the engine's
// ";;; -i<id>" and ";;; -x{options}" lines.
func worldNote(l string) bool {
	t := strings.TrimSpace(l)
	return strings.HasPrefix(t, ";;; -i") || strings.HasPrefix(t, ";;; -x")
}

// worldBlock is w as /saveworld writes it: its note lines, then its definition.
func (c *Client) worldBlock(w tfe.WorldInfo) []string {
	defs := c.in.WorldDefinitions()
	for i, l := range defs {
		if strings.EqualFold(lineWorld(l), w.Name) {
			start := i
			for start > 0 && worldNote(defs[start-1]) {
				start--
			}
			return defs[start : i+1]
		}
	}
	return []string{worldLine(w)} // a world /saveworld leaves out (temporary)
}

// saveWorldLine writes w into the world file: the lines defining it (or old, when renamed) are
// replaced, else w is appended; every other line stays. It returns the file's path.
func (c *Client) saveWorldLine(w tfe.WorldInfo, old *tfe.WorldInfo) (string, error) {
	path := worldFilePath(c)
	if c.in.Restriction() >= tfe.RestrictFile {
		return path, fmt.Errorf("file writes are restricted")
	}
	target := path
	if p, err := filepath.EvalSymlinks(path); err == nil {
		target = p // write through a link, not over it
	}
	b, err := os.ReadFile(target)
	if err != nil && !os.IsNotExist(err) {
		return path, err
	}
	if cur, ok := c.in.World(w.Name); ok {
		w = cur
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
				for len(out) > 0 && worldNote(out[len(out)-1]) {
					out = out[:len(out)-1]
				}
				if !done {
					out = append(out, c.worldBlock(w)...)
					done = true
				}
				continue
			}
			out = append(out, l)
		}
	}
	if !done {
		out = append(out, c.worldBlock(w)...)
	}
	return path, writeFileAtomic(target, []byte(strings.Join(out, "\n")+"\n"))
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
func (c *Client) managerWorlds() []tfe.WorldInfo {
	return c.worldList(registry.WorldsForManager)
}

func sortWorlds(ws []tfe.WorldInfo) {
	for i := 1; i < len(ws); i++ {
		for j := i; j > 0 && strings.ToLower(ws[j].Name) < strings.ToLower(ws[j-1].Name); j-- {
			ws[j], ws[j-1] = ws[j-1], ws[j]
		}
	}
}

// worldRow is a world in the manager's list: name, type, address, character, and whether it is
// connected.
func (c *Client) worldRow(w tfe.WorldInfo, width int) string {
	addr := w.Host
	if w.Port != "" {
		addr += " " + w.Port
	}
	if w.SSL {
		addr += " tls"
	}
	mark := "  "
	if c.in.Exec("/test is_open(\"" + strings.ReplaceAll(w.Name, `"`, `\"`) + "\")").Bool() {
		mark = "● "
	}
	return trunc(worldRowFmt(mark, c.worldDisplay(w.Name), w.Type, addr, w.Character), width)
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
	sel := func() (tfe.WorldInfo, bool) {
		ws := c.managerWorlds()
		if list.sel < len(ws) {
			return ws[list.sel], true
		}
		return tfe.WorldInfo{}, false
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

// worldDialogs are the windows wpmu_dialog opens, by name (%wpmu_dialogs; the Client has the same
// names for its World manager).
var worldDialogs = []string{"worlds", "worlds-add"}

// installWorldDialogs installs wpmu_dialog() and /wpmu_dialog, which open a dialog by name, and
// wpmu_typed(), whether the macro asking was run by a line the user typed (gtfparser's Typed).
func (c *Client) installWorldDialogs() {
	c.in.RegisterCommand("wpmu_dialog", func(_ *tfe.Interp, args string) tfe.Value {
		name, rest, _ := strings.Cut(strings.TrimSpace(args), " ")
		return c.openNamedDialog(name, strings.TrimSpace(rest))
	})
	c.in.RegisterFunction("wpmu_dialog", func(_ *tfe.Interp, a []tfe.Value) (tfe.Value, error) {
		name, rest := "", ""
		if len(a) > 0 {
			name = a[0].String()
		}
		if len(a) > 1 {
			rest = a[1].String()
		}
		return c.openNamedDialog(name, rest), nil
	})
	c.in.RegisterFunction("wpmu_typed", func(in *tfe.Interp, _ []tfe.Value) (tfe.Value, error) {
		if in.Typed() {
			return tfe.Int(1), nil
		}
		return tfe.Int(0), nil
	})
	c.in.SetVar("wpmu_dialogs", strings.Join(worldDialogs, " "))
}

// openNamedDialog opens the dialog name: 1 when it opened, 0 when it could not (no visual screen,
// a window too small, a name wpmu does not know), with a note saying why. The new-world form says
// nothing without a visual screen: /addworld then does what TF's does, as it always did.
func (c *Client) openNamedDialog(name, _ string) tfe.Value {
	if c.readerOn() && (name == "worlds" || name == "worlds-add") {
		return c.readerWorldsDialog(name)
	}
	if c.readerOn() && name != "" {
		c.readerAlt("dialog") // any other window a script asks for: say what to type instead
		return tfe.Int(0)
	}
	switch name {
	case "worlds-add":
		if c.ui == nil || !c.ui.Visual || c.cfg.Headless {
			return tfe.Int(0)
		}
		if c.openWorldForm(nil) {
			return tfe.Int(1)
		}
		c.termNote("% /addworld: the window is too small for the form; give the world on the command line.")
	case "worlds":
		if !c.worldsDialogOK("/listworlds -g") {
			return tfe.Int(0)
		}
		if c.openWorldManager() {
			return tfe.Int(1)
		}
		c.termNote("% /listworlds -g: the window is too small for the world manager.")
	case "":
		c.termNote("% Usage: /wpmu_dialog <name> [args]  (names: " + strings.Join(worldDialogs, " ") + ")")
	default:
		c.termNote("% /wpmu_dialog: no window named " + name + " (names: " + strings.Join(worldDialogs, " ") + ")")
	}
	return tfe.Int(0)
}
