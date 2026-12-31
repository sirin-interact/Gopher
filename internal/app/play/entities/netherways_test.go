package entities

import (
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// TestHelpersOfACrowd has a box that begins at the block of who calls, and nobody in it is left out.
func TestHelpersOfACrowd(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 3.5)
		e, m := b.put("zombified_piglin", 0.5, 64, 0.5)
		reach := m.Value(b.known.followRange)
		var all []*Mob
		for range 60 {
			_, o := b.put("zombified_piglin", 5.5, 64, 0.5)
			all = append(all, o)
		}
		half := float64(e.Body.Size.Width) / 2
		_, right := b.put("zombified_piglin", 0.5+reach+1+half-0.1, 64, 0.5)
		_, past := b.put("zombified_piglin", 0.5+reach+1+half+0.1, 64, 0.5)
		_, left := b.put("zombified_piglin", 0.5-reach-half+0.1, 64, 0.5)
		_, before := b.put("zombified_piglin", 0.5-reach-half-0.1, 64, 0.5)
		callsForHelp(b.Entities, e, m, &deed{other: p.ID, at: e.Body.Pos})
		n := 0
		for _, o := range all {
			n += int(switched(o.mind.target == p.ID))
		}
		equal(t, "hunters of the crowd", n, len(all))
		equal(t, "who else hears it", [4]bool{right.mind.target == p.ID, past.mind.target == p.ID, left.mind.target == p.ID, before.mind.target == p.ID}, [4]bool{true, false, true, false})
	})
}

func TestPiglinsOfACrowd(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 3.5)
		b.netherGild(p, "golden_helmet")
		for range 40 {
			b.netherPiglin(5.5, 0.5)
		}
		b.AngerPiglins(p, geom.BlockPos{}, false)
		b.pass(4)
		n := 0
		for _, e := range b.of("piglin") {
			n += int(switched(TargetOf(e) == p.ID))
		}
		equal(t, "piglins that hunt a thief", n, 40)
	})
}

// TestPiglinMemories looks at the brain of a file, which has the names and forms of the game.
func TestPiglinMemories(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		e, _, x := b.netherPiglin(0.5, 0.5)
		if _, has := b.Save(e).Get("Brain"); has {
			t.Error("one that remembers nothing saves a Brain")
		}
		x.admires, x.refuses, x.weary = 30, 40, 50
		again := b.again(e)
		names := []string{"minecraft:admiring_item", "minecraft:admiring_disabled", "minecraft:hunted_recently"}
		for i, name := range names {
			equal(t, name, nbt.Equal(farmMemory(again, name), nbt.NewCompound().Put("value", int8(1)).Put("ttl", int64(30+10*i))), true)
		}
		b.exit(e, entity.Discarded)
		e, err := b.Load(again)
		if err != nil {
			t.Fatal(err)
		}
		if err := b.Enter(e, b.level); err != nil {
			t.Fatal(err)
		}
		x = e.Logic.(*Mob).Nature.(*Piglin)
		equal(t, "ticks of a loaded one", [3]int32{x.admires, x.refuses, x.weary}, [3]int32{30, 40, 50})
		b.pass(60)
		equal(t, "ticks later", [3]int32{x.admires, x.refuses, x.weary}, [3]int32{})
		saved := b.again(e)
		for _, name := range names {
			equal(t, name+" is forgotten", farmMemory(saved, name) == nil, true)
		}
	})
}

func TestPiglinGearIsMagic(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		for _, harsh := range []float32{0, 1} {
			weapons, magic, armor, shiny := 0, 0, 0, 0
			for range 2000 {
				e, m := b.put("piglin", 0.5, 64, 0.5)
				b.vary(e, m, b.level, registry.None, harsh)
				piglinBorn(b.Entities, e, m, &birth{level: b.level, hard: harsh, why: Naturally})
				for slot, st := range m.Gear {
					if st.Count <= 0 {
						continue
					}
					_, plain := b.component(st, "minecraft:enchantments")
					if slot == int(MainHand) {
						weapons, magic = weapons+1, magic+int(switched(!plain))
					} else {
						armor, shiny = armor+1, shiny+int(switched(!plain))
					}
				}
				b.exit(e, entity.Discarded)
			}
			for _, c := range []struct {
				what     string
				got, all int
				share    float64
			}{{"weapons", magic, weapons, 0.25}, {"armor", shiny, armor, 0.5}} {
				want := float64(c.all) * c.share * float64(harsh)
				if math.Abs(float64(c.got)-want) > 5*math.Sqrt(want) {
					t.Errorf("%d of %d %s are enchanted in a place as hard as %v, want about %.0f", c.got, c.all, c.what, harsh, want)
				}
			}
		}
	})
}

