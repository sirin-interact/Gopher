package encounters

import (
	"math"
	"slices"
	"strconv"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// raids are those of one land.
type raids struct {
	list []*raid
	next int32 // id
	time int32
	raw  *nbt.Compound // the file as it was read
	used bool          // there has been a raid or a file
}

type raid struct {
	id, level int32
	center    geom.BlockPos // never changes, raiders may keep a pointer to it
	started   bool          // its first wave has come
	status    string

	raw      *nbt.Compound // as it was read
	groups   int32         // waves without the extra one, 0 before the first
	spawned  int32         // waves
	cooldown int32         // ticks until the next wave
	after    int32         // ticks since the last wave was beaten, and then since the end
	ticks    int64
	total    float32 // health of a whole wave
	heroes   []entity.UUID

	// The rest is found again after a restart.
	why    Ending // it was stopped, "" when it has run its course
	chosen bool   // a plugin has said how many waves there are
	alive  []*entity.Entity
	site   *geom.BlockPos // where the next wave comes
	low    float32        // least share of the health of this wave so far
	bar    bar
	arena  arena
}

const (
	raidReach   = 96  // blocks around the center that belong to a raid
	raidLeash   = 112 // blocks from the center where raiders give up, and where a player keeps the raid going
	raidThere   = 12  // blocks from its goal where a raider has come to it, a bit more than where it stops
	raidLook    = 20  // ticks between two looks at the village and the raiders
	raidPause   = 300 // ticks before a wave
	raidLasts   = 48000
	raidCalm    = 40  // ticks without raiders after the last wave until the victory
	raidCheers  = 600 // ticks from the end of the fight to that of the raid
	raidVillage = 2   // sections around the center in which something of the village must be left
	raidWorst   = 5   // highest level

	ongoing     = "ongoing"
	raidWon     = "victory"
	raidLost    = "loss"
	raidStopped = "stopped"
)

const (
	raidRed    = 2
	raidTenths = 2 // style of a bar with ten parts
)

func newRaid(id, level int32, center geom.BlockPos) *raid {
	return &raid{
		id: id, level: min(max(level, 1), raidWorst), center: center, status: ongoing, cooldown: raidPause, low: 1,
		bar: bar{color: raidRed, style: raidTenths}, arena: arena{at: center.Chunk()},
	}
}

// waves returns how many there are, with the extra one for a bad omen of a higher level.
func (r *raid) waves() int32 {
	if r.level > 1 {
		return r.groups + 1
	}
	return r.groups
}

func (s *Service) runRaids(l *land) {
	x := &l.raids
	x.time++
	if s.now%raidLook == 0 {
		for _, r := range x.list {
			if r.status == ongoing {
				s.visitRaid(l, r)
			}
		}
		s.musterRaiders(l)
	}
	for _, r := range slices.Clone(x.list) {
		r.alive = slices.DeleteFunc(r.alive, func(e *entity.Entity) bool { return !s.inRaid(l, r, e) })
		s.runRaid(l, r)
	}
}

// inRaid reports whether a raider still fights.
func (s *Service) inRaid(l *land, r *raid, e *entity.Entity) bool {
	id, _, ok := raidOf(e)
	return ok && id == r.id && s.here(l, e) && !entities.LivingOf(e).Dead()
}

// visitRaid finds out whether a raid can go on. Without all of its land nobody can tell.
func (s *Service) visitRaid(l *land, r *raid) {
	r.arena.hold(s, l, s.watched(l, block.Middle(r.center), raidLeash))
	if !r.arena.ready || len(s.villagersOf(l, r)) > 0 && s.villageHome(l, r.center, raidVillage) {
		return
	}
	r.after, r.status = 0, raidStopped
	if r.why = NoVillage; r.started {
		r.status, r.why = raidLost, ""
		s.herald.Decided(l.Level, r.report(), nil)
	}
}

// villagersOf returns the villagers that a raid is about, also those who have run away from it.
func (s *Service) villagersOf(l *land, r *raid) []*entity.Entity {
	return s.near(l, block.Middle(r.center), raidLeash, s.isVillager)
}

// musterRaiders finds out who belongs to which raid. Files of different age, commands and plugins may have changed that.
func (s *Service) musterRaiders(l *land) {
	for _, r := range l.raids.list {
		r.alive = r.alive[:0]
	}
	for e := range l.ents.All() {
		id, wave, ok := raidOf(e)
		if !ok {
			continue
		}
		r := l.raids.find(id)
		if r == nil || apart(e.Body.Pos, block.Middle(r.center)) > raidLeash {
			s.discharge(e)
			continue
		}
		if wave > r.spawned {
			r.spawned, r.started = wave, true
		}
		s.enlist(e, r, wave)
		s.sendOn(l, e, r)
		s.env.Entities().Cheer(e, r.status == raidLost)
		r.alive = append(r.alive, e)
	}
}

func (x *raids) find(id int32) *raid {
	if i := slices.IndexFunc(x.list, func(r *raid) bool { return r.id == id }); i >= 0 {
		return x.list[i]
	}
	return nil
}

func (s *Service) runRaid(l *land, r *raid) {
	if r.status == ongoing {
		if !r.arena.ready {
			r.bar.hide(s)
			return
		}
		s.moveRaid(l, r)
	} else {
		r.after++
	}
	if r.status == ongoing || (r.status == raidWon || r.status == raidLost) && r.after < raidCheers {
		s.showRaid(l, r)
	} else {
		s.endRaid(l, r)
	}
}

func (s *Service) moveRaid(l *land, r *raid) {
	difficulty := s.difficulty(l)
	if r.ticks++; r.ticks >= raidLasts || difficulty == peaceful || !s.rule(l, "minecraft:raids") {
		if r.status, r.why = raidStopped, Peace; r.ticks >= raidLasts {
			r.why = TooLong
		}
		return
	}
	if r.spawned == 0 && !r.chosen || r.groups <= 0 {
		r.groups = raidGroups[difficulty]
	}
	switch {
	case len(r.alive) > 0:
	case r.spawned < r.waves():
		s.awaitWave(l, r)
	default:
		if r.after++; r.after >= raidCalm {
			s.winRaid(l, r)
		}
	}
}

// winRaid makes heroes of all who have killed a raider and are still there.
func (s *Service) winRaid(l *land, r *raid) {
	r.status, r.after = raidWon, 0
	var heroes []*entities.Player
	for _, id := range r.heroes {
		players := s.env.Entities().Players()
		i := slices.IndexFunc(players, func(p *entities.Player) bool { return p.UUID == id })
		if i >= 0 && players[i].Mode != entities.Spectator {
			s.honor(players[i], r.level)
			heroes = append(heroes, players[i])
		}
	}
	s.herald.Decided(l.Level, r.report(), heroes)
}

func (s *Service) endRaid(l *land, r *raid) {
	l.raids.list = slices.DeleteFunc(l.raids.list, func(o *raid) bool { return o == r })
	for _, e := range r.alive {
		if s.difficulty(l) == peaceful {
			s.env.Entities().Erase(e, entities.Despawned)
		} else {
			s.discharge(e)
		}
	}
	s.closeRaid(l, r)
	if r.why == "" {
		r.why = Finished
	}
	s.herald.Ended(l.Level, r.report(), r.why)
}

func (s *Service) closeRaid(l *land, r *raid) {
	r.bar.hide(s)
	r.arena.hold(s, l, false)
}

// closeRaids takes the bars away and lets go of the land.
func (s *Service) closeRaids(l *land) {
	for _, r := range l.raids.list {
		s.closeRaid(l, r)
	}
}

func (s *Service) showRaid(l *land, r *raid) {
	title, value := translate("event.minecraft.raid"), float32(0)
	switch {
	case r.status == raidWon:
		title = translate("event.minecraft.raid.victory.full")
	case r.status == raidLost:
		title = translate("event.minecraft.raid.defeat.full")
	case len(r.alive) > 0:
		title, value = raidersLeft(title, len(r.alive)), r.health()
	case r.spawned < r.waves():
		value = float32(raidPause-r.cooldown) / raidPause
	}
	r.bar.show(s, l, block.Middle(r.center), raidReach, raidReach, title, value)
}

// health returns the share that a wave still has. It never rises.
func (r *raid) health() float32 {
	var left float32
	for _, e := range r.alive {
		left += entities.LivingOf(e).Health
	}
	r.total = max(r.total, left)
	r.low = min(r.low, left/r.total)
	return r.low
}

const raidersFew = 2 // so many are counted in the title

// raidersLeft is the title of a raid with so many raiders.
func raidersLeft(title text.Text, n int) text.Text {
	if n <= raidersFew {
		left := translate("event.minecraft.raid.raiders_remaining", strconv.Itoa(n))
		title.Value.(*nbt.Compound).Put("extra", nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("text", " - "), left.Value))
	}
	return title
}

