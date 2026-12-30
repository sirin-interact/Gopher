package entities

import (
	"fmt"
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// called puts a trident into the world that has hit something and that its owner has enchanted.
func (b *lab) called(by *entity.Entity, at geom.Vec3, loyalty int32, who Pickup) (*entity.Entity, *Projectile) {
	b.t.Helper()
	e := b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:trident"), By: by, Item: b.stack("trident", 1), At: at, Pickup: who})
	x := e.Logic.(*Projectile)
	e.Body.Vel, e.Next.Vel = geom.Vec3{}, geom.Vec3{}
	x.loyalty, x.dealt = loyalty, true
	return e, x
}

// eyesAt is a place for somebody whose eyes are at another one.
func (b *lab) eyesAt(kind string, at geom.Vec3) geom.Vec3 {
	_, eyes := b.Types.Size(b.Types.ID(key.MC(kind)), 0, false)
	at.Y -= float64(eyes)
	return at
}

func TestLoyalTridentsFlyBack(t *testing.T) {
	// Blocks that they get closer in each tick, the way the official server moves them.
	for loyalty, want := range map[int32][]float64{
		1: {.05, .097025, .141252, .182848, .221968, .258761, .293364, .32591, .356518, .385305, .412379},
		2: {.1, .19405, .282504, .365695, .443936, .517522, .58673, .651819, .713036, .77061, .824759},
	} {
		b := newMeadow(t, nil)
		at := b.eyesAt("player", geom.Vec3{X: 30.5, Y: 66, Z: 0.5})
		p, _ := b.join("Anna", at.X, at.Y, at.Z)
		b.place(2, 64, -1, 4, 68, 1, "stone")
		e, _ := b.called(p.Entity, geom.Vec3{X: 0.5, Y: 66, Z: 0.5}, loyalty, Anybody)
		for i, far := range want {
			was := e.Body.Pos.X
			b.pass(1)
			near(t, fmt.Sprintf("way in tick %d with loyalty %d", i, loyalty), e.Body.Pos.X-was, far)
		}
		if yaw := e.Body.Rot.Yaw; math.Abs(float64(yaw)+90) > 10 {
			t.Errorf("it looks to %v on its way east, and not back", yaw)
		}
		equal(t, "clients let it fly through blocks", e.Flag(b.known.arrowFlags, arrowFree), true)
		heard := b.soundsOf("item.trident.return")
		if len(heard) != 1 || heard[0].Volume != 10 || heard[0].Pitch != 1 || heard[0].Source != sourceNeutral {
			t.Errorf("one hears %+v", heard)
		}
		b.until("somebody has it", 100, func() bool { return !alive(e) })
		equal(t, "inventory", p.Inventory.Get(p.Held).Count, 1)
	}
}

func TestLoyalTridentsNeedSomebodyToCatchThem(t *testing.T) {
	for _, c := range []struct {
		name string
		who  Pickup
		end  func(b *lab, e *entity.Entity)
		item bool
	}{
		{"of the dead", Anybody, func(b *lab, e *entity.Entity) { b.SetHealth(e, 0) }, true},
		{"of the dead in creative mode", CreativeOnly, func(b *lab, e *entity.Entity) { b.SetHealth(e, 0) }, false},
		{"of dead drowned", Nobody, func(b *lab, e *entity.Entity) { b.SetHealth(e, 0) }, false},
		{"of spectators", Anybody, func(b *lab, e *entity.Entity) { e.Logic.(*Player).Mode = Spectator }, true},
		{"of spectators from creative mode", CreativeOnly, func(b *lab, e *entity.Entity) { e.Logic.(*Player).Mode = Spectator }, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := newMeadow(t, nil)
			p, _ := b.join("Anna", 30.5, 64, 0.5)
			e, _ := b.called(p.Entity, geom.Vec3{X: 0.5, Y: 70, Z: 0.5}, 1, c.who)
			b.pass(5)
			equal(t, "it is on its way", alive(e) && e.Body.Pos.X > 1, true)
			at := e.Body.Pos
			c.end(b, p.Entity)
			b.pass(1)
			equal(t, "it flies on", alive(e), false)
			list := b.of("item")
			if equal(t, "items", len(list), map[bool]int{true: 1}[c.item]); !c.item || len(list) == 0 {
				return
			}
			it := list[0]
			equal(t, "what falls", it.Logic.(*Item).Stack, b.stack("trident", 1))
			near(t, "height", it.Body.Pos.Y, at.Y+0.1)
			if v := it.Body.Vel; v.Y != 0.2 || math.Abs(v.X) > 0.1 || math.Abs(v.Z) > 0.1 {
				t.Errorf("it falls with %v", v)
			}
		})
	}
}

