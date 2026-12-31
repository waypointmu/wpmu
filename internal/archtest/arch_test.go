// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

// Package archtest enforces the directory/import structure documented in
// docs/ARCHITECTURE.md by parsing every package's imports.
package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const mod = "github.com/waypointmu/wpmu"
const engine = "github.com/waypointmu/waypointmu/tfe"

// core is the shared WaypointMU engine module (its net/... connection stack lives there now).
const core = "github.com/waypointmu/waypointmu"

// rule says which internal packages (by prefix, relative to the module) a
// package group may import, and whether it may import the engine module.
type rule struct {
	prefix string   // package directory prefix this applies to
	allow  []string // allowed module-relative import prefixes (self always allowed)
	engine bool
	core   bool // may import the waypointmu module
	// coreOnly are the only packages of the waypointmu module (relative to it) a package without core may import: a narrow door
	// for a package that shares one piece of the engine's design, where core would open the whole module.
	coreOnly []string
}

var rules = []rule{
	{prefix: ".", allow: nil}, // version.go: the VERSION file, nothing else
	{prefix: "cmd/wpmu", allow: []string{"internal/client"}},
	{prefix: "cmd/vtdump", allow: []string{"internal/ui/vt"}},
	{prefix: "cmd/helpwiki", allow: []string{"help"}}, // builds the GitHub wiki pages from the help topics
	{prefix: "internal/client", allow: []string{"internal/ui", "internal/layout", "internal/gpcell", "internal/cellpix", "internal/update", "internal/handoff", "internal/squatter", "internal/online", "internal/detach", "internal/keyname", "internal/raster", "internal/relay", "internal/registry", "internal/readerfilter", "help"}, engine: true, core: true},
	{prefix: "internal/gpcell", allow: []string{"internal/ui", "internal/layout", "internal/svgpix", "internal/cellpix"}, core: true}, // GMCP+ screens in cells: no terminal I/O
	{prefix: "internal/svgpix", allow: nil},                                      // package art (SVG) into pixels
	{prefix: "internal/cellpix", allow: []string{"internal/svgpix"}, core: true}, // pixels into block characters
	{prefix: "internal/handoff", allow: nil},
	{prefix: "internal/keyname", allow: nil},              // names of terminal key sequences
	{prefix: "internal/raster", allow: nil},               // vector sprites into pixels and cells (/sprite)
	{prefix: "internal/detach", allow: nil},               // the doorway, its socket and who may use it; no wpmu package, no engine
	{prefix: "internal/squatter", allow: nil, core: true}, // the squatter daemon glue: no wpmu package, no engine; the protocol is waypointmu/swp; only internal/client imports it
	// Waypoint Online: sign-in and the account's relay list; only internal/client imports it, and of the waypointmu module only swp/account
	{prefix: "internal/online", allow: nil, coreOnly: []string{"swp/account"}},
	{prefix: "internal/registry", allow: nil}, // the session set and world index: generic, no wpmu package, no engine; only internal/client imports it
	// the public relay: no wpmu package, no engine; only internal/client imports it. Its control of a player's windows is waypointmu's
	// own state machine and wire (the lock the single-user relay uses too, docs/design/38), so it imports exactly head, head/control
	// and swp/proto from the waypointmu module and nothing else of it.
	{prefix: "internal/relay", allow: nil, coreOnly: []string{"head", "head/control", "net/route", "swp/proto"}},
	{prefix: "internal/readerfilter", allow: nil}, // what a screen reader is told: plain-text rules over one line; no wpmu package, no engine
	{prefix: "internal/ui", allow: []string{"internal/layout", "internal/readerfilter"}},
	{prefix: "internal/layout", allow: nil, core: true}, // colour reduction comes from waypointmu/display
	{prefix: "internal/update", allow: nil},             // releases, checksums, replacing the binary and library; no gtf imports
	{prefix: "help", allow: nil},                        // gtf's own documentation: Markdown topics, the /help renderer and the wiki generator; no gtf package, no engine
}

func moduleRoot(t *testing.T) string {
	d, _ := os.Getwd()
	for {
		if _, err := os.Stat(filepath.Join(d, "go.mod")); err == nil {
			return d
		}
		n := filepath.Dir(d)
		if n == d {
			t.Fatal("no go.mod")
		}
		d = n
	}
}

func match(dir, prefix string) bool { return dir == prefix || strings.HasPrefix(dir, prefix+"/") }