// raidNear returns the closest raid around a place that is not over yet, or nil.
func (s *Service) raidNear(l *land, at geom.BlockPos) (found *raid) {
	closest := math.Inf(1)
	for _, r := range l.raids.list {
		if d := apart(block.Middle(r.center), block.Middle(at)); r.status == ongoing && d < min(raidReach, closest) {
			found, closest = r, d
		}
	}
	return found
}

// beginRaid lets a raid come over the village around a place, where none may be going on.
func (s *Service) beginRaid(l *land, p *entities.Player, at geom.BlockPos, level int32) {
	x := &l.raids
	r := newRaid(x.next, level, s.villageMiddle(l, at))
	x.next, x.used = x.next+1, true
	if !s.herald.Raiding(l.Level, r.report(), p) || s.landOf(l.Level) != l {
		return
	}
	x.list = append(x.list, r)
	s.env.Count(p, "minecraft:raid_trigger")
}

// raiderDied is called for beings of a raid after nobody objected to their death.
func (s *Service) raiderDied(l *land, e *entity.Entity) {
	id, _, ok := raidOf(e)
	r := l.raids.find(id)
	if !ok || r == nil || r.status != ongoing {
		return
	}
	if p := s.env.Entities().PlayerByID(entities.LivingOf(e).Attacker()); p != nil && !slices.Contains(r.heroes, p.UUID) {
		r.heroes = append(r.heroes, p.UUID)
	}
}

