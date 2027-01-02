package manage

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

const secret = "aB3aB3aB3aB3aB3aB3aB3aB3aB3aB3aB3aB3aB3a"

type entries []port.Access

func (l *entries) Get(id string) (port.Access, bool) {
	for _, a := range *l {
		if a.ID == id {
			return a, true
		}
	}
	return port.Access{}, false
}

func (l *entries) Put(a port.Access) error { _ = l.Remove(a.ID); *l = append(*l, a); return nil }

func (l *entries) Remove(id string) error {
	kept := entries{}
	for _, a := range *l {
		if a.ID != id {
			kept = append(kept, a)
		}
	}
	*l = kept
	return nil
}

func (l *entries) Empty() bool        { return len(*l) == 0 }
func (l *entries) All() []port.Access { return append([]port.Access(nil), *l...) }

// town is a server with nothing but its lists.
type town struct {
	mu                        sync.Mutex
	online                    []port.Profile
	ops, allowed, bans, addrs entries
	set                       Properties
	rules                     []Rule
	said                      []string
	saves                     uint64
	stopped                   bool
}

var (
	alice = port.Profile{ID: [16]byte{1, 15: 1}, Name: "Alice"}
	bob   = port.Profile{ID: [16]byte{2, 15: 2}, Name: "Bob"}
)

func (b *town) Do(_ context.Context, f func()) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	f()
	return nil
}

func (b *town) SetProperty(_ context.Context, name, value string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	switch name {
	case "max-players":
		_, err := fmt.Sscan(value, &b.set.MaxPlayers)
		return err
	case "status-heartbeat-interval":
		_, err := fmt.Sscan(value, &b.set.HeartbeatSeconds)
		return err
	case "motd":
		b.set.MOTD = value
		return nil
	}
	return errors.New("disk full")
}

func (b *town) Online() []port.Profile { return b.online }
func (b *town) AddrOf(id [16]byte) netip.Addr {
	return netip.AddrFrom4([4]byte{10, 0, 0, id[0]})
}

func (b *town) Find(who string, done func(port.Profile, bool)) {
	for _, p := range []port.Profile{alice, bob} {
		if strings.EqualFold(p.Name, who) || entity.UUID(p.ID).String() == who {
			go done(p, true)
			return
		}
	}
	done(port.Profile{}, false)
}

func (b *town) Kick(id [16]byte, why text.Text) {
	for i, p := range b.online {
		if p.ID == id {
			b.online = append(b.online[:i:i], b.online[i+1:]...)
			b.said = append(b.said, fmt.Sprintf("kick %s %v", p.Name, why))
			return
		}
	}
}

func (b *town) Say(what text.Text, bar bool, to [][16]byte) {
	b.said = append(b.said, fmt.Sprintf("say %v %v %d", what, bar, len(to)))
}
func (b *town) Ops() port.AccessList             { return &b.ops }
func (b *town) Allowed() port.AccessList         { return &b.allowed }
func (b *town) Bans() port.AccessList            { return &b.bans }
func (b *town) BannedAddresses() port.AccessList { return &b.addrs }
func (b *town) Promoted([16]byte)                {}
func (b *town) KickUnlisted()                    {}
func (b *town) Properties() Properties           { return b.set }
func (b *town) SetAutosave(on bool)              { b.set.Autosave = on }
func (b *town) SetDifficulty(d uint8)            { b.set.Difficulty = d }
func (b *town) SetAllowlist(on, enforced bool) {
	b.set.UseAllowlist, b.set.EnforceAllowlist = on, enforced
}
func (b *town) SetIdleTimeout(minutes int) { b.set.IdleMinutes = minutes }
func (b *town) Rules() []Rule              { return b.rules }
func (b *town) SetRule(name key.Key, value int32) {
	for i := range b.rules {
		if b.rules[i].Name == name {
			b.rules[i].Value = value
		}
	}
}
func (b *town) Save(_ bool, done func(error)) { b.saves++; done(nil) }
func (b *town) Stop()                         { b.stopped = true }
func (b *town) Saves() (begun, done uint64)   { return b.saves, b.saves }
func (b *town) Visits() uint64                { return 0 }

