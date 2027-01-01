package login

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/crypt"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port"
)

// registryConn tracks how much of the prebuilt data a connection writes at once.
type registryConn struct {
	net.Conn
	dst                        io.Writer
	writes, deadlines, largest int
	failAt                     int
	short                      bool
}

func (c *registryConn) SetWriteDeadline(time.Time) error {
	c.deadlines++
	if c.failAt == -1 {
		return net.ErrClosed
	}
	return nil
}

func (c *registryConn) Write(p []byte) (int, error) {
	c.writes++
	c.largest = max(c.largest, len(p))
	if c.writes == c.failAt {
		if c.short {
			return len(p) - 1, nil
		}
		return 0, net.ErrClosed
	}
	return c.dst.Write(p)
}

func registryStream(t testing.TB, s *Server, conn net.Conn, encrypted bool) *configuration {
	t.Helper()
	c := &stream{raw: conn}
	if encrypted {
		key := []byte("0123456789abcdef")
		var err error
		c.encrypt, err = crypt.NewEncrypter(key, key)
		if err != nil {
			t.Fatal(err)
		}
	}
	return &configuration{attempt: &attempt{Server: s, stream: c}, visit: visit{Visit: passing{}}, ctx: t.Context(), player: &port.Player{}}
}

func TestSharedRegistryFrames(t *testing.T) {
	s := &Server{Options: Options{Pack: &out.Pack{}}, full: bytes.Repeat([]byte("full registry"), 7001), vanilla: bytes.Repeat([]byte("known"), 9611), pack: []byte("resource pack")}
	full, vanilla := bytes.Clone(s.full), bytes.Clone(s.vanilla)
	for _, encrypted := range []bool{false, true} {
		for _, known := range []bool{false, true} {
			t.Run(fmt.Sprintf("encrypted=%t/known=%t", encrypted, known), func(t *testing.T) {
				t.Parallel()
				var got bytes.Buffer
				conn := &registryConn{dst: &got}
				c := registryStream(t, s, conn, encrypted)
				c.out = append(c.out, "before"...)
				c.sendRegistries(known)
				c.out = append(c.out, "after"...)
				if err := c.flush(); err != nil {
					t.Fatal(err)
				}
				if conn.deadlines != 1 {
					t.Fatalf("set %d write deadlines", conn.deadlines)
				}
				c.out = append(c.out, "play"...)
				if err := c.flush(); err != nil {
					t.Fatal(err)
				}
				registry := full
				if known {
					registry = vanilla
				}
				want := bytes.Join([][]byte{[]byte("before"), registry, s.pack, []byte("afterplay")}, nil)
				if encrypted {
					ref := registryStream(t, s, nil, true)
					ref.encrypt.XORKeyStream(want, want)
					if conn.largest > 32<<10 {
						t.Errorf("encrypted write of %d bytes", conn.largest)
					}
				} else if conn.largest != len(registry) {
					t.Errorf("the whole registry should reach the transport as one group of frames, largest write %d", conn.largest)
				}
				if !bytes.Equal(want, got.Bytes()) {
					t.Fatalf("different bytes on wire, got %d, want %d", got.Len(), len(want))
				}
				if !bytes.Equal(s.vanilla, vanilla) || !bytes.Equal(s.full, full) {
					t.Fatal("shared registry changed")
				}
				if cap(c.out) >= len(registry) {
					t.Errorf("stream still holds a %d-byte buffer", cap(c.out))
				}
			})
		}
	}
}

func TestRegistryChunkBoundaries(t *testing.T) {
	const chunk = 32 << 10
	for _, n := range []int{0, 1, chunk - 1, chunk, chunk + 1, 2 * chunk} {
		s := &Server{Options: Options{Pack: &out.Pack{}}, full: make([]byte, n)}
		var got bytes.Buffer
		conn := &registryConn{dst: &got}
		c := registryStream(t, s, conn, true)
		c.sendRegistries(false)
		if err := c.flush(); err != nil {
			t.Fatal(err)
		}
		if got.Len() != n || conn.writes != (n+chunk-1)/chunk || conn.largest > chunk {
			t.Errorf("%d bytes sent in %d writes for %d registry bytes", got.Len(), conn.writes, n)
		}
	}
}

func TestRegistryWriteError(t *testing.T) {
	s := &Server{Options: Options{Pack: &out.Pack{}}, full: make([]byte, 128<<10), pack: []byte("next packet")}
	for _, tc := range []struct {
		at    int
		short bool
		want  error
	}{{-1, false, net.ErrClosed}, {1, false, net.ErrClosed}, {2, false, net.ErrClosed}, {2, true, io.ErrShortWrite}} {
		socket := &registryConn{dst: io.Discard, failAt: tc.at, short: tc.short}
		c := registryStream(t, s, socket, true)
		c.sendRegistries(false)
		for range 2 {
			if err := c.flush(); !errors.Is(err, tc.want) {
				t.Errorf("write %d: %v, want %v", tc.at, err, tc.want)
			}
		}
		if socket.writes != max(0, tc.at) || socket.deadlines != 1 {
			t.Errorf("continued after error: %d writes, %d deadlines", socket.writes, socket.deadlines)
		}
	}
}

func BenchmarkRegistryFrames(b *testing.B) {
	for _, size := range []int{256 << 10, 2 << 20} {
		for _, encrypted := range []bool{false, true} {
			b.Run(fmt.Sprintf("%dKiB/encrypted=%t", size>>10, encrypted), func(b *testing.B) {
				// Measure just the preframed registry, excluding any subsequent packet.
				s := &Server{Options: Options{Pack: &out.Pack{}}, full: make([]byte, size)}
				c := registryStream(b, s, &registryConn{dst: io.Discard}, encrypted)
				b.ReportAllocs()
				b.SetBytes(int64(size))
				for b.Loop() {
					c.out = nil // each session starts with its own output buffer
					c.sendRegistries(false)
					if err := c.flush(); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}
