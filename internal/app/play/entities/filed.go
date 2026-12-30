package entities

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// filed says which chunk has somebody in its file. Whoever goes from one chunk to another is in the files of both, or of none, until both are
// saved, and would be there twice or not at all after a crash. So as soon as one of them is saved, the other one has to follow.
type filed struct {
	who  *entity.Entity
	lot  lot
	held bool   // by that file
	last uint64 // number of the last call of File that has seen it
}

// lot is a chunk of a level.
type lot struct {
	level int16
	at    geom.ChunkPos
}

// File takes down who is in the file of a chunk now.
func (s *Entities) File(l *tick.Level, p geom.ChunkPos, saved []*entity.Entity) {
	here := lot{l.Index, p}
	before := s.files[here]
	ents := s.rooms[l.Index].ents
	if len(before)+len(saved) == 0 {
		return
	}
	s.filings++
	var now []*filed
	var add func(e *entity.Entity)
	add = func(e *entity.Entity) {
		f, known := e.Filed.(*filed)
		switch lasts := s.lasts(e); {
		case lasts:
			if !known {
				f = &filed{}
				e.Filed = f
			}
			if f.held && f.lot != here {
				s.stale = append(s.stale, f.lot)
			}
			f.who, f.lot, f.held, f.last = e, here, true, s.filings
			now = append(now, f)
		case known:
			f.held, f.last, e.Filed = false, s.filings, nil
		}
		for _, id := range e.Riders {
			if o := ents.ByID(id); o != nil && !isPlayer(o) && !Fleeting(o) {
				add(o)
			}
		}
	}
	for _, e := range saved {
		add(e)
	}
	for _, f := range before {
		if f.last == s.filings || !f.held || f.lot != here {
			continue
		}
		f.held = false
		s.adrift = append(s.adrift, f)
	}
	s.adrift = slices.DeleteFunc(s.adrift, func(f *filed) bool { // whoever is here and not in the file is one of too many
		at, ok := s.lotOf(f.who)
		return !ok || f.held || at == here
	})
	if len(now) == 0 {
		delete(s.files, here)
		return
	}
	s.files[here] = now
}

// unfile lets the chunks follow whose files have somebody that belongs to the file of a player now.
func (s *Entities) unfile(list []*entity.Entity) {
	for _, e := range list {
		if f, ok := e.Filed.(*filed); ok && f.held {
			f.held = false
			s.stale = append(s.stale, f.lot)
		}
	}
}

// lotOf returns the chunk whose file gets an entity.
func (s *Entities) lotOf(e *entity.Entity) (lot, bool) {
	r := s.roomOf(e)
	if !alive(e) || r == nil || Fleeting(e) {
		return lot{}, false
	}
	for range deepestStack {
		v := r.ents.ByID(e.Vehicle)
		if v == nil || isPlayer(v) {
			break
		}
		e = v
	}
	return lot{r.Level.Index, entity.ChunkAt(e.Body.Pos)}, true
}

// lasts reports whether somebody would miss an entity. Monsters come and go, and so does what lies around.
func (s *Entities) lasts(e *entity.Entity) bool {
	if m, ok := e.Logic.(*Mob); ok {
		return s.herds[e.Type] == sleepless || s.data.Categories[s.Types.Info(e.Type).Category].Persistent || m.remains(e)
	}
	return LivingOf(e) != nil || isVessel(e) || s.shows(e.Type)
}

// Stale calls f for the chunks that have to be saved because another one was. It names those with somebody whom no file has until one does.
func (s *Entities) Stale(f func(level int16, p geom.ChunkPos)) {
	for _, x := range s.stale {
		f(x.level, x.at)
	}
	s.stale = s.stale[:0]
	s.adrift = slices.DeleteFunc(s.adrift, func(x *filed) bool {
		at, ok := s.lotOf(x.who)
		if !ok || x.held {
			return true
		}
		f(at.level, at.at)
		return false
	})
}
