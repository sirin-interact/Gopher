// Package cage holds what the spawners in blocks and minecarts keep, and works out when they let something out.
package cage

import (
	"math/rand/v2"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// Birth says what became of an attempt to let something out.
type Birth uint8

const (
	NoRoom Birth = iota
	Crowded
	Refused // by a plugin
	Born
	Gone // the spawner itself is not there any more
)

// Inmate is what may come out next: a saved entity, the rules for its place when it has own ones, and what it wears besides.
type Inmate struct{ Being, Rules, Gear *nbt.Compound }

// inmateOf reads the data that spawners keep for one being.
func inmateOf(data *nbt.Compound) (x Inmate) {
	x.Being, _ = data.Compound("entity")
	x.Rules, _ = data.Compound("custom_spawn_rules")
	x.Gear, _ = data.Compound("equipment")
	return x
}

// Cage is the data of a spawner.
type Cage struct {
	Players, Reach int32 // blocks. Players below 0 is anybody in the level, 0 nobody
	Crowd          int32 // so many of a kind around it are enough

	wait        int32
	least, most int32 // ticks between two broods
	count       int32
	next        *nbt.Compound // nil until it has chosen
	choice      []Lure
	weights     int32
	named       bool // next says what comes out
}

// Lure is one of several things that a spawner may let out.
type Lure struct {
	Weight int32
	Data   *nbt.Compound
}

// Draw picks one of several things by their weights, which add up to sum. Without any it returns nil and leaves the dice alone.
func Draw(dice *rand.Rand, all []Lure, sum int32) *nbt.Compound {
	if sum <= 0 {
		return nil
	}
	n := dice.Int32N(sum)
	for _, x := range all {
		if n -= x.Weight; n < 0 {
			return x.Data
		}
	}
	return nil
}

const (
	mostBrood  = 256
	mostSpread = 128
	long       = 1 << 15
)

// New returns a cage that lets nothing out.
func New() *Cage {
	return &Cage{wait: 20, least: 200, most: 800, count: 4, Crowd: 6, Players: 16, Reach: 4}
}

// Read reads the saved form.
func Read(saved *nbt.Compound) *Cage {
	number := func(name string, fallback, least, most int32) int32 {
		if n, ok := saved.Int32(name); ok {
			return min(max(n, least), most)
		}
		return fallback
	}
	c := New()
	c.wait, c.least, c.most = number("Delay", c.wait, -1, long), number("MinSpawnDelay", c.least, 0, long), number("MaxSpawnDelay", c.most, 0, long)
	c.count, c.Crowd = number("SpawnCount", c.count, 0, mostBrood), number("MaxNearbyEntities", c.Crowd, 0, long)
	c.Players, c.Reach = number("RequiredPlayerRange", c.Players, -long, long), number("SpawnRange", c.Reach, 0, mostSpread)
	data, ok := saved.Compound("SpawnData")
	if ok {
		c.take(data)
	}
	list, listed := saved.List("SpawnPotentials")
	if listed && list != nil {
		for _, x := range list.Items {
			one, _ := x.(*nbt.Compound)
			data, ok := one.Compound("data")
			weight, _ := one.Int32("weight")
			if ok && weight > 0 && weight < long {
				c.choice = append(c.choice, Lure{weight, data})
				c.weights += weight
			}
		}
	} else if ok {
		c.choice, c.weights = []Lure{{1, data}}, 1
	}
	return c
}

func (c *Cage) take(data *nbt.Compound) {
	c.next = data
	being, _ := data.Compound("entity")
	name, ok := being.String("id")
	c.named = ok && name != ""
}

// Put makes one kind the only one that comes out.
func (c *Cage) Put(kind string) {
	c.choice, c.weights = nil, 0
	c.take(nbt.NewCompound().Put("entity", nbt.NewCompound().Put("id", kind)))
}

// Save writes the saved form.
func (c *Cage) Save(into *nbt.Compound) {
	into.Put("Delay", int16(c.wait)).Put("MinSpawnDelay", int16(c.least)).Put("MaxSpawnDelay", int16(c.most)).Put("SpawnCount", int16(c.count)).
		Put("MaxNearbyEntities", int16(c.Crowd)).Put("RequiredPlayerRange", int16(c.Players)).Put("SpawnRange", int16(c.Reach))
	if c.next != nil {
		into.Put("SpawnData", c.next)
	}
	list := &nbt.List{}
	for _, x := range c.choice {
		list.Append(nbt.NewCompound().Put("weight", x.Weight).Put("data", x.Data))
	}
	into.Put("SpawnPotentials", list)
}

// Empty reports whether nothing will ever come out.
func (c *Cage) Empty() bool { return !c.named && len(c.choice) == 0 }

// Run lets some ticks pass while a player is near. release tries to let one being out. rests hears that the cage has begun to wait again.
func (c *Cage) Run(ticks int32, dice *rand.Rand, release func(Inmate) Birth, rests func()) {
	if c.wait < 0 {
		c.rest(dice)
		rests()
	}
	if c.wait > 0 {
		c.wait = max(c.wait-ticks, 0)
		return
	}
	if c.next == nil {
		c.choose(dice)
	}
	next, done := inmateOf(c.next), !c.named
	for range c.count {
		if !c.named {
			break
		}
		switch release(next) {
		case Crowded:
			c.rest(dice)
			rests()
			return
		case Refused, Born:
			done = true
		case Gone:
			return
		}
	}
	if done {
		c.rest(dice)
		rests()
	}
}

// rest lets a cage wait for its next brood.
func (c *Cage) rest(dice *rand.Rand) {
	c.wait = c.least
	if c.most > c.least {
		c.wait += dice.Int32N(c.most - c.least)
	}
	c.choose(dice)
}

func (c *Cage) choose(dice *rand.Rand) {
	if x := Draw(dice, c.choice, c.weights); x != nil {
		c.take(x)
	}
}
