package session

import (
	"context"
	"errors"
	"math"
	"net/netip"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/publish"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/platform/buf"
)

// Player is one session. Methods without a note belong to the tick goroutine.
type Player struct {
	s       *Service
	link    port.Link
	profile port.Profile
	brand   string
	mods    []port.Mod
	ctx     context.Context // ends with the session
	cancel  context.CancelFunc

	inbox           inbox
	errands         errands
	latency         atomic.Int32                  // milliseconds
	reportID        int32                         // protected by s.reports.mu
	reportWorld     int32                         // also protected by s.reports.mu, -1 during a transfer
	reportInput     uint8                         // last keys reported to plugins
	reportHeld      int32                         // one plus the current slot, zero until the inventory is ready
	inventoryRev    int32                         // protected by s.reports.mu, zero before the inventory arrives
	attributeRev    int32                         // protected by s.reports.mu, negative after exhaustion
	inventoryWrites *[inventory.PlayerSize]uint64 // last replacement, on the tick goroutine
	unlisted        atomic.Bool                   // wants no mention in the server list
	channels        channels

	body     *entity.Entity
	level    *tick.Level
	viewer   *publish.Viewer
	settings in.Settings
	own      reach // instead of that of the level, 0 for the same
	sends    int32 // chunks, 0 for as many as its level
	told     reach // what the client knows
	mode     int8
	previous int8
	death    *out.Death // nil when it never died
	op       int
	given    pass
	bring    func(*Place) // moves the place where the player begins, or nil
	gone     bool
	leaving  bool
	lost     bool   // the connection, so that the player will leave soon
	kept     bool   // the connection, while plugins hear that the player leaves
	returns  bool   // when its client has been configured again
	entering bool   // not all of it is in the world yet
	parting  func() // how it leaves as soon as that, or what it does, is over, or nil
	fate     text.Text
	cut      bool // the connection, by the client

	tab  tab
	walk walk
	talk talk

	proof proof

	active uint64 // tick of the last sign of life

	begun bool         // a worker has begun the turn
	rest  []in.Message // and left these
}

func (p *Player) Profile() port.Profile   { return p.profile }
func (p *Player) Login() string           { return p.profile.Name }
func (p *Player) Addr() netip.Addr        { return p.link.Remote().Addr() }
func (p *Player) Body() *entity.Entity    { return p.body }
func (p *Player) Level() *tick.Level      { return p.level }
func (p *Player) Viewer() *publish.Viewer { return p.viewer }
func (p *Player) Settings() in.Settings   { return p.settings }
func (p *Player) Brand() string           { return p.brand }
func (p *Player) Mods() []port.Mod        { return p.mods }

// Channels are those of plugins that the client listens to. Nobody may change the result.
func (p *Player) Channels() []string { return p.channels }

// Idle returns for how many ticks the player has done nothing, and Wake begins to count again.
func (p *Player) Idle() uint64 { return uint64(max(int64(p.s.now-p.active), 0)) }
func (p *Player) Wake()        { p.active = p.s.now }

// Rest makes it look as if the player had done nothing for some ticks, even for more than there have been.
func (p *Player) Rest(ticks uint32) { p.active = p.s.now - uint64(ticks) }

// Transferred reports whether another server has sent the player here.
func (p *Player) Transferred() bool { return p.given.moved }

// Lands lets the time begin again after which the server throws out somebody who floats.
func (p *Player) Lands() { p.walk.airborne = 0 }

// Host returns the host:port that the player typed to get here.
func (p *Player) Host() string { return p.given.host }

func (p *Player) Mode() uint8 { return uint8(p.mode) }
func (p *Player) Op() int     { return p.op }

// Gone reports whether the player has left. Everything it does then has no effect.
func (p *Player) Gone() bool { return p.gone }

// Link is the connection. Its methods for any goroutine may be used while the player is in the game. What it queues itself may
// overtake messages for everybody, so everything else goes through Queue and Send.
func (p *Player) Link() port.Link { return p.link }

// Queue sends a frame that the caller releases afterwards.
func (p *Player) Queue(f *buf.Frame) {
	if p.viewer == nil {
		p.link.Queue(f)
		return
	}
	p.viewer.Queue(f)
}

// Latency may be called from any goroutine.
func (p *Player) Latency() time.Duration { return time.Duration(p.latency.Load()) * time.Millisecond }

// Name is the name others read in messages.
func (p *Player) Name() text.Text { return clickable(p.profile.Name, p.profile.ID) }

