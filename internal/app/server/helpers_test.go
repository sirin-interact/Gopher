package server

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/port/fake"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/clock"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

// journal records what happened, in order.
type journal struct {
	mu      sync.Mutex
	entries []string
}

func (j *journal) add(s string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.entries = append(j.entries, s)
}

func (j *journal) list() []string {
	j.mu.Lock()
	defer j.mu.Unlock()
	return slices.Clone(j.entries)
}

func (j *journal) count(s string) (n int) {
	for _, e := range j.list() {
		if e == s {
			n++
		}
	}
	return n
}

func (j *journal) clear() {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.entries = nil
}

type noSlots struct{ world.Slots }

func (noSlots) Reclaim() {}

// testHost is a scriptable plugin host. Closing dead makes it a lost one.
type testHost struct {
	fake.Plugins
	*journal

	mu     sync.Mutex
	dead   chan struct{}
	health atomic.Pointer[port.HostHealth]

	loadErr   error
	onEnable  func(ctx context.Context, postWorld bool) error
	onDisable func(ctx context.Context) error
	onBeat    func()
}

func (h *testHost) gone() chan struct{} {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.dead
}

func (h *testHost) Alive() bool {
	select {
	case <-h.gone():
		return false
	default:
		return true
	}
}

func (h *testHost) Kill() {
	h.mu.Lock()
	defer h.mu.Unlock()
	select {
	case <-h.dead:
	default:
		close(h.dead)
		h.add("host killed")
	}
}

func (h *testHost) Dump() { h.add("host dump") }

func (h *testHost) Fire(e event.Event) {
	if h.Alive() {
		h.Plugins.Fire(e)
	}
	if !h.Alive() {
		switch e := e.(type) {
		case *blockBreak:
			e.Cancelled = true
		case *login:
			e.denied = true
		}
	}
}

func (h *testHost) Load(context.Context, port.Boot) error {
	h.add("load")
	if h.loadErr != nil {
		return h.loadErr
	}
	h.mu.Lock()
	h.dead = make(chan struct{})
	h.mu.Unlock()
	return nil
}

func (h *testHost) Enable(ctx context.Context, postWorld bool) error {
	h.add(map[bool]string{false: "enable start-up", true: "enable"}[postWorld])
	if h.onEnable != nil {
		return h.onEnable(ctx, postWorld)
	}
	return nil
}

func (h *testHost) Disable(ctx context.Context) error {
	h.add("disable")
	if h.onDisable != nil {
		return h.onDisable(ctx)
	}
	return nil
}

func (h *testHost) Heartbeat(uint64) {
	if h.onBeat != nil {
		h.onBeat()
	}
}

func (h *testHost) Health() port.HostHealth {
	if v := h.health.Load(); v != nil {
		return *v
	}
	return port.HostHealth{Running: h.Alive()}
}

func (h *testHost) Close(ctx context.Context) error {
	h.add("host closed")
	h.mu.Lock()
	defer h.mu.Unlock()
	select {
	case <-h.dead:
	default:
		close(h.dead)
	}
	return ctx.Err()
}

type testWorlds struct {
	*journal
	openErr, saveErr error
	onSave           func()
}

func (w *testWorlds) Open(context.Context, *port.LevelInfo) error {
	w.add("open worlds")
	return w.openErr
}
func (w *testWorlds) Announce() { w.add("announce worlds") }
func (w *testWorlds) Save(done func(error)) {
	w.add("save worlds")
	if w.onSave != nil {
		w.onSave()
	}
	err := w.saveErr
	go func() {
		w.add("worlds written")
		done(err)
	}()
}
func (w *testWorlds) Close() error { w.add("close worlds"); return nil }

type testPlayers struct {
	*journal
	accepting atomic.Bool
	onSave    func()
}

func (p *testPlayers) Accept(on bool) {
	if p.accepting.Swap(on) != on {
		p.add(map[bool]string{true: "accept logins", false: "refuse logins"}[on])
	}
}
func (p *testPlayers) Online() int { return 0 }
func (p *testPlayers) Save(done func(error)) {
	p.add("save players")
	if p.onSave != nil {
		p.onSave()
	}
	done(nil)
}
func (p *testPlayers) Disconnect(reason text.Text) {
	if reason == closedMessage {
		p.add("disconnect: closed")
	} else {
		p.add("disconnect: " + reason.Value.(string))
	}
}

type testLevels struct {
	fake.Levels
	*journal
}

func (l *testLevels) Open(ctx context.Context) (*port.LevelInfo, error) {
	l.add("open level")
	return l.Levels.Open(ctx)
}
func (l *testLevels) Save(info *port.LevelInfo) error {
	l.add("save level.dat")
	return l.Levels.Save(info)
}
func (l *testLevels) Close() error { l.add("release lock"); return l.Levels.Close() }

