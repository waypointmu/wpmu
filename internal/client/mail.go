// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

// Mail. The script engine says which local mail files to watch (%MAIL or %TFMAILPATH) and how often
// (%maildelay); this client looks at them and reports those that hold unread mail. The engine raises
// the MAIL hook for each new one and counts them in %nmail. Only the file's size and times are read,
// never its text. Everything here runs on the engine goroutine.

import (
	"io/fs"
	"os"
	"reflect"
	"slices"
	"time"

	"github.com/waypointmu/waypointmu/tfe"
)

type mailWatch struct {
	files []string
	every time.Duration
	timer *time.Timer
	gen   int // a tick of an older watch does nothing
	seen  map[string]mailSeen
}

type mailSeen struct {
	size   int64
	unread bool
}

var _ tfe.MailHost = engineHost{}

// WatchMail is the engine's word on what to watch. No files, or no delay, stops watching.
func (h engineHost) WatchMail(files []string, every time.Duration) {
	m := &h.c.mail
	if every <= 0 {
		files = nil
	}
	if slices.Equal(m.files, files) && m.every == every {
		return // nmail() asks again: the watch goes on as it was
	}
	m.files, m.every = slices.Clone(files), every
	m.gen++
	if m.timer != nil {
		m.timer.Stop()
		m.timer = nil
	}
	// The first look comes at once, but after the command that set the variable.
	h.c.mailTick(m.gen, 0)
}

// mailTick looks at the files after d, and again every %maildelay.
func (c *Client) mailTick(gen int, d time.Duration) {
	c.mail.timer = time.AfterFunc(d, func() {
		c.Post(func(in *tfe.Interp) {
			if gen != c.mail.gen || c.closed.Load() {
				return
			}
			c.checkMail(in)
			if len(c.mail.files) > 0 {
				c.mailTick(gen, c.mail.every)
			}
			c.afterTask()
		})
	})
}

// checkMail reports the files that hold unread mail. A file is unread when it has something in it and
// was written after it was last read, or has grown since the last look; it stays so until it is read
// or emptied.
func (c *Client) checkMail(in *tfe.Interp) {
	seen := map[string]mailSeen{}
	var unread []string
	home := in.Var("HOME")
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	for _, name := range c.mail.files {
		info, err := os.Stat(expandHome(name, home))
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		before, known := c.mail.seen[name]
		s := mailSeen{size: info.Size()}
		switch read, ok := accessTime(info); {
		case s.size == 0:
		case known && s.size > before.size:
			s.unread = true
		case !ok:
			s.unread = before.unread && s.size == before.size
		default:
			s.unread = info.ModTime().After(read)
		}
		seen[name] = s
		if s.unread {
			unread = append(unread, name)
		}
	}
	c.mail.seen = seen
	in.ReportMail(unread)
}

// accessTime is when the file was last read, where the system keeps that: the field is Atim or
// Atimespec by platform, and Windows' is not used.
func accessTime(info fs.FileInfo) (time.Time, bool) {
	v := reflect.ValueOf(info.Sys())
	if v.Kind() == reflect.Pointer {
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return time.Time{}, false
	}
	for _, name := range []string{"Atim", "Atimespec"} {
		f := v.FieldByName(name)
		if !f.IsValid() || f.Kind() != reflect.Struct {
			continue
		}
		sec, nsec := f.FieldByName("Sec"), f.FieldByName("Nsec")
		if sec.CanInt() && nsec.CanInt() {
			return time.Unix(sec.Int(), nsec.Int()), true
		}
	}
	return time.Time{}, false
}
