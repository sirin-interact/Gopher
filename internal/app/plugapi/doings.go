package plugapi

import (
	"slices"
	"time"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/session"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

func (b beings) Attacking(p *entities.Player, e *entity.Entity, can bool) bool {
	if !b.bus.Wants(event.KindPreAttack) {
		return can
	}
	x := event.PreAttack{P: idOf(p.Entity), ID: idOf(e), Can: can}
	b.bus.Fire(&x)
	return can && !x.Cancelled
}

// Lettering is asked before anybody looks whether there is a sign.
func (a *API) Lettering(p *entities.Player, m *in.SignText) bool {
	if !a.bus.Wants(event.KindSignText) {
		return true
	}
	x := event.SignText{P: idOf(p.Entity), Block: m.Pos, Front: m.Front, Lines: slices.Clone(m.Lines[:])}
	a.bus.Fire(&x)
	return !x.Cancelled
}

// Ticked tells that a client has done a tick.
func (a *API) Ticked(e *entity.Entity) {
	if a.bus.Wants(event.KindClientTick) {
		a.bus.Fire(&event.ClientTick{P: idOf(e)})
	}
}

func (b beings) Resetting(p *entities.Player, e *entity.Entity, force float32) bool {
	if !b.bus.Wants(event.KindAttackReset) {
		return true
	}
	x := event.AttackReset{P: idOf(p.Entity), ID: idOf(e), Force: force}
	b.bus.Fire(&x)
	return !x.Cancelled
}

func (b beings) Throwing(p *entities.Player, e *entity.Entity, t *entities.Throw) bool {
	if !b.bus.Wants(event.KindPlayerThrow) {
		return true
	}
	return b.introducing(e, func() bool {
		x := event.PlayerThrow{P: idOf(p.Entity), It: t.Item, ID: idOf(e), Uses: t.Uses}
		b.bus.Fire(&x)
		t.Uses = x.Uses
		return !x.Cancelled
	})
}

func (b beings) Readying(p *entities.Player, bow, arrow item.Stack) bool {
	if !b.bus.Wants(event.KindReadyArrow) {
		return true
	}
	x := event.ReadyArrow{P: idOf(p.Entity), Bow: bow, Arrow: arrow}
	b.bus.Fire(&x)
	return !x.Cancelled
}

func (b beings) Loading(e *entity.Entity, bow item.Stack, off bool, uses *bool) bool {
	if !b.bus.Wants(event.KindLoadCrossbow) {
		return true
	}
	x := event.LoadCrossbow{ID: idOf(e), Bow: bow, Hand: handOf(off), Uses: *uses}
	b.bus.Fire(&x)
	*uses = x.Uses
	return !x.Cancelled
}

func (b beings) Letting(p *entities.Player, st item.Stack, ticks int32) {
	if b.bus.Wants(event.KindStopUsing) {
		b.bus.Fire(&event.StopUsing{P: idOf(p.Entity), It: st, Ticks: ticks})
	}
}

func (b beings) Cooling(p *entities.Player, st item.Stack, group key.Key, ticks *int32) bool {
	if !b.bus.Wants(event.KindCooldown) {
		return true
	}
	x := event.Cooldown{P: idOf(p.Entity), It: st, Group: string(group), Ticks: *ticks}
	b.bus.Fire(&x)
	*ticks = x.Ticks
	return !x.Cancelled
}

func (b beings) Disabling(p *entities.Player, by *entity.Entity, ticks *int32) bool {
	if !b.bus.Wants(event.KindShieldDisable) {
		return true
	}
	x := event.ShieldDisable{P: idOf(p.Entity), By: idOf(by), Ticks: *ticks}
	b.bus.Fire(&x)
	*ticks = x.Ticks
	return !x.Cancelled
}

func (b beings) Exchanging(p *entities.Player, held item.Stack, gear uint8, worn item.Stack) bool {
	if !b.bus.Wants(event.KindGearSwap) {
		return true
	}
	x := event.GearSwap{P: idOf(p.Entity), Held: held, Slot: gear, Worn: worn}
	b.bus.Fire(&x)
	return !x.Cancelled
}

func (b beings) Homing(p *entities.Player, h *entities.Homing) bool {
	if !b.bus.Wants(event.KindPlayerHome) {
		return true
	}
	x := event.PlayerHome{P: idOf(p.Entity), Cause: string(h.Why), Tells: h.Tells, Note: h.Note}
	if h.To != nil {
		if x.At, x.Forced = b.homeAt(h.To), h.To.Forced; x.At == nil { // plugins do not know the world
			return true
		}
	}
	var before Loc
	if x.At != nil {
		before = *x.At
	}
	b.bus.Fire(&x)
	if x.Cancelled {
		return false
	}
	h.Tells, h.Note = x.Tells, x.Note
	switch {
	case x.At == nil:
		h.To = nil
	case h.To == nil || *x.At != before:
		l, pos, rot, err := b.place(*x.At)
		if err != nil {
			return false
		}
		h.To = &entities.Home{Spot: entities.Spot{Dim: l.Dim.Key, Pos: blockAt(pos)}, Rot: rot, Forced: x.Forced}
	case h.To.Forced != x.Forced:
		to := *h.To
		to.Forced, h.To = x.Forced, &to
	}
	return true
}

// homeAt returns the place in a world that is open, or nil.
func (a *API) homeAt(h *entities.Home) *Loc {
	for _, l := range *a.levels.Load() {
		if l != nil && l.Dim.Key == h.Dim {
			place := at(int32(l.Index), geom.Vec3{X: float64(h.Pos.X), Y: float64(h.Pos.Y), Z: float64(h.Pos.Z)}, h.Rot)
			return &place
		}
	}
	return nil
}

func (b beings) Dreaming(p *entities.Player) bool {
	if !b.bus.Wants(event.KindDeepSleep) {
		return true
	}
	x := event.DeepSleep{P: idOf(p.Entity)}
	b.bus.Fire(&x)
	return !x.Cancelled
}

func (b beings) Sated(p *entities.Player, ticks int32) int32 {
	if !b.bus.Wants(event.KindOrbPause) {
		return ticks
	}
	x := event.OrbPause{P: idOf(p.Entity), Ticks: ticks}
	b.bus.Fire(&x)
	return x.Ticks
}

func (b beings) Tiring(p *entities.Player, why entities.Effort, points float32) float32 {
	if !b.bus.Wants(event.KindExhaustion) {
		return points
	}
	x := event.Exhaustion{P: idOf(p.Entity), Why: string(why), Points: points}
	b.bus.Fire(&x)
	if x.Cancelled {
		return 0
	}
	return x.Points
}

// Restless asks before a player hears why it does not sleep. note is nil when there is nothing to say.
func (a *API) Restless(p *entities.Player, bed geom.BlockPos, how entities.BedResult, note **text.Text) bool {
	if !a.bus.Wants(event.KindBedFail) {
		return true
	}
	x := event.BedFail{P: idOf(p.Entity), Bed: bed, Result: uint8(how), Explodes: how == entities.BedExplodes, Note: *note}
	a.bus.Fire(&x)
	*note = x.Note
	return !x.Cancelled
}

// Pressing tells that the keys changed that a player holds down.
func (a *API) Pressing(p *entities.Player) {
	if a.bus.Wants(event.KindPlayerInput) {
		a.bus.Fire(&event.PlayerInput{P: idOf(p.Entity), Keys: p.Keys})
	}
}

// Decorated returns what plugins make of a line that a command says. p may be nil.
func (a *API) Decorated(p *entities.Player, line text.Text) text.Text {
	if !a.bus.Wants(event.KindChatDecorate) {
		return line
	}
	x := event.ChatDecorate{P: idOfPlayer(p), Line: line}
	a.bus.Fire(&x)
	return x.Line
}

// tellSights asks about the entities that clients are about to see, and tells which ones they see no more.
func (a *API) tellSights() {
	on := a.bus.Wants(event.KindTracking)
	if pub := a.game.Publisher; pub.Asks != on {
		if pub.Asks = on; !on {
			for _, p := range a.game.Sessions.Players() {
				p.Viewer().AdmitAll()
			}
		}
	}
	if !on {
		return
	}
	for _, p := range slices.Clone(a.game.Sessions.Players()) {
		for _, x := range p.Viewer().Sights() {
			if p.Gone() {
				break
			}
			gone := x.Entity.Removed != entity.Alive
			if gone && (x.On || !x.Entity.Seen) { // plugins never knew it
				continue
			}
			e := event.Tracking{P: idOf(p.Body()), ID: idOf(x.Entity), On: x.On}
			if a.bus.Fire(&e); x.On && !e.Cancelled {
				p.Viewer().Admit(x.Entity.UUID)
			}
		}
	}
}

// tickEnds tells that a tick is over. Its length counts from start.
func (a *API) tickEnds(n uint64, start time.Duration) {
	if !a.bus.Wants(event.KindTickEnd) {
		return
	}
	took := a.opt.Now() - start
	a.bus.Fire(&event.TickEnd{Tick: int64(n), Nanos: int64(took), Left: int64(tick.Period - took)})
}

// Counting asks before a statistic of a player grows.
func (a *API) Counting(p *entities.Player, kind, name key.Key, was, now int32) bool {
	if !a.bus.Wants(event.KindStatisticGrow) {
		return true
	}
	x := event.StatisticGrow{P: idOf(p.Entity), Kind_: string(kind), Name: string(name), Was: was, Now: now}
	a.bus.Fire(&x)
	return !x.Cancelled
}

func (c crowd) Failing(p *session.Player, to geom.Vec3, m *session.Mistake) bool {
	if !c.bus.Wants(event.KindFailMove) {
		return false
	}
	where := c.locOf(p.Body())
	where.X, where.Y, where.Z = to.X, to.Y, to.Z
	x := event.FailMove{P: idOf(p.Body()), Why: m.Why, To: where, Warns: m.Warns}
	c.bus.Fire(&x)
	m.Warns = x.Warns
	return x.Allowed
}

func (c crowd) Adjusting(p *session.Player, next in.Settings) {
	if c.bus.Wants(event.KindClientOptions) {
		c.bus.Fire(&event.ClientOptions{P: idOf(p.Body()), Now: event.ClientSettings{
			Locale: next.Locale, Distance: int32(next.ViewDistance), Chat: next.ChatMode, Colors: next.ChatColors, Skin: next.SkinParts, Left: next.LeftHanded,
			Filter: next.Filter, Listed: next.Listed, Particles: next.Particles,
		}})
	}
}
