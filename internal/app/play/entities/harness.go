package entities

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// rod is what somebody who rides an animal steers it with.
type rod struct {
	item key.Key
	wear int32  // points for a dash
	data string // synced value with the length of a dash
}

var rods = map[string]rod{"Pig": {"minecraft:carrot_on_a_stick", 7, "DATA_BOOST_TIME"}, "Strider": {"minecraft:warped_fungus_on_a_stick", 1, "DATA_BOOST_TIME"}}

// dash is the time that an animal still runs faster.
type dash struct{ left int32 }

const (
	shortestDash  = 140 // ticks
	longestDash   = 980
	newerDash     = 700 // since 26.4
	alwaysDropped = float32(2)
)

func (s *Entities) rodFor(e *entity.Entity) key.Key { return rods[s.data.Entities[e.Type].Class].item }

// ridden reports whether the client of a player moves an animal.
func (m *Mob) ridden(w *worker, e *entity.Entity) bool {
	if len(e.Riders) == 0 || m.Dead() || e.Age-m.reins.driven > rowedFor {
		return false
	}
	p, ok := entityLogic[*Player](w.room.ents.ByID(e.Riders[0]))
	return ok && w.s.reinsOf(p, e) != nil
}

// harness puts a saddle or another piece of gear on an animal that takes it.
func (s *Entities) harness(p *Player, e *entity.Entity, m *Mob, slot int, st item.Stack) bool {
	about := s.compoundPart(st, wornPart)
	if can, _ := about.Bool("equip_on_interact"); !can || !s.fitsOn(about, e) || m.Baby() || !alive(e) {
		return false
	}
	place, _ := about.String("slot")
	gear := slices.Index(gearNames[:], place)
	if gear < 0 || m.Gear[gear].Count > 0 || !m.wears(uint8(gear)) {
		return false
	}
	if uint8(gear) == BodyArmor || uint8(gear) == Saddle {
		m.Stays = true
	}
	p.use(slot, st) // before plugins hear of it, who may take it out of the hand
	s.Harness(e, uint8(gear), st.WithCount(1))
	return true
}

// fitsOn reads which animals a piece of gear is made for.
func (s *Entities) fitsOn(about *nbt.Compound, e *entity.Entity) bool {
	v, limited := about.Get("allowed_entities")
	return !limited || slices.Contains(s.named(entityTypes, v), e.Type)
}

// unharness takes gear off an animal with shears, as long as nobody rides it.
func (s *Entities) unharness(p *Player, e *entity.Entity, m *Mob, slot int, st item.Stack) bool {
	if len(e.Riders) > 0 {
		return false
	}
	for _, gear := range [...]uint8{BodyArmor, Saddle} {
		worn := m.Gear[gear]
		about := s.compoundPart(worn, wornPart)
		if can, _ := about.Bool("can_be_sheared"); !can || s.env.Spells.Binds(worn) && !p.Abilities.Instabuild {
			continue
		}
		s.wear(e, &m.Living, gear, item.Stack{})
		if name, ok := soundOf(first(about.Get("shearing_sound"))); ok {
			s.play(e, name, 1, 1, true)
		}
		at := e.Body.Pos
		at.Y += float64(e.Body.Size.Height) / 2
		s.shed(e, s.Level(e), at, geom.Vec3{Y: 0.2}, worn)
		s.noise(p.Entity, noise.Shear)
		s.env.Feats.Tell(p.Entity, feat.Feat{Kind: "minecraft:player_sheared_equipment", Item: worn, Entity: e})
		s.blunt(p, slot, st, 1)
		return true
	}
	return false
}

// urge makes the animal that a player steers run faster for a while. The rod wears off and leaves a plain one.
func (s *Entities) urge(p *Player, slot int, st item.Stack) bool {
	v := s.vehicleOf(p)
	if v == nil || v.Riders[0] != p.ID || s.reinsOf(p, v) == nil || !s.isItem(st, s.rodFor(v)) {
		return false
	}
	m := v.Logic.(*Mob)
	if m.dash.left > 0 {
		return false
	}
	about := rods[s.data.Entities[v.Type].Class]
	longest := int32(longestDash)
	if s.has("minecraft:frostbite") {
		longest = newerDash
	}
	m.dash.left = shortestDash + s.rand.Int32N(longest-shortestDash+1)
	if data := s.Types.Of(v.Type, s.data.Entities[v.Type].Class, about.data); data != entity.NoSlot {
		v.Replace(data, m.dash.left)
	}
	if s.blunt(p, slot, st, about.wear) && p.Inventory.Get(slot).Count <= 0 {
		if plain := s.data.ID(itemTypes, fishingRod); plain != registry.None {
			p.Inventory.Set(slot, item.Stack{Item: plain, Count: 1, Patch: st.Patch}.WithCount(1))
			p.Inventory.Set(slot, s.env.Items.WithDamage(p.Inventory.Get(slot), 0))
		}
	}
	return true
}

func (s *Entities) vehicleOf(p *Player) *entity.Entity {
	if r := s.roomOf(p.Entity); r != nil && p.Vehicle != 0 {
		return r.ents.ByID(p.Vehicle)
	}
	return nil
}

const neverDriven = math.MinInt32 / 2
