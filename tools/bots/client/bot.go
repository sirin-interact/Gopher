package client

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"sync"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/crypt"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/frame"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/tools/bots/layout"
)

const (
	silence     = 30 * time.Second // after which a client gives up on its server
	tickLength  = 50 * time.Millisecond
	defaultView = 10
)

// ErrClosed is the end of a bot that was told to leave.
var ErrClosed = errors.New("bot left the server")

// Kicked is the end of a bot that the server disconnected.
type Kicked struct{ Reason string }

func (k *Kicked) Error() string { return "kicked: " + k.Reason }

// Transferred is the end of a bot that the server sent to another one.
type Transferred struct {
	Host string
	Port int32
}

func (t *Transferred) Error() string { return fmt.Sprintf("transferred to %s:%d", t.Host, t.Port) }

// Account proves to the session service that a player joins a server.
type Account struct {
	ID   [16]byte
	Join func(ctx context.Context, serverID string) error
	// Vouch signs the claim that a chat key belongs to the player. Trust checks such a signature. Both may be nil.
	Vouch func(claim []byte) []byte
	Trust func(claim, signature []byte) error
}

type Options struct {
	Name    string
	Host    string   // host:port as a player would type it
	Account *Account // nil for servers in offline mode
	View    int8     // view distance in chunks, 0 for vanilla's default
	Silent  bool     // sends no key for signed chat, like some modified clients
	Deaf    bool     // never tells the server which messages it has seen, unless it says something
	Lenient bool     // like a real client, put up with packets about things that nobody announced, which some plugins send
	// Forwarded is what a proxy sends in place of the host. The server may then give the bot another name.
	Forwarded string
	// Answer replies to questions that only proxies and modified clients understand. Without it the bot understands none.
	Answer func(channel string, question []byte) []byte
	// Channels are those of plugins that the bot listens to. Reply is asked for an answer to what comes there, nil for none.
	Channels []string
	Reply    func(channel string, data []byte) []byte
	// Dialog is asked what to do with a dialog, during which it must not use the bot. Without it, or when it returns nil, dialogs
	// stay open.
	Dialog func(Dialog) *Answer
	// Record sees every packet in both directions, before it is judged. It must not keep the packet, and it must be safe for
	// concurrent use.
	Record func(state string, clientbound bool, packet []byte)
	// Watch hears of every packet of the play state. Its values, as words, are there for those that want them during the call.
	Watch func(packet string, values func() []string)
}

// Stats counts what a bot has seen so far.
type Stats struct {
	Packets, Bytes int64 // received, Bytes before decompression
	Chunks         int64
	EntityMoves    int64
	EntityWay      float64 // blocks that the entities in sight have moved
	Hits           int64   // damage done to the bot and to what it sees
	Blocks         int64   // changes of single blocks
	Walked         float64 // blocks that the bot went, teleports excluded
	Corrections    int64   // teleports after the first one: the server did not accept a movement
	Spawns         int64   // times the bot came to stand in a world
	Latency        time.Duration
}

// Bot is one client in the play state. Its methods may be called from any goroutine.
type Bot struct {
	game     *Game
	options  Options
	conn     net.Conn
	in       *frame.Reader
	received counter

	sending sync.Mutex // held while writing, so that frames leave in the order in which they were encrypted
	encrypt *crypt.CFB8
	spare   []byte

	done chan struct{}
	stop context.CancelFunc

	mu        sync.Mutex // guards everything below
	err       error
	out       []byte
	packet    wire.Writer
	threshold int
	state     layout.State
	reader    *layout.Reader
	session
	waiters []*waiter
	stats   Stats
}

// counter counts the bytes of a connection.
type counter struct {
	net.Conn
	n int64
}

func (c *counter) Read(p []byte) (int, error) {
	if err := c.SetReadDeadline(time.Now().Add(silence)); err != nil {
		return 0, err
	}
	n, err := c.Conn.Read(p)
	c.n += int64(n)
	return n, err
}

// Join logs in over conn and returns once the bot stands in the world. The bot owns the connection from then on.
func (g *Game) Join(ctx context.Context, conn net.Conn, o Options) (*Bot, error) {
	if o.View == 0 {
		o.View = defaultView
	}
	if o.Record == nil {
		o.Record = func(string, bool, []byte) {}
	}
	b := &Bot{game: g, options: o, conn: conn, threshold: -1, reader: g.version.NewReader(), done: make(chan struct{})}
	b.received.Conn = conn
	b.in = frame.NewReader(&b.received, frame.MaxPacket)
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	err := b.login(ctx)
	if err == nil {
		err = b.configure()
	}
	if !stop() && ctx.Err() != nil {
		err = context.Cause(ctx)
	}
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("%s: %w", o.Name, err)
	}
	running, cancel := context.WithCancel(context.Background())
	b.stop = cancel
	go b.receive()
	go b.tick(running)
	if err := b.Ready(ctx); err != nil {
		b.fail(err)
		return nil, fmt.Errorf("%s: %s: %w", o.Name, b.missing(), err)
	}
	return b, nil
}

// missing tells what keeps the bot from standing in the world.
func (b *Bot) missing() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	switch {
	case !b.joined:
		return "no login packet yet"
	case !b.positioned:
		return "no position yet"
	case !b.chunksFollow:
		return "no word that chunks will follow"
	}
	return "chunks around the player are missing"
}

// Ready waits until the bot stands in the world, for example after its death.
func (b *Bot) Ready(ctx context.Context) error {
	return b.await(ctx, func() (bool, error) { return b.spawned, nil })
}

