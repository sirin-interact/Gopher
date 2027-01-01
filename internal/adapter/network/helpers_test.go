package network

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	mathrand "math/rand/v2"
	"net"
	"net/netip"
	"os"
	"slices"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/crypt"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/frame"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/login"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/log"
)

const (
	patience  = time.Minute
	threshold = 256
)

// perf runs the load tests at full length and checks time budgets, which only hold on a quiet machine.
var perf = os.Getenv("GOPHER_PERF") != ""

// Packets of the test codec.
const (
	sentTickEnd    = 0x0d
	sentChat       = 0x09
	sentSwitched   = 0x10
	sentKeepAlive  = 0x1c
	sentPing       = 0x26
	sentIgnored    = 0x30
	sentBomb       = 0x66
	gotDisconnect  = 0x20
	gotKeepAlive   = 0x2b
	gotChat        = 0x43
	gotPayload     = 0x50
	gotReconfigure = 0x79
)

type testCodec struct{ version registry.Version }

func (c testCodec) Version() registry.Version { return c.version }

func (testCodec) Decode(packet []byte) (in.Message, error) {
	r := wire.NewReader(packet)
	var m in.Message
	switch id := r.VarInt(); id {
	case sentTickEnd:
		m = in.TickEnd{}
	case sentChat:
		m = in.Chat{Text: r.String(256)}
	case sentSwitched:
		m = in.Reconfigured{}
	case sentKeepAlive:
		m = in.KeepAlive{ID: r.I64()}
	case sentPing:
		m = in.Ping{Time: r.I64()}
	case sentIgnored:
		r.Rest()
		m = in.Ignored{}
	case sentBomb:
		panic("bomb")
	default:
		return nil, fmt.Errorf("unknown packet %#x", id)
	}
	return m, r.Close()
}

func (testCodec) Append(dst []byte, m out.Message) ([]byte, error) {
	w := wire.Writer{B: dst}
	switch m := m.(type) {
	case *out.KeepAlive:
		w.VarInt(gotKeepAlive)
		w.I64(m.ID)
	case *out.Disconnect:
		w.VarInt(gotDisconnect)
		w.NBT(m.Reason.Value)
	case *out.Reconfigure:
		w.VarInt(gotReconfigure)
	default:
		return dst, fmt.Errorf("no packet for %T", m)
	}
	return w.B, nil
}

func (testCodec) AppendChunk(dst []byte, _ *world.Column) ([]byte, error) {
	return dst, errors.New("not used")
}

type verifier struct{}

func (verifier) Verify(_ context.Context, name, _ string, _ netip.Addr) (port.Profile, error) {
	return port.Profile{ID: [16]byte{1}, Name: name}, nil
}

var packetNames = map[string][]string{
	"login clientbound": {"login_disconnect", "hello", "login_finished", "login_compression", "custom_query", "cookie_request"},
	"login serverbound": {"hello", "key", "custom_query_answer", "login_acknowledged", "cookie_response"},
	"configuration clientbound": {"cookie_request", "custom_payload", "disconnect", "finish_configuration", "keep_alive", "ping",
		"reset_chat", "registry_data", "resource_pack_pop", "resource_pack_push", "post_effects", "store_cookie", "transfer",
		"update_enabled_features", "update_tags", "select_known_packs", "reset_chat", "show_dialog", "code_of_conduct"},
	"configuration serverbound": {"client_information", "cookie_response", "custom_payload", "finish_configuration", "keep_alive",
		"pong", "resource_pack", "select_known_packs", "custom_click_action", "accept_code_of_conduct"},
}

func packetID(state, direction, name string) (int32, bool) {
	id := slices.Index(packetNames[state+" "+direction], name)
	return int32(id), id >= 0
}

