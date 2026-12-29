package network

import (
	"bytes"
	"context"
	"net"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/ring"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/adapter/rawpipe"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/text"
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
	watches bool // from the first packet
	paused  sync.Mutex

	mu         sync.Mutex
	changed    *sync.Cond
	queue      []record
	lost       bool
	connection uint32 // the last one that came to play
	seen       [][]byte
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
			p.send(ring.PacketAnswer, r.connection, []byte{map[bool]byte{true: 1}[p.watches]})
		case ring.PacketIn, ring.PacketOut, ring.PacketMark:
			p.send(r.method, r.connection, r.body)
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
	o.Tunnel = func(ctx context.Context, tcp *net.TCPConn, remote netip.AddrPort) (Tunnel, error) {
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