type rig struct {
	*testing.T
	town *town
	addr string
	stop func()
}

func start(t *testing.T, change func(*Server)) *rig {
	b := &town{online: []port.Profile{alice}, rules: []Rule{{Name: "minecraft:keep_inventory", Switch: true, Max: 1}, {Name: "minecraft:random_tick_speed", Max: 1 << 30, Value: 3}}}
	s := &Server{Secret: secret, Origins: []string{"https://panel.example"}, Backend: b, Version: Version{"26.4.1", 779}, Warnf: t.Logf, every: 5 * time.Millisecond}
	if change != nil {
		change(s)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Serve(ctx, l) }()
	stop := sync.OnceFunc(func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	t.Cleanup(stop)
	return &rig{t, b, l.Addr().String(), stop}
}

// guest is a client that looks closely.
type guest struct {
	*rig
	conn net.Conn
	in   *bufio.Reader
	id   int
	told []string
}

func (r *rig) dial(conn net.Conn, headers ...string) (*guest, *http.Response) {
	r.Helper()
	_ = conn.SetDeadline(time.Now().Add(20 * time.Second))
	r.Cleanup(func() { _ = conn.Close() })
	q := "GET / HTTP/1.1\r\nHost: x\r\nUpgrade: websocket\r\nConnection: keep-alive, Upgrade\r\nSec-WebSocket-Version: 13\r\nSec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\n"
	for _, h := range headers {
		q += h + "\r\n"
	}
	if _, err := io.WriteString(conn, q+"\r\n"); err != nil {
		r.Fatal(err)
	}
	in := bufio.NewReader(conn)
	answer, err := http.ReadResponse(in, nil)
	if err != nil {
		r.Fatal(err)
	}
	return &guest{rig: r, conn: conn, in: in}, answer
}

func (r *rig) connect(headers ...string) (*guest, *http.Response) {
	r.Helper()
	conn, err := net.Dial("tcp", r.addr)
	if err != nil {
		r.Fatal(err)
	}
	return r.dial(conn, headers...)
}

func (r *rig) enter() *guest {
	r.Helper()
	g, answer := r.connect("Authorization: Bearer " + secret)
	if answer.StatusCode != http.StatusSwitchingProtocols || answer.Header.Get("Sec-WebSocket-Accept") != "s3pPLMBiTxaQ9kYGzzhZRbK+xOo=" {
		r.Fatalf("got %+v", answer)
	}
	return g
}

func (g *guest) frame(head byte, body string) {
	g.Helper()
	b := []byte{head}
	if len(body) < 126 {
		b = append(b, 0x80|byte(len(body)))
	} else {
		b = binary.BigEndian.AppendUint64(append(b, 0x80|127), uint64(len(body)))
	}
	mask := [4]byte{1, 2, 3, 4}
	b = append(b, mask[:]...)
	for i := range len(body) {
		b = append(b, body[i]^mask[i&3])
	}
	if _, err := g.conn.Write(b); err != nil {
		g.Fatal(err)
	}
}

func (g *guest) read() (kind byte, body []byte) {
	g.Helper()
	head := make([]byte, 2)
	if _, err := io.ReadFull(g.in, head); err != nil {
		g.Fatal(err)
	}
	size := uint64(head[1])
	switch size {
	case 126:
		b := make([]byte, 2)
		_, _ = io.ReadFull(g.in, b)
		size = uint64(binary.BigEndian.Uint16(b))
	case 127:
		b := make([]byte, 8)
		_, _ = io.ReadFull(g.in, b)
		size = binary.BigEndian.Uint64(b)
	}
	body = make([]byte, size)
	if _, err := io.ReadFull(g.in, body); err != nil {
		g.Fatal(err)
	}
	return head[0] & 0x0F, body
}

// send returns the answer to a message. Notifications on the way are kept.
func (g *guest) send(message string) string {
	g.Helper()
	g.frame(0x81, message)
	return g.answered()
}

func (g *guest) answered() string {
	for {
		kind, body := g.read()
		if kind != frameText {
			g.Fatalf("got a frame of kind %d: %q", kind, body)
		}
		if strings.Contains(string(body), `"method":"`+notification) {
			g.told = append(g.told, string(body))
			continue
		}
		return string(body)
	}
}

func (g *guest) call(method, params string) string {
	g.Helper()
	g.id++
	if params != "" {
		params = `,"params":` + params
	}
	got := g.send(fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"minecraft:%s"%s}`, g.id, method, params))
	rest, ok := strings.CutPrefix(got, fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,`, g.id))
	if !ok {
		g.Fatalf("%s: got %s", method, got)
	}
	return strings.TrimSuffix(rest, "}")
}