// Send shows a system message to the player.
func (p *Player) Send(t text.Text) {
	if !p.gone && p.settings.ChatMode != chatHidden {
		p.viewer.Send(&out.SystemChat{Text: t})
	}
}

// Kick ends the session unless a plugin objects.
func (p *Player) Kick(reason text.Text) {
	if p.gone || p.leaving || p.parting != nil {
		return
	}
	defer p.keep()()
	if !p.gone && p.s.events.Kicking(p, &reason) { // a thread of a plugin may have sent the player away meanwhile
		p.end(reason)
	}
}

// finishesFirst is the protocol of the first version in which nobody leaves in the middle of something.
const finishesFirst = 775

// Dismiss is Kick for plugins and commands, which may send somebody away in the middle of something that they do. That goes on to its end,
// as in the game, and only then the player leaves. In older versions the player is gone at once, and plugins for them count on it.
func (p *Player) Dismiss(reason text.Text) {
	if p.s.opt.Data.Version.Protocol < finishesFirst {
		p.Kick(reason)
		return
	}
	if p.gone || p.leaving || p.parting != nil {
		return
	}
	defer p.keep()()
	if p.gone || !p.s.events.Kicking(p, &reason) || p.gone || p.leaving || p.parting != nil {
		return
	}
	p.parting = func() { p.end(reason) }
	p.s.dismissed = append(p.s.dismissed, p)
}

// parts ends the session of somebody who was dismissed, and reports whether the player has left. Nothing that the player does may be
// under way.
func (p *Player) parts() bool {
	if part := p.parting; part != nil && !p.entering {
		p.parting = nil
		part()
	}
	return p.gone
}

// keep holds back the end of the connection until the result is called, because plugins often take their handlers out of it in
// events. If the client has just gone, it waits until the handlers have gone as well.
func (p *Player) keep() (release func()) {
	link, ok := p.link.(port.Steady)
	if !ok || p.lost || p.kept {
		return func() {}
	}
	p.kept = true
	free, gone := link.Keep()
	if gone != nil {
		ctx, cancel := context.WithTimeout(context.Background(), partingLimit)
		defer cancel()
		_ = p.s.opt.Loop.Wait(ctx, gone)
	}
	return func() {
		p.kept = false
		if free != nil {
			free()
		}
	}
}

// end closes the connection with a message.
func (p *Player) end(reason text.Text) {
	if p.waits(func() { p.end(reason) }) {
		return
	}
	p.s.leave(p, p.s.opt.Plain(reason), func() {
		if p.viewer != nil {
			p.viewer.CatchUp()
		}
		p.link.Close(reason)
	})
}

// fault is for a client that does what none does. Plugins may let it stay all the same.
func (p *Player) fault(key string) { p.Kick(translate(key)) }

// waits puts off the end of somebody whom a plugin sends away while they enter the world. Only the first end counts.
func (p *Player) waits(end func()) bool {
	if p.entering && p.parting == nil {
		p.parting = end
	}
	return p.entering
}

// SetMode tells everybody about a new game mode. The entity has to change before, and its client knows it from then on.
func (p *Player) SetMode(mode uint8) {
	if p.gone || int8(mode) == p.mode {
		return
	}
	p.previous, p.mode = p.mode, int8(mode)
	p.viewer.SetSpectator(p.mode == spectator)
	p.tabChanged(tabMode)
}

const (
	inboxSize = 8192 // enough for a minute in which a plugin holds up the ticks
	creative  = 1
	spectator = 3

	partingLimit = time.Second // for the handlers of plugins, which may hang
)

// waitForChunks is a code of out.Event.
const waitForChunks = 13

var (
	errGone  = refusal("the session is over", "multiplayer.disconnect.generic")
	errFlood = refusal("too many messages are waiting", "disconnect.exceeded_packet_rate")
)

// inbox holds what arrived since the last tick.
type inbox struct {
	mu     sync.Mutex
	queue  []in.Message
	taken  []in.Message
	closed error
	paused bool // the client is on its way back to the configuration state

	// The tick may still be handling the previous batch while the link fills the next.
	moves   [2][min(4, mostAtOnce)]in.Move
	writing int
}

func (b *inbox) put(m in.Message) error { return b.enqueue(m, nil) }

func (b *inbox) enqueue(m in.Message, move *in.Move) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	switch {
	case b.paused:
		return nil
	case b.closed != nil:
		return b.closed
	case len(b.queue) == inboxSize:
		return errFlood
	}
	if move != nil {
		// Only the prefix guaranteed to leave on the next take may use this storage.
		if i := len(b.queue); i < len(b.moves[0]) {
			slot := &b.moves[b.writing][i]
			*slot = *move
			m = slot
		} else {
			m = *move
		}
	}
	b.queue = append(b.queue, m)
	return nil
}

