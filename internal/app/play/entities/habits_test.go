package entities

import (
	"fmt"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// ranger writes down what it is asked about the ways of mobs.
type ranger struct {
	Quiet
	asked  []string
	refuse bool
	change func(any)
}

func (r *ranger) ask(what string, about any, more ...any) bool {
	r.asked = append(r.asked, fmt.Sprint(append([]any{what}, more...)...))
	if r.change != nil {
		r.change(about)
	}
	return !r.refuse
}

func (r *ranger) Bartering(_ *entity.Entity, paid item.Stack, got *[]item.Stack) bool {
	return r.ask("barter", got, paid.Count)
}
func (r *ranger) Vaulting(_ *entity.Entity, share float32) bool { return r.ask("vault", nil, share) }
func (r *ranger) Roosting(_ *entity.Entity, on bool) bool       { return r.ask("roost", nil, on) }
func (r *ranger) Shivering(_ *entity.Entity, on bool) bool      { return r.ask("shiver", nil, on) }
func (r *ranger) Casting(_ *entity.Entity, spell uint8) bool    { return r.ask("cast", nil, spell) }
func (r *ranger) Raging(_, _ *entity.Entity, ticks *int32) bool { return r.ask("rage", ticks) }
func (r *ranger) Fuming(_, _ *entity.Entity, was int32, now *int32) bool {
	return r.ask("fume", now, was, " ", *now)
}

func (r *ranger) Hopping(*entity.Entity) bool  { return r.ask("hop", nil) }
func (r *ranger) Kindling(*entity.Entity) bool { return r.ask("kindle", nil) }
func (r *ranger) Springing(_ *entity.Entity, near []*Player) bool {
	return r.ask("spring", nil, len(near))
}
func (r *ranger) Visiting(_ *entity.Entity, at geom.BlockPos) bool { return r.ask("visit", nil, at.X) }

func (r *ranger) Dyeing(_ *entity.Entity, _ *Player, color *uint8) bool {
	return r.ask("dye", color, *color)
}

func (r *ranger) hears(t *testing.T, want ...string) {
	t.Helper()
	if !slices.Equal(r.asked, want) {
		t.Errorf("asked %q, not %q", r.asked, want)
	}
	r.asked = nil
}

func rangerLabs(t *testing.T, run func(t *testing.T, b *lab, r *ranger)) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		r := &ranger{}
		b.env.Listener = r
		run(t, b, r)
	})
}

func TestNobodyIsTamedAgainstTheWillOfOthers(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 2.5, 64, 0.5)
		for _, name := range []string{"wolf", "cat", "parrot", "horse", "llama"} {
			e, m := b.put(name, 0.5, 64, 0.5)
			pet := m.Nature.(pet).pet()
			asked := 0
			b.env.Taming = func(who *entity.Entity, by *Player) bool { asked++; return who != e || by != p }
			if b.befriend(e, m, p) || pet.owned() || asked != 1 {
				t.Errorf("a %s belongs to %v, asked %d times", name, pet.Owner, asked)
			}
			b.env.Taming = func(*entity.Entity, *Player) bool { b.Erase(e, Erased); return true }
			equal(t, name+" that is gone", b.befriend(e, m, p), false)
			b.env.Taming = nil
		}
	})
}

func TestPetsHeedTheirFlags(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		for _, name := range []string{"wolf", "cat", "parrot"} {
			e, m := b.put(name, 0.5, 64, 0.5)
			m.Still = true
			slot := b.petFlags(e)
			e.SetFlag(slot, sitting|belonging, true)
			b.Heed(e)
			pet := m.Nature.(pet).pet()
			equal(t, name+" sits", pet.Sits, true)
			if err := b.Rewrite(e, b.Save(e)); err != nil {
				t.Fatal(err)
			}
			b.pass(3)
			if flags, _ := e.Meta[slot].(int8); flags != sitting|belonging {
				t.Errorf("the flags of a %s are %d after it was written anew", name, flags)
			}
			e.SetFlag(slot, sitting|belonging, false)
			b.Heed(e)
			pet = e.Logic.(*Mob).Nature.(interface{ pet() *Tame }).pet()
			equal(t, name+" is wild again", pet.Sits || pet.tamed || e.Extra.Has(savedTamed), false)
		}
	})
}

