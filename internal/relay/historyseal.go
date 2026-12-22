// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

// Sealing of history: the encryption of game text on the relay's disk and in the data layer.
//
// WHAT THIS PROTECTS, PLAINLY. A history chunk is encrypted with AES-256-GCM under one random key
// per account. The relay makes that key at the account's first spill and keeps it, so the relay (and
// whoever runs it, or can read its memory or its key file) can read every history it holds. The
// sealing protects against a stolen or copied disk and against the database that holds the uploaded
// copy; it does NOT protect against the relay operator. The same key is handed to the account's own
// signed-in client (history_key frame, fanout.go) so the client can read the data-layer copy after
// the relay is gone.
//
// Keys live in <history dir>/keys.json (mode 0700 directory, 0600 file, written by temp file and
// rename), are deleted with the account's data (forgetAccount), and may optionally be wrapped under
// an operator-held master key (relay_history_master_key_file). The master key then protects the key
// file against a copy of the disk that lacks it; it is no defence against the operator either.
//
// Wire format of one sealed chunk (the same bytes on disk records and in the data layer's
// p_sealed): nonce (12 random bytes) || AES-256-GCM(ciphertext || 16 byte tag). A chunk covers the
// history offsets [start, end) of one session (end exclusive, end - start = the plain length). The
// associated data binds the chunk to its place so that chunks cannot be swapped or moved:
//
//	"WPMUHIS1" || uint16be(len(session id)) || session id || uint64be(start) || uint64be(end)
//
// The data layer's seq_start is start and its seq_end is end. A client opens a chunk with the key
// whose id the chunk's key_id names. The key is the base64 text of the 32 key bytes.

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const (
	sealNonceLen = 12
	sealTagLen   = 16
	// SealOverhead is how much longer a sealed chunk is than its text.
	SealOverhead = sealNonceLen + sealTagLen
	keysFileName = "keys.json"
	keysFormat   = 1
)

func chunkAAD(sid string, start, end int64) []byte {
	b := make([]byte, 0, 8+2+len(sid)+16)
	b = append(b, "WPMUHIS1"...)
	b = binary.BigEndian.AppendUint16(b, uint16(len(sid)))
	b = append(b, sid...)
	b = binary.BigEndian.AppendUint64(b, uint64(start))
	b = binary.BigEndian.AppendUint64(b, uint64(end))
	return b
}

func newGCM(key []byte) (cipher.AEAD, error) {
	if len(key) != 32 {
		return nil, errors.New("a history key is 32 bytes")
	}
	blk, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(blk)
}

// SealChunk seals plain, the text of session sid at offsets [start, start+len(plain)).
func SealChunk(key []byte, sid string, start int64, plain []byte) ([]byte, error) {
	g, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	out := make([]byte, sealNonceLen, sealNonceLen+len(plain)+sealTagLen)
	if _, err := rand.Read(out); err != nil {
		return nil, err
	}
	return g.Seal(out, out[:sealNonceLen], plain, chunkAAD(sid, start, start+int64(len(plain)))), nil
}

// OpenChunk opens a chunk SealChunk made for the same session and start.
func OpenChunk(key []byte, sid string, start int64, sealed []byte) ([]byte, error) {
	g, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	if len(sealed) < SealOverhead {
		return nil, errors.New("a sealed chunk is at least 28 bytes")
	}
	end := start + int64(len(sealed)-SealOverhead)
	return g.Open(nil, sealed[:sealNonceLen], sealed[sealNonceLen:], chunkAAD(sid, start, end))
}

// AccountKey is one account's history key.
type AccountKey struct {
	ID  string
	Key []byte
}

type keyStore struct {
	path   string
	master []byte // nil: the file is in the clear (still 0600)

	mu   sync.Mutex
	keys map[string]AccountKey
	gone map[string]bool // accounts whose key was deleted: no new key is made for them
}

type keysDisk struct {
	Format  int                  `json:"format"`
	Keys    map[string]keyOnDisk `json:"keys,omitempty"`
	Wrapped bool                 `json:"wrapped,omitempty"`
	Nonce   string               `json:"nonce,omitempty"`
	Data    string               `json:"data,omitempty"`
}

type keyOnDisk struct {
	ID  string `json:"id"`
	Key string `json:"key"`
}

var keysAAD = []byte("wpmu-history-keys-v1")

// loadMasterKey reads the master key file: 32 raw bytes, or 64 hex digits, or base64 of 32 bytes.
func loadMasterKey(path string) ([]byte, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(raw) == 32 {
		return raw, nil
	}
	txt := strings.TrimSpace(string(raw))
	if b, err := hex.DecodeString(txt); err == nil && len(b) == 32 {
		return b, nil
	}
	if b, err := base64.StdEncoding.DecodeString(txt); err == nil && len(b) == 32 {
		return b, nil
	}
	return nil, errors.New("the master key file holds neither 32 raw bytes nor 64 hex digits nor the base64 of 32 bytes")
}