// --- who is noticed -----------------------------------------------------------------------------------------------------

// TestHiddenAttackers has players whom nobody sees. They wear nothing, so that they are noticed from two blocks at most.
func TestHiddenAttackers(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		b.blocks.Fill(-6, 64, 5, 6, 68, 5, "stone")
		for _, name := range []string{"piglin", "piglin_brute", "hoglin"} {
			for _, c := range []struct {
				hidden, wall bool
				far          float64
				hunts        bool
			}{{far: 4, hunts: true}, {hidden: true, far: 4}, {hidden: true, far: 1.5, hunts: true}, {far: 7.5, wall: true, hunts: name != "hoglin"}} {
				p, _ := b.join("Anna", 0.5, 64, 0.5+c.far)
				p.Abilities.Invulnerable = false
				b.netherGild(p, "golden_helmet")
				if c.hidden {
					p.Gear[Head].Count = 0
					p.SetFlag(b.known.flags, flagInvisible, true)
				}
				e, m := b.put(name, 0.5, 64, 0.5)
				_, other := b.put(name, 3.5, 64, 0.5)
				b.netherHits(p.Entity, e, 1)
				seen, others := false, false
				for range 4 {
					b.pass(1)
					b.netherMoves(p.Entity, geom.Vec3{X: 0.5, Y: 64, Z: 0.5 + c.far})
					seen, others = seen || m.mind.target == p.ID, others || other.mind.target == p.ID
				}
				if seen != c.hunts || name == "hoglin" && others != c.hunts {
					t.Errorf("%s, %+v: it hunts %v, another one %v", name, c, seen, others)
				}
				b.clearNether()
				b.exit(p.Entity, entity.Unloaded)
			}
		}
	})
}

// TestHoglinsKeepCalling has a hoglin that hunts somebody already. A new hit, or a blow of its own, brings those who came later.
func TestHoglinsKeepCalling(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		for _, what := range []string{"nothing", "hit", "blow"} {
			cow, c := b.put("cow", 0.5, 64, 6.5)
			c.Still, c.Invulnerable = true, false
			e, m := b.put("hoglin", 0.5, 64, 0.5)
			hits := func() {
				if !b.netherHits(cow, e, 1) {
					t.Fatal("it is not hurt")
				}
			}
			hits()
			b.pass(4)
			equal(t, "target of the first one", m.mind.target, cow.ID)
			m.Nature.(*Hoglin).pause = 100
			_, other := b.put("hoglin", 6.5, 64, 0.5)
			b.pass(4)
			equal(t, "target of one that comes later", other.mind.target, entity.ID(0))
			switch what {
			case "hit":
				hits()
			case "blow":
				b.netherMoves(cow, geom.Vec3{X: e.Body.Pos.X, Y: 64, Z: e.Body.Pos.Z + 1.2})
				m.Nature.(*Hoglin).pause, m.mind.rest = 0, 0
			}
			b.pass(4)
			want := cow.ID
			if what == "nothing" {
				want = 0
			}
			equal(t, "target of the other one after "+what, other.mind.target, want)
			b.clearNether()
		}
	})
}

func TestHoglinBabiesCallNobody(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 30.5)
		e, _ := b.netherBaby("hoglin", 0.5, 0.5)
		_, other := b.put("hoglin", 3.5, 64, 0.5)
		b.netherMoves(p.Entity, geom.Vec3{X: 0.5, Y: 68, Z: 14.5})
		b.netherHits(p.Entity, e, 1)
		b.netherMoves(p.Entity, geom.Vec3{X: 0.5, Y: 64, Z: 30.5})
		b.pass(6)
		equal(t, "target of a grown one", other.mind.target, entity.ID(0))
	})
}

// --- zombified piglins --------------------------------------------------------------------------------------------------

