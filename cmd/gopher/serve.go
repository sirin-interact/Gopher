package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/auth"
	"github.com/sirin-interact/gopher/internal/adapter/cli"
	"github.com/sirin-interact/gopher/internal/adapter/config"
	"github.com/sirin-interact/gopher/internal/adapter/console/query"
	"github.com/sirin-interact/gopher/internal/adapter/console/rcon"
	"github.com/sirin-interact/gopher/internal/adapter/helper"
	"github.com/sirin-interact/gopher/internal/adapter/migrate"
	"github.com/sirin-interact/gopher/internal/adapter/pluginhost"
	"github.com/sirin-interact/gopher/internal/adapter/provision"
	"github.com/sirin-interact/gopher/internal/adapter/rawpipe"
	"github.com/sirin-interact/gopher/internal/adapter/store"
	"github.com/sirin-interact/gopher/internal/app/game"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/server"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/clock"
	"github.com/sirin-interact/gopher/internal/platform/log"
	"github.com/sirin-interact/gopher/internal/platform/mem"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
	"github.com/sirin-interact/gopher/internal/platform/spin"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

const (
	shortSpin     = 8 // pause instructions between two looks at the clock
	flushTimeout  = 2 * time.Second
	completeLimit = 2 * time.Second
)

// site is a server that is being put together.
type site struct {
	line     cli.Line
	settings *config.Config
	current  atomic.Pointer[config.Config] // settings after the last reload
	agreed   bool                          // to the EULA
	terminal *terminal
	log      log.Logger

	server     *server.Server
	pool       *work.PhasePool
	background *work.JobPool
	helpers    int // workers of background
	arena      *offheap.Arena[world.Class, world.Ref]
	listed     *world.Directory // of the chunks in it, nil when the plugins have to ask for every block
	shares     *mem.Shares
	files      *provision.Provisioner
	pack       provision.Pack
	shelf      *datapacks
	data       *registry.Data
	early      bool             // a plugin wants to change data before anybody uses it
	helper     *helper.Helper   // nil until the data is there
	guests     *migrate.Worlds  // those of plugins
	allowed    store.Links      // in worlds
	host       *pluginhost.Host // nil without plugins
	flags      []string         // for its JVM
	packets    *rawpipe.Hub     // nil without plugins
	directory  *auth.Directory  // of the service with the accounts
	chatKeys   *auth.Keys       // nil when nobody has an account
	game       *game.Game       // belongs to the tick goroutine
	manager    *managed         // nil when nobody wants it
	running    atomic.Bool      // ticks have begun
	returns    atomic.Bool      // somebody asked for a restart
	ends       atomic.Bool      // the system wants this process to end, whatever anybody has asked for
	again      atomic.Bool      // this program starts once more in its place
	left       atomic.Bool      // the script for a restart runs already
	returning  atomic.Pointer[comeback]
	keeper     *config.Keeper
	adopt      func(c *config.Config, noted bool) error // takes over other settings, on the tick goroutine
	unsettled  atomic.Pointer[[]func() error]

	news atomic.Pointer[string] // about a newer release of Gopher
}

// openArena makes the memory for the worlds. Where the system can do that, plugins see it, too, and need not ask for every block.
func (s *site) openArena(limit int64, plugins bool) (err error) {
	if plugins {
		s.arena, err = offheap.NewShared[world.Class, world.Ref](limit, world.DirectorySize(limit), s.shares.ArenaResized)
		if err == nil {
			s.listed, err = world.NewDirectory(s.arena.Front(), s.arena)
			return err
		}
		if !errors.Is(err, errors.ErrUnsupported) {
			s.log.Warnf("The plugins cannot see the memory of the worlds and have to ask for every block, which is slower: %v", err)
		}
	}
	s.arena, err = offheap.New[world.Class, world.Ref](limit, s.shares.ArenaResized)
	return err
}

