package entities

import (
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

func (b *lab) mannequin(t *testing.T, at geom.Vec3, more ...any) (*entity.Entity, *Mannequin) {
	t.Helper()
	e := b.load(t, "mannequin", at, more...)
	x, ok := e.Logic.(*Mannequin)
	if !ok {
		t.Fatalf("a mannequin is %T", e.Logic)
	}
	return e, x
}

func layersOf(list ...any) *nbt.List { return nbt.NewList(nbt.String, list...) }

func TestMannequinsAreSaved(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		at := geom.Vec3{X: 0.5, Y: 64, Z: 0.5}
		e, _ := b.mannequin(t, at)
		saved := b.again(e)
		want := nbt.NewCompound().Put("pose", "standing").Put("main_hand", "right").Put("hidden_layers", nbt.NewList(nbt.String)).
			Put("profile", nbt.NewCompound()).PutBool("immovable", false).Put("Health", float32(20))
		for k, v := range want.All() {
			if got, _ := saved.Get(k); !nbt.Equal(got, v) {
				t.Errorf("%s of a new one is %s", k, nbt.Format(got))
			}
		}
		for _, k := range []string{"description", "hide_description"} {
			equal(t, k+" of a new one", saved.Has(k), false)
		}
		equal(t, "skin", e.Meta[b.known.skin].(int8), 127)
		equal(t, "health for clients", e.Meta[b.known.health].(float32), 20)

		for _, x := range []struct {
			key       string
			set, want any
		}{
			{"pose", "crouching", "crouching"}, {"pose", "sitting", "standing"}, {"pose", "dying", "standing"},
			{"main_hand", "left", "left"}, {"main_hand", "both", "right"},
			{"hidden_layers", layersOf("hat", "nose", "cape", "hat"), layersOf("cape", "hat")},
			{"profile", "Alex", nbt.NewCompound().Put("name", "Alex")},
			{"profile", nbt.NewCompound().Put("texture", "entity/player/slim/alex"), nbt.NewCompound().Put("texture", "minecraft:entity/player/slim/alex")},
			{"immovable", int8(1), int8(1)},
			{"description", nbt.NewCompound().Put("text", "a guard"), nbt.NewCompound().Put("text", "a guard")},
			{"description", nbt.NewCompound().Put("translate", "entity.minecraft.mannequin.label"), nil},
			{"hide_description", int8(1), int8(1)}, {"hide_description", int8(0), nil},
		} {
			e, _ := b.mannequin(t, at, x.key, x.set)
			if got, _ := b.again(e).Get(x.key); (got == nil) != (x.want == nil) || got != nil && !nbt.Equal(got, x.want) {
				t.Errorf("%s %s is saved as %s", x.key, nbt.Format(x.set), nbt.Format(got))
			}
		}

		e, x := b.mannequin(t, at, "pose", "swimming", "main_hand", "left", "hidden_layers", layersOf("hat"), "hide_description", int8(1), "Health", float32(7),
			"equipment", nbt.NewCompound().Put("head", b.env.Items.Encode(b.stack("stone", 1))).Put("mainhand", b.env.Items.Encode(b.stack("diamond_sword", 1))))
		equal(t, "pose", e.Body.Pose, b.Types.Pose("swimming"))
		equal(t, "height", e.Body.Size.Height, 0.6)
		equal(t, "layers", e.Meta[b.known.skin].(int8), 63)
		equal(t, "hand", e.Meta[b.known.mainHand].(uint8), leftHand)
		equal(t, "health", x.Health, 7)
		equal(t, "head", b.data.Items[x.Gear[Head].Item].Key, "minecraft:stone")
		if v, ok := e.Meta[b.mannequins.description].(*text.Text); !ok || v != nil {
			t.Errorf("clients see %v below the name", v)
		}
		if err := b.Rewrite(e, b.Save(e).Put("pose", "standing").Put("Health", float32(9))); err != nil {
			t.Fatal(err)
		}
		equal(t, "pose after /data", e.Body.Pose, b.known.standing)
		equal(t, "health after /data", LivingOf(e).Health, 9)
		b.pass(5)
		equal(t, "height after /data", e.Body.Size.Height, 1.8)
	})
}

