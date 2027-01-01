package network

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/frame"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/login"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/platform/buf"
	"github.com/sirin-interact/gopher/internal/platform/log"
)

func TestPlay(t *testing.T) {
	for name, online := range map[string]bool{"plain": false, "encrypted": true} {
		t.Run(name, func(t *testing.T) {
			n, d := newNetwork(t, options(t, online)), newDoor()
			start(t, n, d)
			c, player := connect(t, n, d, online)
			if player.player.Profile.Name != "Steve" || player.link.ID() == 0 || !player.link.Remote().Addr().IsLoopback() {
				t.Errorf("player %+v from %v", player.player, player.link.Remote())
			}
			shared := buf.Get(0)
			shared.B = append(shared.B, payload(n, 1, 2000)...)
			player.link.Queue(shared)
			player.link.QueueOwn(payload(n, 2, 10))
			player.link.Inject(payload(n, 0, 10))
			shared.B = shared.B[:0]
			if shared.Refs.Load() != 1 {
				t.Error("the link kept a reference")
			}
			n.flushNow([]port.Link{player.link})
			c.wantPayload(t, 0, 10)
			c.wantPayload(t, 1, 2000)
			c.wantPayload(t, 2, 10)

			c.add(sentChat, func(w *wire.Writer) { w.String("hi") })
			c.add(sentIgnored, nil)
			c.add(sentTickEnd, nil)
			c.flush()
			if m := receive(t, player.messages, "chat"); m != (in.Chat{Text: "hi"}) {
				t.Errorf("got %+v", m)
			}
			if m := receive(t, player.messages, "tick end"); m != (in.TickEnd{}) {
				t.Errorf("got %+v", m)
			}
			c.conn.Close()
			err := receive(t, player.closed, "end")
			if known := reasoned(nil); err == nil || errors.As(err, &known) {
				t.Errorf("client left, but got %v", err)
			}
			player.link.QueueOwn(payload(n, 3, 10))
			player.link.Inject(payload(n, 3, 10))
			player.link.Close(text.Plain("late"))
			n.flushNow([]port.Link{player.link})
			// whoever has sent the last tick may still be about to say so
			eventually(t, "a closed link without a backlog", func() bool { return player.link.Pending() == 0 })
		})
	}
}

func TestCloseDeliversWhatWasQueued(t *testing.T) {
	n, d := newNetwork(t, options(t, true)), newDoor()
	start(t, n, d)
	c, player := connect(t, n, d, true)
	player.link.QueueOwn(payload(n, 1, 5000))
	player.link.Inject(payload(n, 0, 5))
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() { player.link.Close(text.Plain("Bye")) })
	}
	wg.Wait()
	wantReason(t, receive(t, player.closed, "end"), errKicked)
	c.wantPayload(t, 0, 5)
	c.wantPayload(t, 1, 5000)
	c.wantDisconnect(t, "Bye")
	c.wantEnd(t)
}

