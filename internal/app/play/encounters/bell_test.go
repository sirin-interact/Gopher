package encounters

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// TestBellsShowRaiders rings with raiders at several distances, whether they are in a raid or not.
func TestBellsShowRaiders(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.set(0, 64, 0, "bell[attachment=floor,facing=north]")
		p := b.join("Anna", at(0.5, 64, 2.5))
		glows := func(e *entity.Entity) bool { return entities.LivingOf(e).Effect(b.s.known.glowing) > 0 }
		rings := func() {
			b.t.Helper()
			b.news = nil
			if !b.use(p, pos(0, 64, 0), geom.South) {
				b.t.Fatal("the bell does not ring")
			}
		}
		hums := func() int { return len(b.sounds("block.bell.resonate")) }

		far := b.summon("pillager", at(46.5, 64, 0.5), "{NoAI:1b}")
		rings()
		if b.pass(61); hums() != 0 || glows(far) {
			b.t.Error("a bell resonates for a raider at 46 blocks alone")
		}
		others := []*entity.Entity{b.summon("vex", at(20.5, 64, 0.5), "{NoAI:1b}"), b.summon("vindicator", at(50.5, 64, 0.5), "{NoAI:1b}"), b.all("pillager")[0]}
		close := []*entity.Entity{b.summon("witch", at(-29.5, 64, 0.5), "{NoAI:1b}"), b.summon("ravager", at(0.5, 64, 40.5), "{NoAI:1b}"), others[2]}
		b.ears.refuse = nil
		rings()
		late := b.summon("evoker", at(9.5, 64, 9.5), "{NoAI:1b}")
		if b.pass(5); hums() != 0 {
			b.t.Error("the bell resonates at once")
		}
		if b.pass(1); hums() != 1 || b.sounds("block.bell.resonate")[0].at != at(0.5, 64.5, 0.5) {
			b.t.Fatalf("the bell resonates %d times", hums())
		}
		b.pass(bellHums - 1)
		for _, e := range close {
			if glows(e) {
				b.t.Error("raiders glow too early")
			}
		}
		b.pass(1)
		for _, e := range close {
			if x := entities.LivingOf(e).Effects(); len(x) != 1 || x[0].Ticks != bellGlows || x[0].Flags != entities.Visible|entities.Icon {
				b.t.Errorf("a raider at %v has %+v", e.Body.Pos, x)
			}
		}
		if glows(others[0]) || glows(others[1]) || glows(late) {
			b.t.Error("others glow, too")
		}
		b.pass(bellGlows + 1)

		rings()
		b.pass(26)
		if b.use(p, pos(0, 64, 0), geom.South); !b.quietFor(bellHums, func() bool { return glows(close[0]) }) || hums() != 1 {
			b.t.Error("a second stroke changes nothing")
		}
		if b.pass(1); !glows(close[0]) {
			b.t.Error("nobody glows after a second stroke")
		}
		b.pass(bellGlows + 1)

		rings()
		b.pass(10)
		b.set(0, 64, 0, "air")
		if b.pass(60); glows(close[0]) || len(b.land.bells) != 0 {
			b.t.Error("a bell that is gone shows raiders")
		}
	})
}

// TestBellsKnowSinceWhenTheyHum counts the ticks between the hum and the light of the raiders.
func TestBellsKnowSinceWhenTheyHum(t *testing.T) {
	eachVersion(t, func(b *lab) {
		bell := pos(0, 64, 0)
		b.set(0, 64, 0, "bell[attachment=floor,facing=north]")
		p := b.join("Anna", at(0.5, 64, 2.5))
		b.summon("pillager", at(9.5, 64, 0.5), "{NoAI:1b}")
		b.use(p, bell, geom.South)
		if b.pass(bellWaits - 1); b.s.Hums(b.land.Level, bell) != -1 {
			b.t.Error("the bell hums at once")
		}
		for _, since := range []int{1, 10, bellHums - 11} {
			before := b.s.Hums(b.land.Level, bell)
			if b.pass(since); b.s.Hums(b.land.Level, bell) != before+int64(since) {
				b.t.Errorf("%d ticks later the bell hums for %d ticks instead of %d", since, b.s.Hums(b.land.Level, bell), before)
			}
		}
		if b.s.Hums(b.land.Level, pos(1, 64, 0)) != -1 {
			b.t.Error("the block beside it hums")
		}
		if b.pass(1); b.s.Hums(b.land.Level, bell) != -1 {
			b.t.Error("the bell hums for ever")
		}
	})
}

// quietFor lets some ticks pass and reports whether nothing happens in them.
func (b *lab) quietFor(ticks int, happens func() bool) bool {
	for range ticks {
		if b.pass(1); happens() {
			return false
		}
	}
	return true
}

