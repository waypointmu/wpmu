// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"strings"
	"testing"
)

// wpmu-ui is never offered on a bare /js: the script is told it is not installed.
func TestJSWithoutWpmuUISaysInstall(t *testing.T) {
	t.Setenv("WPMU_SCRIPTLIBS", t.TempDir())
	c, scr, _ := newTestClient(t)
	exec(c, `/js new wpmu.ui.Window({})`)
	waitScreen(t, c, scr, "wpmu.ui.Window: the wpmu-ui library is not installed")
	if strings.Contains(scr.Text(), "Download wpmu-ui") {
		t.Error("wpmu-ui was offered")
	}
}
