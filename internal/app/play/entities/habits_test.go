package entities

import (
	"fmt"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/item"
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