func (g *guest) hear(name string) string {
	g.Helper()
	for i, x := range g.told {
		if strings.Contains(x, notification+name+`"`) {
			g.told = append(g.told[:i:i], g.told[i+1:]...)
			return x
		}
	}
	for {
		if _, body := g.read(); strings.Contains(string(body), notification+name+`"`) {
			return string(body)
		} else {
			g.told = append(g.told, string(body))
		}
	}
}

func TestWhoMayManage(t *testing.T) {
	r := start(t, nil)
	for _, x := range []struct {
		headers  []string
		status   int
		protocol string
	}{
		{nil, 401, ""}, {[]string{"Authorization: Bearer x"}, 401, ""}, {[]string{"Authorization: Bearer "}, 401, ""}, {[]string{"Authorization: Basic " + secret}, 401, ""},
		{[]string{"Authorization: Bearer " + secret}, 101, ""},
		{[]string{"Sec-WebSocket-Protocol: minecraft-v1, " + secret}, 401, ""},
		{[]string{"Sec-WebSocket-Protocol: minecraft-v1, " + secret, "Origin: https://evil.example"}, 401, ""},
		{[]string{"Sec-WebSocket-Protocol: minecraft-v1, wrong", "Origin: https://panel.example"}, 401, ""},
		{[]string{"Sec-WebSocket-Protocol: minecraft-v1, " + secret, "Origin: https://panel.example"}, 101, "minecraft-v1"},
	} {
		if _, a := r.connect(x.headers...); a.StatusCode != x.status || a.Header.Get("Sec-WebSocket-Protocol") != x.protocol {
			t.Errorf("%q: got %d, %q", x.headers, a.StatusCode, a.Header.Get("Sec-WebSocket-Protocol"))
		}
	}
	a, err := http.Get("http://" + r.addr)
	if err != nil || a.StatusCode != 401 {
		t.Errorf("got %v, %v", a, err)
	}
}

