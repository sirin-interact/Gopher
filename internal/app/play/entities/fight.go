package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Pain is a hit that something alive remembers. Who was to blame may be gone since then.
type Pain struct {
	Type       registry.ID
	By, Direct entity.ID
	At         *geom.Vec3
	Amount     float32
	Fallen     float32

	cause *entity.Entity // who or what is to blame, also when it is gone
	from  string         // what it fell from, see fallsFrom
}

// fight holds the hits since the last pause.
type fight struct {
	pains       []Pain
	since, last int32 // ages
	met         bool  // another being has hit it
}

const (
	painPause  = 100
	fightPause = 300
	mostPains  = 128
)

func (f *fight) over(now int32) bool {
	if f.met {
		return now-f.last > fightPause
	}
	return now-f.last > painPause
}

func (s *Entities) record(e *entity.Entity, l *Living, src *Source, amount float32) {
	p := Pain{Type: src.Type, At: src.At, Amount: amount, Fallen: float32(l.Fallen), cause: s.causeOf(src), from: s.fallsFrom(e, l)}
	if src.By != nil {
		p.By = src.By.ID
	}
	if src.Direct != nil {
		p.Direct = src.Direct.ID
	}
	l.suffer(e, p, LivingOf(src.By) != nil)
}

func (l *Living) suffer(e *entity.Entity, p Pain, met bool) {
	f := l.fight
	if f == nil || f.over(e.Age) {
		f = &fight{}
		l.fight = f
	}
	if met && !f.met {
		f.met, f.since = true, e.Age
	}
	if len(f.pains) == mostPains {
		f.pains = append(f.pains[:0], f.pains[1:]...)
	}
	f.pains, f.last = append(f.pains, p), e.Age
}

// Fight returns the hits that something alive remembers, and for how many ticks another being has been hitting it.
func (l *Living) Fight(e *entity.Entity) (pains []Pain, met bool, ticks int32) {
	f := l.fight
	if f == nil || f.over(e.Age) {
		return nil, false, 0
	}
	if f.met {
		ticks = e.Age - f.since
	}
	return f.pains, f.met, ticks
}

// LastHit returns the age at which something hit it last.
func (l *Living) LastHit() int32 {
	if l.fight == nil {
		return 0
	}
	return l.fight.last
}

// Remember replaces the hits that something alive remembers.
func (s *Entities) Remember(e *entity.Entity, pains []Pain) {
	l := LivingOf(e)
	if l == nil {
		return
	}
	l.fight = &fight{last: l.LastHit()}
	for _, p := range pains {
		if p.cause = s.roomOf(e).ents.ByID(p.By); p.cause == nil {
			p.cause = s.causeOf(&Source{Direct: s.roomOf(e).ents.ByID(p.Direct)})
		}
		l.suffer(e, p, LivingOf(p.cause) != nil)
	}
}
