// Package network owns the sockets: it accepts connections, reads packets and sends what each tick queued.
package network

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/frame"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/login"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/platform/clock"
	"github.com/sirin-interact/gopher/internal/platform/log"
)

const (
	beatInterval   = 15 * time.Second
	stallLimit     = 30 * time.Second
	closeLimit     = 5 * time.Second
	lingerTime     = time.Second
	loginLimit     = 10 * time.Minute // a player may take a while to accept a resource pack
	maxBacklog     = 2 << 20          // for everybody, even when many are slow
	maxBuffered    = 32 << 20         // for one connection
	maxOverdue     = 256 << 20        // for all that wait for more than maxBacklog together
	maxLogins      = 4096             // connections that are not in the play state yet
	loginsPerAddr  = 64               // enough for an internet cafe
	warnInterval   = time.Minute
	minAcceptPause = 5 * time.Millisecond
	maxAcceptPause = time.Second
	fastest        = 1

	hidden = "IP hidden"
)

type Options struct {
	Login   *login.Server
	Codec   port.Codec
	Workers int // Flush gets a worker index below this
	Writers int // goroutines that send what Flush has collected, 0 to send it within Flush
	Level   int // of compression, the same as the Framer has; 0 for the fastest

	Throttle       time.Duration // between two logins from one address, 0 for off; Login.Proxy turns it off as well
	LoginsPerAddr  int           // connections that are not in the game yet, 0 for 64, negative for no limit; Login.Proxy turns it off as well
	PacketRate     float64       // per second, averaged over PacketInterval; 0 for no limit
	PacketInterval time.Duration
	DropPackets    bool           // over the limit, instead of ending the connection
	Rules          map[int32]Rule // for packets of the play state, by their number
	ProxyProtocol  bool           // every connection starts with a PROXY header
	HideAddrs      bool           // in the log

	// These replace the usual messages when they are set.
	Throttled, TooManyPackets text.Text

	PacketIndex *frame.PacketIndex // optional, shared by all PLAY encoders

	// Tunnel may put something between a new connection and the server. It returns nil to leave the connection alone.
	Tunnel func(context.Context, Socket, netip.AddrPort) (Tunnel, error)

	Log log.Logger
}

// Rule limits one kind of packet.
type Rule struct {
	Rate     float64 // per second, averaged over Interval
	Interval time.Duration
	Drop     bool // over the limit, instead of ending the connection
}

// Tunnel is a connection whose packets others look at on the way. It encrypts and compresses by itself.
type Tunnel interface {
	socket
	login.Cover
	// Queue takes whole frames and never waits.
	Queue(frames []byte) error
	Pending() int
	// Eager reports whether frames should be queued at once and not only at the end of a tick.
	Eager() bool
	// Playing comes after the login. Frames that somebody else wants to send go to inject. pour writes everything that is queued
	// and calls then before anything else.
	Playing(player [16]byte, inject func(frame []byte), pour func(then func()))
	// Retire takes the connection away from the others once they have seen everything so far. It waits for that, but not for long.
	Retire()
	port.Steady
	port.Detour
}

// socket is what a connection needs of a Socket.
type socket interface {
	net.Conn
	CloseWrite() error
}

// Socket is a net.TCPConn or a net.UnixConn.
type Socket interface {
	socket
	SyscallConn() (syscall.RawConn, error)
}

// Network is the port.Network for TCP and for unix sockets.
type Network struct {
	Options
	listener    net.Listener
	frames      *frame.Encoder
	reconfigure []byte // the frame that sends a client back to the configuration state
	senders     []sender
	mail        mail
	throttle    throttle
	quota       quota
	logins      places

	lastID  atomic.Uint32
	open    atomic.Int64
	warned  atomic.Int64 // when the next warning about refused connections may come
	running sync.WaitGroup

	beatInterval, stallLimit, closeLimit, lingerTime, loginLimit time.Duration
	maxBacklog, maxOverdue                                       int
	overdue                                                      atomic.Int64 // bytes in the backlogs above maxBacklog
	mostOpen                                                     int64
	mostLogins                                                   int
}

