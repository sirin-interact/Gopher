package chunks

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const lobby = key.Key("minecraft:lobby")

// add opens another world like that of the fixture.
func (f *fixture) add(t *testing.T) *tick.Level {
	t.Helper()
	like := f.info.Dimensions[0]
	l, err := f.Add(t.Context(), &world.Dimension{Key: lobby, Type: like.Type, MinY: like.MinY, Sections: like.Sections, SkyLight: like.SkyLight, Coord: like.Coord})
	must(t, err)
	return l
}

func TestWorldsComeAndGo(t *testing.T) {
	f := open(t)
	block := geom.BlockPos{X: 5, Y: -50, Z: 5}
	l := f.add(t)
	if f.heard.count("added minecraft:lobby") != 1 || l == f.level(0) {
		t.Errorf("events %v", f.heard.lines)
	}
	hold := f.Ticket(l, at(0, 0), 2, 1)
	f.until("the chunks", func() bool { return l.Blocks.Column(at(2, 2)) != nil && f.Active(l, at(1, 1)) })
	f.tick(func() { l.Blocks.Set(block, torch) })
	l.Blocks.Set(block, stone)

	must(t, f.CloseLevel(t.Context(), l, true))
	if l.Blocks.Column(at(0, 0)) != nil || f.Active(l, at(0, 0)) || len(f.Regions(l, nil)) != 0 {
		t.Error("the world is still there")
	}
	if im := f.disk.image(lobby, at(0, 0)); im == nil || stateIn(im, 5, -50, 5) != stone || !im.LightValid {
		t.Error("the last change is not saved")
	}
	if _, err := f.Load(t.Context(), l, at(0, 0), true); !errors.Is(err, ErrClosed) {
		t.Errorf("loading says %v", err)
	}
	f.Request(l, at(0, 0), true, func(err error) {
		if !errors.Is(err, ErrClosed) {
			t.Errorf("a request says %v", err)
		}
	})
	hold.Move(at(9, 9))
	f.ticks(3)
	f.Forget(l)
	f.ticks(3)
	hold.Release()
	f.Ticket(l, at(0, 0), 1, 0).Release()
	if err := f.CloseLevel(t.Context(), l, true); !errors.Is(err, ErrClosed) {
		t.Errorf("closing it twice says %v", err)
	}

	again := f.add(t)
	if again.Index == l.Index {
		t.Error("the number is used twice")
	}
	c, err := f.Load(t.Context(), again, at(0, 0), false)
	must(t, err)
	if c.Get(block.X, block.Y, block.Z) != stone {
		t.Error("the world has forgotten the change")
	}
	must(t, f.save())
}

// TestWorldsThatCloseWhileSomebodyWaits has a plugin close a world as soon as it hears of the chunk that somebody waits for.
func TestWorldsThatCloseWhileSomebodyWaits(t *testing.T) {
	f := open(t)
	l := f.add(t)
	f.heard.onLoad = func(l *tick.Level, _ geom.ChunkPos) { must(t, f.CloseLevel(t.Context(), l, true)) }
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	if _, err := f.Load(ctx, l, at(0, 0), true); !errors.Is(err, ErrClosed) {
		t.Errorf("loading says %v", err)
	}
	f.ticks(unloadDelay + 5)
	must(t, f.save())
}

func TestWorldsCanBeThrownAway(t *testing.T) {
	f := open(t)
	l := f.add(t)
	_, err := f.Load(t.Context(), l, at(0, 0), true)
	must(t, err)
	l.Blocks.Set(geom.BlockPos{X: 5, Y: -50, Z: 5}, torch)
	must(t, f.CloseLevel(t.Context(), l, false))
	f.ticks(5)
	if f.disk.image(lobby, at(0, 0)) != nil {
		t.Error("something was saved")
	}
	if err := f.CloseLevel(t.Context(), f.level(0), false); err == nil {
		t.Error("the main world was closed")
	}
}

// Minigames throw a world away and open the next one under the same name.
func TestNothingIsLeftOfAWorldThatCouldNotBeSaved(t *testing.T) {
	f := open(t)
	l := f.add(t)
	_, err := f.Load(t.Context(), l, at(0, 0), true)
	must(t, err)
	l.Blocks.Set(geom.BlockPos{X: 5, Y: -50, Z: 5}, torch)
	f.disk.set(func() { f.disk.fail = errors.New("the disk is full") })
	if err := f.CloseLevel(t.Context(), l, true); err == nil || len(f.disk.left) != 0 {
		t.Errorf("closing says %v, given up is %v", err, f.disk.left)
	}
	must(t, f.CloseLevel(t.Context(), l, false)) // although the disk still complains
	if !slices.Equal(f.disk.left, []key.Key{lobby}) {
		t.Errorf("given up is %v", f.disk.left)
	}
}

