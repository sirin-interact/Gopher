package login

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/auth"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/crypt"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/frame"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

var versions = []registry.Version{
	{Name: "1.21.11", Protocol: 774}, {Name: "26.1.2", Protocol: 775}, {Name: "26.2", Protocol: 776},
	{Name: "26.3", Protocol: 777}, {Name: "26.4.1", Protocol: 779},
}

var latest = versions[len(versions)-1]

// packetNames lists the packets of a version by id.
func packetNames(protocol int32) map[string][]string {
	names := map[string][]string{
		"login clientbound": {"login_disconnect", "hello", "login_finished", "login_compression", "custom_query", "cookie_request"},
		"login serverbound": {"hello", "key", "custom_query_answer", "login_acknowledged", "cookie_response"},
		"configuration clientbound": {"cookie_request", "custom_payload", "disconnect", "finish_configuration", "keep_alive", "ping",
			"reset_chat", "registry_data", "resource_pack_pop", "resource_pack_push", "store_cookie", "transfer",
			"update_enabled_features", "update_tags", "select_known_packs", "custom_report_details", "server_links", "clear_dialog",
			"show_dialog", "code_of_conduct"},
		"configuration serverbound": {"client_information", "cookie_response", "custom_payload", "finish_configuration", "keep_alive",
			"pong", "resource_pack", "select_known_packs", "custom_click_action", "accept_code_of_conduct"},
	}
	if protocol >= 777 {
		names["configuration clientbound"] = slices.Insert(names["configuration clientbound"], 10, "post_effects")
	}
	if protocol >= 779 {
		names["login clientbound"][1], names["login clientbound"][3] = "key", "setup_compression"
		names["login clientbound"] = append(names["login clientbound"], "apply_options")
		names["login serverbound"] = append(names["login serverbound"], "options_applied")
		names["configuration clientbound"] = append(names["configuration clientbound"], "commands")
	}
	return names
}

func finder(protocol int32) func(state, direction, name string) (int32, bool) {
	names := packetNames(protocol)
	return func(state, direction, name string) (int32, bool) {
		id := slices.Index(names[state+" "+direction], name)
		return int32(id), id >= 0
	}
}

func testData(v registry.Version) *registry.Data {
	list := func(name key.Key, synced bool, values []*nbt.Compound, keys ...key.Key) *registry.Registry {
		return &registry.Registry{Name: name, Synced: synced, Keys: keys, Values: values}
	}
	empty := nbt.NewCompound()
	return &registry.Data{
		Version: v,
		Reg: map[key.Key]*registry.Registry{
			"minecraft:world_clock": list("minecraft:world_clock", true, []*nbt.Compound{empty}, "minecraft:overworld"),
			"minecraft:timeline": list("minecraft:timeline", true, []*nbt.Compound{empty, empty, empty},
				"minecraft:day", "minecraft:moon", "example:tides"),
			"minecraft:item":               list("minecraft:item", false, nil, "minecraft:air", "minecraft:stone"),
			"minecraft:worldgen/structure": list("minecraft:worldgen/structure", false, []*nbt.Compound{empty}, "minecraft:mineshaft"),
			"minecraft:fluid":              list("minecraft:fluid", false, nil, "minecraft:empty"),
		},
		Tags: map[key.Key]map[key.Key][]registry.ID{
			"minecraft:timeline":           {"minecraft:in_overworld": {0, 2}},
			"minecraft:item":               {"minecraft:stones": {1}, "minecraft:none": {}},
			"minecraft:worldgen/structure": {"minecraft:mineshaft": {0}},
			"minecraft:fluid":              {},
		},
	}
}

func options(v registry.Version) Options {
	return Options{
		Data:      testData(v),
		Packets:   finder(v.Protocol),
		Auth:      auth.Offline{},
		Threshold: 256,
		Brand:     "gopher",
	}
}

func newServer(t testing.TB, o Options) *Server {
	t.Helper()
	s, err := New(o)
	if err != nil {
		t.Fatal(err)
	}
	s.lingerTime = 10 * time.Millisecond
	return s
}

type door struct {
	opens  func(id string) bool
	greet  func(context.Context, *port.Greeting) (bool, error)
	status func(port.StatusQuery) port.StatusReply
	admit  func(context.Context, port.LoginAttempt) (port.Admission, error)
	visit  func(g port.Guest, again bool) port.Visit
}

