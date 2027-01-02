package entities

import (
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Pig is what only pigs know.
type Pig struct {
	voice string // its own one, "" for the usual
}

const (
	stickOfPigs = "minecraft:carrot_on_a_stick"
)

func (*Pig) load(*Entities, *entity.Entity, *nbt.Compound) {}
func (*Pig) save(*Entities, *nbt.Compound)                 {}
func (*Pig) rereads(*Entities, nature)                     {}

func (x *Pig) show(_ *Entities, e *entity.Entity) {
	name, _ := e.Extra.String("sound_variant")
	_, x.voice, _ = strings.Cut(string(key.Full(name)), ":")
}

// pigAlters gives pigs their voices, and lets them follow the stick that steers them.
func pigAlters(s *Entities, k *species) {
	mountable(k, nil)
	k.bait = stickOfPigs
	k.nature, k.sound, k.shrill = func() nature { return &Pig{} }, s.pigSound, true
	k.born = func(s *Entities, e *entity.Entity, _ *Mob, b *birth) { s.farmGroup(e, b, 1, farmBabies) }
}

func (s *Entities) pigSound(m *Mob, sound string) (name key.Key, volume, pitch float32) {
	if own := key.Key("minecraft:entity.baby_pig." + sound); m.Baby() && s.data.ID(sounds, own) != registry.None {
		return own, 1, 1
	}
	for _, who := range [...]string{"pig_" + m.Nature.(*Pig).voice, "pig"} {
		if own := key.Key("minecraft:entity." + who + "." + sound); s.data.ID(sounds, own) != registry.None {
			return own, 1, 1
		}
	}
	if sound == "eat" {
		return "", 0, 0
	}
	return key.Key("minecraft:entity.generic." + sound), 1, 1
}
