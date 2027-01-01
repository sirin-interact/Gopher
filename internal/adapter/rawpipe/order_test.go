package rawpipe

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/ring"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/crypt"
)

type orderSink struct {
	Socket
	wire []byte
}

func (s *orderSink) Write(b []byte) (int, error) {
	s.wire = append(s.wire, b...)
	return len(b), nil
}

// Compare a stream of actual writes against a simple synchronous host. Vary
// packet size, grouping, delayed replies, edits, cancellations, injections
// and repeats independently. A listener may also begin to look at the other
// packets while it has one. Use the production encrypted socket writer.
func FuzzSelectiveOrder(f *testing.F) {
	f.Add([]byte{3, 1, 2, 67, 128, 35, 11, 7, 4, 0, 20})
	f.Add([]byte{255, 254, 253, 252, 27, 3, 0, 25, 65, 19})
	f.Add([]byte{3, 3, 3, 3, 1, 1, 0, 2, 2, 2, 131})
	f.Add([]byte{0, 33, 0, 2, 65, 0, 128, 2, 0})
	mem := make([]byte, ring.Size)
	region, err := ring.Format(mem, 1, 1, 0)
	if err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, steps []byte) {
		if len(steps) > 96 {
			return
		}
		d := newPacketDesk(t, ring.AnswerFrames)
		h := d.hub
		slot := mem[ring.OffPipelines+int(d.id%ring.PlayerSlots)*8:]
		slot[0] = 0
		h.AttachPackets(region, h.send.Load().lanes...)
		h.ConfigurePlay(nil, []string{"bundle_delimiter", "direct", "observed", "start_configuration"})
		d.reply(ring.PacketInterest, filterBody(nil, []byte{2}, 0, 0))
		h.frames.TrackPackets(h.PacketIndex())
		var want, batch []byte
		emit := func(packet []byte) {
			var err error
			want, err = h.frames.Append(want, packet, 256)
			if err != nil {
				t.Fatal(err)
			}
		}
		var offered uint64
		both := false
		drain := func() {
			for len(d.sent) > 0 {
				method := d.sent[0].method
				body := d.next(method)
				if method == ring.PacketMark {
					d.reply(method, body)
					continue
				}
				if (method != ring.PacketOut && method != ring.PacketFrame) || len(body) < 3 {
					t.Fatalf("unexpected detour %d", method)
				}
				if method == ring.PacketFrame {
					offered++
				}
				step := body[1]
				action := (step >> 2) & 3
				if body[0] == 1 {
					action = 0
					if both {
						action = 2
					}
				} else {
					if step&16 != 0 {
						d.reply(ring.PacketInject, []byte{1, body[2]})
					}
					if step&32 != 0 && !both {
						both, slot[0] = true, 1
						d.reply(ring.PacketInterest, filterBody(nil, []byte{1, 2}, 0, 1))
					}
				}
				if action == 1 {
					continue
				}
				if action == 2 {
					body[2] ^= 1
					d.reply(ring.PacketOut, body)
					continue
				}
				for range 1 + int(action/3) {
					if method == ring.PacketFrame {
						d.reply(ring.PacketEcho, binary.LittleEndian.AppendUint64(nil, frameTicket|uint64(d.id)<<31|offered))
					} else {
						d.reply(ring.PacketOut, body)
					}
				}
			}
		}
		changes := false
		for i, step := range steps {
			p := []byte{1 + step%2, step, byte(i)}
			if step&2 != 0 {
				p = append(p, bytes.Repeat([]byte{step}, 400)...)
			}
			batch = append(batch, d.framed(p...)...)
			if p[0] == 1 {
				if changes {
					p[2] ^= 1
				}
				emit(p)
			} else {
				changes = changes || step&32 != 0
				if step&16 != 0 {
					emit([]byte{1, byte(i)})
				}
				switch step & 12 {
				case 0:
					emit(p)
				case 4: // cancelled
				case 8:
					p[2] ^= 1
					emit(p)
				case 12:
					emit(p)
					emit(p)
				}
			}
			if step&64 != 0 {
				d.queue(batch)
				batch = batch[:0]
			}
			if step&128 != 0 {
				drain()
			}
		}
		emit([]byte{2, 0, 0})
		d.queue(batch, d.framed(2, 0, 0))
		drain()
		s := new(orderSink)
		d.tcp = s
		key := []byte("0123456789abcdef")
		enc, _ := crypt.NewEncrypter(key, key)
		dec, _ := crypt.NewDecrypter(key, key)
		w := writer{c: d.Conn, secret: true, cipher: enc, threshold: 256}
		if err := w.write(d.out.queue); err != nil {
			t.Fatal(err)
		}
		dec.XORKeyStream(s.wire, s.wire)
		if !bytes.Equal(s.wire, want) {
			t.Fatalf("ordered wire differs, got %d bytes, want %d", len(s.wire), len(want))
		}
		d.out.queue = nil
		d.empty()
	})
}
