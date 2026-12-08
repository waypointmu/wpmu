// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

// Command wpmu is the WaypointMU terminal client. All logic lives in internal/client.
package main

import (
	"os"

	"github.com/waypointmu/wpmu/internal/client"
)

func main() { os.Exit(client.Main(os.Args[1:])) }
