package client

// Which wpmu ran here last (the ledger's tui.lastRun), so that a change of version can be seen.
// The first process of a start reads and records it; in the split start the client behind the
// doorway is told what it found (envLastRun).

import (
	"os"
	"strings"

	"github.com/waypointmu/waypointmu/ledger"
)

const envLastRun = "WPMU_LAST_RUN" // "<used before: 0|1>:<previous version>"

// recordRun fills cfg.UsedBefore and cfg.PreviousVersion and records this version. Call it before
// anything writes in the data folder.
func recordRun(cfg *Config) {
	if v, ok := os.LookupEnv(envLastRun); ok {
		os.Unsetenv(envLastRun) // not for what this client starts
		used, prev, _ := strings.Cut(v, ":")
		cfg.UsedBefore, cfg.PreviousVersion = used == "1", prev
		return
	}
	dir := wpmuHome(cfg.HomeDir)
	cfg.UsedBefore = ledger.UsedBefore(dir)
	l := ledger.Open(dir)
	cfg.PreviousVersion = l.LastRun(ledger.TUI)
	_ = l.SetLastRun(ledger.TUI, Version) // a folder that cannot be written is reported by what needs it
}

// handRun passes what recordRun found to the client that a split start launches.
func handRun(cfg Config) {
	used := "0"
	if cfg.UsedBefore {
		used = "1"
	}
	os.Setenv(envLastRun, used+":"+cfg.PreviousVersion)
}
