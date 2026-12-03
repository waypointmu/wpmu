// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/itsnotyoutoday/gtfparser"
	"github.com/itsnotyoutoday/waypointmu/net/certpin"
	"github.com/itsnotyoutoday/wpmu/internal/ui/vt"
)

// selfSignedServer is a TLS game with a freshly made self-signed certificate: it greets and keeps the connection.
func selfSignedServer(t *testing.T) (port, fp string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(time.Now().UnixNano()), Subject: pkix.Name{CommonName: "game"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				if c.(*tls.Conn).Handshake() == nil {
					c.Write([]byte("Welcome to the TLS game\r\n"))
				}
				buf := make([]byte, 512)
				for {
					if _, err := c.Read(buf); err != nil {
						c.Close()
						return
					}
				}
			}()
		}
	}()
	_, port, _ = net.SplitHostPort(ln.Addr().String())
	return port, certpin.Fingerprint(der)
}

func TestTLSVerifyPinInsecure(t *testing.T) {
	scr := vt.New(160, 40)
	home := t.TempDir()
	c, err := New(Config{Term: scr, HomeDir: home, NoRC: true, Quiet: true, Interactive: true, NoUpdateCheck: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	run := func(cmd string) { c.Do(func(in *gtfparser.Interp) { in.Exec(cmd) }) }

	port, fp := selfSignedServer(t)
	run("/addworld -x g 127.0.0.1 " + port)
	// verify (the default) refuses a self-signed certificate and shows its fingerprint
	run("/connect g")
	waitScreen(t, c, scr, "Certificate not trusted")
	waitScreen(t, c, scr, fp[:47])
	waitScreen(t, c, scr, "/worldset g tls=pin")

	// tls=pin pins the certificate that was shown, and the connection works
	run("/worldset g tls=pin")
	waitScreen(t, c, scr, "Pinned the TLS certificate of g")
	run("/connect g")
	waitScreen(t, c, scr, "Welcome to the TLS game")
	run("/dc g")
	b, err := os.ReadFile(filepath.Join(dataDir(home), certpin.FileName))
	if err != nil || !strings.Contains(string(b), fp) {
		t.Fatalf("pin file: %v\n%s", err, b)
	}

	// another certificate for the pinned world is refused loudly
	port2, fp2 := selfSignedServer(t)
	run("/addworld -x g 127.0.0.1 " + port2)
	run("/connect g")
	waitScreen(t, c, scr, "has CHANGED")
	waitScreen(t, c, scr, fp2[:47])

	// insecure connects with a warning, and forgets the pin
	run("/worldset g tls=insecure")
	waitScreen(t, c, scr, "Removed the pinned TLS certificate of g")
	run("/connect g")
	waitScreen(t, c, scr, "is not checked (tls=insecure)")
	if _, ok := c.pins().Get("g"); ok {
		t.Fatal("pin kept after tls=insecure")
	}

	// a bad value is refused
	run("/worldset g tls=maybe")
	waitScreen(t, c, scr, "tls must be verify, pin or insecure")
}