func TestPluginsDressMannequins(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		e, _ := b.mannequin(t, geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
		show := func(slot entity.Slot, v any) {
			if !b.Show(e, slot, v) {
				e.Replace(slot, v)
				b.Paint(e, slot, v)
			}
		}
		show(b.mannequins.profile, nbt.NewCompound().Put("name", "Steve"))
		show(b.mannequins.immovable, true)
		show(b.mannequins.description, nil)
		show(b.known.pose, b.Types.Pose("sleeping"))
		show(b.known.skin, int8(0))
		saved := b.again(e)
		profile, _ := saved.Compound("profile")
		name, _ := profile.String("name")
		pose, _ := saved.String("pose")
		fixed, _ := saved.Bool("immovable")
		hides, _ := saved.Bool("hide_description")
		layers, _ := saved.List("hidden_layers")
		if name != "Steve" || pose != "sleeping" || !fixed || !hides || layers.Len() != 7 {
			t.Errorf("saved as %s", nbt.Format(saved))
		}
		show(b.mannequins.description, &text.Text{Value: "a guard"})
		if saved := b.again(e); saved.Has("hide_description") || !saved.Has("description") {
			t.Errorf("with a description it is saved as %s", nbt.Format(saved))
		}
	})
}

func TestMannequinsLiveLikeMobs(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.blocks.Fill(-30, 60, -30, 30, 63, 30, "stone")
		for _, x := range []struct {
			height, left float64
			big          int
		}{{3, 20, 0}, {5, 18, 0}, {7, 16, 0}, {10, 13, 1}} {
			b.quiet()
			e, l := b.mannequin(t, geom.Vec3{X: 0.5, Y: 64 + x.height, Z: 0.5})
			b.pass(30)
			equal(t, "y", e.Body.Pos.Y, 64)
			equal(t, "health after a fall", float64(l.Health), x.left)
			equal(t, "heavy falls", b.heard("minecraft:entity.generic.big_fall"), x.big)
			if x.left < 20 {
				equal(t, "light falls", b.heard("minecraft:entity.generic.small_fall"), 1-x.big)
				equal(t, "cries", b.heard("minecraft:entity.generic.hurt"), 1)
			}
			b.exit(e, entity.Discarded)
		}

		p, _ := b.join("Anna", 0.5, 64, 3.5)
		by := Source{Type: b.data.ID(damageTypes, "minecraft:player_attack"), By: p.Entity, Direct: p.Entity}
		e, l := b.mannequin(t, geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
		b.Hurt(e, by, 6)
		equal(t, "health after a hit", l.Health, 14)
		b.pass(200)
		equal(t, "health later", l.Health, 14)
		b.exit(e, entity.Discarded)

		gear := nbt.NewCompound()
		for slot, name := range map[string]string{"head": "diamond_helmet", "chest": "diamond_chestplate", "mainhand": "diamond"} {
			gear.Put(slot, b.env.Items.Encode(b.stack(name, 1)))
		}
		e, l = b.mannequin(t, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, "equipment", gear)
		b.pass(1)
		b.Hurt(e, by, 6)
		near(t, "health behind armor", float64(l.Health), 16.16)
		b.quiet()
		b.Hurt(e, by, 100)
		b.pass(1)
		equal(t, "dies", l.Dead(), true)
		equal(t, "last words", b.heard("minecraft:entity.generic.death"), 1)
		equal(t, "pose of a dying one", e.Body.Pose, b.known.dying)
		b.pass(18)
		equal(t, "still there", alive(e), true)
		b.pass(2)
		equal(t, "gone", alive(e), false)
		if items, points := b.things(); len(items) > 0 || points > 0 {
			t.Errorf("it leaves %v and %d points", items, points)
		}

		e, l = b.mannequin(t, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, "Invulnerable", int8(1))
		b.Hurt(e, b.Damage(inFire), 5)
		equal(t, "health of an invulnerable one", l.Health, 20)
	})
}