var _ port.Network = (*Network)(nil)

func New(o Options) (*Network, error) {
	if o.Login == nil || o.Codec == nil || o.Workers < 1 {
		return nil, errors.New("network: Login, Codec and Workers are required")
	}
	if o.Throttled.Value == nil {
		o.Throttled = text.Plain("Connection throttled! Please wait before reconnecting.")
	}
	if o.TooManyPackets.Value == nil {
		o.TooManyPackets = command.Translate("disconnect.exceeded_packet_rate")
	}
	if o.LoginsPerAddr == 0 {
		o.LoginsPerAddr = loginsPerAddr
	}
	if o.Login.Proxy != nil {
		o.Throttle, o.LoginsPerAddr = 0, -1
	}
	if o.Level == 0 {
		o.Level = fastest
	}
	n := &Network{
		Options: o, throttle: throttle{wait: o.Throttle}, quota: quota{most: o.LoginsPerAddr}, maxBacklog: maxBacklog, maxOverdue: maxOverdue,
		beatInterval: beatInterval, stallLimit: stallLimit, closeLimit: closeLimit, lingerTime: lingerTime, loginLimit: loginLimit,
		mostOpen: maxConnections(), mostLogins: maxLogins,
	}
	if o.Writers == 0 {
		n.senders = make([]sender, o.Workers)
	} else {
		n.mail.deliver = n.mail.work
	}
	var err error
	if n.frames, err = frame.NewEncoder(o.Level); err != nil {
		return nil, fmt.Errorf("network: %w", err)
	}
	n.frames.TrackPackets(o.PacketIndex)
	if n.reconfigure, err = n.encode(&out.Reconfigure{}); err != nil {
		return nil, err
	}
	return n, nil
}

// Listen opens the port, or the socket file when addr begins with "unix:". Clients that connect before Serve runs have to wait.
func (n *Network) Listen(addr string) error {
	kind := "tcp"
	if path, ok := strings.CutPrefix(addr, "unix:"); ok {
		kind, addr = "unix", path
		removeStale(path)
	}
	l, err := net.Listen(kind, addr)
	if err != nil {
		return fmt.Errorf("network: %w", err)
	}
	n.listener = l
	return nil
}

// removeStale removes the socket file of a server that was killed.
func removeStale(path string) {
	if about, err := os.Lstat(path); err != nil || about.Mode().Type() != os.ModeSocket && runtime.GOOS != "windows" {
		return
	}
	conn, err := net.DialTimeout("unix", path, time.Second)
	if err == nil {
		conn.Close()
	} else if errors.Is(err, refused) {
		_ = os.Remove(path)
	}
}

// Addr is the address of the open port.
func (n *Network) Addr() net.Addr { return n.listener.Addr() }

// Visits counts the connections since the start.
func (n *Network) Visits() uint64 { return uint64(n.lastID.Load()) }

// Serve accepts connections until ctx ends, then disconnects everybody and returns when the last one is gone.
func (n *Network) Serve(ctx context.Context, door port.Door) error {
	if n.listener == nil {
		return errors.New("network: Serve needs Listen first")
	}
	defer n.running.Wait()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer context.AfterFunc(ctx, func() { n.listener.Close() })()
	pause := time.Duration(0)
	for {
		conn, err := n.acceptNext()
		if ctx.Err() != nil {
			if err == nil {
				conn.Close()
			}
			return nil
		}
		if errors.Is(err, net.ErrClosed) {
			return fmt.Errorf("network: %w", err)
		}
		if err != nil {
			pause = min(max(2*pause, minAcceptPause), maxAcceptPause)
			n.Log.Warnf("Cannot accept a connection, trying again in %v: %v", pause, err)
			time.Sleep(pause)
			continue
		}
		pause = 0
		if n.open.Load() >= n.mostOpen {
			conn.Close()
			n.warnSeldom("%d connections are open, so new ones are refused. The system allows this server too few open files for more", n.mostOpen)
			continue
		}
		attempt, leave := context.WithCancelCause(ctx)
		who := n.logins.take(n.mostLogins, leave)
		if who == nil {
			leave(nil)
			conn.Close()
			n.warnSeldom("%d connections are logging in, so new ones are refused", n.mostLogins)
			continue
		}
		n.open.Add(1)
		n.running.Go(func() {
			defer n.open.Add(-1)
			n.serve(ctx, attempt, conn, door, who)
		})
	}
}

