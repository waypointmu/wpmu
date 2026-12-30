// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/waypointmu/waypointmu/tfe"
)

// makeDataDir creates the folder of path, for the owner only, when path is in wpmu's data folder
// and the folder is missing. Folders anywhere else are the user's business, as in TinyFugue.
func (c *Client) makeDataDir(path string) error {
	dir := filepath.Dir(filepath.Clean(path))
	rel, err := filepath.Rel(filepath.Clean(wpmuHome(c.cfg.HomeDir)), dir)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return nil
	}
	return os.MkdirAll(dir, 0o700)
}

// installSaveworld lets /saveworld write into a data folder that is not there yet.
func (c *Client) installSaveworld() {
	base, ok := c.in.Command("saveworld")
	if !ok {
		return
	}
	c.in.RegisterCommand("saveworld", func(in *tfe.Interp, args string) tfe.Value {
		file := strings.TrimSpace(args)
		for strings.HasPrefix(file, "-") {
			_, rest, _ := strings.Cut(file, " ")
			file = strings.TrimSpace(rest)
		}
		if file == "" {
			file, _ = in.WorldFile()
		}
		if rest, ok := strings.CutPrefix(file, "~/"); ok {
			file = filepath.Join(c.cfg.HomeDir, rest)
		}
		if filepath.IsAbs(file) && in.Restriction() < tfe.RestrictFile {
			if err := c.makeDataDir(file); err != nil {
				c.echoLine("% saveworld: " + err.Error())
			}
		}
		return base(in, args)
	})
}
