package encounters

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Herald hears what becomes of raids. It may change the world during a call.
type Herald interface {
	// Raiding is asked before a player brings a raid over a village, or makes one worse.
	Raiding(l *tick.Level, r Raid, by *entities.Player) bool
	Arrived(l *tick.Level, r Raid, wave []*entity.Entity)
	// Decided tells who has won, nobody when the village is lost.
	Decided(l *tick.Level, r Raid, heroes []*entities.Player)
	Ended(l *tick.Level, r Raid, why Ending)

	// Resonating returns whom of those around the hum of a bell shows. Revealing is asked before it shows one of them.
	Resonating(l *tick.Level, bell geom.BlockPos, raiders []*entity.Entity) []*entity.Entity
	Revealing(l *tick.Level, bell geom.BlockPos, e *entity.Entity) bool
	// Bequeathing is asked when a dragon has died, whether it leaves an egg. It may be another block.
	Bequeathing(l *tick.Level, at geom.BlockPos, egg *registry.State, leaves bool) bool
}

// Ending says why a raid is over, in the words of the plugin API.
type Ending string

const (
	Peace     Ending = "PEACE"
	TooLong   Ending = "TIMEOUT"
	Finished  Ending = "FINISHED" // the time after the last fight is over
	NoPlace   Ending = "UNSPAWNABLE"
	NoVillage Ending = "NOT_IN_VILLAGE"
)

type silent struct{}

func (silent) Raiding(*tick.Level, Raid, *entities.Player) bool { return true }
func (silent) Arrived(*tick.Level, Raid, []*entity.Entity)      {}
func (silent) Decided(*tick.Level, Raid, []*entities.Player)    {}
func (silent) Ended(*tick.Level, Raid, Ending)                  {}

func (silent) Resonating(_ *tick.Level, _ geom.BlockPos, raiders []*entity.Entity) []*entity.Entity {
	return raiders
}
func (silent) Revealing(*tick.Level, geom.BlockPos, *entity.Entity) bool { return true }
func (silent) Bequeathing(_ *tick.Level, _ geom.BlockPos, _ *registry.State, leaves bool) bool {
	return leaves
}

// Raid is what others see of a raid.
type Raid struct {
	ID, Omen               int32
	Center                 geom.BlockPos
	Status                 string
	Started                bool
	Spawned, Groups, Waves int32 // waves so far, usual ones, and all with the extra one
	Ticks                  int64
	Health                 float32 // of all who are left
	Heroes                 []entity.UUID
	Raiders                []*entity.Entity
	Data                   *nbt.Compound // of plugins, or nil
}

const raidData = "PublicBukkitValues"

func (r *raid) report() Raid {
	x := Raid{
		ID: r.id, Omen: r.level, Center: r.center, Status: r.status, Started: r.started, Spawned: r.spawned, Groups: r.groups, Waves: r.waves(), Ticks: r.ticks,
		Heroes: slices.Clone(r.heroes),
	}
	x.Data, _ = r.raw.Compound(raidData)
	for _, e := range r.alive {
		if x.Health += entities.LivingOf(e).Health; e.Removed == entity.Alive { // those who have left still count for a while
			x.Raiders = append(x.Raiders, e)
		}
	}
	return x
}

// Raids returns those of a level. Only on the tick goroutine, like all that follows.
func (s *Service) Raids(l *tick.Level) (list []Raid) {
	if x := s.landOf(l); x != nil {
		for _, r := range x.raids.list {
			list = append(list, r.report())
		}
	}
	return list
}

// SetOmen changes how strong a raid is, SetWaves how many usual waves it has, SetData what plugins keep with it. They return false for a raid that is over.
func (s *Service) SetOmen(l *tick.Level, id, level int32) bool {
	return s.changeRaid(l, id, func(r *raid) { r.level = min(max(level, 0), raidWorst) })
}

func (s *Service) SetWaves(l *tick.Level, id, waves int32) bool {
	return s.changeRaid(l, id, func(r *raid) { r.groups = max(waves, 1) })
}

func (s *Service) SetData(l *tick.Level, id int32, data *nbt.Compound) bool {
	return s.changeRaid(l, id, func(r *raid) { r.raw = fileCopy(r.raw).Put(raidData, data) })
}

func (s *Service) changeRaid(l *tick.Level, id int32, change func(*raid)) bool {
	x := s.landOf(l)
	if x == nil {
		return false
	}
	r := x.raids.find(id)
	if r != nil {
		change(r)
	}
	return r != nil
}

// --- the fight against the dragon -----------------------------------------------------------------------------------------

// Fight is what others see of the fight in a level.
type Fight struct {
	Dragon   *entity.Entity   // nil while there is none
	Portal   *geom.BlockPos   // the middle of the podium
	Before   bool             // a dragon has died here
	Stage    string           // of a respawn, as files name it, or ""
	Gateways int32            // that are open
	Calling  []*entity.Entity // crystals that call the dragon back
	Healing  []*entity.Entity // crystals on the spikes
}