func TestMethods(t *testing.T) {
	g := start(t, nil).enter()
	a, b := `{"id":"01000000-0000-0000-0000-000000000001","name":"Alice"}`, `{"id":"02000000-0000-0000-0000-000000000002","name":"Bob"}`
	for _, x := range []struct{ method, params, want string }{
		{"allowlist", "", `"result":[]`},
		{"allowlist/add", `[[{"name":"bob"}]]`, `"result":[` + b + `]`},
		{"allowlist/set", `{"players":[{"id":"01000000000000000000000000000001"},{"name":"Nobody"}]}`, `"result":[` + a + `]`},
		{"allowlist/add", `[[{}]]`, `"error":{"code":-32602,"message":"Invalid params","data":"a player has neither an id nor a name"}`},
		{"allowlist/remove", `[[{"name":"ALICE"}]]`, `"result":[]`},
		{"operators/add", `[[{"player":` + b + `,"permissionLevel":2,"bypassesPlayerLimit":true}]]`, `"result":[{"player":` + b + `,"permissionLevel":2,"bypassesPlayerLimit":true}]`},
		{"operators/add", `[[{"player":` + b + `,"permissionLevel":9}]]`, `"error":{"code":-32602,"message":"Invalid params","data":"the level 9 is not from 0 to 4"}`},
		{"operators/clear", "", `"result":[]`},
		{"bans/add", `[[{"player":{"name":"Alice"},"reason":"no","expires":"2099-01-02T03:04:05Z"}]]`, `"result":[{"player":` + a + `,"reason":"no","source":"Management server","expires":"2099-01-02T03:04:05Z"}]`},
		{"players", "", `"result":[]`},
		{"bans/add", `[[{"player":{"name":"Alice"},"expires":"soon"}]]`, `"error":{"code":-32602,"message":"Invalid params","data":"\"soon\" is no time such as 2026-01-31T12:00:00Z"}`},
		{"bans/remove", `[[{"name":"Alice"}]]`, `"result":[]`},
		{"ip_bans/add", `[[{"ip":"10.0.0.9","source":"me"}]]`, `"result":[{"ip":"10.0.0.9","source":"me"}]`},
		{"ip_bans/add", `[[{"player":{"name":"Zoe"}}]]`, `"error":{"code":-32602,"message":"Invalid params","data":"a ban has neither an address nor a player who is online"}`},
		{"ip_bans/remove", `[["::ffff:10.0.0.9"]]`, `"result":[]`},
		{"ip_bans/add", `[[{"ip":"2001:db8::9","source":"me"}]]`, `"result":[{"ip":"2001:db8:0:0:0:0:0:9","source":"me"}]`},
		{"ip_bans/remove", `[["2001:DB8::9"]]`, `"result":[]`},
		{"server/status", "", `"result":{"started":true,"version":{"name":"26.4.1","protocol":779}}`},
		{"server/save", `[true]`, `"result":true`},
		{"server/save", ``, `"error":{"code":-32602,"message":"Invalid params","data":"minecraft:server/save needs the parameter flush"}`},
		{"server/system_message", `[{"message":{"literal":"hi <b>"},"overlay":true}]`, `"result":true`},
		{"server/system_message", `[{"message":{"literal":"hi"},"receivingPlayers":[` + b + `]}]`, `"result":false`},
		{"serversettings/max_players/set", `[7]`, `"result":7`},
		{"serversettings/max_players/set", `["7"]`, `"error":{"code":-32602,"message":"Invalid params","data":"the parameter has another form: json: cannot unmarshal string into Go value of type int"}`},
		{"serversettings/motd/set", `["A \"word\""]`, `"result":"A \"word\""`},
		{"serversettings/view_distance/set", `[7]`, `"error":{"code":-32603,"message":"Internal error","data":"disk full"}`},
		{"serversettings/difficulty/set", `["hard"]`, `"result":"hard"`},
		{"serversettings/difficulty/set", `["harder"]`, `"error":{"code":-32602,"message":"Invalid params","data":"\"harder\" is no difficulty"}`},
		{"serversettings/player_idle_timeout/set", `[61]`, `"result":120`},
		{"serversettings/use_allowlist/set", `[true]`, `"result":true`},
		{"serversettings/enforce_allowlist", ``, `"result":false`},
		{"gamerules", "", `"result":[{"key":"minecraft:keep_inventory","type":"boolean","value":false},{"key":"minecraft:random_tick_speed","type":"integer","value":3}]`},
		{"gamerules/update", `[{"key":"keep_inventory","value":true}]`, `"result":{"key":"minecraft:keep_inventory","type":"boolean","value":true}`},
		{"gamerules/update", `[{"key":"minecraft:random_tick_speed","value":"5"}]`, `"result":{"key":"minecraft:random_tick_speed","type":"integer","value":5}`},
		{"gamerules/update", `[{"key":"minecraft:random_tick_speed","value":true}]`, `"error":{"code":-32602,"message":"Invalid params","data":"true is no value for the game rule minecraft:random_tick_speed"}`},
		{"foo/bar", "", `"error":{"code":-32601,"message":"Method not found","data":"Method not found: minecraft:foo/bar"}`},
		{"server/stop", "", `"result":true`},
	} {
		if got := g.call(x.method, x.params); got != x.want {
			t.Errorf("%s %s:\n got %s\nwant %s", x.method, x.params, got, x.want)
		}
	}
	g.town.mu.Lock()
	defer g.town.mu.Unlock()
	if got := strings.Join(g.town.said, "; "); !g.town.stopped || !strings.Contains(got, "kick Alice") || !strings.Contains(got, "say {hi <b>} true 0") {
		t.Errorf("stopped: %v, %s", g.town.stopped, got)
	}
}

