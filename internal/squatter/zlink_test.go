package squatter

import (
	"context"
	"crypto/ed25519"
	"strings"
	"testing"
	"time"

	"github.com/waypointmu/waypointmu/swp/auth"
	"github.com/waypointmu/waypointmu/swp/proto"
	"github.com/waypointmu/waypointmu/swp/wire"
)

func TestZlinkVariableDefaultsOff(t *testing.T) {
	c, w := ConfigFromVars(vars(nil), "/h")
	if len(w) != 0 || c.Zlink {
		t.Fatalf("default: %+v %v", c, w)
	}
	c, w = ConfigFromVars(vars(map[string]string{VarZlink: "on"}), "/h")
	if len(w) != 0 || !c.Zlink {
		t.Fatalf("on: %+v %v", c, w)
	}
}

func zdial(r *rig, zlink bool) *wire.Client {
	r.t.Helper()
	key, _ := auth.GenerateKey()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := r.enrol(ed25519.PrivateKey(key), r.pair("operator"), "z"); err != nil {
		r.t.Fatal(err)
	}
	c, err := wire.Dial(ctx, r.url, wire.ClientOptions{Key: ed25519.PrivateKey(key), DeviceName: "z",
		PinnedFingerprint: r.fp, ExpectKind: proto.KindTFSquatterd, InsecureLoopback: !r.cfg.TLS, Zlink: zlink})
	if err != nil {
		r.t.Fatal(err)
	}
	r.t.Cleanup(func() { c.Close() })
	return c
}

func TestZlinkOnlyWhenBothAskAndReplayIsIntact(t *testing.T) {
	long := strings.Repeat("The shuttle to deck 4 departs in 12 minutes. ", 12)
	for _, on := range []bool{false, true} {
		r := newRig(t, func(c *Config) { c.Zlink = on })
		id := r.open("mud")
		for i := 0; i < 30; i++ {
			r.line(id, proto.KindGame, long+string(rune('a'+i%26)))
		}
		plainPeer := zdial(r, false)
		zPeer := zdial(r, true)
		if plainPeer.HasZlink() || zPeer.HasZlink() != on {
			t.Fatalf("on=%v: plain %v z %v", on, plainPeer.HasZlink(), zPeer.HasZlink())
		}
		for _, c := range []*wire.Client{plainPeer, zPeer} {
			if err := c.Attach(tctx(t), id, nil, 0); err != nil {
				t.Fatal(err)
			}
			got := linesOf(collect(t, c, isBacklogDone))
			if len(got) != 30 || got[0] != "game:"+long+"a" || got[29] != "game:"+long+string(rune('a'+29%26)) {
				t.Fatalf("on=%v: replay of %d lines differs", on, len(got))
			}
			if c.LastSeq(id) != 30 {
				t.Fatalf("seq counts game lines, got %d", c.LastSeq(id))
			}
		}
	}
}
