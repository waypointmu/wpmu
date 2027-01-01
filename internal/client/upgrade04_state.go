// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

// upgrade04_state.go reads the interpreter state a wpmu 0.4.x hands over in /restart (the old
// engine's format, which this one cannot load) and tells what in it is the player's own.
//
// The state records no origin, so "the player's own" is what differs from a stock 0.4.x:
// upgrade04_stock.txt holds a fingerprint of every macro and variable value that the released
// 0.4 programs have with their libraries loaded and nothing of the player's.

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// oldStateMagic starts the state of the 0.4 engine.
var oldStateMagic = []byte(`{"magic":"gtfparser-state"`)

// oldString is a string of the old state: JSON text, or {"b64":...} when it is not UTF-8.
type oldString string

func (s *oldString) UnmarshalJSON(b []byte) error {
	if b = bytes.TrimSpace(b); len(b) > 0 && b[0] == '{' {
		var o struct {
			B string `json:"b64"`
		}
		if err := json.Unmarshal(b, &o); err != nil {
			return err
		}
		d, err := base64.StdEncoding.DecodeString(o.B)
		*s = oldString(d)
		return err
	}
	var t string
	err := json.Unmarshal(b, &t)
	*s = oldString(t)
	return err
}

type oldValue struct {
	K string    `json:"k"`
	I int64     `json:"i"`
	F string    `json:"f"`
	S oldString `json:"s"`
	D string    `json:"d"`
	T uint8     `json:"t"`
}

// String is the value as a script would print it.
func (v oldValue) String() string {
	switch v.K {
	case "i":
		return strconv.FormatInt(v.I, 10)
	case "r":
		u, _ := strconv.ParseUint(v.F, 16, 64)
		return strconv.FormatFloat(math.Float64frombits(u), 'g', -1, 64)
	case "d": // microseconds
		m, ok := new(big.Int).SetString(v.D, 10)
		if !ok {
			return "0"
		}
		sign := ""
		if m.Sign() < 0 {
			sign, m = "-", m.Abs(m)
		}
		q, r := new(big.Int).QuoRem(m, big.NewInt(1000000), new(big.Int))
		frac := strings.TrimRight(fmt.Sprintf("%06d", r.Int64()), "0")
		if frac == "" {
			frac = "0"
		}
		return sign + q.String() + "." + frac
	}
	return string(v.S)
}

type oldPattern struct {
	S     oldString `json:"s"`
	Style oldString `json:"style"`
}

type oldMacro struct {
	ID        int         `json:"id"`
	Name      oldString   `json:"name"`
	Body      oldString   `json:"body"`
	Cond      oldString   `json:"cond"`
	Bind      oldString   `json:"bind"`
	Keyname   oldString   `json:"keyname"`
	Trig      *oldPattern `json:"trig"`
	HArgs     *oldPattern `json:"hargs"`
	WType     *oldPattern `json:"wtype"`
	Hooks     []string    `json:"hooks"`
	IsHook    bool        `json:"isHook"`
	World     oldString   `json:"world"`
	Priority  int         `json:"pri"`
	Prob      int         `json:"prob"`
	Shots     int         `json:"shots"`
	Fall      bool        `json:"fall"`
	Quiet     bool        `json:"quiet"`
	Invisible bool        `json:"invisible"`
	Attr      uint32      `json:"attr"`
	MatchAttr uint32      `json:"matchAttr"`
	CheckAttr bool        `json:"checkAttr"`
	Sub       []struct {
		N int    `json:"n"`
		A uint32 `json:"a"`
	} `json:"sub"`
	Native bool `json:"native"`

	origin string // the package that defined it ("": the player or a library)
}

type oldLine struct {
	T    oldString `json:"t"`
	Time string    `json:"time"`
	A    oldString `json:"a"`
}

type oldHistory struct {
	Lines []oldLine `json:"lines"`
	Log   oldString `json:"log"`
}

