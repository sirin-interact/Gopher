package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	zoglinBabies    = 0.2
	zoglinBabyWorth = 5 // no more than a grown one
)

// Zoglin is what only zoglins have.
type Zoglin struct {
	netherBrain
	hoglinTusks
}

func zoglins(lore *netherLore) *species {
	k := monster("zoglin", netherTold(), []goal{netherClosesIn(2, strikePause, nil), netherRoams(5, 0.4), netherWatches(7, false)})
	k.gills = true
	k.nature = func() nature { return &Zoglin{} }
	k.act = func(t *thought) {
		t.m.Nature.(*Zoglin).strikes(t, t.m.mind.target)
		t.netherChanges()
	}
	k.hit = hoglinFlings
	k.hooks = hooks{
		blow: hoglinBlow, wilful: true, flings: true, picks: func(t *thought) { zoglinPicks(t, lore) },
		born: func(s *Entities, e *entity.Entity, _ *Mob, _ *birth) {
			if s.rand.Float64() < zoglinBabies {
				s.SetGrowth(e, forever)
			}
		},
		spares: func(t *thought, o *entity.Entity) bool { return t.hoglinLedBy(o) },
		pays: func(_ *Entities, m *Mob) int32 {
			if m.Baby() {
				return zoglinBabyWorth
			}
			return usually
		},
		sound: netherVoice("zoglin", netherMood, "ambient", "angry", "attack", "hurt", "death"),
	}
	return k
}

// zoglinPicks chooses whom a zoglin hunts: who has struck it, or the closest one of nearly everybody that it saw in its last look,
// which may be whoever it carries.
func zoglinPicks(t *thought, lore *netherLore) {
	x := t.m.Nature.(*Zoglin)
	if around, _ := x.wakes(t); around {
		o := t.netherBeing(&lore.everyone, t.sight(), t.chooses)
		if p := t.netherPlayer(nil); o == nil || p != nil && between(p.Body.Pos, t.b.Pos) < between(o.Body.Pos, t.b.Pos) {
			o = p
		}
		x.near = idOf(o)
	}
	x.strikesBack(t)
	x.hunts(t, func(t *thought) (*entity.Entity, Aim) {
		o := t.known(t.m.Nature.(*Zoglin).near)
		switch {
		case o == nil:
			return nil, ""
		case isPlayer(o):
			return o, AtPlayer
		}
		return o, AtPrey
	}, func(*thought) bool { return true })
}

func (x *Zoglin) does(m *Mob) key.Key { return netherFights(m) }

func (*Zoglin) load(*Entities, *entity.Entity, *nbt.Compound) {}
func (*Zoglin) save(*Entities, *nbt.Compound)                 {}
func (*Zoglin) show(*Entities, *entity.Entity)                {}
func (*Zoglin) rereads(*Entities, nature)                     {}
