package versionpack

import "github.com/sirin-interact/gopher/internal/domain/registry"

func (s *static) fillGaps() {
	for i := range s.data.Blocks {
		if b := &s.data.Blocks[i]; b.Class == "CreakingHeartBlock" && b.XPMax == 0 {
			b.XPMin, b.XPMax = 20, 24
		}
	}
	s.fillRandomDefaults()
	s.fillEventNames()
}

// fillEventNames gives older versions the names of events that got another constant for the same effect.
func (s *static) fillEventNames() {
	levels, entities := s.data.LevelEvents, s.data.EntityEvents
	// Since 26.3 the old name is that of an event without a sound.
	if _, ok := levels["PARTICLES_AND_SOUND_DESTROY_BLOCK"]; !ok && levels["PARTICLES_DESTROY_BLOCK"].Number != 0 {
		levels["PARTICLES_AND_SOUND_DESTROY_BLOCK"] = levels["PARTICLES_DESTROY_BLOCK"]
		delete(levels, "PARTICLES_DESTROY_BLOCK")
	}
	// Before 26.2 minecarts with TNT share the number of sheep.
	if _, ok := entities["TNT_PRIME"]; !ok && entities["EAT_GRASS"].Number != 0 {
		entities["TNT_PRIME"] = entities["EAT_GRASS"]
	}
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
