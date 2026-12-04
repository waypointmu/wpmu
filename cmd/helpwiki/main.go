// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

// Command helpwiki builds GitHub wiki pages from wpmu's help: the help package (waypointmu-libs' help/files, or -help) and wpmu's own
// topics (help/topics). It only writes files into -out; publishing the wiki (committing and pushing the wpmu.wiki repository) is a separate,
// deliberate step.
//
//	go run ./cmd/helpwiki -help ../waypointmu-libs/help/files -out build/wiki
//	go run ./cmd/helpwiki -check        validate the topics, their links and the names /help must answer; write nothing
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	shared "github.com/itsnotyoutoday/waypointmu/help"
	"github.com/itsnotyoutoday/wpmu/help"
)

func main() {
	out := flag.String("out", "build/wiki", "directory to write the wiki pages into")
	check := flag.Bool("check", false, "only validate the topics and their links")
	dir := flag.String("help", "", "the help package's files folder (default $WPMU_HELP, else ../waypointmu-libs/help/files)")
	flag.Parse()
	if *dir == "" {
		*dir = os.Getenv("WPMU_HELP")
	}
	if *dir == "" {
		*dir = filepath.Join("..", "waypointmu-libs", "help", "files")
	}
	ix, err := help.Load(*dir, "")
	if err != nil {
		fmt.Fprintln(os.Stderr, "helpwiki:", err)
		os.Exit(1)
	}
	if errs := ix.Validate(); len(errs) > 0 {
		for _, e := range errs {
			fmt.Fprintln(os.Stderr, "helpwiki:", e)
		}
		os.Exit(1)
	}
	tfNames, err := shared.TFManualNames(os.DirFS(*dir))
	if err != nil {
		fmt.Fprintln(os.Stderr, "helpwiki:", err)
		os.Exit(1)
	}
	var missing []string
	for _, n := range tfNames {
		if _, ok := ix.Lookup(n); !ok {
			missing = append(missing, n)
		}
	}
	for _, n := range shared.ClientTopics {
		if _, ok := ix.Lookup(n); !ok {
			missing = append(missing, n)
		}
	}
	if len(missing) > 0 {
		fmt.Fprintln(os.Stderr, "helpwiki: no topic answers:", missing)
		os.Exit(1)
	}
	if *check {
		fmt.Printf("helpwiki: %d topics, all links resolve, every TinyFugue manual name has a topic\n", len(ix.Topics))
		return
	}
	names, err := ix.WriteWiki(*out)
	if err != nil {
		fmt.Fprintln(os.Stderr, "helpwiki:", err)
		os.Exit(1)
	}
	sort.Strings(names)
	fmt.Printf("helpwiki: wrote %d pages to %s\n", len(names), *out)
}
