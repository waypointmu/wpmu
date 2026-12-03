// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/itsnotyoutoday/gtfparser"
	"github.com/itsnotyoutoday/waypointmu/display"
	"github.com/itsnotyoutoday/wpmu/internal/layout"
)

func noEnv(string) string { return "" }

func TestPortalTiers(t *testing.T) {
	kitty := func(k string) string { return map[string]string{"TERM": "xterm-kitty"}[k] }
	for _, tc := range []struct {
		name         string
		depth        int
		utf8         bool
		cols, rows   int
		setting      string
		reduced      bool
		env          func(string) string
		want         portalTier
		wantSextants bool
	}{
		{"truecolor utf-8", display.Depth24, true, 120, 40, "", false, noEnv, portalFull, false},
		{"truecolor in kitty", display.Depth24, true, 120, 40, "", false, kitty, portalFull, true},
		{"full asks for sextants", display.Depth24, true, 120, 40, "full", false, noEnv, portalFull, true},
		{"simple", display.Depth24, true, 120, 40, "simple", false, kitty, portal256, false},
		{"xterm-256color", display.Depth256, true, 120, 40, "", false, noEnv, portal256, false},
		{"16 colours", display.Depth16, true, 120, 40, "", false, noEnv, portalASCII, false},
		{"LANG=C", display.Depth24, false, 120, 40, "", false, noEnv, portalASCII, false},
		{"mono", display.DepthMono, true, 120, 40, "", false, noEnv, portalNotice, false},
		{"narrow", display.Depth24, true, 30, 40, "", false, noEnv, portalNotice, false},
		{"short", display.Depth24, true, 120, 10, "", false, noEnv, portalNotice, false},
		{"reduced motion", display.Depth24, true, 120, 40, "", true, noEnv, portalNotice, false},
		{"off", display.Depth24, true, 120, 40, "off", false, noEnv, portalOff, false},
	} {
		got, sx := portalTierFor(tc.depth, tc.utf8, tc.cols, tc.rows, tc.setting, tc.reduced, tc.env)
		if got != tc.want || sx != tc.wantSextants {
			t.Errorf("%s: tier %d sextants %v, want %d %v", tc.name, got, sx, tc.want, tc.wantSextants)
		}
	}
}

func TestSextantRunes(t *testing.T) {
	if sextantRune(1) != 0x1FB00 || sextantRune(20) != 0x1FB13 || sextantRune(22) != 0x1FB14 || sextantRune(62) != 0x1FB3B {
		t.Fatalf("sextant mapping: %U %U %U %U", sextantRune(1), sextantRune(20), sextantRune(22), sextantRune(62))
	}
	if sextantRune(0) != ' ' || sextantRune(63) != '█' || sextantRune(21) != '▌' || sextantRune(42) != '▐' {
		t.Fatal("sextant specials")
	}
}

type recW struct{ b strings.Builder }

func (w *recW) Write(p []byte) (int, error) { w.b.Write(p); return len(p), nil }

func TestPortalPlaysInTime(t *testing.T) {
	for _, tc := range []struct {
		tier  portalTier
		depth int
		sext  bool
	}{{portalFull, display.Depth24, true}, {portalFull, display.Depth24, false}, {portal256, display.Depth256, false}, {portalASCII, display.Depth16, false}} {
		var total time.Duration
		for _, ph := range []portalPhase{portalGoingIn, portalComingOut} {
			w := &recW{}
			playPortal(w, tc.tier, tc.sext, tc.depth, 100, 32, ph, "0.0.41", func(d time.Duration) { total += d })
			out := w.b.String()
			if !strings.Contains(out, "\x1b[?25l") || len(out) < 1000 {
				t.Fatalf("tier %d phase %d: little output (%d bytes)", tc.tier, ph, len(out))
			}
			if tc.tier == portalASCII {
				for _, r := range out {
					if r > 127 {
						t.Fatalf("non-ASCII %q in the ASCII portal", r)
					}
				}
			}
			if tc.tier == portal256 && strings.Contains(out, "38;2;") {
				t.Fatal("24-bit colour in the 256-colour portal")
			}
			if !utf8.ValidString(out) {
				t.Fatal("invalid UTF-8")
			}
		}
		// the choreography's length (the sleeps above are shortened by the time a frame takes to draw)
		fps := map[portalTier]float64{portalFull: 30, portal256: 15, portalASCII: 12}[tc.tier]
		frames := len(portalStates(portalGoingIn, "0.0.41", fps, tc.tier)) + len(portalStates(portalComingOut, "0.0.41", fps, tc.tier))
		if d := time.Duration(float64(frames) / fps * float64(time.Second)); d < 1800*time.Millisecond || d > 2500*time.Millisecond {
			t.Errorf("tier %d: %v in all, want about 2 s", tc.tier, d)
		}
		if total > 2500*time.Millisecond {
			t.Errorf("tier %d slept %v", tc.tier, total)
		}
	}
}

