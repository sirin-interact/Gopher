package encounters

import (
	"math"
	"slices"
	"strconv"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// raids are those of one land.
type raids struct {
	list   []*raid
	byID   map[int32]*raid
	nearby map[raidArea][]*raid
	next   int32 // the last id
	time   int32
	raw    *nbt.Compound    // the file as it was read
	muster []*entity.Entity // buffer
}

func (x *raids) add(r *raid) {
	if x.byID == nil {
		x.byID = make(map[int32]*raid)
	}
	x.byID[r.id] = r
	x.list = append(x.list, r)
	if x.nearby == nil {
		x.indexAreas()
	} else {
		x.cover(r)
	}
}

func (x *raids) remove(r *raid) {
	x.list = slices.DeleteFunc(x.list, func(o *raid) bool { return o == r })
	delete(x.byID, r.id)
	x.indexAreas()
}

func (x *raids) move(r *raid, at geom.BlockPos) {
	was := areaOf(r.center)
	r.center = at
	if areaOf(at) != was {
		x.indexAreas()
	}
}

// A raid can only reach its own area and the eight next to it.
type raidArea struct{ x, z int32 }

func areaOf(at geom.BlockPos) raidArea { return raidArea{at.X >> 7, at.Z >> 7} }

// indexAreas keeps file order for ties. For up to nine raids, keep just
// the list instead of up to nine copies of each entry.
func (x *raids) indexAreas() {
	x.nearby = nil
	if len(x.list) <= 9 {
		return
	}
	x.nearby = make(map[raidArea][]*raid)
	for _, r := range x.list {
		x.cover(r)
	}
}

func (x *raids) cover(r *raid) {
	c := areaOf(r.center)
	for i := c.x - 1; i <= c.x+1; i++ {
		for j := c.z - 1; j <= c.z+1; j++ {
			a := raidArea{i, j}
			x.nearby[a] = append(x.nearby[a], r)
		}
	}
}

type raid struct {
	id, level int32
	center    geom.BlockPos // raiders keep a pointer to it
	started   bool          // its first wave has come
	status    string

	raw      *nbt.Compound // as it was read
	groups   int32         // waves without the extra one
	spawned  int32         // waves
	cooldown int32         // ticks until the next wave, 0 while one fights
	after    int32         // ticks since the last wave was beaten, and then since the end
	ticks    int64
	total    float32 // health of those who have come since the last wave began
	heroes   []entity.UUID

	// The rest is found again after a restart.
	fresh   bool   // it waits for the tick after the end of its omen
	why     Ending // it was stopped, "" when it has run its course
	alive   []*entity.Entity
	site    *geom.BlockPos // where the next wave comes
	share   float32        // of the health before the last blow, or without those who have left since, or unweighed
	counted int            // raiders at the last look, with those who left then
	bar     bar
	arena   arena
}

const (
	raidReach  = 96  // blocks around the center that belong to a raid
	raidLeash  = 112 // blocks from the center where raiders give up
	raidKept   = 176 // blocks from the center to a player who keeps the raid going, about as far as land runs around players
	raidDull   = 30  // looks in a row that find it alone until it gives up
	raidFresh  = 800 // ticks far from all players after which a raider is alone, and joins no raid
	raidThere  = 12  // blocks from its goal where a raider has come to it, a bit more than where it stops
	raidLook   = 20  // ticks between two looks at the land and the raiders
	raidPause  = 300 // ticks before the first wave
	raidRest   = 301 // ticks between two waves
	raidLasts  = 48000
	raidCalm   = 40  // ticks without raiders after the last wave until the victory
	raidCalls  = 16  // blocks around a raider from which it takes others along
	raidCheers = 600 // ticks from the end of the fight to that of the raid
	raidTells  = 20  // ticks from there until the bar tells who has won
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
		id: id, level: min(max(level, 1), raidWorst), center: center, status: ongoing, cooldown: raidPause, share: unweighed,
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
				s.holdRaid(l, r)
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

// holdRaid keeps the land of a raid while a player is near. Without one the raid goes on as long as something else keeps it.
func (s *Service) holdRaid(l *land, r *raid) {
	near := s.watched(l, block.Middle(r.center), raidKept)
	if r.arena.hold(s, l, near); !near {
		r.arena.look(s, l)
	}
}

// followVillage moves the center of a raid when nothing around it is claimed any more. Without a village close by the raid is over.
func (s *Service) followVillage(l *land, r *raid) {
	if s.inVillage(l, r.center, 1) {
		return
	}
	if at, ok := s.villageBeside(l, r.center); ok {
		l.raids.move(r, at)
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
	case len(r.alive) > 0 && r.started: // those who join before the first wave alarm nobody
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
	list := s.env.Entities().Raiders(l.Level, l.raids.muster[:0])
	villagers := make(map[*raid][]*entity.Entity)
	free := list[:0]
	for _, e := range list {
		x := entities.RaiderOf(e)
		if x == nil || entities.LivingOf(e).Dead() {
			continue
		}
		if x.Raid == 0 {
			if len(l.raids.list) > 0 && joins(e) {
				free = append(free, e)
			}
			continue
		}
		r := l.raids.find(x.Raid)
		if r == nil {
			s.env.Entities().Unlist(e)
			continue
		}
		if x.Wave > r.spawned {
			r.spawned, r.started, r.cooldown = x.Wave, true, 0
		}
		s.enlist(e, r, x.Wave)
		s.sendOn(l, e, r, villagers)
		r.alive = append(r.alive, e)
	}
	for _, e := range free {
		if r := s.raidNear(l, under(e)); r != nil && r.status == ongoing && r.arena.ready {
			s.joinRaid(e, r)
		}
	}
	clear(list)
	l.raids.muster = list[:0]
}

// joins reports whether a raider belongs to no raid and would take part in one.
func joins(e *entity.Entity) bool {
	x := entities.RaiderOf(e)
	return x != nil && x.Raid == 0 && x.Joins && !entities.LivingOf(e).Dead() && entities.Alone(e) <= raidFresh
}

// takeAlong lets raiders call the free ones around them, each at ticks of its own. So some join from outside of the raid.
func (s *Service) takeAlong(l *land, r *raid) {
	for _, e := range slices.Clone(r.alive) {
		if (s.now+uint64(e.ID))%raidLook == 0 && s.lives(l, e) && !e.Logic.(*entities.Mob).Still {
			for _, o := range s.near(l, e.Body.Pos, raidCalls, joins) {
				s.joinRaid(o, r)
			}
		}
	}
}

// keepRaiders strikes off those who are dead, which begins the wait for the next wave, and now and then those who have left, which
// does not: then the next wave comes at once.
func (s *Service) keepRaiders(l *land, r *raid) {
	r.alive = slices.DeleteFunc(r.alive, func(e *entity.Entity) bool {
		id, _, ok := raidOf(e)
		if e.Removed == entity.ChangedWorld {
			return false // the next look strikes it off, whatever the other land has made of it
		}
		return !ok || id != r.id || entities.LivingOf(e).Dead() || e.Removed != entity.Alive
	})
	if len(r.alive) == 0 && r.cooldown == 0 {
		r.cooldown = raidRest
	}
	if r.looks() {
		n := len(r.alive)
		if r.status == ongoing {
			r.counted = n
		}
		r.alive = slices.DeleteFunc(r.alive, func(e *entity.Entity) bool {
			x, here := entities.RaiderOf(e), s.here(l, e)
			if x.Dull++; entities.Alone(e) <= raidFresh || s.inVillage(l, under(e), 1) {
				x.Dull = 0
			}
			if here && apart(e.Body.Pos, block.Middle(r.center)) <= raidLeash && x.Dull < raidDull {
				return false
			}
			if here { // the land where the others are now looks after them
				s.env.Entities().Unlist(e)
			}
			r.total -= entities.LivingOf(e).Health
			return true
		})
		if len(r.alive) < n {
			r.share = unweighed
		}
	}
	led := slices.ContainsFunc(r.alive, func(e *entity.Entity) bool { return entities.RaiderOf(e).Leads })
	for _, e := range r.alive {
		entities.RaiderOf(e).Led = led
		s.env.Entities().Cheer(e, r.status == raidLost)
	}
}

func (x *raids) find(id int32) *raid {
	return x.byID[id]
}

func (s *Service) runRaid(l *land, r *raid) {
	if r.fresh {
		r.fresh = false
		return
	}
	if r.status == ongoing {
		if r.arena.ready && r.arena.free == nil {
			r.arena.look(s, l)
		}
		if !r.arena.ready {
			r.bar.hide(s)
			return
		}
		if r.ticks == 0 {
			s.showRaid(l, r)
		}
		r.ticks++
		s.followVillage(l, r)
	}
	s.keepRaiders(l, r)
	if r.status == ongoing {
		s.takeAlong(l, r)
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
	if r.ticks >= raidLasts || difficulty == peaceful || !s.rule(l, "minecraft:raids") {
		if r.status, r.why = raidStopped, Peace; r.ticks >= raidLasts {
			r.why = TooLong
		}
		return
	}
	if r.groups <= 0 {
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

// winRaid makes heroes of all who have killed a raider and are in this world, however far away. The dead count too, whose bodies may have left l.ents.
func (s *Service) winRaid(l *land, r *raid) {
	r.status, r.after = raidWon, 0
	var heroes []*entities.Player
	ents := s.env.Entities()
	for _, id := range r.heroes {
		if p := ents.PlayerByUUID(id); p != nil && p.Mode != entities.Spectator && ents.Level(p.Entity) == l.Level {
			heroes = append(heroes, p)
			s.honor(p, r.level)
		}
	}
	heroes = slices.DeleteFunc(heroes, func(p *entities.Player) bool { return ents.PlayerByID(p.ID) != p }) // some may leave when they hear of it
	s.herald.Decided(l.Level, r.report(), heroes)
}

func (s *Service) endRaid(l *land, r *raid) {
	l.raids.remove(r)
	ents := s.env.Entities()
	for _, e := range r.alive {
		if s.difficulty(l) == peaceful && ents.LeavesPeace(e) {
			ents.Erase(e, entities.Despawned)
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

// looks reports whether this is a tick in which raiders are struck off, the title is told and the bar comes and goes with players.
func (r *raid) looks() bool {
	if r.status == ongoing {
		return r.ticks%raidLook == 0
	}
	return r.after%raidLook == 0
}

func (s *Service) showRaid(l *land, r *raid) {
	title, value := raidersLeft(command.Translate("event.minecraft.raid"), r.counted), r.bar.value
	switch {
	case r.status != ongoing && r.after < raidTells:
	case r.status == raidWon:
		title = command.Translate("event.minecraft.raid.victory.full")
	case r.status == raidLost:
		title = command.Translate("event.minecraft.raid.defeat.full")
	case len(r.alive) > 0:
		if r.share == unweighed {
			r.weigh(nil)
		}
		value = r.share
	case r.spawned < r.waves():
		value = float32(raidPause-r.cooldown) / raidPause
	default:
		value = 0
	}
	looks, middle := r.looks(), block.Middle(r.center)
	r.bar.showTo(s, title, value, func(p *entities.Player, has bool) bool {
		if !looks {
			return has
		}
		return s.env.Entities().Level(p.Entity) == l.Level && apart(p.Body.Pos, middle) < raidReach
	})
}

const unweighed = -1

// weigh finds out which share of its health a wave has without one of them.
func (r *raid) weigh(gone *entity.Entity) {
	if r.share = unweighed; len(r.alive) == 0 {
		return
	}
	var left float32
	for _, e := range r.alive {
		if e != gone {
			left += entities.LivingOf(e).Health
		}
	}
	if r.total <= 0 {
		r.total = max(left, 1)
	}
	r.share = left / r.total
}

const raidersFew = 2 // so many are counted in the title

// raidersLeft is the title of a raid with so many raiders.
func raidersLeft(title text.Text, n int) text.Text {
	if n > 0 && n <= raidersFew {
		left := command.Translate("event.minecraft.raid.raiders_remaining", strconv.Itoa(n))
		title.Value.(*nbt.Compound).Put("extra", nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("text", " - "), left.Value))
	}
	return title
}

// raidNear returns the closest raid around a place, also one that has just been won or lost, or nil.
func (s *Service) raidNear(l *land, at geom.BlockPos) (found *raid) {
	closest := math.Inf(1)
	list := l.raids.list
	if l.raids.nearby != nil {
		list = l.raids.nearby[areaOf(at)]
	}
	for _, r := range list {
		if d := apart(block.Middle(r.center), block.Middle(at)); d < min(raidReach, closest) {
			found, closest = r, d
		}
	}
	return found
}

// raided reports whether a being is close to a raid.
func (s *Service) raided(e *entity.Entity) bool {
	l := s.landWith(e)
	return l != nil && s.raidNear(l, under(e)) != nil
}

// beginRaid lets a raid come over the village around a place, where none may be going on.
func (s *Service) beginRaid(l *land, p *entities.Player, at geom.BlockPos, level int32) {
	x := &l.raids
	x.next++
	r := newRaid(x.next, level, s.villageMiddle(l, at))
	r.groups, r.fresh = raidGroups[s.difficulty(l)], true
	if !s.herald.Raiding(l.Level, r.report(), p) || s.landOf(l.Level) != l {
		return
	}
	x.add(r)
	s.holdRaid(l, r)
	s.env.Count(p, "minecraft:raid_trigger")
	s.env.Feats.Tell(p.Entity, feat.Feat{Kind: "minecraft:voluntary_exile"})
}

// raiderHurt is called for beings of a raid before they lose health, which the bar shows with the next blow.
func (s *Service) raiderHurt(l *land, e *entity.Entity) {
	if r := l.raidOf(e); r != nil {
		s.weighRaid(l, r, nil)
	}
}

// raiderDied is called for beings of a raid after nobody objected to their death. Only who struck the last blow may become a hero.
func (s *Service) raiderDied(l *land, e, by *entity.Entity) {
	r := l.raidOf(e)
	if r == nil {
		return
	}
	s.weighRaid(l, r, e)
	if by == nil {
		return
	}
	if p, ok := by.Logic.(*entities.Player); ok && !slices.Contains(r.heroes, p.UUID) {
		r.heroes = append(r.heroes, p.UUID)
	}
}

func (s *Service) weighRaid(l *land, r *raid, gone *entity.Entity) {
	if r.weigh(gone); r.arena.ready {
		s.showRaid(l, r)
	}
}

// raidOf returns the raid that a being fights in, or nil when it is over.
func (l *land) raidOf(e *entity.Entity) *raid {
	id, _, _ := raidOf(e)
	if r := l.raids.find(id); id != 0 && r != nil && r.status == ongoing {
		return r
	}
	return nil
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
	r.share = unweighed
}

// sendOn lets a raider that has come to its goal and sees nobody look for one of the villagers that are left.
func (s *Service) sendOn(l *land, e *entity.Entity, r *raid, villagers map[*raid][]*entity.Entity) {
	x := entities.RaiderOf(e)
	way := block.Middle(*x.Goal).Minus(e.Body.Pos)
	if r.status != ongoing || entities.TargetOf(e) != 0 || math.Hypot(way.X, way.Z) > raidThere {
		return
	}
	list, seen := villagers[r]
	if !seen {
		list = s.villagersOf(l, r)
		villagers[r] = list
	}
	if len(list) > 0 {
		at := under(list[s.rand.IntN(len(list))])
		x.Goal = &at
	}
}

// discharge makes an ordinary being of a raider.
func (s *Service) discharge(e *entity.Entity) { s.env.Entities().Enlist(e, 0, 0) }