// Close leaves the server.
func (b *Bot) Close() { b.fail(ErrClosed) }

// Done is closed when the bot has left the server for any reason.
func (b *Bot) Done() <-chan struct{} { return b.done }

// Err tells why the bot is gone, nil while it plays.
func (b *Bot) Err() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.err
}

func (b *Bot) Name() string { return b.options.Name }

func (b *Bot) Stats() Stats {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.stats
}

// fail ends the bot. Only the first reason counts.
func (b *Bot) fail(err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.err != nil {
		return
	}
	b.err = err
	b.conn.Close()
	b.stop()
	for _, w := range b.waiters {
		w.result <- err
	}
	b.waiters = nil
	close(b.done)
}

type waiter struct {
	ready  func() (bool, error)
	result chan error
}

// await blocks until ready says so. It is asked, with the state locked, after every packet and every tick.
func (b *Bot) await(ctx context.Context, ready func() (bool, error)) error {
	b.mu.Lock()
	if b.err != nil {
		defer b.mu.Unlock()
		return b.err
	}
	if ok, err := ready(); ok || err != nil {
		b.mu.Unlock()
		return err
	}
	w := &waiter{ready, make(chan error, 1)}
	b.waiters = append(b.waiters, w)
	b.mu.Unlock()
	select {
	case err := <-w.result:
		return err
	case <-ctx.Done():
		b.mu.Lock()
		defer b.mu.Unlock()
		for i, other := range b.waiters {
			if other == w {
				b.waiters = append(b.waiters[:i], b.waiters[i+1:]...)
				break
			}
		}
		return context.Cause(ctx)
	}
}

func (b *Bot) wake() {
	left := b.waiters[:0]
	for _, w := range b.waiters {
		if ok, err := w.ready(); ok || err != nil {
			w.result <- err
		} else {
			left = append(left, w)
		}
	}
	clear(b.waiters[len(left):])
	b.waiters = left
}

// send queues a packet. The caller holds mu, or is alone with the connection before the play state.
func (b *Bot) send(name string, body func(*wire.Writer)) {
	b.write(b.state.String(), b.game.version.ID(b.state, name), body)
}

func (b *Bot) write(state string, id int32, body func(*wire.Writer)) {
	b.packet.Reset()
	b.packet.VarInt(id)
	if body != nil {
		body(&b.packet)
	}
	b.options.Record(state, false, b.packet.B)
	out, err := b.game.frames.Append(b.out, b.packet.B, b.threshold)
	if err != nil {
		panic(fmt.Sprintf("client: packet %d of %d bytes: %v", id, len(b.packet.B), err))
	}
	b.out = out
}

// Raw sends any packet that this version has, whether it makes sense or not, also while the bot is dead.
func (b *Bot) Raw(name string, body func(*wire.Writer)) error {
	b.mu.Lock()
	err := b.err
	if err == nil {
		b.send(name, body)
	}
	b.mu.Unlock()
	if err != nil {
		return err
	}
	return b.flush()
}

// flush writes the queued packets. The caller must not hold mu.
func (b *Bot) flush() error {
	b.sending.Lock()
	defer b.sending.Unlock()
	b.mu.Lock()
	if b.joined && !b.awake {
		b.mu.Unlock()
		return nil // the next tick sends it
	}
	frames := b.out
	b.out = b.spare[:0]
	b.mu.Unlock()
	b.spare = frames
	if len(frames) == 0 {
		return nil
	}
	if b.encrypt != nil {
		b.encrypt.XORKeyStream(frames, frames)
	}
	if err := b.conn.SetWriteDeadline(time.Now().Add(silence)); err != nil {
		return err
	}
	_, err := b.conn.Write(frames)
	return err
}

// next checks a packet and leaves the reader at its body, which stays valid until the following call.
func (b *Bot) next() (id int32, err error) {
	packet, err := b.in.Next()
	if err != nil {
		if errors.Is(err, os.ErrDeadlineExceeded) {
			err = fmt.Errorf("nothing from the server for %v", silence)
		}
		return 0, fmt.Errorf("read: %w", err)
	}
	b.options.Record(b.state.String(), true, packet)
	return b.reader.Check(b.state, packet)
}

// receive handles packets until the connection ends.
func (b *Bot) receive() {
	for {
		if err := b.receiveOne(); err != nil {
			b.fail(err)
			return
		}
	}
}

func (b *Bot) receiveOne() error {
	id, err := b.next()
	if err != nil {
		return err
	}
	b.mu.Lock()
	b.stats.Packets++
	b.stats.Bytes = b.received.n
	err = b.play(id)
	if err == nil && len(b.waiters) > 0 {
		b.wake()
	}
	queued := len(b.out) > 0
	b.mu.Unlock()
	if err != nil {
		return err
	}
	if queued {
		return b.flush()
	}
	return nil
}

// tick runs the game of the bot twenty times per second.
func (b *Bot) tick(ctx context.Context) {
	t := time.NewTicker(tickLength)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		b.mu.Lock()
		if b.state == layout.Play && b.joined {
			b.move()
			b.dig()
			b.send("client_tick_end", nil)
			b.awake = b.awake || b.positioned
			b.wake()
		}
		b.mu.Unlock()
		if err := b.flush(); err != nil {
			b.fail(fmt.Errorf("write: %w", err))
			return
		}
	}
}

func (b *Bot) id(reg, entry key.Key) registry.ID { return b.game.data.ID(reg, entry) }
