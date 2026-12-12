package client

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallLibsWithNothingToInstallSaysSo(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	var out bytes.Buffer
	if code := InstallLibsMain(Config{HomeDir: home}, []string{filepath.Join(home, "nothing-here")}, &out); code != 1 || !strings.Contains(out.String(), "no library files found") {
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
