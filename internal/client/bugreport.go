// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"archive/zip"
	"bytes"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/itsnotyoutoday/gtfparser"
	"github.com/itsnotyoutoday/waypointmu/devtools"
	"github.com/itsnotyoutoday/waypointmu/diaglog"
)

// /bugreport (waypointmu docs/design/20-bug-reports.md): the facts a bug report needs, gathered into
// a zip the user attaches to a GitHub issue form whose address wpmu prints. Nothing is sent by wpmu,
// and nothing is written until the user has seen the list and typed /bugreport save.

// bugRepo is where wpmu's issues are filed; the form is .github/ISSUE_TEMPLATE/bug-report.yml there.
const bugRepo = "itsnotyoutoday/wpmu"

// bugIssueURLMax keeps the issue address short enough to survive copying out of a terminal.
const bugIssueURLMax = 1800

// bugErrorsMax is how many recent errors and warnings go in.
const bugErrorsMax = 50

// bugNoScreenshot says why there is no screenshot, wherever the report lists its parts.
const bugNoScreenshot = "Screenshot: not available in wpmu (a terminal program cannot capture its terminal's window). " +
	"Use your terminal's or system's screenshot and add it to the issue, or copy the screen as text."

// The private route for a report that should not be public, as squatClient offered it.
const (
	contactName = "Nveid"
	contactHost = "startrekkin.net"
	contactPort = 1701
)

// privateDelivery is the sentence that offers it, printed next to the warning that issues are public.
func privateDelivery() string {
	return fmt.Sprintf("If you don't want to attach the file to a public issue, submit the issue without it and say so, "+
		"or contact %s at %s port %d to arrange another private way to deliver it.", contactName, contactHost, contactPort)
}

// bugDiagLogName is the diagnostics log's file in the zip.
const bugDiagLogName = "diaglog.txt"

type bugFile struct {
	name string
	data []byte
}

type bugReport struct {
	summary   string
	files     []bugFile
	errors    int
	capture   bool   // the DevTools network capture is included
	captureNo string // why it is not, when it is not
	diagLog   bool   // the diagnostics log is included
	diagLogNo string // why it is not, when it is not
}

// gatherBugReport collects the report on the loop. withExtras is false for /bugreport save -n:
// the optional parts (the diagnostics log and the DevTools capture) stay out.
func (c *Client) gatherBugReport(summary string, withExtras bool) *bugReport {
	withCapture := withExtras
	r := &bugReport{summary: strings.TrimSpace(summary)}
	var rep strings.Builder
	fmt.Fprintf(&rep, "Summary: %s\n\n", orDash(r.summary))
	rep.WriteString("What happened, the steps to reproduce it and what you expected go in the issue form.\n\n")
	rep.WriteString(bugNoScreenshot + "\n")
	r.files = append(r.files, bugFile{"report.txt", []byte(rep.String())})
	r.files = append(r.files, bugFile{"system.txt", []byte(c.bugSystemText())})

	h := c.devtoolsHub()
	var errs strings.Builder
	var logs []devtools.LogEntry
	for _, l := range h.Snapshot("").Logs {
		if l.Level == devtools.LevelError || l.Level == devtools.LevelWarn {
			logs = append(logs, l)
		}
	}
	if len(logs) > bugErrorsMax {
		logs = logs[len(logs)-bugErrorsMax:]
	}
	for _, l := range logs {
		t := time.UnixMilli(l.T).Format("15:04:05")
		where := l.Source
		if l.Owner != "" {
			where += " " + l.Owner
		}
		fmt.Fprintf(&errs, "%s %s [%s] %s\n", t, l.Level, strings.TrimSpace(where), bugRedact(l.Text))
		for _, f := range l.Stack {
			fmt.Fprintf(&errs, "    %s\n", bugRedact(stackText(f)))
		}
	}
	r.errors = len(logs)
	if len(logs) == 0 {
		errs.WriteString("No errors or warnings recorded since wpmu started.\n")
	}
	r.files = append(r.files, bugFile{"errors.txt", []byte(errs.String())})

	switch dl := c.diag(); {
	case !withExtras:
		r.diagLogNo = "left out (-n)"
	case dl == nil:
		r.diagLogNo = "this wpmu has no diagnostics log"
	case dl.Level() == diaglog.Off:
		r.diagLogNo = "off (/set diaglog=normal)"
	default:
		if txt := dl.ReportText(); txt == "" {
			r.diagLogNo = fmt.Sprintf("nothing written in the last %d hours", diaglog.ReportHours)
		} else {
			r.files = append(r.files, bugFile{bugDiagLogName, []byte(txt)})
			r.diagLog = true
		}
	}

	switch {
	case !withCapture:
		r.captureNo = "left out (-n)"
	case !h.Recording():
		r.captureNo = "not recording (/devtools record on, then reproduce the problem)"
	case len(h.Frames("")) == 0:
		r.captureNo = "recording, nothing captured yet"
	default:
		var b bytes.Buffer
		if err := h.Export(&b, ""); err != nil {
			r.captureNo = "could not be exported: " + err.Error()
		} else {
			r.files = append(r.files, bugFile{"devtools-capture" + devtools.CaptureExt, b.Bytes()})
			r.capture = true
		}
	}
	return r
}