// openKeyStore reads <dir>/keys.json, or starts an empty store. A wrapped file needs the master key
// that wrapped it; a clear file is read whatever the setting and written wrapped from then on.
func openKeyStore(dir string, master []byte) (*keyStore, error) {
	ks := &keyStore{path: filepath.Join(dir, keysFileName), master: master, keys: map[string]AccountKey{}, gone: map[string]bool{}}
	raw, err := os.ReadFile(ks.path)
	if errors.Is(err, os.ErrNotExist) {
		return ks, nil
	}
	if err != nil {
		return nil, err
	}
	var d keysDisk
	if err := json.Unmarshal(raw, &d); err != nil || d.Format != keysFormat {
		return nil, errors.New("the history key file is not one this program reads (it is left alone)")
	}
	if d.Wrapped {
		if master == nil {
			return nil, errors.New("the history key file is wrapped: set relay_history_master_key_file to the key that wrapped it")
		}
		g, err := newGCM(master)
		if err != nil {
			return nil, err
		}
		nonce, err1 := base64.StdEncoding.DecodeString(d.Nonce)
		data, err2 := base64.StdEncoding.DecodeString(d.Data)
		if err1 != nil || err2 != nil || len(nonce) != sealNonceLen {
			return nil, errors.New("the wrapped history key file is damaged")
		}
		plain, err := g.Open(nil, nonce, data, keysAAD)
		if err != nil {
			return nil, errors.New("the history master key does not open the key file")
		}
		d = keysDisk{}
		if err := json.Unmarshal(plain, &d); err != nil {
			return nil, errors.New("the wrapped history key file is damaged")
		}
	}
	for acct, k := range d.Keys {
		b, err := base64.StdEncoding.DecodeString(k.Key)
		if err != nil || len(b) != 32 || k.ID == "" {
			return nil, fmt.Errorf("the history key file has a damaged key (account %q)", acct)
		}
		ks.keys[acct] = AccountKey{ID: k.ID, Key: b}
	}
	return ks, nil
}

// save writes the file by temp file and rename. The caller holds mu.
func (ks *keyStore) save() error {
	d := keysDisk{Format: keysFormat, Keys: map[string]keyOnDisk{}}
	for acct, k := range ks.keys {
		d.Keys[acct] = keyOnDisk{ID: k.ID, Key: base64.StdEncoding.EncodeToString(k.Key)}
	}
	out, err := json.Marshal(d)
	if err != nil {
		return err
	}
	if ks.master != nil {
		g, err := newGCM(ks.master)
		if err != nil {
			return err
		}
		nonce := make([]byte, sealNonceLen)
		if _, err := rand.Read(nonce); err != nil {
			return err
		}
		out, err = json.Marshal(keysDisk{Format: keysFormat, Wrapped: true,
			Nonce: base64.StdEncoding.EncodeToString(nonce),
			Data:  base64.StdEncoding.EncodeToString(g.Seal(nil, nonce, out, keysAAD))})
		if err != nil {
			return err
		}
	}
	tmp := ks.path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_ = f.Chmod(0o600)
	if _, err = f.Write(out); err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, ks.path)
}

// get returns the account's key, making and saving one first if create is set. A key that cannot
// be saved is not used: a chunk sealed under a key that is lost would be unreadable for ever.
func (ks *keyStore) get(acct string, create bool) (AccountKey, error) {
	if acct == "" {
		return AccountKey{}, errors.New("no account")
	}
	ks.mu.Lock()
	defer ks.mu.Unlock()
	if k, ok := ks.keys[acct]; ok {
		return k, nil
	}
	if !create || ks.gone[acct] {
		return AccountKey{}, errors.New("no history key for this account")
	}
	k := AccountKey{Key: make([]byte, 32)}
	id := make([]byte, 8)
	if _, err := rand.Read(k.Key); err != nil {
		return AccountKey{}, err
	}
	if _, err := rand.Read(id); err != nil {
		return AccountKey{}, err
	}
	k.ID = hex.EncodeToString(id)
	ks.keys[acct] = k
	if err := ks.save(); err != nil {
		delete(ks.keys, acct)
		return AccountKey{}, err
	}
	return k, nil
}

// forget deletes the account's key (the account's data is gone).
func (ks *keyStore) forget(acct string) error {
	ks.mu.Lock()
	defer ks.mu.Unlock()
	ks.gone[acct] = true
	if _, ok := ks.keys[acct]; !ok {
		return nil
	}
	old := ks.keys[acct]
	delete(ks.keys, acct)
	if err := ks.save(); err != nil {
		ks.keys[acct] = old
		return err
	}
	return nil
}

// gcmSealer is the spillSealer of a relay: each record is sealed under its session owner's key.
type gcmSealer struct {
	ks    *keyStore
	owner func(sid string) string
}

func (g gcmSealer) Seal(sid string, off int64, plain []byte) ([]byte, error) {
	k, err := g.ks.get(g.owner(sid), true)
	if err != nil {
		return nil, err
	}
	return SealChunk(k.Key, sid, off, plain)
}

func (g gcmSealer) Open(sid string, off int64, sealed []byte) ([]byte, error) {
	k, err := g.ks.get(g.owner(sid), false)
	if err != nil {
		return nil, err
	}
	return OpenChunk(k.Key, sid, off, sealed)
}

// isGone says whether the account's key was deleted (the account ended).
func (ks *keyStore) isGone(acct string) bool {
	ks.mu.Lock()
	defer ks.mu.Unlock()
	return ks.gone[acct]
}
