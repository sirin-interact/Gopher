package entities

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// whim is a listener that sometimes refuses and sometimes changes the world in the middle of a question.
type whim struct {
	Quiet
	b     *lab
	r     *rand.Rand
	depth int
	reels int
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
func (w *whim) Appearing(*entity.Entity, item.Stack) bool       { return w.answer() }

func (w *whim) Releasing(*entity.Entity, *tick.Level, geom.BlockPos) bool   { return w.answer() }
func (w *whim) Spawning(*entity.Entity, *tick.Level, Reason) bool           { return w.answer() }
func (w *whim) Changing(*entity.Entity, geom.BlockPos, registry.State) bool { return w.answer() }
func (w *whim) Priming(*entity.Entity, *float32, *bool) bool                { return w.answer() }
func (w *whim) Touching(*Player, *entity.Entity, Touch) bool                { return w.answer() }
func (w *whim) Launching(_, _ *entity.Entity) bool                          { return w.answer() }
func (w *whim) Striking(*entity.Entity, *Impact) bool                       { return w.answer() }
func (w *whim) Reviving(*entity.Entity, uint8) bool                         { return w.answer() }
func (w *whim) Boarding(_, _ *entity.Entity) bool                           { return w.answer() }
func (w *whim) Leaving(_, _ *entity.Entity) bool                            { return w.answer() }

func (w *whim) Placing(*Player, *entity.Entity, geom.BlockPos, geom.Face, bool, item.Stack) bool {
	return w.answer()
}
func (w *whim) Unhanging(_, _ *entity.Entity, _ Unhanging) bool              { return w.answer() }
func (w *whim) Framing(*Player, *entity.Entity, *item.Stack, FrameDeed) bool { return w.answer() }
func (w *whim) Arming(*Player, *entity.Entity, item.Stack, item.Stack, uint8, bool) bool {
	return w.answer()
}
func (w *whim) Tying(_, _ *entity.Entity, _ *Player, _ bool) bool          { return w.answer() }
func (w *whim) Untying(*entity.Entity, *Player, Untying, bool, *bool) bool { return w.answer() }

func (w *whim) Bending(_, _ *entity.Entity, _ *BowShot) bool            { return w.answer() }
func (w *whim) Splashing(*entity.Entity, []Splash) bool                 { return w.answer() }
func (w *whim) Consuming(*Player, *item.Stack, bool, **item.Stack) bool { return w.answer() }
func (w *whim) Cracking(_, _ *entity.Entity, _ *float32) bool           { return w.answer() }
func (w *whim) Fishing(_ *Player, c *Catch) bool {
	if c.State == ReelIn {
		w.reels++
	}
	return w.answer()
}
func (w *whim) Rolls() bool                        { return true }
func (w *whim) Rolled(*entity.Entity, entity.Body) { w.answer() }
func (w *whim) Targeting(_ *entity.Entity, to **entity.Entity, _ Aim) bool {
	if p := w.b.players; w.r.IntN(20) == 0 && len(p) > 0 {
		*to = p[w.r.IntN(len(p))].Entity
	}
	return w.answer()
}
func (w *whim) Resting(_ *Player, _ geom.BlockPos, how BedResult) BedResult {
	if !w.answer() {
		return NoReason
	}
	return how
}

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
	b.nonsense(r, at(), some)
	b.magic(r, at(), some)
	b.decorate(r, at(), some)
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

// decorate does something with frames, paintings, armor stands or leads.
func (b *lab) decorate(r *rand.Rand, at Place, some *entity.Entity) {
	if len(b.players) == 0 {
		return
	}
	p := b.players[r.IntN(len(b.players))]
	if !alive(p.Entity) || p.Mode == Spectator {
		return
	}
	names := []string{"item_frame", "glow_item_frame", "painting", "armor_stand", "lead", "shears", "stone", "iron_chestplate"}
	b.hold(p, names[r.IntN(len(names))], 1+r.Int32N(2))
	block := blockAt(plus(p.Body.Pos, geom.Vec3{X: r.Float64()*4 - 2, Y: r.Float64()*3 - 1, Z: r.Float64()*4 - 2}))
	if r.IntN(3) == 0 {
		b.UseOn(p, false, block, geom.Face(r.IntN(6)), [3]float32{})
	}
	room := b.roomOf(p.Entity)
	var near []*entity.Entity
	room.ents.InBox(entity.Grow(p.Body.Box(), 4, 4, 4), func(e *entity.Entity) bool {
		if e != p.Entity {
			near = append(near, e)
		}
		return true
	})
	for range min(len(near), 4) {
		e := near[r.IntN(len(near))]
		switch r.IntN(8) {
		case 0:
			b.Attack(p, e)
		case 1:
			b.Lead(e, near[r.IntN(len(near))])
		case 2:
			b.Lead(e, nil)
		case 3:
			b.Tie(p, block, false)
		case 4:
			b.Rehang(e, geom.Face(r.IntN(6)), registry.ID(r.IntN(5)), r.IntN(2) == 0)
		default:
			b.Interact(p, e, Touch{Sneaks: r.IntN(4) == 0, At: geom.Vec3{Y: r.Float64() * 2}})
		}
	}
	if some != nil && alive(some) && r.IntN(4) == 0 {
		if err := b.Rewrite(some, b.Save(some)); err != nil && !isPlayer(some) {
			b.t.Error(err)
		}
	}
}

// magic does something with effects, items in use, beds or dispensers.
func (b *lab) magic(r *rand.Rand, at Place, some *entity.Entity) {
	oneOf := func(names ...string) string { return names[r.IntN(len(names))] }
	if some != nil {
		switch r.IntN(6) {
		case 0, 1:
			ticks := r.Int32N(200)
			if ticks == 0 {
				ticks = Endless
			}
			b.AddEffect(some, Effect{ID: registry.ID(r.IntN(len(b.data.Effects))), Level: r.Int32N(256), Ticks: ticks, Flags: Visible}, ByUnknown, nil)
		case 2:
			b.RemoveEffect(some, registry.ID(r.IntN(len(b.data.Effects))), ByUnknown)
		case 3:
			b.ClearEffects(some, ByUnknown)
		case 4:
			if len(b.players) > 0 {
				b.SetTarget(some, b.players[r.IntN(len(b.players))].Entity, AimByPlugin)
			}
		}
	}
	block := blockAt(at.Pos)
	if r.IntN(4) == 0 {
		kinds := []string{"shoot_projectile", "spawn_mob", "place_boat", "place_minecart", "equip", "shear"}
		names := []string{"arrow", "cow_spawn_egg", "oak_boat", "minecart", "iron_chestplate", "shears"}
		n := r.IntN(len(kinds))
		b.Dispense(kinds[n], Dispenser{Level: at.Level, At: block, Way: geom.Face(r.IntN(6)), Item: b.stack(names[n], 1+r.Int32N(3)), How: &registry.Dispense{Power: 1.1, Uncertainty: 6, Scale: 0.7}})
	}
	if len(b.players) == 0 {
		return
	}
	p := b.players[r.IntN(len(b.players))]
	off := r.IntN(4) == 0
	switch r.IntN(11) {
	case 0, 1:
		p.Inventory.Set(r.IntN(allSlots), b.stack("arrow", 5))
		b.hold(p, oneOf("bread", "golden_apple", "chorus_fruit", "milk_bucket", "bow", "crossbow", "trident", "shield", "snowball", "leather_boots", "oak_boat", "splash_potion"), 1+r.Int32N(3))
		b.UseItem(p, off)
	case 2:
		p.Inventory.Set(p.Held, b.potion(oneOf("potion", "splash_potion", "lingering_potion", "tipped_arrow"), oneOf("swiftness", "strong_healing", "unknown")))
		b.UseItem(p, off)
	case 3, 4:
		b.Release(p)
	case 5:
		b.StopUsing(p)
	case 6:
		if alive(p.Entity) {
			head := blockAt(p.Body.Pos)
			b.GoToBed(p, Bed{Head: head, Foot: beside(head, geom.South), Way: geom.North}, BedResult(r.IntN(4)))
		}
	case 7:
		b.WakeUp(p)
	case 8:
		if alive(p.Entity) {
			b.hold(p, oneOf("cow_spawn_egg", "minecart", "oak_boat"), 2)
			b.UseOn(p, off, block, geom.Face(r.IntN(6)), [3]float32{0.5, 1, 0.5})
		}
	case 9, 10:
		p.Inventory.Set(p.slot(true), b.stack("fishing_rod", 1))
		if _, h := b.bobber(p); h != nil && h.swims {
			h.phase, h.left = phase(r.IntN(3)), 1+r.Int32N(3)
		}
		b.UseItem(p, true)
	}
}

// nonsense does something with mobs, projectiles or vehicles.
func (b *lab) nonsense(r *rand.Rand, at Place, some *entity.Entity) {
	random := func(names ...key.Key) registry.ID { return b.Types.ID(names[r.IntN(len(names))]) }
	switch r.IntN(6) {
	case 0:
		if b.rooms[at.Level.Index].ents.Len() < 200 {
			b.Spawn(at.Level, random("minecraft:cow", "minecraft:sheep", "minecraft:chicken", "minecraft:zombie", "minecraft:skeleton", "minecraft:creeper", "minecraft:slime", "minecraft:enderman", "minecraft:villager", "minecraft:horse"), at.Pos, Summoned)
		}
	case 1:
		b.Launch(at.Level, random("minecraft:oak_boat", "minecraft:minecart", "minecraft:tnt_minecart"), at.Pos, at.Rot.Yaw)
	case 2:
		b.Shoot(at.Level, Shot{Kind: random("minecraft:arrow", "minecraft:snowball", "minecraft:egg", "minecraft:ender_pearl"), At: at.Pos, Way: geom.Vec3{X: r.Float64() - 0.5, Y: -r.Float64()}, Force: 1.5})
	}
	if some == nil {
		return
	}
	var other *entity.Entity
	if room := b.roomOf(some); room != nil {
		for e := range room.ents.All() {
			if e != some && (other == nil || r.IntN(4) == 0) {
				other = e
			}
		}
	}
	var p *Player
	if len(b.players) > 0 {
		p = b.players[r.IntN(len(b.players))]
	}
	switch r.IntN(14) {
	case 0, 1, 2:
		if other != nil {
			b.Mount(some, other)
		}
	case 3:
		b.Dismount(some)
	case 4:
		b.Breed(some)
	case 5:
		b.SetGrowth(some, r.Int32N(100)-50)
	case 6:
		b.Shear(some, &Shears{})
	case 7:
		if p != nil {
			b.EndTrade(p, some)
		}
	case 8:
		if p != nil && alive(p.Entity) {
			b.hold(p, []string{"wheat", "egg", "shears", "bucket", "red_dye"}[r.IntN(5)], 3)
			b.Interact(p, some, Touch{})
		}
	case 9:
		if p != nil && alive(p.Entity) {
			if r.IntN(4) > 0 {
				b.Teleport(p.Entity, Place{Level: b.Level(some), Pos: plus(some.Body.Pos, geom.Vec3{X: 1})}, "PLUGIN")
			}
			b.hold(p, []string{"iron_sword", "iron_axe", "trident", "stone"}[r.IntN(4)], 1)
			b.Attack(p, some)
		}
	case 10:
		if p != nil && alive(p.Entity) {
			b.hold(p, "egg", 3)
			b.ThrowItem(p, false)
		}
	case 11:
		if p != nil {
			b.Steer(p, uint8(r.IntN(256)))
			b.Drive(p, plus(p.Body.Pos, geom.Vec3{X: r.Float64() - 0.5}), geom.Rot{Yaw: r.Float32() * 360}, true)
		}
	case 12:
		if !alive(some) {
			break
		}
		l := b.Level(some)
		before := b.rooms[l.Index].ents.Len()
		at := entity.ChunkAt(some.Body.Pos)
		if slices.ContainsFunc(l.Ents.InChunk(at), Fleeting) {
			break // those do not come back
		}
		list := b.SaveChunk(l, at)
		b.UnloadChunk(l, at)
		for _, saved := range list {
			again, err := b.Load(saved)
			if err == nil {
				err = b.Enter(again, l)
			}
			if err != nil {
				b.t.Errorf("%s does not come back: %v", nbt.Format(saved), err)
			}
		}
		if after := b.rooms[l.Index].ents.Len(); after != before {
			b.t.Errorf("%d entities, %d after a chunk was gone for a while", before, after)
		}
	}
}

// check looks for contradictions in the state of all entities.
func (b *lab) check(step int) {
	b.t.Helper()
	found := 0
	for _, r := range b.rooms {
		here := map[entity.ID]bool{}
		if len(r.leads) != len(r.tied) {
			b.t.Fatalf("step %d: %d leads, but %d in order", step, len(r.leads), len(r.tied))
		}
		for _, t := range r.tied {
			if r.leads[t.e.ID] != t || t.holder == t.e {
				b.t.Fatalf("step %d: a lead of %d is wrong", step, t.e.ID)
			}
		}
		for e := range r.ents.All() {
			if h, ok := e.Logic.(*Hanging); ok && (e.Body.Hold == nil || e.Body.Hold.Block != h.At) {
				b.t.Fatalf("step %d: %d hangs in %v, but clients hear of %+v", step, e.ID, h.At, e.Body.Hold)
			}
			if e.Removed != entity.Alive || e.Dim != r.Dim.Key || r.ents.ByID(e.ID) != e {
				b.t.Fatalf("step %d: entity %d is in %s but says %s, %d", step, e.ID, r.Dim.Key, e.Dim, e.Removed)
			}
			if p := e.Body.Pos; math.IsNaN(p.X+p.Y+p.Z) || math.Abs(p.X) > farthest {
				b.t.Fatalf("step %d: entity %d is at %v", step, e.ID, p)
			}
			if p, ok := e.Logic.(*Player); ok {
				here[p.ID] = true
			}
			if v := r.ents.ByID(e.Vehicle); e.Vehicle != 0 && (v == nil || !slices.Contains(v.Riders, e.ID)) {
				b.t.Fatalf("step %d: %d rides %d, which does not know it: %v", step, e.ID, e.Vehicle, v)
			}
			for i, id := range e.Riders {
				if o := r.ents.ByID(id); o == nil || o.Vehicle != e.ID || slices.Contains(e.Riders[:i], id) {
					b.t.Fatalf("step %d: %d carries %v, but %d is %v", step, e.ID, e.Riders, id, o)
				}
			}
			above := e
			for range 100 {
				if above = r.ents.ByID(above.Vehicle); above == nil {
					break
				}
			}
			if above != nil {
				b.t.Fatalf("step %d: %d rides in a circle", step, e.ID)
			}
			if l := LivingOf(e); l != nil && !(l.Health >= 0 && l.Health <= float32(l.Value(b.known.maxHealth))) {
				b.t.Fatalf("step %d: %d has health %v", step, e.ID, l.Health)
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
		w.b, b.env.Loot = b, &testLoot{b: b}
		b.addLevel("minecraft:the_nether", 1)
		b.blocks.Fill(-22, 60, -22, 22, 62, 22, "stone")
		b.blocks.Fill(-22, 62, 0, 22, 62, 22, "water")
		for range 250 {
			name := []string{"lava", "water", "fire", "cobweb", "powder_snow", "cactus", "magma_block", "slime_block", "stone", "bubble_column"}[r.IntN(10)]
			b.blocks.Put(r.Int32N(44)-22, 62+r.Int32N(3), r.Int32N(44)-22, name)
		}
		for i := range 5 {
			b.join(fmt.Sprint(i), float64(i*4), 66, float64(i))
		}
		for step := range 150 {
			for range 3 {
				b.mischief(r)
			}
			if step%10 == 0 {
				b.Respawn(b.players[r.IntN(len(b.players))], Place{Level: b.level, Pos: geom.Vec3{X: 5, Y: 66}})
				b.pass(35) // long enough for a meal
			}
			b.pass(1)
			b.check(step)
		}
		if w.reels == 0 {
			t.Errorf("seed %d: nobody reels in", seed)
		}
	}
}
