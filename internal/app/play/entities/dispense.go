package entities

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Dispenser is one use of a dispenser on what is in front of it.
type Dispenser struct {
	Level *tick.Level
	At    geom.BlockPos
	Way   geom.Face
	Item  item.Stack // one of it is used
	How   *registry.Dispense
}

// Dispense lets a dispenser do something of a kind to entities, or make one. It returns what is left of the items, which counts
// only when something happens.
func (s *Entities) Dispense(kind string, d Dispenser) (left item.Stack, ok bool) {
	front := beside(d.At, d.Way)
	used := shrunk(d.Item)
	switch kind {
	case "shoot_projectile":
		return used, s.dispenseShot(d)
	case "spawn_mob":
		// Older versions lose the egg of a monster in a peaceful world.
		return used, s.Hatch(d.Level, nil, d.Item, middle(front), Dispensed) != nil || !s.has("minecraft:sulfur_cube") && s.banned(d.Level, s.inside(d.Item))
	case "place_boat":
		return used, s.dispenseBoat(d, front)
	case "place_armor_stand":
		return used, s.dispenseStand(d, front)
	case "place_minecart":
		return used, s.dispenseCart(d, front)
	case "equip":
		return used, s.dispenseArmor(d, front)
	case "equip_chest":
		return used, s.dispenseChest(d, front)
	case "equip_sulfur_cube":
		return used, s.dispenseSulfur(d, front)
	case "ignite":
		left, _ = s.wornDown(d.Item, 1)
		return left, s.dispenseFire(d, front)
	case "shear":
		for _, e := range s.beingsIn(d.Level, front) {
			if s.Shear(e, &Shears{At: d.At, Tool: d.Item}) {
				left, _ = s.wornDown(d.Item, 1)
				return left, true
			}
		}
	case "brush_armadillo":
		for _, e := range s.beingsIn(d.Level, front) {
			if m, ok := e.Logic.(*Mob); ok && s.Types.Info(e.Type).Is("Armadillo") && s.armadilloGives(e, m, d.Item) {
				left, _ = s.wornDown(d.Item, armadilloBrush)
				return left, true
			}
		}
	}
	return d.Item, false
}

// facing returns the direction of a side of a block.
func facing(side geom.Face) geom.Vec3 {
	p := beside(geom.BlockPos{}, side)
	return geom.Vec3{X: float64(p.X), Y: float64(p.Y), Z: float64(p.Z)}
}

// dispensed are the items that fly out of a dispenser although nobody can throw them.
var dispensed = map[key.Key]key.Key{"minecraft:fire_charge": "minecraft:small_fireball", rocketItem: rocketItem}

func (s *Entities) dispenseShot(d Dispenser) bool {
	x := Shot{Item: d.Item.WithCount(1), Way: facing(d.Way), Force: d.How.Power, Spread: d.How.Uncertainty, Pickup: Anybody}
	if s.data.Tagged(itemTypes, "minecraft:arrows", d.Item.Item) {
		x.Kind = s.arrowKind(d.Item)
	} else if how, ok := throws[s.data.Items[d.Item.Item].Key]; ok {
		x.Kind = s.Types.ID(how.kind)
	} else if kind, ok := dispensed[s.data.Items[d.Item.Item].Key]; ok {
		x.Kind = s.Types.ID(kind)
	} else {
		return false
	}
	x.At = middle(d.At)
	x.At.Y += 0.5 + float64(d.How.OffsetY)
	scale := float64(d.How.Scale)
	x.At = plus(x.At, geom.Vec3{X: x.Way.X * scale, Y: x.Way.Y * scale, Z: x.Way.Z * scale})
	return s.Shoot(d.Level, x) != nil
}

func (s *Entities) dispenseBoat(d Dispenser, front geom.BlockPos) bool {
	kind := s.Types.ID(s.data.Items[d.Item.Item].Key)
	if kind == registry.None {
		return false
	}
	wet := func(p geom.BlockPos) bool {
		state, _ := d.Level.Blocks.Get(p)
		f := &s.data.Fluids[s.data.States[state].Fluid]
		return f.Amount > 0 && s.data.Tagged("minecraft:fluid", "minecraft:water", f.Fluid)
	}
	at := middle(front)
	at = plus(at, geom.Vec3{X: facing(d.Way).X * 0.25, Z: facing(d.Way).Z * 0.25})
	switch {
	case wet(front):
		at.Y++
	case !wet(beside(front, geom.Down)):
		return false
	}
	return s.launch(d.Level, kind, at, yawTo(facing(d.Way)), d.Item, nil, nil) != nil
}

func (s *Entities) dispenseCart(d Dispenser, front geom.BlockPos) bool {
	kind := s.Types.ID(s.data.Items[d.Item.Item].Key)
	if kind == registry.None {
		return false
	}
	for _, p := range [...]geom.BlockPos{front, beside(front, geom.Down)} {
		if state, _ := d.Level.Blocks.Get(p); s.tracks[state] != nil {
			at := middle(p)
			at.Y += railHeight
			return s.launch(d.Level, kind, at, 0, d.Item, nil, nil) != nil
		}
	}
	return false
}

func (s *Entities) beingsIn(l *tick.Level, p geom.BlockPos) (list []*entity.Entity) {
	low := geom.Vec3{X: float64(p.X), Y: float64(p.Y), Z: float64(p.Z)}
	l.Ents.InBox(geom.AABB{Min: low, Max: plus(low, geom.Vec3{X: 1, Y: 1, Z: 1})}, func(e *entity.Entity) bool {
		if LivingOf(e) != nil && hittable(e) {
			list = append(list, e)
		}
		return true
	})
	return list
}

// Wearer returns who would get a piece of armor from a dispenser, or nil.
func (s *Entities) Wearer(d Dispenser) *entity.Entity {
	e, _ := s.wearer(d, beside(d.At, d.Way))
	return e
}

// wearer finds the first being in front that has room for a piece of armor, and the place for it.
func (s *Entities) wearer(d Dispenser, front geom.BlockPos) (*entity.Entity, int) {
	about := s.compoundPart(d.Item, wornPart)
	place, _ := about.String("slot")
	gear := slices.Index(gearNames[:], place)
	if can, known := about.Bool("dispensable"); gear < 0 || known && !can {
		return nil, 0
	}
	wearers, limited := about.Get("allowed_entities")
	for _, e := range s.beingsIn(d.Level, front) {
		if limited && !slices.Contains(s.named(entityTypes, wearers), e.Type) {
			continue
		}
		room := false
		switch x := e.Logic.(type) {
		case *Player:
			slot := inventorySlots[gear]
			room = slot >= 0 && x.Inventory.Get(slot).Count <= 0
		case *Stand:
			disabled, _ := e.Extra.Int32("DisabledSlots")
			room = x.Gear[gear].Count <= 0 && disabled>>disabledBits[gear]&1 == 0
		case *Mob:
			room = x.Gear[gear].Count <= 0 && (limited || x.kind != nil && s.Types.Info(e.Type).Is("Monster")) && x.wears(uint8(gear))
		}
		if room {
			return e, gear
		}
	}
	return nil, 0
}

func (s *Entities) dispenseArmor(d Dispenser, front geom.BlockPos) bool {
	e, gear := s.wearer(d, front)
	if e == nil {
		return false
	}
	l, one := LivingOf(e), d.Item.WithCount(1)
	switch x := e.Logic.(type) {
	case *Player:
		x.Inventory.Set(inventorySlots[gear], one)
	case *Stand:
		s.wear(e, l, uint8(gear), one)
	case *Mob:
		s.equip(e, x, uint8(gear), one)
	}
	return true
}