func TestOthersDecideAboutTempers(t *testing.T) {
	rangerLabs(t, func(t *testing.T, b *lab, r *ranger) {
		p, _ := b.join("Anna", 5.5, 64, 0.5)
		e, m := b.put("warden", 0.5, 64, 0.5)
		x := m.Nature.(*Warden)
		r.refuse = true
		b.wardenAngers(e, m, p.Entity, 60)
		equal(t, "refused anger", x.anger(p.UUID), 0)
		r.refuse, r.change = false, func(about any) { *about.(*int32) = 42 }
		b.wardenAngers(e, m, p.Entity, 60)
		equal(t, "chosen anger", x.anger(p.UUID), 42)
		r.change = nil
		b.wardenAngers(e, m, p.Entity, 200)
		equal(t, "most anger", x.anger(p.UUID), wardenFury)
		r.hears(t, "fume0 60", "fume0 60", "fume42 150")

		e, m = b.put("zombified_piglin", 0.5, 64, 4.5)
		y := m.Nature.(*DeadPiglin)
		r.refuse, m.mind.target = true, p.ID
		deadPiglinRagesAt(b.Entities, e, m, &deed{other: p.ID})
		equal(t, "rages", y.raging(b.now(b.level, e)) || m.mind.target != 0, false)
		r.refuse, r.change = false, func(about any) { *about.(*int32) = 7 }
		deadPiglinRagesAt(b.Entities, e, m, &deed{other: p.ID})
		equal(t, "ends", y.Until, b.now(b.level, e)+7)
		r.change = nil
		r.hears(t, "rage", "rage")

		e, m = b.put("strider", 0.5, 64, -4.5)
		r.refuse = true
		striderFeels(b.Entities, e, m, nil)
		equal(t, "is cold", m.Nature.(*Strider).cold, false)
		r.refuse = false
		striderFeels(b.Entities, e, m, nil)
		equal(t, "is cold now", m.Nature.(*Strider).cold, true)
		r.hears(t, "shivertrue", "shivertrue")

		e, m = b.put("evoker", -4.5, 64, 0.5)
		r.refuse = true
		evokerRaisesArms(b.Entities, e, m, &deed{other: p.ID, n: 2})
		equal(t, "casts", m.Nature.(*Caster).spell == nil, true)
		r.refuse = false
		evokerRaisesArms(b.Entities, e, m, &deed{other: p.ID, n: 2})
		equal(t, "casts now", m.Nature.(*Caster).spell, &evokerFangs)
		r.hears(t, "cast2", "cast2")
	})
}

func TestOthersDecideAboutBats(t *testing.T) {
	rangerLabs(t, func(t *testing.T, b *lab, r *ranger) {
		b.blocks.Fill(-8, 67, -8, 8, 67, 8, "stone")
		e, m := b.put("bat", 0.5, 66.1, 0.5)
		x := m.Nature.(*Bat)
		x.Hangs = true
		x.show(b.Entities, e)
		r.refuse = true
		b.join("Anna", 1.5, 64, 0.5)
		if b.pass(3); !x.Hangs || len(r.asked) != 3 || r.asked[0] != "roostfalse" {
			t.Errorf("a bat that must not wake up: hangs %t, asked %v", x.Hangs, r.asked)
		}
		r.refuse = false
		if b.pass(1); x.Hangs {
			t.Error("a bat does not wake up")
		}
	})
}

func TestOthersChangeWhatPiglinsPay(t *testing.T) {
	rangerLabs(t, func(t *testing.T, b *lab, r *ranger) {
		e, m := b.put("piglin", 0.5, 64, 0.5)
		x := m.Nature.(*Piglin)
		diamond := b.one("minecraft:diamond").WithCount(3)
		pays := func() (n int32) {
			x.admires = 1
			m.Gear[OffHand] = b.one(piglinIngot)
			piglinPutsAway(b.Entities, e, m, &deed{})
			for _, o := range b.of("item") {
				if o.Logic.(*Item).Stack.Item == diamond.Item {
					n += o.Logic.(*Item).Stack.Count
				}
			}
			return n
		}
		r.change = func(about any) { *about.(*[]item.Stack) = []item.Stack{diamond} }
		equal(t, "diamonds", pays(), 3)
		r.refuse = true
		equal(t, "diamonds after a refusal", pays(), 3)
		r.hears(t, "barter1", "barter1")
	})
}

func TestOthersDecideAboutLeaps(t *testing.T) {
	rangerLabs(t, func(t *testing.T, b *lab, r *ranger) {
		p, _ := b.join("Anna", 2.5, 64, 0.5)
		e, m := b.put("horse", 0.5, 64, 0.5)
		m.Nature.(*Steed).Tamed = true
		m.Gear[Saddle] = b.one("minecraft:saddle")
		b.pass(2)
		equal(t, "sits", b.Mount(p.Entity, e), true)
		r.refuse = true
		equal(t, "leaps", b.Leap(p, 100), false)
		r.refuse = false
		equal(t, "leaps now", b.Leap(p, 100), true)
		r.hears(t, "vault1", "vault1")
	})
}

