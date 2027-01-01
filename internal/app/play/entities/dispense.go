package entities

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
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
		at := middle(front)
		if d.Way != geom.Up {
			at = s.nestIn(d.Level, front, s.inside(d.Item), false)
		}
		return used, s.Hatch(d.Level, nil, d.Item, at, Dispensed) != nil || !s.has("minecraft:sulfur_cube") && s.banned(d.Level, s.inside(d.Item))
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
		for _, e := range s.clippedIn(d.Level, front) {
			if s.snip(s.rooms[d.Level.Index], e, nil, false) || s.Shear(e, &Shears{At: d.At, Tool: d.Item}) {
				left, _ = s.wornDown(d.Item, 1)
				return left, true
			}
		}
	case "brush_armadillo":
		for _, e := range s.beingsIn(d.Level, front) {
			if m, ok := e.Logic.(*Mob); ok && s.Types.Info(e.Type).Is("Armadillo") && s.armadilloGives(e, m, d.Item) {
				s.noise(e, noise.Shear)
				left, _ = s.wornDown(d.Item, armadilloBrush)
				return left, true
			}
		}
	}
	return d.Item, false
}

// nestIn returns where a mob out of an egg stands: on what reaches into the block, but not on fences and walls that begin in it, which
// reach higher. With deep it may stand in the block below as well, where that does not fill its space.
func (s *Entities) nestIn(l *tick.Level, p geom.BlockPos, kind registry.ID, deep bool) geom.Vec3 {
	at := middle(p)
	if kind == registry.None {
		return at
	}
	size, _ := s.Types.Size(kind, 0, false)
	low, high, first, top := 0.5-float64(size.Width)/2, 0.5+float64(size.Width)/2, int32(-1), 0.0
	if deep {
		first, top = -2, -1
	}
	for y := first; y <= 0; y++ {
		state, _ := l.Blocks.Get(geom.BlockPos{X: p.X, Y: p.Y + y, Z: p.Z})
		for _, b := range s.data.Shapes[s.data.States[state].Collision] {
			if up := b.Max.Y + float64(y); up <= 1 && b.Min.X < high && b.Max.X > low && b.Min.Z < high && b.Max.Z > low {
				top = max(top, up)
			}
		}
	}
	at.Y += top
	return at
}

// facing returns the direction of a side of a block.
func facing(side geom.Face) geom.Vec3 {
	p := beside(geom.BlockPos{}, side)
	return p.Corner()
}

// dispensed are the items that fly out of a dispenser although nobody can throw them.
var dispensed = map[key.Key]key.Key{"minecraft:fire_charge": "minecraft:small_fireball", rocketItem: rocketItem}

func (s *Entities) dispenseShot(d Dispenser) bool {
	x := Shot{Kind: s.shotOf(d.Item), Item: d.Item.WithCount(1), Way: facing(d.Way), Force: d.How.Power, Spread: d.How.Uncertainty, Pickup: Anybody}
	if x.Kind == registry.None {
		return false
	}
	scale, how := float64(d.How.Scale), d.How
	x.At = plus(middle(d.At), geom.Vec3{
		X: x.Way.X*scale + float64(how.OffsetX), Y: 0.5 + x.Way.Y*scale + float64(how.OffsetY), Z: x.Way.Z*scale + float64(how.OffsetZ),
	})
	s.Shoot(d.Level, x)
	return true // on Paper the item is gone as well when a plugin refuses the shot
}

const (
	vesselGap  = 0.5625 // from the middle of a dispenser to the edge of a boat
	cartHeight = 0.1    // of a cart over its rails before it rolls
)

// ahead returns the place of a vehicle that leaves a dispenser: so far from its middle, up and down always as far as a cart.
func ahead(d Dispenser, far float64) geom.Vec3 {
	at, way := middle(d.At), facing(d.Way)
	return plus(at, geom.Vec3{X: way.X * far, Y: 0.5 + way.Y*2*vesselGap, Z: way.Z * far})
}

// toldKinds is the first protocol in which a component tells what boats and minecarts become, so that any item can become one.
const toldKinds = 779

