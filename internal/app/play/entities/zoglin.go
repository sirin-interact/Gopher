package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	zoglinBabyPause = 20  // ticks
	zoglinPatience  = 200 // ticks that it goes after somebody whom it cannot reach, and leaves them alone afterwards
	zoglinLooks     = 40  // ticks between two looks for armor stands and mannequins
)

// Zoglin is what only zoglins have.
type Zoglin struct {
	hoglinTusks
	stuck   int32 // ticks without a way to its target
	spurns  entity.ID
	spurned int32     // ticks that it still does
	stand   entity.ID // that it attacks
}

func zoglins(lore *netherLore) *species {
	k := monster("zoglin", []goal{strikesBack(1, false), huntsAny(2, 2*huntOdds, &lore.everyone, nil), huntsPlayers(2, nil)},
		[]goal{fights(2, 1, nil), zoglinHatesStands(3), heels(4, 1), netherRoams(5, 0.4)})
	k.gills = true
	k.nature = func() nature { return &Zoglin{} }
	k.act = livesAsZoglin
	k.hit = hoglinFlings
	k.hooks = hooks{
		blow: hoglinBlow, wilful: true,
		spares: func(t *thought, o *entity.Entity) bool {
			x := t.m.Nature.(*Zoglin)
			return x.spurned > 0 && o.ID == x.spurns || t.hoglinLedBy(o)
		},
		sound: netherVoice("zoglin", netherMood, "ambient", "angry", "attack", "hurt", "death"),
	}
	return k
}

func (*Zoglin) load(*Entities, *entity.Entity, *nbt.Compound) {}
func (*Zoglin) save(*Entities, *nbt.Compound)                 {}
func (*Zoglin) show(*Entities, *entity.Entity)                {}

func livesAsZoglin(t *thought) {
	x, m := t.m.Nature.(*Zoglin), &t.m.mind
	at := m.target
	if at == 0 {
		at = x.stand
	}
	x.strikes(t, at, zoglinBabyPause)
	x.spurned = max(x.spurned-1, 0)
	if at == 0 || m.failed == 0 || x.pause > 0 {
		x.stuck = 0
	} else if x.stuck++; x.stuck >= zoglinPatience {
		x.spurns, x.spurned, x.stuck = at, zoglinPatience, 0
	}
}

// zoglinHatesStands makes a zoglin that hunts nobody attack armor stands and mannequins.
func zoglinHatesStands(rank int8) goal {
	fits := func(t *thought, o *entity.Entity) bool {
		_, stand := entityLogic[*Stand](o)
		_, mannequin := entityLogic[*Mannequin](o)
		return (stand || mannequin && t.fair(o) != nil) && !LivingOf(o).Dead() && !t.spares(o)
	}
	hated := func(t *thought) *entity.Entity {
		if o := t.w.room.ents.ByID(t.m.Nature.(*Zoglin).stand); t.prey() == nil && fits(t, o) {
			return o
		}
		return nil
	}
	return goal{rank: rank, uses: walks | looks, each: true, begin: func(t *thought) bool {
		if (t.e.Age+int32(t.e.ID))/2%(zoglinLooks/2) != 0 || t.prey() != nil || !t.w.room.has(t.w.s.classes["ArmorStand"]) && !t.w.room.has(t.w.s.classes["Mannequin"]) {
			return false
		}
		x, most := t.m.Nature.(*Zoglin), math.Inf(1)
		x.stand = 0
		t.w.room.ents.Around(entity.Grow(t.b.Box(), netherSight, 4, netherSight), func(o *entity.Entity) bool {
			if d := between(o.Body.Pos, t.b.Pos); d < most && fits(t, o) && t.sees(o) {
				x.stand, most = o.ID, d
			}
			return true
		})
		t.m.mind.retry = 0
		return x.stand != 0
	}, stay: func(t *thought) bool { return hated(t) != nil }, run: func(t *thought) {
		m, o := &t.m.mind, hated(t)
		if m.rest > 0 {
			m.rest--
		}
		if o == nil {
			return
		}
		t.lookAtEntity(o, 30)
		if !t.odd() {
			t.chase(o, 1, 0)
		}
		if m.rest == 0 && t.reaches(o) && t.sees(o) {
			m.rest = strikePause
			t.plan(deed{do: strikes, other: o.ID})
		}
	}, end: func(t *thought) {
		t.m.Nature.(*Zoglin).stand = 0
		t.halt()
	}}
}
