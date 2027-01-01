package login

import (
	"bytes"
	"io"
	"net"
	"net/netip"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/app/port"
)

// FuzzTalk is a client that keeps to the rules up to a point, with encryption and compression, and sends anything from then on.
func FuzzTalk(f *testing.F) {
	var servers []*Server
	for _, v := range versions {
		o := options(v)
		o.Online, o.Threshold = true, 64
		o.Auth = verifier(func(string, string, netip.Addr) (port.Profile, error) { return steve, nil })
		servers = append(servers, newServer(f, o))
	}
	packets := func(list ...[]byte) (b []byte) {
		for _, p := range list {
			b = append(append(b, byte(len(p))), p...)
		}
		return b
	}
	pack := &wire.Writer{}
	pack.VarInt(7)
	(&client{version: latest}).vanillaPack(pack)
	brand := &wire.Writer{}
	brand.VarInt(2)
	brand.String("minecraft:brand")
	brand.String("vanilla")
	for i := range servers {
		f.Add(uint8(i), uint8(0), packets([]byte{1, 1, 5, 1, 7}))
		f.Add(uint8(i), uint8(1), packets([]byte{3}, brand.B, pack.B, []byte{3}, []byte{0x0d}))
		f.Add(uint8(i), uint8(2), packets(brand.B, pack.B, []byte{4, 0, 0, 0, 0, 0, 0, 0, 1}, []byte{6, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, []byte{8, 3, 'a', ':', 'b', 0}, []byte{9}, []byte{3}))
		f.Add(uint8(i), uint8(3), packets(pack.B, []byte{3}, []byte{0x0d}))
	}
	f.Fuzz(func(t *testing.T, server, stage uint8, body []byte) {
		c, done := dial(t, servers[int(server)%len(servers)], &door{})
		conn := c.conn.(*net.TCPConn)
		conn.SetLinger(0) // or the system runs out of ports
		c.hello("Steve")
		if stage %= 4; stage > 0 {
			c.exchange("Steve")
		}
		if stage > 1 {
			c.login()
		}
		if stage > 2 {
			for range 3 {
				if _, _, err := c.read(); err != nil {
					t.Fatal(err)
				}
			}
		}
		go func() { _, _ = io.Copy(io.Discard, c.conn) }()
		for r := bytes.NewReader(body); r.Len() > 0; {
			n, _ := r.ReadByte()
			packet, _ := io.ReadAll(io.LimitReader(r, int64(n)))
			if c.out, _ = c.frames.Append(c.out[:0], packet, c.threshold); c.encrypt != nil {
				c.encrypt.XORKeyStream(c.out, c.out)
			}
			if _, err := c.conn.Write(c.out); err != nil {
				break
			}
		}
		conn.CloseWrite()
		if s, err := receive(t, done); s != nil && err != nil {
			t.Error("session and error")
		}
	})
}
