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
	bruteNear   = 2  // blocks from its home, along the axes, that are near enough
	bruteStrays = 5  // one of so many walks from farther away does not lead home
	bruteRests  = 24 // one of so many tries to walk on
	bruteHurry  = 2  // one of so many times it turns back as soon as it stands
	bruteGrowls = 80 // one of so many ticks in which it is after somebody

	bruteHome         = "minecraft:home"
	bruteAxe  key.Key = "minecraft:golden_axe"
)

// Brute is what only piglin brutes have.
type Brute struct {
	netherExile
	netherBrain
	piglinGrudge
	wither entity.ID // the closest of those that it always hates
	stood  bool      // since its last walk
	Home   Spot      // where nature has put it, without a dimension for others
}

func brutes(lore *netherLore) *species {
	k := monster("piglin_brute", netherTold(), []goal{opensDoors(0), netherClosesIn(4, piglinPause, nil), bruteRoams(7), netherWatches(8, true)})
	k.costs[path.WoodenDoor], k.costs[path.Fire] = 0, -1
	k.worth = bruteWorth
	k.nature = func() nature { return &Brute{} }
	k.act = func(t *thought) {
		x := t.m.Nature.(*Brute)
		x.strays(t, "minecraft:zombified_piglin")
		x.ticks = max(x.ticks-1, 0)
		t.gathers(bruteTakes)
		if t.netherChanges(); t.m.mind.target != 0 && t.m.mind.dice.below(bruteGrowls) == 0 {
			t.plan(deed{do: callsOut, name: busyFighting})
		}
	}
	k.hooks = hooks{
		stays: func(*Mob) bool { return true }, wounded: bruteWounded, wilful: true, choosy: true,
		born: func(_ *Entities, e *entity.Entity, m *Mob, b *birth) {
			piglinTakes(e)
			m.Nature.(*Brute).Home = Spot{b.level.Dim.Key, blockAt(e.Body.Pos)}
		},
		picks:  func(t *thought) { brutePicks(t, lore) },
		sound:  netherVoice("piglin_brute", bruteMood, "ambient", "angry", "hurt", "death", "converted_to_zombified"),
		fooled: piglinHead,
	}
	return k
}

// brutePicks chooses whom a brute hunts: who has made it angry, then players, then withers. It goes by what it saw in its last look.
func brutePicks(t *thought, lore *netherLore) {
	x := t.m.Nature.(*Brute)
	around, apart := x.wakes(t)
	if around {
		x.knows, x.near = true, idOf(t.netherPlayer(nil))
	}
	if apart && x.began {
		x.wither = idOf(t.netherBeing(&lore.withers, t.sight(), t.fair))
	}
	x.hunts(t, bruteFinds, func(t *thought) bool {
		o, _ := bruteFinds(t)
		return o != nil && o.ID == t.m.mind.target
	})
}

func bruteFinds(t *thought) (*entity.Entity, Aim) {
	x := t.m.Nature.(*Brute)
	if o := x.foe(t); o != nil {
		return o, x.why
	}
	if o := t.known(x.near); o != nil {
		return o, AtPlayer
	}
	if o := t.known(x.wither); o != nil {
		return o, AtPrey
	}
	return nil, ""
}

func (x *Brute) does(m *Mob) key.Key { return netherFights(m) }

// bruteMood is what a brute calls now and then. While it is after somebody it growls at times of its own.
func bruteMood(m *Mob) string {
	if m.mind.target != 0 {
		return ""
	}
	return "ambient"
}

func bruteTakes(t *thought, st item.Stack) bool {
	may, _ := t.e.Extra.Bool(mayGather)
	return may && t.w.s.isItem(st, bruteAxe) && t.w.s.outdoes(t.m, MainHand, st)
}

func bruteWounded(s *Entities, e *entity.Entity, m *Mob, h *Hit) {
	if by := h.By; by != nil && by != e && alive(by) && LivingOf(by) != nil && !s.isPiglin(by) {
		s.piglinProvoked(e, m, by)
	}
}

// bruteRoams is netherRoams for one that often turns back to its home.
func bruteRoams(rank int8) goal {
	g := netherRoams(rank, 0.6)
	g.begin = func(t *thought) bool {
		x, dice, rests := t.m.Nature.(*Brute), &t.m.mind.dice, int32(bruteRests)
		if !x.stood {
			x.stood, rests = true, bruteHurry
		}
		home, here := x.Home.Pos, blockAt(t.b.Pos)
		if x.Home.Dim != t.w.room.Dim.Key || abs(home.X-here.X)+abs(home.Y-here.Y)+abs(home.Z-here.Z) <= bruteNear || dice.below(bruteStrays) == 0 {
			if dice.below(bruteRests) != 0 {
				return false
			}
			if o := t.netherMate(); o != nil && dice.below(2) == 0 && t.mayLook() {
				return t.netherSetsOut(o.Body.Pos, 0.6, netherJoins)
			}
			return t.netherAmbles(0.6)
		}
		return dice.below(rests) == 0 && t.mayLook() && t.netherSetsOut(middle(home), 0.6, bruteNear)
	}
	g.end = func(t *thought) {
		t.m.Nature.(*Brute).stood = false
		t.halt()
	}
	return g
}

func (x *Brute) load(_ *Entities, e *entity.Entity, c *nbt.Compound) {
	x.netherExile.load(c)
	x.piglinGrudge.load(c)
	piglinTakes(e)
	at, _ := farmMemory(c, bruteHome).Compound("value")
	x.Home, _ = readSpot(at)
}

func (x *Brute) save(_ *Entities, c *nbt.Compound) {
	x.netherExile.save(c)
	x.piglinGrudge.save(c)
	if x.Home.Dim == "" {
		return
	}
	at := x.Home.Pos
	farmRemembers(c, bruteHome, nbt.NewCompound().Put("value", nbt.NewCompound().Put("dimension", string(x.Home.Dim)).Put("pos", []int32{at.X, at.Y, at.Z})))
}

func (x *Brute) rereads(_ *Entities, fresh nature) {
	f := fresh.(*Brute)
	x.piglinGrudge.takes(&f.piglinGrudge)
	x.netherExile, x.Home = f.netherExile, f.Home
}

func (x *Brute) show(s *Entities, e *entity.Entity) { x.showOf(s, e, "AbstractPiglin") }
