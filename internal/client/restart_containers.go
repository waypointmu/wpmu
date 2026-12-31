package client

// The engine's saved state gives a pattern set or a queue back as a plain list (gtfparser2
// restores only lists, maps and sets as themselves), so scripts that hold one in a variable,
// the standard library's own among them, would fail after /restart. Both are made again here
// from the saved text. A queue made by ring_new comes back without its limit, and a table
// (whose key and indexes are not saved) stays a list: those need the engine.

import (
	"encoding/json"
	"strings"

	"github.com/waypointmu/gtfparser2/lang"
	"github.com/waypointmu/gtfparser2/perm"
)

type carriedContainer struct {
	name  string
	queue bool
	pats  [][3]string // id, style, pattern
}

// takeContainers lists the player's pattern sets and queues in the engine state, and leaves the
// pattern sets out of it, so that one the boot has already made keeps its default style.
func takeContainers(state []byte) ([]byte, []carriedContainer) {
	// the core's envelope, then the engine's own state inside it
	var envelope, all map[string]json.RawMessage
	var inner []byte
	var vars []map[string]json.RawMessage
	if json.Unmarshal(state, &envelope) != nil || json.Unmarshal(envelope["engine"], &inner) != nil ||
		json.Unmarshal(inner, &all) != nil || json.Unmarshal(all["vars"], &vars) != nil {
		return state, nil // LoadState says what is wrong with it
	}
	var found []carriedContainer
	kept := vars[:0]
	for _, raw := range vars {
		var v struct {
			Name, Value, Lane string
			Kind              lang.Kind
			Jail              int
		}
		b, err := json.Marshal(raw)
		if err != nil || json.Unmarshal(b, &v) != nil || v.Lane != perm.User || v.Jail != 0 {
			kept = append(kept, raw) // another's: never made again with the player's authority
			continue
		}
		switch v.Kind {
		case lang.KPatset:
			ct := carriedContainer{name: v.Name}
			if json.Unmarshal([]byte(v.Value), &ct.pats) == nil {
				found = append(found, ct)
				continue
			}
		case lang.KQueue:
			found = append(found, carriedContainer{name: v.Name, queue: true})
		}
		kept = append(kept, raw)
	}
	vb, err := json.Marshal(kept)
	if err != nil {
		return state, nil
	}
	all["vars"] = vb
	if inner, err = json.Marshal(all); err != nil {
		return state, nil
	}
	if envelope["engine"], err = json.Marshal(inner); err != nil {
		return state, nil
	}
	out, err := json.Marshal(envelope)
	if err != nil {
		return state, nil
	}
	return out, found
}

func exprString(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

func (c *Client) remakeContainers(found []carriedContainer) {
	eval := func(expr string) (string, bool) {
		v, err := c.in.EvalExpr(expr)
		if err != nil {
			c.echoLine("% /restart: " + err.Error())
			return "", false
		}
		return v.String(), true
	}
	booted := c.in.Globals()
	for _, ct := range found {
		if ct.queue {
			eval(ct.name + " := queue_from(" + ct.name + ")")
			continue
		}
		saved := map[string]bool{}
		style := ""
		for i, p := range ct.pats {
			saved[p[0]] = true
			if i == 0 {
				style = p[1]
			} else if style != p[1] {
				style = "glob"
			}
		}
		// The boot's own set is kept, with what was added to it since and without what was removed.
		var now [][3]string
		if text, set := booted[ct.name]; set && json.Unmarshal([]byte(text), &now) == nil {
			for _, p := range now {
				if !saved[p[0]] {
					eval("patset_del(" + ct.name + ", " + exprString(p[0]) + ")")
				}
			}
		} else if style == "" {
			eval(ct.name + " := patset_new()")
		} else {
			eval(ct.name + " := patset_new(" + exprString(style) + ")")
		}
		for _, p := range ct.pats {
			eval("patset_add(" + ct.name + ", " + exprString(p[0]) + ", " + exprString(p[2]) + ", " + exprString(p[1]) + ")")
		}
	}
}