func TestImportDirections(t *testing.T) {
	root := moduleRoot(t)
	checked := 0
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			n := d.Name()
			if n == ".git" || n == "node_modules" || strings.HasPrefix(n, "_") || (n == ".claude") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") {
			return nil
		}
		rel, _ := filepath.Rel(root, filepath.Dir(p))
		rel = filepath.ToSlash(rel)
		if strings.HasPrefix(rel, "internal/archtest") {
			return nil
		}
		var r *rule
		for i := range rules {
			if match(rel, rules[i].prefix) {
				r = &rules[i]
				break
			}
		}
		f, err := parser.ParseFile(token.NewFileSet(), p, nil, parser.ImportsOnly)
		if err != nil {
			t.Errorf("%s: %v", p, err)
			return nil
		}
		if r == nil {
			t.Errorf("%s: package directory %q is not in the documented structure (docs/ARCHITECTURE.md)", p, rel)
			return nil
		}
		checked++
		for _, im := range f.Imports {
			path, _ := strconv.Unquote(im.Path.Value)
			switch {
			case path == engine || strings.HasPrefix(path, engine+"/"):
				if !r.engine {
					t.Errorf("%s imports the engine (%s); only internal/client may", p, path)
				}
			case path == core+"/help" || strings.HasPrefix(path, core+"/help/"):
				// the help topics: a module of their own (waypointmu ADR-0003), not the engine; anything may read them
			case path == core+"/emoji":
				// the emoji table and its width measure: data and pure functions, like the help; the
				// screen code measures emoji with it (waypointmu docs/design/18, A4)
			case path == core || strings.HasPrefix(path, core+"/"):
				if !r.core && !slices.Contains(r.coreOnly, strings.TrimPrefix(path, core+"/")) {
					t.Errorf("%s imports the waypointmu module (%s); only internal/client, internal/squatter and internal/layout may", p, path)
				}
			case strings.HasPrefix(path, mod+"/"):
				target := strings.TrimPrefix(path, mod+"/")
				ok := match(target, r.prefix)
				for _, a := range r.allow {
					if match(target, a) {
						ok = true
					}
				}
				if !ok {
					t.Errorf("%s (%s) must not import %s", p, rel, target)
				}
			}
		}
		return nil
	})
	if checked == 0 {
		t.Fatal("no packages checked")
	}
}

// The batch runner lives in the engine; cmd/wpmu must stay a thin main.
func TestCmdIsThin(t *testing.T) {
	root := moduleRoot(t)
	b, err := os.ReadFile(filepath.Join(root, "cmd/wpmu/main.go"))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(b), "\n"); n > 80 {
		t.Errorf("cmd/wpmu/main.go has %d lines; keep logic in internal/client", n)
	}
}

// registryHome lists the files that may hold the session set itself; everything else in
// internal/client reaches sessions, their order, the foreground and the screens through the
// registry's wrappers (docs/design 36: nothing outside the registry reads the old maps).
var registryHome = map[string]bool{
	"internal/client/registry.go": true,
}

// TestNoDirectSessionMaps fails when code in internal/client outside registryHome (and outside
// tests) declares a map or slice of sessions or screens in a struct, reaches the registry value
// directly, or reads Client.sessions, .order, .fg or .wscreens as fields: the old maps are gone and
// stay gone.
func TestNoDirectSessionMaps(t *testing.T) {
	root := moduleRoot(t)
	dir := filepath.Join(root, "internal/client")
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	typeText := func(e ast.Expr) string {
		switch x := e.(type) {
		case *ast.MapType:
			if k, ok := x.Key.(*ast.Ident); ok && k.Name == "string" {
				return "map[string]" + exprText(x.Value)
			}
		case *ast.ArrayType:
			if x.Len == nil {
				return "[]" + exprText(x.Elt)
			}
		}
		return ""
	}
	for _, e := range ents {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		rel := "internal/client/" + name
		f, err := parser.ParseFile(token.NewFileSet(), filepath.Join(dir, name), nil, 0)
		if err != nil {
			t.Errorf("%s: %v", rel, err)
			continue
		}
		checked++
		if registryHome[rel] {
			continue
		}
		calls := map[*ast.SelectorExpr]bool{}
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.CallExpr:
				if se, ok := x.Fun.(*ast.SelectorExpr); ok {
					calls[se] = true
				}
			case *ast.StructType:
				for _, fl := range x.Fields.List {
					switch typeText(fl.Type) {
					case "map[string]*Session", "[]*Session", "map[string]*ui.Screen":
						t.Errorf("%s: a struct field holds %s; the session set belongs to the registry (internal/registry, client/registry.go)", rel, typeText(fl.Type))
					}
				}
			case *ast.SelectorExpr:
				if calls[x] {
					return true
				}
				recv := false
				switch r := x.X.(type) {
				case *ast.Ident:
					recv = r.Name == "c" || r.Name == "hc"
				case *ast.SelectorExpr:
					recv = r.Sel.Name == "c"
				}
				switch {
				case x.Sel.Name == "regs":
					t.Errorf("%s: reaches the registry value directly; use c.reg()", rel)
				case recv && (x.Sel.Name == "sessions" || x.Sel.Name == "order" || x.Sel.Name == "fg" || x.Sel.Name == "wscreens"):
					t.Errorf("%s: reads the old %s field; use the registry (c.sess, c.order(), c.fg(), c.wscreen)", rel, x.Sel.Name)
				}
			}
			return true
		})
	}
	if checked == 0 {
		t.Fatal("no files checked")
	}
}

func exprText(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.StarExpr:
		return "*" + exprText(x.X)
	case *ast.Ident:
		return x.Name
	case *ast.SelectorExpr:
		return exprText(x.X) + "." + x.Sel.Name
	}
	return "?"
}