// FightIn returns false where nobody fights a dragon.
func (s *Service) FightIn(l *tick.Level) (Fight, bool) {
	x := s.landOf(l)
	if x == nil || x.fight == nil {
		return Fight{}, false
	}
	f := x.fight
	r := Fight{Portal: f.portal, Before: f.before, Stage: f.stage, Gateways: int32(mostGateways - len(f.gateways))}
	if !f.killed {
		r.Dragon = s.fightDragon(x)
	}
	for _, e := range x.crystals.list {
		switch {
		case !s.here(x, e):
		case slices.Contains(f.crystals, e.UUID):
			r.Calling = append(r.Calling, e)
		case spikeUnder(under(e)):
			r.Healing = append(r.Healing, e)
		}
	}
	return r, true
}

// SetBefore says whether a dragon has died before, which decides about its experience and the egg.
func (s *Service) SetBefore(l *tick.Level, on bool) bool {
	x := s.landOf(l)
	if x == nil || x.fight == nil {
		return false
	}
	x.fight.before = on
	return true
}

// CallDragon begins the respawn of a dragon with four crystals, or with those around the podium.
func (s *Service) CallDragon(l *tick.Level, crystals []*entity.Entity) bool {
	x := s.landOf(l)
	if x == nil || x.fight == nil || x.fight.portal == nil || x.fight.stage != "" {
		return false
	}
	if len(crystals) == 0 {
		s.tryRespawn(x)
		return x.fight.stage != ""
	}
	f := x.fight
	if len(crystals) != 4 || !f.killed || !f.sees(s, x) || slices.ContainsFunc(crystals, func(e *entity.Entity) bool { return !s.here(x, e) || e.Type != s.known.crystal }) {
		return false
	}
	f.enter(respawnStart)
	f.name(crystals)
	s.guardCrystals(x)
	s.raisePodium(x, false)
	return true
}

// SetStage goes to another stage of a respawn that has begun.
func (s *Service) SetStage(l *tick.Level, stage string) bool {
	x := s.landOf(l)
	if x == nil || x.fight == nil || x.fight.stage == "" {
		return false
	}
	if stage == "" {
		s.stopRespawn(x)
		return true
	}
	if _, known := respawnStages[stage]; known {
		x.fight.stage, x.fight.time = stage, 0
		return true
	}
	return false
}

// RaisePodium builds the way home where none is yet.
func (s *Service) RaisePodium(l *tick.Level, open bool) bool {
	x := s.landOf(l)
	if x == nil || x.fight == nil || x.fight.portal != nil || !x.fight.sees(s, x) {
		return false
	}
	at := s.podiumPlace(x)
	x.fight.portal = &at
	s.raisePodium(x, open)
	return true
}

// ResetCrystals takes the beams and the protection of the crystals on the spikes away.
func (s *Service) ResetCrystals(l *tick.Level) {
	if x := s.landOf(l); x != nil {
		for _, e := range x.crystals.list {
			if s.here(x, e) && spikeUnder(under(e)) {
				s.aimCrystal(e, nil)
			}
		}
		s.guardCrystals(x)
	}
}

// OpenGateway opens the next gateway, or one at a place. It returns false when there is none left.
func (s *Service) OpenGateway(l *tick.Level, at *geom.BlockPos) bool {
	x := s.landOf(l)
	if x == nil || x.fight == nil || at == nil && (len(x.fight.gateways) == 0 || !x.fight.sees(s, x)) {
		return false
	}
	if at == nil {
		s.openGateway(x)
	} else {
		s.openGatewayAt(x, *at)
	}
	return true
}

// --- whom a wither hunts ------------------------------------------------------------------------------------------------

// Prey returns whom a head of a wither hunts, the first one for the whole wither. ok is false for anybody else.
func (s *Service) Prey(e *entity.Entity, head int) (o *entity.Entity, ok bool) {
	l := s.landWith(e)
	if l == nil || e.Type != s.known.wither || head < 0 || head >= len(witherMind{}.heads) {
		return nil, false
	}
	return l.ents.ByID(l.withers.mind(e).heads[head].target), true
}

// SetPrey lets a head of a wither hunt somebody, or nobody, unless somebody objects.
func (s *Service) SetPrey(e *entity.Entity, head int, o *entity.Entity) bool {
	_, ok := s.Prey(e, head)
	if ok {
		l := s.landWith(e)
		s.aimWither(l, e, l.withers.mind(e), head, o, entities.AimByPlugin)
	}
	return ok
}

// --- dragons ------------------------------------------------------------------------------------------------------------

func (s *Service) dragonIn(e *entity.Entity) *land {
	if l := s.landWith(e); l != nil && e.Type == s.known.dragon {
		return l
	}
	return nil
}