// grip counts what entities leave, and holds it back if it is tight.
type grip struct {
	Quiet
	asked int
	tight bool
}

func (g *grip) Shedding(e, _ *entity.Entity) bool {
	if _, ok := e.Logic.(*Projectile); ok {
		g.asked++
	}
	return !g.tight
}

func TestPluginsKeepLoyalTridentsFromDropping(t *testing.T) {
	for _, tight := range []bool{false, true} {
		b, g := newMeadow(t, nil), &grip{tight: tight}
		b.env.Listener = g
		p, _ := b.join("Anna", 30.5, 64, 0.5)
		e, _ := b.called(p.Entity, geom.Vec3{X: 0.5, Y: 70, Z: 0.5}, 1, Anybody)
		b.pass(5)
		p.Mode = Spectator
		b.pass(1)
		equal(t, "it flies on", alive(e), false)
		equal(t, "questions", g.asked, 1)
		equal(t, fmt.Sprintf("items, refused %v", tight), len(b.of("item")), map[bool]int{false: 1}[tight])
	}
}

func TestLoyalTridentsVanishAtMobs(t *testing.T) {
	for name, width := range map[string]float64{"zombie": .6, "cow": .9} {
		for _, gap := range []float64{-0.01, 0.01} {
			b := newMeadow(t, nil)
			o, m := b.put(name, 0.5, 64, 0.5)
			b.LivingStill(o)
			at := o.Body.Pos
			at.Y += float64(m.eyes) + width + 1 + gap
			e, _ := b.called(o, at, 1, Anybody)
			b.pass(1)
			equal(t, fmt.Sprintf("a trident %v from the reach of a %s is still there", gap, name), alive(e), gap > 0)
			b.pass(40)
			equal(t, "it is there later", alive(e), false)
			equal(t, "items", len(b.of("item")), 0)
		}
	}
}

func TestLoyalTridentsWaitForTheirOwner(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 20.5, 64, 0.5)
	nether := b.addLevel("minecraft:the_nether", 1)
	b.rooms[0].set.TridentLife, b.rooms[0].set.FreeArrowLife = 30, 30
	mine, x := b.called(p.Entity, geom.Vec3{X: 0.5, Y: 64.5, Z: 0.5}, 1, Anybody)
	free, _ := b.called(p.Entity, geom.Vec3{X: 0.5, Y: 64.5, Z: 4.5}, 1, CreativeOnly)
	plain, _ := b.called(p.Entity, geom.Vec3{X: 0.5, Y: 64.5, Z: 8.5}, 0, Anybody)
	b.Move(p.Entity, Place{Level: nether, Pos: geom.Vec3{X: -20, Y: 64, Z: 0.5}})
	b.pass(60)
	// It flies to where its owner is in the other world.
	if !alive(mine) || between(mine.Body.Pos, geom.Vec3{X: -20, Y: 65.6, Z: 0.5}) > 12*12 {
		t.Errorf("the trident is at %v", mine.Body.Pos)
	}
	equal(t, "age", x.life, 0)
	equal(t, "one without loyalty lies there", alive(plain), false)
	equal(t, "one from creative mode is in the air", alive(free), true)
	b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 20.5, Y: 64, Z: 0.5}})
	b.until("it comes back", 200, func() bool { return p.Inventory.Get(p.Held).Count == 1 })
}

