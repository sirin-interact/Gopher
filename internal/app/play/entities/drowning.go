package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Turning is how far a being has got on its way to becoming another one.
type Turning struct {
	Wet, Sinks  int32 // ticks with its eyes under water, and until that has changed it, or -1
	Iced, Turns int32 // the same for powder snow

	soaks bool   // water counts
	saved string // name of Turns in the files
	lance
}

const (
	turnSoaks  = 600 // ticks under water until a being begins to turn
	turnIces   = 140 // the same in powder snow
	turnLasts  = 300
	turnsAgain = 20 // ticks until somebody who objected is asked again

	savedIced = "FreezingTime"
)

// turnFate is what becomes of a being, and the name of the event that lets others hear it.
type turnFate struct {
	into  key.Key
	event string
	late  bool // only where there are frostbites
}

// Fates by the exact class, because not everybody that is like a zombie turns.
var (
	turnsInWater = map[string]turnFate{
		"Zombie":    {into: "minecraft:drowned", event: "SOUND_ZOMBIE_TO_DROWNED"},
		"Husk":      {into: "minecraft:zombie", event: "SOUND_HUSK_TO_ZOMBIE"},
		"Frostbite": {into: "minecraft:zombie", event: "SOUND_FROSTBITE_TO_ZOMBIE"},
	}
	turnsInSnow = map[string]turnFate{
		"Skeleton": {into: "minecraft:stray", event: "SOUND_SKELETON_TO_STRAY"},
		"Zombie":   {into: "minecraft:frostbite", event: "SOUND_ZOMBIE_TO_FROSTBITE"},
		"Husk":     {into: "minecraft:zombie", event: "SOUND_HUSK_TO_ZOMBIE", late: true},
		"Drowned":  {into: "minecraft:zombie", event: "SOUND_DROWNED_TO_ZOMBIE", late: true},
	}
)

func newTurning(soaks bool, saved string) *Turning {
	return &Turning{Wet: -1, Sinks: -1, Turns: -1, soaks: soaks, saved: saved}
}

func (x *Turning) turning() *Turning { return x }

// turningOf returns nil for beings that count nothing.
func turningOf(m *Mob) *Turning {
	if x, ok := m.Nature.(interface{ turning() *Turning }); ok {
		return x.turning()
	}
	return nil
}

// load skips what would never end, because a being turns into nothing.
func (x *Turning) load(s *Entities, e *entity.Entity, c *nbt.Compound) {
	if _, kind := s.turnFateOf(e, turnsInSnow); kind != registry.None {
		x.Turns = number(c, x.saved, -1)
	}
	if _, kind := s.turnFateOf(e, turnsInWater); kind != registry.None {
		x.Wet, x.Sinks = number(c, "InWaterTime", -1), number(c, "DrownedConversionTime", -1)
	}
}

func (x *Turning) save(_ *Entities, c *nbt.Compound) {
	if note(c, x.saved, x.Turns, x.Turns < 0); x.soaks {
		note(c, "InWaterTime", x.Wet, x.Wet < 0)
		note(c, "DrownedConversionTime", x.Sinks, x.Sinks < 0)
	}
}

func (x *Turning) rereads(_ *Entities, fresh nature) {
	f := fresh.(interface{ turning() *Turning }).turning()
	x.Wet, x.Sinks, x.Turns = f.Wet, f.Sinks, f.Turns
}

// turnTimes returns the times that the game saves for a being, also when it does not turn.
func (s *Entities) turnTimes(e *entity.Entity) (names []string) {
	late, info := s.has("minecraft:frostbite"), s.Types.Info(e.Type)
	_, wet := s.turnFateOf(e, turnsInWater)
	_, iced := s.turnFateOf(e, turnsInSnow)
	if info.Is("Zombie") && (!late || wet != registry.None) {
		names = append(names, "InWaterTime", "DrownedConversionTime")
	}
	switch {
	case iced == registry.None:
	case info.Is("Zombie"):
		names = append(names, "FrostbiteConversionTime", savedIced)
	default:
		if names = append(names, "StrayConversionTime"); s.data.Version.Protocol >= protocol26_3 {
			names = append(names, savedIced)
		}
	}
	return names
}

func (x *Turning) show(s *Entities, e *entity.Entity) {
	s.mark(e, "Zombie", "DATA_DROWNED_CONVERSION_ID", x.Sinks >= 0)
	s.turnShakes(e, x.Turns >= 0)
}

