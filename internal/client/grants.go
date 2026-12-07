// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

// grants.go: the permissions the player allowed "always" are kept in ~/.wpmu/grants.tf, one
// /grant line each, so they hold after a restart. Packages of the gmcpkg standard keep their
// own with the package (mpkg implements perm.Records). /package revoke <pkg> <capability> takes
// one back.

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/waypointmu/waypointmu/perm"
)

func (c *Client) grantsFile() string { return filepath.Join(wpmuHome(c.cfg.HomeDir), "grants.tf") }

// loadGrants reads grants.tf. A file that cannot be read is said and left alone: it is not
// written over until it reads again.
func (c *Client) loadGrants() []perm.Grant {
	b, err := os.ReadFile(c.grantsFile())
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err == nil {
		var gs []perm.Grant
		if gs, err = perm.ReadTF(bytes.NewReader(b)); err == nil {
			return gs
		}
	}
	c.grantsBroken = true
	c.permLogf("%s could not be read (%v): remembered permissions are not loaded, and the file is left as it is", c.grantsFile(), err)
	return nil
}

func (c *Client) saveGrants(pm *perm.Manager) {
	if c.grantsBroken {
		return
	}
	var b bytes.Buffer
	err := perm.WriteTF(&b, pm.Remembered())
	if err == nil {
		p := c.grantsFile()
		if err = os.MkdirAll(filepath.Dir(p), 0o700); err == nil {
			if err = os.WriteFile(p+".tmp", b.Bytes(), 0o600); err == nil {
				err = os.Rename(p+".tmp", p)
			}
		}
	}
	if err != nil {
		c.permLogf("the permissions were not saved: %v", err)
	}
}

// forgetPackageGrant is mpkg's Options.Forget: /package revoke of a remembered permission.
func (c *Client) forgetPackageGrant(world, pkg, capability string) bool {
	pm := c.perms()
	for _, g := range pm.Remembered() {
		if g.Subject == pkg && string(g.Cap) == capability && (g.World == world || g.World == perm.EveryWorld || g.World == "") {
			p := perm.Principal{Kind: perm.WorldPkg, ID: pkg, World: g.World, Hash: g.Key}
			return pm.Revoke(p, g.Cap) == nil
		}
	}
	return false
}

// pkgRecords is the package manager as the keeper of its packages' permissions, made when
// first asked.
type pkgRecords struct{ c *Client }

func (r pkgRecords) Decide(p perm.Principal, c perm.Capability) (perm.Decision, bool) {
	return r.c.pkgManager().Decide(p, c)
}

func (r pkgRecords) Remember(p perm.Principal, c perm.Capability, world string) (bool, error) {
	return r.c.pkgManager().Remember(p, c, world)
}