// The owner may be at a place in another world that nobody has loaded in this one.
func TestLoyalTridentsStayInTheirChunks(t *testing.T) {
	b := newMeadow(t, nil)
	nether := b.addLevel("minecraft:the_nether", 1)
	o, _ := b.put("cow", 0.5, 64, 0.5)
	b.LivingStill(o)
	if o = b.Move(o, Place{Level: nether, Pos: geom.Vec3{X: 1000, Y: 64, Z: 0.5}}); o == nil {
		t.Fatal("the cow is lost")
	}
	e, x := b.called(o, geom.Vec3{X: 100.5, Y: 64.5, Z: 0.5}, 3, Anybody)
	b.pass(60)
	equal(t, "it is on its way", x.returning, true)
	if _, ok := b.blocks.Get(blockAt(e.Body.Pos)); !ok || !alive(e) || e.Body.Pos.X < 110 {
		t.Errorf("it is at %v", e.Body.Pos)
	}
}

func TestLoyalTridentsStayYoung(t *testing.T) {
	for who, stays := range map[Pickup]bool{Anybody: true, CreativeOnly: false, Nobody: false} {
		b := newMeadow(t, nil)
		b.rooms[0].set.TridentLife, b.rooms[0].set.FreeArrowLife, b.rooms[0].set.MobArrows = 30, 30, 30
		e, x := b.called(nil, geom.Vec3{X: 0.5, Y: 64.5, Z: 0.5}, 1, who)
		b.pass(80)
		equal(t, fmt.Sprintf("a trident of nobody for %v is there", who), alive(e), stays)
		equal(t, "it lies in the ground", x.stuck && !x.returning, true)
	}
}

func TestLoyalTridentsFloatWithoutTheirOwner(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 30.5, 64, 0.5)
	e, x := b.called(p.Entity, geom.Vec3{X: 0.5, Y: 65.6, Z: 0.5}, 1, Anybody)
	b.pass(6)
	b.place(2, 64, -1, 6, 68, 1, "stone")
	at, v := e.Body.Pos, e.Body.Vel
	b.Leave(p)
	b.pass(1)
	near(t, "way", e.Body.Pos.X-at.X, v.X)
	near(t, "speed", e.Body.Vel.X, v.X*0.99)
	b.pass(40)
	equal(t, "it is on its way", alive(e) && x.returning, true)
	if math.Abs(e.Body.Pos.Y-at.Y) > .1 {
		t.Errorf("it is at %v, and was at %v", e.Body.Pos, at)
	}
	if x := e.Body.Pos.X; x < 6 {
		t.Errorf("it is stopped at %v", x)
	}
}

func TestLoyalTridentsRestInABlock(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 9.5, 64, 0.5)
	e, x := b.called(p.Entity, geom.Vec3{X: 0.5, Y: 64.2, Z: 0.5}, 1, CreativeOnly)
	x.dealt, e.Body.Vel, e.Next.Vel = false, geom.Vec3{Y: -1}, geom.Vec3{Y: -1}
	b.until("it is stuck", 10, func() bool { return x.stuck })
	b.pass(restsFor + 1)
	_, stuck := StuckIn(e)
	equal(t, "it is still stuck", stuck, true)
	equal(t, "age", x.life, restsFor+1)
	b.pass(1)
	_, stuck = StuckIn(e)
	equal(t, "it returns", x.returning && !stuck, true)
	equal(t, "what is saved and shown", e.Meta[b.known.inGround], any(true))
}

func TestTridentsHurtNobodyAfterARest(t *testing.T) {
	for _, loyalty := range []int32{0, 1} {
		b := newMeadow(t, nil)
		e, x := b.called(nil, geom.Vec3{X: 0.5, Y: 64.2, Z: 0.5}, loyalty, Anybody)
		x.dealt, e.Body.Vel, e.Next.Vel = false, geom.Vec3{Y: -1}, geom.Vec3{Y: -1}
		b.until("it is stuck", 10, func() bool { return x.stuck })
		b.pass(restsFor + 1)
		equal(t, "it still hurts", x.dealt, false)
		b.pass(1)
		equal(t, "it hurts nobody any longer", x.dealt, true)
	}
}

