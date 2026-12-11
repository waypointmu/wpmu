// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"bytes"
	"context"
	"strings"
	"time"

	"github.com/waypointmu/gtfparser"
)

// cmdFetchLibs is /fetch_libs [-y] [--all | <id>...]: the libraries wpmu needs are downloaded into the data folder, the
// same as wpmu --fetch-libs. Without -y it only says what is missing and downloads nothing; -y downloads it. The
// download runs off the loop, and its output is printed back on the loop.
func (c *Client) cmdFetchLibs(in *gtfparser.Interp, args string) gtfparser.Value {
	fields := strings.Fields(args)
	yes := false
	rest := make([]string, 0, len(fields))
	for _, f := range fields {
		if f == "-y" || f == "--yes" {
			yes = true
			continue
		}
		rest = append(rest, f)
	}
	// with no -y there is no one to answer the question: a "no" makes FetchLibsMain describe and stop
	answer := strings.NewReader("n\n")
	if yes {
		answer = strings.NewReader("")
	}
	go func() {
		var out bytes.Buffer
		code := FetchLibsMain(rest, answer, &out)
		c.Post(func(*gtfparser.Interp) {
			for _, ln := range strings.Split(strings.TrimRight(out.String(), "\n"), "\n") {
				if ln != "" {
					c.echoLine(ln)
				}
			}
			if !yes && code == 1 {
				c.echoLine("% Run /fetch_libs -y to download what is missing (or /fetch_libs -y --all for every library).")
			}
		})
	}()
	return gtfparser.Int(1)
}

// libsWanted counts the libraries a start needs that are missing or have a newer release, without downloading anything.
func libsWanted(ctx context.Context) (int, error) {
	needs := startNeeds()
	l := newLibSource("")
	miss, err := l.Resolve(ctx, needs)
	if err != nil {
		return 0, err
	}
	return len(miss) + len(newerLibs(ctx, l, needs, miss)), nil
}

// announceLibs says, after an update, whether libraries have newer releases, and how to get them.
func (c *Client) announceLibs() {
	asyncNet(c.run, func(ctx context.Context) (int, error) {
		ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		defer cancel()
		return libsWanted(ctx)
	}, func(n int, err error) {
		if err == nil && n > 0 {
			c.echoLine("% New or updated libraries are available: run /fetch_libs -y to install them.")
		}
	})
}