// serve runs the server until it is told to stop and returns the exit code.
func serve(line cli.Line, settings *config.Config, agreed, plugins bool, t *terminal) (code int, err error) {
	s := &site{line: line, settings: settings, agreed: agreed, terminal: t, log: t.logger,
		directory: &auth.Directory{Client: sessionClient(auth.NewMojang().Client), Elsewhere: auth.Elsewhere(line.Accounts)}}
	s.current.Store(settings)
	s.returning.Store(&comeback{settings.RestartScript, settings.RestartOnCrash})
	warnAbout(settings, s.log)
	plan, shares, err := divideMemory(line, plugins, s.log)
	if err != nil {
		return 0, err
	}
	s.shares = shares
	if err := s.openArena(plan.ArenaLimit(), plugins); err != nil {
		return 0, err
	}
	defer func() {
		if t.again && runtime.GOOS == "windows" { // where this process waits for the next one
			_ = s.arena.Close()
		}
	}()
	phase, helpers := work.Split(runtime.GOMAXPROCS(0))
	s.helpers, s.pool = helpers, work.NewPool(phase)
	defer s.pool.Close()
	s.background = work.NewBackground(helpers, func(p *work.Panic) {
		if s.server.Stopping() {
			s.log.Errorf("A job failed while the server was stopping: %v", p)
			return
		}
		s.server.Engine().Post(func() { panic(p) }) // the tick goroutine saves the world and ends the process
	})
	defer s.background.Close()
	if s.files, err = provisioner(line, agreed, s.log); err != nil {
		return 0, err
	}
	defer func() {
		if s.helper != nil {
			_ = s.helper.Close() // when no level did
		}
	}()
	packed := make(chan struct{})
	o := server.Options{
		Clock:   tick.Clock{Now: clock.Now, Pause: func() { spin.Pause(shortSpin) }, Nap: clock.Nap},
		Started: t.began,
		Pool:    s.pool, Slots: s.arena, Log: s.log, CatchUp: settings.CatchUp.Value, Quiet: settings.QuietOverload,
		Closed: settings.Kick.Shutdown, Restarted: settings.Kick.Restart,
		CrashDir: filepath.Join(".gopher", "crash"),
		Exit: func(code int) {
			s.giveUp(code)
			os.Exit(code)
		},
		Watchdog: watchdog(settings.Global),
		Prepare: []func(context.Context) error{func(ctx context.Context) (err error) {
			s.pack, err = s.files.Pack(ctx, t.version)
			close(packed)
			if err != nil {
				return err
			}
			if s.line.SafeMode {
				s.log.Warnf("The datapacks of the world are left out, because --safeMode is in the start line. Dimensions and land of theirs are missing until the next start")
			}
			s.shelf = &datapacks{pack: s.pack, dir: levelDir(s.settings), safe: s.line.SafeMode, initial: [2][]string{settings.InitialPacks, settings.InitialOff}}
			if err := s.readData(); err != nil {
				return err
			}
			s.manager = s.listenManager()
			return s.takeOver(ctx)
		}},
		Assemble: s.assemble,
	}
	if plugins {
		s.flags = plan.Flags
		if s.packets, err = rawpipe.New(max(settings.CompressionLevel, fastest)); err != nil {
			return 0, err
		}
		s.host = s.newHost(s.packets)
		o.Host = s.host
		o.Prepare = append(o.Prepare, func(ctx context.Context) error { return s.prepareHost(ctx, packed) })
	}
	defer func() { s.manager.end(code == server.ExitOK) }()
	s.server = server.New(o)
	quit := make(chan struct{})
	defer close(quit)
	go s.obey(quit)
	go s.settleAgain(quit)
	s.server.Engine().Post(func() { s.running.Store(true) })
	go readCommands(t.screen.Lines(), s.execute)
	code = s.server.Run(context.Background())
	if err := s.settle(); err != nil {
		s.log.Errorf("The last changes are lost: %v", err)
	}
	s.comeBack(code)
	t.again = s.again.Load()
	return code, nil
}

// giveUp does what is left to do for a server that does not get to its end any more.
func (s *site) giveUp(code int) {
	t := s.terminal
	t.output.Flush(flushTimeout)
	_ = t.screen.Close() // before a script gets it
	s.comeBack(code)
	t.output.Flush(flushTimeout)
}

func (s *site) readData() (err error) {
	if s.data, err = s.shelf.load(s.log); err != nil {
		return err
	}
	for _, name := range raiseLimits(s.data, s.settings.Highest) {
		s.shelf.warn(s.log, fmt.Errorf("attributes.overrides names %s, which Minecraft %s does not have", name, s.data.Version.Name))
	}
	return nil
}