type oldWorld struct {
	Name      oldString            `json:"name"`
	Type      oldString            `json:"type"`
	Host      oldString            `json:"host"`
	Port      oldString            `json:"port"`
	Character oldString            `json:"char"`
	Password  oldString            `json:"pass"`
	MFile     oldString            `json:"mfile"`
	SrcHost   oldString            `json:"src"`
	Charset   oldString            `json:"charset"`
	NoProxy   bool                 `json:"noproxy"`
	SSL       bool                 `json:"ssl"`
	Echo      bool                 `json:"echo"`
	Temp      bool                 `json:"temp"`
	ID        string               `json:"id"`
	Link      oldString            `json:"link"`
	Opts      map[string]oldString `json:"opts"`
	Hist      *oldHistory          `json:"hist"`
}

type oldProc struct {
	PID      int       `json:"pid"`
	Kind     string    `json:"kind"`
	Delay    int64     `json:"delay"` // ns
	Count    int       `json:"count"`
	Cmd      oldString `json:"cmd"`
	World    oldString `json:"world"`
	OnPrompt bool      `json:"onPrompt"`

	origin string
}

// oldState is the part of the 0.4 engine's state that an upgrade uses.
type oldState struct {
	Vars []struct {
		N oldString `json:"n"`
		V oldValue  `json:"v"`
	}
	Macros      []oldMacro
	Worlds      []oldWorld
	Input       *oldHistory
	Local       *oldHistory
	Global      *oldHistory
	Procs       []oldProc
	Restriction int
	Loaded      []string // the script files it had loaded
}

func parseOldState(b []byte) (*oldState, error) {
	var env struct {
		Magic    string `json:"magic"`
		Format   int    `json:"format"`
		Sections map[string]struct {
			V    int             `json:"v"`
			Data json.RawMessage `json:"data"`
		} `json:"sections"`
	}
	if err := json.Unmarshal(b, &env); err != nil {
		return nil, err
	}
	if env.Magic != "gtfparser-state" || env.Format != 1 {
		return nil, fmt.Errorf("unknown state format %d", env.Format)
	}
	st := &oldState{}
	section := func(name string, required bool, v any) error {
		s, ok := env.Sections[name]
		switch {
		case !ok && required:
			return fmt.Errorf("no %q section", name)
		case !ok:
			return nil
		case s.V != 1:
			return fmt.Errorf("section %q is version %d", name, s.V)
		}
		if err := json.Unmarshal(s.Data, v); err != nil {
			return fmt.Errorf("section %q: %w", name, err)
		}
		return nil
	}
	var g struct{ Vars json.RawMessage }
	var m struct{ Macros []oldMacro }
	var w struct{ Worlds []oldWorld }
	var h struct{ Input, Local, Global *oldHistory }
	var p struct{ Procs []oldProc }
	var in struct {
		Restriction int
		Loaded      []string
	}
	var or struct {
		Macros, Procs []struct {
			ID     string
			Origin oldString
		}
	}
	for _, err := range []error{
		section("globals", true, &g), section("macros", true, &m), section("worlds", true, &w),
		section("history", true, &h), section("procs", true, &p), section("interp", true, &in),
		section("origins", false, &or),
	} {
		if err != nil {
			return nil, err
		}
	}
	if err := json.Unmarshal(g.Vars, &st.Vars); err != nil {
		return nil, fmt.Errorf("variables: %w", err)
	}
	st.Macros, st.Worlds, st.Procs = m.Macros, w.Worlds, p.Procs
	st.Input, st.Local, st.Global = h.Input, h.Local, h.Global
	st.Restriction, st.Loaded = in.Restriction, in.Loaded
	for _, o := range or.Macros {
		if i := slices.IndexFunc(st.Macros, func(x oldMacro) bool { return strconv.Itoa(x.ID) == o.ID }); i >= 0 {
			st.Macros[i].origin = string(o.Origin)
		}
	}
	for _, o := range or.Procs {
		if i := slices.IndexFunc(st.Procs, func(x oldProc) bool { return strconv.Itoa(x.PID) == o.ID }); i >= 0 {
			st.Procs[i].origin = string(o.Origin)
		}
	}
	if st.Restriction < 0 || st.Restriction > 3 {
		return nil, errors.New("bad restriction level")
	}
	return st, nil
}

