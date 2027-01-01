package network

import (
	"bytes"
	"context"
	"net/netip"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/ring"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/adapter/rawpipe"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/platform/buf"
)

type record struct {
	method     uint16
	connection uint32
	body       []byte
}

// plugins stands for the plugin host: it reads one record after the other and passes everything on.
type plugins struct {
	t       testing.TB
	hub     *rawpipe.Hub
	watches bool   // from the first packet
	vouches []byte // for everybody who says his name
	holds   []byte // how packets begin that another thread sends a moment later
	paused  sync.Mutex
	parting sync.Mutex  // held while the handlers take their time to go
	left    atomic.Bool // somebody, so the handlers are gone

	mu                      sync.Mutex
	changed                 *sync.Cond
	queue                   []record
	lost                    bool
	connection              uint32 // the last one that came to play
	seen                    [][]byte
	definitions, references int
}

func (p *plugins) take(method uint16, connection uint32, body []byte) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.lost {
		return false
	}
	p.queue = append(p.queue, record{method, connection, bytes.Clone(body)})
	p.changed.Signal()
	return true
}

func (p *plugins) run() {
	for {
		p.mu.Lock()
		for len(p.queue) == 0 && !p.lost {
			p.changed.Wait()
		}
		if p.lost {
			p.mu.Unlock()
			return
		}
		r := p.queue[0]
		p.queue = p.queue[1:]
		switch r.method {
		case ring.PacketDefine:
			p.definitions++
		case ring.PacketChunk:
			p.references++
		case ring.PacketPlaying:
			p.connection = r.connection
		case ring.PacketOut:
			p.seen = append(p.seen, r.body)
		}
		p.mu.Unlock()
		p.paused.Lock()
		p.paused.Unlock()
		switch r.method {
		case ring.PacketOpen:
			p.send(ring.PacketAnswer, r.connection, []byte{ring.AnswerChunks | map[bool]byte{true: ring.AnswerDivert}[p.watches]})
		case ring.PacketChunk:
			p.send(ring.PacketEcho, r.connection, r.body[4:])
		case ring.PacketIn, ring.PacketOut, ring.PacketMark:
			if r.method == ring.PacketIn && p.vouches != nil && bytes.Contains(r.body, []byte("Steve")) {
				p.send(ring.PacketAdmit, r.connection, p.vouches)
			}
			if r.method == ring.PacketOut && p.holds != nil && bytes.HasPrefix(r.body, p.holds) {
				time.AfterFunc(5*time.Millisecond, func() { p.send(r.method, r.connection, r.body) })
				break
			}
			p.send(r.method, r.connection, r.body)
		case ring.PacketClose:
			p.parting.Lock()
			p.parting.Unlock()
			p.left.Store(true)
			p.send(ring.PacketClose, r.connection, nil)
		}
	}
}

func (p *plugins) send(method uint16, connection uint32, body []byte) {
	if err := p.hub.Receive(method, connection, body); err != nil {
		p.t.Error(err)
	}
}

func (p *plugins) player() uint32 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.connection
}

func (p *plugins) lose() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.lost = true
	p.changed.Signal()
}

// withPlugins starts a server whose connections go through the plugins.
func withPlugins(t testing.TB, o Options, watches bool) (*Network, *door, *plugins) {
	t.Helper()
	hub, err := rawpipe.New(1)
	if err != nil {
		t.Fatal(err)
	}
	p := &plugins{t: t, hub: hub, watches: watches}
	p.changed = sync.NewCond(&p.mu)
	hub.Attach(p.take)
	go p.run()
	o.Tunnel = func(ctx context.Context, tcp Socket, remote netip.AddrPort) (Tunnel, error) {
		c, err := hub.Accept(ctx, tcp, remote)
		if c == nil {
			return nil, err
		}
		return c, nil
	}
	n, d := newNetwork(t, o), newDoor()
	start(t, n, d)
	t.Cleanup(func() { hub.Detach(); p.lose() })
	return n, d, p
}

// TestDetour takes a player through all phases while plugins look on, back to the configuration as well.
func TestDetour(t *testing.T) {
	for _, online := range []bool{false, true} {
		n, d, _ := withPlugins(t, options(t, online), true)
		c, i := connect(t, n, d, online)
		for round := range uint32(3) {
			for k := range uint32(50) {
				i.link.QueueOwn(payload(n, 100*round+k, 3000))
			}
			c.send(sentChat, func(w *wire.Writer) { w.String("hello") })
			for k := range uint32(50) {
				c.wantPayload(t, 100*round+k, 3000)
			}
			if m := receive(t, i.messages, "chat"); m != (in.Chat{Text: "hello"}) {
				t.Fatalf("got %v", m)
			}
			i.link.QueueOwn(n.reconfigure)
			c.want(t, gotReconfigure)
			c.add(sentSwitched, nil)
			if err := c.configure(); err != nil {
				t.Fatal(err)
			}
			i = receive(t, d.joined, "join")
		}
	}
}

