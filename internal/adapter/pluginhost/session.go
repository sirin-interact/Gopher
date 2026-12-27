package pluginhost

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/gen"
	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/msg"
	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/ring"
	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/plugapi"
	"github.com/sirin-interact/gopher/internal/platform/clock"
	"github.com/sirin-interact/gopher/internal/platform/proc"
	"github.com/sirin-interact/gopher/internal/platform/shm"
)

// doorPatience is how long the other side may leave hundreds of doorbell bytes unread.
const doorPatience = 3 * time.Second

var (
	// ErrLost is wrapped by every error that means the plugin host is gone.
	ErrLost = errors.New("plugin host lost")

	errStopped = fmt.Errorf("%w: stopped", ErrLost)
	errKilled  = fmt.Errorf("%w: killed on request", ErrLost)
	bell       = []byte{1}
)

func violation(format string, args ...any) error {
	return fmt.Errorf("%w: protocol violation: %w", ErrLost, fmt.Errorf(format, args...))
}

// hungUp explains a failed doorbell without the address of the socket.
func hungUp(err error) error {
	var op *net.OpError
	if errors.As(err, &op) {
		err = op.Err
	}
	return fmt.Errorf("%w: connection closed: %w", ErrLost, err)
}

// session is one run of the plugin host, from the handshake to its end.
type session struct {
	region *ring.Region
	mem    *shm.Region
	child  *proc.Process // nil in tests that play the host themselves
	doors  [ring.Channels]net.Conn
	table  *msg.Table
	loop   Loop
	core   plugapi.Core
	log    *slog.Logger
	limit  logLimit

	main  *mainline
	async *async

	// turn is 0 while the server thread of the host is idle, otherwise the number of the outermost call, shifted left by one.
	// The lowest bit is set while the host works and clear while an op runs in the core.
	turn     atomic.Uint64
	turnSeen atomic.Pointer[turnStart]

	plugins  atomic.Pointer[[]string]
	enabled  atomic.Bool // start-up is over, so handlers may no longer take as long as they like
	failure  atomic.Pointer[error]
	stopping atomic.Bool
	ended    chan struct{}
	tasks    sync.WaitGroup
}

type turnStart struct {
	turn uint64
	at   time.Duration
}

func newSession(region *ring.Region, doors [ring.Channels]net.Conn, table *msg.Table, o Options) *session {
	s := &session{region: region, doors: doors, table: table, loop: o.Loop, core: o.Core, log: o.Log, ended: make(chan struct{})}
	s.main = newMainline(s)
	s.async = newAsync(s, o.Async)
	return s
}

func (s *session) run(o Options) {
	s.tasks.Go(s.listen)
	s.tasks.Go(s.async.pump)
	s.tasks.Go(func() { s.watch(o.HangWarn, o.HangRepeat, o.HangKill) })
	s.tasks.Go(func() {
		<-s.ended
		if err := s.err(); err != errStopped {
			s.report(err)
		}
	})
	if s.child != nil {
		s.tasks.Go(func() {
			<-s.child.Done()
			s.lose(fmt.Errorf("%w: %s", ErrLost, s.child.Exit()))
		})
	}
}

// listen turns the doorbell of the main channel into a signal the tick goroutine can wait for together with others.
func (s *session) listen() {
	var buf [64]byte
	for {
		if _, err := s.doors[ring.MainChannel].Read(buf[:]); err != nil {
			s.lose(hungUp(err))
			return
		}
		s.main.signal()
	}
}

func (s *session) ring(channel int) {
	door := s.doors[channel]
	door.SetWriteDeadline(time.Now().Add(doorPatience))
	if _, err := door.Write(bell); err != nil {
		s.lose(hungUp(err))
	}
}

func (s *session) err() error {
	if e := s.failure.Load(); e != nil {
		return *e
	}
	return nil
}

// lose ends the session once and returns the first reason. Any goroutine may call it.
func (s *session) lose(err error) error {
	if s.stopping.Load() {
		err = errStopped
	}
	if !s.failure.CompareAndSwap(nil, &err) {
		return s.err()
	}
	close(s.ended)
	s.async.abort(err)
	s.main.signal()
	return err
}

