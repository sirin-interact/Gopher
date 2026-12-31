package login

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"net"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/frame"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// cable is one end of a connection that takes any amount and delivers it late.
type cable struct {
	net.Conn
	out   chan []byte
	delay func() time.Duration
	over  chan struct{} // closed when everything is delivered

	mu     sync.Mutex
	closed bool
}

func newCable(c net.Conn, delay func() time.Duration) *cable {
	x := &cable{Conn: c, out: make(chan []byte, 4096), delay: delay, over: make(chan struct{})}
	go func() {
		defer close(x.over)
		for b := range x.out {
			time.Sleep(x.delay())
			if _, err := c.Write(b); err != nil {
				break
			}
		}
		c.Close()
	}()
	return x
}

func (x *cable) Write(b []byte) (int, error) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.closed {
		return 0, net.ErrClosed
	}
	x.out <- append([]byte{}, b...)
	return len(b), nil
}

func (x *cable) Read(b []byte) (int, error) {
	n, err := x.Conn.Read(b)
	if n > 0 {
		time.Sleep(x.delay()) // the goroutine that reads may be slow, too
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.closed {
		return 0, net.ErrClosed
	}
	return n, err
}

func (x *cable) SetReadDeadline(t time.Time) error {
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.closed {
		return net.ErrClosed
	}
	return x.Conn.SetReadDeadline(t)
}

func (x *cable) SetDeadline(t time.Time) error      { return x.SetReadDeadline(t) }
func (x *cable) SetWriteDeadline(t time.Time) error { return nil }

func (x *cable) Close() error {
	x.mu.Lock()
	defer x.mu.Unlock()
	if !x.closed {
		x.closed = true
		x.Conn.SetReadDeadline(past)
		close(x.out)
	}
	return nil
}

// stroller logs in like any client, until it has read so many packets. Then it leaves or says nothing any more.
func (c *client) stroll(name string, until int, leaves bool) (joined bool, err error) {
	threshold := -1
	c.hello(name)
	for n := 0; ; n++ {
		if n == until && leaves {
			c.conn.Close()
			return false, nil
		}
		what, b, err := c.read()
		if err != nil {
			return false, err
		}
		if n >= until {
			continue
		}
		r := wire.NewReader(b)
		r.VarInt()
		switch what {
		case "login_compression", "setup_compression":
			if threshold = int(r.VarInt()); c.version.Protocol < 779 {
				c.compress(threshold)
			}
		case "login_finished":
			c.add("login_acknowledged", nil)
			if c.version.Protocol >= 779 && b[len(b)-1]&compressionOption != 0 {
				c.compress(threshold)
			}
			c.state = "configuration"
			c.send("client_information", writeSettings)
		case "select_known_packs":
			c.send(what, c.vanillaPack)
		case "keep_alive":
			id := r.I64()
			c.send(what, func(w *wire.Writer) { w.I64(id) })
		case "cookie_request":
			c.send("cookie_response", func(w *wire.Writer) { w.String("a:b"); w.Bool(false) })
		case "finish_configuration":
			c.send(what, nil)
			return true, nil
		case "disconnect", "login_disconnect":
			c.conn.Close()
			return false, fmt.Errorf("disconnected with %x", b)
		}
	}
}

// TestLoginsAtRandom: however slow the connection, the plugins and the client are, and whoever gives up in whichever moment, a login
// comes to an end that everybody hears of, and nothing keeps somebody out who does all that a client has to.
func TestLoginsAtRandom(t *testing.T) {
	const mostPackets = 14
	rounds := uint64(2000)
	if testing.Short() {
		rounds = 200
	}
	servers := map[int32]*Server{}
	for _, v := range versions {
		o := options(v)
		o.Codec, o.Packets = playCodec{}, playFinder(o.Packets)
		servers[v.Protocol] = newServer(t, o)
	}
	joined := 0
	for seed := range rounds {
		synctest.Test(t, func(t *testing.T) {
			random := rand.New(rand.NewPCG(seed, 5))
			var using sync.Mutex
			roll := func(n int) int {
				using.Lock()
				defer using.Unlock()
				return random.IntN(n)
			}
			delay := func() time.Duration { return time.Duration(roll(4)*roll(100)) * time.Millisecond }
			quits, leaves, stops, ends := mostPackets, roll(2) == 0, time.Duration(0), roll(8)
			if roll(3) == 0 {
				quits = roll(mostPackets)
			}
			if roll(4) == 0 {
				stops = 1 + time.Duration(roll(4000))*time.Millisecond
			}
			over, visits := make(chan error, 2), 0
			d := &door{
				admit: func(ctx context.Context, a port.LoginAttempt) (port.Admission, error) {
					if ends == 0 {
						<-ctx.Done()
						return port.Admission{}, ctx.Err()
					}
					time.Sleep(delay())
					return port.Admission{OK: ends != 1, Profile: a.Profile, Reason: text.Plain("no")}, nil
				},
				visit: func(g port.Guest, _ bool) port.Visit {
					visits++
					v := &talk{Guest: g, heard: make(chan in.Message, 100), over: over}
					v.prepare = func(ctx context.Context, v *talk, _ port.Player) error {
						for range roll(3) {
							v.Send(&out.AskCookie{Key: "a:b"})
							time.Sleep(time.Duration(roll(3)) * delay())
						}
						switch ends {
						case 2:
							v.Close(text.Plain("away"))
						case 3:
							<-ctx.Done()
							return ctx.Err()
						case 4:
							go func() { time.Sleep(delay()); v.Close(text.Plain("a little later")) }()
						}
						return nil
					}
					return v
				},
			}
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Minute)
			defer cancel()
			if stops > 0 {
				time.AfterFunc(stops, cancel)
			}
			a, b := net.Pipe()
			mine, others := newCable(a, delay), newCable(b, delay)
			v := versions[seed%uint64(len(versions))]
			c := &client{t: t, conn: others, version: v, names: packetNames(v.Protocol), state: "login", threshold: -1, reader: frame.NewReader(others, frame.MaxPacket)}
			c.frames, _ = frame.NewEncoder(1)
			done := make(chan outcome, 1)
			start := time.Now()
			go func() {
				s, err := servers[v.Protocol].Accept(ctx, mine, remote, d)
				if s == nil {
					mine.Close()
				}
				done <- outcome{s, err}
			}()
			hopes, failure := c.stroll("Steve", quits, leaves)
			o := <-done
			took := time.Since(start)
			what := fmt.Sprintf("seed %d, version %s, gives up after %d packets, leaves %v, server stops after %v, plugin %d: the login ends after %v with %v, the client with %v",
				seed, v.Name, quits, leaves, stops, ends, took, o.err, failure)
			if quits >= mostPackets && stops == 0 && ends > 4 && o.session == nil || hopes && o.session == nil && stops == 0 && ends != 4 {
				t.Error("somebody who does nothing wrong does not get in:", what)
			}
			if took > 11*time.Minute || ends != 3 && took > 2*time.Minute {
				t.Error("takes for ever:", what)
			}
			var lost *Lost
			var refusal *Refusal
			if named := errors.As(o.err, &lost) && lost.Player == "Steve" || errors.As(o.err, &refusal) && refusal.Player == "Steve"; (o.session == nil) != named && !(quits == 0 && leaves) && took > time.Second {
				t.Error("nobody knows who it was:", what)
			}
			for range visits {
				if err := <-over; (err == nil) != (o.session != nil) {
					t.Errorf("the plugins hear of %v: %s", err, what)
				}
			}
			if visits > 1 || len(over) > 0 {
				t.Errorf("%d visits, and %d ends too many: %s", visits, len(over), what)
			}
			if o.session != nil {
				joined++
			}
			cancel()
			for _, x := range []*cable{mine, others} {
				x.Close()
				x.Conn.Close() // nobody reads any more
				<-x.over
			}
			time.Sleep(time.Minute) // for the plugin that is late
		})
		if t.Failed() {
			t.FailNow()
		}
	}
	t.Logf("%d of %d got in", joined, rounds)
}
