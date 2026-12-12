// SPDX-License-Identifier: GPL-3.0-or-later

package client

// viewscreen.go: the viewscreen widget of a GMCP+ screen. A package draws it by opening a window
// (role "viewscreen") of a 3D view (a mud3d node: the camera and the objects about the ship); the
// engine places everything and names a picture of it (waypointmu ui/mud3d, SCENE.md). The picture
// is drawn by the engine's software renderer, so it is made on a worker, never on the loop that is
// drawing the screen, and the last one stays up until the next is ready.

import (
	"bytes"
	"image"
	"image/png"
	"strconv"
	"strings"
	"sync"

	"github.com/waypointmu/waypointmu/ui"
	"github.com/waypointmu/waypointmu/ui/mud3d"
	"github.com/waypointmu/waypointmu/ui/wm"
)

const (
	viewscreenMin = 160  // the narrowest picture asked for, in pixels
	viewscreenMax = 1280 // and the widest
	viewscreenQ   = 32   // widths are rounded up to this, so a small change of room is not a new picture
)

// viewscreenFeed keeps the pictures of one screen's viewscreens.
type viewscreenFeed struct {
	c *Client

	mu     sync.Mutex
	pics   map[string]*viewscreenPic // by the picture's name without its width
	subs   map[*ui.Trees]func()      // the trees being followed, to draw again when a view changes
	serial uint64
	gen    uint64 // updates of the trees followed
}

type viewscreenPic struct {
	name   string // asked for, with its width
	img    image.Image
	id     uint64
	busy   bool
	asked  string // the latest name asked for
	failed string // a name that could not be drawn: not asked again
}

func newViewscreenFeed(c *Client) *viewscreenFeed {
	return &viewscreenFeed{c: c, pics: map[string]*viewscreenPic{}, subs: map[*ui.Trees]func(){}}
}

// stamp changes when a picture is made or a view changes: the screen is drawn again from it.
func (f *viewscreenFeed) stamp() string {
	if f == nil {
		return ""
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return strconv.FormatUint(f.serial, 10) + "." + strconv.FormatUint(f.gen, 10)
}

// scenePicture is the engine's picture name of the 3D view a package of hosts shows in its viewscreen
// window, "" when there is none. It reads the window model, so it runs on the loop.
func (c *Client) scenePicture(world string, hosts []string) (string, *wm.WM) {
	if c.js == nil {
		return "", nil
	}
	m := c.mudletWM(world)
	if m == nil {
		return "", nil
	}
	for _, win := range m.Windows("") {
		if !win.Hosted() || win.Hidden {
			continue
		}
		ok := false
		for _, h := range hosts {
			if string(win.Owner) == "pkg:"+h {
				ok = true
			}
		}
		if !ok {
			continue
		}
		id, has := m.WindowTree(win.Spec.ID)
		if !has {
			continue
		}
		ts, has := m.Trees().Tree(id)
		if !has || ts.Root == nil {
			continue
		}
		name := ""
		var walk func(n *ui.Node)
		walk = func(n *ui.Node) {
			if n == nil || name != "" {
				return
			}
			if n.Widget == "mud3d" {
				if s, _ := n.Props["picture"].(string); s != "" {
					name = s
					return
				}
			}
			for _, k := range n.Children {
				walk(k)
			}
		}
		walk(ts.Root)
		if name != "" {
			return name, m
		}
	}
	return "", m
}

// follow draws the screen again when a view of the window model changes.
func (f *viewscreenFeed) follow(m *wm.WM) {
	if m == nil {
		return
	}
	t := m.Trees()
	f.mu.Lock()
	_, have := f.subs[t]
	f.mu.Unlock()
	if have {
		return
	}
	cancel := t.Subscribe(func(ui.Update) {
		f.mu.Lock()
		f.gen++
		f.mu.Unlock()
		f.c.scheduleRender()
	})
	f.mu.Lock()
	f.subs[t] = cancel
	f.mu.Unlock()
}

// close stops following.
func (f *viewscreenFeed) close() {
	if f == nil {
		return
	}
	f.mu.Lock()
	subs := f.subs
	f.subs = map[*ui.Trees]func(){}
	f.mu.Unlock()
	for _, cancel := range subs {
		cancel()
	}
}

// picture is what the viewscreen shows now, for a box of about w pixels: the latest finished picture,
// while the one for the present view is made.
func (f *viewscreenFeed) picture(world string, hosts []string, w, _ int) (image.Image, uint64) {
	name, m := f.c.scenePicture(world, hosts)
	f.follow(m)
	if name == "" {
		return nil, 0
	}
	w = min(max((w+viewscreenQ-1)/viewscreenQ*viewscreenQ, viewscreenMin), viewscreenMax)
	ask := name + "&w=" + strconv.Itoa(w)
	slot := hosts2key(hosts)
	f.mu.Lock()
	defer f.mu.Unlock()
	p := f.pics[slot]
	if p == nil {
		p = &viewscreenPic{}
		f.pics[slot] = p
	}
	if p.name != ask && p.failed != ask {
		p.asked = ask
		if !p.busy {
			p.busy = true
			go f.make(slot, p)
		}
	}
	return p.img, p.id
}

func hosts2key(hosts []string) string { return strings.Join(hosts, "\x00") }

// make draws pictures until the one asked for is the one drawn.
func (f *viewscreenFeed) make(slot string, p *viewscreenPic) {
	for {
		f.mu.Lock()
		ask := p.asked
		if ask == p.name || ask == p.failed {
			p.busy = false
			f.mu.Unlock()
			return
		}
		f.mu.Unlock()
		img := drawScenePicture(ask)
		f.mu.Lock()
		if img != nil {
			p.name, p.img = ask, img
			f.serial++
			p.id = f.serial
		} else {
			p.failed = ask
		}
		f.mu.Unlock()
		f.c.scheduleRender()
	}
}

// drawScenePicture is the engine's picture of a name: a PNG, nil when it cannot be drawn.
func drawScenePicture(name string) (img image.Image) {
	defer func() {
		if recover() != nil {
			img = nil
		}
	}()
	b, err := mud3d.Shared.Request(name)
	if err != nil {
		return nil
	}
	im, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return nil
	}
	return im
}

// gpViewscreen is what a screen's viewscreens draw from, nil where the terminal paints no pixels.
func (c *Client) gpViewscreen(s *Session, v *gpView) func(hosts []string, w, h int) (image.Image, uint64) {
	if v.vs == nil {
		v.vs = newViewscreenFeed(c)
	}
	world := s.scriptWorld()
	return func(hosts []string, w, h int) (image.Image, uint64) { return v.vs.picture(world, hosts, w, h) }
}
