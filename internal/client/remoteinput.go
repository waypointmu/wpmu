// SPDX-License-Identifier: GPL-3.0-or-later

package client

// remoteinput.go: what the remote-control server may type, click and run. Its input never passes
// for the player's (kbline.go: it goes to onKeys, not keyboardKeys, so no gated command acts and no
// consent is given), it cannot answer a question, and only the commands listed here are run:
// looking, arranging and moving between worlds. No shell, script code, files, settings of what
// games and packages may do, or anything that deletes or quits.

import (
	"errors"
	"fmt"
	"net"
	"slices"
	"strings"
	"unicode"
)

// rcInjected runs f, which feeds the client the server's input: questions waiting for the player
// cannot see it, and the keyboard's line is not the player's.
func (c *Client) rcInjected(f func()) {
	asks, kb, was := c.asks, c.kbLine, c.rc.injecting
	c.asks, c.kbLine, c.rc.injecting = nil, "", true
	defer func() {
		c.rc.injecting = was
		c.asks = append(asks, c.asks...)
		c.kbLine = kb
	}()
	f()
}

// rcBlocks says whether an answer being given comes from the server's input, which never counts
// (askbar.go's buttons).
func (c *Client) rcBlocks() bool {
	if c.rc.injecting {
		c.rc.blocked = true
	}
	return c.rc.injecting
}

// ---- commands ----

// rcSettings are the /set variables that only change how the screen looks or behaves.
var rcSettings = []string{"mouse", "isize", "status_height", "gmcpplus_view", "gmcpplus_look", "gmcpplus_bell", "more", "wrap",
	"visual", "focus_mode", "color_depth", "virtscreen"}

var rcDokeys = []string{"page", "pageback", "hpage", "hpageback", "line", "lineback", "flush", "selflush",
	"pause", "redraw", "refresh", "clear"}

// rcCommands says, per command, which arguments may run.
var rcCommands = map[string]func(c *Client, args []string) bool{
	"help": rcAny, "version": rcAny, "listsockets": rcAny, "listworlds": rcAny, "recall": rcAny, "limit": rcAny,
	"unlimit": rcAny, "relimit": rcAny, "beep": rcAny, "ps": rcAny, "hints": rcAny, "inputsize": rcAny,
	"commands": rcAny, "gametype": rcAny, "dc": rcAny, "fg": rcAny, "emoji": rcAny,
	"connect": (*Client).rcConnects, "world": (*Client).rcConnects,
	"dokey":   func(_ *Client, a []string) bool { return len(a) == 1 && slices.Contains(rcDokeys, a[0]) },
	"package": rcPackageArgs, "pkg": rcPackageArgs,
	"devtools": func(_ *Client, a []string) bool {
		if len(a) > 0 && a[0] == "-f" {
			a = a[1:]
		}
		return len(a) == 0 || len(a) == 1 && slices.Contains([]string{"console", "net", "network", "events",
			"elements", "sources", "storage", "perf", "performance", "close", "off"}, a[0])
	},
	"winnav": func(_ *Client, a []string) bool {
		return len(a) < 2 || !strings.EqualFold(a[0], "layout") || slices.Contains([]string{"save", "load", "list"}, strings.ToLower(a[1]))
	},
	"widget":  rcWidgetArgs,
	"widgets": rcWidgetArgs,
	"set": func(_ *Client, a []string) bool {
		if len(a) == 0 {
			return false
		}
		name, _, _ := strings.Cut(a[0], "=")
		return slices.Contains(rcSettings, name)
	},
}

func rcAny(*Client, []string) bool { return true }

func rcWidgetArgs(_ *Client, a []string) bool {
	return len(a) == 0 || !strings.EqualFold(a[0], "reset")
}

func rcPackageArgs(_ *Client, a []string) bool {
	return len(a) == 0 || a[0] == "list" || a[0] == "info"
}

// rcConnects: a saved or open world, or an address on this computer.
func (c *Client) rcConnects(a []string) bool {
	for len(a) > 0 && strings.HasPrefix(a[0], "-") {
		if strings.Trim(a[0][1:], "lqnfbx") != "" {
			return false // -r and -L go through relays
		}
		a = a[1:]
	}
	switch len(a) {
	case 0:
		return true
	case 1:
		_, saved := c.in.World(a[0])
		return saved || c.sessions[a[0]] != nil
	case 2:
		ip := net.ParseIP(a[0])
		return strings.EqualFold(a[0], "localhost") || ip != nil && ip.IsLoopback()
	}
	return false
}