func TestTridentsOfEveryVersion(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		spells, err := b.env.Loot.(*loot.Tables).Spells()
		if err != nil {
			t.Fatal(err)
		}
		b.env.Spells = spells
		enchanted := func(name string, level int32) item.Stack {
			st, err := b.env.Items.Decode(nbt.NewCompound().Put("id", "minecraft:trident").Put("count", int32(1)).
				Put("components", nbt.NewCompound().Put("minecraft:enchantments", nbt.NewCompound().Put(name, level))))
			if err != nil {
				t.Fatal(err)
			}
			return st
		}
		plain, loyal, tough := b.stack("trident", 1), enchanted("minecraft:loyalty", 3), enchanted("minecraft:unbreaking", 1)
		dull := b.env.Items.With(loyal, b.data.ID(components, glint), false)
		shiny := b.env.Items.With(plain, b.data.ID(components, glint), true)
		level, foil := b.Types.Slot(tridentClass, "ID_LOYALTY"), b.Types.Slot(tridentClass, "ID_FOIL")
		for _, c := range []struct {
			st      item.Stack
			loyalty int8
			glints  bool
		}{{plain, 0, false}, {loyal, 3, true}, {tough, 0, true}, {dull, 3, false}, {shiny, 0, true}} {
			e := b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:trident"), Item: c.st, Weapon: c.st, At: geom.Vec3{Y: 70}, Way: geom.Vec3{X: 1}, Force: 1, Pickup: Anybody})
			equal(t, "loyalty that clients see", e.Meta[level], any(c.loyalty))
			equal(t, "it glints", e.Meta[foil], any(c.glints))
		}
		// What counts is the trident itself, not what it was thrown with.
		saved := func(name string) *Projectile {
			return b.load(t, "trident", geom.Vec3{Y: 80}, name, b.env.Items.Encode(loyal)).Logic.(*Projectile)
		}
		equal(t, "loyalty of its item", saved("item").loyalty, 3)
		equal(t, "loyalty of its weapon", saved("weapon").loyalty, 0)
	})
}

// --- eggs ---------------------------------------------------------------------------------------------------------------

func TestEggsHatchTheirOwnChicks(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		look := b.data.ID(components, "minecraft:chicken/variant")
		for _, c := range []struct {
			name string
			egg  item.Stack
			want string
		}{
			{"egg", b.stack("egg", 1), "minecraft:temperate"},
			{"blue egg", b.stack("blue_egg", 1), "minecraft:cold"},
			{"brown egg", b.stack("brown_egg", 1), "minecraft:warm"},
			{"blue egg that says something else", b.env.Items.With(b.stack("blue_egg", 1), look, "minecraft:warm"), "minecraft:warm"},
			{"blue egg that says nothing", item.Stack{Item: b.stack("blue_egg", 1).Item, Count: 1, Patch: &item.Patch{Removed: []registry.ID{look}}}, "minecraft:temperate"},
			{"stone", b.stack("stone", 1), "minecraft:temperate"},
		} {
			for range 300 {
				e := b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:egg"), Item: c.egg, At: geom.Vec3{X: 0.5, Y: 70, Z: 0.5}})
				hatches(b.Entities, e, e.Logic.(*Projectile), nil)
				b.exit(e, entity.Discarded)
			}
			chicks := b.of("chicken")
			if len(chicks) < 10 {
				t.Fatalf("only %d chicks out of an %s", len(chicks), c.name)
			}
			for _, e := range chicks {
				m := e.Logic.(*Mob)
				look, _ := e.Extra.String("variant")
				equal(t, "chick of an "+c.name, look, c.want)
				voice, ok := e.Extra.String("sound_variant")
				equal(t, "voice", voice, map[bool]string{true: "minecraft:classic"}[b.data.Reg["minecraft:chicken_sound_variant"] != nil])
				equal(t, "it has a voice of its own", ok, b.data.Reg["minecraft:chicken_sound_variant"] != nil)
				equal(t, "it is young", m.Baby(), true)
				near(t, "it sees as far as any other", m.Value(b.known.followRange), 16)
				equal(t, "left-handed", e.Extra.Has("LeftHanded"), false)
				b.exit(e, entity.Discarded)
			}
		}
	})
}

