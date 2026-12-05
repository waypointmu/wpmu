package client

import (
	"net/http/cookiejar"
	"path/filepath"

	"github.com/itsnotyoutoday/waypointmu/fetch"
	"github.com/itsnotyoutoday/waypointmu/lang/lua"
	"github.com/itsnotyoutoday/waypointmu/perm"
)

// http.go: scripts' web requests (Lua's wpmu.http, Mudlet's getHTTP family) through one
// fetch.Gate: http:// only with %cmcp_dev_loopback_http (as wpmu.fetch), net:<host> from the
// scripts' perm manager (a package asks once per host with the % prompt line; the player's own
// scripts need no grant), the request on a network worker. Each owner keeps a cookie jar for the
// session (waypointmu docs/design/14, "HTTP").

var _ lua.HTTPHost = (*luaHost)(nil)

type httpState struct {
	gate *fetch.Gate
	jars map[perm.Principal]*cookiejar.Jar
	pm   *perm.Manager // when JavaScript is not available: a manager of its own
}

// scriptPerm is the JavaScript stage's perm manager (the one /grants shows), or one of the HTTP
// state's own when this build has no JavaScript.
func (c *Client) scriptPerm(st *httpState) *perm.Manager {
	if js, err := c.jsStageGet(); err == nil && js.pm != nil {
		return js.pm
	}
	if st.pm == nil {
		st.pm = c.newPerm() // scope.go
	}
	return st.pm
}

func (c *Client) httpGate() *fetch.Gate {
	if c.http != nil {
		return c.http.gate
	}
	st := &httpState{jars: map[perm.Principal]*cookiejar.Jar{}}
	st.gate = &fetch.Gate{Loop: c.run.loop, Src: srcEngine, Perm: c.scriptPerm(st), Client: func(p perm.Principal) *fetch.Client {
		k := perm.Principal{Kind: p.Kind, ID: p.ID, World: p.World, Hash: p.Hash}
		jar := st.jars[k]
		if jar == nil {
			jar, _ = cookiejar.New(nil)
			st.jars[k] = jar
		}
		return fetch.New(fetch.Config{CacheDir: filepath.Join(wpmuHome(c.cfg.HomeDir), "cache", "fetch"),
			AllowHTTP: onVar(c.in.Var("cmcp_dev_loopback_http")), UserAgent: "wpmu/" + Version, Jar: jar})
	}}
	c.http = st
	return st.gate
}

// HTTP implements lang/lua.HTTPHost.
func (h *luaHost) HTTP(world, owner string, req fetch.Request, progress func(fetch.Progress), done func(fetch.Response, error)) {
	h.c.httpGate().Do(h.c.principal(world, owner), req, "web requests", progress, done)
}
