package client

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFindLibDir(t *testing.T) {
	root := t.TempDir()
	mk := func(p string) string {
		d := filepath.Join(root, p)
		_ = os.MkdirAll(filepath.Join(d, "tf"), 0o755)
		_ = os.WriteFile(filepath.Join(d, "tf", "stdlib.tf"), nil, 0o644)
		return d
	}
	next := mk("pfx/lib/gtf")
	_ = os.MkdirAll(filepath.Join(root, "pfx", "bin"), 0o755)
	exe := filepath.Join(root, "pfx", "bin", "gtf")
	_ = os.WriteFile(exe, nil, 0o755)
	env := map[string]string{}
	get := func(k string) string { return env[k] }
	if realNext, err := filepath.EvalSymlinks(next); err == nil {
		next = realNext
	}
	if got := findLibDir(exe, "/nonexistent", get); got != next {
		t.Fatalf("next to the binary: %q want %q", got, next)
	}
	over := mk("over")
	env["GTF_LIBDIR"] = over
	if got := findLibDir(exe, "/nonexistent", get); got != over {
		t.Fatalf("GTF_LIBDIR: %q", got)
	}
	env["GTF_LIBDIR"] = filepath.Join(root, "nothing")
	if got := findLibDir(filepath.Join(root, "elsewhere", "gtf"), filepath.Join(root, "nohome"), get); strings.HasPrefix(got, root) {
		t.Fatalf("found a library that is not there: %q", got)
	}
}

// WPMU_LIBDIR wins; the older GTF_LIBDIR is still honoured; lib/wpmu is found before lib/gtf.
func TestFindLibDirNames(t *testing.T) {
	root := t.TempDir()
	mk := func(d string) string {
		_ = os.MkdirAll(filepath.Join(d, "tf"), 0o755)
		_ = os.WriteFile(filepath.Join(d, "tf", "stdlib.tf"), nil, 0o644)
		return d
	}
	a, b := mk(filepath.Join(root, "a")), mk(filepath.Join(root, "b"))
	env := map[string]string{"WPMU_LIBDIR": a, "GTF_LIBDIR": b}
	get := func(k string) string { return env[k] }
	if got := findLibDir("", "", get); got != a {
		t.Fatalf("WPMU_LIBDIR: %q", got)
	}
	delete(env, "WPMU_LIBDIR")
	if got := findLibDir("", "", get); got != b {
		t.Fatalf("GTF_LIBDIR: %q", got)
	}
	delete(env, "GTF_LIBDIR")
	exe := filepath.Join(root, "pfx", "bin", "wpmu")
	old := mk(filepath.Join(root, "pfx", "lib", "gtf"))
	if got := findLibDir(exe, "", get); got != old {
		t.Fatalf("lib/gtf fallback: %q", got)
	}
	cur := mk(filepath.Join(root, "pfx", "lib", "wpmu"))
	if got := findLibDir(exe, "", get); got != cur {
		t.Fatalf("lib/wpmu first: %q", got)
	}
}
