// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"fmt"
	"testing"

	"github.com/waypointmu/gtfparser"
)

// With `more` off, PageUp scrolls and stays: through a TF binding, and with none (no tf-lib).
func TestPageKeysScrollWithMoreOff(t *testing.T) {
	for _, bound := range []bool{true, false} {
		c, _, _ := newTestClient(t)
		c.Do(func(in *gtfparser.Interp) {
			in.Exec("/set more=off")
			if bound {
				in.Exec("/def -ib'^[[5~' = /dokey pageback")
				in.Exec("/def -ib'^[[6~' = /dokey page")
			}
			for i := range 120 {
				in.Exec(fmt.Sprintf("/echo history line %03d", i))
			}
		})
		c.Flush()
		press := func(k string) (back int, typed string) {
			c.Do(func(*gtfparser.Interp) { c.onKeys(k) })
			c.Flush()
			c.Do(func(in *gtfparser.Interp) { back, typed = c.scrolledBack(), in.Input().Text() })
			return
		}
		one, typed := press("\x1b[5~")
		two, _ := press("\x1b[5~")
		if one < 10 || two <= one || typed != "" {
			t.Fatalf("bound=%v: PageUp scrolled %d then %d, input %q", bound, one, two, typed)
		}
		press("\x1b[6~")
		if back, _ := press("\x1b[6~"); back != 0 {
			t.Fatalf("bound=%v: PageDown left %d lines back", bound, back)
		}
	}
}