func (d *door) Opens(id string) bool { return d.opens == nil || d.opens(id) }

func (d *door) Status(_ context.Context, q port.StatusQuery) port.StatusReply { return d.status(q) }

func (d *door) Greeter() func(context.Context, *port.Greeting) (bool, error) { return d.greet }

func (d *door) Admit(ctx context.Context, a port.LoginAttempt) (port.Admission, error) {
	if d.admit == nil {
		return port.Admission{OK: true, Profile: a.Profile}, nil
	}
	return d.admit(ctx, a)
}

func (d *door) Join(context.Context, port.Link, port.Player) (port.Inbox, error) {
	return nil, errors.New("not used")
}

func (d *door) Receive(g port.Guest, again bool) port.Visit {
	if d.visit == nil {
		return passing{}
	}
	return d.visit(g, again)
}

// passing lets everybody go on at once.
type passing struct{}

func (passing) Prepare(context.Context, port.Player) error                  { return nil }
func (passing) Hear(in.Message)                                             {}
func (passing) Rules(_ context.Context, _ port.Player, usual string) string { return usual }
func (passing) Over(error)                                                  {}

var remote = netip.MustParseAddrPort("192.0.2.10:50123")

type outcome struct {
	session *Session
	err     error
}

// dial starts the server on one end of a loopback connection and returns the client on the other.
func dial(t testing.TB, s *Server, d *door) (*client, <-chan outcome) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	conn, err := net.Dial("tcp", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	accepted, err := l.Accept()
	if err != nil {
		t.Fatal(err)
	}
	conn.SetDeadline(time.Now().Add(20 * time.Second))
	return connect(t, s, d, accepted, conn)
}

// dialPipe is dial for tests with fake time.
func dialPipe(t testing.TB, s *Server, d *door) (*client, <-chan outcome) {
	server, conn := pipe(t)
	return connect(t, s, d, server, conn)
}

func connect(t testing.TB, s *Server, d *door, accepted, conn net.Conn) (*client, <-chan outcome) {
	done := make(chan outcome, 1)
	go func() {
		session, err := s.Accept(t.Context(), accepted, remote, d)
		if session == nil {
			accepted.Close()
		}
		done <- outcome{session, err}
	}()
	t.Cleanup(func() { conn.Close(); accepted.Close() })
	c := &client{t: t, conn: conn, version: s.Data.Version, names: packetNames(s.Data.Version.Protocol), state: "login"}
	c.frames, _ = frame.NewEncoder(1)
	c.threshold = -1
	c.reader = frame.NewReader(conn, frame.MaxPacket)
	return c, done
}

// client behaves like a vanilla client as far as login and configuration go.
type client struct {
	t         testing.TB
	conn      net.Conn
	version   registry.Version
	names     map[string][]string
	state     string
	reader    *frame.Reader
	frames    *frame.Encoder
	encrypt   *crypt.CFB8
	threshold int
	out       []byte
	serverID  string
}

func (c *client) queue(id int32, body func(*wire.Writer)) {
	var w wire.Writer
	w.VarInt(id)
	if body != nil {
		body(&w)
	}
	start := len(c.out)
	var err error
	if c.out, err = c.frames.Append(c.out, w.B, c.threshold); err != nil {
		c.t.Error(err)
	}
	if c.encrypt != nil {
		c.encrypt.XORKeyStream(c.out[start:], c.out[start:])
	}
}

func (c *client) add(name string, body func(*wire.Writer)) {
	id := slices.Index(c.names[c.state+" serverbound"], name)
	if id < 0 {
		c.t.Errorf("no packet %s", name)
	}
	c.queue(int32(id), body)
}

func (c *client) flush() {
	c.conn.Write(c.out)
	c.out = nil
}

func (c *client) send(name string, body func(*wire.Writer)) {
	c.add(name, body)
	c.flush()
}

func (c *client) read() (string, []byte, error) {
	b, err := c.reader.Next()
	if err != nil {
		return "", nil, err
	}
	r := wire.NewReader(b)
	id := int(r.VarInt())
	names := c.names[c.state+" clientbound"]
	if id >= len(names) {
		return "", nil, fmt.Errorf("unknown packet %#x", id)
	}
	return names[id], b, nil
}

