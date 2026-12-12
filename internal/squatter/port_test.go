package squatter

import (
	"net"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func busyPort(t *testing.T) (net.Listener, int) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	return l, l.Addr().(*net.TCPAddr).Port
}

// Two accounts running the same installed wpmu both want the default port. The second gets a free
// one, which is kept for it, so its devices find the same port on the next start.
func TestDefaultPortFallsBackAndIsRemembered(t *testing.T) {
	_, port := busyPort(t) // another account's squatter holds the default
	dir := t.TempDir()
	cfg := Config{Port: port, Bind: "127.0.0.1", Dir: dir}

	l, err := listenPort(cfg)
	if err != nil {
		t.Fatalf("a taken default port must not stop the squatter: %v", err)
	}
	got := l.Addr().(*net.TCPAddr).Port
	if got == port || got == 0 {
		t.Fatalf("got %d, the taken port was %d", got, port)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "port")); string(b) != strconv.Itoa(got)+"\n" {
		t.Fatalf("the choice was not kept: %q", b)
	}
	l.Close()

	// next start: the remembered port, while it is free
	l2, err := listenPort(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer l2.Close()
	if l2.Addr().(*net.TCPAddr).Port != got {
		t.Fatalf("the remembered port was not reused: %d, want %d", l2.Addr().(*net.TCPAddr).Port, got)
	}
}

// When the default is free again it is used, and the remembered port is forgotten.
func TestDefaultPortIsPreferredWhenFree(t *testing.T) {
	l0, port := busyPort(t)
	l0.Close()
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "port"), []byte("1\n"), 0o600) // unusable remembered port
	l, err := listenPort(Config{Port: port, Bind: "127.0.0.1", Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if l.Addr().(*net.TCPAddr).Port != port {
		t.Fatalf("got %d, want the default %d", l.Addr().(*net.TCPAddr).Port, port)
	}
	if _, err := os.Stat(filepath.Join(dir, "port")); err == nil {
		t.Fatal("the stale remembered port was kept")
	}
}

// A port that was asked for is never replaced by another: the squatter does not start instead.
func TestExplicitPortIsNotReplaced(t *testing.T) {
	_, port := busyPort(t)
	_, err := listenPort(Config{Port: port, PortExplicit: true, Bind: "127.0.0.1", Dir: t.TempDir()})
	if err == nil {
		t.Fatal("an explicit port that is taken must be an error")
	}
}

func TestPortExplicitComesFromTheVariable(t *testing.T) {
	get := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	if c, _ := ConfigFromVars(get(nil), "/h"); c.PortExplicit {
		t.Error("unset is not explicit")
	}
	if c, _ := ConfigFromVars(get(map[string]string{VarPort: "12345"}), "/h"); !c.PortExplicit || c.Port != 12345 {
		t.Errorf("set is explicit: %+v", c)
	}
}
