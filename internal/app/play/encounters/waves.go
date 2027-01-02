package encounters

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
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
	w.vindicators += s.moreRaiders(difficulty)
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
		w.riders = []key.Key{raidEvoker, raidVindicator, raidVindicator}
	}
	return w
}

func (s *Service) moreRaiders(difficulty uint8) int32 {
	switch {
	case difficulty == easy && s.rand.IntN(4) == 0, difficulty == normal && s.rand.IntN(2) == 0:
		return 1
	case difficulty == hard:
		return s.rand.Int32N(3)
	}
	return 0
}

const (
	raidSearch  = 5      // ticks between two looks for the place of the next wave
	raidTries   = 8      // places in each of them
	raidLastTry = 6 * 20 // places when the wave is due
	raidShrinks = 7.04   // blocks in each second that the circle on which raiders look gets smaller
	raidCrosses = 7.7    // blocks from the center when the wave is due, on the other side of it
	raidStrays  = 3      // places in a row to the east and to the south, of which each look takes one
	raidShuns   = 8      // seconds before a wave until which no place in a village will do
)

// raidStrides are the blocks between these places, by the whole seconds until the wave.
var raidStrides = [raidPause/20 + 1]int32{-1, -1, 0, 0, 0, 0, 1, 1, 1, 1, 1, 2, 2, 2, 2, 3}

// awaitWave lets the time until the next wave pass, looks for its place and brings it. A place that was found stays, whatever is built
// there meanwhile.
func (s *Service) awaitWave(l *land, r *raid) {
	if r.site != nil && !s.runs(l, r.site.Chunk()) {
		r.site = nil
	}
	if r.cooldown > 0 {
		if r.site == nil && r.cooldown%raidSearch == 0 {
			r.site = s.raidSite(l, r, raidTries)
		}
		if r.cooldown--; r.cooldown > 0 {
			return
		}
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

// raidSite looks for a place outside of villages, closer and closer. In the last seconds it may also be inside.
func (s *Service) raidSite(l *land, r *raid, tries int) *geom.BlockPos {
	seconds := min(max(r.cooldown, 0)/20, int32(len(raidStrides)-1))
	away, stride := raidShrinks*float64(seconds)-raidCrosses, raidStrides[seconds]
	for range tries {
		sin, cos := math.Sincos(s.rand.Float64() * 2 * math.Pi)
		x := r.center.X + int32(math.Floor(away*cos)) + stride*s.rand.Int32N(raidStrays)
		z := r.center.Z + int32(math.Floor(away*sin)) + stride*s.rand.Int32N(raidStrays)
		if at := s.raidSpot(l, r, x, z); at != nil && (seconds < raidShuns || !s.inVillage(l, *at, 1)) {
			return at
		}
	}
	return nil
}

// raidSpot returns the top of a column when raiders can stand there, or nil. High above the village they may be too far away to stay
// in the raid.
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
	if max(at.Y-r.center.Y, r.center.Y-at.Y) > raidReach {
		return nil
	}
	return &at
}

// sendWave takes note of a wave before anybody appears, so that it never comes twice. The first one who appears is the captain.
func (s *Service) sendWave(l *land, r *raid) {
	from := block.Middle(*r.site)
	from.Y = float64(r.site.Y + 1)
	r.spawned, r.started, r.site, r.cooldown, r.total = r.spawned+1, true, nil, 0, 0
	s.blowRaidHorn(l, r, from)
	ents, w, led := s.env.Entities(), s.nextWave(s.difficulty(l), r.groups, r.spawned), false
	harsh := ents.Harshness(l.Level, block.At(from))
	send := func(name key.Key) *entity.Entity {
		e := ents.Recruit(l.Level, ents.Types.ID(name), from, entities.Recruit{Raid: r.id, Wave: r.spawned, Leads: !led, Arm: s.raidArm(r, name, harsh)})
		if e != nil {
			led = true
			s.joinRaid(e, r)
		}
		return e
	}
	for _, x := range []struct {
		name key.Key
		n    int32
	}{{raidVindicator, w.vindicators}, {raidEvoker, w.evokers}, {raidPillager, w.pillagers}, {raidWitch, w.witches}} {
		for range x.n {
			send(x.name)
		}
	}
	for i := range int(w.ravagers) {
		beast := send(raidRavager)
		if i < len(w.riders) {
			ents.Ride(send(w.riders[i]), beast) // nobody rides on nil
		}
	}
	about := r.report()
	s.herald.Arrived(l.Level, about, slices.Clone(about.Raiders))
}

// raidSpells is the share of the weapons that are enchanted, by the level of a raid.
var raidSpells = [raidWorst + 1]float32{2: 0.1, 3: 0.25, 4: 0.5, 5: 0.75}

// The files that say how weapons are enchanted, in early and late waves.
var (
	raidAxes = [2]string{"raid/vindicator", "raid/vindicator_post_wave_5"}
	raidBows = [2]string{"raid/pillager_post_wave_3", "raid/pillager_post_wave_5"}
)

// raidArm returns the weapon that a raider brings instead of its usual one, or none.
func (s *Service) raidArm(r *raid, name key.Key, harsh float32) item.Stack {
	k, lucky, late := &s.known, s.rand.Float32() < raidSpells[r.level], 0
	if r.spawned > 5 {
		late = 1
	}
	switch {
	case min(k.ironAxe, k.crossbow) == registry.None:
	case name == raidVindicator && lucky:
		return s.smith.Enchant(s.rand, raidAxes[late], item.Stack{Item: k.ironAxe, Count: 1}, harsh)
	case name == raidVindicator:
		return item.Stack{Item: k.ironAxe, Count: 1}
	case name == raidPillager && lucky && r.spawned > 3:
		return s.smith.Enchant(s.rand, raidBows[late], item.Stack{Item: k.crossbow, Count: 1}, harsh)
	}
	return item.Stack{}
}

const (
	raidHornReach  = 64 // blocks, however high the wave is
	raidHornAway   = 13 // blocks from a player, at the height of its feet
	raidHornVolume = 64
	raidHornSource = 6 // source of a sound
)

// blowRaidHorn lets everybody hear the same horn from the direction in which a wave comes.
func (s *Service) blowRaidHorn(l *land, r *raid, from geom.Vec3) {
	horn := s.sound(from, "minecraft:event.raid.horn", raidHornSource, raidHornVolume, 1)
	for _, p := range l.players {
		way := from.Minus(p.Body.Pos)
		way.Y = 0
		far := length(way)
		if p.Client == nil || !s.here(l, p.Entity) || !r.bar.viewers[p.ID] && far > raidHornReach {
			continue
		}
		heard := *horn
		if heard.At = p.Body.Pos; far > 0 {
			heard.At = p.Body.Pos.Plus(way.Times(raidHornAway / far))
		}
		p.Client.Send(&heard)
	}
}