func TestMessages(t *testing.T) {
	g := start(t, nil).enter()
	for message, want := range map[string]string{
		`{"method":`: `{"jsonrpc":"2.0","id":null,"error":{"code":-32700,"message":"Parse error"}}`, ``: `{"jsonrpc":"2.0","id":null,"error":{"code":-32700,"message":"Parse error"}}`,
		`{"id":1}`: `{"jsonrpc":"2.0","id":null,"error":{"code":-32600,"message":"Invalid Request"}}`, `[]`: `{"jsonrpc":"2.0","id":null,"error":{"code":-32600,"message":"Invalid Request"}}`,
		`7`: `{"jsonrpc":"2.0","id":null,"error":{"code":-32600,"message":"Invalid Request"}}`,
		`[{"method":"minecraft:serversettings/motd","id":"a"},{"method":"minecraft:serversettings/motd"},3]`: `[{"jsonrpc":"2.0","id":"a","result":""},{"jsonrpc":"2.0","id":null,"error":{"code":-32600,"message":"Invalid Request"}}]`,
	} {
		if got := g.send(message); got != want {
			t.Errorf("%s: got %s, want %s", message, got, want)
		}
	}
	// In parts, with a ping between them.
	g.frame(0x01, `{"method":"minecraft:serversettings`)
	g.frame(0x89, "you?")
	g.frame(0x80, `/motd","id":5}`)
	if kind, body := g.read(); kind != framePong || string(body) != "you?" {
		t.Errorf("the ping is answered with %d %q", kind, body)
	}
	if got := g.answered(); got != `{"jsonrpc":"2.0","id":5,"result":""}` {
		t.Errorf("got %s", got)
	}
	g.frame(0x88, "\x03\xe8")
	if kind, body := g.read(); kind != frameClose || string(body) != "\x03\xe8" {
		t.Errorf("the farewell is answered with %d %q", kind, body)
	}
}

func TestBrokenFrames(t *testing.T) {
	r := start(t, nil)
	for name, x := range map[string]struct {
		frame string
		code  uint16
	}{
		"no mask": {"\x81\x01a", closeProtocol}, "flags": {"\xC1\x80\x00\x00\x00\x00", closeProtocol}, "binary": {"\x82\x80\x00\x00\x00\x00", closeKind}, "no beginning": {"\x80\x80\x00\x00\x00\x00", closeProtocol},
		"huge": {"\x81\xFF\x7F\xFF\xFF\xFF\xFF\xFF\xFF\xFF", closeLarge}, "long ping": {"\x89\xFE\x01\x00", closeProtocol}, "no text": {"\x81\x81\x00\x00\x00\x00\xFF", closeText},
	} {
		g := r.enter()
		if _, err := g.conn.Write([]byte(x.frame)); err != nil {
			t.Fatal(err)
		}
		if kind, body := g.read(); kind != frameClose || binary.BigEndian.Uint16(body) != x.code {
			t.Errorf("%s: got %d %x", name, kind, body)
		}
	}
}

func TestNotifications(t *testing.T) {
	r := start(t, nil)
	g, other := r.enter(), r.enter()
	g.call("operators/add", `[[{"player":{"name":"Bob"}}]]`)
	if got := other.hear("operators/added"); got != `{"jsonrpc":"2.0","method":"minecraft:notification/operators/added","params":[{"player":{"id":"02000000-0000-0000-0000-000000000002","name":"Bob"},"permissionLevel":0,"bypassesPlayerLimit":false}]}` {
		t.Errorf("got %s", got)
	}
	_ = r.town.Do(context.Background(), func() {
		r.town.online = []port.Profile{bob}
		r.town.addrs, r.town.bans = entries{{ID: "10.0.0.1"}}, entries{{ID: entity.UUID(alice.ID).String(), Name: "Alice"}}
		r.town.allowed = entries{{ID: entity.UUID(bob.ID).String(), Name: "Bob"}}
		r.town.rules[1].Value = 9
		r.town.saves++
	})
	for name, want := range map[string]string{
		"players/joined": `"Bob"`, "players/left": `"Alice"`, "bans/added": `{"player":{"id"`, "ip_bans/added": `{"ip":"10.0.0.1"}`, "allowlist/added": `"Bob"`,
		"gamerules/updated": `"value":9`, "server/saving": "", "server/saved": "",
	} {
		if got := g.hear(name); !strings.Contains(got, want) {
			t.Errorf("%s: got %s", name, got)
		}
	}
	_ = r.town.Do(context.Background(), func() { r.town.addrs, r.town.bans, r.town.allowed, r.town.ops = nil, nil, nil, nil })
	for name, want := range map[string]string{"bans/removed": `[{"id":"01`, "ip_bans/removed": `["10.0.0.1"]`, "allowlist/removed": `"Bob"`, "operators/removed": `"Bob"`} {
		if got := g.hear(name); !strings.Contains(got, want) {
			t.Errorf("%s: got %s", name, got)
		}
	}
	g.call("serversettings/status_heartbeat_interval/set", "[1]")
	if got := g.hear("server/status"); !strings.Contains(got, `"started":true`) {
		t.Errorf("got %s", got)
	}
	r.stop()
	g.hear("server/stopping")
}

