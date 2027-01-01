package entities

import (
	"math"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func (b *lab) effect(name string) registry.ID {
	id := b.data.ID(effectTypes, key.MC(name))
	if id == registry.None {
		b.t.Fatalf("no effect %s", name)
	}
	return id
}

func (b *lab) afflict(e *entity.Entity, name string, level, ticks int32) bool {
	return b.AddEffect(e, Effect{ID: b.effect(name), Level: level, Ticks: ticks, Flags: Visible | Icon}, ByUnknown, nil)
}

func TestEffectsChangeAttributes(t *testing.T) {
	b := newMeadow(t, nil)
	p, c := b.join("Alice", 0, 64, 0)
	usual := p.Value(b.known.speed)
	if !b.afflict(p.Entity, "speed", 1, 100) || math.Abs(p.Value(b.known.speed)-usual*1.4) > 1e-9 {
		t.Errorf("the pace is %v instead of %v", p.Value(b.known.speed), usual*1.4)
	}
	if m, _ := last[*out.Effect](c.got); m.Effect != b.effect("speed") || m.Amplifier != 1 || m.Duration != 100 || m.Flags != Visible|Icon|blends {
		t.Errorf("the client heard of %+v", m)
	}
	if bubbles, _ := p.Meta[b.known.bubbles].([]*nbt.Compound); len(bubbles) != 1 {
		t.Errorf("others see %v", bubbles)
	}
	b.pass(100)
	if p.Value(b.known.speed) != usual || p.Effect(b.effect("speed")) != 0 || count[*out.RemoveEffect](c.got) != 1 {
		t.Error("something is left of the effect")
	}
	if len(b.ailing) != 0 {
		b.pass(1)
		if len(b.ailing) != 0 {
			t.Error("the healthy are still looked after")
		}
	}
}

// TestHiddenEffects: clients show only those that have particles, and only these decide how faint they are.
func TestHiddenEffects(t *testing.T) {
	b := newMeadow(t, nil)
	for _, c := range []struct {
		what  string
		flags []uint8
		faint bool
	}{{"hidden", []uint8{0}, true}, {"shown", []uint8{Visible}, false}, {"both", []uint8{0, Visible}, false}, {"of a beacon", []uint8{0, Visible | Ambient}, true}} {
		e, _ := b.put("cow", 0.5, 64, 0.5)
		for i, flags := range c.flags {
			b.AddEffect(e, Effect{ID: b.effect([]string{"speed", "slowness"}[i]), Ticks: 100, Flags: flags}, ByUnknown, nil)
		}
		faint, _ := e.Meta[b.known.ambience].(bool)
		equal(t, c.what, faint, c.faint)
		if len(c.flags) == 1 {
			equal(t, c.what+", clients are told", e.Meta[b.known.ambience] != nil, c.faint)
		}
	}
}

func TestEffectsAreToldAgain(t *testing.T) {
	b := newMeadow(t, nil)
	p, c := b.join("Alice", 0, 64, 0)
	b.afflict(p.Entity, "speed", 0, 2*RemindsEvery+20)
	b.afflict(p.Entity, "haste", 0, Endless)
	var got []int32
	for range 2*RemindsEvery + 10 {
		c.got = nil
		b.pass(1)
		if m, ok := last[*out.Effect](c.got); ok {
			if got = append(got, m.Duration); m.Flags != Visible|Icon {
				t.Errorf("told again with flags %d", m.Flags)
			}
		}
	}
	if want := []int32{2 * RemindsEvery, RemindsEvery}; !slices.Equal(got, want) {
		t.Errorf("told again with %v ticks left instead of %v", got, want)
	}
}

// TestStrongerEffectsCoverWeakerOnes: the weaker one goes on behind it.
func TestStrongerEffectsCoverWeakerOnes(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Alice", 0, 64, 0)
	b.afflict(p.Entity, "speed", 0, 100)
	if !b.afflict(p.Entity, "speed", 2, 20) || p.Effect(b.effect("speed")) != 3 {
		t.Fatal("the stronger effect does not work")
	}
	if b.afflict(p.Entity, "speed", 1, 10) {
		t.Error("a weaker and shorter effect changed something")
	}
	saved := b.SavePlayer(p)
	list, _ := saved.List(savedList)
	one, _ := list.Items[0].(*nbt.Compound)
	if hidden, ok := one.Compound(savedHidden); !ok || number(hidden, "duration", 0) != 100 {
		t.Errorf("saved as %v", nbt.Format(saved))
	}
	b.pass(20)
	if got := p.Effects(); len(got) != 1 || got[0].Level != 0 || got[0].Ticks != 80 {
		t.Errorf("behind it was %+v", got)
	}
	if !b.afflict(p.Entity, "speed", 0, Endless) || b.afflict(p.Entity, "speed", 0, 1000) {
		t.Error("nothing lasts longer than an effect without an end")
	}
	b.afflict(p.Entity, "haste", 1, 40)
	for _, x := range p.Effects() {
		if got, ok := p.Affected(x.ID); !ok || got != x {
			t.Errorf("%+v is told as %+v", x, got)
		}
	}
	if x, ok := p.Affected(b.effect("poison")); ok {
		t.Errorf("poison is told as %+v", x)
	}
}

func TestEffectsAreSaved(t *testing.T) {
	b := newMeadow(t, nil)
	cow, _ := b.put("cow", 0, 64, 0)
	b.afflict(cow, "health_boost", 1, 500)
	b.SetHealth(cow, 17)
	b.AddEffect(cow, Effect{ID: b.effect("invisibility"), Ticks: Endless, Flags: Ambient}, ByUnknown, nil)
	saved := b.Save(cow)
	list, _ := saved.List(savedList)
	list.Append(nbt.NewCompound().Put("id", "other:thing").Put("duration", int32(9)))
	saved.Delete("UUID")
	again, err := b.Load(saved)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Enter(again, b.level); err != nil {
		t.Fatal(err)
	}
	l := LivingOf(again)
	if got := l.Effects(); len(got) != 2 || got[0] != (Effect{b.effect("invisibility"), 0, Endless, Ambient}) && got[1] != (Effect{b.effect("invisibility"), 0, Endless, Ambient}) {
		t.Errorf("loaded %+v", got)
	}
	if l.Health != 17 || !again.Flag(b.known.flags, flagInvisible) {
		t.Errorf("health %v, flags %v", l.Health, again.Meta[b.known.flags])
	}
	if list, _ := b.Save(again).List(savedList); list.Len() != 3 {
		t.Errorf("saved again: %v", nbt.Format(list))
	}
	b.pass(1)
	if x := l.ailment(b.effect("health_boost")); x == nil || x.Ticks != 499 {
		t.Error("the time of loaded effects stands still")
	}
}

func TestEffectsWorkOverTime(t *testing.T) {
	b := newMeadow(t, nil)
	cow, _ := b.put("cow", 0, 64, 0)
	l := LivingOf(cow)
	b.afflict(cow, "poison", 0, 30)
	b.pass(30)
	if l.Health != 9 {
		t.Errorf("poisoned to %v", l.Health)
	}
	b.SetHealth(cow, 1)
	b.afflict(cow, "poison", 2, 60)
	b.pass(60)
	if l.Health != 1 || l.Dead() {
		t.Errorf("poison left %v", l.Health)
	}
	b.afflict(cow, "regeneration", 0, 101)
	b.pass(101)
	if l.Health != 3 {
		t.Errorf("healed to %v", l.Health)
	}
	b.afflict(cow, "wither", 0, 200)
	b.pass(200)
	if !l.Dead() {
		t.Error("withering does not kill")
	}
}

func TestEffectsAtOnce(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Alice", 0, 64, 0)
	b.SetHealth(p.Entity, 5)
	b.afflict(p.Entity, "instant_health", 1, 1)
	b.pass(2)
	if p.Health != 13 || len(p.Effects()) != 0 {
		t.Errorf("health %v with %+v", p.Health, p.Effects())
	}
	b.afflict(p.Entity, "instant_damage", 0, 1)
	b.pass(1)
	if p.Health != 7 {
		t.Errorf("hurt to %v", p.Health)
	}
	p.Food.Level = 3
	b.afflict(p.Entity, "saturation", 0, 4)
	b.pass(4)
	if p.Food.Level != 7 {
		t.Errorf("fed to %d", p.Food.Level)
	}
}

func TestEffectsProtect(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Alice", 0, 64, 0)
	b.afflict(p.Entity, "resistance", 1, 100)
	b.Hurt(p.Entity, b.Damage("minecraft:magic"), 5)
	if p.Health != 17 {
		t.Errorf("hurt to %v", p.Health)
	}
	b.afflict(p.Entity, "fire_resistance", 0, 100)
	if b.Hurt(p.Entity, b.Damage("minecraft:lava"), 50) {
		t.Error("lava hurts")
	}
	b.afflict(p.Entity, "absorption", 1, 100)
	if p.Absorption != 8 {
		t.Errorf("absorption %v", p.Absorption)
	}
	p.pause = 0
	b.Hurt(p.Entity, b.Damage("minecraft:drown"), 20)
	if p.Absorption != 0 || p.Health != 13 {
		t.Errorf("absorption %v and health %v", p.Absorption, p.Health)
	}
	b.pass(2)
	if p.Effect(b.effect("absorption")) != 0 {
		t.Error("absorption outlives what it absorbs with")
	}
	usual := p.Value(b.known.speed)
	b.afflict(p.Entity, "speed", 1, Endless)
	b.Kill(p.Entity)
	b.Respawn(p, Place{Level: b.level})
	if len(p.Effects()) != 0 || p.Value(b.known.speed) != usual {
		t.Errorf("after death: %+v", p.Effects())
	}
	b.afflict(p.Entity, "speed", 1, 50)
	if len(b.ailing) != 1 {
		t.Errorf("looked after %d times", len(b.ailing))
	}
}

// TestEffectsLetFloat compares the motion of a mob with levitation and with slow falling.
func TestEffectsLetFloat(t *testing.T) {
	b := newMeadow(t, nil)
	cow, _ := b.put("cow", 0, 64, 0)
	b.pass(3)
	b.afflict(cow, "levitation", 0, 100)
	b.pass(40)
	if up := cow.Body.Pos.Y; up < 65 || up > 66.1 {
		t.Errorf("a cow that levitates is at %v", up)
	}
	b.RemoveEffect(cow, b.effect("levitation"), ByUnknown)
	b.Move(cow, Place{Level: b.level, Pos: geom.Vec3{Y: 84}})
	b.afflict(cow, "slow_falling", 0, 2000)
	b.pass(60)
	if y := cow.Body.Pos.Y; y < 69 || y > 83 {
		t.Errorf("it falls to %v", y)
	}
	b.pass(200)
	if LivingOf(cow).Health != 10 {
		t.Errorf("it is hurt to %v", LivingOf(cow).Health)
	}
}

func TestEffectsThatCannotBe(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Alice", 0, 64, 0)
	stick := b.DropItem(b.level, p.Body.Pos, geom.Vec3{}, b.stack("egg", 1), 0)
	for _, x := range []struct {
		e *entity.Entity
		x Effect
	}{{p.Entity, Effect{ID: 99, Ticks: 5}}, {p.Entity, Effect{ID: -1, Ticks: 5}}, {p.Entity, Effect{Ticks: 0}}, {p.Entity, Effect{Ticks: -7}}, {stick, Effect{Ticks: 5}}} {
		if b.AddEffect(x.e, x.x, ByUnknown, nil) {
			t.Errorf("%+v works", x.x)
		}
	}
	spider, _ := b.put("spider", 3, 64, 3)
	if b.afflict(spider, "poison", 0, 50) {
		t.Error("a spider can be poisoned")
	}
	b.RemoveEffect(p.Entity, 99, ByUnknown)
	b.ClearEffects(stick, ByUnknown)
}

func TestQuietEffectsDoNotAllocate(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Alice", 0, 64, 0)
	b.afflict(p.Entity, "speed", 1, Endless)
	b.afflict(p.Entity, "resistance", 1, 1<<30)
	if n := testing.AllocsPerRun(100, func() { b.tickEffects(&tick.Tick{}) }); n != 0 {
		t.Errorf("%v allocations", n)
	}
}

// TestEffectsInDataLeaveAttributes: what they do to attributes comes from the list of those, as the game saves both.
func TestEffectsInDataLeaveAttributes(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		effects := nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("id", "minecraft:speed").Put("amplifier", int8(4)).Put("duration", int32(100)),
			nbt.NewCompound().Put("id", "minecraft:invisibility").Put("duration", int32(100)))
		for _, name := range []string{"zombie", "armor_stand"} {
			e := b.load(t, name, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, savedList, effects)
			l := LivingOf(e)
			usual := l.Base(b.known.speed)
			near(t, name+" speed", l.Value(b.known.speed), usual)
			equal(t, name+" is hidden", e.Flag(b.known.flags, flagInvisible), true)
			b.afflict(e, "speed", 4, 200)
			near(t, name+" given the same for longer", l.Value(b.known.speed), usual*2)
			saved := b.Save(e)
			saved.Delete("UUID")
			again, err := b.Load(saved)
			if err != nil {
				t.Fatal(err)
			}
			near(t, name+" loaded again", LivingOf(again).Value(b.known.speed), usual*2)
			b.pass(210)
			near(t, name+" in the end", l.Value(b.known.speed), usual)
			b.exit(e, entity.Discarded)
		}
	})
}