func (st *oldState) variable(name string) string {
	for _, v := range st.Vars {
		if string(v.N) == name {
			return v.V.String()
		}
	}
	return ""
}

// ---- a macro as a /def line ----

var oldColorNames = func() []string {
	n := []string{"black", "red", "green", "yellow", "blue", "magenta", "cyan", "white",
		"gray", "brightred", "brightgreen", "brightyellow", "brightblue", "brightmagenta", "brightcyan", "brightwhite"}
	for r := range 6 {
		for g := range 6 {
			for b := range 6 {
				n = append(n, fmt.Sprintf("rgb%d%d%d", r, g, b))
			}
		}
	}
	for i := range 24 {
		n = append(n, fmt.Sprintf("gray%d", i))
	}
	return n
}()

// oldAttr writes the old engine's attribute bits as /def -a takes them.
func oldAttr(a uint32) string {
	var b strings.Builder
	for _, x := range []struct {
		bit    uint32
		letter byte
	}{{0x20, 'n'}, {0x40, 'x'}, {0x08000000, 'g'}, {0x10000000, 'G'}, {0x02000000, 'L'}, {0x01000000, 'A'},
		{0x1, 'u'}, {0x2, 'r'}, {0x8, 'i'}, {0x4, 'B'}, {0x04000000, 'b'}, {0x10, 'h'}} {
		if a&x.bit != 0 {
			b.WriteByte(x.letter)
		}
	}
	color := func(n uint32) string {
		if int(n) < len(oldColorNames) {
			return oldColorNames[n]
		}
		return "white"
	}
	fg, bg := a&0x80 != 0, a&0x80000000 != 0
	if fg {
		b.WriteString("C" + color(a>>8&0xff))
	}
	if bg {
		if fg {
			b.WriteByte(',')
		}
		b.WriteString("Cbg" + color(a>>16&0xff))
	}
	return b.String()
}

var oldQuote = strings.NewReplacer(`\`, `\\`, `'`, `\'`)

// def renders the macro as "/def [options] name = body", as TinyFugue's /list does.
func (m *oldMacro) def() string {
	var b strings.Builder
	b.WriteString("/def ")
	if m.Invisible {
		b.WriteString("-i ")
	}
	if m.Trig != nil || m.IsHook {
		f := ""
		if m.Fall {
			f = "F"
		}
		fmt.Fprintf(&b, "-%sp%d ", f, m.Priority)
	}
	if m.Prob != 100 {
		fmt.Fprintf(&b, "-c%d ", m.Prob)
	}
	if m.Attr != 0 {
		b.WriteString("-a" + oldAttr(m.Attr) + " ")
	}
	if m.CheckAttr {
		b.WriteString("-A" + oldAttr(m.MatchAttr) + " ")
	}
	style := ""
	if len(m.Sub) > 0 {
		style = "regexp"
		b.WriteString("-P")
		for i, s := range m.Sub {
			if i > 0 {
				b.WriteByte(';')
			}
			switch s.N {
			case -1:
				b.WriteByte('L')
			case -2:
				b.WriteByte('R')
			default:
				b.WriteString(strconv.Itoa(s.N))
			}
			b.WriteString(oldAttr(s.A))
		}
		b.WriteByte(' ')
	}
	if m.Shots > 0 {
		fmt.Fprintf(&b, "-n%d ", m.Shots)
	}
	if m.World != "" {
		fmt.Fprintf(&b, "-w'%s' ", oldQuote.Replace(string(m.World)))
	}
	match := func(p *oldPattern) {
		if s := string(p.Style); s != "" && s != style {
			b.WriteString("-m" + s + " ")
			style = s
		}
	}
	if m.WType != nil {
		match(m.WType)
		fmt.Fprintf(&b, "-T'%s' ", oldQuote.Replace(string(m.WType.S)))
	}
	if m.Cond != "" {
		fmt.Fprintf(&b, "-E'%s' ", oldQuote.Replace(string(m.Cond)))
	}
	if m.Trig != nil {
		match(m.Trig)
		fmt.Fprintf(&b, "-t'%s' ", oldQuote.Replace(string(m.Trig.S)))
	}
	if m.IsHook {
		names := strings.Join(m.Hooks, "|")
		if m.HArgs != nil && m.HArgs.S != "" {
			match(m.HArgs)
			fmt.Fprintf(&b, "-h'%s %s' ", names, oldQuote.Replace(string(m.HArgs.S)))
		} else {
			b.WriteString("-h'" + names + "' ")
		}
	}
	if m.Bind != "" {
		fmt.Fprintf(&b, "-b'%s' ", oldQuote.Replace(string(m.Bind)))
	}
	if m.Keyname != "" {
		fmt.Fprintf(&b, "-B'%s' ", oldQuote.Replace(string(m.Keyname)))
	}
	if m.Quiet {
		b.WriteString("-q ")
	}
	if strings.HasPrefix(string(m.Name), "-") {
		b.WriteString("- ")
	}
	if m.Name != "" {
		b.WriteString(string(m.Name) + " ")
	}
	if m.Body != "" {
		b.WriteString("= " + string(m.Body))
	}
	return strings.TrimRight(b.String(), " ")
}

// ---- stock ----

//go:embed upgrade04_stock.txt
var stock04Text string

type stock04 struct {
	writers, libs, macros, vars map[string]bool
}

func loadStock04() stock04 {
	s := stock04{map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}}
	for line := range strings.SplitSeq(stock04Text, "\n") {
		kind, v, _ := strings.Cut(line, " ")
		switch kind {
		case "writer":
			s.writers[v] = true
		case "lib":
			s.libs[v] = true
		case "m":
			s.macros[v] = true
		case "v":
			s.vars[v] = true
		}
	}
	return s
}

