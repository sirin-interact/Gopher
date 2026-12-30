package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// steedRange is between which values an attribute of new mounts is.
type steedRange struct{ least, most float64 }

var (
	steedHealth     = steedRange{15, 30}
	horseSpeed      = steedRange{0.1125, 0.3375}
	horseJump       = steedRange{0.4, 1}
	zombieHorseRuns = steedRange{0.2135, 0.2846}
	zombieHorseJump = steedRange{0.5, 0.7}
)

const (
	horseColors   = 7
	horseMarkings = 5
	markingsShift = 8
	horseFamily   = 8.0 // blocks around a new horse in which others give it their color

	horseBabies = 0.2
	foalSpread  = 0.3 // of the range, for parents that are alike
)

// luck is the middle of three throws, so that what is in the middle is more common.
func (s *Entities) luck() float64 {
	return (s.rand.Float64() + s.rand.Float64() + s.rand.Float64()) / 3
}

func (r steedRange) at(luck float64) float64 { return r.least + (r.most-r.least)*luck }

// foal returns what the child of parents with the values a and b has.
func (r steedRange) foal(a, b, luck float64) float64 {
	v := (math.Abs(a-b)+(r.most-r.least)*foalSpread)*(luck-0.5) + (a+b)/2
	if v > r.most {
		v = 2*r.most - v
	} else if v < r.least {
		v = 2*r.least - v
	}
	return min(max(v, r.least), r.most)
}

func horseBorn(s *Entities, e *entity.Entity, _ *Mob, b *birth) {
	if look, ok := e.Extra.Int32("Variant"); ok && b.why == Naturally && s.data.Entities[e.Type].Class == "Horse" {
		color := look & (1<<markingsShift - 1)
		e.Extra.Put("Variant", look-color+s.herdColor(b, e, color))
	}
	s.mountLitter(e, b, horseBabies)
}

// mountLitter makes a share of the mounts babies that appear by themselves.
func (s *Entities) mountLitter(e *entity.Entity, b *birth, share float64) {
	if b.why == Naturally {
		s.litter(e, share)
	}
}

// herdColor returns the color of a horse nearby, so that a herd looks alike.
func (s *Entities) herdColor(b *birth, e *entity.Entity, color int32) int32 {
	b.level.Ents.InBox(entity.Grow(e.Body.Box(), horseFamily, horseFamily, horseFamily), func(o *entity.Entity) bool {
		if o.Type != e.Type || o == e {
			return true
		}
		color = number(o.Extra, "Variant", color) & (1<<markingsShift - 1)
		return false
	})
	return color
}

// horsePairs reports whether two of the horses and donkeys can have a foal.
func horsePairs(a, b *entity.Entity) bool {
	return horseLoves(a) && horseLoves(b)
}

func horseLoves(e *entity.Entity) bool {
	m, ok := e.Logic.(*Mob)
	return ok && m.kind != nil && (m.kind.voice == "horse" || m.kind.voice == "donkey")
}

func horseBegets(s *Entities, a, b *entity.Entity) registry.ID {
	if a.Type == b.Type {
		return a.Type
	}
	return s.Types.ID("minecraft:mule")
}

func horseBears(s *Entities, child, a, b *entity.Entity) {
	s.steedTakesAfter(child, a, b)
	if s.data.Entities[child.Type].Class == "Horse" {
		one, two := number(a.Extra, "Variant", 0), number(b.Extra, "Variant", 0)
		child.Extra.Put("Variant", foalLook(one, two, s.rand.Int32N(9), s.rand.Int32N(5), s.rand.Int32N(horseColors), s.rand.Int32N(horseMarkings)))
	}
}

const steedMost = 1024 // more health than any has

// steedTakesAfter mixes what the parents of a horse or a llama can do.
func (s *Entities) steedTakesAfter(child, a, b *entity.Entity) {
	s.steedInherits(s.known.maxHealth, steedHealth, child, a, b)
	s.steedInherits(s.known.speed, horseSpeed, child, a, b)
	s.steedInherits(s.known.jumpStrength, horseJump, child, a, b)
	s.SetHealth(child, steedMost)
}

func (s *Entities) steedInherits(id registry.ID, r steedRange, child, a, b *entity.Entity) {
	of := func(e *entity.Entity) float64 { return e.Logic.(*Mob).Base(id) }
	child.Logic.(*Mob).SetBase(id, r.foal(of(a), of(b), s.luck()))
}

// foalLook mixes the looks of two horses. One of nine foals has a color of its own, and one of five its own markings.
func foalLook(one, two, colors, markings, color, marking int32) int32 {
	const mask = 1<<markingsShift - 1
	switch {
	case colors < 4:
		color = one & mask
	case colors < 8:
		color = two & mask
	}
	switch {
	case markings < 2:
		marking = one >> markingsShift
	case markings < 4:
		marking = two >> markingsShift
	}
	return color | marking<<markingsShift
}

// mountVoiceOf returns the voice of foals where this version has one.
func (s *Entities) mountVoiceOf(young string) string {
	if s.data.ID(sounds, key.Key("minecraft:entity."+young+".hurt")) == registry.None {
		return ""
	}
	return young
}
