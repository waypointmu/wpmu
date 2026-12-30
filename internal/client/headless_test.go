// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package client

import (
	"context"
	"os"
	osexec "os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/waypointmu/waypointmu/swp/auth"
	"github.com/waypointmu/waypointmu/swp/proto"
	"github.com/waypointmu/waypointmu/swp/wire"
)

// `wpmu --headless` as a real process: no terminal, the -f<file> script turns the squatter on, an
// SWP client pairs and attaches, and SIGTERM stops it cleanly.
func TestHeadlessSquatterAcceptsAClient(t *testing.T) {
	home := t.TempDir()
	sqdir := filepath.Join(home, "sq")
	// pairing codes are never printed to logs, so the test makes its own code in the state directory
	as, err := auth.Open(sqdir)
	if err != nil {
		t.Fatal(err)
	}
	code, _, err := as.NewPairingRole(10*time.Minute, "owner")
	if err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(home, "squat.tf")
	os.WriteFile(script, []byte(strings.Join([]string{
		"/set squatter_port=0",
		"/set squatter_bind=127.0.0.1",
		"/set squatter_dir=" + sqdir,
		"/set squatter_name=headlesstest",
		"/set squatter=on",
		"/repeat -1 10 /echo SQUATTER %{squatter_addr} %{squatter_fingerprint}",
	}, "\n")+"\n"), 0o600)
	cmd := osexec.Command(os.Args[0], "-test.run=^$")
	cmd.Env = append(os.Environ(), "GTF_TEST_HELPER=headless", "HOME="+home, "GTF_TEST_ARGS=--headless -n -f"+script)
	if err := cmd.Start(); err != nil { // no terminal: stdin, stdout and stderr are not ttys
		t.Fatal(err)
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	t.Cleanup(func() { cmd.Process.Kill() })

	out := filepath.Join(home, ".wpmu", "logs", "output.log")
	sqRe := regexp.MustCompile(`SQUATTER (\S+) (\S+)`)
	var fp, url string
	deadline := time.Now().Add(15 * time.Second)
	for fp == "" || url == "" {
		if time.Now().After(deadline) {
			b, _ := os.ReadFile(out)
			l, _ := os.ReadFile(filepath.Join(home, ".wpmu", "logs", "headless.log"))
			t.Fatalf("no squatter address in the output log:\n%s\nprocess log:\n%s", b, l)
		}
		select {
		case err := <-exited:
			t.Fatalf("headless wpmu exited early: %v", err)
		default:
		}
		b, _ := os.ReadFile(out)
		if m := sqRe.FindSubmatch(b); m != nil {
			url, fp = "wss://"+string(m[1]), string(m[2])
		}
		time.Sleep(50 * time.Millisecond)
	}
	key, _ := auth.GenerateKey()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := pairKey(url, key, code, "probe"); err != nil {
		t.Fatal(err)
	}
	pc, err := wire.Dial(ctx, url, wire.ClientOptions{Key: key, DeviceName: "probe",
		PinnedFingerprint: fp, ExpectKind: proto.KindTFSquatterd})
	if err != nil {
		t.Fatalf("attach to headless wpmu: %v", err)
	}
	pc.Close()

	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-exited:
		if err != nil {
			t.Fatalf("exit after SIGTERM: %v", err)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("headless wpmu did not stop on SIGTERM")
	}
	l, _ := os.ReadFile(filepath.Join(home, ".wpmu", "logs", "headless.log"))
	if !strings.Contains(string(l), "msg=started") || !strings.Contains(string(l), "why=terminated") {
		t.Fatalf("process log:\n%s", l)
	}
}
