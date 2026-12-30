// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/waypointmu/waypointmu/lang/tf/boot"
	"github.com/waypointmu/waypointmu/pkg"
)

// The pinned library copies in testdata (used by the tests, the compatibility gate, `make run` and
// release archives) must be exactly the signed releases: every file in the release's manifest, same
// bytes, and nothing else. Each release the copy matches is one libNeeds accepts.
func TestPinnedLibsMatchReleases(t *testing.T) {
	pinned := map[string]string{boot.LibID: "0.1.0", helpLibID: helpMinVersion, mudletLuaID: "5.1.2"}
	for _, n := range libNeeds {
		ver, ok := pinned[n.ID]
		if !ok {
			t.Errorf("%s has no pinned copy", n.ID)
			continue
		}
		r, _ := pkg.ParseRange(n.Range)
		if v, _ := pkg.ParseVersion(ver); !r.Allows(v) {
			t.Errorf("%s %s is outside libNeeds' %s", n.ID, ver, n.Range)
		}
		t.Run(n.ID, func(t *testing.T) { checkPinned(t, n.ID, ver) })
	}
}

// pinnedManifest is the list of files of the release a testdata copy was taken from.
type pinnedManifest struct {
	ID      string `json:"id"`
	Version string `json:"version"`
	Kind    string `json:"kind"`
	Files   []struct {
		Path   string `json:"path"`
		SHA256 string `json:"sha256"`
	} `json:"files"`
}

func checkPinned(t *testing.T, id, ver string) {
	var m pinnedManifest
	b, err := os.ReadFile("../../testdata/libs/" + id + "-" + ver + ".manifest.json")
	if err != nil || json.Unmarshal(b, &m) != nil {
		t.Fatal("manifest", err)
	}
	if m.ID != id || m.Version != ver || (m.Kind != "library" && m.Kind != "doc") {
		t.Fatalf("manifest is %s %s %s", m.ID, m.Version, m.Kind)
	}
	dir := filepath.Join("../../testdata/libs", id)
	listed := map[string]bool{}
	for _, f := range m.Files {
		listed[f.Path] = true
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(f.Path)))
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(data)
		if hex.EncodeToString(sum[:]) != f.SHA256 {
			t.Errorf("%s differs from the release", f.Path)
		}
	}
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		if rel = filepath.ToSlash(rel); !listed[rel] {
			t.Errorf("%s is not in the release", rel)
		}
		return nil
	})
}

func TestStdLibDirOrder(t *testing.T) {
	home := t.TempDir()
	t.Setenv("WPMU_HOME", "")
	t.Setenv("TFLIBDIR", "/from/a/tinyfugue") // another program's: ignored
	d := stdLibDir(Config{HomeDir: home})
	if !strings.HasPrefix(d, home) || !fileExists(filepath.Join(d, "stdlib.tf")) {
		t.Fatalf("the program's own library is not written under the data folder: %q", d)
	}
	if d := stdLibDir(Config{HomeDir: home, LibDir: "/from/flag"}); d != "/from/flag" {
		t.Fatalf("-L ignored: %q", d)
	}
}

func TestFetchLibsUsage(t *testing.T) {
	var out bytes.Buffer
	if FetchLibsMain([]string{"--bogus"}, strings.NewReader(""), &out) != 2 || !strings.Contains(out.String(), "usage") {
		t.Fatal(out.String())
	}
}
