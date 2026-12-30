package encounters

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// raidWave is how many raiders of each kind come at once, and who sits on the first ravagers. The riders are not counted.
type raidWave struct {
	pillagers, vindicators, evokers, witches, ravagers int32
	riders                                             []key.Key
}

const (
	raidPillager   key.Key = "minecraft:pillager"
	raidVindicator key.Key = "minecraft:vindicator"
	raidEvoker     key.Key = "minecraft:evoker"
	raidWitch      key.Key = "minecraft:witch"
	raidRavager    key.Key = "minecraft:ravager"
)

// raidWaves are the raiders that always come. An extra wave repeats the last one.
var raidWaves = [...]raidWave{
	{pillagers: 4},
	{pillagers: 3, vindicators: 2},
	{pillagers: 3, ravagers: 1},
	{pillagers: 4, vindicators: 1, witches: 3},
	{pillagers: 4, vindicators: 4, evokers: 1, ravagers: 1},
	{pillagers: 4, vindicators: 2, evokers: 1},
	{pillagers: 2, vindicators: 5, evokers: 2, witches: 1, ravagers: 2},
}

var raidGroups = [...]int32{easy: 3, normal: 5, hard: 7}

// nextWave draws lots for a wave, from 1 on. What is beyond the groups is an extra one.
func (s *Service) nextWave(difficulty uint8, groups, n int32) raidWave {
	extra := n > groups
	n = min(max(min(n, groups), 1), int32(len(raidWaves)))
	w := raidWaves[n-1]
	w.pillagers += s.moreRaiders(difficulty)
	if n > 1 || difficulty > easy {
		w.vindicators += s.moreRaiders(difficulty)
	}
	if difficulty > easy && (n == 3 || n >= 5) {
		w.witches += s.rand.Int32N(2)
	}
	if difficulty > easy && extra {
		w.ravagers += s.rand.Int32N(2)
	}
	switch {
	case n == 5 && !extra:
		w.riders = []key.Key{raidPillager}
	case n == 7:
		w.riders = []key.Key{raidEvoker, raidVindicator, raidPillager}
	}
	return w
}

func (s *Service) moreRaiders(difficulty uint8) int32 {
	switch {
	case difficulty == easy && s.rand.IntN(4) == 0, difficulty == normal && s.rand.IntN(2) == 0:
		return 1
	case difficulty == hard && s.rand.IntN(2) == 0:
		return 1 + s.rand.Int32N(2)
	}
	return 0
}

const (
	raidSearch   = 5      // ticks between two looks for the place of the next wave
	raidTries    = 8      // places in each of them
	raidLastTry  = 6 * 20 // places when the wave is due
	raidClosest  = 20     // blocks from the center
	raidFarthest = 96     // when the time until the wave begins
	raidSlack    = 4      // blocks that raiders may stray from there without leaving the raid
	raidWidth    = 24     // blocks from the closest to the farthest place in a look
)

// awaitWave lets the time until the next wave pass, looks for its place and brings it.
func (s *Service) awaitWave(l *land, r *raid) {
	if r.cooldown--; r.cooldown > 0 {
		if r.site == nil && r.cooldown%raidSearch == 0 {
			r.site = s.raidSite(l, r, raidTries)
		}
		return
	}
	if r.site != nil {
		r.site = s.raidSpot(l, r, r.site.X, r.site.Z) // somebody may have built there
	}
	if r.site == nil {
		r.site = s.raidSite(l, r, raidLastTry)
	}
	if r.site == nil {
		r.status, r.why = raidStopped, NoPlace
		return
	}
	s.sendWave(l, r)
}

// raidSite looks for a place outside of villages, closer and closer. When the wave is due, any place at the center will do.
func (s *Service) raidSite(l *land, r *raid, tries int) *geom.BlockPos {
	to := raidClosest + (raidFarthest-raidClosest)*float64(r.cooldown)/raidPause
	from := max(to-raidWidth, raidClosest)
	if r.cooldown <= 0 {
		from, to = 0, raidClosest
	}
	for range tries {
		away, way := from+s.rand.Float64()*(to-from), s.rand.Float64()*2*math.Pi
		x, z := r.center.X+int32(math.Round(away*math.Cos(way))), r.center.Z+int32(math.Round(away*math.Sin(way)))
		if at := s.raidSpot(l, r, x, z); at != nil && (r.cooldown <= 0 || !s.inVillage(l, *at, 1)) {
			return at
		}
	}
	return nil
}

