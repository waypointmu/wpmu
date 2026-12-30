// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/waypointmu/waypointmu/core"
	"github.com/waypointmu/waypointmu/fetch"
	"github.com/waypointmu/waypointmu/lang/tf"
	"github.com/waypointmu/waypointmu/line"
	wsess "github.com/waypointmu/waypointmu/session"
	"github.com/waypointmu/waypointmu/tfe"
)

// ops.go: the operations a TfScript waits for that the client performs (/await and /async with
// op_capture() and op_http()). The script engine has checked the caller's permissions; the answer
// is posted to the loop, never given from inside StartOp or the line pipeline.

var _ tf.OpClient = (*Client)(nil)

// StartOp implements tf.OpClient. It does not block.
func (c *Client) StartOp(r tfe.OpRequest) error {
	switch r.Kind {
	case "capture":
		return c.opCapture(r)
	case "http":
		return c.opHTTP(r)
	}
	return fmt.Errorf("%s: %w", r.Kind, tfe.ErrNotSupported)
}

// CancelOp implements tf.OpClient: a request still on the wire is stopped (the engine discards a
// late answer).
func (c *Client) CancelOp(id int) {
	if stop := c.opStop[id]; stop != nil {
		delete(c.opStop, id)
		stop()
	}
}

// endOp gives the script its answer.
func (c *Client) endOp(id int, reason string, result any) {
	c.run.loop.Post(srcEngine, func() {
		delete(c.opStop, id)
		c.in.CompleteOp(id, reason, result)
		c.afterTask()
	})
}

// opOptions reads an operation's options, a map given as JSON; a key not named is refused.
func opOptions(text string, known ...string) (map[string]any, error) {
	if strings.TrimSpace(text) == "" {
		return nil, nil
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(text), &m); err != nil {
		return nil, fmt.Errorf("options %q: %w", text, tfe.ErrNotSupported)
	}
next:
	for k := range m {
		for _, n := range known {
			if k == n {
				continue next
			}
		}
		return nil, fmt.Errorf("option %s: %w", k, tfe.ErrNotSupported)
	}
	return m, nil
}

func (c *Client) opCapture(r tfe.OpRequest) error {
	m, err := opOptions(r.Options, "accept", "reject")
	if err != nil {
		return err
	}
	o := wsess.CaptureOptions{Timeout: r.Timeout}
	o.Accept, _ = m["accept"].(string)
	o.Reject, _ = m["reject"].(string)
	world := r.World
	if s := c.fg(); world == "" && s != nil {
		world = s.World.Name
	}
	c.quietRead(world, r.Commands, o, func(ls []line.Line, err error) {
		switch {
		case errors.Is(err, wsess.ErrCaptureTimeout):
			c.endOp(r.ID, "timeout", nil)
		case errors.Is(err, wsess.ErrCaptureEnded):
			c.endOp(r.ID, "disconnected", nil)
		case err != nil:
			c.endOp(r.ID, "error", err.Error())
		default:
			out := []any{}
			for _, t := range wsess.CaptureTexts(ls) {
				out = append(out, t)
			}
			c.endOp(r.ID, "", out)
		}
	})
	return nil
}

// oneHost refuses a request to any other host than the one the script was allowed: a redirect
// elsewhere is stopped before it is made.
type oneHost struct{ host string }

func (o oneHost) RoundTrip(r *http.Request) (*http.Response, error) {
	if !strings.EqualFold(r.URL.Hostname(), o.host) {
		return nil, fmt.Errorf("refused: a redirect to %s", r.URL.Hostname())
	}
	return http.DefaultTransport.RoundTrip(r)
}

func (c *Client) opHTTP(r tfe.OpRequest) error {
	m, err := opOptions(r.Options, "method", "headers", "body")
	if err != nil {
		return err
	}
	req := fetch.Request{URL: r.URL, Header: map[string]string{}, MaxSize: 5 << 20}
	req.Method, _ = m["method"].(string)
	if body, ok := m["body"].(string); ok {
		req.Body = []byte(body)
	}
	if h, ok := m["headers"].(map[string]any); ok {
		for k, v := range h {
			req.Header[k] = fmt.Sprint(v)
		}
	}
	first, err := http.NewRequest(http.MethodGet, r.URL, nil)
	if err != nil {
		return err
	}
	// http:// follows the same switch as the scripts' other requests (http.go)
	cl := fetch.New(fetch.Config{CacheDir: filepath.Join(wpmuHome(c.cfg.HomeDir), "cache", "fetch"),
		AllowHTTP: onVar(c.in.Var("cmcp_dev_loopback_http")), UserAgent: "wpmu/" + Version,
		HTTP: &http.Client{Transport: oneHost{first.URL.Hostname()}}})
	ctx, stop := context.WithTimeout(context.Background(), r.Timeout)
	if c.opStop == nil {
		c.opStop = map[int]func(){}
	}
	c.opStop[r.ID] = stop
	core.Async(c.run.loop, srcEngine, func(context.Context) (fetch.Response, error) {
		defer stop()
		return cl.Do(ctx, req, nil)
	}, func(res fetch.Response, err error) {
		if err != nil {
			reason := "error"
			if ctx.Err() == context.DeadlineExceeded {
				reason = "timeout"
			}
			c.endOp(r.ID, reason, err.Error())
			return
		}
		h := map[string]any{}
		for _, x := range res.Headers {
			h[x.Name] = x.Value
		}
		c.endOp(r.ID, "", map[string]any{"status": int64(res.Status), "headers": h, "body": string(res.Body)})
	})
	return nil
}
