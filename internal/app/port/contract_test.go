package port

import (
	"net/netip"
	"testing"
)

func TestAddressesAsJavaWritesThem(t *testing.T) {
	for from, want := range map[string]string{
		"10.0.0.1": "10.0.0.1", "::ffff:10.0.0.1": "10.0.0.1", "2001:DB8::1": "2001:db8:0:0:0:0:0:1", "2001:db8:0a0b::00ff": "2001:db8:a0b:0:0:0:0:ff",
		"::": "0:0:0:0:0:0:0:0", "fe80::1%eth0": "fe80:0:0:0:0:0:0:1", "1:22:333:4444:abcd:ef01:2345:6789": "1:22:333:4444:abcd:ef01:2345:6789",
	} {
		if got := AddressID(netip.MustParseAddr(from)); got != want {
			t.Errorf("%s: got %s, want %s", from, got, want)
		}
		if got := AddressID(netip.MustParseAddr(want)); got != want {
			t.Errorf("%s becomes %s", want, got)
		}
	}
}
