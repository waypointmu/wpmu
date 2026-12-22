// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package squatter

// holder.go: the holder id. A relay announces one stable, opaque id in its welcome (docs/design/35,
// 36) so a client can tell "the same relay again" after a forget and pair, or a new address. It is
// made once, on first start, and kept in the state folder; it is not derived from anything.

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// HolderIDFile is the file in the state folder that holds the holder id.
const HolderIDFile = "holder.id"

func validHolderID(s string) bool {
	if len(s) < 16 || len(s) > 128 {
		return false
	}
	for _, r := range s {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}

// LoadHolderID returns the holder id kept in dir, making it (random, mode 0600) when there is none
// or the file holds something unusable.
func LoadHolderID(dir string) (string, error) {
	if dir == "" {
		return "", fmt.Errorf("no state folder")
	}
	path := filepath.Join(dir, HolderIDFile)
	if b, err := os.ReadFile(path); err == nil {
		if id := strings.TrimSpace(string(b)); validHolderID(id) {
			return id, nil
		}
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	id := "h_" + hex.EncodeToString(raw)
	tmp, err := os.CreateTemp(dir, ".holder-*")
	if err != nil {
		return "", err
	}
	_, werr := tmp.WriteString(id + "\n")
	cerr := tmp.Close()
	if werr != nil || cerr != nil {
		os.Remove(tmp.Name())
		return "", fmt.Errorf("cannot write the holder id")
	}
	if err := os.Chmod(tmp.Name(), 0o600); err != nil {
		os.Remove(tmp.Name())
		return "", err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		os.Remove(tmp.Name())
		return "", err
	}
	return id, nil
}

// HolderID is the id this squatter announces ("" until it has started once).
func (s *Squatter) HolderID() string {
	if v, ok := s.holderID.Load().(string); ok {
		return v
	}
	return ""
}
