package plugapi

import (
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/session"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// peer is a player whom the plugins know. Everything but id and link belongs to the tick goroutine.
type peer struct {
	*session.Player
	id     int32
	link   port.Link
	seated atomic.Bool // its login is on the way, so that nothing can overtake it any more

	leave  *text.Text // replaces the message about the end of the session
	kicked bool       // the session ends because of one
	login  time.Time
	core   map[string]bool // commands in its tree that are not from plugins

	drafting bool // plugins change its commands, and have to be asked for the result. peers guards it, and changed
	changed  bool // meanwhile, so that there has to be another round

	leavesItems bool // where they are, because a plugin wants it so
	leavesWorld bool // for good, so that it is in none any more, although it is still online

	opening  *container.Window // plugins are being asked about it
	title    text.Text         // of the window that opened last
	lastView int32             // number of the window that closed last
}

// peers finds connections on any goroutine.
type peers struct {
	mu    sync.RWMutex
	list  map[int32]*peer
	fresh []*peer // since the end of the last tick
	stale []int32 // players who need new commands
}

func (p *peers) add(x *peer) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.list[x.id], p.fresh = x, append(p.fresh, x)
}

func (p *peers) arrivals() []*peer {
	p.mu.Lock()
	defer p.mu.Unlock()
	list := p.fresh
	p.fresh = nil
	return list
}

func (p *peers) find(id int32) *peer {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.list[id]
}

func (p *peers) clear() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.list, p.fresh, p.stale = map[int32]*peer{}, nil, nil
}

func (p *peers) remove(id int32) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.list, id)
	p.stale = slices.DeleteFunc(p.stale, func(o int32) bool { return o == id })
}

// outdate asks for new commands at the end of the tick.
func (p *peers) outdate(id int32) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if o := p.list[id]; o != nil {
		o.changed = o.drafting
		p.queue(id)
	}
}

func (p *peers) queue(id int32) {
	if !slices.Contains(p.stale, id) {
		p.stale = append(p.stale, id)
	}
}

// drafts keeps in mind whether plugins are still at the commands that somebody was asked for just now.
func (p *peers) drafts(id int32, still bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	o := p.list[id]
	if o == nil {
		return
	}
	if o.drafting = still; still || o.changed {
		p.queue(id)
	}
	o.changed = o.changed && still
}

func (p *peers) outdated() []int32 {
	p.mu.Lock()
	defer p.mu.Unlock()
	list := p.stale
	p.stale = nil
	return list
}

// postpone puts back what outdated has returned, behind those who have come since then.
func (p *peers) postpone(ids []int32) {
	p.mu.Lock()
	defer p.mu.Unlock()
	fresh := p.stale
	for _, id := range ids {
		if p.list[id] != nil && !slices.Contains(fresh, id) {
			p.stale = append(p.stale, id)
		}
	}
}

// meet tells the plugins about a player the first time.
func (a *API) meet(s *session.Player) *peer {
	id := int32(s.Body().ID)
	if p := a.peers.find(id); p != nil {
		return p
	}
	p := a.expect(s)
	a.expected = nil
	a.peers.add(p)
	return p
}

// expect is meet for somebody whose client cannot understand anything yet. Nobody can send it anything before the next meet.
func (a *API) expect(s *session.Player) *peer {
	if p := a.expected; p != nil && p.Player == s {
		return p
	}
	a.expected = &peer{Player: s, id: int32(s.Body().ID), link: s.Link(), login: time.Now()}
	a.tellHost(func(h Host) error { return h.PlayerAdded(a.playerInfo(s)) })
	return a.expected
}

// part tells the plugins how a player was in the end. It never comes back; the next session is somebody new to them.
func (a *API) part(p *peer) {
	last := a.infoOf(p.Body())
	health, most := a.vigour(p.Body())
	a.tellHost(func(h Host) error { return h.EntityGone(p.id, WhyQuit, last, health, most) })
	a.peers.remove(p.id)
	a.reveal(p.Body().UUID)
	a.bars.dismiss(p.id)
	a.shelves.dropHolder(p.id)
	a.forgetWindow(a.game.Screen(bodyOf(p.Player)).Window())
}

// tellHost reports whether the message is on its way. It is not while the host is lost, which the server deals with, or
// while a plugin thread is being served in the middle of another message.
func (a *API) tellHost(tell func(Host) error) bool { return tell(a.opt.Host()) == nil }

// sayGoodbye tells the plugins about entities they know that have gone in this tick.
func (a *API) sayGoodbye() {
	a.eachGone(func(e *entity.Entity) { a.goodbye(e) })
}

func (a *API) eachGone(f func(*entity.Entity)) {
	for _, l := range *a.levels.Load() {
		if l == nil {
			continue
		}
		if x, ok := l.Ents.(interface{ Gone() []*entity.Entity }); ok {
			for _, e := range x.Gone() {
				f(e)
			}
		}
	}
}

// sayGoodbyeTo makes sure that plugins get the last state of an entity before they hear that it is gone.
func (a *API) sayGoodbyeTo(id entity.ID) {
	a.eachGone(func(e *entity.Entity) {
		if e.ID == id {
			a.goodbye(e)
		}
	})
}

var reasons = [...]Why{
	entity.Alive: WhyDiscarded, entity.Killed: WhyKilled, entity.Discarded: WhyDiscarded, entity.Unloaded: WhyUnloaded, entity.ChangedWorld: WhyWorld,
	entity.Quit: WhyQuit,
}

// goodbye leaves out players: they are only gone when their session ends, whatever happens to their body. For who has gone
// to another world it tells the number there.
func (a *API) goodbye(e *entity.Entity) {
	if _, player := e.Logic.(*entities.Player); player || !e.Seen {
		return
	}
	if entities.Carries(e) {
		a.shelves.dropHolder(int32(e.ID))
	}
	now := e
	if e.Removed == entity.ChangedWorld {
		if there := a.byUUID(e.UUID); there != nil {
			now = there
		}
	}
	last := a.infoOf(now)
	health, most := a.vigour(now)
	if a.tellHost(func(h Host) error { return h.EntityGone(int32(e.ID), reasons[e.Removed], last, health, most) }) {
		e.Seen = false
	}
	if now == e {
		a.reveal(e.UUID)
	}
}

func (a *API) vigour(e *entity.Entity) (health, most float64) {
	health, _ = a.livingNumber(e, NumHealth)
	most, _ = a.livingNumber(e, NumMaxHealth)
	return health, most
}

// reveal ends that players do not see somebody. Whoever comes back is somebody new to the plugins, which would not know of it.
func (a *API) reveal(id entity.UUID) {
	for _, p := range a.game.Sessions.Players() {
		if v := p.Viewer(); v.HidesAnybody() && v.Hides(id) {
			v.Show(id)
		}
	}
}
