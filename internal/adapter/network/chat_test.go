package network

import (
	"bytes"
	"fmt"
	"hash/adler32"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/frame"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/domain/signed"
	"github.com/sirin-interact/gopher/internal/platform/buf"
)

func chatFrame(n *Network, message string) []byte {
	return chatFrameFor(n.Login.Threshold, n.frames, message)
}

func chatFrameFor(threshold int, frames *frame.Encoder, message string) []byte {
	var w wire.Writer
	w.VarInt(gotChat)
	w.VarInt(0)
	w.String(message)
	framed, err := frames.Append(nil, w.B, threshold)
	if err != nil {
		panic(err)
	}
	return framed
}

func TestChatIndex(t *testing.T) {
	frames, err := frame.NewEncoder(6)
	if err != nil {
		t.Fatal(err)
	}
	for _, threshold := range []int{-1, 0, 64, 256} {
		for _, size := range []int{1, 50, 60, 61, 62, 63, 64, 240, 250, 251, 252, 253, 254, 255, 256, 1000, 40_000} {
			message := strings.Repeat("chat ", size/5+1)[:size]
			m, err := cutChat(chatFrameFor(threshold, frames, message), nil, threshold, frames)
			if err != nil {
				t.Fatal(err)
			}
			for _, index := range []int32{0, 1, 127, 128, 16384, 1<<31 - 1} {
				b := m.append([]byte("before"), index, nil, threshold)
				if len(b) > len("before")+m.size() {
					t.Fatalf("size %d announced, %d used", m.size(), len(b)-len("before"))
				}
				r := frame.NewReader(bytes.NewReader(b[len("before"):]), frame.MaxPacket)
				r.SetCompression(threshold)
				packet, err := r.Next()
				if err != nil {
					t.Fatalf("threshold %d, %d bytes, index %d: %v", threshold, size, index, err)
				}
				body := wire.NewReader(packet)
				if body.VarInt() != gotChat || body.VarInt() != index || body.String(wire.MaxString*2) != message || body.Close() != nil {
					t.Fatalf("threshold %d, %d bytes, index %d: %x", threshold, size, index, packet)
				}
				head := wire.NewReader(b[len("before"):])
				if head.VarInt(); threshold >= 0 && (head.VarInt() == 0) != (len(packet) < threshold) {
					t.Fatalf("a packet of %d bytes breaks the threshold %d", len(packet), threshold)
				}
			}
		}
	}
}

func TestJoinedSum(t *testing.T) {
	for range 200 {
		b := make([]byte, rand.IntN(200_000))
		for i := range b {
			b[i] = byte(rand.Uint32()) | byte(len(b))
		}
		cut := rand.IntN(len(b) + 1)
		if got := joinedSum(adler32.Checksum(b[:cut]), adler32.Checksum(b[cut:]), len(b)-cut); got != adler32.Checksum(b) {
			t.Fatalf("%d bytes cut at %d: %#x, want %#x", len(b), cut, got, adler32.Checksum(b))
		}
	}
}

