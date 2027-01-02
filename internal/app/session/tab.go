package session

import (
	"cmp"
	"math"
	"math/bits"
	"slices"
	"sync/atomic"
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

func (p *Player) entry(now int64) out.InfoEntry {
	e := out.InfoEntry{ID: p.profile.ID, Name: cmp.Or(p.tab.name, p.profile.Name), Properties: p.profile.Properties, Mode: int32(p.mode), Listed: true,
		Latency: p.latency.Load(), Shown: p.tab.shown, Order: p.tab.order, Hat: p.tab.hat}
	if s := p.proof.session; s != nil && !p.proof.expired {
		if s.Expired(now) {
			p.proof.expired = true
			p.changed()
		} else {
			e.Session = s
		}
	}
	return e
}

func (p *Player) hat() bool { return p.settings.SkinParts&hatLayer != 0 }

// tabGroup is some players who follow each other on the list. It keeps what newcomers get about them until that changes, so somebody
// who comes, leaves or changes costs no more than the own group. Two neighbours hold more than tabGroupSize together.
type tabGroup struct {
	members []*Player
	lines   *buf.Frame // everything about them, nil when it has to be made again
	expires int64      // earliest expiry of a chat session in lines
	pings   *buf.Frame
	moved   atomic.Bool // a ping is another one than in pings
}

const tabGroupSize = 32

// drop gives up frames that are out of date.
func drop(frames ...**buf.Frame) {
	for _, f := range frames {
		if *f != nil {
			(*f).Release()
			*f = nil
		}
	}
}

// enlist puts a player at the end of the list.
func (s *Service) enlist(p *Player) {
	last := len(s.groups) - 1
	if last < 0 || len(s.groups[last].members) == tabGroupSize {
		if last++; last == 0 {
			s.told = 1 // in this round, because the newcomer brings the only news
		}
		s.groups = append(s.groups, &tabGroup{})
	}
	p.joinGroup(s.groups[last])
}

func (p *Player) joinGroup(g *tabGroup) {
	g.members = append(g.members, p)
	p.tab.group.Store(g)
	drop(&g.lines, &g.pings)
}

func (s *Service) delist(p *Player) {
	g := p.tab.group.Swap(nil)
	if g == nil {
		return
	}
	g.members = slices.DeleteFunc(g.members, func(o *Player) bool { return o == p })
	drop(&g.lines, &g.pings)
	i := slices.Index(s.groups, g)
	if len(g.members) == 0 {
		s.dropGroup(i)
		return
	}
	for _, i := range [...]int{i, i - 1} {
		if i < 0 || i+1 == len(s.groups) || len(s.groups[i].members)+len(s.groups[i+1].members) > tabGroupSize {
			continue
		}
		for _, o := range s.groups[i+1].members {
			o.joinGroup(s.groups[i])
		}
		if s.told == i+1 {
			s.told = i // half of them have yet to be told
		}
		s.dropGroup(i + 1)
		return
	}
}

func (s *Service) dropGroup(i int) {
	g := s.groups[i]
	drop(&g.lines, &g.pings)
	if s.groups = slices.Delete(s.groups, i, i+1); s.told > i {
		s.told--
	}
}

// changed makes the next newcomer get another line about p.
func (p *Player) changed() {
	if g := p.tab.group.Load(); g != nil {
		drop(&g.lines)
	}
}

func (p *Player) joinList() {
	now := time.Now().UnixMilli()
	p.s.enlist(p)
	// Only the clients already listed get this announcement. The new one
	// learns of itself exactly once, in the initial list below.
	p.tell(&out.PlayerInfo{Mask: tabAll, Entries: []out.InfoEntry{p.entry(now)}})
	p.viewer.SetListed()
	p.sendList(now)
}

// listMessage is for what is encoded before the next call.
func (s *Service) listMessage(mask uint8) *out.PlayerInfo {
	m := &s.tabList
	m.Mask, m.Entries = mask, m.Entries[:0]
	return m
}

// sendList tells p of everybody it may know. The lines may have older pings, so these follow.
func (p *Player) sendList(now int64) {
	s := p.s
	for _, g := range s.groups {
		if p.hidesIn(g) {
			if m := s.linesOf(g, p, now); len(m.Entries) > 0 {
				f := s.opt.Publisher.Frame(m)
				p.queueLines(f, m)
				drop(&f)
			}
			continue
		}
		if g.lines == nil || now > g.expires {
			drop(&g.lines)
			m := s.linesOf(g, nil, now)
			g.lines, g.expires = s.opt.Publisher.Frame(m), math.MaxInt64
			for _, e := range m.Entries {
				if e.Session != nil {
					g.expires = min(g.expires, e.Session.Expires)
				}
			}
		}
		p.queueLines(g.lines, &s.tabList)
	}
	clear(s.tabList.Entries[:cap(s.tabList.Entries)]) // skins and keys belong to their players
	for _, g := range s.groups {
		if p.hidesIn(g) {
			if m := s.pingsOf(g, p); len(m.Entries) > 0 {
				p.viewer.Send(m)
			}
		} else if f := s.pings(g); f != nil {
			p.viewer.Queue(f)
		}
	}
}

// queueLines sends what f should have been when there is no f: an oversized message or one bad profile must not hide the rest.
func (p *Player) queueLines(f *buf.Frame, m *out.PlayerInfo) {
	if f != nil {
		p.viewer.Queue(f)
	} else if len(m.Entries) > 1 {
		for i := range m.Entries {
			p.viewer.Send(&out.PlayerInfo{Mask: tabAll, Entries: m.Entries[i : i+1]})
		}
	}
}

func (p *Player) hides(other *Player) bool { return p.viewer.Hides(other.profile.ID) }

func (p *Player) hidesIn(g *tabGroup) bool {
	return p.viewer.HidesAnybody() && slices.ContainsFunc(g.members, p.hides)
}

// linesOf leaves out whom to does not see. It may be nil.
func (s *Service) linesOf(g *tabGroup, to *Player, now int64) *out.PlayerInfo {
	m := s.listMessage(tabAll)
	for _, p := range g.members {
		if to == nil || !to.hides(p) {
			m.Entries = append(m.Entries, p.entry(now))
		}
	}
	return m
}

// listedFor reports whether p belongs on the list of another client.
func (p *Player) listedFor(to *Player) bool {
	return p.tab.ready && to.tab.ready && !to.viewer.Hides(p.profile.ID)
}

// tabChanged sends some parts of the line of p to everybody who has it.
func (p *Player) tabChanged(parts uint8) {
	if p.gone {
		return
	}
	p.changed()
	p.tell(&out.PlayerInfo{Mask: parts, Entries: []out.InfoEntry{p.entry(time.Now().UnixMilli())}})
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
	p.changed()
	if !p.tab.ready { // nobody has seen the player yet
		return
	}
	// Clients read the skin when they first show somebody, so all of them have to begin again, also the one of the player.
	p.tell(&out.PlayerInfoRemove{IDs: [][16]byte{p.profile.ID}})
	p.tell(&out.PlayerInfo{Mask: tabAll, Entries: []out.InfoEntry{p.entry(time.Now().UnixMilli())}})
	p.s.opt.Publisher.Renew(p.level, p.body)
	if !p.spawn(KeepAttributes | KeepMetadata) {
		return
	}
	p.settle(p.body.Body, 0)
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

// pingsOf is linesOf for the pings alone.
func (s *Service) pingsOf(g *tabGroup, to *Player) *out.PlayerInfo {
	m := s.listMessage(tabLatency)
	for _, p := range g.members {
		if to == nil || !to.hides(p) {
			m.Entries = append(m.Entries, out.InfoEntry{ID: p.profile.ID, Latency: p.latency.Load()})
		}
	}
	return m
}

// pings returns a frame with the pings of a group as they are now, which stays its own.
func (s *Service) pings(g *tabGroup) *buf.Frame {
	if g.moved.Swap(false) {
		drop(&g.pings)
	}
	if g.pings == nil {
		g.pings = s.opt.Publisher.Frame(s.pingsOf(g, nil))
	}
	return g.pings
}

// sendPings brings the lists of everybody up to date, each group once in latencyEvery ticks.
func (s *Service) sendPings() {
	round := int(s.now % latencyEvery)
	if round == 0 {
		s.told = 0
	}
	for ; s.told < len(s.groups) && s.told*latencyEvery < (round+1)*len(s.groups); s.told++ {
		s.tellPings(s.groups[s.told])
	}
}

// tellPings makes one frame for all who have the same members of the group hidden, because a plugin usually hides somebody from nearly
// everybody.
func (s *Service) tellPings(g *tabGroup) {
	var secret uint32 // who is not on all lists
	for i, p := range g.members {
		if s.opt.Publisher.Hidden(p.profile.ID) {
			secret |= 1 << i
		}
	}
	if secret == 0 {
		if f := s.pings(g); f != nil {
			s.opt.Publisher.Listed(f)
		}
		return
	}
	frames := map[uint32]*buf.Frame{} // by who is hidden
	for _, p := range s.players {
		if !p.tab.ready {
			continue
		}
		var hidden uint32
		if p.viewer.HidesAnybody() {
			for left := secret; left != 0; left &= left - 1 {
				if i := bits.TrailingZeros32(left); p.hides(g.members[i]) {
					hidden |= 1 << i
				}
			}
		}
		f, known := frames[hidden]
		if !known {
			if m := s.pingsOf(g, p); len(m.Entries) > 0 {
				f = s.opt.Publisher.Frame(m)
			}
			frames[hidden] = f
		}
		if f != nil {
			p.viewer.Queue(f)
		}
	}
	for _, f := range frames {
		if f != nil {
			f.Release()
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
	if other := p.s.byBody[e.ID]; other != nil && other.listedFor(p) {
		p.viewer.Send(&out.PlayerInfo{Mask: tabAll, Entries: []out.InfoEntry{other.entry(time.Now().UnixMilli())}})
	}
}