// bugSystemText is the version, the platform and the terminal: nothing about worlds or games.
func (c *Client) bugSystemText() string {
	var b strings.Builder
	fmt.Fprintf(&b, "version: %s\n", VersionLine())
	if ev := EngineVersion(); ev != "" {
		fmt.Fprintf(&b, "engine: gtfparser %s\n", ev)
	}
	fmt.Fprintf(&b, "go: %s\nos/arch: %s/%s\ncpus: %d\n", runtime.Version(), runtime.GOOS, runtime.GOARCH, runtime.NumCPU())
	fmt.Fprintf(&b, "screen: %dx%d visual=%v\n", c.ui.W, c.ui.H, c.ui.Visual)
	b.WriteString(c.bugTerminalText())
	return b.String()
}

// bugTerminalText is what termdetect found (termdetect.go).
func (c *Client) bugTerminalText() string {
	t := &c.term
	if !t.on {
		return "terminal: none detected (headless, or not a terminal)\n"
	}
	var b strings.Builder
	e := t.env
	fmt.Fprintf(&b, "terminal: TERM=%q COLORTERM=%q TERM_PROGRAM=%q %s\n", e.Term, e.ColorTerm, e.TermProgram, e.TermProgramVer)
	fmt.Fprintf(&b, "terminal: multiplexer=%s ssh=%v utf8=%v no_color=%v\n", t.caps.Mux, e.SSH, e.UTF8, e.NoColor)
	if t.caps.Term.Name != "" {
		fmt.Fprintf(&b, "terminal: identified as %s %s (via %s)\n", t.caps.Term.Name, t.caps.Term.Version, t.caps.Term.Via)
	}
	fmt.Fprintf(&b, "terminal: colours=%d (from %s) theme=%s images=%s mouse=%s links=%s\n",
		t.caps.Depth, orDash(t.caps.Color.Source), orDash(t.caps.Color.Theme), orDash(t.caps.Images), orDash(t.caps.Mouse), orDash(t.caps.Links))
	switch {
	case t.res == nil:
		b.WriteString("terminal: probe: no answer yet (or term_probe=off)\n")
	default:
		fmt.Fprintf(&b, "terminal: probe: truecolor=%v sixel=%v kitty=%v kitty_keyboard=%v partial=%v %dms\n",
			t.res.Truecolor, t.res.Sixel, t.res.Kitty, t.res.KittyKeyboard, t.res.Partial, t.res.MS)
	}
	return b.String()
}

