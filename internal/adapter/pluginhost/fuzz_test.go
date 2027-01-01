package pluginhost

import (
	"net"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/ring"
	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/plugapi"
)

// FuzzRecords lets the other process write any records, before the server waits for an answer and while it does. The server gets on, with or without plugins.
func FuzzRecords(f *testing.F) {
	op := func(n uint16) (byte, byte) { return byte(n), byte(n >> 8) }
	low, high := op(opMessage)
	f.Add([]byte{0, byte(ring.Call), 0, low, high, 1, 4, 1, 0, 0, 0, 0, byte(ring.Return), 0, 0, 0, 1, 0})
	f.Add([]byte{1, byte(ring.Oneway), ring.More, low, high, 9, 8, 1, 2, 3, 4, 5, 6, 7, 8, 1, byte(ring.Call), 0, 0xFF, 0xFF, 7, 0})
	f.Fuzz(func(t *testing.T, steps []byte) {
		if len(steps) > 512 {
			return
		}
		defer time.AfterFunc(20*time.Second, func() { panic("the server hangs") }).Stop()
		h, p, _ := pair(t, plugapi.Unsupported{})
		for _, d := range p.doors {
			d.(*net.TCPConn).SetLinger(0) // or the system runs out of ports
		}
		for part := range 2 {
			for n := 0; len(steps) >= 7 && n < 8; n++ {
				channel, size := int(steps[0])%ring.Channels, min(int(steps[6]), len(steps)-7)
				head := ring.Header{Kind: ring.Kind(steps[1]), Flags: steps[2], Method: uint16(steps[3]) | uint16(steps[4])<<8, ID: uint32(steps[5])}
				if head.Kind == ring.Pad || head.Kind == 0 {
					head.Kind = ring.Oneway
				}
				p.send(channel, head, steps[7:7+size])
				steps = steps[7+size:]
			}
			if part == 0 {
				time.AfterFunc(20*time.Millisecond, func() { p.doors[ring.MainChannel].Close() })
				h.Fire(&event.BlockBreak{XP: 5})
			}
		}
	})
}