// raidSpot returns the top of a column when raiders can stand there, or nil.
func (s *Service) raidSpot(l *land, r *raid, x, z int32) *geom.BlockPos {
	at := geom.BlockPos{X: x, Z: z}
	if !s.runs(l, at.Chunk()) {
		return nil
	}
	at.Y = l.Blocks.Column(at.Chunk()).Height(world.MotionBlocking, x, z)
	below := l.stateAt(geom.BlockPos{X: x, Y: at.Y - 1, Z: z})
	if _, may := slices.BinarySearch(s.data.Spawns[s.data.States[below].SpawnRule], s.known.pillager); !may || s.data.States[l.stateAt(at)].Block == s.known.scaffolding {
		return nil
	}
	if max(at.Y-r.center.Y, r.center.Y-at.Y) >= raidReach || apart(block.Middle(at), block.Middle(r.center)) > raidLeash-raidSlack {
		return nil
	}
	return &at
}

// sendWave takes note of a wave before anybody appears, so that it never comes twice.
func (s *Service) sendWave(l *land, r *raid) {
	from := block.Middle(*r.site)
	from.Y = float64(r.site.Y)
	r.spawned, r.started, r.site, r.cooldown, r.total, r.low = r.spawned+1, true, nil, raidPause, 0, 1
	s.blowRaidHorn(l, r, from)
	w := s.nextWave(s.difficulty(l), r.groups, r.spawned)
	for _, x := range []struct {
		name key.Key
		n    int32
	}{{raidPillager, w.pillagers}, {raidVindicator, w.vindicators}, {raidEvoker, w.evokers}, {raidWitch, w.witches}} {
		for range x.n {
			s.sendRaider(l, r, x.name, from)
		}
	}
	for i := range int(w.ravagers) {
		beast := s.sendRaider(l, r, raidRavager, from)
		if i < len(w.riders) {
			s.env.Entities().Ride(s.sendRaider(l, r, w.riders[i], from), beast) // nobody rides on nil
		}
	}
	for _, e := range s.near(l, block.Middle(r.center), raidReach, func(e *entity.Entity) bool {
		x := entities.RaiderOf(e)
		return x != nil && x.Joins && x.Raid == 0 && !entities.LivingOf(e).Dead()
	}) {
		s.joinRaid(e, r)
	}
	s.herald.Arrived(l.Level, r.report(), slices.Clone(r.alive))
}

var raidArms = map[key.Key]string{raidPillager: "minecraft:crossbow", raidVindicator: "minecraft:iron_axe"}

// sendRaider returns nil when somebody objects.
func (s *Service) sendRaider(l *land, r *raid, name key.Key, from geom.Vec3) *entity.Entity {
	c := being(name, from, yawOf(minus(block.Middle(r.center), from))).Put("RaidId", r.id).Put("Wave", r.spawned).PutBool("CanJoinRaid", true)
	if arm := raidArms[name]; arm != "" {
		c.Put("equipment", nbt.NewCompound().Put("mainhand", nbt.NewCompound().Put("id", arm).Put("count", int32(1))))
	}
	e := s.create(l, c, "RAID")
	if e != nil {
		s.joinRaid(e, r)
	}
	return e
}

func (s *Service) joinRaid(e *entity.Entity, r *raid) {
	s.enlist(e, r, r.spawned)
	r.alive = append(r.alive, e)
	r.total += s.mostHealth(e)
}

const (
	raidHornReach  = 64 // blocks
	raidHornAway   = 13 // blocks from the ears of a player
	raidHornVolume = 64
	raidHornSource = 6 // source of a sound
)

// blowRaidHorn lets everybody hear where a wave comes from.
func (s *Service) blowRaidHorn(l *land, r *raid, from geom.Vec3) {
	for _, p := range l.players {
		if p.Client == nil || !s.here(l, p.Entity) || !r.bar.viewers[p.ID] && apart(p.Body.Pos, from) > raidHornReach {
			continue
		}
		at, way := from, minus(from, p.Body.Pos)
		if far := length(way); far > raidHornAway {
			at = plus(p.Body.Pos, times(way, raidHornAway/far))
		}
		p.Client.Send(s.sound(at, "minecraft:event.raid.horn", raidHornSource, raidHornVolume, 1))
	}
}