func options(t testing.TB, online bool) Options {
	t.Helper()
	version := registry.Version{Name: "26.3", Protocol: 777}
	server, err := login.New(login.Options{
		Data: &registry.Data{Version: version, Reg: map[key.Key]*registry.Registry{
			"minecraft:world_clock": {Synced: true, Keys: []key.Key{"minecraft:overworld"}, Values: []*nbt.Compound{nbt.NewCompound()}},
		}},
		Packets: packetID, Auth: verifier{}, Online: online, Threshold: threshold, Brand: "gopher",
	})
	if err != nil {
		t.Fatal(err)
	}
	return Options{Login: server, Codec: testCodec{version}, Workers: 1, Writers: 2, Uring: os.Getenv("GOPHER_IO_URING") == "1", Log: overheard(t)}
}

// overheard shows what a server has said once its test has failed.
func overheard(t testing.TB) log.Logger {
	t.Helper()
	var said bytes.Buffer
	output, err := log.Open("", &said, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if output.Close(); t.Failed() && said.Len() > 0 {
			t.Logf("the server said:\n%s", said.String())
		}
	})
	return output.Logger()
}

func newNetwork(t testing.TB, o Options) *Network {
	t.Helper()
	n, err := New(o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(n.mail.stop) // tests may make links without running Serve
	return n
}

type inbox struct {
	link     port.Link
	player   port.Player
	messages chan in.Message
	closed   chan error
	push     func(in.Message) error
}

func (i *inbox) Push(m in.Message) error {
	if i.push != nil {
		return i.push(m)
	}
	i.messages <- m
	return nil
}

func (i *inbox) Closed(err error) { i.closed <- err }

type door struct {
	joined chan *inbox
	join   func(context.Context, *inbox) error
	quiet  bool // the login packet is up to the test
	status atomic.Int32
}

func newDoor() *door { return &door{joined: make(chan *inbox, 4096)} }

func (d *door) Status(context.Context, port.StatusQuery) port.StatusReply {
	d.status.Add(1)
	return port.StatusReply{Max: 20}
}

func (d *door) Greeter() func(context.Context, *port.Greeting) (bool, error) { return nil }

func (d *door) Admit(_ context.Context, a port.LoginAttempt) (port.Admission, error) {
	return port.Admission{OK: true, Profile: a.Profile}, nil
}

func (d *door) Join(ctx context.Context, l port.Link, p port.Player) (port.Inbox, error) {
	i := &inbox{link: l, player: p, messages: make(chan in.Message, 1024), closed: make(chan error, 1)}
	if d.join != nil {
		if err := d.join(ctx, i); err != nil {
			return nil, err
		}
	}
	if !d.quiet {
		started(l)
	}
	d.joined <- i
	return i, nil
}

// started stands for the login packet, which these tests do not send.
func started(l port.Link) {
	x := l.(*link)
	x.mu.Lock()
	defer x.mu.Unlock()
	x.begun = true
}

func (d *door) Receive(port.Guest, bool) port.Visit { return passing{} }

type passing struct{}

func (passing) Prepare(context.Context, port.Player) error                  { return nil }
func (passing) Hear(in.Message)                                             {}
func (passing) Rules(_ context.Context, _ port.Player, usual string) string { return usual }
func (passing) Over(error)                                                  {}

func start(t testing.TB, n *Network, d port.Door) (stop func()) {
	t.Helper()
	if err := n.Listen("127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	return serve(t, n, d)
}

func serve(t testing.TB, n *Network, d port.Door) (stop func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- n.Serve(ctx, d) }()
	stopped := false
	stop = func() {
		if stopped {
			return
		}
		stopped = true
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(patience):
			t.Error("Serve did not return")
		}
	}
	t.Cleanup(stop)
	return stop
}

func receive[T any](t testing.TB, c <-chan T, what string) T {
	t.Helper()
	select {
	case v := <-c:
		return v
	case <-time.After(patience):
		t.Fatalf("no %s", what)
		panic("unreachable")
	}
}

func eventually(t testing.TB, what string, done func() bool) {
	t.Helper()
	for end := time.Now().Add(patience); !done(); time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("no %s", what)
		}
	}
}

