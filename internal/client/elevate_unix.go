// SPDX-License-Identifier: GPL-3.0-or-later

//go:build unix

package client

import (
	"fmt"
	"os"
	"syscall"
)

// rootOwned says whether the program at path is one only root can change: owned by root, not
// writable by group or others, in a folder likewise.
func rootOwned(path string) error {
	for _, p := range []string{path, dirOf(path)} {
		st, err := os.Stat(p)
		if err != nil {
			return err
		}
		sys, ok := st.Sys().(*syscall.Stat_t)
		if !ok || sys.Uid != 0 {
			return fmt.Errorf("%s is not owned by root", p)
		}
		if st.Mode().Perm()&0o022 != 0 {
			return fmt.Errorf("%s can be changed by others", p)
		}
	}
	return nil
}
