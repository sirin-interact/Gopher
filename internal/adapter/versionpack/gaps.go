package versionpack

import "github.com/sirin-interact/gopher/internal/domain/registry"

// brokenXP holds experience ranges that some versions keep inside a method, where the extractor cannot see them.
var brokenXP = map[string][2]int32{
	"RedStoneOreBlock":           {1, 5},
	"SculkSensorBlock":           {5, 5},
	"CalibratedSculkSensorBlock": {5, 5},
	"SculkShriekerBlock":         {5, 5},
	"CreakingHeartBlock":         {20, 24},
}

func (s *static) fillGaps() {
	for i := range s.data.Blocks {
		b := &s.data.Blocks[i]
		if xp, ok := brokenXP[b.Class]; ok && b.XPMax == 0 {
			b.XPMin, b.XPMax = xp[0], xp[1]
		}
	}
	s.fillRandomDefaults()
}

// fillRandomDefaults replaces defaults that the server rolls per entity, and that a pack cannot hold, by the default
// another entity type has for a field of the same kind.
func (s *static) fillRandomDefaults() {
	known := map[registry.ID][]byte{}
	for i := range s.data.Entities {
		for _, f := range s.data.Entities[i].Fields {
			if len(f.Default) > 0 && known[f.Serializer] == nil {
				known[f.Serializer] = f.Default
			}
		}
	}
	for i := range s.data.Entities {
		e := &s.data.Entities[i]
		for k := range e.Fields {
			f := &e.Fields[k]
			if len(f.Default) > 0 {
				continue
			}
			if f.Default = known[f.Serializer]; f.Default == nil {
				s.problems.addf("entity_data: %s has no default for %s.%s", e.Key, f.Class, f.Name)
			}
		}
	}
}