// TestTheLastSave looks at clients that stay until the world is on the disk, as the official server lets them.
func TestTheLastSave(t *testing.T) {
	for _, good := range []bool{true, false} {
		over := make(chan struct{})
		r := start(t, func(s *Server) { s.Final = func() bool { <-over; return good } })
		g := r.enter()
		g.call("server/status", "")
		ended := make(chan struct{})
		go func() { r.stop(); close(ended) }()
		g.hear("server/stopping")
		g.hear("server/saving")
		close(over)
		if good {
			g.hear("server/saved")
		}
		if kind, body := g.read(); kind != frameClose {
			t.Errorf("saved %v: the last message is %x %s", good, kind, body)
		}
		<-ended
	}
}

// TestNoLastSaveWithoutAStop loses the listener while the game goes on, so there is no save to wait for.
func TestNoLastSaveWithoutAStop(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_ = l.Close()
	s := &Server{Secret: secret, Backend: &town{}, Warnf: t.Logf, Final: func() bool { t.Error("it waits for the last save"); return true }}
	if s.Serve(t.Context(), l) == nil {
		t.Error("no error")
	}
}

// early is a server whose clients come before the game runs.
func early(t *testing.T, protocol int32) (*rig, *Server) {
	var s *Server
	r := start(t, func(own *Server) { s = own; own.Backend, own.Version.Protocol, own.Heartbeat = nil, protocol, 1 })
	return r, s
}

func TestClientsBeforeTheStart(t *testing.T) {
	r, s := early(t, 776)
	g := r.enter()
	if got := g.hear("server/status"); !strings.Contains(got, `[{"started":false,`) {
		t.Errorf("heartbeat %s", got)
	}
	const refusal = `"error":{"code":-32600,"message":"Invalid Request","data":"Method cannot be dispatched pre server initialization: minecraft:server/status"}`
	if got := g.call("server/status", ""); got != refusal {
		t.Errorf("got %s", got)
	}
	if got := g.send(`{"id":1,"method":"rpc.discover"}`); !strings.Contains(got, `"version":"3.0.0"`) {
		t.Errorf("got %.200s", got)
	}
	s.Start(t.Context(), r.town)
	g.hear("server/started")
	if got := g.call("server/status", ""); !strings.Contains(got, `"started":true`) || !strings.Contains(got, "Alice") {
		t.Errorf("got %s", got)
	}
	g.call("operators/add", `[[{"player":{"name":"Bob"}}]]`)
	g.hear("operators/added")
	r.enter().call("server/status", "")
}

func TestOlderVersionsLetClientsWaitForTheStart(t *testing.T) {
	r, s := early(t, 775)
	g := r.enter()
	g.frame(0x81, `{"id":1,"method":"minecraft:server/status"}`)
	time.Sleep(50 * time.Millisecond) // ten looks, and no heartbeat
	s.Start(t.Context(), r.town)
	if got := g.answered(); !strings.Contains(got, `"started":true`) {
		t.Errorf("got %s", got)
	}
	for _, x := range g.told {
		if strings.Contains(x, `"started":false`) {
			t.Errorf("got %s before the start", x)
		}
	}
}

