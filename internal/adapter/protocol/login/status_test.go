package login

import (
	"bytes"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
	"unicode/utf16"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

func pipe(t testing.TB) (server, client net.Conn) {
	server, client = net.Pipe()
	t.Cleanup(func() { server.Close(); client.Close() })
	return server, client
}

var fullStatus = port.StatusReply{
	MOTD: text.Plain("A Minecraft Server"), Online: 1, Max: 20, Sample: []port.Profile{{ID: steve.ID, Name: "Steve"}},
	EnforcesSecure: true, Contact: "https://example.com",
}

func TestStatus(t *testing.T) {
	var seen port.StatusQuery
	reply := fullStatus
	d := &door{status: func(q port.StatusQuery) port.StatusReply { seen = q; return reply }}
	s := newServer(t, options(latest))

	c, done := dial(t, s, d)
	c.version.Protocol = 47
	c.handshake("play.example.com.", nextStatus)
	c.queue(statusRequest, nil)
	c.flush()
	b, err := c.reader.Next()
	const want = "00f1017b226465736372697074696f6e223a2241204d696e65637261667420536572766572222c22706c6179657273223a7b226d6178223a32302c226f6e6c696e65223a312c2273616d706c65223a5b7b226964223a2230303131323233332d343435352d363637372d383839392d616162626363646465656666222c226e616d65223a225374657665227d5d7d2c2276657273696f6e223a7b226e616d65223a2232362e342e31222c2270726f746f636f6c223a3737397d2c22656e666f7263657353656375726543686174223a747275652c22636f6e74616374223a2268747470733a2f2f6578616d706c652e636f6d227d"
	if err != nil || hex.EncodeToString(b) != want {
		t.Errorf("%s, %v", b, err)
	}
	if seen.Protocol != 47 || seen.Host != "play.example.com:25565" || seen.Remote != remote {
		t.Errorf("%+v", seen)
	}
	c.queue(pingRequest, func(w *wire.Writer) { w.I64(0x0102030405060708) })
	c.flush()
	if b, err := c.reader.Next(); err != nil || hex.EncodeToString(b) != "010102030405060708" {
		t.Errorf("%x, %v", b, err)
	}
	c.wantClosed()
	if session, err := receive(t, done); session != nil || err != nil {
		t.Error(session, err)
	}

	c, done = dial(t, s, d)
	c.handshake("localhost", nextStatus)
	c.queue(pingRequest, func(w *wire.Writer) { w.I64(5) })
	c.flush()
	if b, err := c.reader.Next(); err != nil || b[8] != 5 {
		t.Errorf("ping without request: %x, %v", b, err)
	}
	receive(t, done)

	c, done = dial(t, s, d)
	c.handshake("localhost", nextStatus)
	c.queue(statusRequest, nil)
	c.queue(statusRequest, nil)
	c.flush()
	c.reader.Next()
	c.wantClosed()
	if _, err := receive(t, done); err == nil {
		t.Error("second request accepted")
	}

	reply = port.StatusReply{Hidden: true}
	c, done = dial(t, s, d)
	c.handshake("localhost", nextStatus)
	c.queue(statusRequest, nil)
	c.flush()
	c.wantClosed()
	receive(t, done)
}

func TestStatusIcon(t *testing.T) {
	s := newServer(t, options(latest))
	b, err := s.statusResponse(port.StatusReply{Icon: []byte("png"), VersionName: "Gopher 26.4.1"})
	if err != nil || string(b) != `{"players":{"max":0,"online":0},"version":{"name":"Gopher 26.4.1","protocol":779},"favicon":"data:image/png;base64,cG5n"}` {
		t.Errorf("%s, %v", b, err)
	}
	b, err = s.statusResponse(port.StatusReply{Online: -1, Max: 5, VersionName: "Later", Protocol: 5})
	if err != nil || string(b) != `{"version":{"name":"Later","protocol":5}}` {
		t.Errorf("without numbers: %s, %v", b, err)
	}
	for _, reply := range []port.StatusReply{
		{Icon: make([]byte, 30000)},
		{Icon: make([]byte, 15000), MOTD: text.Plain(strings.Repeat("\U0001F600", 7000))},
	} {
		b, err = s.statusResponse(reply)
		if err != nil || strings.Contains(string(b), "favicon") {
			t.Errorf("%d bytes, %v", len(b), err)
		}
	}
}

// TestStatusOfOneServerAfterAnother asks one server, which may remember something, and a new one for each answer.
func TestStatusOfOneServerAfterAnother(t *testing.T) {
	s := newServer(t, options(latest))
	icons := [][]byte{nil, []byte("png"), []byte("other"), make([]byte, 23000), make([]byte, 24300), make([]byte, 24600), make([]byte, 30000)}
	words := []string{"", "Hello", strings.Repeat("\U0001F600", 7000), strings.Repeat("\u00e9", 6000), strings.Repeat("\u6f22", 12000)}
	for i := range 200 {
		icon := bytes.Clone(icons[i*i%11%len(icons)])
		reply := port.StatusReply{Icon: icon, MOTD: text.Plain(words[i%len(words)]), Online: i, Sample: []port.Profile{{Name: "Alice"}}}
		got, err := s.statusResponse(reply)
		if err != nil {
			t.Fatal(err)
		}
		want, err := (&Server{Options: s.Options, icon: new(atomic.Pointer[favicon])}).statusResponse(reply)
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("answer %d has %d bytes, that of a new server %d, %v", i, len(got), len(want), err)
		}
		if units := len(utf16.Encode([]rune(string(got)))); tooLong(got) != (units > wire.MaxString) {
			t.Errorf("answer %d has %d units, too long: %v", i, units, tooLong(got))
		}
		clear(icon) // a plugin may use its memory again
	}
}

