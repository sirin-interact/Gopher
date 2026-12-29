package progress

import (
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const savedLate = "Gopher.LateRewards" // advancements whose functions have not run

// errand is the function of an advancement that a player has earned.
type errand struct {
	p  *entities.Player
	of key.Key
}

// late holds the functions that wait for another tick, each of them once.
type late struct {
	list []errand
	has  map[errand]bool
}

func (l *late) add(x errand) {
	if l.has[x] {
		return
	}
	if l.has == nil {
		l.has = map[errand]bool{}
	}
	l.has[x], l.list = true, append(l.list, x)
}

// Through sets what runs the functions of rewards. first is false when another one led to it. One that has not run waits, and over ends all it led to.
func (s *Service) Through(gate func(tick uint64, function key.Key, first bool, run func()) (ran, over bool)) {
	s.gate = gate
}

func (s *Service) run(p *entities.Player, a *advancement, first bool) (ran, over bool) {
	run := func() {
		if a.reward.function != "" {
			s.env.Run(p, a.reward.function)
		}
	}
	if s.gate != nil {
		return s.gate(s.tick, a.reward.function, first, run)
	}
	run()
	return true, false
}

// runLate begins a tick with those who wait, and in order, so that nobody waits for ever.
func (s *Service) runLate() {
	l := &s.late
	for range len(l.list) {
		all := l.list
		x := all[0]
		st, a := s.players[x.p.ID], s.tree.byName[x.of]
		l.list = all[1:] // before it runs, because it may make the player leave, who is saved then
		delete(l.has, x)
		switch {
		case st == nil:
		case !st.joined || a == nil || s.env.Run == nil: // the data may have it again when the player comes back
			l.add(x)
		default:
			if ran, _ := s.run(x.p, a, true); !ran {
				l.list, l.has[x] = all, true
				return
			}
		}
	}
}

func (s *Service) saveLate(p *entities.Player, c *nbt.Compound) {
	list := nbt.NewList(nbt.String)
	for _, x := range s.late.list {
		if x.p == p {
			list.Append(string(x.of))
		}
	}
	if list.Len() > 0 && !s.env.Unsaved {
		c.Put(savedLate, list)
	}
}

func (s *Service) loadLate(p *entities.Player, saved *nbt.Compound) {
	list, _ := saved.List(savedLate)
	saved.Delete(savedLate)
	for i := range list.Len() {
		if name, ok := list.Items[i].(string); ok {
			s.late.add(errand{p, key.Key(name)})
		}
	}
}
