package entities

import (
	"math"
	"time"

	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Hold is what a chest or hopper on a vehicle stores. The inventory package implements it.
type Hold interface {
	Len() int
	// Rev grows with every change.
	Rev() uint64
	Get(i int) item.Stack
	Set(i int, st item.Stack)
	// Put adds a stack to a slot and returns what did not fit. Take removes up to n items.
	Put(i int, st item.Stack) item.Stack
	Take(i int, n int32) item.Stack
	// Retire empties it for good and returns what was in it. Whoever still holds it can neither take nor put.
	Retire() []item.Stack
	// Abandon is Retire without anybody getting what was in it, except that plugins go on seeing it.
	Abandon()
	Watch(f func(slot int))
	Read(*nbt.List)
	Write() *nbt.List
}

// Stores makes what vehicles carry, and shows it to players.
type Stores interface {
	Hold(slots int) Hold
	// Fill puts the content of a loot table into a hold that nobody has opened yet.
	// Fill lays out the loot of a table. by opens the vehicle, or is nil when nobody does.
	Fill(l *tick.Level, vehicle *entity.Entity, table key.Key, seed int64, by *entity.Entity, into Hold)
	Show(p *Player, vehicle *entity.Entity, v Hold) bool
}

// cargo is what a vehicle with a chest or hopper carries.
type cargo struct {
	hold   Hold
	table  key.Key // loot that waits for the first look
	seed   int64
	refill *loot.Refill // nil when there will be no other loot

	rev  uint64 // of the hold when full was counted
	full int
}

const (
	chestSlots  = 27
	hopperSlots = 5

	savedItems = "Items"
	savedLoot  = "LootTable"
	savedSeed  = "LootTableSeed"

	fullest = 15 // what a comparator sees at most
)

// slotsOn returns how many slots a kind of vehicle carries.
func slotsOn(info *registry.EntityType) int {
	switch {
	case info.Class == "MinecartHopper":
		return hopperSlots
	case info.Is("AbstractMinecartContainer"), info.Is("AbstractChestBoat"):
		return chestSlots
	}
	return 0
}

// stow reads what a vehicle carries.
func (s *Entities) stow(e *entity.Entity, c *nbt.Compound) *cargo {
	n := slotsOn(s.Types.Info(e.Type))
	if n == 0 || s.env.Stores == nil {
		return nil
	}
	x := &cargo{hold: s.env.Stores.Hold(n)}
	x.hold.Read(first(c.List(savedItems)))
	if table, ok := c.String(savedLoot); ok {
		x.table = key.Key(table)
		x.seed, _ = c.Int64(savedSeed)
		if x.refill = loot.ReadRefill(c, x.table, x.seed); x.refill != nil {
			x.table = ""
		}
	}
	x.count(s)
	if e.Extra != nil {
		e.Extra.Delete(savedItems)
		e.Extra.Delete(savedLoot)
		e.Extra.Delete(savedSeed)
		e.Extra.Delete(loot.SavedRefill)
	}
	return x
}

func (x *cargo) save(c *nbt.Compound) {
	if x == nil {
		return
	}
	if x.table == "" {
		if c.Put(savedItems, x.hold.Write()); x.refill != nil {
			x.refill.Save(c)
		}
		return
	}
	if c.Put(savedLoot, string(x.table)); x.seed != 0 {
		c.Put(savedSeed, x.seed)
	}
}

// count works out how full the hold is, from 0 to 15, as a comparator sees it.
func (x *cargo) count(s *Entities) int {
	if rev := x.hold.Rev(); rev != x.rev || x.full == 0 {
		var filled float64
		for i := range x.hold.Len() {
			if st := x.hold.Get(i); st.Count > 0 {
				filled += float64(st.Count) / float64(max(s.env.Items.StackSize(st), 1))
			}
		}
		if x.rev, x.full = rev, 0; filled > 0 {
			x.full = int(math.Floor(1 + filled/float64(x.hold.Len())*(fullest-1)))
		}
	}
	return x.full
}

// takeOver keeps the hold of a vehicle whose state is replaced, because windows show it and others work in it.
func (x *cargo) takeOver(s *Entities, was *cargo) {
	for i := range min(was.hold.Len(), x.hold.Len()) {
		if a, b := was.hold.Get(i), x.hold.Get(i); !item.Equal(a, b) {
			was.hold.Set(i, b)
		}
	}
	x.hold = was.hold
}

func cargoOf(e *entity.Entity) *cargo {
	if e != nil {
		if v, ok := e.Logic.(vessel); ok {
			return v.hull().cargo
		}
	}
	return nil
}

// Carries reports whether an entity is a vehicle that can carry something.
func Carries(e *entity.Entity) bool { return cargoOf(e) != nil }

// Cargo returns what a vehicle carries, after its loot was laid out, or nil.
func (s *Entities) Cargo(e *entity.Entity) Hold { return s.cargoFor(e, nil) }

// cargoFor is Cargo for a player who looks into the vehicle, which may bring new loot.
func (s *Entities) cargoFor(e *entity.Entity, by *Player) Hold {
	x := cargoOf(e)
	if x == nil {
		return nil
	}
	r, table, seed := s.roomOf(e), x.table, x.seed
	if r == nil || table == "" && (x.refill == nil || by == nil) {
		return x.hold
	}
	var who entity.UUID
	var opener *entity.Entity
	if by != nil {
		who, opener = by.UUID, by.Entity
	}
	now := time.Now().UnixMilli()
	if table == "" {
		how := &r.set.Refills
		if !x.refill.Due(how, now) || !s.env.Listener.Refilling(e, by, x.refill.Allows(how, who, now)) {
			return x.hold
		}
		if x = cargoOf(e); x == nil || x.refill == nil { // a plugin has changed it meanwhile
			return s.Cargo(e)
		}
		table, seed = x.refill.Table, x.refill.Seed
	}
	x.table, x.refill = "", x.refill.Filled(&r.set.Refills, table, seed, who, now, s.rand)
	s.env.Stores.Fill(r.Level, e, table, seed, opener, x.hold)
	s.env.Feats.Tell(opener, feat.Feat{Kind: "minecraft:player_generates_container_loot", Name: table})
	return x.hold
}

// Fullness returns how full what a vehicle carries is, from 0 to 15. ok is false for one that carries nothing.
func (s *Entities) Fullness(e *entity.Entity) (n int, ok bool) {
	if s.Cargo(e) == nil {
		return 0, false
	}
	return cargoOf(e).count(s), true
}

// CargoIn returns one of the vehicles inside of a box that carry something, or nil.
func (s *Entities) CargoIn(l *tick.Level, in geom.AABB) (found *entity.Entity) {
	r := s.rooms[l.Index]
	if !r.has(s.carriers) {
		return nil
	}
	n := 0
	r.ents.InBox(in, func(e *entity.Entity) bool {
		if alive(e) && cargoOf(e) != nil {
			if n++; s.rand.IntN(n) == 0 {
				found = e
			}
		}
		return true
	})
	return found
}

// showCargo shows a player what a vehicle carries.
func (s *Entities) showCargo(p *Player, e *entity.Entity) bool {
	v := s.cargoFor(e, p)
	return v != nil && s.env.Stores.Show(p, e, v)
}

// peep lets a spectator look into a vehicle, unless its loot is not there yet.
func (s *Entities) peep(p *Player, e *entity.Entity, t Touch) {
	if cargoOf(e) == nil || !s.env.Listener.Touching(p, e, t) || !alive(e) {
		return
	}
	if x := cargoOf(e); x.table == "" {
		s.env.Stores.Show(p, e, x.hold)
		return
	}
	p.Tell(text.Text{Value: nbt.NewCompound().Put("translate", "container.spectatorCantOpen").Put("color", "red")}, true)
}

// OpenOwn shows a player what the vehicle carries that it rides.
func (s *Entities) OpenOwn(p *Player) bool {
	r := s.roomOf(p.Entity)
	if !alive(p.Entity) || p.Dead() || p.Vehicle == 0 || r == nil {
		return false
	}
	return s.showCargo(p, r.ents.ByID(p.Vehicle))
}

const cargoReach = 4 // blocks beyond the usual reach at which a window stays open

// Handles reports whether a player can go on looking into what a vehicle carries.
func (s *Entities) Handles(p *Player, e *entity.Entity) bool {
	return alive(e) && alive(p.Entity) && s.roomOf(e) == s.roomOf(p.Entity) && s.gapTo(p, e) <= p.Value(s.known.entityReach)+cargoReach
}

// empty empties a vehicle that goes. Whoever looks into it can take nothing any more. What it carried drops when it was destroyed, since 26.4
// only where entities drop something.
func (s *Entities) empty(e *entity.Entity, l *tick.Level, why entity.Removal) {
	x := cargoOf(e)
	if x == nil || why == entity.ChangedWorld {
		return
	}
	broken := why == entity.Killed || why == entity.Discarded
	if broken {
		s.Cargo(e)
	}
	x.hold.Watch(nil)
	list := x.hold.Retire()
	if !broken || s.data.Version.Protocol >= protocol26_4 && !s.rule(l, "minecraft:entity_drops") {
		return
	}
	for _, st := range list {
		for st.Count > 0 { // more than fits into one stack
			part := st.WithCount(min(st.Count, max(s.env.Items.StackSize(st), 1)))
			st.Count -= part.Count
			s.DropItem(l, e.Body.Pos, s.hopping(), part, pickedAfter)
		}
	}
}

// Vanish takes an entity that is no player out of the world, and what it carries falls to the ground, but not its lead.
func (s *Entities) Vanish(e *entity.Entity) {
	if r := s.roomOf(e); r != nil && LivingOf(e) != nil {
		if t := r.leadOf(e); t != nil {
			t.taken = true
		}
	}
	s.exitAs(e, entity.Discarded, Erased)
}
