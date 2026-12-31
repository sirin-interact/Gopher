package rawpipe

import (
	"bytes"
	"net"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/ring"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/crypt"
)

// Every occurrence must reach both the interceptor and the client, including
// repeats after another connection has encrypted the same compressed frame.
func TestRepeatsAcrossConnections(t *testing.T) {
	h := newHub(t)
	plugin := attach(t, h, true)
	body := strings.Repeat("repeat", 220)
	changed := body[:len(body)-1] + "!"
	for _, id := range []byte{1, 2} {
		s, p := pair(t, h)
		secret := bytes.Repeat([]byte{id}, 16)
		send, _ := crypt.NewEncrypter(secret, secret)
		recv, _ := crypt.NewDecrypter(secret, secret)
		s.Secure(&crypt.Session{Encrypt: send, Decrypt: recv})
		p.encrypt, _ = crypt.NewEncrypter(secret, secret)
		decrypt, _ := crypt.NewDecrypter(secret, secret)
		p.reader.SetDecrypter(decrypt)
		s.Compress(256, false)
		s.threshold, p.threshold = 256, 256
		s.reader.SetCompression(256)
		p.reader.SetCompression(256)
		s.play()
		s.send(body, body, body, changed, body)
		p.want(body+"+", body+"+", body+"+", changed+"+", body+"+")
		p.send(body, body, body, changed, body)
		s.want(body+"+", body+"+", body+"+", changed+"+", body+"+")
	}
	if in, out := plugin.count(ring.PacketIn), plugin.count(ring.PacketOut); in != 10 || out != 10 {
		t.Fatalf("interceptor saw %d in, %d out", in, out)
	}
}

// A mark must be able to reach the connection while the input waits.
// Check all three ways out of the wait without relying on wall-clock delays.
func TestBlockedArrival(t *testing.T) {
	for _, wake := range []string{"mark", "detach", "close"} {
		t.Run(wake, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := newHub(t)
				c := newConn(h, 1, nil)
				h.conns[1] = c
				c.answer(ring.AnswerDivert)
				h.Attach(func(uint16, uint32, []byte) bool { return true })
				c.inject = func([]byte) {}
				if err := c.arrive(make([]byte, inboxSlow+1), true); err != nil {
					t.Fatal(err)
				}
				result := make(chan error, 1)
				go func() { result <- c.arrive([]byte{9}, true) }()
				synctest.Wait()
				if h.flow.waiting != 1 {
					t.Fatal("input bypassed the flow limit")
				}
				var want error
				switch wake {
				case "mark":
					c.passed(c.note[:])
				case "detach":
					h.Detach()
				case "close":
					c.stopInput(net.ErrClosed)
					want = net.ErrClosed
				}
				if err := <-result; err != want {
					t.Fatalf("arrival: %v, want %v", err, want)
				}
				if wake == "detach" && !bytes.Equal(c.in.b, []byte{1, 9}) {
					t.Fatal("did not switch back to direct delivery")
				}
				h.Detach()
				if h.flow.waiting != 0 || h.flow.total != 0 || c.flying != 0 {
					t.Fatal("unreleased input credit")
				}
			})
		})
	}
}
