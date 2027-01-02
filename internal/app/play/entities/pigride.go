package entities

import (
	"slices"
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
	k.goals = slices.Insert(slices.Clone(k.goals), 4, pigLured(3, 1.2))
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

// pigLured makes pigs follow a player who holds a carrot on a stick.
func pigLured(rank int8, pace float64) goal {
	const near = 2.5
	holder := func(t *thought) *Player {
		p, far := t.nearest()
		if far > sq(temptSight) || far > sq(int32(t.m.Value(t.w.s.known.temptRange))) || !t.w.s.isItem(p.Gear[MainHand], stickOfPigs) && !t.w.s.isItem(p.Gear[OffHand], stickOfPigs) {
			return nil
		}
		return p
	}
	begins := lured(func(t *thought) bool {
		p := holder(t)
		if p != nil {
			t.m.mind.feeder = p.ID
		}
		return p != nil
	})
	return goal{name: "tempt", rank: rank, uses: walks | looks, begin: begins, stay: func(t *thought) bool { return holder(t) != nil && t.m.mind.feeder != 0 }, run: func(t *thought) {
		p := holder(t)
		t.lookAtEntity(p.Entity, mostHeadTurn+20)
		if between(p.Body.Pos, t.b.Pos) < near*near {
			t.halt()
		} else {
			t.chase(p.Entity, pace, 1)
		}
	}, end: halts}
}
