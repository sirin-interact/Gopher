package encounters

import (
	"cmp"
	"encoding/json"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

const (
	biomes    key.Key = "minecraft:worldgen/biome"
	timelines key.Key = "minecraft:timeline"
	raidRule          = "minecraft:gameplay/can_start_raid"
)

// surroundings is what a dimension type, a biome or a timeline says about the attributes of its surroundings.
type surroundings struct {
	Attributes map[string]json.RawMessage
	Timelines  json.RawMessage // a name or a tag, or a list of names
	Clock      key.Key         // since 26.1
	Period     int64           `json:"period_ticks"`
	Tracks     map[string]json.RawMessage
}

// raidsBegin reports whether raids can begin at a place: what the dimension says, changed by the biome and then by the time.
func (s *Service) raidsBegin(l *land, at geom.BlockPos) bool {
	dimension, may := s.about("dimension_type", s.data.Reg[dimensionTypes].Key(l.Dim.Type)), true
	may = altered(may, dimension.Attributes[raidRule])
	if c := l.Blocks.Column(at.Chunk()); c != nil {
		may = altered(may, s.about("worldgen/biome", s.data.Reg[biomes].Key(c.Biome(at.X, at.Y, at.Z))).Attributes[raidRule])
	}
	for _, name := range s.timelines(dimension.Timelines) {
		x := s.about("timeline", name)
		may = alteredAt(may, x.Tracks[raidRule], x.Period, s.env.Entities().DayTime(l.Level, cmp.Or(x.Clock, entities.Days)))
	}
	return may
}

// about reads a file of the datapacks. What is missing or broken there says nothing.
func (s *Service) about(folder string, name key.Key) (x surroundings) {
	space, path, _ := strings.Cut(string(name), ":")
	b, _ := s.data.File("data/" + space + "/" + folder + "/" + path + ".json")
	_ = json.Unmarshal(b, &x)
	return x
}

func (s *Service) timelines(said json.RawMessage) (list []key.Key) {
	var one string
	if json.Unmarshal(said, &list) == nil || json.Unmarshal(said, &one) != nil {
		return list
	}
	tag, isTag := strings.CutPrefix(one, "#")
	if !isTag {
		return []key.Key{key.Key(one)}
	}
	for _, id := range s.data.TagsOf(timelines)[key.Key(tag)] {
		list = append(list, s.data.Reg[timelines].Key(id))
	}
	return list
}

// altered applies what a file says to what was so far.
func altered(so bool, said json.RawMessage) bool {
	var plain bool
	if json.Unmarshal(said, &plain) == nil {
		return plain
	}
	var x struct {
		Modifier string
		Argument bool
	}
	if json.Unmarshal(said, &x) != nil {
		return so
	}
	return joined(so, x.Modifier, x.Argument)
}

// alteredAt applies the track of a timeline at a time. The last value of a period is there again when the next one begins.
func alteredAt(so bool, said json.RawMessage, period, now int64) bool {
	var x struct {
		Modifier  string
		Keyframes []struct {
			Ticks int64
			Value bool
		}
	}
	if json.Unmarshal(said, &x) != nil || len(x.Keyframes) == 0 {
		return so
	}
	value := x.Keyframes[0].Value
	if period > 0 {
		now, value = now%period, x.Keyframes[len(x.Keyframes)-1].Value
	}
	for _, k := range x.Keyframes {
		if k.Ticks <= now {
			value = k.Value
		}
	}
	return joined(so, x.Modifier, value)
}

func joined(a bool, how string, b bool) bool {
	switch how {
	case "and":
		return a && b
	case "nand":
		return !(a && b)
	case "or":
		return a || b
	case "nor":
		return !(a || b)
	case "xor":
		return a != b
	case "xnor":
		return a == b
	}
	return b
}
