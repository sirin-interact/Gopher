package game

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/scoreboard"
)

// savedTally is where the player store expects the statistics.
const savedTally = "stats"

const (
	custom   = key.Key("minecraft:custom")
	mined    = key.Key("minecraft:mined")
	killed   = key.Key("minecraft:killed")
	killedBy = key.Key("minecraft:killed_by")

	deaths      = key.Key("minecraft:deaths")
	mobKills    = key.Key("minecraft:mob_kills")
	playerKills = key.Key("minecraft:player_kills")
	leaves      = key.Key("minecraft:leave_game")
	sinceDeath  = key.Key("minecraft:time_since_death")
	sinceRest   = key.Key("minecraft:time_since_rest")
	playTime    = key.Key("minecraft:play_time")
	sleeps      = key.Key("minecraft:sleep_in_bed")
	sneaks      = key.Key("minecraft:sneak_time")
)

// durations grow with every tick that a player is here, the last one only while it sneaks.
var durations = [...]key.Key{playTime, "minecraft:total_world_time", sinceRest, sinceDeath, sneaks}

type statistic struct{ kind, name key.Key }

// way is how a player gets around.
type way uint8

const (
	walks way = iota
	sprints
	crouches
	swims
	dives
	wades
	climbs
	glides
	flies
	jumps
	ways
)

var wayNames = [ways]key.Key{"minecraft:walk_one_cm", "minecraft:sprint_one_cm", "minecraft:crouch_one_cm", "minecraft:swim_one_cm", "minecraft:walk_under_water_one_cm",
	"minecraft:walk_on_water_one_cm", "minecraft:climb_one_cm", "minecraft:aviate_one_cm", "minecraft:fly_one_cm", "minecraft:jump"}

// tally is what a player has done so far. Kinds that the game does not count keep their saved numbers.
type tally struct {
	counts map[statistic]int32
	until  uint64 // tick up to which the durations are counted
	sneaks bool
	gone   [ways]uint64      // not in counts yet, because it grows with nearly every move
	forced map[key.Key]int32 // custom ones that always have the same number
}

func loadTally(saved *nbt.Compound, now uint64) *tally {
	t := &tally{counts: map[statistic]int32{}, until: now}
	for kind, v := range saved.All() {
		counts, _ := v.(*nbt.Compound)
		for name := range counts.All() {
			t.counts[statistic{key.Key(kind), key.Key(name)}], _ = counts.Int32(name)
		}
	}
	return t
}

// force gives the custom statistics their numbers that the owner wants to stay as they are.
func (t *tally) force(numbers map[key.Key]int32) {
	for name, n := range numbers {
		t.counts[statistic{custom, name}] = n
	}
	t.forced = numbers
}

func (t *tally) set(s statistic, n int32) {
	if _, forced := t.forced[s.name]; !forced || s.kind != custom {
		t.counts[s] = n
	}
}

func (t *tally) add(kind, name key.Key, n uint64) {
	s := statistic{kind, name}
	t.set(s, grown(t.counts[s], n))
}

func grown(was int32, n uint64) int32 {
	return int32(min(max(int64(was), 0)+int64(min(n, math.MaxInt32)), math.MaxInt32))
}

// settle brings the durations and ways up to date.
func (t *tally) settle(now uint64) {
	for i, n := range t.gone {
		if n > 0 {
			t.add(custom, wayNames[i], n)
		}
	}
	t.gone = [ways]uint64{}
	if now <= t.until {
		return
	}
	for _, name := range durations {
		if name != sneaks || t.sneaks {
			t.add(custom, name, now-t.until)
		}
	}
	t.until = now
}

// sneak is told when somebody may have begun or stopped to sneak.
func (t *tally) sneak(on bool, now uint64) {
	if on != t.sneaks {
		t.settle(now)
		t.sneaks = on
	}
}

func (t *tally) get(kind, name key.Key, now uint64) int32 {
	t.settle(now)
	return t.counts[statistic{kind, name}]
}

func (t *tally) died(now uint64) {
	t.settle(now)
	t.set(statistic{custom, sinceDeath}, 0)
	t.set(statistic{custom, sinceRest}, 0)
}

func (t *tally) slept(now uint64) {
	t.settle(now)
	t.set(statistic{custom, sinceRest}, 0)
}

func (t *tally) save(now uint64) *nbt.Compound {
	t.settle(now)
	saved := nbt.NewCompound()
	for s, n := range t.counts {
		if n == 0 {
			continue
		}
		counts, ok := saved.Compound(string(s.kind))
		if !ok {
			counts = nbt.NewCompound()
			saved.Put(string(s.kind), counts)
		}
		counts.Put(string(s.name), n)
	}
	return saved
}

// Statistic is a number that plugins ask for.
func (g *Game) statistic(p *entities.Player, kind, name key.Key) int32 {
	return g.byBody[p.ID].tally.get(kind, name, g.now)
}

// showStatistics answers a client once in a tick, because the answer is much larger than the question.
func (g *Game) showStatistics(p *person) {
	if p.counted == g.thisTick() {
		return
	}
	p.counted = g.thisTick()
	p.session.Viewer().Send(g.statisticsOf(p))
}

// statisticsOf is what the statistics screen of a client shows.
func (g *Game) statisticsOf(p *person) *out.Statistics {
	p.tally.settle(g.now)
	m := &out.Statistics{Values: make([]out.Statistic, 0, len(p.tally.counts))}
	for s, n := range p.tally.counts {
		if kind, entry, ok := scoreboard.StatisticOf(g.data, s.kind, s.name); ok {
			m.Values = append(m.Values, out.Statistic{Kind: kind, Entry: entry, Value: n})
		}
	}
	return m
}

// setStatistic also changes the scores of objectives about it.
func (g *Game) setStatistic(p *entities.Player, kind, name key.Key, value int32) bool {
	if _, _, ok := scoreboard.StatisticOf(g.data, kind, name); !ok {
		return false
	}
	t := g.byBody[p.ID].tally
	t.settle(g.now)
	t.set(statistic{kind, name}, value)
	g.boards.Set(scoreboard.Criterion{Kind: kind, Name: name}, p.Name, value)
	return true
}

// mining counts blocks that players break.
type mining struct {
	blocks.Listener
	game *Game
}

func (m mining) Breaking(p blocks.Player, b *blocks.Break) bool {
	suits := m.game.blocks.Harvests(p.Held(false), b.State) // before a plugin gives the player something else
	if !m.Listener.Breaking(p, b) {
		return false
	}
	if who := m.game.personOf(p.Body()); who != nil && !who.Creative() {
		id := m.game.data.States[b.State].Block
		if suits {
			who.count(mined, m.game.data.Blocks[id].Key, 1)
		}
		if m.game.data.Tagged("minecraft:block", "minecraft:guarded_by_piglins", id) {
			m.game.entities.AngerPiglins(who.body, b.Pos, false)
		}
	}
	return true
}

// Damaging also tells clients what is behind the block, which they see as soon as it is gone.
func (m mining) Damaging(p blocks.Player, at blocks.Place, side geom.Face, instant *bool) bool {
	m.game.publisher.Uncover(at.Level, at.Pos)
	return m.Listener.Damaging(p, at, side, instant)
}
