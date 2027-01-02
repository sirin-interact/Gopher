package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

const vindicatorRage = "Johnny" // a name, and how files call it

// Vindicator is what only vindicators have.
type Vindicator struct {
	Raider
	Johnny bool // attacks nearly everybody

	tame bool // no name makes it do so
}

func (x *Vindicator) load(s *Entities, e *entity.Entity, c *nbt.Compound) {
	x.Raider.load(s, e, c)
	on, known := c.Bool(vindicatorRage)
	x.Johnny, x.tame = on, known && !on
}

func (x *Vindicator) save(s *Entities, c *nbt.Compound) {
	x.Raider.save(s, c)
	note(c, vindicatorRage, switched(x.Johnny), !x.Johnny)
}

func (x *Vindicator) rereads(s *Entities, fresh nature) {
	x.Raider.rereads(s, fresh)
	f := fresh.(*Vindicator)
	x.Johnny, x.tame = f.Johnny, f.tame
}

func vindicatorSpecies(x *illagerKit) *species {
	k := illagerSpecies("vindicator", 3, append(raiderHunts(2), vindicatorRages(4, x)), []goal{
		staysAfloat(0), shuns(1, "Creaking", 8, 1, 1.2), x.fetchesBanner(1, bannerRun), opensDoors(3), batters(3, raiderFights), raiderHoldsGround(4), fights(5, 1, nil),
	})
	k.nature = func() nature { return &Vindicator{} }
	inside := k.costs
	inside[path.WoodenDoor] = 0
	k.tolls = func(m *Mob) *path.Costs {
		if m.Nature.(*Vindicator).Active {
			return &inside
		}
		return &k.costs
	}
	k.act = x.takesBanners(func(t *thought) {
		raiderActs(t)
		if v := t.m.Nature.(*Vindicator); !v.Johnny && !v.tame {
			v.Johnny = vindicatorNamed(t.e.Meta[t.w.s.known.customName])
		}
		t.decides(t.m.Nature.(*Vindicator).Active)
	})
	k.born = func(s *Entities, e *entity.Entity, m *Mob, b *birth) {
		m.Gear[MainHand] = forge(s, m.Gear[MainHand], b.hard)
		raiderBorn(s, e, b, Hatched, Dispensed, FromCage, FromTrial, Summoned)
	}
	return k
}

func vindicatorRages(rank int8, x *illagerKit) goal {
	return onlyWhen(func(t *thought) bool { return t.m.Nature.(*Vindicator).Johnny }, huntsAny(rank, 1, &x.victims, nil))
}

// vindicatorNamed reports whether a custom name is the one that makes a vindicator rage.
func vindicatorNamed(name any) bool {
	x, _ := name.(*text.Text)
	if x == nil {
		return false
	}
	if c, ok := x.Value.(*nbt.Compound); ok {
		word, _ := c.String("text")
		return word == vindicatorRage
	}
	return x.Value == vindicatorRage
}