// report kills what is left of the host and logs the loss together with the reason the system gives.
func (s *session) report(err error) {
	during, exit := s.where(), "unknown"
	if s.child != nil {
		select {
		case <-s.child.Done():
		case <-time.After(200 * time.Millisecond):
		}
		if killErr := s.child.Kill(); killErr != nil {
			err = errors.Join(err, killErr)
		} else {
			exit = s.child.Exit().String()
		}
	}
	s.log.Error("plugin host lost", "error", err, "exit", exit, "during", during)
}

// close ends the host and waits until no goroutine of the session is left. Tick goroutine only.
func (s *session) close() {
	s.stopping.Store(true)
	s.lose(errStopped)
	if s.child != nil {
		if err := s.child.Kill(); err != nil {
			s.log.Error("plugin host does not end", "error", err)
		}
	}
	for _, d := range s.doors {
		d.Close()
	}
	s.tasks.Wait()
}

func (s *session) where() string {
	st := s.region.Status()
	name := ""
	if st.Event >= ring.CallFlag {
		name = gen.CallName(uint16(st.Event))
	} else if e := gen.FindEvent(event.Kind(st.Event)); e != nil {
		name = e.Name
	}
	plugins := s.plugins.Load()
	if plugins == nil || st.Plugin == 0 || int64(st.Plugin) > int64(len(*plugins)) {
		return name
	}
	if name == "" {
		return (*plugins)[st.Plugin-1]
	}
	return (*plugins)[st.Plugin-1] + " in " + name
}

// refusal turns the error of an op into what the plugin gets to see. Unexpected errors are logged.
func (s *session) refusal(op *gen.Op, err error) (plugapi.Err, string) {
	if code, ok := err.(plugapi.Err); ok {
		return code, ""
	}
	var code plugapi.Err
	switch {
	case errors.As(err, &code):
	case errors.Is(err, msg.ErrInvalid):
		code = plugapi.ErrArgument
	default:
		code = plugapi.ErrInternal
		s.logOp(op, err)
	}
	return code, err.Error()
}

// dropped reports the failure of an op that has no answer. A target that is gone is normal.
func (s *session) dropped(op *gen.Op, err error) {
	if err != nil && !errors.Is(err, plugapi.ErrGone) {
		s.logOp(op, err)
	}
}

func (s *session) logOp(op *gen.Op, err error) {
	if n, ok := s.limit.allow(op.Name, clock.Now()); ok {
		s.log.Warn("plugin call failed", "op", op.Name, "error", err, "unreported", n)
	}
}

func (s *session) logCall(name string, err error) {
	if n, ok := s.limit.allow(name, clock.Now()); ok {
		s.log.Error("a call to the plugins failed", "call", name, "error", err, "unreported", n)
	}
}

func writeRefusal(res *msg.Writer, code plugapi.Err, text string) {
	res.Reset()
	res.U8(uint8(code))
	res.Str(text)
}

// HostError is what the plugin host answers when a call failed there.
type HostError struct {
	Code    plugapi.Err
	Message string
}

func (e *HostError) Error() string {
	return fmt.Sprintf("plugin host: %s: %s", e.Code, e.Message)
}

func readRefusal(args *msg.Reader) error {
	e := &HostError{Code: plugapi.Err(args.U8()), Message: args.Str()}
	if err := args.End(); err != nil {
		return err
	}
	return e
}

// logLimit lets one line per name and second through.
type logLimit struct {
	mu   sync.Mutex
	last map[string]*logged
}

type logged struct {
	at      time.Duration
	skipped int
}

func (l *logLimit) allow(name string, t time.Duration) (skipped int, ok bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.last == nil {
		l.last = map[string]*logged{}
	}
	e := l.last[name]
	if e == nil {
		l.last[name] = &logged{at: t}
		return 0, true
	}
	if t-e.at < time.Second {
		e.skipped++
		return 0, false
	}
	skipped = e.skipped
	*e = logged{at: t}
	return skipped, true
}