// mostAtOnce is how many messages of a player one tick deals with. Everybody would have to wait for a client that sends all it
// may at once, because plugins hear of most of them.
const mostAtOnce = 512

// take returns the oldest messages, which stay valid until the next call.
func (b *inbox) take() []in.Message {
	clear(b.taken)
	b.mu.Lock()
	defer b.mu.Unlock()
	b.writing ^= 1
	if len(b.queue) <= mostAtOnce {
		b.queue, b.taken = b.taken[:0], b.queue
		return b.taken
	}
	b.taken = append(b.taken[:0], b.queue[:mostAtOnce]...)
	b.queue = slices.Delete(b.queue, 0, mostAtOnce)
	return b.taken
}

func (b *inbox) close(why error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed == nil {
		b.closed = why
	}
	b.queue = nil
}

func (b *inbox) pause() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.paused, b.queue = true, nil
}

// PushMove queues a private copy without allocating for an ordinary tick.
func (p *Player) PushMove(m in.Move) error { return p.inbox.enqueue(nil, &m) }

// Push takes a message from the connection.
func (p *Player) Push(m in.Message) error {
	switch m := m.(type) {
	case in.KeepAlive:
		p.measure(m.ID)
		return nil
	case in.Ping:
		if frame, err := p.s.opt.Encode(&out.Pong{Time: m.Time}); err == nil {
			p.link.Inject(frame)
		}
		return nil
	}
	return p.inbox.put(m)
}

// Connection goroutines measure latency even while a plugin callback runs.
// Serialize reports with session departure and host shutdown so neither can
// leave a writer using a retired id or a closed memory mapping.
type playerReports struct {
	mu sync.Mutex
	port.PlayerReports
}

// ReportPlayers publishes current players on the tick goroutine, then changes.
// Passing an empty set waits for active reports.
func (s *Service) ReportPlayers(reports port.PlayerReports) {
	r := &s.reports
	r.mu.Lock()
	defer r.mu.Unlock()
	r.PlayerReports = reports
	if r.Latency != nil || r.World != nil || r.Inventory != nil || r.Input != nil || r.Attributes != nil {
		for _, p := range s.players {
			r.publish(p)
		}
	}
}

func (r *playerReports) publish(p *Player) {
	if r.Latency != nil {
		r.Latency(p.reportID, p.latency.Load())
	}
	if r.World != nil {
		r.World(p.reportID, p.reportWorld)
	}
	if r.Input != nil {
		r.Input(p.reportID, int32(p.reportInput), p.reportHeld-1)
	}
	if r.Attributes != nil && p.attributeRev != 0 {
		r.Attributes(p.reportID, p.attributeRev)
	}
	if r.Inventory != nil && p.inventoryRev != 0 {
		r.Inventory(p.reportID, p.inventoryRev)
	}
}

func (p *Player) trackSession(id int32) {
	r := &p.s.reports
	r.mu.Lock()
	defer r.mu.Unlock()
	if id == 0 && p.reportID != 0 {
		if r.Latency != nil {
			r.Latency(p.reportID, -1)
		}
		if r.World != nil {
			r.World(p.reportID, -1)
		}
		if r.Input != nil {
			r.Input(p.reportID, -1, -1)
		}
		if r.Attributes != nil {
			r.Attributes(p.reportID, -1)
		}
		if r.Inventory != nil {
			r.Inventory(p.reportID, -1)
		}
	}
	p.reportID = id
	if id != 0 {
		p.reportWorld = int32(p.level.Index)
		r.publish(p)
	}
}

// ReportInput remembers the last accepted keys across a host restart.
// Input and sneak listeners finish before these keys become current.
func (p *Player) ReportInput(keys uint8) {
	r := &p.s.reports
	r.mu.Lock()
	defer r.mu.Unlock()
	p.reportInput = keys
	if r.Input != nil && p.reportID != 0 {
		r.Input(p.reportID, int32(keys), p.reportHeld-1)
	}
}

// ReportHeld updates just the hotbar part of the last input.
func (p *Player) ReportHeld(slot int) {
	r := &p.s.reports
	r.mu.Lock()
	defer r.mu.Unlock()
	p.reportHeld = int32(slot + 1)
	if r.Input != nil && p.reportID != 0 {
		r.Input(p.reportID, int32(p.reportInput), int32(slot))
	}
}