func TestImmovableMannequins(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		at, way := geom.Vec3{X: 0.5, Y: 70, Z: 0.5}, geom.Vec3{X: 0.4, Y: 0.1}
		e, x := b.mannequin(t, at, "immovable", int8(1), "Motion", doubles(way))
		b.pass(40)
		equal(t, "place", e.Body.Pos, at)
		equal(t, "speed", e.Body.Vel, way)
		b.Hurt(e, b.Damage(inFire), 5)
		equal(t, "health", x.Health, 15)
		b.pass(5)
		b.launch("oak_boat", 0.6, 70, 0.5)
		b.pass(5)
		equal(t, "vehicle", e.Vehicle, 0)
		if err := b.Rewrite(e, b.Save(e).Put("immovable", int8(0))); err != nil {
			t.Fatal(err)
		}
		b.pass(5)
		if e.Body.Pos == at {
			t.Error("it stays although it may move")
		}
	})
}

func TestCrowdsDoNotSpeedUpImmovableMannequins(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		at, way := geom.Vec3{X: 0.5, Y: 70, Z: 0.5}, geom.Vec3{X: 0.4, Y: 0.1}
		e, _ := b.mannequin(t, at, "immovable", int8(1), "Motion", doubles(way))
		b.mannequin(t, geom.Vec3{X: 0.6, Y: 70, Z: 0.5}, "immovable", int8(1))
		b.pass(100)
		equal(t, "speed next to another one", e.Body.Vel, way)
	})
}

// lifeline gives those who die a new state while plugins hear of it.
type lifeline struct {
	Quiet
	b *lab
}

func (x *lifeline) Dying(e *entity.Entity, _ *Death) bool {
	if err := x.b.Rewrite(e, x.b.Save(e).Put("Health", float32(12))); err != nil {
		x.b.t.Error(err)
	}
	return true
}

func TestPluginsReviveMannequins(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.blocks.Fill(-30, 60, -30, 30, 63, 30, "stone")
		b.env.Listener = &lifeline{b: b}
		e, _ := b.mannequin(t, geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
		b.pass(1)
		b.Hurt(e, b.Damage(inFire), 100)
		equal(t, "pose of a revived one", e.Body.Pose, b.known.standing)
		b.pass(30)
		equal(t, "it lives", alive(e), true)
		equal(t, "health of a revived one", LivingOf(e).Health, 12)
	})
}

func TestWhatHitsMannequins(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.blocks.Fill(-30, 60, -30, 30, 63, 30, "stone")
		e, x := b.mannequin(t, geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
		b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:arrow"), Item: b.stack("arrow", 1), At: geom.Vec3{X: -4, Y: 65, Z: 0.5}, Way: geom.Vec3{X: 1}, Force: 2})
		b.until("an arrow hits", 20, func() bool { return x.Health < 20 })
		if b.pass(3); e.Body.Pos.X <= 0.5 {
			t.Error("the arrow does not push it")
		}

		z, m := b.put("zoglin", 5.5, 64, 0.5)
		x.Health = 20
		b.until("a zoglin hits", 400, func() bool { return x.Health < 20 })
		b.exit(z, entity.Discarded)

		x.Health = 20
		z, m = b.put("vindicator", 5.5, 64, 0.5)
		b.pass(100)
		equal(t, "prey of a vindicator", m.mind.target, 0)
		b.exit(z, entity.Discarded)
		z = b.load(t, "vindicator", geom.Vec3{X: 5.5, Y: 64, Z: 0.5}, "Johnny", int8(1))
		b.until("Johnny hits", 400, func() bool { return x.Health < 20 })
		b.exit(z, entity.Discarded)
	})
}

func TestMannequinsRideBoats(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.blocks.Fill(-30, 60, -30, 30, 63, 30, "stone")
		e, _ := b.mannequin(t, geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
		boat := b.launch("oak_boat", 1.2, 64, 0.5)
		b.until("it sits in the boat", 40, func() bool { return e.Vehicle == boat.ID })
	})
}

// hearsBumps lets everything happen, but wants to hear what vehicles touch.
type hearsBumps struct {
	Quiet
	takes map[entity.ID]bool // by who was met
}

func (*hearsBumps) Wants() Frequent { return Bumps }

func (x *hearsBumps) Meeting(_, other *entity.Entity, takes, _ *bool) {
	x.takes[other.ID] = x.takes[other.ID] || *takes
}