// client is the other end of a connection. Its login with encryption works only before 26.4.
type client struct {
	conn      net.Conn
	protocol  int32
	packets   func(state, direction, name string) (int32, bool)
	reader    *frame.Reader
	frames    *frame.Encoder
	encrypt   *crypt.CFB8
	secret    []byte
	threshold int
	out       []byte
}

func dial(addr string) (*client, error) {
	conn, err := net.Dial("tcp", addr)
	for range 20 {
		if !errors.Is(err, syscall.Errno(10055)) { // WSAENOBUFS: Windows is short of ports for a moment
			break
		}
		time.Sleep(50 * time.Millisecond)
		conn, err = net.Dial("tcp", addr)
	}
	if err != nil {
		return nil, err
	}
	return newClient(conn), nil
}

// dialFrom connects like a proxy on behalf of a client with this address.
func dialFrom(t testing.TB, n *Network, addr string) *client {
	t.Helper()
	c, err := dial(n.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.conn.Close() })
	io.WriteString(c.conn, "PROXY TCP4 "+addr+" 192.0.2.1 5000 25565\r\n")
	return c
}

func newClient(conn net.Conn) *client {
	conn.SetDeadline(time.Now().Add(3 * time.Minute))
	c := &client{conn: conn, protocol: 777, packets: packetID, reader: frame.NewReader(conn, frame.MaxPacket), threshold: -1}
	c.frames, _ = frame.NewEncoder(1)
	return c
}

func (c *client) add(id int32, body func(*wire.Writer)) {
	var w wire.Writer
	w.VarInt(id)
	if body != nil {
		body(&w)
	}
	start := len(c.out)
	c.out, _ = c.frames.Append(c.out, w.B, c.threshold)
	if c.encrypt != nil {
		c.encrypt.XORKeyStream(c.out[start:], c.out[start:])
	}
}

func (c *client) flush() error {
	_, err := c.conn.Write(c.out)
	c.out = c.out[:0]
	return err
}

func (c *client) send(id int32, body func(*wire.Writer)) error {
	c.add(id, body)
	return c.flush()
}

func (c *client) read() (int32, *wire.Reader, error) {
	b, err := c.reader.Next()
	if err != nil {
		return 0, nil, err
	}
	r := wire.NewReader(b)
	return r.VarInt(), r, nil
}

func (c *client) expect(want int32) (*wire.Reader, error) {
	id, r, err := c.read()
	if err == nil && id != want {
		err = fmt.Errorf("got packet %#x with %x, want %#x", id, r.Rest(), want)
	}
	return r, err
}

func (c *client) handshake(next int32) {
	c.add(0, func(w *wire.Writer) {
		w.VarInt(c.protocol)
		w.String("localhost")
		w.U16(25565)
		w.VarInt(next)
	})
}

func (c *client) secure() error {
	r, err := c.expect(1)
	if err != nil {
		return err
	}
	r.String(20)
	spki, challenge := r.Bytes(1024), r.Bytes(16)
	public, err := x509.ParsePKIXPublicKey(spki)
	if err != nil {
		return err
	}
	secret := make([]byte, aes.BlockSize)
	rand.Read(secret)
	var sealed [2][]byte
	for i, plain := range [][]byte{secret, challenge} {
		if sealed[i], err = rsa.EncryptPKCS1v15(rand.Reader, public.(*rsa.PublicKey), plain); err != nil {
			return err
		}
	}
	if err := c.send(1, func(w *wire.Writer) { w.Bytes(sealed[0]); w.Bytes(sealed[1]) }); err != nil {
		return err
	}
	c.secret = secret
	c.encrypt, _ = crypt.NewEncrypter(secret, secret)
	decrypt, _ := crypt.NewDecrypter(secret, secret)
	c.reader.SetDecrypter(decrypt)
	return nil
}

