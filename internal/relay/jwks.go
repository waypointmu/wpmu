// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package relay

// Token verification for relay_auth=jwt: JWTs signed by the auth server, checked against
// the public keys it publishes at relay_jwks. Only asymmetric algorithms are accepted.

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

// ErrKeysUnavailable is a token that could not be judged because the public keys could not be
// fetched: a temporary failure, not a bad token.
var ErrKeysUnavailable = errors.New("the sign-in keys cannot be fetched right now")

const (
	jwksFresh    = 10 * time.Minute // refetch after this
	jwksMaxAge   = 6 * time.Hour    // keep verifying with old keys this long while refetching fails
	jwksMinRetry = 15 * time.Second // at most one fetch per this, however many unknown keys arrive
	jwtLeeway    = 30 * time.Second
)

// Claims is who a connection belongs to: a signed-in player from a verified token, or a guest
// holding a pass this relay issued.
type Claims struct {
	Sub       string
	Anonymous bool
	Expires   time.Time
}

// Verifier checks tokens against a JWKS URL.
type Verifier struct {
	url, aud, iss string
	client        *http.Client
	now           func() time.Time

	mu        sync.Mutex
	keys      map[string]crypto.PublicKey
	fetched   time.Time
	attempted time.Time
}

// NewVerifier makes a verifier for keys at url. aud is required in every token; iss is checked when
// not empty. allow is relay_map_allow.
func NewVerifier(url, aud, iss string, allow []string) (*Verifier, error) {
	if err := checkMapURL(url, allow); err != nil {
		return nil, fmt.Errorf("%s: %w", VarJWKS, err)
	}
	return &Verifier{url: url, aud: aud, iss: iss, client: newMapClient(allow), now: time.Now}, nil
}

func b64(s string) ([]byte, error) {
	return base64.RawURLEncoding.DecodeString(strings.TrimRight(s, "="))
}

func parseJWK(raw json.RawMessage) (kid string, key crypto.PublicKey, err error) {
	var k struct {
		Kty, Crv, Kid, Use, X, Y, N, E string
	}
	if err := json.Unmarshal(raw, &k); err != nil {
		return "", nil, err
	}
	if k.Use != "" && k.Use != "sig" {
		return "", nil, errors.New("not a signing key")
	}
	switch {
	case k.Kty == "OKP" && k.Crv == "Ed25519":
		x, err := b64(k.X)
		if err != nil || len(x) != ed25519.PublicKeySize {
			return "", nil, errors.New("bad Ed25519 key")
		}
		return k.Kid, ed25519.PublicKey(x), nil
	case k.Kty == "EC" && k.Crv == "P-256":
		x, err1 := b64(k.X)
		y, err2 := b64(k.Y)
		if err1 != nil || err2 != nil || len(x) > 32 || len(y) > 32 {
			return "", nil, errors.New("bad P-256 key")
		}
		point := make([]byte, 65)
		point[0] = 4
		copy(point[33-len(x):33], x)
		copy(point[65-len(y):], y)
		pub, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), point)
		return k.Kid, pub, err
	case k.Kty == "RSA":
		n, err1 := b64(k.N)
		e, err2 := b64(k.E)
		if err1 != nil || err2 != nil || len(n) < 256 || len(e) == 0 || len(e) > 4 {
			return "", nil, errors.New("bad RSA key")
		}
		return k.Kid, &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(new(big.Int).SetBytes(e).Int64())}, nil
	}
	return "", nil, fmt.Errorf("unsupported key type %s %s", k.Kty, k.Crv)
}

