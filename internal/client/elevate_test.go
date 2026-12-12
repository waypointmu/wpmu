//go:build unix

package client

import (
	"errors"
	"os"
	osexec "os/exec"
	"strings"
	"testing"
)

func lp(have ...string) func(string) (string, error) {
	return func(n string) (string, error) {
		for _, h := range have {
			if h == n {
				return "/usr/bin/" + n, nil
			}
		}
		return "", errors.New("not found")
	}
}

// A binary the user can change must never be run as root.
func TestRootOwnedRefusesAUserWritableProgram(t *testing.T) {
	d := t.TempDir()
	p := d + "/wpmu"
	if err := os.WriteFile(p, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if os.Getuid() != 0 {
		if err := rootOwned(p); err == nil || !strings.Contains(err.Error(), "not owned by root") {
			t.Fatalf("a user-owned program was accepted: %v", err)
		}
		if _, err := elevationCommand(p, []string{"--update"}, true, false, lp("sudo")); err == nil || !strings.Contains(err.Error(), "must not run as root") {
			t.Fatalf("elevationCommand accepted it: %v", err)
		}
	}
	// /bin/sh is root's and not writable by others, as an installed wpmu would be
	if _, err := osexec.LookPath("sh"); err == nil {
		if err := rootOwned("/bin/sh"); err != nil && !strings.Contains(err.Error(), "changed by others") {
			t.Logf("/bin/sh: %v (platform specific)", err)
		}
	}
}

func TestElevationCommandChoosesTheHelperAndCleansTheEnvironment(t *testing.T) {
	sh := "/bin/sh"
	if rootOwned(sh) != nil {
		t.Skip("no root-owned program to test with on this system")
	}
	argv, err := elevationCommand(sh, []string{"--update", "-y"}, true, false, lp("sudo", "pkexec"))
	if err != nil || argv[0] != "/usr/bin/sudo" || argv[1] != "-H" {
		t.Fatalf("terminal: %v %v", argv, err)
	}
	joined := strings.Join(argv, " ")
	if !strings.Contains(joined, "/usr/bin/env -i PATH=") || !strings.HasSuffix(joined, sh+" --update -y") {
		t.Fatalf("the environment is not cleaned: %s", joined)
	}
	argv, err = elevationCommand(sh, nil, false, true, lp("sudo", "pkexec"))
	if err != nil || argv[0] != "/usr/bin/pkexec" {
		t.Fatalf("desktop: %v %v", argv, err)
	}
	if _, err := elevationCommand(sh, nil, false, false, lp("sudo", "pkexec")); err == nil {
		t.Fatal("no terminal and no desktop: there is no one to ask")
	}
	if _, err := elevationCommand(sh, nil, true, false, lp()); err == nil {
		t.Fatal("no helper installed")
	}
}
