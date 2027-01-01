package signed

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"strings"
	"testing"
	"time"
)

// Write the fields in protocol order, independently of how digest streams them.
func bufferedDigest(m *Message) [sha256.Size]byte {
	var b bytes.Buffer
	for _, field := range []any{
		int32(1), m.Sender, m.Session, m.Index, m.Salt, time.UnixMilli(m.Time).Unix(), int32(len(m.Content)),
	} {
		if err := binary.Write(&b, binary.BigEndian, field); err != nil {
			panic(err)
		}
	}
	b.WriteString(m.Content)
	b.Write(binary.BigEndian.AppendUint32(nil, uint32(len(m.Seen))))
	for _, s := range m.Seen {
		b.Write(s[:])
	}
	return sha256.Sum256(b.Bytes())
}

func messageWithHistory() Message {
	m := Message{Sender: [16]byte{1, 2, 3}, Session: [16]byte{4, 5, 6}, Index: 257, Salt: -37}
	for i := range Width {
		m.Seen = append(m.Seen, &Signature{0: byte(i), Size - 1: byte(255 - i)})
	}
	return m
}

func TestDigestWireOrder(t *testing.T) {
	m := messageWithHistory()
	all := m.Seen
	bodies := []string{"", "hello", "눈 ☃", strings.Repeat("x", 32767)}
	// The first 60 bytes are the header. Split inside a UTF-8 sequence, too.
	for _, n := range []int{451, 452, 453, 963, 964, 965} {
		bodies = append(bodies, strings.Repeat("x", n-3)+"☃")
	}
	for _, at := range []int64{-1001, -1000, -1, 0, 999, 1000, 1712345678999} {
		m.Time = at
		for _, body := range bodies {
			m.Content = body
			for _, n := range []int{0, 1, Width} {
				m.Seen = all[:n]
				if m.digest() != bufferedDigest(&m) {
					t.Fatalf("different digest for time %d, %d bytes and %d signatures", at, len(body), n)
				}
			}
		}
	}
}

func FuzzDigest(f *testing.F) {
	f.Add("hello", int64(-1), byte(0))
	f.Add(strings.Repeat("x", 452), int64(12345678), byte(Width))
	f.Fuzz(func(t *testing.T, body string, at int64, seen byte) {
		m := messageWithHistory()
		m.Content, m.Time, m.Seen = body, at, m.Seen[:seen%(Width+1)]
		if m.digest() != bufferedDigest(&m) {
			t.Fatal("different digest")
		}
	})
}

func TestDigestDoesNotAllocate(t *testing.T) {
	m := messageWithHistory()
	m.Content = strings.Repeat("message ", 4095)
	if n := testing.AllocsPerRun(100, func() { m.digest() }); n != 0 {
		t.Errorf("%v allocations per digest", n)
	}
}

func BenchmarkSignedDigest(b *testing.B) {
	for _, tc := range []struct {
		name string
		size int
		seen int
	}{{"chat", 80, 0}, {"history", 80, Width}, {"command", 32767, Width}} {
		b.Run(tc.name, func(b *testing.B) {
			m := messageWithHistory()
			m.Content = strings.Repeat("x", tc.size)
			m.Seen = m.Seen[:tc.seen]
			b.ReportAllocs()
			for b.Loop() {
				m.digest()
			}
		})
	}
}
