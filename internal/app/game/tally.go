package game

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// savedTally is where the player store expects the statistics.
const savedTally = "stats"

const (
	custom = key.Key("minecraft:custom")
	mined  = key.Key("minecraft:mined")

	deaths     = key.Key("minecraft:deaths")
	leaves     = key.Key("minecraft:leave_game")
	sinceDeath = key.Key("minecraft:time_since_death")
	sinceRest  = key.Key("minecraft:time_since_rest")
	sleeps     = key.Key("minecraft:sleep_in_bed")
)

// durations grow with every tick that a player is here.
var durations = [...]key.Key{"minecraft:play_time", "minecraft:total_world_time", sinceRest, sinceDeath}

type statistic struct{ kind, name key.Key }

// tally is what a player has done so far. Kinds that the game does not count keep their saved numbers.
type tally struct {
	counts map[statistic]int32
	until  uint64 // tick up to which the durations are counted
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

func (t *tally) add(kind, name key.Key, n uint64) {
	s := statistic{kind, name}
	t.counts[s] = int32(min(max(int64(t.counts[s]), 0)+int64(min(n, math.MaxInt32)), math.MaxInt32))
}

// settle brings the durations up to date.
func (t *tally) settle(now uint64) {
	if now <= t.until {
		return
	}
	for _, name := range durations {
		t.add(custom, name, now-t.until)
	}
	t.until = now
}

func (t *tally) get(kind, name key.Key, now uint64) int32 {
	t.settle(now)
	return t.counts[statistic{kind, name}]
}

func (t *tally) died(now uint64) {
	t.settle(now)
	t.add(custom, deaths, 1)
	t.counts[statistic{custom, sinceDeath}] = 0
}

func (t *tally) slept(now uint64) {
	t.settle(now)
	t.add(custom, sleeps, 1)
	t.counts[statistic{custom, sinceRest}] = 0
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

// mourning counts deaths that nobody has prevented.
type mourning struct {
	entities.Listener
	game *Game
}

func (m mourning) Dying(e *entity.Entity, d *entities.Death) bool {
	if !m.Listener.Dying(e, d) {
		return false
	}
	if p := m.game.personOf(e); p != nil {
		p.tally.died(m.game.now)
	}
	return true
}

// mining counts blocks that players break.
type mining struct {
	blocks.Listener
	game *Game
}

func (m mining) Breaking(p blocks.Player, b *blocks.Break) bool {
	if !m.Listener.Breaking(p, b) {
		return false
	}
	if who := m.game.personOf(p.Body()); who != nil && !who.Creative() {
		who.tally.add(mined, m.game.data.Blocks[m.game.data.States[b.State].Block].Key, 1)
	}
	return true
}

// Damaging also tells clients what is behind the block, which they see as soon as it is gone.
func (m mining) Damaging(p blocks.Player, at blocks.Place, side geom.Face, instant *bool) bool {
	m.game.publisher.Uncover(at.Level, at.Pos)
	return m.Listener.Damaging(p, at, side, instant)
}
