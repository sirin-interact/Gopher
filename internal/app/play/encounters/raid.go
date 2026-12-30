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
	next int32 // the last id
	time int32
	raw  *nbt.Compound // the file as it was read
	used bool          // there has been a raid or a file
}

type raid struct {
	id, level int32
	center    geom.BlockPos // raiders keep a pointer to it
	started   bool          // its first wave has come
	status    string

	raw      *nbt.Compound // as it was read
	groups   int32         // waves without the extra one, 0 before the first
	spawned  int32         // waves
	cooldown int32         // ticks until the next wave, 0 while one fights
	after    int32         // ticks since the last wave was beaten, and then since the end
	ticks    int64
	total    float32 // health of those who have come since the last wave began
	heroes   []entity.UUID

	// The rest is found again after a restart.
	why    Ending // it was stopped, "" when it has run its course
	chosen bool   // a plugin has said how many waves there are
	alive  []*entity.Entity
	site   *geom.BlockPos // where the next wave comes
	left   float32        // health of the living at the last look
	share  float32        // of the health when somebody last came, got hurt or left
	bar    bar
	arena  arena
}

const (
	raidReach  = 96  // blocks around the center that belong to a raid
	raidLeash  = 112 // blocks from the center where raiders give up
	raidKept   = 176 // blocks from the center to a player who keeps the raid going, about as far as land runs around players
	raidSeen   = 32  // blocks to a player who keeps a raider outside of the village busy
	raidDull   = 69  // looks in a row that find it alone until it gives up
	raidFresh  = 800 // ticks far from all players after which a raider that may vanish joins no raid
	raidThere  = 12  // blocks from its goal where a raider has come to it, a bit more than where it stops
	raidLook   = 20  // ticks between two looks at the land and the raiders
	raidPause  = 300 // ticks before a wave
	raidLasts  = 48000
	raidCalm   = 40  // ticks without raiders after the last wave until the victory
	raidCheers = 600 // ticks from the end of the fight to that of the raid
	raidWorst  = 5   // highest level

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
		id: id, level: min(max(level, 1), raidWorst), center: center, status: ongoing, cooldown: raidPause, left: anyHealth,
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
				r.arena.hold(s, l, s.watched(l, block.Middle(r.center), raidKept))
			}
		}
		s.musterRaiders(l)
		for _, r := range x.list {
			s.alarmVillage(l, r)
		}
	}
	for _, r := range slices.Clone(x.list) {
		s.runRaid(l, r)
	}
}

// followVillage moves the center of a raid when nothing around it is claimed any more. Without a village close by the raid is over.
func (s *Service) followVillage(l *land, r *raid) {
	if s.inVillage(l, r.center, 1) {
		return
	}
	if at, ok := s.villageBeside(l, r.center); ok {
		r.center = at
		r.arena.move(s, l, at.Chunk())
		return
	}
	r.after, r.status = 0, raidStopped
	if r.why = NoVillage; r.started {
		r.status, r.why = raidLost, ""
		s.herald.Decided(l.Level, r.report(), nil)
	}
}

// alarmVillage tells the villagers what goes on.
func (s *Service) alarmVillage(l *land, r *raid) {
	what := entities.WaveComes
	switch {
	case r.status == raidWon:
		what = entities.RaidWon
	case r.status != ongoing || !r.arena.ready:
		return
	case len(r.alive) > 0:
		what = entities.WaveFights
	}
	for _, e := range s.near(l, block.Middle(r.center), raidReach, s.isVillager) {
		s.env.Entities().Alarm(e, what, raidLook+1)
	}
}

// villagersOf returns the villagers that a raid is about, also those who have run away from it.
func (s *Service) villagersOf(l *land, r *raid) []*entity.Entity {
	return s.near(l, block.Middle(r.center), raidLeash, s.isVillager)
}

