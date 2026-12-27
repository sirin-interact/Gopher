package network

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math/rand/v2"
	"net"
	"net/netip"
	"runtime"
	"strings"
	"testing"
)

func binaryHeader(command, family byte, body ...byte) string {
	b := append(bytes.Clone(proxySignature), command, family)
	return string(append(binary.BigEndian.AppendUint16(b, uint16(len(body))), body...))
}

func TestProxyHeader(t *testing.T) {
	v4 := []byte{198, 51, 100, 7, 192, 0, 2, 1, 0x13, 0x88, 0x63, 0xDD}
	v6 := append(append(netip.MustParseAddr("2001:db8::7").AsSlice(), make([]byte, 16)...), 0x13, 0x88, 0x63, 0xDD)
	for header, want := range map[string]string{
		"PROXY TCP4 198.51.100.7 192.0.2.1 5000 25565\r\n":  "198.51.100.7:5000",
		"PROXY TCP6 2001:db8::7 2001:db8::1 5000 25565\r\n": "[2001:db8::7]:5000",
		"PROXY UNKNOWN\r\n":                                    "",
		"PROXY UNKNOWN ffff::1 ffff::2 1 2\r\n":                "",
		binaryHeader(proxyRemote, proxyTCP4, v4...):            "198.51.100.7:5000",
		binaryHeader(proxyRemote, proxyTCP4, append(v4, 1)...): "198.51.100.7:5000",
		binaryHeader(proxyRemote, proxyTCP6, v6...):            "[2001:db8::7]:5000",
		binaryHeader(proxyLocal, 0):                            "",
		binaryHeader(proxyRemote, 0x31, make([]byte, 216)...):  "",
	} {
		r := strings.NewReader(header + "rest")
		got, err := readProxyHeader(r)
		if err != nil || got.IsValid() != (want != "") || want != "" && got.String() != want {
			t.Errorf("%q: %v, %v", header, got, err)
		}
		if rest, _ := io.ReadAll(r); string(rest) != "rest" {
			t.Errorf("%q: %q is left", header, rest)
		}
	}
	for _, header := range []string{
		"", "PROXY", "\x10\x00\x8b\x06\x09localhost\x63\xdd\x02", "PROXY TCP4 198.51.100.7 192.0.2.1 5000 25565\n",
		"PROXY TCP4 198.51.100.7 192.0.2.1 65536 25565\r\n", "PROXY TCP4 2001:db8::7 192.0.2.1 5000 25565\r\n",
		"PROXY TCP6 198.51.100.7 192.0.2.1 5000 25565\r\n", "PROXY TCP4 198.51.100.7 192.0.2.1 5000\r\n",
		"PROXY UDP4 198.51.100.7 192.0.2.1 5000 25565\r\n", "PROXY TCP6 fe80::1%eth0 ::1 5000 25565\r\n",
		"PROXY " + strings.Repeat("x", 200) + "\r\n", binaryHeader(proxyRemote, proxyTCP4, v4[:11]...), binaryHeader(proxyRemote, proxyTCP6, v4...),
		binaryHeader(0x11, proxyTCP4, v4...), binaryHeader(0x22, proxyTCP4, v4...), binaryHeader(proxyRemote, proxyTCP4, v4...)[:20],
	} {
		if got, err := readProxyHeader(strings.NewReader(header)); err == nil {
			t.Errorf("%q: accepted as %v", header, got)
		}
	}
}

func TestHeaderCannotClaimMemory(t *testing.T) {
	const runs = 100
	head := binary.BigEndian.AppendUint16([]byte(string(proxySignature)+"\x21\x11"), 65535)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	for range runs {
		if _, err := readProxyHeader(bytes.NewReader(head)); !errors.Is(err, io.EOF) {
			t.Fatal(err)
		}
	}
	runtime.ReadMemStats(&after)
	if each := (after.TotalAlloc - before.TotalAlloc) / runs; each > 16<<10 {
		t.Errorf("%d bytes used for a header of %d", each, len(head))
	}
}

func FuzzProxyHeader(f *testing.F) {
	f.Add([]byte("PROXY TCP4 198.51.100.7 192.0.2.1 5000 25565\r\n"))
	f.Add([]byte(binaryHeader(proxyRemote, proxyTCP4, make([]byte, 12)...)))
	f.Fuzz(func(t *testing.T, b []byte) {
		addr, err := readProxyHeader(bytes.NewReader(b))
		if err != nil && addr.IsValid() {
			t.Errorf("%v although %v", addr, err)
		}
	})
}

// tcpPair returns both ends of a loopback connection.
func tcpPair(t testing.TB) (server, client *net.TCPConn) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	c, err := net.Dial("tcp", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	s, err := l.Accept()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close(); c.Close() })
	return s.(*net.TCPConn), c.(*net.TCPConn)
}

func TestGate(t *testing.T) {
	hello := []byte("hello")
	refused := errors.New("refused")
	for name, c := range map[string]struct {
		handshake []byte
		asked     bool
	}{
		"status":      {[]byte{3, 0, 7, 1}, false},
		"login":       {[]byte{3, 0, 7, 2}, true},
		"transfer":    {[]byte{3, 0, 7, 3}, true},
		"long":        {append([]byte{0xAC, 2}, append(make([]byte, 299), 2)...), true},
		"empty":       {[]byte{0}, true},
		"legacy ping": {[]byte{0xFE, 1}, false},
	} {
		for _, err := range []error{nil, refused} {
			server, client := tcpPair(t)
			client.Write(append(bytes.Clone(c.handshake), hello...))
			client.CloseWrite()
			asked := 0
			g := &gate{TCPConn: server, admit: func() error { asked++; return err }}
			var got []byte
			failed := false
			for {
				b := make([]byte, 1+rand.IntN(400))
				n, e := g.Read(b)
				got = append(got, b[:n]...)
				if e == refused {
					failed = true
					if len(got) != len(c.handshake) {
						t.Errorf("%s: refused after %d bytes", name, len(got))
					}
					continue
				}
				if e != nil {
					break
				}
			}
			if !bytes.Equal(got, append(bytes.Clone(c.handshake), hello...)) || (asked == 1) != c.asked || failed != (c.asked && err != nil) {
				t.Errorf("%s: read %x, asked %d times, failed %v", name, got, asked, failed)
			}
		}
	}
}