func TestClientsLeaveBeforeTheStart(t *testing.T) {
	r, _ := early(t, 775)
	g := r.enter()
	g.frame(0x81, `{"id":1,"method":"minecraft:server/status"}`)
	r.stop() // does not wait for a server that never comes
}

func TestUpgradesOfAWorld(t *testing.T) {
	for protocol, heard := range map[int32]bool{776: false, 777: true} {
		r, s := early(t, protocol)
		g := r.enter()
		g.call("server/status", "") // it is let in
		s.Upgrading()(nil)
		s.Upgrading()(errors.New("disk full"))
		s.Start(t.Context(), r.town)
		g.hear("server/started")
		var got []string
		for _, x := range g.told {
			if _, name, ok := strings.Cut(x, notification+"world/upgrade_"); ok {
				got = append(got, name)
			}
		}
		want := []string{`started"}`, `progress","params":[0]}`, `finished"}`, `started"}`, `progress","params":[0]}`, `failed","params":["The world upgrade failed during file fixing"]}`}
		if !heard {
			want = nil
		}
		if !slices.Equal(got, want) {
			t.Errorf("protocol %d: got %q", protocol, got)
		}
	}
}

func TestSchemaVersions(t *testing.T) {
	for protocol, want := range map[int32]string{774: "2.0.0", 775: "2.0.0", 776: "3.0.0", 777: "3.1.0", 779: "3.1.0"} {
		if got := (Version{Protocol: protocol}).schema(); got != want {
			t.Errorf("protocol %d: %s, want %s", protocol, got, want)
		}
	}
}

// TestSchema compares the answer to rpc.discover with the one of the game, when there is one.
func TestSchema(t *testing.T) {
	g := start(t, nil).enter()
	var got, want struct {
		Result struct {
			Methods []struct {
				Name           string
				Params, Result any
			}
			Components any
		}
	}
	if err := json.Unmarshal([]byte(g.send(`{"id":1,"method":"rpc.discover"}`)), &got); err != nil {
		t.Fatal(err)
	}
	if n := len(got.Result.Methods); n != len(order)+len(notifications)+len(upgrades) {
		t.Errorf("%d methods", n)
	}
	file := os.Getenv("GOPHER_RPC_SCHEMA")
	if file == "" {
		t.Skip("GOPHER_RPC_SCHEMA is not set")
	}
	data, err := os.ReadFile(file)
	if err == nil {
		err = json.Unmarshal(data, &want.Result)
	}
	if err != nil {
		t.Fatal(err)
	}
	ours := map[string]string{}
	for _, m := range got.Result.Methods {
		ours[m.Name] = fmt.Sprint(m.Params, m.Result)
	}
	for _, m := range want.Result.Methods {
		if ours[m.Name] != fmt.Sprint(m.Params, m.Result) {
			t.Errorf("%s:\n got %s\nwant %s", m.Name, ours[m.Name], fmt.Sprint(m.Params, m.Result))
		}
		delete(ours, m.Name)
	}
	if a, b := fmt.Sprint(got.Result.Components), fmt.Sprint(want.Result.Components); a != b {
		t.Errorf(" got %s\nwant %s", a, b)
	}
	if len(ours) > 0 {
		t.Errorf("the game does not have %v", ours)
	}
}

func TestTLS(t *testing.T) {
	config, err := Keystore("testdata/keystore.p12", "word word")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Keystore("testdata/keystore.p12", "other"); err == nil {
		t.Error("the password does not matter")
	}
	r := start(t, func(s *Server) { s.TLS = config })
	conn, err := tls.Dial("tcp", r.addr, &tls.Config{InsecureSkipVerify: true, NextProtos: []string{"h2", "http/1.1"}})
	if err != nil {
		t.Fatal(err)
	}
	g, a := r.dial(conn, "Authorization: Bearer "+secret)
	if a.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("got %d", a.StatusCode)
	}
	if got := g.call("serversettings/motd", ""); got != `"result":""` {
		t.Errorf("got %s", got)
	}
}
