package versionpack

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// soundSets is the folder with the sounds that blocks share.
const soundSets = "block_sound_set/"

// soundSet is a file of soundSets.
type soundSet struct {
	Volume, Pitch *float32
	Break         soundName `json:"break_sound"`
	Step          soundName `json:"step_sound"`
	Place         soundName `json:"place_sound"`
	Hit           soundName `json:"hit_sound"`
	Fall          soundName `json:"fall_sound"`
}

// soundName is the name of a sound, also of one that is written out.
type soundName string

func (n *soundName) UnmarshalJSON(b []byte) error {
	var own struct {
		Name string `json:"sound_id"`
	}
	if json.Unmarshal(b, (*string)(n)) == nil {
		return nil
	}
	err := json.Unmarshal(b, &own)
	*n = soundName(own.Name)
	return err
}

func (s *static) soundsOf(doc []byte) (registry.BlockSound, error) {
	var set soundSet
	if err := json.Unmarshal(doc, &set); err != nil {
		return registry.BlockSound{}, err
	}
	sounds, unknown := s.data.Reg["minecraft:sound_event"], []string(nil)
	id := func(name soundName) registry.ID {
		if name == "" {
			return registry.None
		}
		n := sounds.ID(key.Full(string(name)))
		if n == registry.None {
			unknown = append(unknown, string(name))
		}
		return n
	}
	or1 := func(v *float32) float32 {
		if v == nil {
			return 1
		}
		return *v
	}
	b := registry.BlockSound{Volume: or1(set.Volume), Pitch: or1(set.Pitch), Break: id(set.Break), Step: id(set.Step), Place: id(set.Place), Hit: id(set.Hit), Fall: id(set.Fall)}
	if len(unknown) > 0 {
		return b, fmt.Errorf("the server cannot play %s", strings.Join(unknown, ", "))
	}
	return b, nil
}

// changeSounds gives the blocks of vanilla sound sets the sounds that datapacks have for them.
func (s *static) changeSounds(vanilla, now map[string][]byte, report func(name string, err error)) {
	all := slices.Clone(s.data.Sounds)
	for _, name := range slices.Sorted(maps.Keys(vanilla)) {
		was, err := s.soundsOf(vanilla[name])
		if err != nil {
			report(name, err)
			continue
		}
		to, err := s.soundsOf(now[name])
		if err != nil {
			report(name, err)
		}
		if at := slices.Index(all, was); at >= 0 && to != (registry.BlockSound{}) {
			s.data.Sounds[at] = to
		}
	}
}