type rig struct {
	*Server
	*journal
	t       testing.TB
	host    *testHost
	worlds  *testWorlds
	players *testPlayers
	levels  *testLevels
	log     *testLog
	exits   chan int
	code    chan int

	listenErr error
	onListen  func()
	serveErr  chan error
}

type testLog struct {
	mu sync.Mutex
	b  strings.Builder
}

func (l *testLog) add(level, format string, args []any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	fmt.Fprintf(&l.b, level+": "+format+"\n", args...)
}
func (l *testLog) Infof(format string, args ...any)  { l.add("INFO", format, args) }
func (l *testLog) Warnf(format string, args ...any)  { l.add("WARN", format, args) }
func (l *testLog) Errorf(format string, args ...any) { l.add("ERROR", format, args) }

func (l *testLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

func newRig(t testing.TB, change func(*Options)) *rig {
	j := &journal{}
	r := &rig{
		journal:  j,
		t:        t,
		host:     &testHost{journal: j, dead: make(chan struct{})},
		worlds:   &testWorlds{journal: j},
		players:  &testPlayers{journal: j},
		levels:   &testLevels{journal: j},
		log:      &testLog{},
		exits:    make(chan int, 10),
		code:     make(chan int, 1),
		serveErr: make(chan error, 1),
	}
	pool := work.NewPool(2)
	t.Cleanup(pool.Close)
	opt := Options{
		Clock:    tick.Clock{Now: clock.Now, Pause: runtime.Gosched},
		Pool:     pool,
		Slots:    noSlots{},
		Host:     r.host,
		Log:      r.log,
		CrashDir: filepath.Join(t.TempDir(), "crash"),
		Exit:     func(code int) { r.exits <- code },
		Assemble: func(context.Context, *Server) (*Game, error) {
			j.add("assemble")
			return &Game{
				Levels:  r.levels,
				Worlds:  r.worlds,
				Players: r.players,
				Lost:    func() { j.add("plugins lost") },
				Listen: func(context.Context) error {
					j.add("listen")
					if r.onListen != nil {
						r.onListen()
					}
					return r.listenErr
				},
				Serve: func(ctx context.Context) error {
					select {
					case <-ctx.Done():
						j.add("listener closed")
						return nil
					case err := <-r.serveErr:
						return err
					}
				},
			}, nil
		},
	}
	if change != nil {
		change(&opt)
	}
	r.Server = New(opt)
	return r
}

func (r *rig) run() {
	go func() { r.code <- r.Run(context.Background()) }()
}

// runUntilDone starts the server and returns when it accepts players.
func (r *rig) runUntilDone() {
	r.t.Helper()
	r.run()
	r.until("the server to start", func() bool { return strings.Contains(r.log.String(), "Done (") })
	r.onTick(func() {})
	r.clear()
}

func (r *rig) until(what string, ok func() bool) {
	r.t.Helper()
	for deadline := time.Now().Add(10 * time.Second); !ok(); {
		if time.Now().After(deadline) {
			r.t.Fatalf("timeout: %s\njournal: %q\nlog:\n%s", what, r.list(), r.log)
		}
		time.Sleep(time.Millisecond)
	}
}

func (r *rig) onTick(f func()) {
	r.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := r.Engine().Ask(ctx, f); err != nil {
		r.t.Fatal(err)
	}
}

func (r *rig) wantCode(want int) {
	r.t.Helper()
	select {
	case code := <-r.code:
		if code != want {
			r.t.Errorf("exit code %d, want %d\nlog:\n%s", code, want, r.log)
		}
	case <-time.After(10 * time.Second):
		r.t.Fatalf("the server did not end\njournal: %q\nlog:\n%s", r.list(), r.log)
	}
}

func (r *rig) wantJournal(want ...string) {
	r.t.Helper()
	if got := r.list(); !slices.Equal(got, want) {
		r.t.Errorf("journal\n got %q\nwant %q", got, want)
	}
}

// foreground is the journal without the background writes, whose place in it is up to chance.
func (r *rig) foreground() []string {
	return slices.DeleteFunc(r.list(), func(s string) bool { return s == "worlds written" })
}

func (r *rig) wantLockReleased() {
	r.t.Helper()
	if _, err := r.levels.Levels.Open(context.Background()); err != nil {
		r.t.Error(err)
	}
}

func (r *rig) crashReports() (reports []string) {
	files, err := filepath.Glob(filepath.Join(r.opt.CrashDir, "crash-*.txt"))
	if err != nil {
		r.t.Fatal(err)
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			r.t.Fatal(err)
		}
		reports = append(reports, string(b))
	}
	return reports
}

type systemFunc struct {
	name string
	run  func(*tick.Tick)
}

func (s systemFunc) Name() string     { return s.name }
func (s systemFunc) Run(t *tick.Tick) { s.run(t) }

type blockBreak struct {
	event.Cancel
	kind event.Kind
}

func (b *blockBreak) Kind() event.Kind { return b.kind }

type login struct{ denied bool }

func (*login) Kind() event.Kind { return 27 }

var errDisk = errors.New("disk full")
