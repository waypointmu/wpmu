// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"os"
	"strings"
)

// onVar reads a %variable that is off unless set to on.
func onVar(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "on", "1", "yes", "true":
		return true
	}
	return false
}

// orStr is s, or d when s is blank.
func orStr(s, d string) string {
	if strings.TrimSpace(s) == "" {
		return d
	}
	return s
}

// asciiOnly reports whether screens and widgets are drawn without non-ASCII characters:
// %cmcp_ascii when set, else when the locale is not UTF-8.
func (c *Client) asciiOnly() bool {
	switch strings.ToLower(strings.TrimSpace(c.in.Var("cmcp_ascii"))) {
	case "on", "1", "yes", "true":
		return true
	case "off", "0", "no", "false":
		return false
	}
	for _, k := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
		if v := os.Getenv(k); v != "" {
			u := strings.ToUpper(v)
			return !(strings.Contains(u, "UTF-8") || strings.Contains(u, "UTF8"))
		}
	}
	return false
}
