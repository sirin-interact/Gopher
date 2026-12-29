package entities

import (
	"fmt"
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// bobberMeets writes down what bobbers run into, and may refuse it.
type bobberMeets struct {
	*hears
	met []Impact
	do  func(h *Impact) bool // nil for yes
}

func (x *bobberMeets) Striking(_ *entity.Entity, h *Impact) bool {
	x.met = append(x.met, *h)
	return x.do == nil || x.do(h)
}

// bobberFeels writes down which blocks were struck.
type bobberFeels struct {
	Feeling
	at []geom.BlockPos
	by *entity.Entity
}

func (*bobberFeels) Reacts(registry.ID) (inside, under, hit bool) { return }
func (*bobberFeels) Listens(*tick.Level) bool                     { return false }
func (x *bobberFeels) Strike(_ *tick.Level, at geom.BlockPos, _ geom.Face, _ geom.Vec3, by *entity.Entity) {
	x.at, x.by = append(x.at, at), by
}

// bobberShore is a pond without water.
func bobberShore(t *testing.T, version string) (*lab, *bobberMeets, *Player) {
	t.Helper()
	b, x, p, _ := pond(t, version)
	b.blocks.Fill(-20, 60, -20, 20, 63, 40, "stone")
	meets := &bobberMeets{hears: x}
	b.env.Listener = meets
	return b, meets, p
}

// bobberAt casts and lets the bobber fly from a place to positive Z.
func bobberAt(b *lab, p *Player, from geom.Vec3) (*entity.Entity, *Bobber) {
	b.t.Helper()
	equal(b.t, "casts", b.UseItem(p, false), true)
	e, h := b.bobber(p)
	b.Move(e, Place{Level: b.level, Pos: from})
	b.SetVelocity(e, geom.Vec3{Z: 1})
	return e, h
}

// bobberTo lets a bobber fly at something from one block in front of it.
func bobberTo(b *lab, p *Player, o *entity.Entity) (*entity.Entity, *Bobber) {
	b.t.Helper()
	box := o.Body.Box()
	e, h := bobberAt(b, p, geom.Vec3{X: (box.Min.X + box.Max.X) / 2, Y: (box.Min.Y + box.Max.Y) / 2, Z: box.Min.Z - 1})
	b.pass(2)
	return e, h
}

func (b *lab) bobberHooks(e *entity.Entity) int32 {
	id, _ := e.Meta[b.Types.Slot("FishingHook", "DATA_HOOKED_ENTITY")].(int32)
	return id
}

func TestBobbersFly(t *testing.T) {
	b, _, p := bobberShore(t, "")
	from := geom.Vec3{X: 0.5, Y: 70, Z: 4.5}
	e, _ := bobberAt(b, p, from)
	b.pass(1)
	near(t, "way ahead", e.Body.Pos.Z-from.Z, 1)
	near(t, "way down", e.Body.Pos.Y-from.Y, -0.03)
	near(t, "speed ahead", e.Body.Vel.Z, 0.92)
	near(t, "speed down", e.Body.Vel.Y, -0.03*0.92)
	e.Set(b.known.noGravity, true)
	b.SetVelocity(e, geom.Vec3{Z: 1})
	b.pass(5)
	near(t, "way down without weight", e.Body.Pos.Y-from.Y, -0.03)
}

func TestBobbersFloat(t *testing.T) {
	const surface = 64 - 1.0/9
	for _, version := range ponds {
		t.Run(version, func(t *testing.T) {
			b, _, p, _ := pond(t, version)
			b.UseItem(p, false)
			e, h := b.bobber(p)
			b.until("the bobber is in the water", 60, func() bool { return h.swims })
			b.pass(60)
			if d := surface - e.Body.Pos.Y; math.Abs(d-0.1) > 1e-3 {
				t.Errorf("it rests %v below the surface", d)
			}
			if d := flat(e, p.Entity); math.Abs(d-10.24) > 0.4 {
				t.Errorf("it rests %v blocks away", d)
			}
			slot := b.Types.Slot("FishingHook", "DATA_BITING")
			equal(t, "bites", e.Meta[slot], any(false))
			h.phase, h.left = biting, 1000
			b.pass(60)
			if d := surface - e.Body.Pos.Y; math.Abs(d-0.5) > 1e-3 {
				t.Errorf("with a fish it rests %v below the surface", d)
			}
			equal(t, "bites with a fish", e.Meta[slot], any(true))
			equal(t, "hooks", b.bobberHooks(e), 0)
		})
	}
}

func TestBobbersDrift(t *testing.T) {
	b, _, p := bobberShore(t, "")
	for i := range int32(7) {
		b.blocks.Fill(-3, 64, 5+i, 3, 64, 5+i, fmt.Sprintf("water[level=%d]", i+1))
	}
	e, _ := bobberAt(b, p, geom.Vec3{X: 0.5, Y: 64.5, Z: 5.5})
	b.SetVelocity(e, geom.Vec3{})
	b.pass(60)
	if e.Body.Pos.Z < 8 {
		t.Errorf("the current only took it to %v", e.Body.Pos)
	}
}

func TestBobbersStopAtWalls(t *testing.T) {
	const wall = 9
	b, x, p := bobberShore(t, "")
	b.blocks.Fill(-40, 64, wall, 40, 75, wall, "stone")
	for i := range 400 {
		z := wall - 0.3 - float64(i)*0.013
		b.setPlace(p.Entity, geom.Vec3{X: 0.5, Y: 64, Z: z}, geom.Rot{Yaw: float32(i%41 - 20), Pitch: float32(i%60 - 30)})
		b.level.Ents.(*entity.Index).Moved(p.Entity)
		b.pass(1)
		x.met = nil
		equal(t, "casts", b.UseItem(p, false), true)
		e, h := b.bobber(p)
		for range 60 {
			want, flies := len(x.met), !e.Body.OnGround
			b.pass(1)
			if flies && e.Body.Vel == (geom.Vec3{}) {
				want++
			}
			if len(x.met) != want {
				t.Fatalf("cast %d, %v from the wall, at %v: %d strikes, want %d", i, wall-z, e.Body.Pos, len(x.met), want)
			}
		}
		struck := map[geom.BlockPos]bool{}
		for _, m := range x.met {
			struck[m.Block] = true
		}
		if !alive(e) || e.Body.Pos.Z > wall || !h.lies(&e.Body) || len(struck) == 0 || len(struck) != len(x.met) {
			t.Fatalf("cast %d, %v from the wall, strikes %+v: %+v", i, wall-z, x.met, e.Body)
		}
		b.UseItem(p, false)
	}
}

func TestBobbersStrikeBlocks(t *testing.T) {
	for _, refuses := range []bool{false, true} {
		b, x, p := bobberShore(t, "")
		x.do = func(*Impact) bool { return !refuses }
		feels := &bobberFeels{}
		b.SetFeeling(feels)
		b.blocks.Fill(-3, 64, 8, 3, 70, 8, "stone")
		e, h := bobberAt(b, p, geom.Vec3{X: 0.5, Y: 66.5, Z: 6.5})
		b.pass(100)
		equal(t, "lies", h.lies(&e.Body), true)
		equal(t, "questions", len(x.met), 2)
		equal(t, "the wall", x.met[0].Block, geom.BlockPos{Y: 66, Z: 8})
		equal(t, "its side", x.met[0].Face, geom.North)
		equal(t, "the ground", x.met[1].Block, geom.BlockPos{Y: 63, Z: 7})
		if refuses {
			equal(t, "refused strikes", len(feels.at), 0)
			continue
		}
		equal(t, "strikes", len(feels.at), 2)
		equal(t, "struck", feels.at[0], x.met[0].Block)
		equal(t, "struck by", feels.by, e)

		x.do = func(*Impact) bool { b.exit(e, entity.Discarded); return true }
		h.meets = true
		b.tend(b.level, e.ID)
		equal(t, "strikes of a bobber that is gone", len(feels.at), 2)
	}
}

func TestBobbersHookTheFirst(t *testing.T) {
	for _, first := range []float64{8.5, 6.5} {
		b, _, p := bobberShore(t, "")
		near, far := b.cow(0.5, 64, first), b.cow(0.5, 64, 15-first)
		if first > 8 {
			near = far
		}
		e, h := bobberAt(b, p, geom.Vec3{X: 0.5, Y: 65, Z: 4.5})
		b.SetVelocity(e, geom.Vec3{Z: 5})
		b.pass(1)
		equal(t, "hooks", h.on, near.ID)

		b.exit(e, entity.Discarded)
		b.pass(1)
		b.blocks.Fill(-3, 64, 5, 3, 70, 5, "stone")
		e, h = bobberAt(b, p, geom.Vec3{X: 0.5, Y: 65, Z: 4.5})
		b.SetVelocity(e, geom.Vec3{Z: 5})
		b.pass(20)
		equal(t, "hooks through a wall", h.on, 0)
	}
}

func TestWhatBobbersHook(t *testing.T) {
	kinds := map[string]bool{
		"cow": true, "zombie": true, "shulker": true, "squid": true, "item": true,
		"oak_boat": true, "oak_chest_boat": true, "bamboo_raft": true, "minecart": true, "hopper_minecart": true, "tnt_minecart": true,
		"end_crystal": true, "cushion": true, "tnt": true, "falling_block": true,
		"fireball": true, "small_fireball": true, "dragon_fireball": true, "wither_skull": true, "wind_charge": true, "shulker_bullet": true,

		"arrow": false, "trident": false, "snowball": false, "egg": false, "firework_rocket": false, "eye_of_ender": false, "fishing_bobber": false,
		"experience_orb": false, "area_effect_cloud": false, "evoker_fangs": false, "marker": false, "interaction": false, "text_display": false,
	}
	for _, version := range ponds {
		t.Run(version, func(t *testing.T) {
			for name, hooks := range kinds {
				b, x, p := bobberShore(t, version)
				if b.Types.ID(key.MC(name)) == registry.None {
					if version != "" && (name != "cushion" || version >= "26.3") {
						t.Errorf("no type %s", name)
					}
					continue
				}
				stone := b.env.Items.Encode(b.stack("stone", 1))
				o, err := b.Load(nbt.NewCompound().Put("id", "minecraft:"+name).Put("Pos", doubles(geom.Vec3{X: 0.5, Y: 66, Z: 5.5})).Put("Item", stone).Put("PickupDelay", int16(1000)))
				if err != nil {
					t.Fatal(err)
				}
				if err := b.Enter(o, b.level); err != nil {
					t.Fatal(err)
				}
				e, h := bobberTo(b, p, o)
				want := int32(0)
				if hooks {
					want = int32(o.ID) + 1
				}
				equal(t, name+" is there", alive(o), true)
				equal(t, name+" hangs on it", h.on == o.ID, hooks)
				equal(t, name+" for the clients", b.bobberHooks(e), want)
				equal(t, name+" was asked for", len(x.met) > 0 && x.met[0].Entity == o, hooks)
			}
		})
	}
}

func TestBobbersSpareTheirOwner(t *testing.T) {
	b, _, p := bobberShore(t, "")
	q, _ := b.join("Bela", 2.5, 64, 6.5)
	boat, cow := b.launch("oak_boat", 0.5, 64, 6.5), b.cow(-3.5, 64, 6.5)
	throw := func(who string, o *entity.Entity, hooks bool) {
		t.Helper()
		e, h := bobberTo(b, p, o)
		equal(t, who, h.on == o.ID, hooks)
		b.exit(e, entity.Discarded)
		b.pass(1)
	}
	throw("a player", q.Entity, true)
	throw("a boat", boat, true)
	throw("a cow", cow, true)
	throw("oneself", p.Entity, false)
	b.Ride(q.Entity, boat)
	throw("somebody in a boat", q.Entity, true)
	b.Ride(p.Entity, boat)
	b.Ride(cow, p.Entity)
	b.pass(1)
	equal(t, "riders of the boat", len(boat.Riders), 2)
	equal(t, "riders of the owner", len(p.Riders), 1)
	throw("oneself in a boat", p.Entity, false)
	throw("the own boat", boat, false)
	throw("somebody in the own boat", q.Entity, false)
	throw("what rides on the owner", cow, false)
	b.SetMode(q, Spectator)
	throw("a spectator", q.Entity, false)
}

func TestRefusedBobbersFlyOn(t *testing.T) {
	for i := range 40 {
		b, x, p := bobberShore(t, "")
		x.do = func(h *Impact) bool { return h.Entity == nil }
		b.blocks.Fill(-3, 64, 9, 3, 70, 9, "stone")
		first, second := b.frame(t, "item_frame", geom.BlockPos{Y: 66, Z: 8}, geom.North), b.cow(0.5, 65.5, 7.5)
		second.Set(b.known.noGravity, true)
		e, h := bobberAt(b, p, geom.Vec3{X: 0.5, Y: 66.6, Z: 4.5 + float64(i)/40})
		b.pass(60)
		asked := map[*entity.Entity]int{}
		wall := 0
		for _, m := range x.met {
			if m.Entity != nil {
				asked[m.Entity]++
			} else if m.Block.Z == 9 {
				wall++
			}
		}
		if len(asked) != 2 || asked[first] != 1 || asked[second] != 1 || wall != 1 {
			t.Errorf("throw %d: asked for %v, the wall %d times", i, asked, wall)
		}
		equal(t, "hangs on", h.on, 0)
		equal(t, "for the clients", b.bobberHooks(e), 0)
		equal(t, "lies", h.lies(&e.Body), true)
	}
}

func TestBobbersFollowAndFall(t *testing.T) {
	for name, let := range map[string]func(b *lab, q *Player){
		"dies":      func(b *lab, q *Player) { b.Kill(q.Entity) },
		"leaves":    func(b *lab, q *Player) { b.Leave(q) },
		"spectator": func(b *lab, q *Player) { b.SetMode(q, Spectator) },
		"other level": func(b *lab, q *Player) {
			b.Move(q.Entity, Place{Level: b.addLevel("minecraft:the_nether", 1), Pos: geom.Vec3{Y: 70}})
		},
	} {
		b, _, p := bobberShore(t, "")
		q, _ := b.join("Bela", 0.5, 64, 6.5)
		e, h := bobberTo(b, p, q.Entity)
		equal(t, name+": hangs on", h.on, q.ID)
		for range 10 {
			b.Walk(q, plus(q.Body.Pos, geom.Vec3{X: 0.2}), true)
			b.pass(1)
			equal(t, name+": place", e.Body.Pos, plus(q.Body.Pos, geom.Vec3{Y: float64(q.Body.Size.Height) * bobberSeat}))
		}
		let(b, q)
		b.pass(1)
		equal(t, name+": is there", alive(e), true)
		equal(t, name+": hangs on nothing", h.on, 0)
		equal(t, name+": for the clients", b.bobberHooks(e), 0)
		b.pass(20)
		equal(t, name+": height", e.Body.Pos.Y, 64)
		equal(t, name+": lies", h.lies(&e.Body), true)
	}
}

func TestBobbersFollowBeings(t *testing.T) {
	b, _, p := bobberShore(t, "")
	cow := b.cow(0.5, 64, 6.5)
	e, h := bobberTo(b, p, cow)
	from := cow.Body.Pos
	for range 20 {
		b.SetVelocity(cow, geom.Vec3{X: 0.2})
		was := cow.Body.Pos
		b.pass(1)
		equal(t, "place", e.Body.Pos, plus(was, geom.Vec3{Y: float64(cow.Body.Size.Height) * bobberSeat}))
	}
	if cow.Body.Pos.X < from.X+1 {
		t.Errorf("the cow only got to %v", cow.Body.Pos)
	}
	b.Kill(cow)
	b.pass(20)
	equal(t, "hangs on a dead cow", h.on, 0)
	equal(t, "lies", h.lies(&e.Body), true)
}

// TestBobbersMissWhatIsGone lets a listener take away what a bobber has just met.
func TestBobbersMissWhatIsGone(t *testing.T) {
	for name, do := range map[string]func(b *lab, o *entity.Entity){
		"removed": func(b *lab, o *entity.Entity) { b.exit(o, entity.Discarded) },
		"other level": func(b *lab, o *entity.Entity) {
			b.Move(o, Place{Level: b.addLevel("minecraft:the_nether", 1), Pos: geom.Vec3{Y: 70}})
		},
	} {
		b, x, p := bobberShore(t, "")
		x.do = func(h *Impact) bool {
			if h.Entity != nil {
				do(b, h.Entity)
			}
			return true
		}
		cow := b.cow(0.5, 64, 6.5)
		e, h := bobberAt(b, p, geom.Vec3{X: 0.5, Y: 65, Z: 4.5})
		b.until("it meets the cow", 5, func() bool { return len(x.met) > 0 })
		h.met, h.meets = impact{other: cow.ID}, true
		b.tend(b.level, e.ID)
		equal(t, name+": questions", len(x.met), 1)
		equal(t, name+": hangs on", h.on, 0)
		equal(t, name+": for the clients", b.bobberHooks(e), 0)
		b.pass(30)
		equal(t, name+": lies", h.lies(&e.Body), true)
	}
}

func TestBobbersInWaterHookNothing(t *testing.T) {
	b, _, p, _ := pond(t, "")
	cow := b.cow(0.5, 62.5, 10.5)
	e, h := bobberAt(b, p, geom.Vec3{X: 0.5, Y: 63.2, Z: 9.6})
	b.pass(1)
	equal(t, "hooks when it falls in", h.on, cow.ID)
	b.exit(e, entity.Discarded)
	e, h = bobberAt(b, p, geom.Vec3{X: 0.5, Y: 63.2, Z: 5.5})
	b.pass(1)
	equal(t, "swims", h.swims, true)
	b.SetVelocity(e, geom.Vec3{Z: 1})
	b.pass(20)
	equal(t, "hooks later", h.on, 0)
	if e.Body.Pos.Z < cow.Body.Pos.Z {
		t.Errorf("it only got to %v, the cow is at %v", e.Body.Pos, cow.Body.Pos)
	}
}

func TestBobbersDoNotLieForever(t *testing.T) {
	b, x, p := bobberShore(t, "")
	e, h := bobberAt(b, p, geom.Vec3{X: 0.5, Y: 64.2, Z: 5.5})
	b.until("it lies", 60, func() bool { return h.lain == 1 })
	b.pass(600)
	at := blockAt(e.Body.Pos)
	b.blocks.Fill(at.X-1, 63, at.Z-1, at.X+1, 63, at.Z+1, "air")
	b.until("it lies again", 60, func() bool { return h.lain == 1 })
	near(t, "height", e.Body.Pos.Y, 63)
	b.pass(1198)
	equal(t, "is there after 1199 ticks", alive(e), true)
	b.pass(1)
	equal(t, "removed after 1200 ticks", e.Removed, entity.Discarded)
	equal(t, "questions", len(x.states), 1)

	b, _, p, _ = pond(t, "")
	b.UseItem(p, false)
	e, h = b.bobber(p)
	b.pass(1300)
	equal(t, "floats", alive(e) && h.swims && h.lain == 0, true)
}

func TestBobbersWaitForChunks(t *testing.T) {
	for _, name := range []string{"air", "water"} {
		b, _, p := bobberShore(t, "")
		b.blocks.Fill(-3, 64, 12, 3, 67, 20, name)
		b.blocks.Radius = 1 // chunks, so the last blocks are at 15
		from, speed := geom.Vec3{X: 0.5, Y: 66, Z: 15.8}, geom.Vec3{Z: 1}
		e, h := bobberAt(b, p, from)
		b.pass(5)
		equal(t, name+": place", e.Body.Pos, from)
		equal(t, name+": speed", e.Body.Vel, speed)
		b.blocks.Radius = 8
		b.pass(1)
		want, swims := 0.92, false
		if name == "water" {
			want, swims = 0.3*0.9, true
		}
		near(t, name+": speed afterwards", e.Body.Vel.Z, want)
		equal(t, name+": swims", h.swims, swims)
	}
}

func TestBobbersAreNotSaved(t *testing.T) {
	for _, version := range ponds {
		t.Run(version, func(t *testing.T) {
			b, _, p, _ := pond(t, version)
			b.UseItem(p, false)
			e, h := b.bobber(p)
			b.until("the bobber is in the water", 60, func() bool { return h.swims })
			equal(t, "saved", len(b.SaveChunk(b.level, entity.ChunkAt(e.Body.Pos))), 0)
			if err := b.Rewrite(e, b.Save(e).Put("BukkitValues", nbt.NewCompound().Put("a", int32(1)))); err != nil {
				t.Fatal(err)
			}
			equal(t, "logic", e.Logic, any(h))
			SetFleeting(e, false) // a plugin may ask for that
			equal(t, "saved afterwards", len(b.SaveChunk(b.level, entity.ChunkAt(e.Body.Pos))), 0)
			equal(t, "owner for the clients", b.Data(e), int32(p.ID))
			h.phase, h.left = coming, 1
			b.until("it bites", 5, func() bool { return h.phase == biting })
		})
	}
}

func TestBobbersDoNotAllocate(t *testing.T) {
	b, _, p, _ := pond(t, "")
	b.blocks.Fill(-20, 63, 20, 20, 63, 30, "stone")
	cow := b.cow(0.5, 64, 22.5)
	b.UseItem(p, false)
	e, h := b.bobber(p)
	w := &b.workers[0]
	w.enter(b.Entities, b.rooms[0])
	var dst []tick.Intent
	for name, c := range map[string]struct {
		at    geom.Vec3
		on    entity.ID
		phase phase
		quiet bool // nobody sees the water move
	}{
		"waits": {at: geom.Vec3{X: 0.5, Y: 63.7, Z: 8.5}}, "comes": {at: geom.Vec3{X: 0.5, Y: 63.7, Z: 8.5}, phase: coming},
		"bites": {at: geom.Vec3{X: 0.5, Y: 63.3, Z: 8.5}, phase: biting, quiet: true}, "lies": {at: geom.Vec3{X: 0.5, Y: 64, Z: 25.5}, quiet: true},
		"hangs": {at: geom.Vec3{X: 0.5, Y: 64, Z: 25.5}, on: cow.ID, quiet: true},
	} {
		b.Move(e, Place{Level: b.level, Pos: c.at})
		b.SetVelocity(e, geom.Vec3{})
		h.on, h.nibble = c.on, nibble{phase: c.phase, left: 1 << 30}
		round := func() {
			dst = h.act(w, e, dst[:0])
			b.settle(e)
			if c.quiet {
				h.lain = 0
				b.tend(b.level, e.ID)
			}
		}
		for range 5 {
			round()
		}
		if n := testing.AllocsPerRun(5, func() {
			for range 100 {
				round()
			}
		}); n != 0 {
			t.Errorf("%s: %v allocations in 100 ticks", name, n)
		}
		equal(t, name+": hangs on", h.on, c.on)
	}
}
