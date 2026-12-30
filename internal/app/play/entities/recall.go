package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// claim is a place that a villager has for itself.
type claim uint8

const (
	homeClaim claim = iota
	bellClaim
	siteClaim // where it works
	hopeClaim // where it wants to begin to work, on its way there
	claimKinds
)

var (
	claimNames = [claimKinds]string{"minecraft:home", "minecraft:meeting_point", "minecraft:job_site", "minecraft:potential_job_site"}
	claimTypes = [claimKinds]key.Key{"minecraft:home", "minecraft:meeting", "#minecraft:acquirable_job_site", "#minecraft:acquirable_job_site"}
)

const (
	lastSlept  = "minecraft:last_slept"
	lastWoken  = "minecraft:last_woken"
	lastWorked = "minecraft:last_worked_at_poi"
	seenGolem  = "minecraft:golem_detected_recently"

	toldOfWork = 4671 // the last version of data in which files say when a villager has worked
)

// recall is what a villager remembers. A Spot without a dimension is none. Only takes and drops change where it has a place.
type recall struct {
	Home, Bell, Site, Hope Spot
	Slept, Woke, Worked    int64 // age of the world, 0 for never
	Golem                  int32 // ticks for which it knows of a golem

	lost   [claimKinds]int32 // ticks for which it has not got there, although it should
	shares [claimKinds]bool  // it only remembers the place, and somebody else has the ticket
	fresh  bool              // it was loaded, and has been in no level since
}

func (x *Villager) spot(c claim) *Spot {
	return [...]*Spot{homeClaim: &x.Mind.Home, bellClaim: &x.Mind.Bell, siteClaim: &x.Mind.Site, hopeClaim: &x.Mind.Hope}[c]
}

func (x *recall) spots() [claimKinds]Spot { return [...]Spot{x.Home, x.Bell, x.Site, x.Hope} }

// ClaimsOf returns the bed, the bell and the place of work that a villager has, each without a dimension when it has none.
func ClaimsOf(e *entity.Entity) (list [3]Spot) {
	if x := villagerOf(e); x != nil {
		return [...]Spot{x.Mind.Home, x.Mind.Bell, x.Mind.Site}
	}
	return list
}

func (x *recall) load(c *nbt.Compound) {
	for i, to := range [...]*Spot{&x.Home, &x.Bell, &x.Site, &x.Hope} {
		*to, _ = readSpot(first(farmMemory(c, claimNames[i]).Compound("value")))
	}
	for name, to := range map[string]*int64{lastSlept: &x.Slept, lastWoken: &x.Woke, lastWorked: &x.Worked} {
		*to, _ = farmMemory(c, name).Int64("value")
	}
	x.Golem = number(farmMemory(c, seenGolem), "ttl", 0)
	x.fresh = true
}

func (x *recall) save(s *Entities, c *nbt.Compound) {
	for i, at := range x.spots() {
		var v *nbt.Compound
		if at.Dim != "" {
			v = nbt.NewCompound().Put("value", at.save())
		}
		farmRemembers(c, claimNames[i], v)
	}
	remembersTime(c, lastSlept, x.Slept)
	remembersTime(c, lastWoken, x.Woke)
	if s.data.Version.Data <= toldOfWork {
		remembersTime(c, lastWorked, x.Worked)
	}
	var v *nbt.Compound
	if x.Golem > 0 {
		v = nbt.NewCompound().PutBool("value", true).Put("ttl", int64(x.Golem))
	}
	farmRemembers(c, seenGolem, v)
}

func remembersTime(c *nbt.Compound, name string, at int64) {
	var v *nbt.Compound
	if at != 0 {
		v = nbt.NewCompound().Put("value", at)
	}
	farmRemembers(c, name, v)
}

func (s *Entities) learnClaims() {
	for c, name := range claimTypes {
		s.claimed[c] = s.book.Set(name)
	}
}

// claimable reports whether a block can be claimed as something.
func (s *Entities) claimable(c claim, state registry.State) bool {
	return s.claimed[c].Has(s.book.Kind(state))
}

// jobAt returns the profession that a kind of places leads to, None for none. Both have the same name.
func (s *Entities) jobAt(kind registry.ID) registry.ID {
	if !s.claimed[siteClaim].Has(kind) {
		return registry.None
	}
	return s.data.ID(professions, s.data.Reg[interests].Key(kind))
}

// takes gives a villager a place in its level instead of the one it has. It is false when somebody else was faster, or the block is gone.
func (s *Entities) takes(e *entity.Entity, x *Villager, c claim, at geom.BlockPos) bool {
	r := s.roomOf(e)
	to := Spot{r.Dim.Key, at}
	switch {
	case *x.spot(c) == to:
		return true
	case c == siteClaim && x.Mind.Hope == to && !x.Mind.shares[hopeClaim]: // which it has a ticket for
		x.Mind.Hope, x.Mind.lost[hopeClaim] = Spot{}, 0
	case !r.places.Take(at, s.claimed[c]):
		return false
	}
	s.drops(x, c)
	*x.spot(c) = to
	return true
}

// drops lets a villager forget a place, which is free for others then.
func (s *Entities) drops(x *Villager, c claim) {
	at := x.spot(c)
	if !x.Mind.shares[c] {
		s.frees(*at, c)
	}
	*at, x.Mind.lost[c], x.Mind.shares[c] = Spot{}, 0, false
}

func (s *Entities) frees(at Spot, c claim) {
	if r := s.byName[at.Dim]; r != nil {
		r.places.Release(at.Pos, s.claimed[c])
	}
}

// dropsAll is drops for everything. It is a part of leaving for good.
func (s *Entities) dropsAll(e *entity.Entity, x *Villager, dies bool) {
	if !dies { // or it may come back to life
		delete(s.met, e.UUID)
	}
	for c := range claimKinds {
		s.drops(x, c)
	}
}

// visit is when a villager has come into a level the last time.
type visit struct {
	newest uint32 // number of the newest level then
	in     uint32 // number of the level
}

// confirms says of a villager that was loaded that it still remembers its places, once for each level since that is there.
func (s *Entities) confirms(e *entity.Entity, x *Villager) {
	fresh, last := x.Mind.fresh, s.met[e.UUID].newest
	x.Mind.fresh, s.met[e.UUID] = false, visit{newest: s.opened, in: s.roomOf(e).number}
	if !fresh {
		return
	}
	for dim, r := range s.byName {
		if r.number <= last {
			continue
		}
		for c := range claimKinds {
			if at := x.spot(c); at.Dim == dim {
				x.Mind.shares[c] = !r.places.Confirm(at.Pos, s.claimed[c])
			}
		}
	}
}

// moveIn gives a being that is new to the world the places that somebody has made it remember.
func (s *Entities) moveIn(e *entity.Entity) {
	if x := villagerOf(e); x != nil && x.Mind.fresh {
		s.swaps([claimKinds]Spot{}, x)
	}
}

// swaps keeps the tickets right when somebody has changed what a villager remembers. Its new places may have an owner already.
func (s *Entities) swaps(was [claimKinds]Spot, x *Villager) {
	now := x.Mind.spots()
	for c := range claimKinds {
		if was[c] != now[c] {
			if !x.Mind.shares[c] {
				s.frees(was[c], c)
			}
			x.Mind.shares[c] = false
		}
	}
	for c, at := range now {
		if r := s.byName[at.Dim]; r != nil && was[c] != at {
			x.Mind.shares[c] = !r.places.Take(at.Pos, s.claimed[c])
		}
	}
	x.Mind.fresh = false
}
