package pluginhost

import (
	"testing"

	"golang.org/x/sys/unix"

	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/ring"
)

// TestIdleLanesTakeNoMemory: most servers have no plugin that looks at packets.
func TestIdleLanesTakeNoMemory(t *testing.T) {
	j := startJVM(t, &core{})
	var st unix.Stat_t
	if err := unix.Fstat(int(j.current.Load().mem.Files()[0].Fd()), &st); err != nil {
		t.Fatal(err)
	}
	if n := st.Blocks * 512; n > ring.OffPackets {
		t.Fatalf("the rings take %d bytes, %d without the packet lanes", n, ring.OffPackets)
	}
}
