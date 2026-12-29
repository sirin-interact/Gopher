package loot

import (
	"encoding/binary"
	"math/rand/v2"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// Refills says whether containers get new loot after a while. Times are in milliseconds.
type Refills struct {
	On            bool
	Most          int32 // refills of one container, below 0 for no limit
	Least, Latest int64 // between two of them
	SameLoot      bool  // the seed stays
	Again         bool  // also for a player who has had loot of the container
	AgainAfter    int64 // or after this time, 0 for never
}

// Refill is a container that was filled with loot before.
type Refill struct {
	Table key.Key
	Seed  int64

	last, next int64
	count      int32
	looted     []looter
}

type looter struct {
	who [16]byte
	at  int64
}

// SavedRefill is where Paper saves it.
const SavedRefill = "Paper.LootableData"

const mostLooters = 1 << 12

// ReadRefill returns nil for a container that has no table, or was never filled.
func ReadRefill(c *nbt.Compound, table key.Key, seed int64) *Refill {
	data, _ := c.Compound(SavedRefill)
	last, _ := data.Int64("lastFill")
	if table == "" || last == 0 {
		return nil
	}
	r := &Refill{Table: table, Seed: seed, last: last}
	r.next, _ = data.Int64("nextRefill")
	r.count, _ = data.Int32("numRefills")
	list, _ := data.List("lootedPlayers")
	for i := range min(list.Len(), mostLooters) {
		one, _ := list.Items[i].(*nbt.Compound)
		v, _ := one.Get("UUID")
		who, ok := v.([]int32)
		if at, _ := one.Int64("Time"); ok && len(who) == 4 {
			var id [16]byte
			for i, part := range who {
				binary.BigEndian.PutUint32(id[4*i:], uint32(part))
			}
			r.looted = append(r.looted, looter{id, at})
		}
	}
	return r
}

func (r *Refill) Save(into *nbt.Compound) {
	if into.Put("LootTable", string(r.Table)); r.Seed != 0 {
		into.Put("LootTableSeed", r.Seed)
	}
	data := nbt.NewCompound().Put("lastFill", r.last).Put("nextRefill", r.next).Put("numRefills", r.count)
	if len(r.looted) > 0 {
		list := nbt.NewList(nbt.CompoundKind)
		for _, x := range r.looted {
			who := make([]int32, 4)
			for i := range who {
				who[i] = int32(binary.BigEndian.Uint32(x.who[4*i:]))
			}
			list.Append(nbt.NewCompound().Put("UUID", who).Put("Time", x.at))
		}
		data.Put("lootedPlayers", list)
	}
	into.Put(SavedRefill, data)
}

// Due reports whether it is time for new loot. Nil has none to give.
func (r *Refill) Due(how *Refills, now int64) bool {
	return r != nil && how.On && r.next > 0 && r.next <= now && (how.Most < 0 || r.count < how.Most)
}

// Allows reports whether a player may bring a container new loot by opening it.
func (r *Refill) Allows(how *Refills, who [16]byte, now int64) bool {
	if how.Again {
		return true
	}
	i := slices.IndexFunc(r.looted, func(x looter) bool { return x.who == who })
	return i < 0 || how.AgainAfter > 0 && r.looted[i].at+how.AgainAfter <= now
}

// Filled notes that a container has just got its loot, for a player or for the zero one. It returns nil when it never gets any again.
func (r *Refill) Filled(how *Refills, table key.Key, seed int64, who [16]byte, now int64, dice *rand.Rand) *Refill {
	if !how.On {
		return nil
	}
	if r == nil {
		r = &Refill{Table: table, Seed: seed}
	} else {
		r.count++
	}
	r.last, r.next = now, now+how.Least+dice.Int64N(max(how.Latest-how.Least, 0)+1)
	if !how.SameLoot {
		r.Seed = 0
	}
	if who != ([16]byte{}) {
		r.looted = slices.DeleteFunc(r.looted, func(x looter) bool { return x.who == who })
		if len(r.looted) == mostLooters {
			r.looted = slices.Delete(r.looted, 0, 1)
		}
		r.looted = append(r.looted, looter{who, now})
	}
	return r
}
