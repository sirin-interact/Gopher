package blocks

import (
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// Brood is what a spawner tries to let out.
type Brood struct {
	Being *nbt.Compound  // saved form of an entity
	Rules *nbt.Compound  // where it may appear, nil for the rules of its kind
	Reach int32          // blocks around the spawner
	Crowd int32          // so many of its kind there are enough
	Trial bool           // it is for a trial spawner
	Born  *entity.Entity // what came out
}

// Birth says what became of an attempt of a spawner.
type Birth uint8

const (
	NoRoom Birth = iota
	Crowded
	Refused // by a plugin
	Born
)

// cage is the data of a spawner.
type cage struct {
	wait           int32
	least, most    int32 // ticks between two broods
	count, crowd   int32
	players, reach int32 // blocks
	next           *nbt.Compound
	choice         []lure
	weights        int32
	somebody       bool // is near enough
	looked         bool
	entity         bool // next names one
}

// lure is one of several beings a spawner may let out.
type lure struct {
	weight int32
	data   *nbt.Compound
}

const (
	cageLooks  = 4 // ticks between two looks for players
	mostBrood  = 256
	mostSpread = 128
)

func newCage(*level, pos, state) entityData {
	return &cage{wait: 20, least: 200, most: 800, count: 4, crowd: 6, players: 16, reach: 4}
}

func readCage(_ *Blocks, saved *nbt.Compound) entityData {
	number := func(name string, fallback, least, most int32) int32 {
		if n, ok := saved.Int32(name); ok {
			return min(max(n, least), most)
		}
		return fallback
	}
	const long = 1 << 15
	c := &cage{
		wait: number("Delay", 20, -1, long), least: number("MinSpawnDelay", 200, 0, long), most: number("MaxSpawnDelay", 800, 0, long),
		count: number("SpawnCount", 4, 0, mostBrood), crowd: number("MaxNearbyEntities", 6, 0, long),
		players: number("RequiredPlayerRange", 16, 0, long), reach: number("SpawnRange", 4, 0, mostSpread),
	}
	if list, ok := saved.List("SpawnPotentials"); ok && list != nil {
		for _, x := range list.Items {
			one, _ := x.(*nbt.Compound)
			data, ok := one.Compound("data")
			weight, _ := one.Int32("weight")
			if ok && weight > 0 && weight < long {
				c.choice = append(c.choice, lure{weight, data})
				c.weights += weight
			}
		}
	}
	if data, ok := saved.Compound("SpawnData"); ok {
		c.take(data)
	}
	return c
}

func (c *cage) take(data *nbt.Compound) {
	c.next = data
	being, _ := data.Compound("entity")
	name, ok := being.String("id")
	c.entity = ok && name != ""
}

func (c *cage) Save(into *nbt.Compound) {
	into.Put("Delay", int16(c.wait)).Put("MinSpawnDelay", int16(c.least)).Put("MaxSpawnDelay", int16(c.most)).Put("SpawnCount", int16(c.count)).
		Put("MaxNearbyEntities", int16(c.crowd)).Put("RequiredPlayerRange", int16(c.players)).Put("SpawnRange", int16(c.reach))
	if c.next != nil {
		into.Put("SpawnData", c.next)
	}
	list := &nbt.List{}
	for _, x := range c.choice {
		list.Append(nbt.NewCompound().Put("weight", x.weight).Put("data", x.data))
	}
	into.Put("SpawnPotentials", list)
}

// ClientData lets the being turn inside of the spawner.
func (c *cage) ClientData() *nbt.Compound {
	all := nbt.NewCompound()
	c.Save(all)
	return visible(all)
}

func runCage(l *level, p pos, s state, e *world.BlockEntity) {
	c, ok := e.Data.(*cage)
	if !ok || !c.entity && len(c.choice) == 0 {
		return
	}
	every := l.settings.CageEvery
	if every < 1 || (l.world.Time+int64(p.X)+int64(p.Z))%int64(every) != 0 {
		return
	}
	if !c.looked || every > 1 || (l.world.Time+int64(p.X)+int64(p.Z))%cageLooks == 0 {
		c.looked, c.somebody = true, l.b.env.Beings.PlayerNear(l.Level, block.Middle(p), float64(c.players))
	}
	if !c.somebody || !l.flag("minecraft:spawner_blocks_work") {
		return
	}
	if c.wait < 0 {
		l.rest(p, s, c)
	}
	if c.wait > 0 {
		c.wait = max(c.wait-every, 0)
		return
	}
	being, _ := c.next.Compound("entity")
	rules, _ := c.next.Compound("custom_spawn_rules")
	brood, born := Brood{Being: being, Rules: rules, Reach: c.reach, Crowd: c.crowd}, false
	for range c.count {
		if !c.entity {
			break
		}
		switch l.b.env.Beings.Release(l.place(p, s), &brood) {
		case Crowded:
			l.rest(p, s, c)
			return
		case Refused:
			born = true
		case Born:
			born = true
			l.happen(p, "PARTICLES_MOBBLOCK_SPAWN", 0, 0)
		}
		if l.entity(p) != e || e.Data != entityData(c) {
			return
		}
	}
	if born || !c.entity {
		l.rest(p, s, c)
	}
}

// rest lets a spawner wait for its next brood.
func (l *level) rest(p pos, s state, c *cage) {
	c.wait = c.least
	if c.most > c.least {
		c.wait += l.b.rand.Int32N(c.most - c.least)
	}
	if c.weights > 0 {
		n := l.b.rand.Int32N(c.weights)
		for _, x := range c.choice {
			if n -= x.weight; n < 0 {
				c.take(x.data)
				break
			}
		}
		l.refresh(p)
	}
	l.announce(p, s, 1, 0)
}

// useCageWith changes what a spawner lets out by a spawn egg.
func useCageWith(l *level, p pos, s state, c *Click) result {
	b := l.b
	kind := b.data.Hatches(c.Stack.Item)
	e := l.entity(p)
	if kind == registry.None || e == nil || l.settings.FixedCages || !c.By.Fits(c.Off, p) || !c.By.Allowed(p, s) {
		return passed
	}
	d, ok := e.Data.(*cage)
	if !ok || !l.spend(c) {
		return passed
	}
	d.choice, d.weights = nil, 0
	d.take(nbt.NewCompound().Put("entity", nbt.NewCompound().Put("id", string(b.data.Entities[kind].Key))))
	l.refresh(p)
	return done
}