// turnShakes shows whether powder snow is turning a being into something else.
func (s *Entities) turnShakes(e *entity.Entity, on bool) {
	s.mark(e, "Zombie", "DATA_FROSTBITE_CONVERSION_ID", on)
	s.mark(e, "Skeleton", "DATA_STRAY_CONVERSION_ID", on)
}

// turnFateOf returns the type that a being turns into, None for nothing.
func (s *Entities) turnFateOf(e *entity.Entity, fates map[string]turnFate) (turnFate, registry.ID) {
	f, ok := fates[s.Types.Info(e.Type).Class]
	if !ok || f.late && !s.has("minecraft:frostbite") {
		return f, registry.None
	}
	return f, s.Types.ID(f.into)
}

// turnsWet counts how long the eyes of a being are under water. What has begun goes on anywhere.
func (t *thought) turnsWet(x *Turning) {
	switch {
	case !x.soaks:
	case x.Sinks >= 0:
		if x.Sinks--; x.Sinks <= 0 {
			t.plan(deed{do: turnDrowns})
		}
	case !t.m.fluids.EyesWet:
		x.Wet = -1
	default:
		if x.Wet = max(x.Wet, 0) + 1; x.Wet >= turnSoaks {
			x.Wet = -1
			if _, kind := t.w.s.turnFateOf(t.e, turnsInWater); kind != registry.None {
				x.Sinks = turnLasts
				t.plan(deed{do: showsItself})
			}
		}
	}
}

func turnDrowns(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	if !s.turnEnds(e, m, turnsInWater, Drowned) {
		turningOf(m).Sinks = turnsAgain
	}
}

func (s *Entities) turnEnds(e *entity.Entity, m *Mob, fates map[string]turnFate, why Reason) bool {
	f, kind := s.turnFateOf(e, fates)
	return s.undeadBecomes(e, m, kind, why, f.event, "CanBreakDoors") != nil
}

// --- what powder snow makes of the undead -------------------------------------------------------------------------------

// turns counts how long water and powder snow have been at work on a being.
func (t *thought) turns() {
	if t.m.Still {
		return
	}
	if x := turningOf(t.m); x != nil {
		t.turnsWet(x)
		t.turnsIced(x, t.inSnow(x))
	}
}

// inSnow reports whether a being is in powder snow. The last step says nothing about riders and those that were just loaded.
func (t *thought) inSnow(x *Turning) bool {
	m := t.m
	if m.grip == snowGrip && t.e.Vehicle == 0 {
		return true
	}
	if t.e.Vehicle == 0 && x.Turns < 0 {
		return false
	}
	state, _ := t.w.room.Blocks.Get(blockAt(t.b.Pos))
	return t.w.s.touches[t.w.s.data.States[state].Block].kind == snow
}

// frost returns how many ticks a being has been in powder snow.
func (t *thought) frost() int32 {
	ticks, _ := t.e.Meta[t.w.s.known.frozen].(int32)
	return ticks
}

// wrapped reports whether a being wears leather.
func (t *thought) wrapped() bool {
	for _, st := range t.m.Gear[Feet:] {
		if st.Count > 0 && t.w.s.data.Tagged(itemTypes, "minecraft:freeze_immune_wearables", st.Item) {
			return true
		}
	}
	return false
}

// turnsIced counts how long a being is in powder snow. It stops turning as soon as it is out of it.
func (t *thought) turnsIced(x *Turning, snowed bool) {
	switch {
	case !snowed || t.turnSpared():
		if x.Iced = 0; x.Turns >= 0 {
			x.Turns = -1
			t.plan(deed{do: showsItself})
		}
	case x.Turns >= 0:
		if x.Turns--; x.Turns <= 0 {
			t.plan(deed{do: turnFreezes})
		}
	default:
		if x.Iced++; x.Iced >= turnIces {
			x.Iced = 0
			if _, kind := t.w.s.turnFateOf(t.e, turnsInSnow); kind != registry.None {
				x.Turns = turnLasts
				t.plan(deed{do: showsItself})
			}
		}
	}
}

// turnSpared reports whether leather keeps a being from turning. It does so since there are frostbites.
func (t *thought) turnSpared() bool { return t.w.s.has("minecraft:frostbite") && t.wrapped() }

func turnFreezes(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	if !s.turnEnds(e, m, turnsInSnow, Frozen) {
		turningOf(m).Turns = turnsAgain
	}
}