// raidOf returns the raid that a being takes part in.
func raidOf(e *entity.Entity) (raid, wave int32, ok bool) {
	x := entities.RaiderOf(e)
	if x == nil || x.Raid == 0 {
		return 0, 0, false
	}
	return x.Raid, x.Wave, true
}

func (s *Service) enlist(e *entity.Entity, r *raid, wave int32) {
	x := entities.RaiderOf(e)
	fresh := x != nil && (!x.Active || x.Goal == nil)
	if s.env.Entities().Enlist(e, r.id, wave) {
		if fresh {
			x.Goal = &r.center
		}
		e.Logic.(*entities.Mob).Stays = true
	}
}

// sendOn lets a raider that has come to its goal and sees nobody look for one of the villagers that are left.
func (s *Service) sendOn(l *land, e *entity.Entity, r *raid) {
	x := entities.RaiderOf(e)
	way := minus(block.Middle(*x.Goal), e.Body.Pos)
	if r.status != ongoing || entities.TargetOf(e) != 0 || math.Hypot(way.X, way.Z) > raidThere {
		return
	}
	if list := s.villagersOf(l, r); len(list) > 0 {
		at := under(list[s.rand.IntN(len(list))])
		x.Goal = &at
	}
}

// discharge makes an ordinary being of a raider. Only one with a name stays for ever.
func (s *Service) discharge(e *entity.Entity) {
	ents := s.env.Entities()
	if ents.Enlist(e, 0, 0) {
		e.Logic.(*entities.Mob).Stays = e.Meta[ents.Types.Slot("Entity", "DATA_CUSTOM_NAME")] != nil
	}
}
