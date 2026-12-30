package entities

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// filed says which file has somebody. Whoever goes from one chunk to another is in the files of both, or of none, until both are saved, and
// would be there twice or not at all after a crash. So as soon as one of them is saved, the other one has to follow. What a player rides alone
// belongs to the file of the player.
type filed struct {
	who  *entity.Entity
	lot  lot
	held bool   // by that file
	last uint64 // number of the last call of file that has seen it
}

// lot is a chunk of a level or, when by is not nil, the file of a player.
type lot struct {
	level int16
	at    geom.ChunkPos
	by    *Player
}

// File takes down who is in the file of a chunk now.
func (s *Entities) File(l *tick.Level, p geom.ChunkPos, saved []*entity.Entity) {
	s.file(lot{level: l.Index, at: p}, s.rooms[l.Index].ents, saved)
}

func (s *Entities) file(here lot, ents *entity.Index, saved []*entity.Entity) {
	before := s.files[here]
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
	if _, ok := s.wanted[here]; ok {
		delete(s.wanted, here)
		s.adrift = slices.DeleteFunc(s.adrift, func(f *filed) bool { // whoever is here and not in the file is one of too many
			at, ok := s.lotOf(f.who)
			return !ok || f.held || at == here
		})
	}
	if len(now) == 0 {
		delete(s.files, here)
		return
	}
	s.files[here] = now
}

// lotOf returns the file that gets an entity.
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
	if by := s.keeper(r, e); by != nil {
		return lot{by: by}, true
	}
	return lot{level: r.Level.Index, at: entity.ChunkAt(e.Body.Pos)}, true
}

// keeper returns the player whose file has what it rides, nil when nobody rides on e or more than one player does.
func (s *Entities) keeper(r *room, e *entity.Entity) *Player {
	if len(e.Riders) == 0 || s.crew(r, e, 0) != 1 {
		return nil
	}
	for i := 0; i < len(e.Riders); i++ {
		o := r.ents.ByID(e.Riders[i])
		if p, ok := entityLogic[*Player](o); ok {
			if root, _ := s.stackOf(p); root == nil || s.byBody[p.ID] != p {
				return nil
			}
			return p
		}
		if o != nil && s.crew(r, o, 0) == 1 {
			e, i = o, -1
		}
	}
	return nil
}

// lasts reports whether somebody would miss an entity. Monsters come and go, and so does what lies around.
func (s *Entities) lasts(e *entity.Entity) bool {
	if m, ok := e.Logic.(*Mob); ok {
		return s.herds[e.Type] == sleepless || s.data.Categories[s.Types.Info(e.Type).Category].Persistent || m.remains(e)
	}
	return LivingOf(e) != nil || isVessel(e) || s.shows(e.Type)
}

// Stale calls chunk and player for the files that have to be written because another one was. It names those with somebody whom no file has
// until one does. player may save at once.
func (s *Entities) Stale(chunk func(level int16, p geom.ChunkPos), player func(*Player)) {
	for _, x := range s.stale {
		s.follows(x, chunk)
	}
	s.stale = s.stale[:0]
	clear(s.wanted)
	s.adrift = slices.DeleteFunc(s.adrift, func(f *filed) bool {
		at, ok := s.lotOf(f.who)
		if !ok || f.held {
			return true
		}
		s.wanted[at] = struct{}{}
		s.follows(at, chunk)
		return false
	})
	if len(s.late) == 0 {
		return
	}
	late := s.late
	s.late = nil
	for _, p := range late {
		player(p)
	}
}

func (s *Entities) follows(x lot, chunk func(level int16, p geom.ChunkPos)) {
	if x.by == nil {
		chunk(x.level, x.at)
	} else if !slices.Contains(s.late, x.by) {
		s.late = append(s.late, x.by)
	}
}
