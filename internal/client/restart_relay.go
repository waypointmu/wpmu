// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/waypointmu/gtfparser"
	"github.com/waypointmu/wpmu/internal/relay"
)

// The multi-user bridge's carrier for /restart. The bridge (relay_*, served on the squatter's
// listener) holds game connections for browsers and remote clients; they used to be dropped by
// /restart without a word, while the relay's own restart handed over only itself. This section
// carries them: each game's descriptor goes in the handoff next to the engine's connections, and the
// saved sessions are the relay's own handoff state (format 1, internal/relay/restart.go), so there is
// one format and one way to read it. MCCP is always decompressed by the relay, so those games are carried with the inflater state.
// Games the relay cannot keep (TLS, games reached over a
// WebSocket by relay_forward=xff) are listed in the plan as ending, and /restart refuses without -f.
//
// The new process makes its bridge when the relay variables are applied (squatter.go), so the saved
// games wait here until then (relayBridgeReady).

const secRelay = "relay"

func init() { RegisterRestartSection(secRelay, &relayCarrier{}) }

type relaySection struct {
	Bridges []json.RawMessage `json:"bridges,omitempty"` // one relay handoff state per bridge made
}

// relayCarriesFiles is set while a save has handed game descriptors over (the section is then
// required: an older binary that did not know it would leave them open and unserved).
var relayCarriesFiles atomic.Bool

// relayState is what a client keeps between the restore and the bridge being made.
type relayState struct {
	mu      sync.Mutex
	pending []json.RawMessage
	file    func(int) (*os.File, error)
	timer   *time.Timer
	drop    func()
}

var (
	relayStates sync.Map // *Client -> *relayState
	relayCmds   sync.Map // *Client -> the administrator's command id a restart is for
)

func relayStateOf(c *Client) *relayState {
	v, _ := relayStates.LoadOrStore(c, &relayState{})
	return v.(*relayState)
}

// relayWait is how long carried games wait for the bridge to be made before they are let go.
const relayWait = 30 * time.Second

type relayCarrier struct{}

func (*relayCarrier) Version() int   { return 1 }
func (*relayCarrier) Required() bool { return relayCarriesFiles.Load() }

func (c *Client) relayBridges() []*relay.Bridge {
	if c.sq == nil {
		return nil
	}
	return c.sq.bridges
}

func (*relayCarrier) RestartPlan(c *Client) (carried, ends []RestartItem) {
	for _, b := range c.relayBridges() {
		cs, es := b.HandoffPlan()
		for _, it := range cs {
			carried = append(carried, RestartItem{Name: it.Name, Kind: it.Kind})
		}
		for _, it := range es {
			ends = append(ends, RestartItem{Name: it.Name, Reason: it.Reason})
		}
	}
	return
}

func (*relayCarrier) RestartQuiesce(*Client) error { return nil } // HandoffSave brings the games to rest

func (*relayCarrier) RestartSave(c *Client, w *RestartWriter) (any, error) {
	relayCarriesFiles.Store(false)
	bs := c.relayBridges()
	if len(bs) == 0 {
		return relaySection{}, nil
	}
	cmd, _ := relayCmds.Load(c)
	command, _ := cmd.(string)
	var sec relaySection
	var rollbacks []func()
	undo := func() {
		for _, r := range rollbacks {
			r()
		}
	}
	for i, b := range bs {
		add := func(name string, fd int) int {
			f := os.NewFile(uintptr(fd), "relay-game") // the writer owns it from here
			return w.AddFile(fmt.Sprintf("game-%d-%s", i, name), f)
		}
		data, rb, err := b.HandoffSave(command, add)
		if err != nil {
			undo()
			return nil, err
		}
		rollbacks = append(rollbacks, rb)
		sec.Bridges = append(sec.Bridges, data)
		command = "" // reported done once
	}
	relayRollbacks.Store(c, undo)
	if len(w.files) > 0 {
		relayCarriesFiles.Store(true)
	}
	return sec, nil
}

var relayRollbacks sync.Map // *Client -> func(): puts the bridges back after an abandoned restart

func (*relayCarrier) RestartRollback(c *Client) {
	if v, ok := relayRollbacks.LoadAndDelete(c); ok {
		v.(func())()
	}
}

func (*relayCarrier) RestartRestore(c *Client, ctx *RestoreContext, v int, data json.RawMessage) error {
	var sec relaySection
	if err := json.Unmarshal(data, &sec); err != nil {
		return fmt.Errorf("relay section: %w", err)
	}
	for _, d := range sec.Bridges {
		if err := relay.CheckHandoffData(d); err != nil {
			return err
		}
	}
	if ctx.Probe || len(sec.Bridges) == 0 {
		return nil // rehearsal: the old process still owns every game
	}
	st := relayStateOf(c)
	st.mu.Lock()
	st.pending, st.file = sec.Bridges, ctx.File
	st.drop = func() { ctx.CloseOwned(secRelay) }
	st.timer = time.AfterFunc(relayWait, st.letGo)
	st.mu.Unlock()
	if bs := c.relayBridges(); len(bs) > 0 {
		c.relayAdopt(bs[len(bs)-1])
	}
	return nil
}

// letGo closes the descriptors of games no bridge came to take.
func (st *relayState) letGo() {
	st.mu.Lock()
	defer st.mu.Unlock()
	if len(st.pending) > 0 && st.drop != nil {
		st.drop()
	}
	st.pending = nil
}

// relayAdopt gives the bridge the games the previous process left, if any.
func (c *Client) relayAdopt(b *relay.Bridge) {
	v, ok := relayStates.Load(c)
	if !ok {
		return
	}
	st := v.(*relayState)
	st.mu.Lock()
	pending, file := st.pending, st.file
	st.pending = nil
	if st.timer != nil {
		st.timer.Stop()
	}
	st.mu.Unlock()
	games := 0
	for _, d := range pending {
		n, err := b.HandoffAdopt(d, file)
		if err != nil {
			c.privateLine("% relay: the multi-user games could not be carried over (" + err.Error() + "); they ended")
			continue
		}
		games += n
	}
	if games > 0 {
		c.privateLine("% relay: " + strconv.Itoa(games) + " multi-user game(s) carried over the restart")
	}
}

// relayBridgeReady is called when the bridge of a new configuration is made, before it starts: it
// takes over what a restart left and answers the administrator's restart and update commands with
// /restart.
func (c *Client) relayBridgeReady(b *relay.Bridge) {
	b.SetRestarter(c.relayRestart)
	c.relayAdopt(b)
}

// relayRestart is the bridge's restart and update command: the client's own /restart, which carries
// the engine sessions and the squatter along with the bridge's games. It runs on the bridge's
// goroutine and blocks until the new process is up (and then does not return). Games that cannot be
// carried end, as they always did with this command; the plan is logged first.
func (c *Client) relayRestart(command string) error {
	var err error
	c.Do(func(*gtfparser.Interp) {
		plan := c.RestartPlan()
		if !plan.Supported {
			err = fmt.Errorf("%w: %s", relay.ErrRestartUnavailable, plan.Why)
			return
		}
		relayCmds.Store(c, command)
		defer relayCmds.Delete(c)
		for _, it := range plan.Ends {
			c.privateLine("% relay: restart ends " + it.Name + ": " + it.Reason)
		}
		err = c.Restart(true)
	})
	return err
}
