package client

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/waypointmu/waypointmu/paths"
	"github.com/waypointmu/waypointmu/pkg"
)

func TestPathsTextListsEveryLayer(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	out := PathsText(home)
	for _, want := range []string{
		"startup files, in the order they run", "/etc/wpmu/common.rc", "/etc/wpmu/tui.rc",
		filepath.Join(home, ".wpmurc"), "the program's own scripts", "packages (the newest version",
		"/usr/local/share/waypointmu/pkgs", "cairn-gtf",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("--paths lacks %q:\n%s", want, out)
		}
	}
	if strings.Index(out, "/etc/wpmu/common.rc") > strings.Index(out, ".wpmurc") {
		t.Error("the administrator's file must be listed before the user's")
	}
}

// A person's own file of the installed library is loaded instead of it, the others still from the library.
func TestOverrideShadowsTheInstalledLibraryFile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("WPMU_HOME", filepath.Join(home, ".wpmu"))
	data := filepath.Join(home, ".wpmu")
	pkgDir := filepath.Join(data, "pkgs", "tf-lib", "5.0.8")
	for name, body := range map[string]string{"stdlib.tf": "/set lib=1\n", "bind.tf": "/set bind=installed\n"} {
		if err := os.MkdirAll(pkgDir, 0o755); err != nil {
			t.Fatal(err)
		}
		os.WriteFile(filepath.Join(pkgDir, name), []byte(body), 0o644)
	}
	l := newLibs(home)
	lf := pkg.LockFile{Schema: 1, Libs: map[string]pkg.LockEntry{"tf-lib": {Version: "5.0.8", Dir: pkgDir}}}
	b := `{"schema":1,"libs":{"tf-lib":{"version":"5.0.8","dir":"` + pkgDir + `"}}}`
	_ = lf
	os.WriteFile(filepath.Join(data, "libs.lock"), []byte(b), 0o644)

	f, ok := l.Find(needFor("tf-lib"))
	if !ok || f.Layer != paths.LayerUser {
		t.Fatalf("find: %+v %v", f, ok)
	}
	dst, err := l.Override("tf-lib", "bind.tf", f)
	if err != nil || dst != filepath.Join(data, "lib", "tf-lib", "bind.tf") {
		t.Fatalf("override: %q %v", dst, err)
	}
	os.WriteFile(dst, []byte("/set bind=mine\n"), 0o644)
	dirs := l.SearchDirs("tf-lib", f)
	if len(dirs) < 2 || dirs[0] != filepath.Dir(dst) || dirs[1] != pkgDir {
		t.Fatalf("search order %v", dirs)
	}
}
