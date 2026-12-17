package relay

import (
	"net"
	"testing"
)

func TestABareAddressIsItself(t *testing.T) {
	var warn []string
	nets := appendCIDRs(nil, "relay_host_restrict", "203.0.113.7, 2001:db8::1, 198.51.100.0/24, nonsense", &warn)
	if len(nets) != 3 || len(warn) != 1 {
		t.Fatalf("got %v, warnings %v", nets, warn)
	}
	for ip, want := range map[string]bool{"203.0.113.7": true, "203.0.113.8": false, "2001:db8::1": true, "2001:db8::2": false, "198.51.100.9": true} {
		if got := inCIDRs(net.ParseIP(ip), nets); got != want {
			t.Errorf("%s: in the list %v, want %v", ip, got, want)
		}
	}
}
