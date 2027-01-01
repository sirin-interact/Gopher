package game

import (
	"cmp"
	"fmt"
	"math"
	"math/rand/v2"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/session"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/platform/clock"
)

// trace is what a tick has made of a player.
type trace struct {
	body   entity.Body
	food   entities.Food
	fallen float64
	chunk  geom.ChunkPos // where the index has the player
	ways   [ways]int32
	health float32
}

// strolled lets some players do the same at random every time, and returns where that led.
func strolled(t *testing.T, followed bool, seed uint64) (list []trace) {
	d := newDisk(testData())
	var r *rig
	var now atomic.Int64 // goes with the ticks of the script, because whoever stands still for a while may go farther afterwards
	if change := func(o *Options) {
		o.Sessions = session.Settings{Max: 20, View: 3, Simulation: 2}
		o.Clock = func() time.Duration { return cmp.Or(time.Duration(now.Load()), clock.Now()) }
	}; followed {
		h := &host{own: "greet"}
		r = startWithHost(t, d, h, change)
		h.On(event.KindPlayerMove, func(event.Event) {})
	} else {
		r = start(t, d, change)
	}
	r.must("tick rate 1000")
	dice := rand.New(rand.NewPCG(seed, 1))
	r.do(func() {
		l := r.main().level
		for range 40 {
			at := geom.BlockPos{X: dice.Int32N(32) - 8, Y: 4, Z: dice.Int32N(32) - 8}
			names := []key.Key{"minecraft:stone", "minecraft:oak_slab", "minecraft:oak_stairs", "minecraft:water", "minecraft:cobweb", "minecraft:ladder", "minecraft:stone_pressure_plate"}
			if id := r.data.ID("minecraft:block", names[dice.IntN(len(names))]); id >= 0 {
				l.Blocks.Set(at, r.data.Blocks[id].Default)
			}
		}
	})
	const players, ticks = 6, 250
	var people []*client
	var pos [players]geom.Vec3
	for i := range players {
		people = append(people, r.join(fmt.Sprint("P", i)))
		people[i].push(in.Loaded{})
		people[i].settle()
	}
	done := make(chan struct{})
	r.do(func() {
		for i, c := range people {
			p := r.personOf(r.sessions.ByName(c.name).Body())
			pos[i] = geom.Vec3{X: 1.5 + float64(i)*2, Y: 4, Z: 1.5}
			p.session.Teleport(session.Place{Pos: pos[i]}, "PLUGIN")
		}
		n := 0
		r.server.Engine().AddInput(system{"script", func(*tick.Tick) {
			now.CompareAndSwap(0, int64(clock.Now()))
			now.Add(int64(time.Second / 20))
			if n > ticks {
				return
			}
			if n == ticks {
				close(done)
				n++
				return
			}
			for _, c := range people {
				p := r.sessions.ByName(c.name)
				if p == nil {
					t.Errorf("%s is gone", c.name)
					n = ticks
					return
				}
				who := r.personOf(p.Body())
				if n > 0 {
					x := trace{body: p.Body().Body, food: who.body.Food, fallen: who.body.Fallen, health: who.body.Health}
					for k, name := range wayNames {
						x.ways[k] = who.tally.get(custom, name, r.now)
					}
					for at := range p.Level().Ents.(*entity.Index).Chunks() {
						for _, e := range p.Level().Ents.(*entity.Index).InChunk(at) {
							if e == p.Body() {
								x.chunk = at
							}
						}
					}
					list = append(list, x)
				}
				read := len(c.got)
				for _, m := range c.read()[read:] {
					if m, ok := m.(*out.Position); ok {
						c.push(in.TeleportDone{ID: m.ID, Pos: m.Pos, Rot: m.Rot})
					}
				}
				for range 1 + dice.IntN(2) {
					at, turn := p.Body().Body.Pos, dice.Float64()*2*math.Pi
					to := geom.Vec3{X: at.X + math.Cos(turn)*0.25, Y: at.Y, Z: at.Z + math.Sin(turn)*0.25}
					if ground := 4.0; at.Y > ground && dice.IntN(2) == 0 { // or it gets kicked for flying
						to.Y = max(at.Y-0.4, ground)
					}
					ground := dice.IntN(8) > 0
					switch dice.IntN(12) {
					case 0:
						to.Y += 0.4
						ground = false
					case 1:
						to.Y -= 0.3
					case 2:
						to = at
					case 3:
						to.X += 9
					}
					c.push(in.Move{Pos: to, HasPos: dice.IntN(6) > 0, Rot: geom.Rot{Yaw: float32(turn * 180 / math.Pi), Pitch: float32(dice.IntN(300) - 150)}, HasRot: dice.IntN(3) > 0, OnGround: ground}, in.TickEnd{})
				}
				switch dice.IntN(20) {
				case 0:
					c.push(in.Input{Flags: uint8(dice.IntN(256))})
				case 1:
					c.push(in.Command{Action: in.PlayerAction(dice.IntN(3))})
				case 2:
					c.push(in.Chat{Text: "hello"})
				case 3:
					c.push(in.Swing{})
				}
				c.push(in.BatchDone{ChunksPerTick: 9})
			}
			n++
		}})
	})
	select {
	case <-done:
	case <-t.Context().Done():
	}
	r.do(func() {})
	return list
}

// TestWalksOfWorkersLeadToTheSame compares the ways that workers take off the tick goroutine with those that a plugin follows.
func TestWalksOfWorkersLeadToTheSame(t *testing.T) {
	for seed := range uint64(2) {
		got, want := strolled(t, false, seed), strolled(t, true, seed)
		if len(got) != len(want) || len(got) == 0 {
			t.Fatalf("%d and %d traces", len(got), len(want))
		}
		for i := range got {
			if got[i] != want[i] {
				t.Fatalf("seed %d, trace %d:\n got %+v\nwant %+v", seed, i, got[i], want[i])
			}
		}
	}
}
