package encounters

import (
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Operations of out.BossBar.
const (
	barAdd uint8 = iota
	barRemove
	barProgress
	barTitle
	barStyle
	barFlags
)

// bar is a boss bar. Its color, style and flags are set before it is shown for the first time.
type bar struct {
	color, style, flags uint8

	id      [16]byte // new in each run of the server
	title   text.Text
	value   float32
	viewers map[entity.ID]bool

	// What plugins want.
	hidden bool
	other  *retitled          // or nil
	wishes map[entity.ID]bool // who always sees it, and who never does
}

// show brings the bar to all players closer than gain, and keeps it with them until they are farther away than keep.
func (b *bar) show(s *Service, l *land, at geom.Vec3, gain, keep float64, title text.Text, value float32) {
	b.showTo(s, title, value, func(p *entities.Player, has bool) bool {
		reach := gain
		if has {
			reach = keep
		}
		return s.env.Entities().Level(p.Entity) == l.Level && apart(p.Body.Pos, at) < reach
	})
}

// showTo brings the bar to the living players that see it. Clients end the connection when they hear of a bar that they do not have,
// so nothing else may send one.
func (b *bar) showTo(s *Service, title text.Text, value float32, sees func(p *entities.Player, has bool) bool) {
	if !(value > 0) { // or it is no number
		value = 0
	}
	value = min(value, 1)
	was, moved := b.titled(b.title), value != b.value
	b.title, b.value = title, value
	title = b.titled(title)
	renamed := !nbt.Equal(title.Value, was.Value)
	if b.hidden {
		b.hide(s)
		return
	}
	for b.id == ([16]byte{}) {
		b.id = s.newUUID()
	}
	ents := s.env.Entities()
	for id := range b.viewers {
		if ents.PlayerByID(id) == nil {
			delete(b.viewers, id)
		}
	}
	for id := range b.wishes {
		if ents.PlayerByID(id) == nil {
			delete(b.wishes, id)
		}
	}
	for _, p := range ents.Players() {
		has := b.viewers[p.ID]
		sees := p.Client != nil && !p.Dead() && sees(p, has)
		if wish, ok := b.wishes[p.ID]; ok {
			sees = wish && p.Client != nil
		}
		switch {
		case sees && !has:
			if b.viewers == nil {
				b.viewers = map[entity.ID]bool{}
			}
			b.viewers[p.ID] = true
			p.Client.Send(&out.BossBar{ID: b.id, Op: barAdd, Title: title, Value: value, Color: b.color, Style: b.style, Flags: b.flags})
		case sees:
			if renamed {
				p.Client.Send(&out.BossBar{ID: b.id, Op: barTitle, Title: title})
			}
			if moved {
				p.Client.Send(&out.BossBar{ID: b.id, Op: barProgress, Value: value})
			}
		case has:
			b.takeFrom(s, p.ID)
		}
	}
}

func (b *bar) hide(s *Service) {
	for id := range b.viewers {
		b.takeFrom(s, id)
	}
}

func (b *bar) takeFrom(s *Service, id entity.ID) {
	delete(b.viewers, id)
	if p := s.env.Entities().PlayerByID(id); p != nil && p.Client != nil {
		p.Client.Send(&out.BossBar{ID: b.id, Op: barRemove})
	}
}

// translate returns a text that clients have in their own language, with what they put into its gaps.
func translate(name string, with ...string) text.Text {
	c := nbt.NewCompound().Put("translate", name)
	if len(with) > 0 {
		list := nbt.NewList(nbt.String)
		for _, part := range with {
			list.Append(part)
		}
		c.Put("with", list)
	}
	return text.Text{Value: c}
}
