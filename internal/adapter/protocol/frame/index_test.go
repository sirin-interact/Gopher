package frame

import (
	"bytes"
	"sync"
	"testing"

	"github.com/sirin-interact/gopher/internal/platform/buf"
)

func TestPacketIndexAcrossWorkersAndReuse(t *testing.T) {
	var ids PacketIndex
	enc := encoder(t)
	enc.TrackPackets(&ids)
	f, err := NewFramer(3, 1, 256, buf.Get)
	if err != nil {
		t.Fatal(err)
	}
	f.TrackPackets(&ids)
	raw := append([]byte{0x81, 1}, bytes.Repeat([]byte("a"), 1000)...)
	original, err := enc.Append(nil, raw, 256)
	if err != nil || ids.Lookup(original, 256) != -1 {
		t.Fatal("active before enabling", err)
	}
	ids.Enable()
	for i := range 6 {
		frame, err := f.Shared(i%3, raw)
		if err != nil || ids.Lookup(frame.B, 256) != 129 || ids.Lookup(frame.B, len(raw)+1) != -1 {
			t.Fatal("shared frame", i, err)
		}
		frame.Release()
	}
	dst := bytes.Clone(raw)
	b, err := enc.Append(dst[:0], dst, 256)
	if err != nil || !bytes.Equal(b, original) || ids.Lookup(b, 256) != 129 {
		t.Fatal("overlapping input changed ID", err)
	}
	// Same size and checksum bytes, different compressed stream.
	b[len(b)-5] ^= 1
	if ids.Lookup(b, 256) != -1 || ids.Lookup(original, 256) != 129 {
		t.Fatal("trusted a colliding key or borrowed bytes")
	}
	ids.Disable()
	if ids.Lookup(original, 256) != -1 {
		t.Fatal("retained after disable")
	}
}

func TestPacketIndexReplacement(t *testing.T) {
	var ids PacketIndex
	ids.Enable()
	var wg sync.WaitGroup
	for n := range 8 {
		wg.Go(func() {
			a := bytes.Repeat([]byte{byte(n)}, 6000)
			clear(a[len(a)-4:])
			for range 500 {
				ids.table.Load().remember(a, int32(n), 9000)
				if got := ids.Lookup(a, 256); got != -1 && got != int32(n) {
					t.Errorf("collision returned %d, want %d or miss", got, n)
					return
				}
			}
		})
	}
	wg.Wait()
	for _, bad := range [][]byte{nil, {0x80}, {0x81, 0}, {255, 255, 255, 255, 255, 1}, {255, 255, 255, 255, 15}} {
		if PacketID(bad) >= 0 {
			t.Fatalf("accepted %x", bad)
		}
	}
}
