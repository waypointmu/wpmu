package client

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/waypointmu/gmcpkg"
	"github.com/waypointmu/waypointmu/pkg"
	"github.com/waypointmu/waypointmu/pkg/stdtest"
)

func TestInstallLibsWithNothingToInstallSaysSo(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	var out bytes.Buffer
	if code := InstallLibsMain(Config{HomeDir: home}, []string{filepath.Join(home, "nothing-here")}, &out); code != 1 || !strings.Contains(out.String(), "no package files found") {
		t.Fatalf("%d %q", code, out.String())
	}
	// a file that is not a package is not mistaken for one
	junk := filepath.Join(home, "x.mudcpk")
	os.WriteFile(junk, []byte("not a package"), 0o644)
	out.Reset()
	if code := InstallLibsMain(Config{HomeDir: home}, []string{junk}, &out); code != 1 {
		t.Fatalf("%d %q", code, out.String())
	}
}

// An installer hands over every file the person chose; the one for the desktop client goes in with the
// libraries wpmu uses. wpmu is a WaypointMU client too (libs.go), so its view lists both.
func TestInstallLibsTakesAnyPlatform(t *testing.T) {
	t.Setenv("WPMU_REPOSITORY", "")
	t.Setenv("WPMU_REPOSITORY_ROOT", "")
	t.Setenv("WPMU_HOME", "")
	repo := stdtest.New(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	data := wpmuHome(home)
	if err := os.MkdirAll(data, 0o755); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(repo.DataDir(), pkg.RepositoryFile))
	if err := os.WriteFile(filepath.Join(data, pkg.RepositoryFile), b, 0o644); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	put := func(name string, archive []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, archive, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	lib := put("tf-lib.mudcpk", repo.Archive(`{"format":1,"id":"c/waypointmu/tf-lib","kind":"library","version":"5.0.8","title":"tf",
		"targets":[{"platform":"waypointmu-engine","versions":"*","sandbox":"none"},{"platform":"waypointmu-client","versions":"*","sandbox":"none"}],
		"provides":[{"id":"tf-lib","lang":"tf","module":"stdlib.tf","version":"5.0.8"}]}`, map[string]string{"stdlib.tf": "/def v = 1\n"}))
	editor := put("editor.mudcpk", repo.Archive(`{"format":1,"id":"c/waypointmu/object-editor-client","kind":"library","version":"1.1.5","title":"editor",
		"targets":[{"platform":"waypointmu-client","versions":"*","sandbox":"enforced"}],
		"provides":[{"id":"editor","lang":"lua","module":"e.lua","version":"1.1.5"}]}`, map[string]string{"e.lua": "return 1\n"}))
	var out bytes.Buffer
	if code := InstallLibsMain(Config{HomeDir: home}, []string{lib, editor}, &out); code != 0 || strings.Count(out.String(), "installed") != 2 {
		t.Fatalf("%d %q", code, out.String())
	}
	idx, _ := gmcpkg.ReadShared(data)
	if len(idx.Packages) != 2 {
		t.Fatalf("%+v", idx)
	}
	lf, _ := newLibs(home).Lock()
	if len(lf.Libs) != 2 || lf.Libs["tf-lib"].Version != "5.0.8" {
		t.Fatalf("wpmu's libraries: %+v", lf.Libs)
	}
	out.Reset()
	if code := InstallLibsMain(Config{HomeDir: home}, []string{lib, editor}, &out); code != 0 || !strings.Contains(out.String(), "already installed") {
		t.Fatalf("%d %q", code, out.String())
	}
}

func TestUninstallLibsRemoves(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("WPMU_HOME", "")
	data := wpmuHome(home)
	dir := filepath.Join(data, "pkgs", "tf-lib", "5.0.8")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if code := UninstallLibsMain(Config{HomeDir: home}, nil, &out); code != 2 {
		t.Fatalf("%d", code)
	}
	if code := UninstallLibsMain(Config{HomeDir: home}, []string{"tf-lib"}, &out); code != 0 || !strings.Contains(out.String(), "removed tf-lib") {
		t.Fatalf("%d %q", code, out.String())
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("still there")
	}
}