// want reads the next packet and returns its body.
func (c *client) want(name string) *wire.Reader {
	c.t.Helper()
	got, b, err := c.read()
	if err != nil || got != name {
		c.t.Fatalf("got packet %q (%x), %v, want %s", got, b, err, name)
	}
	r := wire.NewReader(b)
	r.VarInt()
	return r
}

func (c *client) wantHex(name, packet string) {
	c.t.Helper()
	got, b, err := c.read()
	if err != nil || got != name || hex.EncodeToString(b) != packet {
		c.t.Fatalf("got packet %q, %v\n     %x\nwant %s", got, err, b, packet)
	}
}

func (c *client) wantClosed() {
	c.t.Helper()
	if name, b, err := c.read(); err == nil {
		c.t.Fatalf("got packet %s (%x), want the end", name, b)
	}
}

// wantDisconnect checks for a translation key or a literal text.
func (c *client) wantDisconnect(message string) {
	c.t.Helper()
	if c.state == "login" {
		got := c.want("login_disconnect").String(1 << 18)
		if got != message && !strings.Contains(got, `"translate":"`+message+`"`) {
			c.t.Fatalf("disconnected with %s, want %s", got, message)
		}
		return
	}
	got := c.want("disconnect").NBT()
	if m, ok := got.(*nbt.Compound); ok {
		got, _ = m.String("translate")
	}
	if got != message {
		c.t.Fatalf("disconnected with %v, want %s", got, message)
	}
}

func (c *client) handshake(host string, next int32) {
	c.queue(intentionPacket, func(w *wire.Writer) {
		w.VarInt(c.version.Protocol)
		w.String(host)
		w.U16(25565)
		w.VarInt(next)
	})
}

func (c *client) hello(name string) {
	c.handshake("localhost", nextLogin)
	c.send("hello", func(w *wire.Writer) { w.String(name); w.UUID([16]byte{}) })
}

// join plays the client's part from hello to the end of configuration.
func (c *client) join(name string, online bool) {
	c.t.Helper()
	c.hello(name)
	if online {
		c.exchange(name)
	}
	c.login()
	c.want("custom_payload")
	c.want("update_enabled_features")
	c.want("select_known_packs")
	c.send("select_known_packs", c.vanillaPack)
	c.registries()
	c.want("finish_configuration")
}

func (c *client) registries() {
	c.t.Helper()
	c.want("registry_data")
	c.want("registry_data")
	c.want("update_tags")
}

func (c *client) vanillaPack(w *wire.Writer) {
	w.VarInt(1)
	w.String("minecraft")
	w.String("core")
	w.String(c.version.Name)
}

// login ends the login state and sends what a client sends right behind it, in one write.
func (c *client) login() {
	c.t.Helper()
	threshold := -1
	name, b, err := c.read()
	if name == "login_compression" || name == "setup_compression" {
		r := wire.NewReader(b)
		r.VarInt()
		threshold = int(r.VarInt())
		if c.version.Protocol < 779 {
			c.compress(threshold)
		}
		name, b, err = c.read()
	}
	if err != nil || name != "login_finished" {
		c.t.Fatalf("got packet %q (%x), %v", name, b, err)
	}
	c.add("login_acknowledged", nil)
	if c.version.Protocol >= 779 && b[len(b)-1]&compressionOption != 0 {
		c.compress(threshold)
	}
	c.state = "configuration"
	c.add("custom_payload", func(w *wire.Writer) { w.String("minecraft:brand"); w.String("vanilla") })
	if c.version.Protocol >= 779 {
		c.add("custom_payload", func(w *wire.Writer) { w.String("minecraft:mod_list"); w.VarInt(0) })
	}
	c.add("client_information", func(w *wire.Writer) {
		w.String("ko_kr")
		w.I8(12)
		w.VarInt(1)
		w.Bool(true)
		w.U8(0x7F)
		w.VarInt(0)
		w.Bool(false)
		w.Bool(true)
		w.VarInt(2)
	})
	c.flush()
}

func (c *client) compress(threshold int) {
	c.threshold = threshold
	c.reader.SetCompression(threshold)
}

func (c *client) secure(outKey, outIV, inKey, inIV []byte) {
	c.encrypt, _ = crypt.NewEncrypter(outKey, outIV)
	dec, _ := crypt.NewDecrypter(inKey, inIV)
	c.reader.SetDecrypter(dec)
}

func (c *client) exchange(name string) {
	c.t.Helper()
	if c.version.Protocol >= 779 {
		apply := c.offerX25519(name)
		c.wantHex("apply_options", "0601")
		apply()
		return
	}
	c.offerRSA()
}