// The redactor for free text (script errors may quote what a script was given).
var (
	bugSecretKV  = regexp.MustCompile(`(?i)(\b[\w.-]*(?:pass(?:word|wd)?|pwd|secret|token|api[_-]?key|credential|cookie)[\w.-]*\b["']?\s*[:=]\s*)("[^"]*"|'[^']*'|[^\s,;&}\]]+)`)
	bugURLCreds  = regexp.MustCompile(`(?i)\b([a-z][a-z0-9+.-]*://)[^\s/@]+@`)
	bugConnect   = regexp.MustCompile(`(?i)\b((?:connect|conn|co|ch|char|login)\s+\S+\s+)\S+`)
	bugLongToken = regexp.MustCompile(`\b[0-9a-fA-F]{24,}\b|[A-Za-z0-9_-]{32,}={0,2}`)
)

func bugRedact(s string) string {
	s = bugURLCreds.ReplaceAllString(s, "${1}[redacted]@")
	s = bugSecretKV.ReplaceAllString(s, "${1}[redacted]")
	s = bugConnect.ReplaceAllString(s, "${1}[redacted]")
	return bugLongToken.ReplaceAllStringFunc(s, func(m string) string {
		if strings.ContainsAny(m, "0123456789") {
			return "[redacted]"
		}
		return m
	})
}

// issueURL is the prefilled form: short fields only; the files go in the zip.
func (r *bugReport) issueURL() string {
	sys := ""
	for _, f := range r.files {
		if f.name == "system.txt" {
			sys = string(f.data)
		}
	}
	field := func(prefix string) string {
		var out []string
		for _, l := range strings.Split(sys, "\n") {
			if strings.HasPrefix(l, prefix) {
				out = append(out, strings.TrimSpace(strings.TrimPrefix(l, prefix)))
			}
		}
		return strings.Join(out, "; ")
	}
	title := r.summary
	if title == "" {
		title = "problem report"
	}
	vals := []struct{ k, v string }{
		{"title", "[wpmu] " + title},
		{"version", field("version:")},
		{"os", field("os/arch:")},
		{"terminal", field("terminal:")},
	}
	build := func() string {
		var q []string
		for _, kv := range vals {
			if kv.v != "" {
				q = append(q, url.QueryEscape(kv.k)+"="+url.QueryEscape(kv.v))
			}
		}
		return "https://github.com/" + bugRepo + "/issues/new?template=bug-report.yml&" + strings.Join(q, "&")
	}
	u := build()
	for _, i := range []int{3, 0} { // the terminal lines shrink first, then the title; version and OS stay
		for len(u) > bugIssueURLMax && len(vals[i].v) > 8 {
			v := vals[i].v
			vals[i].v = v[:max(8, len(v)-max(8, (len(u)-bugIssueURLMax)/2))]
			u = build()
		}
	}
	return u
}

// zip writes the report's files into one zip.
func (r *bugReport) zip(path string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(f)
	for _, bf := range r.files {
		w, err := zw.Create(bf.name)
		if err == nil {
			_, err = w.Write(bf.data)
		}
		if err != nil {
			zw.Close()
			f.Close()
			os.Remove(path)
			return err
		}
	}
	if err := zw.Close(); err != nil {
		f.Close()
		os.Remove(path)
		return err
	}
	return f.Close()
}

// bugReportDir is the Downloads folder when there is one, else the data folder's bugreports.
func (c *Client) bugReportDir() (string, error) {
	if d := filepath.Join(c.cfg.HomeDir, "Downloads"); c.cfg.HomeDir != "" {
		if st, err := os.Stat(d); err == nil && st.IsDir() {
			return d, nil
		}
	}
	d := filepath.Join(dataDirFor(c.cfg.HomeDir), "bugreports")
	return d, os.MkdirAll(d, 0o700)
}

// bugZipName is wpmu-bugreport-<version>-<yyyymmdd-hhmm>.zip, with -2, -3... when taken.
func bugZipName(dir string, now time.Time) string {
	base := "wpmu-bugreport-" + strings.ReplaceAll(Version, "/", "-") + "-" + now.Format("20060102-1504")
	p := filepath.Join(dir, base+".zip")
	for i := 2; i < 1000; i++ {
		if _, err := os.Stat(p); err != nil {
			break
		}
		p = filepath.Join(dir, fmt.Sprintf("%s-%d.zip", base, i))
	}
	return p
}