func TestOthersKeepMobsOnTheGround(t *testing.T) {
	r := &ranger{}
	b := newMeadow(t, func(e *Env) { e.Listener = r })
	b.join("Anna", 0.5, 64, 8.5)
	b.blocks.Fill(2, 64, -4, 2, 64, 4, "stone")
	e, _ := b.put("cow", 0.5, 64, 0.5)
	b.pass(2)
	b.Mute(e, 0, true)
	climbs := func(want bool) {
		t.Helper()
		b.Teleport(e, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}}, "TEST")
		highest := 0.0
		for range 30 {
			b.Send(e, geom.Vec3{X: 5.5, Y: 64, Z: 0.5}, 1, 0)
			b.pass(1)
			highest = max(highest, e.Body.Pos.Y)
		}
		if highest > 64.1 != want {
			t.Errorf("it gets up to %v", highest)
		}
	}
	climbs(true)
	if len(r.asked) != 0 {
		t.Errorf("asked %v although nobody wants to know", r.asked)
	}
	b.Entities.hears = Hops
	climbs(true)
	if len(r.asked) == 0 {
		t.Error("nobody is asked")
	}
	r.refuse = true
	climbs(false)
}

func TestOthersDecideAboutTraps(t *testing.T) {
	rangerLabs(t, func(t *testing.T, b *lab, r *ranger) {
		e, _ := b.put("skeleton_horse", 0.5, 64, 0.5)
		e.Extra.PutBool(savedTrap, true)
		b.setTrap(e, b.level)
		p, _ := b.join("Anna", 5.5, 64, 0.5)
		p.Mode = Creative
		r.refuse = true
		if b.pass(3 * trapEvery); len(b.byClass("Skeleton")) != 0 || len(r.asked) < 2 || r.asked[0] != "spring1" {
			t.Errorf("a trap that must not spring: asked %v", r.asked)
		}
		r.refuse = false
		if b.pass(2 * trapEvery); len(b.byClass("Skeleton")) != 1+trapOthers {
			t.Errorf("%d skeletons", len(b.byClass("Skeleton")))
		}
	})
}

func TestOthersKeepGolemsOutOfChests(t *testing.T) {
	inEveryVersion(t, func(t *testing.T, v string) {
		b := newGolemField(t, v, &testSky{}, "minecraft:plains")
		r := &ranger{refuse: true}
		b.env.Listener = r
		c := b.testChests()
		b.chest(c, "copper_chest", 5, 64, 0, b.stack("cobblestone", 40))
		_, m := b.put("copper_golem", 0.5, 64, 0.5)
		b.until("it asks", 600, func() bool { return len(r.asked) > 0 })
		b.pass(copperGolemStays + 5)
		if len(c.opened) != 0 || m.Gear[MainHand].Count != 0 || r.asked[0] != "visit5" {
			t.Errorf("it opens %v, asked %v", c.opened, r.asked)
		}
	})
}

func TestOthersDecideAboutCollars(t *testing.T) {
	rangerLabs(t, func(t *testing.T, b *lab, r *ranger) {
		p, _ := b.join("Anna", 2.5, 64, 0.5)
		for _, name := range []string{"wolf", "cat"} {
			_, m, x := b.own(p, name, 0.5, 0.5)
			c := &click{p: p, e: b.of(name)[0], m: m, slot: p.Held, st: b.one("minecraft:blue_dye")}
			p.Inventory.Set(p.Held, c.st)
			r.refuse, r.change = true, nil
			if done := b.petDyes(c, "minecraft:none"); !done || x.Collar != petRed || p.Inventory.Get(p.Held).Count != 1 || x.Sits {
				t.Errorf("the collar of a %s is %d although somebody objects", name, x.Collar)
			}
			r.refuse, r.change = false, func(about any) { *about.(*uint8) = 3 }
			if b.petDyes(c, "minecraft:none"); x.Collar != 3 || p.Inventory.Get(p.Held).Count != 0 {
				t.Errorf("the collar of a %s is %d, not the one that somebody has chosen", name, x.Collar)
			}
		}
		r.hears(t, "dye11", "dye11", "dye11", "dye11")
	})
}

func TestOthersLightCubes(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		if b.Types.ID("minecraft:sulfur_cube") == registry.None {
			return
		}
		for _, c := range []struct {
			block string
			want  bool
		}{{"minecraft:tnt", true}, {"minecraft:dirt", false}} {
			e, m := b.put("sulfur_cube", 0.5, 64, 0.5)
			b.wear(e, &m.Living, BodyArmor, b.one(key.Key(c.block)))
			b.pass(1)
			x := m.Nature.(*SulfurCube)
			equal(t, c.block+" explodes", b.Explosive(e, false), c.want)
			equal(t, c.block+" is lit", b.Explosive(e, true) && x.Fuse > 0, c.want)
			equal(t, c.block+" is lit twice", b.Explosive(e, true), false)
			b.exit(e, entity.Discarded)
		}
	})
}