func (n *Network) acceptNext() (Socket, error) {
	conn, err := n.listener.Accept()
	if err != nil {
		return nil, err
	}
	return patient(conn.(Socket)), nil
}

// serve is the goroutine of one connection. Nobody else closes the socket. attempt ends before ctx when somebody else needs the place.
func (n *Network) serve(ctx, attempt context.Context, tcp Socket, door port.Door, who *place) {
	var session *login.Session
	var tunnel Tunnel
	defer func() {
		if tunnel != nil {
			tunnel.Close()
		} else {
			tcp.Close()
		}
	}()
	err := n.protected(func() (err error) {
		remote, balancer, err := n.origin(attempt, tcp)
		if errors.Is(err, errProxyHeader) {
			n.warnSeldom("Nobody can join without a proxy, because proxies.proxy-protocol in paper-global.yml is on: %v", err)
		}
		if err == nil {
			err = n.enter(remote.Addr())
		}
		if err != nil {
			return err
		}
		defer n.quota.leave(remote.Addr())
		ctx = port.WithBalancer(ctx, balancer)
		attempt := port.WithBalancer(attempt, balancer)
		if n.Tunnel != nil {
			var broken error
			if tunnel, broken = n.Tunnel(attempt, tcp, remote); broken != nil && attempt.Err() == nil {
				n.warnSeldom("Nobody can join at the moment, because the plugins that look at packets do not answer: %v", broken)
				_, err = n.accept(attempt, tcp, nil, remote, door, who.Known, func() error { return because("multiplayer.disconnect.slow_login", broken) })
				return err
			}
		}
		session, err = n.logIn(attempt, tcp, tunnel, remote, door, who.Known)
		return err
	})
	who.free()
	if err != nil || session == nil {
		return
	}
	l, err := n.newLink(ctx, tcp, tunnel, session)
	if err != nil {
		n.Log.Errorf("Cannot serve %s: %v", session.Player.Profile.Name, err)
		return
	}
	defer l.finish()
	if n.protected(func() error { l.play(session, door); return nil }) == nil {
		l.linger()
	}
}

// enter refuses an address with too many logins.
func (n *Network) enter(addr netip.Addr) error {
	if n.quota.enter(addr) {
		return nil
	}
	who := addr.String()
	if n.HideAddrs {
		who = hidden
	}
	n.warnSeldom("%d connections from one address are logging in, so new ones are refused: %s", n.LoginsPerAddr, who)
	return errCrowded
}

func (n *Network) logIn(ctx context.Context, conn Socket, tunnel Tunnel, remote netip.AddrPort, door port.Door, known func()) (*login.Session, error) {
	return n.accept(ctx, conn, tunnel, remote, door, known, func() error {
		if n.throttle.allow(remote.Addr(), clock.Now()) {
			return nil
		}
		return &ending{n.Throttled, errThrottled}
	})
}

// accept answers a status request, or takes a player to the play state unless admit refuses that.
func (n *Network) accept(ctx context.Context, conn Socket, tunnel Tunnel, remote netip.AddrPort, door port.Door, known func(), admit func() error) (*login.Session, error) {
	g := &gate{socket: conn, tunnel: tunnel, admit: admit, known: known}
	if tunnel != nil {
		g.socket = tunnel
	}
	ctx, cancel := context.WithTimeout(ctx, n.loginLimit)
	defer cancel()
	session, err := n.Login.Accept(ctx, g, remote, door)
	n.explain(remote, conn, err)
	return session, err
}

