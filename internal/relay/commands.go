// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

// An administrator's instructions to restart or update this relay. The "commands" map is asked
// every few seconds under the relay's own relay_id and answers with lines
// "<id>|<restart, force_restart or update>|<release tag, for update>"; how it went is sent to the
// "results" map. Nothing is done until "running" has been delivered, so a command that cannot be
// reported on is not carried out over and over.

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	osexec "os/exec"
	"regexp"
	"runtime"
	"strings"
	"time"
)

// DefaultUpdateURL is where releases are fetched from: <url>/<tag>/<file> (relay_update_url).
const DefaultUpdateURL = "https://github.com/waypointmu/wpmu/releases/download"

// SetVersion says which version of the program this relay is, for heartbeats and command reports.
func (b *Bridge) SetVersion(v string) {
	b.mu.Lock()
	b.version = v
	b.mu.Unlock()
}

func (b *Bridge) programVersion() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.version
}

func (b *Bridge) report(ctx context.Context, id, state, detail string) error {
	m := b.roleMap("results")
	if m == nil {
		return errors.New("no results map is declared")
	}
	// the detail goes into a JSON template
	detail = strings.Map(func(r rune) rune {
		if r == '"' || r == '\\' || r < 0x20 {
			return ' '
		}
		return r
	}, clip(detail, 400))
	err := m.Send(ctx, Record{"id": id, "state": state, "detail": detail, "relay_id": b.cfg.ID})
	if err != nil {
		b.log.Warn("relay: a command's outcome could not be reported", "id", id, "state", state, "err", err)
	}
	return err
}

var commandID = regexp.MustCompile(`^[0-9]{1,18}$`)

// runCommands asks for one instruction and carries it out.
func (b *Bridge) runCommands(ctx context.Context) {
	m := b.roleMap("commands")
	if m == nil {
		return
	}
	tr := m.Test(ctx, b.cfg.ID)
	if tr.Answer != AnswerFound || tr.Record.Text("name") != b.cfg.ID {
		return
	}
	for _, line := range tr.Record.List("commands") {
		p := strings.SplitN(line, "|", 3)
		if len(p) != 3 || !commandID.MatchString(p[0]) {
			continue
		}
		id, action, tag := p[0], p[1], p[2]
		if b.report(ctx, id, "running", "") != nil {
			return
		}
		var err error
		switch action {
		case "restart":
			err = b.restartWith(startExe, id)
		case "force_restart":
			b.Shutdown()
			time.Sleep(time.Second)
			err = execProgram(startExe, os.Args, append(os.Environ(), envForced+"="+id))
			b.mu.Lock()
			b.stopping = false
			b.mu.Unlock()
		case "update":
			err = b.update(ctx, tag, id)
		default:
			err = fmt.Errorf("this relay does not know how to %q", action)
		}
		if err != nil {
			b.log.Warn("relay: command failed", "id", id, "action", action, "err", err)
			_ = b.report(ctx, id, "failed", err.Error())
		}
		return
	}
}

const envForced = "WPMU_RELAY_FORCED" // the force restart this program is the end of

var tagForm = regexp.MustCompile(`^v[0-9][0-9A-Za-z.-]{0,60}$`)

// update fetches the release tag, checks it, puts it where this program is and hands over to it.
// The program that was there is kept beside it as <name>.prev.
func (b *Bridge) update(ctx context.Context, tag, id string) error {
	if !tagForm.MatchString(tag) || strings.Contains(tag, "..") {
		return errors.New("that is not a release tag, such as v1.2.3")
	}
	ver := strings.TrimPrefix(tag, "v")
	base := b.cfg.UpdateURL
	if base == "" {
		base = DefaultUpdateURL
	}
	base = strings.TrimRight(base, "/") + "/" + tag + "/"
	arch := runtime.GOARCH
	if arch == "arm" {
		arch = "armv7"
	}
	name := fmt.Sprintf("wpmu-%s-%s-%s.tar.gz", ver, runtime.GOOS, arch)
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	sums, err := download(ctx, base+"SHA256SUMS", 1<<20)
	if err != nil {
		return fmt.Errorf("the checksums of %s could not be fetched: %v", tag, err)
	}
	want := ""
	for _, line := range strings.Split(string(sums), "\n") {
		if f := strings.Fields(line); len(f) == 2 && strings.TrimPrefix(f[1], "*") == name {
			want = strings.ToLower(f[0])
		}
	}
	if want == "" {
		return fmt.Errorf("%s has no build for this system (%s)", tag, name)
	}
	archive, err := download(ctx, base+name, 512<<20)
	if err != nil {
		return fmt.Errorf("%s could not be fetched: %v", name, err)
	}
	if sum := sha256.Sum256(archive); hex.EncodeToString(sum[:]) != want {
		return fmt.Errorf("%s does not match its checksum; nothing was installed", name)
	}
	program, err := programFrom(archive)
	if err != nil {
		return err
	}
	exe := startExe
	fresh := exe + ".new"
	if err := os.WriteFile(fresh, program, 0o755); err != nil {
		return fmt.Errorf("the new program could not be written beside the old one: %v", err)
	}
	defer os.Remove(fresh)
	if err := os.Chmod(fresh, 0o755); err != nil {
		return err
	}
	vctx, vcancel := context.WithTimeout(ctx, 15*time.Second)
	defer vcancel()
	cmd := osexec.CommandContext(vctx, fresh, "--version")
	cmd.WaitDelay = time.Second
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("the new program does not run (%v %s)", err, clip(strings.TrimSpace(string(out)), 200))
	}
	if err := probeProgram(fresh); err != nil {
		return err
	}
	prev := exe + ".prev"
	_ = os.Remove(prev)
	if err := os.Link(exe, prev); err != nil {
		return fmt.Errorf("the current program could not be kept aside: %v", err)
	}
	if err := os.Rename(fresh, exe); err != nil {
		return fmt.Errorf("the new program could not be put in place: %v", err)
	}
	if err := b.restartWith(exe, id); err != nil {
		if rerr := os.Rename(prev, exe); rerr != nil {
			return fmt.Errorf("%v; and the old program could not be put back: %v", err, rerr)
		}
		return err
	}
	return nil
}

func download(ctx context.Context, url string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, errors.New("it is larger than a release can be")
	}
	return data, nil
}

// programFrom takes bin/wpmu out of a release archive.
func programFrom(archive []byte) ([]byte, error) {
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, fmt.Errorf("the release archive cannot be read: %v", err)
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err != nil {
			return nil, errors.New("the release archive has no bin/wpmu in it")
		}
		if h.Typeflag == tar.TypeReg && strings.HasSuffix(h.Name, "/bin/wpmu") {
			return io.ReadAll(io.LimitReader(tr, 512<<20))
		}
	}
}
