// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

// Package wpmu holds one thing: the version this tree declares. version/ALPHA, version/BETA and
// version/RELEASE each hold a number and the commit it was declared at; scripts/version.sh counts
// the commits since then (0.2.0-alpha.12) and the build scripts give that to the program. A plain
// `go build`, which cannot count, says the declared number and stage (0.2.0-alpha).
package wpmu

import (
	"cmp"
	"embed"
	"slices"
	"strconv"
	"strings"
)

//go:embed version
var versionDir embed.FS

// Version is the declared version: the highest number; for one number RELEASE, BETA, then ALPHA.
func Version() string {
	best, out := []int(nil), "dev"
	for rank, f := range []struct{ file, stage string }{{"ALPHA", "alpha"}, {"BETA", "beta"}, {"RELEASE", "r"}} {
		b, err := versionDir.ReadFile("version/" + f.file)
		if err != nil {
			continue
		}
		number, _, _ := strings.Cut(strings.TrimSpace(string(b)), "\n")
		number = strings.TrimSpace(number)
		var key []int
		for _, p := range strings.Split(number, ".") {
			n, err := strconv.Atoi(p)
			if err != nil {
				break
			}
			key = append(key, n)
		}
		if len(key) != 3 {
			continue
		}
		if key = append(key, rank); cmp.Less(0, slices.Compare(key, best)) {
			best, out = key, number+"-"+f.stage
		}
	}
	return out
}
