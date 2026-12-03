// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/itsnotyoutoday/waypointmu/pkg"
)

// The pinned tf-lib copy in testdata (used by the tests, the compatibility gate and release
// archives) must be exactly the signed tf-lib 5.0.8 release: every file in its manifest, same bytes.
func TestPinnedTFLibMatchesRelease(t *testing.T) {
	var m pkg.WPKManifest
	b, err := os.ReadFile("../../testdata/libs/tf-lib-5.0.8.manifest.json")
	if err != nil || json.Unmarshal(b, &m) != nil {
		t.Fatal("manifest", err)
	}
	if m.ID != "tf-lib" || m.Version != "5.0.8" {
		t.Fatalf("manifest is %s %s", m.ID, m.Version)
	}
	listed := map[string]bool{}
	for _, f := range m.Files {
		listed[f.Path] = true
		data, err := os.ReadFile(filepath.Join("../../testdata/libs/tf-lib", filepath.FromSlash(f.Path)))
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(data)
		if hex.EncodeToString(sum[:]) != f.SHA256 {
			t.Errorf("%s differs from the release", f.Path)
		}
	}
	entries, _ := os.ReadDir("../../testdata/libs/tf-lib")
	for _, e := range entries {
		// local.tf is the site's own file, which TinyFugue's installer creates empty; it is not part of the release
		if !listed[e.Name()] && e.Name() != "local.tf" {
			t.Errorf("%s is not in the release", e.Name())
		}
	}
}

func TestFindTFLibOrder(t *testing.T) {
	home := t.TempDir()
	t.Setenv("TFLIBDIR", "")
	if d := findTFLib(Config{HomeDir: home}); d != "" && !strings.HasPrefix(d, "/usr") {
		// an installed library next to the test binary or under /usr would also count; a fresh home has none
		t.Fatalf("found %q with nothing installed", d)
	}
	t.Setenv("TFLIBDIR", "/from/env")
	if d := findTFLib(Config{HomeDir: home}); d != "/from/env" {
		t.Fatalf("TFLIBDIR ignored: %q", d)
	}
	if d := findTFLib(Config{HomeDir: home, LibDir: "/from/flag"}); d != "/from/flag" {
		t.Fatalf("-L ignored: %q", d)
	}
}

func TestFetchLibsUsage(t *testing.T) {
	var out bytes.Buffer
	if FetchLibsMain([]string{"--bogus"}, strings.NewReader(""), &out) != 2 || !strings.Contains(out.String(), "usage") {
		t.Fatal(out.String())
	}
}

// Without tf-lib the client starts and says so.
func TestMissingLibraryNotice(t *testing.T) {
	t.Setenv("TFLIBDIR", "")
	c, scr, _ := newTestClient(t)
	waitScreen(t, c, scr, "tf-lib) is not installed")
}
