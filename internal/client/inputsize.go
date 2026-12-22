// SPDX-License-Identifier: GPL-3.0-or-later

package client

// inputsize.go: the height of the input window, for writing long poses. It is TinyFugue's %isize,
// raised and lowered with Alt-Up and Alt-Down or /inputsize, and remembered for each world (the
// isize /worldset value). Editing and history are TinyFugue's own; the line wraps over the rows.
// Nothing a game or a package does changes it or covers it.

import (
	"strconv"
	"strings"

	"github.com/waypointmu/gtfparser"
)

const inputSetting = "isize"

type inputState struct {
	temp   map[string]int // worlds whose name cannot be saved (temporary ones)
	global int            // %isize as last seen
}

func (c *Client) worldInputSize(world string) (int, bool) {
	if v, ok := c.ws.book.Setting(world, inputSetting); ok {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n >= 1 {
			return n, true
		}
	}
	n, ok := c.isz.temp[world]
	return n, ok
}

// inputSize is the height for the foreground world: its own, else %isize.
func (c *Client) inputSize(global int) int {
	changed := c.isz.global != 0 && global != c.isz.global
	c.isz.global = global
	if c.fg() == nil {
		return global
	}
	n, ok := c.worldInputSize(c.fg().World.Name)
	if !ok {
		return global
	}
	if changed && global >= 1 { // /set isize, typed here, means this world too
		c.keepInputSize(c.fg().World.Name, global)
		return global
	}
	return n
}

func (c *Client) keepInputSize(world string, n int) {
	if strings.HasPrefix(world, "(") || c.ws.book.Set(world, inputSetting, strconv.Itoa(n)) != nil {
		if c.isz.temp == nil {
			c.isz.temp = map[string]int{}
		}
		c.isz.temp[world] = n
		return
	}
	c.saveWorldsets()
}

// setInputSize gives the input window n rows, keeping some of the screen for the text.
func (c *Client) setInputSize(n int) int {
	n = max(min(n, c.ui.H-6), 1)
	if c.fg() != nil {
		c.keepInputSize(c.fg().World.Name, n)
	} else {
		c.in.Exec("/set isize=" + strconv.Itoa(n))
	}
	c.scheduleRender()
	return n
}

func (c *Client) cmdInputsize(_ *gtfparser.Interp, args string) gtfparser.Value {
	arg := strings.TrimSpace(args)
	now := c.ui.ISize
	where := ""
	if c.fg() != nil {
		where = " in " + c.fg().World.Name
	}
	switch {
	case arg == "":
		c.out("% The input window is " + strconv.Itoa(now) + " lines" + where + ". Alt-Up and Alt-Down change it; /inputsize N, +N, -N or default.")
		return gtfparser.Int(int64(now))
	case arg == "default":
		if c.fg() != nil {
			delete(c.isz.temp, c.fg().World.Name)
			if c.ws.book.Unset(c.fg().World.Name, inputSetting) {
				c.saveWorldsets()
			}
		}
		c.scheduleRender()
		return gtfparser.Int(1)
	}
	n, err := strconv.Atoi(arg)
	if err != nil {
		c.out("% /inputsize: N, +N, -N or default")
		return gtfparser.Int(0)
	}
	if arg[0] == '+' || arg[0] == '-' {
		n += now
	}
	return gtfparser.Int(int64(c.setInputSize(n)))
}

var inputGrowKeys = map[string]int{
	"\x1b[1;3A": 1, "\x1b\x1b[A": 1, "\x1b\x1bOA": 1, "\x1b[1;9A": 1,
	"\x1b[1;3B": -1, "\x1b\x1b[B": -1, "\x1b\x1bOB": -1, "\x1b[1;9B": -1,
}

// inputSizeKeys raises or lowers the input window.
func (c *Client) inputSizeKeys(s string) bool {
	d, ok := inputGrowKeys[s]
	if ok {
		c.setInputSize(c.ui.ISize + d)
	}
	return ok
}