func (c *client) offerRSA() {
	c.t.Helper()
	r := c.want("hello")
	serverID, spki, challenge := r.String(20), r.Bytes(1024), r.Bytes(16)
	if !r.Bool() || r.Close() != nil {
		c.t.Fatal("malformed key packet")
	}
	parsed, err := x509.ParsePKIXPublicKey(spki)
	if err != nil {
		c.t.Fatal(err)
	}
	secret := make([]byte, 16)
	rand.Read(secret)
	h := sha1.New()
	h.Write([]byte(serverID))
	h.Write(secret)
	h.Write(spki)
	n := new(big.Int).SetBytes(h.Sum(nil))
	if n.Bit(159) == 1 {
		n.Sub(n, new(big.Int).Lsh(big.NewInt(1), 160))
	}
	c.serverID = n.Text(16)
	c.send("key", func(w *wire.Writer) {
		for _, plain := range [][]byte{secret, challenge} {
			sealed, err := rsa.EncryptPKCS1v15(rand.Reader, parsed.(*rsa.PublicKey), plain)
			if err != nil {
				c.t.Error(err)
			}
			w.Bytes(sealed)
		}
	})
	c.secure(secret, secret, secret, secret)
}

// offerX25519 answers the key packet. The returned function confirms and switches to encryption.
func (c *client) offerX25519(name string) func() {
	c.t.Helper()
	r := c.want("key")
	salt, serverID, serverKey, authenticate := r.Take(8), r.String(20), r.Bytes(384), r.Bool()
	if !authenticate || r.Close() != nil || len(serverKey) != 44 {
		c.t.Fatal("malformed key packet")
	}
	private, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		c.t.Fatal(err)
	}
	public, err := ecdh.X25519().NewPublicKey(serverKey[12:])
	if err != nil {
		c.t.Fatal(err)
	}
	shared, err := private.ECDH(public)
	if err != nil {
		c.t.Fatal(err)
	}
	clientKey := append(bytes.Clone(serverKey[:12]), private.PublicKey().Bytes()...)
	suffix, _ := hex.DecodeString("2c57d311d9daf28773382f892c0a48fc5e4ac355533c9a90")
	prk, _ := hkdf.Extract(sha256.New, shared, append(bytes.Clone(salt), suffix...))
	ids := ";a=" + serverID + ";b=" + name
	expand := func(info string, n int) []byte {
		b, err := hkdf.Expand(sha256.New, prk, info, n)
		if err != nil {
			c.t.Fatal(err)
		}
		return b
	}
	sum := func(key []byte, parts ...[]byte) []byte {
		h := hmac.New(sha256.New, key)
		h.Write(bytes.Join(parts, []byte{'+'}))
		return h.Sum(nil)
	}
	digest := sum(expand("verify"+ids, 32), binary.BigEndian.AppendUint32(nil, uint32(c.version.Protocol)), salt, []byte{1},
		[]byte(serverID), serverKey, []byte(name), clientKey)
	c.serverID = base32.HexEncoding.EncodeToString(sum(expand("authenticate"+ids, 32), serverKey, clientKey)[:25])
	c.send("key", func(w *wire.Writer) { w.Bytes(clientKey); w.Raw(digest) })

	seed := int32(1)
	for _, b := range digest {
		seed = 31*seed + int32(int8(b))
	}
	state := (uint64(int64(seed)) ^ 0x5DEECE66D) & (1<<48 - 1)
	var ivs []byte
	for len(ivs) < 32 {
		state = (state*0x5DEECE66D + 11) & (1<<48 - 1)
		ivs = binary.LittleEndian.AppendUint32(ivs, uint32(state>>16))
	}
	protocol := fmt.Sprint(";protocol=", c.version.Protocol)
	return func() {
		c.send("options_applied", nil)
		c.secure(expand("b_to_a"+ids+protocol, 16), ivs[16:], expand("a_to_b"+ids+protocol, 16), ivs[:16])
	}
}

func receive(t testing.TB, done <-chan outcome) (*Session, error) {
	t.Helper()
	select {
	case o := <-done:
		return o.session, o.err
	case <-time.After(20 * time.Second):
		t.Fatal("server did not finish")
		return nil, nil
	}
}

var _ io.Reader = (*stream)(nil)