func (v *Verifier) fetch(ctx context.Context) (map[string]crypto.PublicKey, error) {
	ctx, cancel := context.WithTimeout(ctx, mapTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := v.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var doc struct {
		Keys []json.RawMessage `json:"keys"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, mapMaxBody)).Decode(&doc); err != nil {
		return nil, err
	}
	keys := map[string]crypto.PublicKey{}
	for _, raw := range doc.Keys {
		if kid, key, err := parseJWK(raw); err == nil {
			keys[kid] = key
		}
	}
	if len(keys) == 0 {
		return nil, errors.New("the key set has no usable keys")
	}
	return keys, nil
}

// key returns the public key for kid, fetching when the set is old or does not know it.
func (v *Verifier) key(ctx context.Context, kid string) (crypto.PublicKey, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	now := v.now()
	k, known := v.keys[kid]
	age := now.Sub(v.fetched)
	if known && age < jwksFresh {
		return k, nil
	}
	if now.Sub(v.attempted) >= jwksMinRetry {
		v.attempted = now
		if keys, err := v.fetch(ctx); err == nil {
			v.keys, v.fetched = keys, now
			k, known = keys[kid]
			age = 0
		}
	}
	switch {
	case known && age < jwksMaxAge:
		return k, nil
	case v.keys == nil || age >= jwksMaxAge:
		return nil, ErrKeysUnavailable
	}
	return nil, errors.New("the token is signed with a key the sign-in server does not publish")
}

// Verify checks a token's signature and claims.
func (v *Verifier) Verify(ctx context.Context, token string) (Claims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return Claims{}, errors.New("not a token")
	}
	hb, err1 := b64(parts[0])
	pb, err2 := b64(parts[1])
	sig, err3 := b64(parts[2])
	if err1 != nil || err2 != nil || err3 != nil {
		return Claims{}, errors.New("not a token")
	}
	var head struct {
		Alg, Kid string
		Crit     []string
	}
	if json.Unmarshal(hb, &head) != nil || len(head.Crit) > 0 {
		return Claims{}, errors.New("not a token this relay reads")
	}
	if !slices.Contains([]string{"EdDSA", "ES256", "RS256"}, head.Alg) {
		return Claims{}, fmt.Errorf("signing algorithm %q is not accepted", head.Alg)
	}
	key, err := v.key(ctx, head.Kid)
	if err != nil {
		return Claims{}, err
	}
	signed := []byte(parts[0] + "." + parts[1])
	ok := false
	switch k := key.(type) {
	case ed25519.PublicKey:
		ok = head.Alg == "EdDSA" && ed25519.Verify(k, signed, sig)
	case *ecdsa.PublicKey:
		if head.Alg == "ES256" && len(sig) == 64 {
			h := sha256.Sum256(signed)
			ok = ecdsa.Verify(k, h[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:]))
		}
	case *rsa.PublicKey:
		if head.Alg == "RS256" {
			h := sha256.Sum256(signed)
			ok = rsa.VerifyPKCS1v15(k, crypto.SHA256, h[:], sig) == nil
		}
	}
	if !ok {
		return Claims{}, errors.New("the token's signature is not valid")
	}
	var c struct {
		Sub       string          `json:"sub"`
		Iss       string          `json:"iss"`
		Aud       json.RawMessage `json:"aud"`
		Exp       float64         `json:"exp"`
		Nbf       float64         `json:"nbf"`
		Anonymous bool            `json:"is_anonymous"`
		Role      string          `json:"role"`
	}
	if json.Unmarshal(pb, &c) != nil {
		return Claims{}, errors.New("the token's claims cannot be read")
	}
	now := v.now()
	exp := time.Unix(int64(c.Exp), 0)
	switch {
	case c.Exp == 0 || now.After(exp.Add(jwtLeeway)):
		return Claims{}, errors.New("the token has expired")
	case c.Nbf != 0 && now.Add(jwtLeeway).Before(time.Unix(int64(c.Nbf), 0)):
		return Claims{}, errors.New("the token is not valid yet")
	case c.Sub == "":
		return Claims{}, errors.New("the token names no user")
	case v.iss != "" && c.Iss != v.iss:
		return Claims{}, errors.New("the token is from another issuer")
	case c.Role != "" && c.Role != "authenticated":
		return Claims{}, errors.New("the token is not a player's token")
	case c.Anonymous:
		return Claims{}, errors.New("guests get their pass from the relay, not from the sign-in server")
	}
	var one string
	var many []string
	if json.Unmarshal(c.Aud, &one) == nil {
		many = []string{one}
	} else {
		_ = json.Unmarshal(c.Aud, &many)
	}
	if !slices.Contains(many, v.aud) {
		return Claims{}, errors.New("the token is for another service")
	}
	return Claims{Sub: c.Sub, Expires: exp}, nil
}
