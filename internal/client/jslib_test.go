// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"strings"
	"testing"
)

// wpmu.ui's classes come with the program (cairn is compiled in): a bare /js reaches them with
// nothing installed and nothing offered.
func TestJSHasUIClassesWithNothingInstalled(t *testing.T) {
	t.Setenv("WPMU_SCRIPTLIBS", t.TempDir())
	c, scr, _ := newTestClient(t)
	exec(c, `/js wpmu.tf.eval('/echo kind=' + typeof wpmu.ui.Window)`)
	waitScreen(t, c, scr, "kind=function")
	if strings.Contains(scr.Text(), "Download") {
		t.Error("a library was offered")
	}
}