// Exercise the optional chunk path through a real link, including its
// compression, private stream cipher, and interleaved ordinary writes.
func TestChunkTunnel(t *testing.T) {
	for _, online := range []bool{false, true} {
		n, d, p := withPlugins(t, options(t, online), true)
		c, i := connect(t, n, d, online)
		l := i.link.(port.ChunkLink)
		const size = 48 << 10
		data := payload(n, 2, size)
		f := buf.Get(len(data))
		f.B = append(f.B, data...)
		i.link.QueueOwn(payload(n, 1, 50))
		l.QueueChunk(f, nil)
		i.link.QueueOwn(payload(n, 3, 80))
		l.QueueChunk(f, nil)
		f.Release()
		c.wantPayload(t, 1, 50)
		c.wantPayload(t, 2, size)
		c.wantPayload(t, 3, 80)
		c.wantPayload(t, 2, size)
		p.mu.Lock()
		definitions, references := p.definitions, p.references
		p.mu.Unlock()
		if definitions != 1 || references != 2 {
			t.Fatalf("got %d definitions, %d references", definitions, references)
		}
	}
}

// TestPluginVouches: a server that checks accounts lets a player in for whom a plugin vouches.
func TestPluginVouches(t *testing.T) {
	n, d, p := withPlugins(t, options(t, true), true)
	id := [16]byte{15: 7}
	var w wire.Writer
	w.UUID(id)
	w.String(".Steve")
	w.VarInt(1)
	w.String("textures")
	w.String("skin")
	w.Bool(true)
	w.String("signature")
	w.Raw([]byte("198.51.100.7"))
	p.vouches = w.B
	_, i := connect(t, n, d, false)
	want := port.Profile{ID: id, Name: ".Steve", Properties: []out.Property{{Name: "textures", Value: "skin", Signature: "signature"}}}
	if !reflect.DeepEqual(i.player.Profile, want) {
		t.Errorf("the player has the profile %+v", i.player.Profile)
	}
	if got := i.link.Remote().Addr(); got != netip.MustParseAddr("198.51.100.7") {
		t.Errorf("the player comes from %v", got)
	}
}

// TestPluginJoinsIn: a plugin starts to look on in the middle of the game and sends something at once.
func TestPluginJoinsIn(t *testing.T) {
	n, d, p := withPlugins(t, options(t, false), false)
	c, i := connect(t, n, d, false)
	eventually(t, "player", func() bool { return p.player() != 0 })
	i.link.QueueOwn(payload(n, 1, 100))
	p.send(ring.PacketDivert, p.player(), nil)
	own := append([]byte{gotPayload, 0, 0, 0, 2}, content(2, 100)...)
	p.send(ring.PacketInject, p.player(), own)
	i.link.QueueOwn(payload(n, 3, 100))
	for k := range uint32(3) {
		c.wantPayload(t, k+1, 100)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, packet := range p.seen {
		if bytes.Equal(packet, own) {
			t.Error("the plugins saw a packet of their own for the second time")
		}
	}
	if len(p.seen) != 1 {
		t.Errorf("the plugins saw %d packets", len(p.seen))
	}
}

// TestHeldPackets: nothing that waits for the end of a trail overtakes what plugins hold back.
func TestHeldPackets(t *testing.T) {
	n, d, p := withPlugins(t, options(t, false), true)
	p.holds = []byte{gotPayload, 0, 0, 0, 1}
	c, i := connect(t, n, d, false)
	i.link.QueueOwn(payload(n, 1, 100))
	passed := i.link.(port.Detour).Trail()
	if passed == nil {
		t.Fatal("no trail through the plugins")
	}
	eventually(t, "end of the trail", passed)
	i.link.QueueOwn(payload(n, 2, 100))
	c.wantPayload(t, 1, 100)
	c.wantPayload(t, 2, 100)

	n, d, _ = withPlugins(t, options(t, false), false)
	_, i = connect(t, n, d, false)
	if i.link.(port.Detour).Trail() != nil {
		t.Error("a trail past plugins that do not look on")
	}
}

// TestPluginsPause: what comes back at once after a pause of the plugins is no reason to call a client slow.
func TestPluginsPause(t *testing.T) {
	n, d, p := withPlugins(t, options(t, false), true)
	c, i := connect(t, n, d, false)
	eventually(t, "player", func() bool { return p.player() != 0 })
	p.paused.Lock()
	const packets, size = 200, 64 << 10
	for k := range uint32(packets) {
		i.link.QueueOwn(payload(n, k, size))
	}
	if i.link.Pending() < packets*size {
		t.Errorf("only %d bytes are on their way", i.link.Pending())
	}
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		for {
			select {
			case <-stop:
				return
			default:
				n.flushNow([]port.Link{i.link})
			}
		}
	}()
	p.paused.Unlock()
	time.Sleep(50 * time.Millisecond)
	for k := range uint32(packets) {
		c.wantPayload(t, k, size)
	}
	i.link.QueueOwn(payload(n, packets, 1))
	c.wantPayload(t, packets, 1)
}