// rcLineRefusal is why the server may not submit line from the input; nil when it may.
func (c *Client) rcLineRefusal(line string) error {
	if line == "" {
		return nil
	}
	if v := c.in.Var("sub"); v != "" && v != "off" && v != "0" {
		return errors.New("%sub is on, so a submitted line could run code: only send_line and run_command work")
	}
	if strings.HasPrefix(line, "^") {
		return errors.New("history substitution is not for remote control")
	}
	if strings.HasPrefix(line, "/") {
		return c.rcCommandRefusal(line)
	}
	return nil // it goes to the game
}

func (c *Client) rcCommandRefusal(line string) error {
	if !strings.HasPrefix(line, "/") {
		return errors.New("give a command starting with /")
	}
	if strings.ContainsAny(line, "$%\\`;|!<>") || strings.ContainsFunc(line, unicode.IsControl) {
		return errors.New("a command may not contain $ % \\ ` ; | ! < > or control characters")
	}
	f := strings.Fields(line[1:])
	if len(f) == 0 {
		return errors.New("give a command")
	}
	ok := rcCommands[f[0]]
	if ok == nil || !ok(c, f[1:]) {
		return fmt.Errorf("/%s is refused for remote control with those arguments: the player types it", f[0])
	}
	return nil
}

// ---- keys ----

var rcKeyNames = map[string]string{
	"enter": "\r", "tab": "\t", "shift-tab": "\x1b[Z", "esc": "\x1b", "space": " ", "backspace": "\x7f",
	"delete": "\x1b[3~", "insert": "\x1b[2~", "up": "\x1b[A", "down": "\x1b[B", "right": "\x1b[C", "left": "\x1b[D",
	"home": "\x1b[H", "end": "\x1b[F", "pageup": "\x1b[5~", "pagedown": "\x1b[6~",
	"alt-up": "\x1b[1;3A", "alt-down": "\x1b[1;3B", "alt-right": "\x1b[1;3C", "alt-left": "\x1b[1;3D",
	"f1": "\x1bOP", "f2": "\x1bOQ", "f3": "\x1bOR", "f4": "\x1bOS", "f5": "\x1b[15~", "f6": "\x1b[17~",
	"f7": "\x1b[18~", "f8": "\x1b[19~", "f9": "\x1b[20~", "f10": "\x1b[21~", "f11": "\x1b[23~", "f12": "\x1b[24~",
}

// rcKey is the terminal bytes of a key's name: one of rcKeyNames, ctrl-x, alt-x or one character.
func rcKey(name string) (string, error) {
	n := strings.ToLower(name)
	if k, ok := rcKeyNames[n]; ok {
		return k, nil
	}
	if x, ok := strings.CutPrefix(n, "ctrl-"); ok && len(x) == 1 && x[0] >= 'a' && x[0] <= 'z' {
		return string(rune(x[0] - 'a' + 1)), nil
	}
	if x, ok := strings.CutPrefix(name, name[:min(4, len(name))]); ok && strings.HasPrefix(n, "alt-") && len([]rune(x)) == 1 {
		return "\x1b" + x, nil
	}
	if r := []rune(name); len(r) == 1 && unicode.IsPrint(r[0]) {
		return name, nil
	}
	return "", fmt.Errorf("unknown key %q (enter, tab, shift-tab, esc, backspace, delete, up, down, left, right, home, end, pageup, pagedown, f1-f12, ctrl-<letter>, alt-<char>, alt-up/down/left/right, or one character)", name)
}

// rcNavKeys move about without choosing anything.
var rcNavKeys = []string{"\t", "\x1b[Z", "\x1b", "\x1b[A", "\x1b[B", "\x1b[C", "\x1b[D", "\x1b[5~", "\x1b[6~"}

// rcEditKeys only change the input line.
var rcEditKeys = []string{"\x7f", "\b", "\x1b[3~", "\x15", "\x17", "\x0b", "\x01", "\x05", "\x1b[C", "\x1b[D", "\x1b[H", "\x1b[F"}

// rcRefusedInBinding are what a key's binding may not run for the server.
var rcRefusedInBinding = []string{"/quit", "/sh", "/sys", "/suspend", "/restart", "/reboot", "/load", "/unworld", "/purge",
	"/undef", "/save", "/log", "/package", "/remote", "/quote", "/lua", "/js", "/eval", "/update"}

