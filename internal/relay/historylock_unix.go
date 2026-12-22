// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

//go:build unix

package relay

import (
	"errors"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"
)

const lockFileName = "lock"

// errHistoryLocked is another process holding the history directory.
var errHistoryLocked = errors.New("another relay process holds this history directory")

// historyLockWait is how long a starting program waits for the previous one to let go: after an
// exec handoff the old program's descriptor is closed by the exec itself (it is close-on-exec), but a
// restart that starts the new program before the old one has gone needs a moment.
var historyLockWait = 10 * time.Second

// lockHistoryDir takes the exclusive lock on <dir>/lock (flock). The lock goes when the file is
// closed or the process ends, so a crash never leaves a stale lock.
func lockHistoryDir(dir string) (*os.File, error) {
	f, err := os.OpenFile(filepath.Join(dir, lockFileName), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(historyLockWait)
	for {
		err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB)
		if err == nil {
			return f, nil
		}
		if !errors.Is(err, unix.EWOULDBLOCK) || time.Now().After(deadline) {
			_ = f.Close()
			if errors.Is(err, unix.EWOULDBLOCK) {
				return nil, errHistoryLocked
			}
			return nil, err
		}
		time.Sleep(100 * time.Millisecond)
	}
}