// TestDeadPiglinKeeps counts how long they are after somebody behind a wall and out of range.
func TestDeadPiglinKeeps(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		now := int64(1000)
		b.env.Clock = func(*tick.Level) int64 { return now }
		pass := func(n int) {
			for range n {
				now++
				b.pass(1)
			}
		}
		b.blocks.Fill(-3, 64, -3, 3, 68, 3, "stone")
		b.blocks.Fill(-2, 64, -2, 2, 67, 2, "air")
		for _, c := range []struct {
			what        string
			far         float64
			told        bool
			least, most int
		}{
			{what: "close by behind a wall", far: 10.5, least: 300 + deadPiglinRage - 10, most: 300 + deadPiglinRage + deadPiglinRageMore + 10},
			{what: "far away", far: 45.5, least: deadPiglinRage - 10, most: deadPiglinRage + deadPiglinRageMore + 10},
			{what: "far away, one that was told", far: 45.5, told: true, least: 3000, most: 3000},
		} {
			p, _ := b.join("Anna", 0.5, 64, 1.5)
			p.Invulnerable = true
			e, m := b.put("zombified_piglin", 0.5, 64, 0.5)
			x := m.Nature.(*DeadPiglin)
			m.Stays = true
			if c.told {
				b.SetTarget(e, p.Entity, ForOthers)
			} else {
				b.netherHits(p.Entity, e, 1)
			}
			pass(4)
			equal(t, c.what+": it hunts", m.mind.target, p.ID)
			n := 0
			for ; n < 3000 && x.raging(now); n++ {
				b.netherMoves(p.Entity, geom.Vec3{X: 0.5, Y: 64, Z: c.far})
				pass(1)
			}
			if n < c.least || n > c.most {
				t.Errorf("%s: it forgets after %d ticks, want %d to %d", c.what, n, c.least, c.most)
			}
			if c.told {
				p.Health = 0
				pass(4)
				equal(t, c.what+": after a dead one", m.mind.target, entity.ID(0))
			}
			b.clearNether()
			b.exit(p.Entity, entity.Unloaded)
		}
	})
}

// TestDeadPiglinCallsWhatItSees has one that was told of somebody behind a wall. It tells others only when it sees them.
func TestDeadPiglinCallsWhatItSees(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 6.5)
		p.Invulnerable = true
		e, _ := b.put("zombified_piglin", 0.5, 64, 0.5)
		_, other := b.put("zombified_piglin", 8.5, 64, -8.5)
		other.Still = true
		b.blocks.Fill(-3, 64, 3, 3, 68, 9, "stone")
		b.blocks.Fill(-2, 64, 4, 2, 67, 8, "air")
		b.SetTarget(e, p.Entity, ForOthers)
		b.pass(2 * (deadPiglinCalls + deadPiglinCallsMore))
		equal(t, "one that hears of somebody unseen", other.mind.target, entity.ID(0))
		b.blocks.Fill(-3, 64, 3, 3, 68, 9, "air")
		b.pass(deadPiglinCalls + deadPiglinCallsMore)
		equal(t, "one that hears of somebody", other.mind.target, p.ID)
	})
}

func TestCalmOnesLetSleep(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		b.env.Clock = func(*tick.Level) int64 { return 1000 }
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		bob, _ := b.join("Bob", 0.5, 64, 2.5)
		r, bed := b.roomOf(p.Entity), geom.BlockPos{Y: 64}
		_, m := b.put("zombified_piglin", 4.5, 64, 0.5)
		x := m.Nature.(*DeadPiglin)
		equal(t, "a calm one", b.lurking(r, p, bed), false)
		x.rages(1000, 100, p.Entity)
		equal(t, "one that is angry", [2]bool{b.lurking(r, p, bed), b.lurking(r, bob, bed)}, [2]bool{true, false})
		x.anyone = true
		equal(t, "one that is angry at everybody", b.lurking(r, bob, bed), true)
		x.rages(800, 100, p.Entity)
		equal(t, "one that was angry", b.lurking(r, p, bed), false)
		for name, awake := range map[string]bool{"enderman": true, "piglin": true, "zoglin": true, "hoglin": false} {
			b.clearNether()
			b.put(name, 4.5, 64, 0.5)
			equal(t, "a calm "+name, b.lurking(r, p, bed), awake)
		}
	})
}

func TestStruckPigsHoldSpears(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		b.rules.difficulty = normal
		spears := 0
		for range 2000 {
			pig, _ := b.put("pig", 0.5, 64, 0.5)
			b.turnsInto(b.level, pig, pig, "minecraft:zombified_piglin")
			m := b.of("zombified_piglin")[0].Logic.(*Mob)
			if b.isItem(m.Gear[MainHand], "minecraft:golden_spear") {
				spears++
			} else if !b.isItem(m.Gear[MainHand], "minecraft:golden_sword") {
				t.Fatal("one without a weapon")
			}
			b.clearNether()
		}
		if spears < 50 || spears > 150 {
			t.Errorf("%d of 2000 hold spears", spears)
		}
	})
}

// --- idle ones ----------------------------------------------------------------------------------------------------------

// TestNetherRoams has beings that no player is near to, and that carry somebody.
func TestNetherRoams(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		for _, name := range []string{"piglin", "piglin_brute", "hoglin", "zoglin"} {
			e, m := b.put(name, 0.5, 64, 0.5)
			m.Stays = true
			rider, _ := b.put("creeper", 0.5, 64, 0.5) // the only one that zoglins do not hunt
			b.Seat(rider, e)
			b.pass(400)
			walks, was := 0, e.Body.Pos
			for range 1000 {
				b.pass(1)
				walks += int(switched(flat(e, &entity.Entity{Body: entity.Body{Pos: was}}) > 1e-3))
				was = e.Body.Pos
			}
			if walks < 300 || walks > 980 {
				t.Errorf("a %s walks for %d of 1000 ticks", name, walks)
			}
			b.clearNether()
		}
	})
}

