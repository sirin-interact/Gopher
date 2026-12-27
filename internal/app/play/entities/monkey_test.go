package entities

import (
	"fmt"
	"math"
	"math/rand/v2"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// whim is a listener that sometimes refuses and sometimes changes the world in the middle of a question.
type whim struct {
	Quiet
	b     *lab
	r     *rand.Rand
	depth int
}

func (w *whim) answer() bool {
	if w.depth < 3 && w.r.IntN(12) == 0 {
		w.depth++
		w.b.mischief(w.r)
		w.depth--
	}
	return w.r.IntN(5) > 0
}

func (w *whim) Hurting(*entity.Entity, *Hit) bool               { return w.answer() }
func (w *whim) Dying(*entity.Entity, *Death) bool               { return w.answer() }
func (w *whim) Healing(*entity.Entity, *float32, Heal) bool     { return w.answer() }
func (w *whim) Burning(*entity.Entity, *int32) bool             { return w.answer() }
func (w *whim) FoodChanging(*Player, *int32) bool               { return w.answer() }
func (w *whim) ModeChanging(*Player, Mode) bool                 { return w.answer() }
func (w *whim) Toggling(*Player, Stance, bool) bool             { return w.answer() }
func (w *whim) Dropping(*Player, *entity.Entity) bool           { return w.answer() }
func (w *whim) Picking(_, _ *entity.Entity, _ int32) bool       { return w.answer() }
func (w *whim) Teleporting(*entity.Entity, *Place, string) bool { return w.answer() }
func (w *whim) Respawning(*Player, *Place)                      { w.answer() }

// mischief does one random thing that some part of the server could do at any time.
func (b *lab) mischief(r *rand.Rand) {
	levels := []*room{b.rooms[0], b.rooms[1]}
	at := func() Place {
		return Place{Level: levels[r.IntN(2)].Level, Pos: geom.Vec3{X: r.Float64()*40 - 20, Y: 60 + r.Float64()*20, Z: r.Float64()*40 - 20}, Rot: geom.Rot{Yaw: r.Float32() * 999}}
	}
	var some *entity.Entity
	for e := range levels[r.IntN(2)].ents.All() {
		if some == nil || r.IntN(4) == 0 {
			some = e
		}
	}
	names := []key.Key{Fall, onFire, inLava, cactus, belowWorld, Killed, "minecraft:mob_attack", "minecraft:player_attack", "test:unknown"}
	if some != nil {
		switch r.IntN(8) {
		case 0:
			b.Teleport(some, at(), "PLUGIN")
		case 1:
			b.SetVelocity(some, geom.Vec3{X: r.Float64() - 0.5, Y: r.Float64(), Z: r.Float64() * 5})
		case 2:
			src := b.Damage(names[r.IntN(len(names))])
			if p := b.players; len(p) > 0 && r.IntN(2) == 0 {
				src.By = p[r.IntN(len(p))].Entity
			}
			b.Hurt(some, src, float32(r.ExpFloat64()*6))
		case 3:
			if r.IntN(10) == 0 {
				b.Kill(some)
			}
		}
	}
	place := at()
	b.DropItem(place.Level, place.Pos, geom.Vec3{X: 0.1}, b.stack([]string{"stone", "egg", "iron_chestplate"}[r.IntN(3)], 1), r.Int32N(20))
	if r.IntN(3) == 0 {
		b.Award(place.Level, place.Pos, r.Int32N(50))
	}
	if len(b.players) == 0 {
		return
	}
	p := b.players[r.IntN(len(b.players))]
	switch r.IntN(14) {
	case 0:
		b.SetMode(p, Mode(r.IntN(4)))
	case 1:
		b.Respawn(p, at())
	case 2:
		b.Heal(p.Entity, r.Float32()*30, ByCommand)
	case 3:
		b.Ignite(p.Entity, r.Int32N(300))
	case 4:
		b.AddExperience(p, r.Int32N(400)-150)
	case 5:
		b.Throw(p, b.stack("stone", 1+r.Int32N(64)))
	case 6:
		b.SetSneaking(p, r.IntN(2) == 0)
	case 7:
		b.SetSprinting(p, r.IntN(2) == 0)
	case 8:
		b.SetFlying(p, r.IntN(2) == 0)
	case 9:
		p.Inventory.Set(r.IntN(allSlots), b.stack("iron_chestplate", 1))
	case 10:
		b.Feed(p, r.Int32N(9)-4, r.Float32())
	case 11, 12:
		if alive(p.Entity) {
			b.Walk(p, plus(p.Body.Pos, geom.Vec3{X: r.Float64()*2 - 1, Y: r.Float64()*6 - 4, Z: r.Float64()*2 - 1}), r.IntN(2) == 0)
		}
	case 13:
		saved := b.SavePlayer(p)
		b.Leave(p)
		q := b.NewPlayer(p.UUID, p.Name, &testInventory{s: b.Entities}, Survival)
		place := b.LoadPlayer(q, saved)
		if place.Level == nil {
			b.t.Error("a saved player lost its level")
			place = at()
		}
		q.Client = p.Client
		b.Join(q, place)
	}
}

// check looks for contradictions in the state of all entities.
func (b *lab) check(step int) {
	b.t.Helper()
	found := 0
	for _, r := range b.rooms {
		here := map[entity.ID]bool{}
		for e := range r.ents.All() {
			if e.Removed != entity.Alive || e.Dim != r.Dim.Key || r.ents.ByID(e.ID) != e {
				b.t.Fatalf("step %d: entity %d is in %s but says %s, %d", step, e.ID, r.Dim.Key, e.Dim, e.Removed)
			}
			if p := e.Body.Pos; math.IsNaN(p.X+p.Y+p.Z) || math.Abs(p.X) > farthest {
				b.t.Fatalf("step %d: entity %d is at %v", step, e.ID, p)
			}
			if p, ok := e.Logic.(*Player); ok {
				here[p.ID] = true
			}
		}
		for _, p := range r.players {
			if !here[p.ID] {
				b.t.Fatalf("step %d: %s lists player %d twice or without its body", step, r.Dim.Key, p.ID)
			}
			delete(here, p.ID)
			found++
		}
		if len(here) > 0 {
			b.t.Fatalf("step %d: %s does not list the players %v", step, r.Dim.Key, here)
		}
	}
	living := 0
	for _, p := range b.players {
		if alive(p.Entity) {
			living++
		}
		most := float32(p.Value(b.known.maxHealth))
		if !(p.Health >= 0 && p.Health <= most) || p.Food.Level < 0 || p.Food.Level > fullFood || p.XP.Level < 0 || !(p.XP.Progress >= 0 && p.XP.Progress <= 1) {
			b.t.Fatalf("step %d: health %v, food %+v, experience %+v", step, p.Health, p.Food, p.XP)
		}
	}
	if living != found {
		b.t.Fatalf("step %d: %d players have a body, %d are listed", step, living, found)
	}
}

func TestAnythingAtAnyTime(t *testing.T) {
	for seed := range uint64(3) {
		r := rand.New(rand.NewPCG(seed, 5))
		w := &whim{r: r}
		b := newLab(t, func(e *Env) { e.Listener = w })
		w.b = b
		b.addLevel("minecraft:the_nether", 1)
		b.blocks.Fill(-22, 60, -22, 22, 62, 22, "stone")
		for range 250 {
			name := []string{"lava", "water", "fire", "cobweb", "powder_snow", "cactus", "magma_block", "slime_block", "stone", "bubble_column"}[r.IntN(10)]
			b.blocks.Put(r.Int32N(44)-22, 62+r.Int32N(3), r.Int32N(44)-22, name)
		}
		for i := range 5 {
			b.join(fmt.Sprint(i), float64(i*4), 66, float64(i))
		}
		for step := range 250 {
			for range 3 {
				b.mischief(r)
			}
			b.pass(1)
			b.check(step)
		}
	}
}