func TestLegacyPing(t *testing.T) { synctest.Test(t, testLegacyPing) }

func testLegacyPing(t *testing.T) {
	const numbered = "ff002500a700310000003100320037000000320036002e0034002e0031000000410020004d0069006e006500630072006100660074002000530065007200760065007200000031000000320030"
	const classic = "ff001700410020004d0069006e006500630072006100660074002000530065007200760065007200a7003100a700320030"
	const newest = "fe01fa000b004d0043007c00500069006e00670048006f0073007400197f0009006c006f00630061006c0068006f00730074000063dd"
	s := newServer(t, options(latest))
	var seen port.StatusQuery
	d := &door{status: func(q port.StatusQuery) port.StatusReply { seen = q; return fullStatus }}
	for name, c := range map[string]struct {
		parts []string
		want  string
		host  string
	}{
		"before 1.4":    {[]string{"fe"}, classic, ""},
		"1.4":           {[]string{"fe01"}, numbered, ""},
		"1.6":           {[]string{newest}, numbered, "localhost:25565"},
		"1.6 in pieces": {[]string{"fe", "01fa000b00", newest[12:]}, numbered, "localhost:25565"},
	} {
		c1, done := dialPipe(t, s, d)
		for _, p := range c.parts {
			b, _ := hex.DecodeString(p)
			c1.conn.Write(b)
			time.Sleep(s.legacyWait / 4)
		}
		var got bytes.Buffer
		got.ReadFrom(c1.conn)
		if hex.EncodeToString(got.Bytes()) != c.want || seen.Host != c.host {
			t.Errorf("%s: %x for host %q", name, got.Bytes(), seen.Host)
		}
		if _, err := receive(t, done); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	c, _ := dialPipe(t, s, &door{status: func(port.StatusQuery) port.StatusReply { return port.StatusReply{Hidden: true} }})
	c.conn.Write([]byte{0xFE, 1})
	c.wantClosed()
}

func TestMappedAddress(t *testing.T) {
	var seen port.StatusQuery
	conn := &replay{}
	conn.Reset(append([]byte{legacyKind, 1, legacyMarker}, make([]byte, legacyHeader-3)...))
	mapped := netip.MustParseAddrPort("[::ffff:192.0.2.10]:50123")
	d := &door{status: func(q port.StatusQuery) port.StatusReply { seen = q; return fullStatus }}
	newServer(t, options(latest)).Accept(t.Context(), conn, mapped, d)
	if seen.Remote != remote {
		t.Errorf("address %v", seen.Remote)
	}
}

func TestModernFrameThatLooksLegacy(t *testing.T) {
	d := &door{status: func(q port.StatusQuery) port.StatusReply { return fullStatus }}
	s := newServer(t, options(latest))
	for _, frameLength := range []int{254, 254 + 128} {
		c, _ := dial(t, s, d)
		overhead := len("\x00\x8b\x06") + 2 + 2 + 1
		c.handshake(strings.Repeat("a", frameLength-overhead), nextStatus)
		c.queue(statusRequest, nil)
		if c.out[0] != 0xFE {
			t.Fatalf("frame starts with %x", c.out[:3])
		}
		c.flush()
		if b, err := c.reader.Next(); err != nil || len(b) < 100 {
			t.Errorf("%d: %x, %v", frameLength, b, err)
		}
	}
}

func TestTypedHost(t *testing.T) {
	for host, want := range map[string]string{
		"localhost":                  "localhost:25565",
		"play.example.com.":          "play.example.com:25565",
		"2001:db8::1":                "[2001:db8::1]:25565",
		"example.com\x00FML3\x00":    "example.com:25565",
		"example.com\x001.2.3.4\x00": "example.com:25565",
		"node1.example.com?_o=play.example.com%3A25570": "play.example.com:25570",
		"node1.example.com?_o=play.example.com":         "play.example.com:25565",
		"node1.example.com?_o=play.example.com%3Aport":  "node1.example.com:25565",
		"node1.example.com?_o=play.example.com%3A70000": "node1.example.com:25565",
		"example.com?key=value":                         "example.com:25565",
		"example.com?%zz":                               "example.com:25565",
		"":                                              ":25565",
	} {
		if got := (intention{host: host, port: 25565}).typed(); got != want {
			t.Errorf("%q: %s", host, got)
		}
	}
}

// The hosts and answers are those of the official 26.4.1 with allowed-connection-ids=front, back,a b.
func TestIDOfConnection(t *testing.T) {
	s := newServer(t, options(latest))
	for host, opens := range map[string]bool{
		"localhost?_id=front":                         true,
		"localhost?_id=back":                          true,
		"localhost?x=1&_id=front&y":                   true,
		"localhost?_id=%66ront":                       true,
		"localhost?_id=a%20b":                         true,
		"localhost?_id=a+b":                           true,
		"localhost?_o=play.example%3A25565&_id=front": true,
		"localhost?_id=side&_id=front":                true,
		"localhost?_id=front&_id=side":                false,
		"localhost?_id=front&%zz=1":                   false,
		"localhost?_id=front%2Cback":                  false,
		"localhost?_id=FRONT":                         false,
		"localhost?_id=side":                          false,
		"localhost?_id=":                              false,
		"localhost":                                   false,
		"front@localhost":                             false,
		"front@localhost?_id=side":                    false,
	} {
		d := &door{
			opens:  func(id string) bool { return slices.Contains([]string{"front", "back", "a b"}, id) },
			status: func(port.StatusQuery) port.StatusReply { return fullStatus },
		}
		for _, next := range []int32{nextStatus, nextLogin} {
			c, done := dial(t, s, d)
			if next == nextLogin {
				c.version.Protocol-- // an answer says so
			}
			c.handshake(host, next)
			if next == nextStatus {
				c.queue(statusRequest, nil)
			}
			c.flush()
			if opens {
				if b, err := c.reader.Next(); err != nil || len(b) < 20 {
					t.Errorf("%s, %d: %x, %v", host, next, b, err)
				}
				c.conn.Close()
			} else if b, err := c.reader.Next(); !errors.Is(err, io.EOF) {
				t.Errorf("%s, %d: %x, %v, want the end", host, next, b, err)
			}
			if session, err := receive(t, done); session != nil || !opens && err != nil {
				t.Errorf("%s, %d: %v, %v", host, next, session, err)
			}
		}
	}
}

func TestComponentJSON(t *testing.T) {
	for snbt, want := range map[string]string{
		`"plain \"quoted\""`:                                          `"plain \"quoted\""`,
		`{color:"red",text:"hi",bold:1b,italic:0b}`:                   `{"color":"red","text":"hi","bold":true,"italic":false}`,
		`{with:[{"":"Steve"},{"":5}],translate:"chat.type.text"}`:     `{"with":["Steve",5],"translate":"chat.type.text"}`,
		`{hover_event:{action:"show_entity",uuid:[I;1,-2],count:3b}}`: `{"hover_event":{"action":"show_entity","uuid":[1,-2],"count":3}}`,
		`{a:1.5f,b:-2.25d,c:[L;3L],d:[B;-1b],e:[]}`:                   `{"a":1.5,"b":-2.25,"c":[3],"d":[-1],"e":[]}`,
	} {
		v, err := nbt.Parse(snbt)
		if err != nil {
			t.Fatal(snbt, err)
		}
		if got := string(appendJSON(nil, v)); got != want {
			t.Errorf("%s\n got %s\nwant %s", snbt, got, want)
		}
	}
	if got := string(appendJSON(nil, nil)); got != `""` {
		t.Error(got)
	}
	v, _ := nbt.Parse(`{text:"a",extra:["b",{translate:"c",fallback:"d"},{translate:"e",extra:["f"]}]}`)
	if got := plain(v); got != "abdef" {
		t.Error(got)
	}
}