// explain says in the log why somebody who has told a name does not get into the game.
func (n *Network) explain(remote netip.AddrPort, conn net.Conn, err error) {
	refusal, lost, line := (*login.Refusal)(nil), (*login.Lost)(nil), ""
	switch {
	case errors.As(err, &refusal) && refusal.Player != "":
		line = fmt.Sprintf("Disconnecting %s (/%s): %v", refusal.Player, remote, err)
	case errors.As(err, &lost):
		line = fmt.Sprintf("%s (/%s) lost connection: %s", lost.Player, remote, plainly(lost.Err))
	default:
		return
	}
	if n.HideAddrs {
		line = strings.NewReplacer("/"+remote.String(), hidden, remote.String(), hidden, conn.RemoteAddr().String(), hidden).Replace(line)
	}
	n.Log.Log(log.Info, line)
}

// plainly has the words of the game for the usual ends of a connection.
func plainly(err error) string {
	switch {
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF), errors.Is(err, reset), errors.Is(err, cutOff):
		return "Disconnected"
	case errors.Is(err, context.Canceled):
		return "Server closed"
	case errors.Is(err, context.DeadlineExceeded):
		return "Took too long to log in"
	}
	return err.Error()
}

// warnSeldom keeps a flood of connections from filling the log.
func (n *Network) warnSeldom(format string, args ...any) {
	now, next := clock.Now(), n.warned.Load()
	if int64(now) >= next && n.warned.CompareAndSwap(next, int64(now+warnInterval)) {
		n.Log.Warnf(format, args...)
	}
}

// protected turns a panic into an error, so that a bug costs one connection and not the server.
func (n *Network) protected(f func() error) (err error) {
	defer func() {
		if v := recover(); v != nil {
			n.Log.Errorf("A connection failed: %v\n%s", v, debug.Stack())
			err = &ending{command.Translate("multiplayer.disconnect.generic"), fmt.Errorf("panic: %v", v)}
		}
	}()
	return f()
}

func (n *Network) encode(m out.Message) ([]byte, error) {
	packet, err := n.Codec.Append(nil, m)
	if err != nil {
		return nil, fmt.Errorf("network: encode %T: %w", m, err)
	}
	framed, err := n.frames.Append(nil, packet, n.Login.Threshold)
	if err != nil {
		return nil, fmt.Errorf("network: encode %T: %w", m, err)
	}
	return framed, nil
}

var (
	errThrottled = errors.New("too many logins from this address")
	errCrowded   = errors.New("network: too many connections from this address are logging in")
	errNoRoom    = errors.New("network: too many connections are logging in")
	errRate      = errors.New("too many packets")
	errSilent    = errors.New("no valid answer to a keep-alive")
	errSlow      = errors.New("client reads too slowly")
	errFlood     = errors.New("too much data queued")
	errKicked    = errors.New("disconnected by the server")
	errShutdown  = errors.New("server is stopping")
	errUnasked   = errors.New("client left the play state on its own")
	errBroken    = errors.New("no client sends this")
	errTooEarly  = errors.New("client confirmed a packet before it was sent")
)

// ending is why the server ended a connection, with the message for the player.
type ending struct {
	message text.Text
	err     error
}

func (e *ending) Error() string     { return "network: " + e.err.Error() }
func (e *ending) Unwrap() error     { return e.err }
func (e *ending) Reason() text.Text { return e.message }

type reasoned interface{ Reason() text.Text }

// because gives err a message for the player, unless it already has one.
func because(key string, err error) error {
	if known := reasoned(nil); errors.As(err, &known) {
		return err
	}
	return &ending{command.Translate(key), err}
}