func TestClientErrors(t *testing.T) {
	nothing := func(*wire.Writer) {}
	for name, c := range map[string]struct {
		act     func(*client)
		message string
		cause   error
	}{
		"unknown packet":  {func(c *client) { c.send(0x7f, nothing) }, "disconnect.packetError", nil},
		"trailing data":   {func(c *client) { c.send(sentTickEnd, func(w *wire.Writer) { w.U8(1) }) }, "disconnect.packetError", wire.ErrTrailing},
		"empty frame":     {func(c *client) { c.conn.Write([]byte{0}) }, "disconnect.packetError", nil},
		"broken zlib":     {func(c *client) { c.conn.Write([]byte{4, 0x80, 4, 1, 1}) }, "disconnect.packetError", nil},
		"unasked beat":    {func(c *client) { c.send(sentKeepAlive, func(w *wire.Writer) { w.I64(1) }) }, "disconnect.timeout", errSilent},
		"unasked restart": {func(c *client) { c.send(sentSwitched, nothing) }, "disconnect.packetError", errUnasked},
		"panic":           {func(c *client) { c.send(sentBomb, nothing) }, "multiplayer.disconnect.generic", nil},
	} {
		t.Run(name, func(t *testing.T) {
			var said bytes.Buffer
			output, err := log.Open("", &said, false)
			if err != nil {
				t.Fatal(err)
			}
			o := options(t, false)
			o.Log = output.Logger()
			n, d := newNetwork(t, o), newDoor()
			start(t, n, d)
			client, player := connect(t, n, d, false)
			c.act(client)
			client.wantDisconnect(t, c.message)
			client.wantEnd(t)
			err = receive(t, player.closed, "end")
			output.Close()
			if named := strings.Contains(said.String(), "Steve: network: no client sends this: "); named != (c.message == "disconnect.packetError") {
				t.Errorf("the log says %q", said.String())
			}
			if known := reasoned(nil); !errors.As(err, &known) || c.cause != nil && !errors.Is(err, c.cause) {
				t.Errorf("connection ended with %v", err)
			}
			if len(player.messages) > 0 {
				t.Errorf("the session got %T", <-player.messages)
			}
		})
	}
}

type refusal struct{ error }

func (refusal) Reason() text.Text { return text.Plain("No room") }