func TestPortalDamageOnly(t *testing.T) {
	c := newPortalCanvas(portalFull, 80, 24, false, display.Depth24)
	s := portalState{t: 0.3, ring: 1, pool: 1}
	c.shade(s)
	first := len(c.frame())
	c.shade(s)
	if again := len(c.frame()); again > 40 {
		t.Fatalf("an unchanged frame wrote %d bytes (first %d)", again, first)
	}
}

func TestPortalNotOnPlainClients(t *testing.T) {
	c, _, _ := newTestClient(t)
	var tier portalTier
	c.Do(func(*gtfparser.Interp) { tier, _ = c.portalChoice() })
	if tier != portalOff {
		t.Fatalf("a client without a terminal (tests, compat, headless) gets tier %d", tier)
	}
}

// TestPortalFrames writes the frames of every tier as cell grids for the frame strips
// (PORTAL_FRAMES=<dir>; scripts render them).
func TestPortalFrames(t *testing.T) {
	dir := os.Getenv("PORTAL_FRAMES")
	if dir == "" {
		t.Skip("PORTAL_FRAMES not set")
	}
	type cell struct {
		C  string `json:"c"`
		FG [3]int `json:"fg"`
		BG [3]int `json:"bg"`
	}
	rgb := func(c layout.Color, d layout.Depth) [3]int {
		q := c.Quantize(d)
		switch q.Kind {
		case layout.Indexed:
			v := display.Xterm256(int(q.N))
			return [3]int{int(v.R), int(v.G), int(v.B)}
		case layout.ANSI:
			v := display.Xterm256(int(q.N))
			return [3]int{int(v.R), int(v.G), int(v.B)}
		}
		return [3]int{int(q.R), int(q.G), int(q.B)}
	}
	const cols, rows = 72, 24
	for _, tc := range []struct {
		name  string
		tier  portalTier
		depth int
		sext  bool
	}{{"tier1-sextants", portalFull, display.Depth24, true}, {"tier1-quadrants", portalFull, display.Depth24, false}, {"tier2-256", portal256, display.Depth256, false}, {"tier3-ascii", portalASCII, display.Depth16, false}} {
		var frames [][][]cell
		var labels []string
		for _, ph := range []portalPhase{portalGoingIn, portalComingOut} {
			fps := 30.0
			states := portalStates(ph, "0.0.41", fps, tc.tier)
			step := len(states) / 6
			for k := 0; k < len(states); k += step {
				s := states[k]
				grid := make([][]cell, rows)
				if tc.tier == portalASCII {
					for j, row := range asciiGrid(cols, rows, s) {
						for _, a := range row {
							ch := a.ch
							if ch == "" {
								ch = " "
							}
							grid[j] = append(grid[j], cell{C: ch, FG: rgb(layout.Color{Kind: layout.ANSI, N: a.col}, layout.Depth16), BG: [3]int{0, 0, 0}})
						}
					}
				} else {
					c := newPortalCanvas(tc.tier, cols, rows, tc.sext, tc.depth)
					c.shade(s)
					for j := 0; j < rows; j++ {
						for i := 0; i < cols; i++ {
							ch, fg, bg := c.cell(i, j)
							grid[j] = append(grid[j], cell{C: string(ch), FG: rgb(c.rgbColor(fg), c.depth), BG: rgb(c.rgbColor(bg), c.depth)})
						}
					}
				}
				frames = append(frames, grid)
				labels = append(labels, map[portalPhase]string{portalGoingIn: "in", portalComingOut: "out"}[ph]+" "+strconv.Itoa(int(s.t*1000))+" ms")
			}
		}
		b, _ := json.Marshal(map[string]any{"frames": frames, "labels": labels})
		if err := os.WriteFile(filepath.Join(dir, tc.name+".json"), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