func TestMannequinsRideWhilePluginsListen(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.blocks.Fill(-30, 60, -30, 30, 63, 30, "stone")
		x := &hearsBumps{takes: map[entity.ID]bool{}}
		b.env.Listener, b.Entities.hears = x, Bumps
		e, _ := b.mannequin(t, geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
		boat := b.launch("oak_boat", 1.2, 64, 0.5)
		for n := 0; n < 40 && e.Vehicle == 0; n++ {
			b.pass(1)
			b.tickVehicles(nil)
		}
		equal(t, "it sits in the boat", e.Vehicle, boat.ID)
		equal(t, "plugins hear that they touch", x.takes[e.ID], false)
	})
}

func TestDispensersDressMannequins(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		for name, slot := range map[string]int{"diamond_chestplate": int(Chest), "carved_pumpkin": int(Head), "elytra": int(Chest), "shield": int(OffHand), "zombie_head": int(Head), "iron_horse_armor": -1, "saddle": -1, "wolf_armor": -1, "diamond_sword": -1, "white_carpet": -1} {
			e, x := b.mannequin(t, geom.Vec3{X: 0.5, Y: 64, Z: 1.5})
			at := Dispenser{Level: b.level, At: geom.BlockPos{Y: 64}, Way: geom.South, Item: b.stack(name, 1), How: &registry.Dispense{}}
			equal(t, name+" is for it", b.Wearer(at) == e, slot >= 0)
			_, ok := b.dispense("equip", b.stack(name, 1))
			equal(t, name+" is put on", ok, slot >= 0)
			if slot >= 0 {
				equal(t, name, x.Gear[slot].Item, b.stack(name, 1).Item)
			}
			b.exit(e, entity.Discarded)
		}
	})
}

func TestItemsThatMobsMayNotTake(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		for _, x := range []struct{ mob, item string }{{"fox", "sweet_berries"}, {"panda", "bamboo"}, {"piglin", "gold_ingot"}, {"allay", "stone"}} {
			for _, closed := range []bool{true, false} {
				e, m := b.put(x.mob, 0.5, 64, 0.5)
				if e.Extra.PutBool("CanPickUpLoot", true); x.mob == "allay" {
					p, _ := b.join("Anna", 0.5, 64, 14.5)
					m.Gear[MainHand], m.Nature.(*Allay).Player = b.stack("stone", 1), p.UUID
					defer b.Leave(p)
				}
				it := b.load(t, "item", geom.Vec3{X: 0.9, Y: 64, Z: 0.5}, "Item", b.env.Items.Encode(b.stack(x.item, 1)), "Paper.CanMobPickup", int8(map[bool]int{true: 0, false: 1}[closed]))
				if closed {
					b.pass(100)
					equal(t, x.item+" is left by a "+x.mob, alive(it), true)
				} else {
					b.until(x.mob+" takes "+x.item, 400, func() bool { return !alive(it) })
				}
				b.exit(e, entity.Discarded)
				if alive(it) {
					b.exit(it, entity.Discarded)
				}
			}
		}
		one := b.load(t, "item", geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, "Item", b.env.Items.Encode(b.stack("stone", 1)), "Paper.CanMobPickup", int8(0))
		two := b.drop("stone", 1, 0.6, 64, 0.5)
		b.pass(100)
		equal(t, "a closed item stays on its own", alive(one) && alive(two), true)
		open, kept := b.again(one).Bool("Paper.CanMobPickup")
		equal(t, "saved as open", open || !kept, false)
	})
}

func TestShotsAreHeardOnce(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		feels := &bobberFeels{asks: registry.None}
		b.SetFeeling(feels)
		shots := func(what string, want int) {
			t.Helper()
			b.pass(3)
			n := 0
			for _, x := range feels.noises {
				if x.what == noise.Shoot {
					n++
				}
			}
			equal(t, what, n, want)
			feels.noises = nil
		}
		at := geom.Vec3{X: 0.5, Y: 90, Z: 0.5}
		e := b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:snowball"), Item: b.stack("snowball", 1), At: at, Way: geom.Vec3{Y: 1}, Force: 1})
		shots("shot", 1)
		if has, _ := b.again(e).Bool("HasBeenShot"); !has {
			t.Error("it is saved as if it was not shot")
		}
		if err := b.Rewrite(e, b.Save(e).Put("HasBeenShot", int8(0))); err != nil {
			t.Fatal(err)
		}
		shots("taken back", 1)
		has, _ := b.Save(e).Bool("HasBeenShot")
		equal(t, "is set again", has, true)
		b.load(t, "snowball", at)
		shots("summoned", 1)
		b.load(t, "snowball", at, "HasBeenShot", int8(1))
		shots("loaded", 0)
	})
}