// TestBellsRemember has villagers and raiders who come between two strokes. A bell looks for them only when its last look is more
// than 60 ticks old.
func TestBellsRemember(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.set(0, 64, 0, "bell[attachment=floor,facing=north]")
		p := b.join("Anna", at(0.5, 64, 2.5))
		rings := func() {
			b.t.Helper()
			if !b.use(p, pos(0, 64, 0), geom.South) {
				b.t.Fatal("the bell does not ring")
			}
		}
		hums := func() int { return len(b.sounds("block.bell.resonate")) }
		glows := func(e *entity.Entity) bool { return entities.LivingOf(e).Effect(b.s.known.glowing) > 0 }
		rings()
		first := b.summon("pillager", at(-25.5, 64, 0.5), "{NoAI:1b}")
		for range 2 {
			b.pass(30)
			rings()
		}
		if b.pass(30); hums() != 0 {
			b.t.Error("the bell knows who has come")
		}
		rings()
		if b.pass(bellWaits); hums() != 1 {
			b.t.Error("the bell does not look again")
		}
		second := b.summon("vindicator", at(-20.5, 64, 0.5), "{NoAI:1b}")
		b.pass(24)
		rings()
		third := b.summon("evoker", at(20.5, 64, 0.5), "{NoAI:1b}")
		if b.pass(30); hums() != 1 || glows(first) {
			b.t.Error("a stroke does not make it wait")
		}
		rings()
		if b.until("somebody glows", bellHums+1, func() bool { return glows(first) }); glows(second) || glows(third) {
			b.t.Error("those who came later glow")
		}
	})
}

// TestBellsRenewTheirLook goes on with strokes before the raiders glow.
func TestBellsRenewTheirLook(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.set(0, 64, 0, "bell[attachment=floor,facing=north]")
		p := b.join("Anna", at(0.5, 64, 2.5))
		b.summon("pillager", at(-25.5, 64, 0.5), "{NoAI:1b}")
		b.use(p, pos(0, 64, 0), geom.South)
		late := b.summon("vindicator", at(-20.5, 64, 0.5), "{NoAI:1b}")
		b.pass(30)
		b.use(p, pos(0, 64, 0), geom.South)
		b.pass(31)
		b.use(p, pos(0, 64, 0), geom.South)
		if n := b.until("the last one glows", 200, func() bool { return entities.LivingOf(late).Effect(b.s.known.glowing) > 0 }); n != bellHums+1 {
			b.t.Errorf("it glows %d ticks after the last stroke", n)
		}
	})
}

// TestBellsAlarmVillagers has a villager who comes after the first stroke. The second one tells it nothing, the third one does.
func TestBellsAlarmVillagers(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.set(0, 64, 0, "bell[attachment=floor,facing=north]")
		b.set(40, 64, 0, "red_bed[facing=north,part=head]")
		b.set(40, 64, 1, "red_bed[facing=north,part=foot]")
		p := b.join("Anna", at(0.5, 64, 2.5))
		b.use(p, pos(0, 64, 0), geom.South)
		e := b.summon("villager", at(20.5, 64, 0.5), "{PersistenceRequired:1b}")
		atBed := func() bool { return apart(e.Body.Pos, at(40.5, 64.5, 0.5)) < 3 }
		b.pass(5)
		b.use(p, pos(0, 64, 0), geom.South)
		if !b.quietFor(140, atBed) { // too short to stroll there
			b.t.Error("a villager who has just come runs to the bed")
		}
		b.use(p, pos(0, 64, 0), geom.South)
		b.until("the villager is at the bed", bellAlarms, atBed)
	})
}

// TestOthersHearOfBells has somebody who chooses whom a bell shows.
func TestOthersHearOfBells(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.set(0, 64, 0, "bell[attachment=floor,facing=north]")
		p := b.join("Anna", at(0.5, 64, 2.5))
		glows := func(e *entity.Entity) bool { return entities.LivingOf(e).Effect(b.s.known.glowing) > 0 }
		raider, cow := b.summon("pillager", at(9.5, 64, 0.5), "{NoAI:1b}"), b.summon("cow", at(-9.5, 64, 0.5), "{NoAI:1b}")
		for _, refuse := range []bool{true, false} {
			c := &crier{refuse: refuse, more: []*entity.Entity{cow}}
			b.s.herald = c
			b.use(p, pos(0, 64, 0), geom.South)
			if b.pass(bellWaits + bellHums); !slices.Equal(c.calls, []string{"resonating 1", "revealing"}) {
				b.t.Errorf("asked %q", c.calls)
			}
			if glows(raider) == refuse || !glows(cow) {
				b.t.Errorf("refused %t: the raider glows %t, the cow %t", refuse, glows(raider), glows(cow))
			}
			b.pass(bellGlows + 1)
		}
	})
}