// ReportAttributes advances the session's revision even while the host is
// detached. Withdraw it permanently on overflow to avoid reusing a value.
func (p *Player) ReportAttributes() {
	r := &p.s.reports
	r.mu.Lock()
	defer r.mu.Unlock()
	if p.attributeRev < 0 {
		return
	}
	if p.attributeRev == math.MaxInt32 {
		p.attributeRev = -1
	} else {
		p.attributeRev++
	}
	if r.Attributes != nil && p.reportID != 0 {
		r.Attributes(p.reportID, p.attributeRev)
	}
}

// ReportSlot remembers which slot was replaced, even when it got an equal stack.
func (p *Player) ReportSlot(slot int, revision uint64) {
	if p.inventoryWrites == nil {
		p.inventoryWrites = new([inventory.PlayerSize]uint64)
	}
	p.inventoryWrites[slot] = revision + 1
	p.ReportInventory(revision)
}

// ReplacedSlots returns the slots written after the given inventory report.
func (p *Player) ReplacedSlots(since uint64) int64 {
	var mask int64
	if p.inventoryWrites != nil {
		for i, at := range p.inventoryWrites {
			if at > since {
				mask |= 1 << i
			}
		}
	}
	return mask
}

// ReportInventory publishes a positive change number. A missing inventory or
// a counter that no longer fits must disable reuse instead of wrapping.
func (p *Player) ReportInventory(revision uint64) {
	r := &p.s.reports
	r.mu.Lock()
	defer r.mu.Unlock()
	p.inventoryRev = -1
	if revision < math.MaxInt32 {
		p.inventoryRev = int32(revision) + 1
	}
	if r.Inventory != nil && p.reportID != 0 {
		r.Inventory(p.reportID, p.inventoryRev)
	}
}

func (p *Player) publishWorld(world int32) {
	r := &p.s.reports
	r.mu.Lock()
	defer r.mu.Unlock()
	p.reportWorld = world
	if r.World != nil && p.reportID != 0 {
		r.World(p.reportID, world)
	}
}

const worstLatency = 5 * 60 * 1000

// measure gets the time at which a keep-alive was sent, in milliseconds.
func (p *Player) measure(sent int64) {
	took := p.s.opt.Now().Milliseconds() - sent
	if took < 0 || took > worstLatency {
		return
	}
	r := &p.s.reports
	r.mu.Lock()
	defer r.mu.Unlock()
	old := p.latency.Load()
	if old != 0 {
		took = (3*int64(old) + took) / 4
	}
	ms := int32(max(took, 1))
	p.latency.Store(ms)
	if g := p.tab.group.Load(); g != nil && ms != old {
		g.moved.Store(true)
	}
	if r.Latency != nil && p.reportID != 0 {
		r.Latency(p.reportID, ms)
	}
}

// Closed is called when the connection is over.
func (p *Player) Closed(err error) {
	p.inbox.close(errGone)
	why := "Disconnected"
	var reason text.Text
	var known interface{ Reason() text.Text }
	if errors.As(err, &known) {
		reason = known.Reason()
		why = p.s.opt.Plain(reason)
	}
	cut := errors.Is(err, port.ErrReset)
	p.s.opt.Loop.Post(func() { p.fate, p.cut = reason, cut; p.s.depart(p, why) })
}

// Fate is why the connection has ended, without a value when the client has just left.
func (p *Player) Fate() text.Text { return p.fate }

// Cut reports whether the client has broken its connection off.
func (p *Player) Cut() bool { return p.cut }

// errands runs slow work of one player in order, on a goroutine that ends when there is nothing left.
type errands struct {
	mu   sync.Mutex
	list []func()
	busy bool
}

func (e *errands) add(f func()) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.list = append(e.list, f)
	if !e.busy {
		e.busy = true
		go e.run()
	}
}

func (e *errands) run() {
	for {
		e.mu.Lock()
		if len(e.list) == 0 {
			e.busy, e.list = false, nil
			e.mu.Unlock()
			return
		}
		f := e.list[0]
		e.list[0] = nil
		e.list = e.list[1:]
		e.mu.Unlock()
		f()
	}
}

// tab is the line of a player in the list of players.
type tab struct {
	name  string // that a plugin has chosen, or nothing
	shown *text.Text
	order int32
	hat   bool                     // what the other clients know
	group atomic.Pointer[tabGroup] // nil while the player is not on the list
	ready bool                     // the join event is over, in which plugins may hide players from each other
}