// Podium returns where a dragon lands if a plugin has chosen that, or nil.
func (s *Service) Podium(e *entity.Entity) *geom.Vec3 {
	if l := s.dragonIn(e); l != nil {
		return l.dragons.mind(e).podium
	}
	return nil
}

// SetPodium chooses where a dragon lands from now on, nil for the usual place.
func (s *Service) SetPodium(e *entity.Entity, at *geom.Vec3) bool {
	l := s.dragonIn(e)
	if l != nil {
		l.dragons.mind(e).podium = at
	}
	return l != nil
}

// Limbs returns the boxes of the parts of a dragon in the order of their ids, which follow its own.
func (s *Service) Limbs(e *entity.Entity) []geom.AABB {
	if l := s.dragonIn(e); l != nil {
		return s.shapeDragon(l, e)
	}
	return nil
}

// --- bars ---------------------------------------------------------------------------------------------------------------

// Bar is the boss bar of a raid, a wither or a dragon.
type Bar struct {
	Title               text.Text
	Value               float32
	Color, Style, Flags uint8 // as clients count them
	Hidden              bool
	Viewers             []*entities.Player
}

// BarOf says whose bar is meant.
type BarOf struct {
	Raid   int32
	Wither *entity.Entity // the dragon of the level when both are nothing
}

func (s *Service) barOf(l *tick.Level, of BarOf) *bar {
	x := s.landOf(l)
	switch {
	case x == nil:
	case of.Raid != 0:
		if r := x.raids.find(of.Raid); r != nil {
			return &r.bar
		}
	case of.Wither != nil:
		return x.witherBar(of.Wither)
	case x.fight != nil:
		return &x.fight.bar
	}
	return nil
}

// BarFor returns false when there is no such bar.
func (s *Service) BarFor(l *tick.Level, of BarOf) (Bar, bool) {
	b := s.barOf(l, of)
	if b == nil {
		return Bar{}, false
	}
	x := Bar{Title: b.titled(b.title), Value: b.value, Color: b.color, Style: b.style, Flags: b.flags, Hidden: b.hidden}
	for id := range b.viewers {
		if p := s.env.Entities().PlayerByID(id); p != nil {
			x.Viewers = append(x.Viewers, p)
		}
	}
	return x, true
}

// ChangeBar gives a bar the look of x, whose viewers do not count.
func (s *Service) ChangeBar(l *tick.Level, of BarOf, x Bar) bool {
	b := s.barOf(l, of)
	if b == nil {
		return false
	}
	if !nbt.Equal(x.Title.Value, b.titled(b.title).Value) {
		b.other = &retitled{from: b.title, to: x.Title}
		b.tell(s, &out.BossBar{Op: barTitle, Title: x.Title})
	}
	if x.Color != b.color || x.Style != b.style {
		b.color, b.style = x.Color, x.Style
		b.tell(s, &out.BossBar{Op: barStyle, Color: b.color, Style: b.style})
	}
	if x.Flags != b.flags {
		b.flags = x.Flags
		b.tell(s, &out.BossBar{Op: barFlags, Flags: b.flags})
	}
	if x.Value != b.value {
		b.value = min(max(x.Value, 0), 1)
		b.tell(s, &out.BossBar{Op: barProgress, Value: b.value})
	}
	if b.hidden = x.Hidden; b.hidden {
		b.hide(s)
	}
	return true
}

// Watch lets a player always see a bar, or never.
func (s *Service) Watch(l *tick.Level, of BarOf, p *entities.Player, on bool) bool {
	b := s.barOf(l, of)
	if b == nil {
		return false
	}
	if b.wishes == nil {
		b.wishes = map[entity.ID]bool{}
	}
	if b.wishes[p.ID] = on; !on && b.viewers[p.ID] {
		b.takeFrom(s, p.ID)
	} else if on && !b.hidden {
		b.giveTo(p)
	}
	return true
}

// retitled is a title that a plugin has chosen. It counts until the usual one changes.
type retitled struct{ from, to text.Text }

func (b *bar) titled(usual text.Text) text.Text {
	if b.other != nil {
		if nbt.Equal(b.other.from.Value, usual.Value) {
			return b.other.to
		}
		b.other = nil
	}
	return usual
}

func (b *bar) tell(s *Service, m *out.BossBar) {
	m.ID = b.id
	for id := range b.viewers {
		if p := s.env.Entities().PlayerByID(id); p != nil && p.Client != nil {
			p.Client.Send(m)
		}
	}
}

func (b *bar) giveTo(p *entities.Player) {
	if b.viewers[p.ID] || p.Client == nil || b.id == ([16]byte{}) {
		return
	}
	if b.viewers == nil {
		b.viewers = map[entity.ID]bool{}
	}
	b.viewers[p.ID] = true
	p.Client.Send(&out.BossBar{ID: b.id, Op: barAdd, Title: b.titled(b.title), Value: b.value, Color: b.color, Style: b.style, Flags: b.flags})
}
