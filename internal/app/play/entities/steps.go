package entities

import (
	"math"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const softly = 0.15 // volume of most steps

// footfall is whose steps a being makes, and how loud they are. Without a voice they are not heard.
type footfall struct {
	voice string
	loud  float32
}

// footfalls are those of beings that do not simply walk like their kind.
var footfalls = map[string]footfall{
	"ZombifiedPiglin": {"zombie", softly}, "CaveSpider": {"spider", softly}, "MushroomCow": {"cow", softly}, "TraderLlama": {"llama", softly},
	"Donkey": {"horse", softly}, "Mule": {"horse", softly}, "ZombieHorse": {"horse", softly}, "SkeletonHorse": {"horse", softly},
	"IronGolem": {"iron_golem", 1}, "CopperGolem": {"copper_golem", 1}, "Strider": {"strider", 1}, "Camel": {"camel", 1}, "CamelHusk": {"camel_husk", 0.4}, "Warden": {"warden", 10},
	"Silverfish": {}, "Endermite": {}, "Breeze": {}, "Cod": {}, "Salmon": {}, "TropicalFish": {}, "Pufferfish": {}, "Guardian": {}, "ElderGuardian": {},
}

// strides are the ways from one step to the next of beings that take shorter ones. The usual one is 1.
var strides = map[string]float64{"Strider": 0.6, "Turtle": 0.15, "Warden": 0.55}

func (s *Entities) footfall(e *entity.Entity, m *Mob) footfall {
	if f, ok := footfalls[s.Types.Info(e.Type).Class]; ok {
		return f
	}
	return footfall{m.kind.voice, softly}
}

// tramps lets a being that walks be heard.
func (t *thought) tramps() {
	m, b, was := t.m, t.b, t.e.Body.Pos
	wet := m.fluids.Water > 0
	if m.Dead() || wet && m.kind.strokes == nil {
		return
	}
	if m.went += math.Hypot(b.Pos.X-was.X, b.Pos.Z-was.Z) * stepLength; m.went <= 1 || !b.OnGround && !wet {
		return
	}
	if wet {
		m.went -= math.Floor(m.went)
		t.seaStrokes(geom.Vec3{X: b.Pos.X - was.X, Y: b.Pos.Y - was.Y, Z: b.Pos.Z - was.Z})
		return
	}
	if stride, short := strides[t.w.s.Types.Info(t.e.Type).Class]; short {
		m.went = 1 - stride
	} else {
		m.went -= math.Floor(m.went)
	}
	if _, far := t.nearest(); far < sq(int32(soundReach*max(t.w.s.footfall(t.e, m).loud, 1))) {
		t.plan(deed{do: isHeard})
	}
}

func isHeard(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	f, floor := s.footfall(e, m), s.floorOf(e)
	if f.loud == 0 {
		return
	}
	if x, ok := m.Nature.(interface{ self() *Steed }); ok && len(e.Riders) > 0 && s.trots(e, x.self()) {
		return
	}
	if name := s.stepOf(e, m, f.voice, floor); name != "" {
		s.play(e, name, f.loud, 1, true)
	} else if own := s.soundOf(floor); own != nil && own.Step != registry.None {
		s.play(e, s.data.Reg[sounds].Key(own.Step), own.Volume*softly, own.Pitch, true)
	}
}

const (
	trotSteps    = 5  // that a horse with a rider makes before it gallops
	gallopBeats  = 3  // steps for each sound of a gallop
	gallopBreath = 10 // one of so many of them comes with a breath
)

// trots lets a horse with a rider be heard. Donkeys and mules walk as usual, for them it is false.
func (s *Entities) trots(e *entity.Entity, x *Steed) bool {
	class := s.Types.Info(e.Type).Class
	if class != "Horse" && class != "ZombieHorse" && class != "SkeletonHorse" {
		return false
	}
	if x.trot++; x.trot <= trotSteps {
		s.play(e, "minecraft:entity.horse.step_wood", softly, 1, true)
	} else if x.trot%gallopBeats == 0 {
		if s.play(e, "minecraft:entity.horse.gallop", softly, 1, true); class == "Horse" && s.rand.IntN(gallopBreath) == 0 {
			s.play(e, "minecraft:entity.horse.breathe", 0.6, 1, true)
		}
	}
	return true
}

// floorOf returns the block whose steps are heard below a being. What is thinner than a sole does not count.
func (s *Entities) floorOf(e *entity.Entity) registry.State {
	below, _ := s.roomOf(e).Blocks.Get(trodden(e.Body.Pos))
	return below
}

func (s *Entities) soundOf(state registry.State) *registry.BlockSound {
	if i := int(s.data.States[state].Sound); i < len(s.data.Sounds) {
		return &s.data.Sounds[i]
	}
	return nil
}

// stepOf returns the sound of its own that a being makes on a block, or "" when only the block is heard.
func (s *Entities) stepOf(e *entity.Entity, m *Mob, voice string, floor registry.State) key.Key {
	switch m.Nature.(type) {
	case *Turtle:
		if m.Baby() {
			return "minecraft:entity.turtle.shamble_baby"
		}
		return "minecraft:entity.turtle.shamble"
	case *CopperGolem:
		name, _, _ := copperGolemVoice(m, "step")
		return name
	}
	young := ""
	if m.Baby() {
		young = "baby_" + voice + ".step"
	}
	kind, _ := e.Extra.String("sound_variant")
	_, kind, _ = strings.Cut(string(canonical(kind)), ":")
	for _, name := range [...]string{voice + ".step_" + s.footing(floor), young, voice + "_" + kind + ".step", voice + ".step"} {
		if own := key.Key("minecraft:entity." + name); s.data.ID(sounds, own) != registry.None {
			return own
		}
	}
	return ""
}

// footing names the kinds of blocks on which some beings have steps of their own.
func (s *Entities) footing(floor registry.State) string {
	below := s.data.States[floor].Block
	switch own := s.soundOf(floor); {
	case s.data.Blocks[below].Key == "minecraft:lava":
		return "lava"
	case s.data.Tagged(blocks, "minecraft:camel_sand_step_sound_blocks", below):
		return "sand"
	case own != nil && strings.Contains(string(s.data.Reg[sounds].Key(own.Step)), "wood"):
		return "wood"
	}
	return ""
}