// rcKeyRefusal is why the server may not press k (typed text: text true) now.
func (c *Client) rcKeyRefusal(k string, text bool) error {
	switch k {
	case "\x03", "\x1a", "\x1c":
		return errors.New("that key interrupts or suspends wpmu")
	}
	if (c.dlg != nil || c.pmenu != nil) && (text || !slices.Contains(rcNavKeys, k)) {
		return errors.New("a dialog or the panel menu is open: only tab, shift-tab, arrows, page keys and esc work in it (the player chooses; the pane tool arranges panes)")
	}
	if c.focused() == "devtools" && (text || k != "\x0f" && !slices.Contains(rcNavKeys, k)) {
		return errors.New("DevTools has the focus and its console runs code: only navigation keys, esc and ctrl-o (or the pane tool)")
	}
	if text {
		return nil
	}
	seq := c.in.PendingKeys() + k
	if c.ctlX {
		seq = "\x18" + seq
	}
	for _, b := range c.in.Bindings() {
		if b.Seq != seq {
			continue
		}
		for _, w := range rcRefusedInBinding {
			if strings.Contains(b.Macro.Body, w) {
				return fmt.Errorf("that key is bound to %s, which is refused for remote control", w)
			}
		}
	}
	if !slices.Contains(rcEditKeys, k) {
		if err := c.rcLineRefusal(c.in.Input().Text()); err != nil {
			return fmt.Errorf("the input line may not be submitted, so only editing keys work: %w", err)
		}
	}
	return nil
}

// rcType types text and then presses keys, on the client's goroutine.
func (c *Client) rcType(text string, keys []string) error {
	if strings.ContainsFunc(text, unicode.IsControl) {
		return errors.New("text holds control characters: name them in keys")
	}
	var seq []string
	for _, name := range keys {
		k, err := rcKey(name)
		if err != nil {
			return err
		}
		seq = append(seq, k)
	}
	return c.rcFeed(func() error {
		press := func(k string, typed bool) error {
			if err := c.rcKeyRefusal(k, typed); err != nil {
				return err
			}
			if k == "\r" {
				c.guard.tainted = true // what is submitted is not the player's (a pasted package path)
			}
			c.rcInjected(func() { c.onKeys(k) })
			return nil
		}
		if text != "" {
			if err := press(text, true); err != nil {
				return err
			}
		}
		for _, k := range seq {
			if err := press(k, len(k) == 1 && k[0] >= 0x20 && k[0] != 0x7f || len([]rune(k)) == 1 && k[0] >= 0x80); err != nil {
				return err
			}
		}
		return nil
	})
}

// rcFeed runs f, which gives the client input, and leaves nothing behind that the player's next
// Enter would run: no held key sequence, and no refused command on the input line.
func (c *Client) rcFeed(f func() error) error {
	ib := c.in.Input()
	before, at := ib.Text(), ib.Cursor()
	err := f()
	if c.keyTimer != nil {
		c.keyTimer.Stop()
		c.keyTimer = nil
	}
	if c.in.PendingKeys() != "" {
		c.rcInjected(c.in.FlushKeys)
	}
	if line := ib.Text(); line != before && (strings.HasPrefix(line, "/") || strings.HasPrefix(line, "^")) {
		if refused := c.rcLineRefusal(line); refused != nil {
			ib.Set(before, at)
			if err == nil {
				err = fmt.Errorf("the input line was put back: %w", refused)
			}
		}
	}
	c.afterTask()
	return err
}

// rcClick is a mouse click or a wheel notch at a cell of the terminal.
func (c *Client) rcClick(x, y int, action string) error {
	if x < 0 || y < 0 || x >= c.ui.W || y >= c.ui.H {
		return fmt.Errorf("the terminal is %d by %d cells", c.ui.W, c.ui.H)
	}
	report := func(b int, end byte) string { return fmt.Sprintf("\x1b[<%d;%d;%d%c", b, x+1, y+1, end) }
	var s string
	switch action {
	case "", "click":
		if c.dlg != nil || c.pmenu != nil {
			return errors.New("a dialog or the panel menu is open: choosing in it is the player's (esc closes it)")
		}
		s = report(0, 'M') + report(0, 'm')
	case "wheel_up":
		s = report(64, 'M')
	case "wheel_down":
		s = report(65, 'M')
	default:
		return errors.New("action is click, wheel_up or wheel_down")
	}
	return c.rcFeed(func() error {
		c.rc.blocked = false
		c.rcInjected(func() { c.mouseEvents(s) })
		if c.rc.blocked {
			return errors.New("that answers a question: only the player can")
		}
		return nil
	})
}

// rcRun runs one allowed command and returns what it printed in the foreground screen.
func (c *Client) rcRun(command string) ([]string, error) {
	command = strings.TrimSpace(command)
	if err := c.rcCommandRefusal(command); err != nil {
		return nil, err
	}
	scr := c.fgScreen()
	n := scr.SB.Logical()
	c.rcInjected(func() { c.in.Exec(command) })
	c.afterTask()
	if now := c.fgScreen(); now != scr {
		scr, n = now, max(now.SB.Logical()-20, 0)
	}
	var out []string
	for i := min(n, scr.SB.Logical()); i < scr.SB.Logical() && len(out) < 200; i++ {
		out = append(out, scr.SB.Text(i))
	}
	return out, nil
}
