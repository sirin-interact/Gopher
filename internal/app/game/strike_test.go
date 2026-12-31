package game

import (
	"context"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/session"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// TestDiggingIsNotForAnotherWorld: a plugin that hears of a click sends the player to the same place in another world.
func TestDiggingIsNotForAnotherWorld(t *testing.T) {
	d, h := newDisk(testData()), &host{own: "greet"}
	a := &atlas{Levels: &d.levels, d: d, worlds: map[key.Key]*port.StoredWorld{}, open: map[key.Key]bool{}}
	r := startWithHost(t, d, h, func(o *Options) { o.Levels = a })
	l := r.create(arena(stoneFloor))
	c := r.join("Alice")
	r.run("gamemode creative Alice")
	who, p := c.person(), c.at()
	at := geom.BlockPos{X: int32(p.X) + 1, Y: 3, Z: int32(p.Z)}
	r.do(func() {
		if _, err := r.chunks.Load(context.Background(), l, at.Chunk(), true); err != nil {
			t.Error(err)
		}
	})
	h.On(event.KindPlayerInteract, func(event.Event) { who.session.Teleport(session.Place{Level: l, Pos: p}, "PLUGIN") })
	c.push(in.Dig{Action: in.StartDig, Pos: at, Face: geom.Up, Seq: 1})
	c.settle()
	r.do(func() {
		if s, ok := l.Blocks.Get(at); who.session.Level() != l || !ok || s != stateOf(d.data, "minecraft:stone") {
			t.Errorf("the block in the other world is %d", s)
		}
	})
}