func TestExilesRetreat(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		_, m, x := b.netherPiglin(0.5, 0.5)
		x.away = 5
		name, _, _ := m.kind.sound(m, "ambient")
		equal(t, "sound of a piglin", string(name), "minecraft:entity.piglin.retreat")
		_, m = b.put("hoglin", 4.5, 64, 0.5)
		m.Nature.(*Hoglin).away = 5
		name, _, _ = m.kind.sound(m, "ambient")
		equal(t, "sound of a hoglin", string(name), "minecraft:entity.hoglin.retreat")
	})
}

// --- games of babies ----------------------------------------------------------------------------------------------------

func TestPiglinBabiesRide(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		b.netherPen()
		colt, h := b.netherBaby("hoglin", 5.5, 5.5)
		h.Still = true
		var young []*entity.Entity
		for i := range 4 {
			e, m := b.netherBaby("piglin", float64(i)+0.5, 0.5)
			m.Nature.(*Piglin).rests = 0
			young = append(young, e)
		}
		goesOn := func() {
			for _, e := range young {
				if x := e.Logic.(*Mob).Nature.(*Piglin); e.Vehicle == 0 {
					x.rests = min(x.rests, 1)
				} else {
					x.rides = max(x.rides, 100)
				}
			}
		}
		stack := func() (n int) {
			for o := colt; len(o.Riders) > 0; n++ {
				equal(t, "riders of one", len(o.Riders), 1)
				o = b.level.Ents.ByID(o.Riders[0])
			}
			return n
		}
		b.until("three of them ride", 300, func() bool {
			goesOn()
			return stack() == 3
		})
		for range 100 {
			goesOn()
			b.pass(1)
			if stack() > 3 {
				t.Fatal("too many on each other")
			}
		}
		low := b.level.Ents.ByID(colt.Riders[0])
		for _, e := range young {
			e.Logic.(*Mob).Nature.(*Piglin).rests = 5000
		}
		low.Logic.(*Mob).Nature.(*Piglin).rides = 1
		b.pass(4)
		equal(t, "who is left when the lowest gets off", stack(), 0)
		for _, e := range young {
			equal(t, "vehicle", e.Vehicle, entity.ID(0))
		}
		if x := low.Logic.(*Mob).Nature.(*Piglin); x.rests < perSecond-4 {
			t.Errorf("it rests for %d ticks", x.rests)
		}
	})
}

func TestPiglinBabiesRideNoStrangers(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 5.5, 64, 5.5)
		for what, rider := range map[string]func() *entity.Entity{
			"a player":       func() *entity.Entity { return p.Entity },
			"a grown piglin": func() *entity.Entity { e, _, _ := b.netherPiglin(5.5, 5.5); return e },
			"a baby zombie":  func() *entity.Entity { e, _ := b.netherBaby("zombie", 5.5, 5.5); return e },
			"a baby piglin":  func() *entity.Entity { e, _ := b.netherBaby("piglin", 5.5, 5.5); return e },
			"nobody":         nil,
		} {
			colt, _ := b.netherBaby("hoglin", 5.5, 5.5)
			e, m := b.netherBaby("piglin", 4.5, 5.5)
			want := colt.ID
			if rider != nil {
				o := rider()
				equal(t, what+" rides", b.Seat(o, colt), true)
				if want = 0; what == "a baby piglin" {
					want = o.ID
				}
			}
			piglinMountsColt(b.Entities, e, m, &deed{other: colt.ID})
			equal(t, "vehicle of a baby where "+what+" rides", e.Vehicle, want)
			b.clearNether()
		}
	})
}

func TestPiglinBabiesLeaveGrownHoglins(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		b.netherPen()
		colt, h := b.netherBaby("hoglin", 1.5, 0.5)
		h.Still = true
		e, m := b.netherBaby("piglin", 0.5, 0.5)
		b.pass(1)
		m.Nature.(*Piglin).rests = 0
		b.until("it rides", 100, func() bool { return e.Vehicle == colt.ID })
		x := m.Nature.(*Piglin)
		x.rides = 0
		b.pass(2)
		if x.rides < piglinRidesFor-2 || x.rides > piglinRidesFor+piglinRidesMore {
			t.Errorf("one that was loaded rides for %d ticks", x.rides)
		}
		b.SetGrowth(colt, 0)
		b.pass(4)
		equal(t, "vehicle", e.Vehicle, entity.ID(0))
	})
}