// /bugreport                 show what a report would hold (writes nothing)
// /bugreport save [-n] [summary]   write the zip and print the issue form's address
func (c *Client) cmdBugreport(_ *gtfparser.Interp, args string) gtfparser.Value {
	verb, rest, _ := strings.Cut(strings.TrimSpace(args), " ")
	rest = strings.TrimSpace(rest)
	switch strings.ToLower(verb) {
	case "", "show":
		r := c.gatherBugReport(rest, true)
		c.echoLine("% bugreport: a report would hold these files (nothing has been written):")
		c.bugListFiles(r)
		for _, f := range r.files {
			if f.name == "system.txt" {
				for _, l := range strings.Split(strings.TrimRight(string(f.data), "\n"), "\n") {
					c.echoLine("%   " + l)
				}
			}
		}
		c.echoLine("% Read errors.txt with /bugreport errors and " + bugDiagLogName + " with /bugreport log. Then /bugreport save [-n]")
		c.echoLine("% [one-line summary] writes the zip and prints the issue form's address (-n leaves out the diagnostics")
		c.echoLine("% log and the DevTools capture).")
		return gtfparser.Int(1)
	case "log":
		txt := ""
		if dl := c.diag(); dl != nil && dl.Level() != diaglog.Off {
			txt = dl.ReportText()
		}
		if txt == "" {
			c.echoLine("% bugreport: no diagnostics log would go in (/diaglog)")
			return gtfparser.Int(1)
		}
		for _, l := range strings.Split(strings.TrimRight(txt, "\n"), "\n") {
			c.echoLine("%   " + l)
		}
		return gtfparser.Int(1)
	case "errors":
		r := c.gatherBugReport("", false)
		for _, f := range r.files {
			if f.name == "errors.txt" {
				for _, l := range strings.Split(strings.TrimRight(string(f.data), "\n"), "\n") {
					c.echoLine("%   " + l)
				}
			}
		}
		return gtfparser.Int(1)
	case "save":
		withExtras := true
		if rest == "-n" || strings.HasPrefix(rest, "-n ") {
			withExtras = false
			rest = strings.TrimSpace(strings.TrimPrefix(rest, "-n"))
		}
		r := c.gatherBugReport(rest, withExtras)
		dir, err := c.bugReportDir()
		if err != nil {
			c.echoLine("% bugreport: " + err.Error())
			return gtfparser.Int(0)
		}
		path := bugZipName(dir, c.cfg.Now())
		if err := r.zip(path); err != nil {
			c.echoLine("% bugreport: " + err.Error())
			return gtfparser.Int(0)
		}
		c.echoLine("% bugreport: saved " + path + ":")
		c.bugListFiles(r)
		c.echoLine("% Open this address, describe the problem, and drag the zip into the form (look inside it first):")
		c.echoLine(r.issueURL())
		c.echoLine("% The issue is public: anyone can read it and its files. " + privateDelivery())
		return gtfparser.Int(1)
	}
	c.echoLine("% usage: /bugreport [show], /bugreport errors, /bugreport log, /bugreport save [-n] [one-line summary]")
	return gtfparser.Int(0)
}

func (c *Client) bugListFiles(r *bugReport) {
	for _, f := range r.files {
		note := ""
		switch f.name {
		case "errors.txt":
			note = fmt.Sprintf(" (%d recent errors and warnings)", r.errors)
		case "devtools-capture" + devtools.CaptureExt:
			note = " (the DevTools capture, passwords and echo-off input removed)"
		case bugDiagLogName:
			note = fmt.Sprintf(" (the diagnostics log, last %d hours, passwords removed)", diaglog.ReportHours)
		}
		c.echoLine(fmt.Sprintf("%%   %-24s %7d bytes%s", f.name, len(f.data), note))
	}
	if !r.diagLog {
		c.echoLine("%   Diagnostics log: " + r.diagLogNo)
	}
	if !r.capture {
		c.echoLine("%   DevTools capture: " + r.captureNo)
	}
	c.echoLine("%   " + bugNoScreenshot)
}