// paths replaces this machine's folders with their names, so that a fingerprint is the same on
// every machine.
func (st *oldState) paths() *strings.Replacer {
	var pairs [][2]string
	add := func(dir, as string) {
		if len(dir) > 1 {
			pairs = append(pairs, [2]string{dir, as})
		}
	}
	add(st.variable("GTFLIBDIR"), "$GTFLIBDIR")
	add(st.variable("TFLIBDIR"), "$TFLIBDIR")
	if lib := st.variable("TFLIBDIR"); lib != "" {
		if i := strings.LastIndex(lib, "/pkgs/"); i > 0 {
			add(lib[:i], "$DATA")
		}
	}
	add(st.variable("HOME"), "$HOME")
	slices.SortStableFunc(pairs, func(a, b [2]string) int { return len(b[0]) - len(a[0]) })
	var flat []string
	for _, p := range pairs {
		flat = append(flat, p[0], p[1])
	}
	return strings.NewReplacer(flat...)
}

func fingerprint(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:10])
}

var libPath = regexp.MustCompile(`/(?:pkgs|libs?)/(tf-lib|cairn-tf)/([^/]+)/[^/]+$`)

// unknownLibs says why the stock fingerprints do not cover this state ("" when they do).
func (s stock04) unknownLibs(writer string, st *oldState) string {
	v := writer
	if f := strings.Fields(writer); len(f) >= 3 {
		v = f[2]
	}
	if !s.writers[v] {
		return "wpmu " + v + " is a version this upgrade does not know"
	}
	for _, p := range st.Loaded {
		p = strings.ReplaceAll(p, `\`, "/")
		if m := libPath.FindStringSubmatch(p); m != nil {
			if !s.libs[m[1]+" "+m[2]] {
				return m[1] + " " + m[2] + " is a version this upgrade does not know"
			}
			continue
		}
		// a library file from somewhere else: the player's own copy, or a -L folder
		for _, lib := range []string{"/tf-lib/", "/cairn-tf/"} {
			if strings.Contains(p, lib) {
				return "a library file was loaded from " + p
			}
		}
		if strings.HasSuffix(p, "/stdlib.tf") {
			return "the library was loaded from " + p
		}
	}
	return ""
}
