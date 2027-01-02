// Package server drives the life of the process: start, crash handling, loss of the plugin host and shutdown.
package server

import (
	"context"
	"runtime/debug"
	"sync/atomic"
	"time"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

// Exit codes. Panels restart the server after anything but 0.
const (
	ExitOK      = 0
	ExitFailed  = 1  // could not start, or could not save everything
	ExitCrashed = 70 // after an emergency save
)

// Host is a plugin host with its process. Methods without a note belong to the tick goroutine, except Wants, FireAsync and Health,
// which any goroutine may call. When the process is gone, Fire cancels the event or denies the login at once.
type Host interface {
	port.Plugins
	// Alive is one atomic load. Any goroutine.
	Alive() bool
	// Dump makes the host log its threads. Any goroutine.
	Dump()
	// Kill ends the process at once, so that a waiting call returns. It may come more than once. Any goroutine.
	Kill()
	// Close asks the process to end and kills it when ctx is over.
	Close(ctx context.Context) error
}

// Worlds is the chunk service as the life cycle sees it. Tick goroutine only.
type Worlds interface {
	// Open adds the levels to the engine, loads the spawn chunks and announces every world to the plugins.
	Open(context.Context, *port.LevelInfo) error
	// Announce tells a new plugin host about the open worlds.
	Announce()
	// Save writes in the background what is not on disk yet, then calls done once from any goroutine.
	// Light may still be missing, because no tick runs after the plugins were disabled.
	Save(done func(error))
	// Close syncs and closes the region files. It also cleans up after an Open that failed.
	Close() error
}

// Players is the session service as the life cycle sees it. Tick goroutine only.
type Players interface {
	// Accept opens or closes the server for logins. Closing also refuses those who were admitted but have not joined yet.
	Accept(bool)
	Online() int
	// Save works like Worlds.Save.
	Save(done func(error))
	Disconnect(reason text.Text)
}

// Game holds the parts that can only be built when the version data is there.
type Game struct {
	Boot    port.Boot
	Levels  port.LevelStore
	Worlds  Worlds
	Players Players
	Listen  func(context.Context) error // binds the port
	Serve   func(context.Context) error // accepts connections until its context ends
	Lost    func()                      // the plugins ended without a word, and nothing is saved yet; may be nil
	Waits   func() string               // what the end waits for besides the disk, empty when there is nothing; may be nil
	NoLand  func()                      // nobody asks for new land any more, so what makes it can end in the background; may be nil
}

type Options struct {
	Clock    tick.Clock
	Started  time.Duration // clock reading at the start of the process
	Pool     work.Pool
	Slots    world.Slots
	Host     Host // nil without plugins
	Log      tick.Logger
	CrashDir string
	Exit     func(code int) // used when the tick goroutine is stuck and Run cannot return
	Watchdog Watchdog
	CatchUp  int  // see tick.Options
	Quiet    bool // see tick.Options
	// StopWhenHostLost ends the process instead of restarting a lost plugin host.
	StopWhenHostLost bool
	// Closed and Restarted are what players read when the server ends or is about to come back. Empty ones stand for the
	// message of the game.
	Closed, Restarted text.Text
	// Prepare runs in parallel, off the tick goroutine: version data, the plugin host process.
	Prepare []func(context.Context) error
	// Assemble runs after Prepare on the tick goroutine and registers the systems of the game.
	Assemble func(context.Context, *Server) (*Game, error)
}

type limits struct {
	disable, disableOnCrash, disableOnClose time.Duration
	closeHost, saveOnCrash, hangUp          time.Duration
	restart, lossWindow, crash              time.Duration
	saveWord, pluginWord                    time.Duration // between two messages that saving goes on, or that plugins are not done
}

var defaultLimits = limits{
	disable:        75 * time.Second, // some plugins give their own background work a minute
	disableOnCrash: 5 * time.Second,
	disableOnClose: 3 * time.Second, // Windows ends the process 5 s after its console was closed
	closeHost:      3 * time.Second,
	saveOnCrash:    time.Minute,
	hangUp:         2 * time.Second,
	restart:        5 * time.Minute,
	lossWindow:     10 * time.Minute,
	crash:          3 * time.Minute,
	saveWord:       5 * time.Second,
	pluginWord:     10 * time.Second,
}

type Server struct {
	opt    Options
	limits limits
	log    tick.Logger
	engine *tick.Engine
	host   Host
	guard  *guard

	game       *Game
	level      *port.LevelInfo
	loaded     bool // the plugins, so that they need to be disabled
	worldsOpen bool
	stopServe  func()
	losses     []time.Duration

	starting  context.Context // ends when the server is told to stop
	stopStart context.CancelFunc
	patience  context.Context // ends when plugins get no more time to shut down
	abandon   context.CancelFunc
	stopping  atomic.Bool
	returns   atomic.Bool // after a restart
	signals   atomic.Int32
	watching  atomic.Bool
	code      atomic.Int32
}

func New(o Options) *Server {
	s := &Server{opt: o, limits: defaultLimits, log: o.Log, host: o.Host}
	if s.host == nil {
		s.host = noHost{}
	}
	s.guard = &guard{Plugins: s.host, host: s.host, now: o.Clock.Now, lost: s.hostLost}
	s.engine = tick.New(tick.Options{
		Clock:   o.Clock,
		Pool:    o.Pool,
		Plugins: s.guard,
		Slots:   o.Slots,
		Online:  s.online,
		Log:     o.Log,
		CatchUp: o.CatchUp,
		Quiet:   o.Quiet,
	})
	s.guard.engine = s.engine
	s.starting, s.stopStart = context.WithCancel(context.Background())
	s.patience, s.abandon = context.WithCancel(context.Background())
	return s
}

func (s *Server) Engine() *tick.Engine { return s.engine }

// Plugins is the bus the game must use.
func (s *Server) Plugins() port.Plugins { return s.guard }

func (s *Server) Stopping() bool { return s.stopping.Load() }

func (s *Server) online() int {
	if s.game == nil {
		return 0
	}
	return s.game.Players.Online()
}

// Cause is why the server stops.
type Cause uint8

const (
	Command       Cause = iota // the stop command or a plugin
	Signal                     // Ctrl+C or SIGTERM; the second one no longer waits for plugins
	ConsoleClosed              // the window was closed, so time is short
	networkFailed
	Restart // somebody starts it again
)

var causes = [...]string{"stop command", "signal", "console closed", "network failed", "restart command"}

func (c Cause) String() string { return causes[c] }

// Stop may be called from any goroutine and more than once.
func (s *Server) Stop(c Cause) {
	first := s.stopping.CompareAndSwap(false, true)
	switch c {
	case Restart:
		if first {
			s.returns.Store(true)
		}
	case Signal:
		if s.signals.Add(1) > 1 {
			s.abandon()
		} else if !first {
			s.log.Infof("Already stopping. Send the signal again to stop without waiting for plugins")
		}
	case ConsoleClosed:
		time.AfterFunc(s.limits.disableOnClose, s.abandon)
	}
	if first {
		s.log.Infof("Stopping the server (%s)", c)
		s.stopStart()
		s.engine.Stop(c.String())
	}
}

// Run is the whole life of the server and returns the exit code. The end of ctx counts as a signal.
func (s *Server) Run(ctx context.Context) (code int) {
	work.Roomy(func() { code = s.run(ctx) })
	return code
}

func (s *Server) run(ctx context.Context) (code int) {
	s.engine.Bind()
	defer context.AfterFunc(ctx, func() { s.Stop(Signal) })()
	defer context.AfterFunc(s.patience, s.host.Kill)()
	defer func() {
		if v := recover(); v != nil {
			code = s.crash(v, debug.Stack())
		}
	}()
	if err := s.start(s.starting); err != nil && !s.Stopping() {
		s.log.Errorf("The server could not start: %v", err)
		s.stopFailed(ExitFailed)
	}
	stopWatchdog := s.startWatchdog()
	s.engine.Run(context.Background())
	stopWatchdog()
	s.shutdown()
	return int(s.code.Load())
}

// fail sets the exit code; the first failure counts.
func (s *Server) fail(code int32) { s.code.CompareAndSwap(ExitOK, code) }

func (s *Server) stopFailed(code int32) {
	s.fail(code)
	s.stopping.Store(true)
	s.engine.Stop("failure")
}