// --- honey --------------------------------------------------------------------------------------------------------------

func TestEverythingSlidesDownHoney(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.place(0, 64, 0, 0, 120, 0, "honey_block")
		for _, c := range []struct {
			name  string
			speed float64 // at the end of a tick, 0 for what does not slide
		}{
			{"arrow", -.176126}, {"spectral_arrow", -.176126}, {"trident", -.176126}, {"snowball", -.155826}, {"egg", -.155826}, {"ender_pearl", -.155826}, {"experience_bottle", -.1274},
			{"splash_potion", -.1274}, {"small_fireball", -.1274}, {"fireball", -.1274}, {"wither_skull", -.1274}, {"wind_charge", -.1274}, {"armor_stand", -.1274},
			{"minecart", -.12103}, {"chest_minecart", -.12103}, {"oak_boat", -.1274}, {"oak_chest_boat", -.1274}, {"cow", -.1274}, {"item", -.124852}, {"llama_spit", 0}, {"eye_of_ender", 0},
		} {
			size, _ := b.Types.Size(b.Types.ID(key.MC(c.name)), 0, false)
			at := geom.Vec3{X: 1 + float64(size.Width)/2 - .03, Y: 115, Z: .5}
			more := []any{"Motion", doubles(geom.Vec3{Y: -1})}
			if c.name == "item" {
				more = append(more, "Item", b.env.Items.Encode(b.stack("stone", 1)))
			}
			e := b.load(t, c.name, at, more...)
			b.pass(12)
			if !alive(e) {
				t.Errorf("no %s any longer", c.name)
				continue
			}
			v, fell := e.Body.Vel.Y, at.Y-e.Body.Pos.Y
			if c.speed == 0 {
				equal(t, c.name+" falls freely", fell > 5, true)
			} else if math.Abs(v-c.speed) > 1e-6 || fell > 4 {
				t.Errorf("%s: speed %v after %v blocks, want %v", c.name, v, fell, c.speed)
			}
			if x, ok := e.Logic.(*Cart); ok && x.fallen > .2 {
				t.Errorf("%s: it has fallen %v blocks", c.name, x.fallen)
			}
			b.exit(e, entity.Discarded)
		}
	})
}

func TestSlidingIsHeard(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		const ticks = 2000
		for name, loud := range map[string]bool{"cow": true, "pig": false, "armor_stand": true, "minecart": true, "oak_boat": true, "tnt": true, "item": false, "arrow": false, "falling_block": false} {
			e := b.Types.New(b.NewID(), b.newUUID(), b.Types.ID(key.MC(name)))
			switch {
			case b.isMob(e.Type):
				m := &Mob{Living: newLiving(b.data, e.Type)}
				if m.Health = 1; !loud {
					m.Health = 0 // a dead one
				}
				e.Logic = m
			case name == "armor_stand":
				x := &Stand{Living: newLiving(b.data, e.Type)}
				x.Health = 1
				e.Logic = x
			case name == "minecart":
				e.Logic = &Cart{}
			case name == "oak_boat":
				e.Logic = &Boat{}
			}
			b.enter(e, b.level)
			b.audience.near, b.audience.watchers = nil, nil
			for range ticks {
				b.Skid(e)
			}
			for what, n := range map[string]int{"sounds": b.heard("minecraft:block.honey_block.slide"), "particles": b.shown("HONEY_SLIDE")} {
				if share := float64(n) / ticks; loud && math.Abs(share-.2) > .04 || !loud && n > 0 {
					t.Errorf("%s: %d %s in %d ticks", name, n, what, ticks)
				}
			}
			if m, ok := last[*out.Sound](b.audience.near); ok {
				equal(t, name+": source", m.Source, sourceNeutral)
			}
		}
	})
}