func (c *client) join(name string, online bool) error {
	c.handshake(2)
	if err := c.send(0, func(w *wire.Writer) { w.String(name); w.UUID([16]byte{}) }); err != nil {
		return err
	}
	if online {
		if err := c.secure(); err != nil {
			return err
		}
	}
	r, err := c.expect(3)
	if err != nil {
		return err
	}
	const switchesLater = 779
	threshold := int(r.VarInt())
	if c.protocol < switchesLater {
		c.compress(threshold)
	}
	if _, err := c.expect(2); err != nil {
		return err
	}
	c.add(3, nil)
	if c.protocol >= switchesLater {
		c.compress(threshold)
	}
	return c.configure()
}

func (c *client) compress(threshold int) {
	c.threshold = threshold
	c.reader.SetCompression(threshold)
}

func (c *client) configure() error {
	knownPacks, _ := c.packets("configuration", "serverbound", "select_known_packs")
	finish, _ := c.packets("configuration", "serverbound", "finish_configuration")
	finished, _ := c.packets("configuration", "clientbound", "finish_configuration")
	disconnect, _ := c.packets("configuration", "clientbound", "disconnect")
	c.add(knownPacks, func(w *wire.Writer) { w.VarInt(0) })
	if err := c.flush(); err != nil {
		return err
	}
	for {
		id, r, err := c.read()
		if err != nil {
			return err
		}
		switch id {
		case finished:
			return c.send(finish, nil)
		case disconnect:
			return fmt.Errorf("disconnected with %v", r.NBT())
		}
	}
}

// connect joins with a client and returns both ends.
func connect(t testing.TB, n *Network, d *door, online bool) (*client, *inbox) {
	t.Helper()
	c, err := dial(n.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.conn.Close() })
	if err := c.join("Steve", online); err != nil {
		t.Fatal(err)
	}
	return c, receive(t, d.joined, "join")
}

// want reads the next packet, which has to have this id.
func (c *client) want(t testing.TB, id int32) *wire.Reader {
	t.Helper()
	r, err := c.expect(id)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func (c *client) wantDisconnect(t testing.TB, message string) {
	t.Helper()
	got := c.want(t, gotDisconnect).NBT()
	if m, ok := got.(*nbt.Compound); ok {
		got, _ = m.String("translate")
	}
	if got != message {
		t.Fatalf("disconnected with %v, want %s", got, message)
	}
}

func (c *client) wantEnd(t testing.TB) {
	t.Helper()
	if id, _, err := c.read(); err == nil || errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("got packet %#x, %v, want the end", id, err)
	}
}

// content depends only on number and does not compress.
func content(number uint32, size int) []byte {
	b := make([]byte, size)
	mathrand.NewChaCha8([32]byte{byte(number), byte(number >> 8), byte(number >> 16)}).Read(b)
	return b
}

func payload(n *Network, number uint32, size int) []byte {
	var w wire.Writer
	w.VarInt(gotPayload)
	w.I32(int32(number))
	w.Raw(content(number, size))
	framed, err := n.frames.Append(nil, w.B, n.Login.Threshold)
	if err != nil {
		panic(err)
	}
	return framed
}

func (c *client) wantPayload(t testing.TB, number uint32, size int) {
	t.Helper()
	r := c.want(t, gotPayload)
	if got := uint32(r.I32()); got != number {
		t.Fatalf("got payload %d, want %d", got, number)
	}
	if !bytes.Equal(r.Rest(), content(number, size)) {
		t.Fatalf("payload %d is damaged", number)
	}
}

func wantReason(t testing.TB, err, cause error) {
	t.Helper()
	known := reasoned(nil)
	if !errors.Is(err, cause) || !errors.As(err, &known) {
		t.Fatalf("connection ended with %v, want %v", err, cause)
	}
}

// flushNow is a whole publish phase.
func (n *Network) flushNow(links []port.Link) {
	n.Flush(0, links)
	n.Dispatch()
}
