// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

//go:build !unix

package relay

import (
	"errors"
	"os"
	"time"
)

var errHistoryLocked = errors.New("another relay process holds this history directory")

var historyLockWait = time.Second

// lockHistoryDir: this system has no flock here, so the directory is not locked; run one relay
// per history directory.
func lockHistoryDir(string) (*os.File, error) { return nil, nil }