// vessel returns the kind of vehicle that an item becomes in front of a dispenser.
func (s *Entities) vessel(st item.Stack, class string) registry.ID {
	kind := s.Types.ID(s.data.Items[st.Item].Key)
	if _, plain := s.component(st, "minecraft:entity_data"); !plain && s.data.Version.Protocol >= toldKinds {
		about, _ := s.own(st, "minecraft:entity_data").(*nbt.Compound)
		name, _ := about.String("id")
		kind = s.Types.ID(key.Key(item.Canonical(name)))
	}
	if kind == registry.None || !s.Types.Info(kind).Is(class) {
		return registry.None
	}
	return kind
}

func (s *Entities) dispenseBoat(d Dispenser, front geom.BlockPos) bool {
	kind := s.vessel(d.Item, "AbstractBoat")
	if kind == registry.None {
		return false
	}
	wet := func(p geom.BlockPos) bool {
		state, _ := d.Level.Blocks.Get(p)
		return s.shapes.Water(state)
	}
	at := ahead(d, vesselGap+float64(s.Types.Info(kind).Width)/2)
	switch {
	case wet(front):
		at.Y++
	case !wet(beside(front, geom.Down)):
		return false
	}
	return s.launch(d.Level, kind, at, yawTo(facing(d.Way)), d.Item, nil, nil) != nil
}

func (s *Entities) dispenseCart(d Dispenser, front geom.BlockPos) bool {
	kind := s.vessel(d.Item, "AbstractMinecart")
	if kind == registry.None {
		return false
	}
	for _, p := range [...]geom.BlockPos{front, beside(front, geom.Down)} {
		if state, _ := d.Level.Blocks.Get(p); s.tracks[state] != nil {
			at := ahead(d, 2*vesselGap)
			if at.Y = float64(p.Y) + cartHeight; s.tracks[state].rise != 0 {
				at.Y += 0.5
			}
			return s.launch(d.Level, kind, at, 0, d.Item, nil, nil) != nil
		}
	}
	return false
}

func (s *Entities) beingsIn(l *tick.Level, p geom.BlockPos) []*entity.Entity {
	return slices.DeleteFunc(s.clippedIn(l, p), func(e *entity.Entity) bool { return LivingOf(e) == nil })
}

// clippedIn returns the beings in a block, and the boats and knots, which may have leads.
func (s *Entities) clippedIn(l *tick.Level, p geom.BlockPos) (list []*entity.Entity) {
	low := p.Corner()
	l.Ents.InBox(geom.AABB{Min: low, Max: plus(low, geom.Vec3{X: 1, Y: 1, Z: 1})}, func(e *entity.Entity) bool {
		if hittable(e) {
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
			held := gear == int(MainHand) || gear == int(OffHand)
			room = x.Gear[gear].Count <= 0 && disabled>>disabledBits[gear]&1 == 0 && (!held || s.like(e, standArms))
		case *Mannequin:
			room = x.Gear[gear].Count <= 0 && gear != int(BodyArmor) && gear != int(Saddle)
		case *Mob:
			room = x.Gear[gear].Count <= 0 && robed(e, x, uint8(gear), limited)
		}
		if room {
			return e, gear
		}
	}
	return nil, 0
}

// robes tell whom dispensers dress.
type robes uint8

const (
	robedGathering robes = iota // mounts in what is theirs, and everybody who picks things up
	robedByHand                 // only who picks things up, also in what is theirs
	robedAlways
	robedNever // but in what is theirs
)

// robed reports whether a dispenser puts something on a mob. Limited is what names the kinds that wear it.
func robed(e *entity.Entity, m *Mob, slot uint8, limited bool) bool {
	if k := m.kind; k != nil {
		switch {
		case limited && k.wears != nil && k.robed != robedByHand && (slot == Saddle || slot == BodyArmor):
			return k.wears(m, slot)
		case k.robed == robedAlways || k.robed == robedNever:
			return k.robed == robedAlways
		}
	}
	may, _ := e.Extra.Bool(mayGather)
	return may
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
	case *Stand, *Mannequin:
		s.wear(e, l, uint8(gear), one)
	case *Mob:
		s.equip(e, x, uint8(gear), one)
	}
	return true
}