// musterRaiders finds out who belongs to which raid. Files of different age, commands and plugins may have changed that. Those
// who are free join the raid that they are close to.
func (s *Service) musterRaiders(l *land) {
	for _, r := range l.raids.list { // keepRaiders has to see who has gone to another land
		r.alive = slices.DeleteFunc(r.alive, func(e *entity.Entity) bool { return e.Removed != entity.ChangedWorld })
	}
	for e := range l.ents.All() {
		x := entities.RaiderOf(e)
		if x == nil || entities.LivingOf(e).Dead() {
			continue
		}
		if x.Raid == 0 {
			if r := s.raidNear(l, under(e)); r != nil && r.arena.ready && x.Joins && entities.Alone(e) <= raidFresh {
				s.joinRaid(e, r)
			}
			continue
		}
		r := l.raids.find(x.Raid)
		if r == nil {
			s.discharge(e)
			continue
		}
		if x.Wave > r.spawned {
			r.spawned, r.started, r.cooldown = x.Wave, true, 0
		}
		s.enlist(e, r, x.Wave)
		s.sendOn(l, e, r)
		r.alive = append(r.alive, e)
		if s.inVillage(l, under(e), 1) || len(s.people(l, e.Body.Pos, raidSeen)) > 0 {
			x.Dull = 0
		} else if r.arena.ready {
			x.Dull++
		}
	}
}

// keepRaiders strikes off those who are dead, which begins the wait for the next wave, and now and then those who have left, which
// does not: then the next wave comes at once.
func (s *Service) keepRaiders(l *land, r *raid) {
	r.alive = slices.DeleteFunc(r.alive, func(e *entity.Entity) bool {
		id, _, ok := raidOf(e)
		return !ok || id != r.id || entities.LivingOf(e).Dead() || e.Removed != entity.Alive && e.Removed != entity.ChangedWorld
	})
	if len(r.alive) == 0 && r.cooldown == 0 {
		r.cooldown = raidPause
	}
	if s.now%raidLook == 0 {
		r.alive = slices.DeleteFunc(r.alive, func(e *entity.Entity) bool {
			here := s.here(l, e)
			if here && apart(e.Body.Pos, block.Middle(r.center)) <= raidLeash && entities.RaiderOf(e).Dull < raidDull {
				return false
			}
			if here { // the land where the others are now looks after them
				s.discharge(e)
			}
			return true
		})
	}
	led := slices.ContainsFunc(r.alive, func(e *entity.Entity) bool { return entities.RaiderOf(e).Leads })
	for _, e := range r.alive {
		entities.RaiderOf(e).Led = led
		s.env.Entities().Cheer(e, r.status == raidLost)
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
		s.followVillage(l, r)
	}
	s.keepRaiders(l, r)
	if r.status == ongoing {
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

// anyHealth is more than a wave can have, for a share that has to be found out.
const anyHealth = math.MaxFloat32

// health returns the share that a wave still has. It does not follow those who heal before somebody gets hurt again.
func (r *raid) health() float32 {
	var left float32
	for _, e := range r.alive {
		left += entities.LivingOf(e).Health
	}
	if r.total <= 0 {
		r.total = left
	}
	if left < r.left {
		r.share = left / r.total
	}
	r.left = left
	return r.share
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
	x.next, x.used = x.next+1, true
	r := newRaid(x.next, level, s.villageMiddle(l, at))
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
	fresh := !x.Active || x.Goal == nil
	if s.env.Entities().Enlist(e, r.id, wave) && fresh {
		x.Goal = &r.center
	}
}

// joinRaid takes somebody in who counts like the raiders of the present wave.
func (s *Service) joinRaid(e *entity.Entity, r *raid) {
	s.enlist(e, r, r.spawned)
	r.alive = append(r.alive, e)
	r.total += entities.LivingOf(e).Health
	r.left = anyHealth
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

// discharge makes an ordinary being of a raider.
func (s *Service) discharge(e *entity.Entity) { s.env.Entities().Enlist(e, 0, 0) }
