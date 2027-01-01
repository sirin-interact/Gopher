package session

import (
	"cmp"
	"encoding/binary"
	"slices"
	"time"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/platform/buf"
)

// Parts of out.PlayerInfo.
const (
	tabAdd     = 1 << 0
	tabSession = 1 << 1
	tabMode    = 1 << 2
	tabListed  = 1 << 3
	tabLatency = 1 << 4
	tabName    = 1 << 5
	tabOrder   = 1 << 6
	tabHat     = 1 << 7
	tabAll     = tabAdd | tabSession | tabMode | tabListed | tabLatency | tabName | tabOrder | tabHat
)

const hatLayer = 1 << 6 // of in.Settings.SkinParts

func (p *Player) entry() out.InfoEntry {
	e := out.InfoEntry{ID: p.profile.ID, Name: cmp.Or(p.tab.name, p.profile.Name), Properties: p.profile.Properties, Mode: int32(p.mode), Listed: true,
		Latency: p.latency.Load(), Shown: p.tab.shown, Order: p.tab.order, Hat: p.tab.hat}
	if !p.proof.expired {
		e.Session = p.proof.session
	}
	return e
}

func (p *Player) hat() bool { return p.settings.SkinParts&hatLayer != 0 }

// card returns the frame that adds p to the list of a client. It is made once, since everybody who joins needs all of them.
func (p *Player) card() *buf.Frame {
	if s := p.proof.session; s != nil && !p.proof.expired && s.Expired(time.Now().UnixMilli()) {
		p.proof.expired = true
		p.dropCard()
	}
	if p.tab.card == nil {
		p.tab.card = p.s.opt.Publisher.Frame(&out.PlayerInfo{Mask: tabAll, Entries: []out.InfoEntry{p.entry()}})
	}
	return p.tab.card
}

func (p *Player) dropCard() {
	if p.tab.card != nil {
		p.tab.card.Release()
		p.tab.card = nil
	}
}

// listedFor reports whether p belongs on the list of another client.
func (p *Player) listedFor(to *Player) bool {
	return p.tab.ready && to.tab.ready && !to.viewer.Hides(p.profile.ID)
}

// introduce puts p on the list of another client.
func (p *Player) introduce(to *Player) {
	if !p.listedFor(to) {
		return
	}
	if card := p.card(); card != nil {
		to.viewer.Queue(card)
	}
}

// tabChanged sends some parts of the line of p to everybody who has it.
func (p *Player) tabChanged(parts uint8) {
	if p.gone {
		return
	}
	p.dropCard()
	p.tell(&out.PlayerInfo{Mask: parts, Entries: []out.InfoEntry{p.entry()}})
}

// tell sends m to everybody who has p on the list.
func (p *Player) tell(m out.Message) {
	if p.tab.ready {
		p.s.opt.Publisher.Acquainted(p.profile.ID, m)
	}
}

// SetTabName changes how the list of players shows p, nil for the name of the account.
func (p *Player) SetTabName(name *text.Text) {
	p.tab.shown = name
	p.tabChanged(tabName)
}

// SetTabOrder moves p in the list of players, higher numbers to the top.
func (p *Player) SetTabOrder(order int32) {
	p.tab.order = order
	p.tabChanged(tabOrder)
}

// SetProfile changes the name and the skin that clients show. The account, its data and its rights stay the same.
func (p *Player) SetProfile(name string, properties []out.Property) {
	if p.gone {
		return
	}
	p.tab.name, p.profile.Properties = name, properties
	p.dropCard()
	if !p.tab.ready { // nobody has seen the player yet
		return
	}
	// Clients read the skin when they first show somebody, so all of them have to begin again, also the one of the player.
	p.tell(&out.PlayerInfoRemove{IDs: [][16]byte{p.profile.ID}})
	for _, other := range p.s.players {
		p.introduce(other)
	}
	p.s.opt.Publisher.Renew(p.level, p.body)
	if !p.spawn(KeepAttributes | KeepMetadata) {
		return
	}
	p.settle()
	for _, id := range [...]entity.ID{p.body.Vehicle, p.body.ID} {
		if e := p.level.Ents.ByID(id); e != nil && len(e.Riders) > 0 {
			m := &out.Passengers{ID: int32(id)}
			for _, r := range e.Riders {
				m.Riders = append(m.Riders, int32(r))
			}
			p.viewer.Send(m)
		}
	}
}

// latencies returns the message that brings the latencies of a list up to date, without the players that to does not see.
func (s *Service) latencies(to *Player) *out.PlayerInfo {
	m := &out.PlayerInfo{Mask: tabLatency}
	for _, p := range s.players {
		if !to.viewer.Hides(p.profile.ID) {
			m.Entries = append(m.Entries, out.InfoEntry{ID: p.profile.ID, Latency: p.latency.Load()})
		}
	}
	return m
}

// mostLists is how many different lists are kept at once to be shared.
const mostLists = 32

// sendLatencies brings the lists of everybody up to date. Those who have the same players hidden share a frame, because a plugin usually
// hides somebody from nearly everybody.
func (s *Service) sendLatencies() {
	lists := map[string]*buf.Frame{} // by the ids of who is hidden
	var hidden []entity.ID
	var name []byte
	for _, p := range s.players {
		name = name[:0]
		if p.viewer.HidesAnybody() {
			hidden = hidden[:0]
			for id := range p.viewer.Hidden() {
				if other := s.byID[id]; other != nil {
					hidden = append(hidden, other.body.ID)
				}
			}
			slices.Sort(hidden)
			for _, id := range hidden {
				name = binary.LittleEndian.AppendUint32(name, uint32(id))
			}
		}
		list, known := lists[string(name)]
		if !known {
			if len(lists) == mostLists {
				p.viewer.Send(s.latencies(p))
				continue
			}
			list = s.opt.Publisher.Frame(s.latencies(p))
			lists[string(name)] = list
		}
		if list != nil {
			p.viewer.Queue(list)
		}
	}
	for _, list := range lists {
		if list != nil {
			list.Release()
		}
	}
}

// Hide makes an entity invisible for p. A player also disappears from the list of players.
func (p *Player) Hide(e *entity.Entity) {
	if p.gone || e == p.body || p.viewer.Hides(e.UUID) {
		return
	}
	if other := p.s.byBody[e.ID]; other != nil && other.listedFor(p) {
		p.viewer.Send(&out.PlayerInfoRemove{IDs: [][16]byte{e.UUID}})
	}
	p.viewer.Hide(e.UUID)
}

func (p *Player) Show(e *entity.Entity) {
	if p.gone || !p.viewer.Hides(e.UUID) {
		return
	}
	p.viewer.Show(e.UUID)
	if other := p.s.byBody[e.ID]; other != nil {
		other.introduce(p)
	}
}