// TestWorkersDoNotTellOfShots: sculk and plugins hear them, which only the goroutine of the tick may do.
func TestWorkersDoNotTellOfShots(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		feels := &bobberFeels{asks: registry.None}
		b.SetFeeling(feels)
		e := b.load(t, "snowball", geom.Vec3{X: 0.5, Y: 90, Z: 0.5})
		e.Next = e.Body
		in := moved(e)
		equal(t, "a worker moves a new shot", b.applyMove(nil, b.level, &in), false)
		equal(t, "noises of a worker", len(feels.noises), 0)
		b.commitMove(nil, b.level, &in)
		equal(t, "noises of the tick", len(feels.noises), 1)
		equal(t, "a worker moves it later", b.applyMove(nil, b.level, &in), true)
		equal(t, "noises afterwards", len(feels.noises), 1)
	})
}

func TestWhatFallsFromTheAir(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		how := func(st item.Stack) *registry.Dispense {
			if int(st.Item) < len(b.data.Dispense) {
				return &b.data.Dispense[st.Item]
			}
			return nil
		}
		at := geom.Vec3{X: 0.5, Y: 90, Z: 0.5}
		for _, x := range []struct {
			item, becomes, sound string
			count                int32
			power, spread        float64
		}{
			{"arrow", "arrow", "", 1, 1.1, 6}, {"spectral_arrow", "spectral_arrow", "", 1, 1.1, 6}, {"snowball", "snowball", "", 3, 1.1, 6}, {"egg", "egg", "", 1, 1.1, 6},
			{"trident", "trident", "", 1, 1.1, 6}, {"lingering_potion", "lingering_potion", "", 1, 1.375, 3}, {"experience_bottle", "experience_bottle", "", 1, 1.375, 3},
			{"fire_charge", "small_fireball", "entity.blaze.shoot", 1, 1, 6.7}, {"wind_charge", "wind_charge", "entity.wind_charge.throw", 1, 1, 6.7},
			{"firework_rocket", "firework_rocket", "entity.firework_rocket.shoot", 1, 0.5, 1},
			{"stone", "item", "", 5, 0, 0}, {"ender_pearl", "item", "", 1, 0, 0}, {"tnt", "item", "", 1, 0, 0}, {"iron_chestplate", "item", "", 1, 0, 0},
		} {
			b.quiet()
			from := b.HangItem(b.level, at, b.stack(x.item, x.count), 5)
			equal(t, x.item+" goes", b.LetGo(from, how), true)
			list := b.of(x.becomes)
			if len(list) != 1 {
				t.Fatalf("%s becomes %d %s", x.item, len(list), x.becomes)
			}
			e := list[0]
			equal(t, "place of "+x.item, e.Body.Pos, at)
			if x.sound != "" {
				equal(t, "sound of "+x.item, b.heard(key.MC(x.sound)), 1)
			}
			v := e.Body.Vel
			if x.power == 0 {
				it := e.Logic.(*Item)
				if it.Stack.Count != x.count || it.Delay != 0 || v.Y != 0.2 || math.Abs(v.X) > 0.1 || math.Abs(v.Z) > 0.1 {
					t.Errorf("%d %s fall with %+v after %d ticks", it.Stack.Count, x.item, v, it.Delay)
				}
			} else {
				most := x.power * x.spread * shotSpread
				if shot := e.Logic.(*Projectile); shot.Owner != from.UUID || shot.Pickup != Nobody || math.Abs(v.Y+x.power) > most+1e-6 || math.Abs(v.X) > most || math.Abs(v.Z) > most {
					t.Errorf("%s flies with %+v, %+v", x.item, v, shot)
				}
			}
			b.exit(e, entity.Discarded)
			b.exit(from, entity.Discarded)
		}
		empty := b.load(t, "ominous_item_spawner", at)
		equal(t, "nothing goes", b.LetGo(empty, how), false)
	})
}
