package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	bruteWorth  = 20
	bruteNear   = 8.0 // blocks from its home that are near enough
	bruteReturn = 60  // one of so many tries to go home

	bruteHome         = "minecraft:home"
	bruteAxe  key.Key = "minecraft:golden_axe"
)

// Brute is what only piglin brutes have.
type Brute struct {
	netherExile
	piglinGrudge
	Home Spot // where it has appeared, without a dimension before it has thought
}

func brutes(lore *netherLore) *species {
	k := monster("piglin_brute", []goal{
		netherHolds(1), piglinHates(2, nil), piglinHuntsPlayers(3, nil, nil), huntsAny(4, 2*huntOdds, &lore.withers, nil),
	}, []goal{opensDoors(0), fights(4, 1, nil), bruteGoesHome(5), stroll(7, 0.6)})
	k.costs[path.WoodenDoor] = 0
	k.worth = bruteWorth
	k.nature = func() nature { return &Brute{} }
	k.act = func(t *thought) {
		x := t.m.Nature.(*Brute)
		x.strays(t, lore.turns, "minecraft:zombified_piglin")
		x.ticks = max(x.ticks-1, 0)
		if x.Home.Dim != t.w.room.Dim.Key {
			x.Home = Spot{t.w.room.Dim.Key, blockAt(t.b.Pos)}
		}
		t.gathers(bruteTakes)
	}
	k.hooks = hooks{
		stays: func(*Mob) bool { return true }, wounded: bruteWounded,
		born:   func(_ *Entities, e *entity.Entity, _ *Mob, _ *birth) { e.Extra.PutBool("CanPickUpLoot", true) },
		sound:  netherVoice("piglin_brute", netherMood, "ambient", "angry", "hurt", "death", "converted_to_zombified"),
		fooled: piglinHead,
	}
	return k
}

func bruteTakes(t *thought, st item.Stack) bool {
	may, _ := t.e.Extra.Bool("CanPickUpLoot")
	return may && t.w.s.isItem(st, bruteAxe) && !t.holds(bruteAxe)
}

func bruteWounded(s *Entities, e *entity.Entity, m *Mob, h *Hit) {
	if by := h.By; by != nil && by != e && alive(by) && LivingOf(by) != nil && !s.isPiglin(by) {
		s.piglinProvoked(e, m, by)
	}
}

func bruteGoesHome(rank int8) goal {
	return goal{rank: rank, uses: walks, begin: func(t *thought) bool {
		x := t.m.Nature.(*Brute)
		home := middle(x.Home.Pos)
		return t.m.mind.dice.below(bruteReturn) == 0 && t.prey() == nil && x.Home.Dim == t.w.room.Dim.Key &&
			between(home, t.b.Pos) > bruteNear*bruteNear && t.mayLook() && t.leave(home, 0.6)
	}, stay: walking, end: halts}
}

func (x *Brute) load(_ *Entities, _ *entity.Entity, c *nbt.Compound) {
	x.netherExile.load(c)
	brain, _ := c.Compound("Brain")
	memories, _ := brain.Compound("memories")
	home, _ := memories.Compound(bruteHome)
	at, _ := home.Compound("value")
	x.Home, _ = readSpot(at)
}

func (x *Brute) save(_ *Entities, c *nbt.Compound) {
	x.netherExile.save(c)
	if x.Home.Dim == "" {
		return
	}
	brain, _ := c.Compound("Brain")
	if brain == nil {
		brain = nbt.NewCompound()
	}
	memories, _ := brain.Compound("memories")
	if memories == nil {
		memories = nbt.NewCompound()
	}
	c.Put("Brain", brain.Put("memories", memories))
	at := x.Home.Pos
	memories.Put(bruteHome, nbt.NewCompound().Put("value", nbt.NewCompound().Put("dimension", string(x.Home.Dim)).Put("pos", []int32{at.X, at.Y, at.Z})))
}

func (x *Brute) show(s *Entities, e *entity.Entity) { x.showOf(s, e, "AbstractPiglin") }