// patient is a generator that makes nothing until nobody wants it any more, as that of a plugin may.
type patient struct{ begun chan struct{} }

func (patient) Parallel() int { return 2 }

func (g patient) Generate(ctx context.Context, _ *world.Dimension, _ geom.ChunkPos) (*world.Column, []*nbt.Compound, error) {
	g.begun <- struct{}{}
	<-ctx.Done()
	return nil, nil, ctx.Err()
}

func TestClosingWaitsForNobody(t *testing.T) {
	f := open(t)
	g := patient{make(chan struct{}, 100)}
	f.generator = g
	l := f.add(t)
	f.Ticket(l, at(50, 50), 2, -1)
	waits := 0
	f.Request(l, at(50, 50), true, func(err error) {
		if waits++; !errors.Is(err, ErrClosed) {
			t.Errorf("who waits hears %v", err)
		}
	})
	f.until("the generator is at work", func() bool { return len(g.begun) == 2 })
	must(t, f.CloseLevel(t.Context(), l, true))
	if waits != 1 || f.loading != 0 {
		t.Errorf("%d were told, %d chunks are loading", waits, f.loading)
	}
	f.ticks(5)
	must(t, f.save())
}

func TestABrokenDiskKeepsTheWorldOpen(t *testing.T) {
	f := open(t)
	l := f.add(t)
	_, err := f.Load(t.Context(), l, at(0, 0), true)
	must(t, err)
	broken := errors.New("the disk is full")
	f.disk.set(func() { f.disk.fail = broken })
	if err := f.CloseLevel(t.Context(), l, true); !errors.Is(err, broken) {
		t.Fatalf("closing says %v", err)
	}
	if l.Blocks.Column(at(0, 0)) == nil {
		t.Fatal("the world is gone although it is not saved")
	}
	f.disk.set(func() { f.disk.fail = nil })
	must(t, f.CloseLevel(t.Context(), l, true))
	if f.disk.image(lobby, at(0, 0)) == nil {
		t.Error("the chunk is not saved")
	}
}

func TestClosingTakesFailedChunksAlong(t *testing.T) {
	f := open(t)
	l := f.add(t)
	_, err := f.Load(t.Context(), l, at(0, 0), true)
	must(t, err)
	broken := errors.New("the disk is full")
	f.disk.set(func() { f.disk.fail = broken })
	f.Unload(l, at(0, 0))
	f.until("the failure", func() bool { return len(f.stuck) == 1 })
	if err := f.CloseLevel(t.Context(), l, true); !errors.Is(err, broken) {
		t.Fatalf("closing says %v", err)
	}
	f.disk.set(func() { f.disk.fail = nil })
	must(t, f.CloseLevel(t.Context(), l, true))
	if f.disk.image(lobby, at(0, 0)) == nil {
		t.Error("the chunk is lost")
	}
}

func TestALevelIsSavedAtOnce(t *testing.T) {
	f := open(t)
	l := f.add(t)
	_, err := f.Load(t.Context(), l, at(0, 0), true)
	must(t, err)
	l.Blocks.Set(geom.BlockPos{X: 5, Y: -50, Z: 5}, stone)
	must(t, f.SaveLevel(t.Context(), l))
	if im := f.disk.image(lobby, at(0, 0)); im == nil || stateIn(im, 5, -50, 5) != stone {
		t.Error("the change is not on the disk")
	}
	must(t, f.CloseLevel(t.Context(), l, false))
	if err := f.SaveLevel(t.Context(), l); !errors.Is(err, ErrClosed) {
		t.Errorf("a closed level: %v", err)
	}
}

// TestLateChangesOfAClosingWorldAreSaved: a thread of a plugin empties a chest while the last images are on their way to the disk.
func TestLateChangesOfAClosingWorldAreSaved(t *testing.T) {
	f := open(t)
	l := f.add(t)
	hold := f.Ticket(l, at(0, 0), 0, 0)
	defer hold.Release()
	f.until("the chunk", func() bool { return l.Blocks.Column(at(0, 0)) != nil })
	block := geom.BlockPos{X: 5, Y: -50, Z: 5}
	l.Blocks.Set(block, torch)
	l.Blocks.Column(at(0, 0)).Dirty = true
	var once sync.Once
	f.disk.pace(func() time.Duration {
		once.Do(func() {
			done := make(chan struct{})
			f.engine.Reenter(func() {
				l.Blocks.Set(block, stone)
				l.Blocks.Column(at(0, 0)).Dirty = true
				close(done)
			})
			<-done
		})
		return 0
	})
	must(t, f.CloseLevel(t.Context(), l, true))
	if im := f.disk.image(lobby, at(0, 0)); im == nil || stateIn(im, 5, -50, 5) != stone {
		t.Error("the late change is not saved")
	}
}