// TestHandlersGoFirst: nobody hears that a player has left before the handlers of the plugins are gone, which see the last message.
func TestHandlersGoFirst(t *testing.T) {
	for _, watches := range []bool{false, true} {
		for _, kicked := range []bool{false, true} {
			n, d, p := withPlugins(t, options(t, false), watches)
			c, i := connect(t, n, d, false)
			eventually(t, "player", func() bool { return p.player() != 0 })
			p.paused.Lock()
			if kicked {
				i.link.Close(text.Plain("enough"))
			} else {
				c.conn.Close()
			}
			select {
			case <-i.closed:
				t.Errorf("watched %v, kicked %v: the player has left before the plugins knew", watches, kicked)
			case <-time.After(200 * time.Millisecond):
			}
			p.paused.Unlock()
			if kicked {
				if got := c.want(t, gotDisconnect).NBT(); got != "enough" {
					t.Errorf("disconnected with %v", got)
				}
				c.conn.Close()
			}
			if !t.Failed() {
				receive(t, i.closed, "the end")
			}
			if !p.left.Load() {
				t.Error("the handlers are still there")
			}
		}
	}
}

// TestHandlersStay: a client that goes while plugins hear of its end takes no handlers away under their hands.
func TestHandlersStay(t *testing.T) {
	n, d, p := withPlugins(t, options(t, false), true)
	c, i := connect(t, n, d, false)
	eventually(t, "player", func() bool { return p.player() != 0 })
	release, gone := i.link.(port.Steady).Keep()
	if release == nil || gone != nil {
		t.Fatal("the handlers go before anybody has left")
	}
	c.conn.Close()
	time.Sleep(200 * time.Millisecond)
	if p.left.Load() {
		t.Error("the handlers are gone too early")
	}
	release()
	receive(t, i.closed, "the end")
	eventually(t, "the end of the handlers", p.left.Load)

	c, i = connect(t, n, d, false)
	p.parting.Lock()
	c.conn.Close()
	eventually(t, "the end of the client", func() bool {
		if release, gone = i.link.(port.Steady).Keep(); release != nil {
			release()
		}
		return gone != nil
	})
	select {
	case <-gone:
		t.Error("the handlers are said to be gone too early")
	default:
	}
	p.parting.Unlock()
	receive(t, gone, "the end of the handlers")
	receive(t, i.closed, "the end")
}

// TestPluginsLost: who has to leave because the plugins are gone hears why, however soon.
func TestPluginsLost(t *testing.T) {
	for range 20 {
		n, d, p := withPlugins(t, options(t, false), true)
		c, i := connect(t, n, d, false)
		p.lose()
		go p.hub.Detach()
		i.link.Close(text.Plain("no plugins"))
		if got := c.want(t, gotDisconnect).NBT(); got != "no plugins" {
			t.Fatalf("disconnected with %v", got)
		}
	}
}

// TestDetourBehindProxy: the time limit for the PROXY header ends with the header.
func TestDetourBehindProxy(t *testing.T) {
	o := options(t, false)
	o.ProxyProtocol = true
	n, d, _ := withPlugins(t, o, true)
	c := dialFrom(t, n, "198.51.100.7")
	if err := c.join("Steve", false); err != nil {
		t.Fatal(err)
	}
	i := receive(t, d.joined, "join")
	select {
	case err := <-i.closed:
		t.Fatalf("the connection ended with %v", err)
	case <-time.After(proxyHeaderWait + time.Second):
	}
	c.send(sentChat, func(w *wire.Writer) { w.String("hello") })
	receive(t, i.messages, "chat")
}