func TestDamagedChatIsRefused(t *testing.T) {
	n := newNetwork(t, options(t, false))
	good := chatFrame(n, "hi")
	for name, b := range map[string][]byte{
		"empty": {}, "cut": good[:len(good)-1], "two packets": append(bytes.Clone(good), good...), "no index": {2, 0, gotChat}, "no content": {3, 0, gotChat, 0},
	} {
		if _, err := n.chatOf(&buf.Frame{B: b}, nil); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestChatIsCutOnce(t *testing.T) {
	n := newNetwork(t, options(t, false))
	var list [40]*buf.Frame // of one tick
	var cut [len(list)]*chatMessage
	for round := range 3 {
		for i := range list {
			if round == 0 {
				list[i] = buf.Get(0)
				list[i].B = append(list[i].B, chatFrame(n, fmt.Sprint("message ", i))...)
			}
			m, err := n.chatOf(list[i], nil)
			if err != nil {
				t.Fatal(err)
			}
			if round > 0 && m != cut[i] {
				t.Fatal("cut twice")
			}
			cut[i] = m
		}
	}
	for i, f := range list {
		size := cap(f.B)
		f.Release()
		again := buf.Get(size)
		again.B = append(again.B, chatFrame(n, fmt.Sprint("another ", i))...)
		if m, err := n.chatOf(again, nil); err != nil || !strings.HasSuffix(string(m.rest), fmt.Sprint("another ", i)) {
			t.Fatalf("got the old message %q, %v", m.rest, err)
		}
	}
}

// TestSignedChat reads messages like a client that remembers signatures.
func TestSignedChat(t *testing.T) {
	frames, err := frame.NewEncoder(6)
	if err != nil {
		t.Fatal(err)
	}
	signature := func() *signed.Signature {
		s := new(signed.Signature)
		for i := range s {
			s[i] = byte(rand.Uint32())
		}
		return s
	}
	for _, threshold := range []int{-1, 0, 256, 5000} {
		var here, there signed.Cache
		var seen []*signed.Signature
		for index := range int32(200) {
			m := &signed.Message{Sender: [16]byte{1}, Index: 100 + index, Content: strings.Repeat("ä", int(index)), Time: 5, Salt: 6, Signature: signature(), Seen: seen}
			var w wire.Writer
			w.VarInt(gotChat)
			w.VarInt(0)
			w.UUID(m.Sender)
			w.VarInt(m.Index)
			w.Bool(true)
			w.Raw(m.Signature[:])
			w.String(m.Content)
			w.I64(m.Time)
			w.I64(m.Salt)
			w.VarInt(int32(len(m.Seen)))
			for _, s := range m.Seen {
				w.VarInt(0)
				w.Raw(s[:])
			}
			w.String(strings.Repeat("shown", int(index)*3))
			framed, err := frames.Append(nil, w.B, threshold)
			if err != nil {
				t.Fatal(err)
			}
			cut, err := cutChat(framed, m, threshold, frames)
			if err != nil {
				t.Fatal(err)
			}
			b := cut.append(nil, index, appendSeen(nil, m, &here), threshold)
			here.Push(m)
			if len(b) > cut.size() {
				t.Fatalf("%d bytes announced, %d used", cut.size(), len(b))
			}
			r := frame.NewReader(bytes.NewReader(b), frame.MaxPacket)
			r.SetCompression(threshold)
			packet, err := r.Next()
			if err != nil {
				t.Fatalf("threshold %d, message %d: %v", threshold, index, err)
			}
			body := wire.NewReader(packet)
			if body.VarInt() != gotChat || body.VarInt() != index || body.UUID() != m.Sender || body.VarInt() != m.Index || !body.Bool() ||
				!bytes.Equal(body.Take(256), m.Signature[:]) || body.String(256) != m.Content || body.I64() != 5 || body.I64() != 6 || int(body.VarInt()) != len(seen) {
				t.Fatalf("threshold %d, message %d: %x", threshold, index, packet)
			}
			known := 0
			for _, s := range seen {
				got := new(signed.Signature)
				if n := body.VarInt(); n > 0 {
					known++
					got = there.At(int(n) - 1)
				} else {
					copy(got[:], body.Take(256))
				}
				if got == nil || *got != *s {
					t.Fatalf("threshold %d, message %d: wrong signature", threshold, index)
				}
			}
			if body.String(wire.MaxString) != strings.Repeat("shown", int(index)*3) || body.Close() != nil {
				t.Fatalf("threshold %d, message %d: %x", threshold, index, packet)
			}
			if known < len(seen)-1 {
				t.Fatalf("message %d repeats %d signatures", index, len(seen)-known)
			}
			there.Push(m)
			seen = append(slices.Clip(seen), m.Signature)
			if index%7 == 0 {
				seen = append(seen, signature()) // from somebody whom the client does not see
			}
			seen = seen[max(0, len(seen)-signed.Width):]
		}
	}
}
