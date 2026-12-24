// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

// Anonymous suggestions for the World Catalog, with relay_auth=jwt: <bridge>?suggest=1. A visitor who is
// not signed in sends one message,
//
//	{"type":"catalog_suggest","captcha":"<Turnstile answer>","entry":{...the world...}}
//
// and is answered with {"ok":true} or {"ok":false,"error":"..."} and the socket is closed. The relay checks
// the CAPTCHA exactly as for a guest pass (it is always required here, even where guests are let in without
// one), then hands the entry to the platform through the operator's "suggest" map with a hash of the
// visitor's address, never the address. Everything else (whether suggestions are open at all, limits,
// address checks, duplicates) is the platform's to decide, and the relay passes its answer on. With no
// suggest map declared the answer is a plain no.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"time"

	"github.com/coder/websocket"
)

const maxSuggestBytes = 16 << 10

type suggestMessage struct {
	Type    string          `json:"type"`
	Captcha string          `json:"captcha"`
	Entry   json.RawMessage `json:"entry"`
}

func (b *Bridge) serveSuggest(w http.ResponseWriter, r *http.Request, ip string) {
	if !b.fromSite(r) {
		http.Error(w, "forbidden origin", http.StatusForbidden)
		return
	}
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: b.cfg.Subprotocols, OriginPatterns: b.originPatterns()})
	if err != nil {
		return
	}
	defer conn.CloseNow()
	rctx, cancel := context.WithTimeout(r.Context(), authWait)
	conn.SetReadLimit(maxSuggestBytes)
	typ, p, err := conn.Read(rctx)
	cancel()
	if err != nil || typ != websocket.MessageText {
		_ = conn.Close(StatusSignIn, "send a catalog_suggest message")
		return
	}
	var msg suggestMessage
	if json.Unmarshal(p, &msg) != nil || msg.Type != "catalog_suggest" {
		_ = conn.Close(StatusSignIn, "send a catalog_suggest message")
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), lookupWait+mapTimeout)
	defer cancel()
	ok, why := b.suggest(ctx, msg, ip)
	answer := map[string]any{"ok": ok}
	if !ok {
		answer["error"] = why
	}
	out, _ := json.Marshal(answer)
	wctx, wcancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer wcancel()
	if conn.Write(wctx, websocket.MessageText, out) == nil {
		_ = conn.Close(websocket.StatusNormalClosure, "")
	}
}

// suggest runs the checks and the platform call; why is shown to the visitor when it did not work.
func (b *Bridge) suggest(ctx context.Context, msg suggestMessage, ip string) (bool, string) {
	if no := b.banned("", ip); no != nil {
		return false, no.msg
	}
	m := b.roleMap("suggest")
	if m == nil {
		return false, "this site does not take suggestions here"
	}
	var entry map[string]any
	if json.Unmarshal(msg.Entry, &entry) != nil || len(entry) == 0 {
		return false, "the suggestion could not be read"
	}
	if b.cfg.CaptchaSecret == "" {
		b.log.Warn("relay: suggestions need " + VarCaptchaKey + ", which is not set")
		return false, "suggestions are not available right now; try again later"
	}
	if msg.Captcha == "" {
		return false, "the check that you are not a bot did not run; reload the page"
	}
	passed, err := b.verifyCaptcha(ctx, msg.Captcha, ip)
	if err != nil {
		b.log.Warn("relay: the CAPTCHA could not be verified", "err", err)
		return false, "the check could not be made right now; try again shortly"
	}
	if !passed {
		return false, "the check that you are not a bot did not pass; reload the page"
	}
	sum := sha256.Sum256([]byte(ip))
	rec, err := m.Call(ctx, Record{"entry": entry, "client": hex.EncodeToString(sum[:])}, nil)
	if err != nil {
		if he, isHTTP := err.(*HTTPStatusError); isHTTP {
			// A PostgREST refusal carries the platform's own words: {"message":"..."}.
			if say := platformMessage(he.Body, ""); say != "" {
				return false, clip(say, 200)
			}
		}
		b.log.Warn("relay: a catalog suggestion could not be sent to the platform", "err", err)
		return false, "the suggestion could not be saved right now; try again later"
	}
	if !rec.Bool("ok") {
		return false, clip(platformMessage("", rec.Text("error")), 200)
	}
	return true, ""
}
