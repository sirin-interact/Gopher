package chunks

import (
	"context"
	"errors"
	"runtime"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/server"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/platform/clock"
)

var errNoTerrain = errors.New("vanilla terrain needs an accepted EULA")

type noPlayers struct{}

func (noPlayers) Accept(bool)           {}
func (noPlayers) Online() int           { return 0 }
func (noPlayers) Save(done func(error)) { done(nil) }
func (noPlayers) Disconnect(text.Text)  {}

// serve runs a whole server around the service. game registers systems and may stop the server.
func serve(t *testing.T, f *fixture, game func(*server.Server)) (code int) {
	t.Helper()
	srv := server.New(server.Options{
		Clock: tick.Clock{Now: clock.Now, Pause: runtime.Gosched}, Pool: f.pool, Slots: f.arena, Log: f.log,
		CrashDir: t.TempDir(),
		Exit:     func(code int) { t.Errorf("the server gave up with code %d", code) },
		Watchdog: server.Watchdog{Warn: time.Minute, Every: time.Minute, Timeout: time.Minute},
		Assemble: func(_ context.Context, srv *server.Server) (*server.Game, error) {
			o := f.opt
			o.Engine = srv.Engine()
			s, err := New(o)
			if err != nil {
				return nil, err
			}
			f.Service = s
			game(srv)
			return &server.Game{
				Boot: port.Boot{}, Levels: &f.saved, Worlds: s, Players: noPlayers{},
				Listen: func(context.Context) error { return nil },
				Serve:  func(ctx context.Context) error { <-ctx.Done(); return nil },
			}, nil
		},
	})
	return srv.Run(t.Context())
}

func newServed(t *testing.T) *fixture {
	f := newFixture(t, func(f *fixture) {
		f.saved.Info = f.info
		f.saved.Info.GameTime = 500
	})
	must(t, f.saved.Close())
	return f
}

func TestServerKeepsItsWorld(t *testing.T) {
	f := newServed(t)
	block := geom.BlockPos{X: 5, Y: -50, Z: 5}
	n := 0
	code := serve(t, f, func(srv *server.Server) {
		f.Service.engine.AddSerial(system{"game", func(*tick.Tick) {
			if n++; n == 5 {
				f.put(block, torch)
				srv.Stop(server.Command)
			}
		}})
	})
	if code != server.ExitOK || !f.disk.closed || f.disk.syncs != 2 {
		t.Fatalf("exit code %d, closed %v, log %v", code, f.disk.closed, f.log.lines)
	}
	im := f.disk.image("minecraft:overworld", at(0, 0))
	if im == nil || stateIn(im, 5, -50, 5) != torch || !im.LightValid {
		t.Fatal("the last change is not saved")
	}
	if f.saved.Info.GameTime != 505 {
		t.Fatalf("the saved time is %d", f.saved.Info.GameTime)
	}
}

func TestCrashSavesTheWorld(t *testing.T) {
	f := newServed(t)
	n := 0
	code := serve(t, f, func(*server.Server) {
		f.Service.engine.AddSerial(system{"game", func(*tick.Tick) {
			if n++; n == 3 {
				f.put(geom.BlockPos{X: 5, Y: -50, Z: 5}, torch)
				panic("a bug in the game")
			}
		}})
	})
	im := f.disk.image("minecraft:overworld", at(0, 0))
	if code != server.ExitCrashed || im == nil || stateIn(im, 5, -50, 5) != torch || !f.disk.closed {
		t.Fatalf("exit code %d, log %v", code, f.log.lines)
	}
}

func TestStartWithoutATerrainGenerator(t *testing.T) {
	f := newServed(t)
	f.generator, f.refusal = nil, errNoTerrain
	code := serve(t, f, func(*server.Server) {})
	if code != server.ExitFailed || !f.disk.closed || f.log.count("could not start") != 1 || f.log.count(errNoTerrain.Error()) < 1 {
		t.Fatalf("exit code %d, log %v", code, f.log.lines)
	}
}