func TestSessionRefusesPlayer(t *testing.T) {
	n, d := newNetwork(t, options(t, false)), newDoor()
	d.join = func(context.Context, *inbox) error { return refusal{errors.New("full")} }
	start(t, n, d)
	c, err := dial(n.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.conn.Close()
	if err := c.join("Steve", false); err != nil {
		t.Fatal(err)
	}
	c.wantDisconnect(t, "No room")
	c.wantEnd(t)
}

func TestSessionRefusesMessage(t *testing.T) {
	n, d := newNetwork(t, options(t, false)), newDoor()
	d.join = func(_ context.Context, i *inbox) error {
		i.push = func(in.Message) error { return refusal{errors.New("inbox is full")} }
		return nil
	}
	start(t, n, d)
	c, player := connect(t, n, d, false)
	c.send(sentTickEnd, nil)
	c.wantDisconnect(t, "No room")
	if err := receive(t, player.closed, "end"); !strings.Contains(err.Error(), "inbox is full") {
		t.Error(err)
	}
}

func TestShutdown(t *testing.T) {
	n, d := newNetwork(t, options(t, false)), newDoor()
	stop := start(t, n, d)
	c, player := connect(t, n, d, false)
	stop()
	c.wantDisconnect(t, "multiplayer.disconnect.server_shutdown")
	wantReason(t, receive(t, player.closed, "end"), errShutdown)
	if _, err := net.Dial("tcp", n.Addr().String()); err == nil {
		t.Error("the port is still open")
	}
}

func TestShutdownInAnyState(t *testing.T) {
	const quick = 3 * time.Second
	for name, reach := range map[string]func(*testing.T, *Network, *door, *client){
		"PROXY header": nil,
		"handshake":    nil,
		"login":        func(_ *testing.T, _ *Network, _ *door, c *client) { c.handshake(2); c.flush() },
		"leaving play": func(t *testing.T, n *Network, d *door, c *client) { leavePlay(t, n, d, c) },
		"configuration": func(t *testing.T, n *Network, d *door, c *client) {
			player := leavePlay(t, n, d, c)
			c.send(sentSwitched, nil)
			receive(t, player.messages, "confirmation")
			c.read()
		},
	} {
		t.Run(name, func(t *testing.T) {
			n, d := newNetwork(t, options(t, false)), newDoor()
			n.ProxyProtocol = name == "PROXY header"
			stop := start(t, n, d)
			c, err := dial(n.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			defer c.conn.Close()
			eventually(t, "connection", func() bool { return n.logins.count() == 1 })
			if reach != nil {
				reach(t, n, d, c)
			}
			begin := time.Now()
			stop()
			if took := time.Since(begin); took > quick {
				t.Errorf("took %v", took)
			}
		})
	}
}

// held is a visit that a plugin does not end.
type held struct {
	passing
	guests chan port.Guest
}

func (h held) Prepare(ctx context.Context, _ port.Player) error {
	<-ctx.Done()
	return ctx.Err()
}

type holding struct {
	*door
	held
	first bool // also those who have just logged in
}

func (h *holding) Receive(g port.Guest, again bool) port.Visit {
	if !again && !h.first {
		return passing{}
	}
	h.guests <- g
	return h.held
}

// TestShutdownTellsThoseWhoWait: the server says why and ends all connections right after that.
func TestShutdownTellsThoseWhoWait(t *testing.T) {
	const many = 20
	for _, first := range []bool{true, false} {
		t.Run(fmt.Sprintf("first %v", first), func(t *testing.T) {
			n := newNetwork(t, options(t, false))
			d := &holding{newDoor(), held{guests: make(chan port.Guest, many)}, first}
			stop := start(t, n, d)
			var guests []port.Guest
			ends := make(chan error, many)
			for range many {
				c, err := dial(n.Addr().String())
				if err != nil {
					t.Fatal(err)
				}
				defer c.conn.Close()
				if first {
					go func() { ends <- c.join("Steve", false) }()
				} else {
					leavePlay(t, n, d.door, c)
					c.add(sentSwitched, nil)
					go func() { ends <- c.configure() }()
				}
				guests = append(guests, receive(t, d.guests, "visit"))
			}
			for _, g := range guests {
				g.Close(text.Plain("we close"))
			}
			stop()
			for range many {
				if err := receive(t, ends, "end"); err == nil || !strings.Contains(err.Error(), "we close") {
					t.Errorf("a client ends with %v", err)
				}
			}
		})
	}
}

// leavePlay joins and is told to go back to the configuration state.
func leavePlay(t *testing.T, n *Network, d *door, c *client) *inbox {
	t.Helper()
	if err := c.join("Steve", false); err != nil {
		t.Fatal(err)
	}
	player := receive(t, d.joined, "join")
	player.link.QueueOwn(n.reconfigure)
	n.flushNow([]port.Link{player.link})
	c.want(t, gotReconfigure)
	return player
}

func TestShutdownWhileJoining(t *testing.T) {
	n, d := newNetwork(t, options(t, false)), newDoor()
	joining := make(chan struct{})
	d.join = func(ctx context.Context, _ *inbox) error {
		close(joining)
		<-ctx.Done()
		return ctx.Err()
	}
	stop := start(t, n, d)
	c, err := dial(n.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.conn.Close()
	if err := c.join("Steve", false); err != nil {
		t.Fatal(err)
	}
	receive(t, joining, "join")
	stop()
	c.wantDisconnect(t, "multiplayer.disconnect.server_shutdown")
}

func TestReconfiguration(t *testing.T) {
	n, d := newNetwork(t, options(t, true)), newDoor()
	n.beatInterval = time.Second
	start(t, n, d)
	c, player := connect(t, n, d, true)
	chat := buf.Get(0)
	chat.B = append(chat.B, chatFrame(n, "hi")...)
	player.link.QueueChat(chat, nil)
	player.link.QueueOwn(n.reconfigure)
	player.link.QueueOwn(payload(n, 1, 10))
	player.link.Inject(payload(n, 1, 10))
	n.flushNow([]port.Link{player.link})
	skipBeats(t, c, gotChat)
	skipBeats(t, c, gotReconfigure)
	c.add(sentSwitched, nil)
	if err := c.configure(); err != nil {
		t.Fatal(err)
	}
	for m := in.Message(nil); m != (in.Reconfigured{}); {
		m = receive(t, player.messages, "confirmation")
	}
	again := receive(t, d.joined, "second join")
	if again.link != player.link {
		t.Error("the link changed")
	}
	again.link.QueueChat(chat, nil)
	n.flushNow([]port.Link{again.link})
	if index := skipBeats(t, c, gotChat).VarInt(); index != 0 {
		t.Errorf("chat goes on with index %d", index)
	}
	c.want(t, gotKeepAlive)
	c.conn.Close()
	receive(t, again.closed, "end")
	if len(player.closed) != 0 {
		t.Error("the first inbox was closed too")
	}
}

func TestReconfigurationIsRecognised(t *testing.T) {
	for _, level := range []int{0, -1, 1, 6} {
		for _, threshold := range []int{-1, 0, threshold} {
			o := options(t, false)
			server := *o.Login
			server.Threshold = threshold
			o.Login, o.Level = &server, level
			l, _ := linked(t, newNetwork(t, o), false)
			frames, err := frame.NewEncoder(l.Level)
			if err != nil {
				t.Fatal(err)
			}
			packet, _ := l.Codec.Append(nil, &out.Reconfigure{})
			framed, err := frames.Append(nil, packet, threshold)
			if err != nil {
				t.Fatal(err)
			}
			if l.QueueOwn(framed); !l.switching {
				t.Errorf("missed with level %d and threshold %d", level, threshold)
			}
		}
	}
}

// skipBeats answers keep-alives until another packet comes.
func skipBeats(t testing.TB, c *client, want int32) *wire.Reader {
	t.Helper()
	for {
		id, r, err := c.read()
		if err != nil {
			t.Fatal(err)
		}
		if id != gotKeepAlive {
			if id != want {
				t.Fatalf("got packet %#x, want %#x", id, want)
			}
			return r
		}
		c.send(sentKeepAlive, func(w *wire.Writer) { w.I64(r.I64()) })
	}
}

func TestIgnoredReconfiguration(t *testing.T) {
	n, d := newNetwork(t, options(t, false)), newDoor()
	n.beatInterval = 100 * time.Millisecond
	start(t, n, d)
	c, player := connect(t, n, d, false)
	player.link.QueueOwn(n.reconfigure)
	n.flushNow([]port.Link{player.link})
	skipBeats(t, c, gotReconfigure)
	c.wantEnd(t)
	wantReason(t, receive(t, player.closed, "end"), errSilent)
}

func TestLoginDoesNotLastForever(t *testing.T) {
	n, d := newNetwork(t, options(t, false)), newDoor()
	n.loginLimit = 100 * time.Millisecond
	start(t, n, d)
	c, err := dial(n.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.conn.Close()
	c.handshake(2)
	c.flush()
	c.wantEnd(t)
	eventually(t, "end of the login", func() bool { return n.logins.count() == 0 })
}

func TestStatusIsAnswered(t *testing.T) {
	n, d := newNetwork(t, options(t, false)), newDoor()
	start(t, n, d)
	c, err := dial(n.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.conn.Close()
	c.handshake(1)
	c.add(0, nil)
	c.add(1, func(w *wire.Writer) { w.I64(7) })
	c.flush()
	if !strings.Contains(c.want(t, 0).String(1000), "26.3") {
		t.Error("no status")
	}
	if c.want(t, 1).I64() != 7 {
		t.Error("wrong pong")
	}
	c.wantEnd(t)
}

func TestThrottledLogin(t *testing.T) {
	o := options(t, false)
	o.Throttle, o.ProxyProtocol = time.Hour, true
	n, d := newNetwork(t, o), newDoor()
	start(t, n, d)
	from := func(addr string) *client { t.Helper(); return dialFrom(t, n, addr) }
	first := from("198.51.100.1")
	if err := first.join("Steve", false); err != nil {
		t.Fatal(err)
	}
	if got := receive(t, d.joined, "join").link.Remote(); got != netip.MustParseAddrPort("198.51.100.1:5000") {
		t.Errorf("player comes from %v", got)
	}
	c := from("198.51.100.1")
	c.handshake(1)
	c.send(0, nil)
	c.want(t, 0)
	c = from("198.51.100.1")
	c.handshake(2)
	c.send(0, func(w *wire.Writer) { w.String("Steve"); w.UUID([16]byte{}) })
	if got := c.want(t, 0).String(1000); got != `"Connection throttled! Please wait before reconnecting."` {
		t.Errorf("refused with %s", got)
	}
	c.wantEnd(t)
	if err := from("198.51.100.2").join("Alex", false); err != nil {
		t.Error(err)
	}
	c, err := dial(n.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.conn.Close()
	if err := c.join("Steve", false); err == nil {
		t.Error("a connection without PROXY header was accepted")
	}
}

func TestLoginsPerAddress(t *testing.T) {
	const most = 3
	var b bytes.Buffer
	output, err := log.Open("", &b, false)
	if err != nil {
		t.Fatal(err)
	}
	o := options(t, false)
	o.LoginsPerAddr, o.ProxyProtocol, o.Log = most, true, output.Logger()
	n, d := newNetwork(t, o), newDoor()
	stop := start(t, n, d)
	var idle []*client
	for range most {
		idle = append(idle, dialFrom(t, n, "198.51.100.1"))
	}
	open := func() int {
		n.quota.mu.Lock()
		defer n.quota.mu.Unlock()
		return n.quota.open[netip.MustParsePrefix("198.51.100.1/32")]
	}
	eventually(t, "idle connections", func() bool { return open() == most })
	for range 5 {
		dialFrom(t, n, "198.51.100.1").wantEnd(t)
	}
	if err := dialFrom(t, n, "198.51.100.2").join("Alex", false); err != nil {
		t.Error(err)
	}
	idle[0].conn.Close()
	eventually(t, "end of a connection", func() bool { return open() == most-1 })
	for range most + 1 {
		if err := dialFrom(t, n, "198.51.100.1").join("Steve", false); err != nil {
			t.Fatal(err)
		}
		eventually(t, "end of a login", func() bool { return open() == most-1 })
	}
	stop()
	if len(n.quota.open) != 0 {
		t.Errorf("still counted: %v", n.quota.open)
	}
	output.Close()
	if line := b.String(); strings.Count(line, "refused") != 1 || !strings.Contains(line, "198.51.100.1") {
		t.Errorf("logged %q", line)
	}
}

// TestMostConnections: the server needs open files for more than connections.
func TestMostConnections(t *testing.T) {
	n, d := newNetwork(t, options(t, false)), newDoor()
	if n.mostOpen < 100 {
		t.Errorf("only %d connections", n.mostOpen)
	}
	n.mostOpen = 2
	start(t, n, d)
	var idle []*client
	for range 2 {
		c, err := dial(n.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		defer c.conn.Close()
		idle = append(idle, c)
	}
	eventually(t, "idle connections", func() bool { return n.open.Load() == 2 })
	refused, err := dial(n.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer refused.conn.Close()
	refused.wantEnd(t)
	idle[0].conn.Close()
	eventually(t, "end of a connection", func() bool { return n.open.Load() == 1 })
	next, err := dial(n.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer next.conn.Close()
	if err := next.join("Steve", false); err != nil {
		t.Error(err)
	}
}

func TestProxyHeaderNeedsOption(t *testing.T) {
	n, d := newNetwork(t, options(t, false)), newDoor()
	start(t, n, d)
	if err := dialFrom(t, n, "198.51.100.1").join("Steve", false); err == nil || len(d.joined) > 0 {
		t.Error("a client chose its own address")
	}
}

func TestLogHidesAddresses(t *testing.T) {
	for _, hide := range []bool{false, true} {
		var b bytes.Buffer
		output, err := log.Open("", &b, false)
		if err != nil {
			t.Fatal(err)
		}
		o := options(t, true)
		o.HideAddrs, o.Log = hide, output.Logger()
		n := newNetwork(t, o)
		stop := start(t, n, newDoor())
		c, err := dial(n.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		c.handshake(2)
		c.send(0, func(w *wire.Writer) { w.String("Steve"); w.UUID([16]byte{}) })
		c.want(t, 1)
		c.send(9, nil)
		c.read()
		addr := c.conn.LocalAddr().String()
		c.conn.Close()
		eventually(t, "end of the login", func() bool { return n.logins.count() == 0 })
		stop()
		output.Close()
		if line := b.String(); !strings.Contains(line, "Disconnecting Steve ("+map[bool]string{false: "/" + addr, true: "IP hidden"}[hide]+")") || strings.Contains(line, addr) == hide {
			t.Errorf("hide %v: %s", hide, line)
		}
	}
}

// TestWhoLeavesBeforeTheGame: the owner reads why somebody with a name never came, and nothing about strangers.
func TestWhoLeavesBeforeTheGame(t *testing.T) {
	hello := func(t *testing.T, c *client) {
		c.handshake(2)
		c.send(0, func(w *wire.Writer) { w.String("Steve"); w.UUID([16]byte{}) })
		c.want(t, 3)
	}
	configuring := func(t *testing.T, c *client) {
		hello(t, c)
		c.compress(threshold)
		c.want(t, 2)
		c.send(3, nil)
		c.read()
	}
	leave := func(c *client) { c.conn.Close() }
	for name, x := range map[string]struct {
		reach func(*testing.T, *Network, *door, *client)
		end   func(*client) // nil when the server stops
		want  string
	}{
		"stranger":            {func(_ *testing.T, _ *Network, _ *door, c *client) { c.handshake(2); c.flush() }, leave, ""},
		"login":               {func(t *testing.T, _ *Network, _ *door, c *client) { hello(t, c) }, leave, "Disconnected"},
		"configuration":       {func(t *testing.T, _ *Network, _ *door, c *client) { configuring(t, c) }, leave, "Disconnected"},
		"login, stop":         {func(t *testing.T, _ *Network, _ *door, c *client) { hello(t, c) }, nil, "Server closed"},
		"configuration, stop": {func(t *testing.T, _ *Network, _ *door, c *client) { configuring(t, c) }, nil, "Server closed"},
		"again": {func(t *testing.T, n *Network, d *door, c *client) {
			player := leavePlay(t, n, d, c)
			c.send(sentSwitched, nil)
			receive(t, player.messages, "confirmation")
			c.read()
		}, leave, "Disconnected"},
	} {
		t.Run(name, func(t *testing.T) {
			var said bytes.Buffer
			output, err := log.Open("", &said, false)
			if err != nil {
				t.Fatal(err)
			}
			o := options(t, false)
			o.Log = output.Logger()
			n, d := newNetwork(t, o), newDoor()
			stop := start(t, n, d)
			c, err := dial(n.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			defer c.conn.Close()
			addr := c.conn.LocalAddr().String()
			x.reach(t, n, d, c)
			if x.end != nil {
				x.end(c)
				eventually(t, "end of the connection", func() bool { return n.open.Load() == 0 })
			}
			stop()
			output.Close()
			want := ""
			if x.want != "" {
				want = "Steve (/" + addr + ") lost connection: " + x.want
			}
			if line := said.String(); strings.Contains(line, "lost connection") != (want != "") || !strings.Contains(line, want) {
				t.Errorf("the log says %q, want %q", line, want)
			}
		})
	}
}

// TestWhoBreaksOff: the session learns whether a client has ended its connection or broken it off, also behind plugins that look on.
func TestWhoBreaksOff(t *testing.T) {
	for _, watched := range []bool{false, true} {
		for _, breaks := range []bool{false, true} {
			var n *Network
			var d *door
			if watched {
				n, d, _ = withPlugins(t, options(t, false), true)
			} else {
				n, d = newNetwork(t, options(t, false)), newDoor()
				start(t, n, d)
			}
			c, player := connect(t, n, d, false)
			if conn := c.conn.(*net.TCPConn); breaks {
				conn.SetLinger(0)
				conn.Close()
			} else {
				conn.CloseWrite()
			}
			if err := receive(t, player.closed, "end"); err == nil || errors.Is(err, port.ErrReset) != breaks {
				t.Errorf("watched %v, broken off %v: %v", watched, breaks, err)
			}
		}
	}
}

func TestNewChecksOptions(t *testing.T) {
	good := options(t, false)
	for name, change := range map[string]func(*Options){
		"login": func(o *Options) { o.Login = nil }, "codec": func(o *Options) { o.Codec = nil }, "workers": func(o *Options) { o.Workers = 0 },
	} {
		o := good
		change(&o)
		if _, err := New(o); err == nil {
			t.Errorf("accepted without %s", name)
		}
	}
	n := newNetwork(t, good)
	if err := n.Serve(t.Context(), newDoor()); err == nil {
		t.Error("served without a port")
	}
	if err := n.Listen("127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	defer n.listener.Close()
	if err := newNetwork(t, good).Listen(n.Addr().String()); err == nil {
		t.Error("one port was opened twice")
	}
}

func TestProxyTurnsThrottleOff(t *testing.T) {
	o := options(t, false)
	o.Throttle = time.Hour
	server := *o.Login
	server.Proxy = forwarder{}
	o.Login = &server
	if n := newNetwork(t, o); n.throttle.wait != 0 || n.quota.most > 0 {
		t.Error("all players of a proxy share one address")
	}
}

type forwarder struct{ login.Forwarder }

// TestBrokenTunnel: when the plugins that look at packets do not answer, players are told, and the server stays in their list.
func TestBrokenTunnel(t *testing.T) {
	o := options(t, false)
	o.Tunnel = func(context.Context, Socket, netip.AddrPort) (Tunnel, error) {
		return nil, errors.New("no answer")
	}
	n, d := newNetwork(t, o), newDoor()
	start(t, n, d)
	c, err := dial(n.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.conn.Close()
	c.handshake(2)
	c.send(0, func(w *wire.Writer) { w.String("Steve"); w.UUID([16]byte{}) })
	if got := c.want(t, 0).String(1000); !strings.Contains(got, "multiplayer.disconnect.slow_login") {
		t.Errorf("refused with %s", got)
	}
	c.wantEnd(t)
	if c, err = dial(n.Addr().String()); err != nil {
		t.Fatal(err)
	}
	defer c.conn.Close()
	c.handshake(1)
	c.send(0, nil)
	if !strings.Contains(c.want(t, 0).String(1000), "26.3") {
		t.Error("no status")
	}
}

// TestRefusedWithoutPlugins: an address with too many logins does not keep the plugins busy.
func TestRefusedWithoutPlugins(t *testing.T) {
	o := options(t, false)
	o.LoginsPerAddr, o.ProxyProtocol = 2, true
	var tunnels atomic.Int32
	o.Tunnel = func(context.Context, Socket, netip.AddrPort) (Tunnel, error) {
		tunnels.Add(1)
		return nil, nil
	}
	n, d := newNetwork(t, o), newDoor()
	start(t, n, d)
	for range 2 {
		dialFrom(t, n, "198.51.100.7")
	}
	eventually(t, "logins", func() bool { return tunnels.Load() == 2 })
	for range 5 {
		dialFrom(t, n, "198.51.100.7").wantEnd(t)
	}
	if got := tunnels.Load(); got != 2 {
		t.Errorf("%d connections went to the plugins", got)
	}
}

func TestSocketFile(t *testing.T) {
	dir, err := os.MkdirTemp("", "s") // the path has to be short
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	path := filepath.Join(dir, "door")
	left, err := net.Listen("unix", path)
	if err != nil {
		t.Skip(err)
	}
	left.(*net.UnixListener).SetUnlinkOnClose(false)
	n, d := newNetwork(t, options(t, false)), newDoor()
	if err := n.Listen("unix:" + path); err == nil {
		t.Fatal("took the socket of a server that runs")
	}
	left.Close()
	if err := n.Listen("unix:" + path); err != nil {
		t.Fatalf("a killed server is in the way: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	ended := make(chan error, 1)
	go func() { ended <- n.Serve(ctx, d) }()
	conn, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	c := newClient(conn)
	if err := c.join("Steve", false); err != nil {
		t.Fatal(err)
	}
	player := receive(t, d.joined, "player")
	player.link.QueueOwn(payload(n, 1, 5000))
	n.flushNow([]port.Link{player.link})
	c.wantPayload(t, 1, 5000)
	if at := player.link.Remote(); !at.Addr().IsLoopback() {
		t.Errorf("the player comes from %v", at)
	}
	cancel()
	if err := receive(t, ended, "end"); err != nil {
		t.Error(err)
	}
}

// pairs is a listener that hands out two connections without a pause in between.
type pairs struct {
	net.Listener
	second net.Conn
}

func (p *pairs) Accept() (net.Conn, error) {
	if c := p.second; c != nil {
		p.second = nil
		return c, nil
	}
	first, err := p.Listener.Accept()
	if err == nil {
		p.second, err = p.Listener.Accept()
	}
	return first, err
}

// TestStrangersMakeRoomAtOnce: a player gets in although the stranger who has the only place was accepted right before.
func TestStrangersMakeRoomAtOnce(t *testing.T) {
	n, d := newNetwork(t, options(t, false)), newDoor()
	n.mostLogins = 1
	if err := n.Listen("127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	n.listener = &pairs{Listener: n.listener}
	serve(t, n, d)
	for range 100 {
		stranger, err := dial(n.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		c, _ := connect(t, n, d, false)
		stranger.wantEnd(t)
		stranger.conn.Close()
		c.conn.Close()
	}
}

// TestStrangersMakeRoom fills all places with connections that never log in. Players get in all the same, and stay.
func TestStrangersMakeRoom(t *testing.T) {
	for _, online := range []bool{false, true} {
		n, d := newNetwork(t, options(t, online)), &holding{door: newDoor(), held: held{guests: make(chan port.Guest, 9)}, first: true}
		n.mostLogins = 4
		start(t, n, d)
		addr := n.Addr().String()
		for i := range 3 { // whose resource packs take their time
			c, err := dial(addr)
			if err != nil {
				t.Fatal(err)
			}
			defer c.conn.Close()
			go func() { _ = c.join(fmt.Sprint("Player", i), online) }()
			receive(t, d.guests, "guest")
		}
		var before *client
		for i := range 5 {
			c, err := dial(addr)
			if err != nil {
				t.Fatal(err)
			}
			defer c.conn.Close()
			if i%2 == 1 {
				c.handshake(2)
				if err := c.flush(); err != nil {
					t.Fatal(err)
				}
			}
			if before != nil {
				before.wantEnd(t)
			}
			before = c
			eventually(t, "connection", func() bool { return n.logins.count() == 4 })
		}
		c, err := dial(addr)
		if err != nil {
			t.Fatal(err)
		}
		defer c.conn.Close()
		go func() { _ = c.join("Player4", online) }()
		receive(t, d.guests, "guest")
		eventually(t, "end of the others", func() bool { return n.logins.count() == 4 })

		// All of them are known now.
		last, err := dial(addr)
		if err != nil {
			t.Fatal(err)
		}
		defer last.conn.Close()
		last.wantEnd(t)
		if got := n.logins.count(); got != 4 {
			t.Errorf("%d of 4 players are still there", got)
		}
	}
}