// causeOf: Windows reports a closed console as SIGTERM and ends the process a few seconds later.
func causeOf(sig os.Signal, system string) server.Cause {
	if system == "windows" && sig == syscall.SIGTERM {
		return server.ConsoleClosed
	}
	return server.Signal
}

func (s *site) obey(quit <-chan struct{}) {
	for {
		select {
		case sig := <-s.terminal.signals:
			s.ends.Store(true)
			s.server.Stop(causeOf(sig, runtime.GOOS))
		case <-quit:
			return
		}
	}
}

func readCommands(lines <-chan string, execute func(line string)) {
	for line := range lines {
		if line = strings.TrimSpace(line); line != "" {
			execute(line)
		}
	}
}

// execute runs a typed line as soon as the server is ready. Only stop works before that.
func (s *site) execute(line string) {
	if strings.TrimPrefix(line, "/") == "stop" && !s.running.Load() {
		s.server.Stop(server.Command)
		return
	}
	s.server.Engine().Post(func() {
		if s.game != nil { // it is when the start failed
			s.game.Execute(line)
		}
	})
}

// remote is the console for programs on the network.
type remote struct {
	rcon.Server
	listener net.Listener
}

func (s *site) listenRemote(execute func(context.Context, string) string) *remote {
	o := s.settings.RCON
	if !o.Enabled {
		return nil
	}
	if o.Password == "" {
		s.log.Warnf("enable-rcon is true but rcon.password is empty, so RCON stays off")
		return nil
	}
	l, err := net.Listen("tcp", net.JoinHostPort(o.Host, strconv.Itoa(int(o.Port))))
	if err != nil {
		s.log.Warnf("RCON stays off: %v", err)
		return nil
	}
	s.log.Infof("RCON listens on %s", l.Addr())
	return &remote{Server: rcon.Server{Password: o.Password, Execute: execute, Warnf: s.log.Warnf}, listener: l}
}

// serve runs until ctx ends. Trouble with RCON does not end the server.
func (r *remote) serve(ctx context.Context, logger log.Logger) {
	if err := r.Serve(ctx, r.listener); err != nil && !errors.Is(err, context.Canceled) {
		logger.Errorf("RCON ended: %v", err)
	}
}

// listenQuery opens the port for monitoring programs, or returns nil.
func (s *site) listenQuery() *net.UDPConn {
	o := s.settings.Query
	if !o.Enabled {
		return nil
	}
	c, err := net.ListenPacket("udp", net.JoinHostPort(o.Host, strconv.Itoa(int(o.Port))))
	if err != nil {
		s.log.Warnf("The query port stays closed: %v", err)
		return nil
	}
	s.log.Infof("Monitoring programs can ask %s", c.LocalAddr())
	return c.(*net.UDPConn)
}

func (s *site) answerQueries(ctx context.Context, c *net.UDPConn, g *game.Game, door uint16) {
	about := port.Census{
		Version: s.data.Version.Name, Map: s.settings.LevelName, Host: cmp.Or(s.settings.Host, "0.0.0.0"), Port: door,
		Software: brand + " on " + s.data.Version.Name,
	}
	server := query.Server{Answer: func(ctx context.Context, from netip.AddrPort, full bool) (port.Census, bool) {
		return g.Census(ctx, from.String(), full, s.settings.QueryPlugins, about), true
	}}
	if err := server.Serve(ctx, c); err != nil {
		s.log.Errorf("Monitoring programs get no more answers: %v", err)
	}
}

func warnAbout(c *config.Config, logger log.Logger) {
	if c.ProxyProtocol {
		logger.Warnf("proxy-protocol is true, so everybody who reaches %s without the proxy can pretend to have any address and get around IP bans. "+
			"Only the proxy may be able to connect to it", c.Address())
	}
	if !c.OnlineMode && !c.Velocity.Enabled && !c.BungeeCord.Enabled {
		logger.Warnf("online-mode is false, so nobody checks who the players are. Anybody can join under any name, also that of an operator")
	}
	if c.BungeeCord.Enabled && !c.Velocity.Enabled {
		logger.Warnf("BungeeCord forwarding can be forged by everybody who reaches %s. Only the proxy may be able to connect to it", c.Address())
	}
}
