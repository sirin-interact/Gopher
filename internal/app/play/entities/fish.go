package entities

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	codSchool      = 9 // most of them together
	salmonSchool   = 7
	tropicalSchool = 7
	codFlock       = 8 // most of them that appear at once
	salmonFlock    = 5
	tropicalFlock  = 8

	schoolLooks = 200  // ticks between two looks for a leader, on average
	schoolSide  = 8.0  // blocks around in which one is looked for
	schoolLoses = 11.0 // blocks from which on a fish gives its leader up
	schoolClose = 2.0
	schoolHop   = 0.4  // blocks per tick, up
	schoolFlop  = 0.05 // and to each side
	schoolFear  = 8.0
	schoolRiver = 0.02 // chance of a try in a river
)

// School is what fish have that swim together. Workers look at the leader and the mates of others, so that only deeds change them.
type School struct {
	Leader entity.ID // whom it follows, 0 for nobody
	Mates  int32     // that follow it

	seaStrokes
}

type schooling interface{ school() *School }

func (x *School) school() *School { return x }

func (*School) load(*Entities, *entity.Entity, *nbt.Compound) {}

func (*School) save(*Entities, *nbt.Compound) {}

func (*School) show(*Entities, *entity.Entity) {}

func schoolIn(m *Mob) *School {
	if x, ok := m.Nature.(schooling); ok {
		return x.school()
	}
	return nil
}

// schoolFish is a fish of any kind. Those that swim together get a goal more.
func schoolFish(voice string, nature func() nature) *species {
	return &species{
		goals: []goal{panics(0, 1.25), shunsPlayers(2, schoolFear, 1.6, 1.4, nil), stroll(4, 1)}, costs: path.Wet, voice: voice, loud: 1, calls: 120, worth: 1,
		act: schoolActs, nature: nature,
		hooks: hooks{
			roams: swims, cruise: 0.1, airs: dries, moves: seaMoves(seaTurn), spawns: schoolAppears(false),
		},
	}
}

func schoolsOf(most, flock int32, k *species) *species {
	k.goals, k.flock = slices.Insert(k.goals, 2, schoolSwims(3, most)), flock
	return k
}

func cods() *species {
	return schoolsOf(codSchool, codFlock, schoolFish("cod", func() nature { return &School{} }))
}

// schoolAppears is the rule for places of fish, which are rare in rivers. Some kinds appear at any height in some biomes.
func schoolAppears(anywhere bool) func(*worker, dice, geom.BlockPos) bool {
	return func(w *worker, d dice, at geom.BlockPos) bool {
		biome := w.room.Biome(at)
		if w.s.data.Tagged(biomes, "minecraft:reduce_water_ambient_spawns", biome) && d.share() >= schoolRiver {
			return false
		}
		return w.seaDeep(at) && (at.Y >= seaBottom && at.Y <= seaTop || anywhere && w.s.data.Tagged(biomes, "minecraft:allows_tropical_fish_spawns_at_any_height", biome))
	}
}

func (t *thought) schoolFlops() {
	if t.seaFlops(schoolFlop, schoolHop) {
		t.plan(deed{do: seaCalls, name: "flop"})
	}
}

func schoolActs(t *thought) {
	x := schoolIn(t.m)
	t.schoolFlops()
	x.swims(t, "minecraft:entity.fish.swim", seaSplash)
	if x.Mates > 0 && (t.e.Age+int32(t.e.ID))%schoolLooks == 0 {
		t.plan(deed{do: schoolCounts})
	}
}

// schoolSwims keeps a fish with its leader. Without one it looks for a school that has room for it.
func schoolSwims(rank int8, most int32) goal {
	follows := func(t *thought) bool { return t.schoolLeader() != nil }
	return goal{name: "schoolable_fish_follow_flock_leader", rank: rank, uses: walks, begin: func(t *thought) bool {
		x := schoolIn(t.m)
		if x.Leader != 0 {
			return follows(t)
		}
		if x.Mates > 0 || t.m.mind.dice.below(schoolLooks/2) != 0 {
			return false
		}
		o := t.closest(schoolSide, schoolSide, func(o *entity.Entity, m *Mob) bool {
			if o.Type != t.e.Type {
				return false
			}
			y := schoolIn(m)
			return y.Leader == 0 && y.Mates < most-1
		})
		if o != nil {
			t.plan(deed{do: schoolJoins, other: o.ID, n: float32(most)})
		}
		return false
	}, stay: follows, run: func(t *thought) {
		o, _ := t.mob(schoolIn(t.m).Leader)
		if o == nil {
			return
		}
		if between(o.Body.Pos, t.b.Pos) > schoolClose*schoolClose {
			t.chase(o, 1, 1)
		} else {
			t.halt()
		}
	}, end: halts}
}

// schoolLeader returns whom a fish follows. It leaves the school when that one is gone or too far away.
func (t *thought) schoolLeader() *entity.Entity {
	x := schoolIn(t.m)
	if x.Leader == 0 {
		return nil
	}
	o, _ := t.mob(x.Leader)
	if o == nil || between(o.Body.Pos, t.b.Pos) > schoolLoses*schoolLoses {
		t.plan(deed{do: schoolLeaves})
		return nil
	}
	return o
}

func schoolLeaves(_ *Entities, _ *entity.Entity, m *Mob, _ *deed) { schoolIn(m).Leader = 0 }

func schoolCounts(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	x := schoolIn(m)
	x.Mates = 0
	s.roomOf(e).ents.InBox(entity.Grow(e.Body.Box(), schoolLoses, schoolLoses, schoolLoses), func(o *entity.Entity) bool {
		if y, ok := o.Logic.(*Mob); ok && o.Type == e.Type && !y.Dead() && schoolIn(y).Leader == e.ID {
			x.Mates++
		}
		return true
	})
}

func schoolJoins(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	o := s.roomOf(e).ents.ByID(d.other)
	if !alive(o) {
		return
	}
	y, ok := o.Logic.(*Mob)
	if !ok || y.Dead() || schoolIn(y).Leader != 0 || schoolIn(m).Mates > 0 {
		return
	}
	if schoolCounts(s, o, y, d); schoolIn(y).Mates < int32(d.n)-1 {
		schoolIn(m).Leader = o.ID
		schoolIn(y).Mates++
	}
}

// --- salmon -------------------------------------------------------------------------------------------------------------

// Salmon is what only salmon have.
type Salmon struct {
	School
	Size int32 // index into salmonSizes
}

var salmonSizes = [...]struct {
	name  string
	scale float32
}{{"small", 0.5}, {"medium", 1}, {"large", 1.5}}

const salmonUsual = 1

func (x *Salmon) read(name string) {
	x.Size = salmonUsual
	for i := range salmonSizes {
		if salmonSizes[i].name == name {
			x.Size = int32(i)
		}
	}
}

func (x *Salmon) load(_ *Entities, _ *entity.Entity, c *nbt.Compound) {
	name, _ := c.String("type")
	x.read(name)
}

func (x *Salmon) save(_ *Entities, c *nbt.Compound) { c.Put("type", salmonSizes[x.Size].name) }

func (x *Salmon) show(s *Entities, e *entity.Entity) { s.mark(e, "Salmon", "DATA_TYPE", x.Size) }

func salmons() *species {
	k := schoolsOf(salmonSchool, salmonFlock, schoolFish("salmon", func() nature { return &Salmon{Size: salmonUsual} }))
	k.scale = func(m *Mob) float32 { return salmonSizes[m.Nature.(*Salmon).Size].scale }
	k.born = func(s *Entities, e *entity.Entity, m *Mob, _ *birth) {
		m.Nature.load(s, e, e.Extra)
		s.resize(e, m)
	}
	return k
}

// --- tropical fish ------------------------------------------------------------------------------------------------------

// TropicalFish is what only tropical fish have.
type TropicalFish struct {
	School
	Variant int32 // number of the pattern, then the colors of the body and of the pattern
}

// tropicalPatterns are the numbers of the patterns. An odd one is for the large shape.
var tropicalPatterns = [...]struct {
	name   string
	number int32
}{
	{"kob", 0}, {"flopper", 1}, {"sunstreak", 256}, {"stripey", 257}, {"snooper", 512}, {"glitter", 513}, {"dasher", 768}, {"blockfish", 769},
	{"brinely", 1024}, {"betty", 1025}, {"spotty", 1280}, {"clayfish", 1281},
}

// tropicalUsual are the varieties that schools have.
var tropicalUsual = [...]int32{
	65536, 459008, 917504, 918273, 918529, 16778497, 50660352, 50726144, 67108865, 67110144, 67371009, 67699456, 67764993, 101253888, 117441025, 117441793,
	117506305, 117899265, 118161664, 185008129, 234882305, 235340288,
}

const (
	tropicalOdds    = 0.9 // share of fish with a usual variety
	tropicalColors  = 16
	tropicalBody    = 16 // bits below the color of the body, and below that of the pattern
	tropicalPattern = 24
)

func (x *TropicalFish) load(_ *Entities, _ *entity.Entity, c *nbt.Compound) {
	x.Variant = number(c, "Variant", 0)
}

func (x *TropicalFish) save(_ *Entities, c *nbt.Compound) { c.Put("Variant", x.Variant) }

func (x *TropicalFish) show(s *Entities, e *entity.Entity) {
	s.mark(e, "TropicalFish", "DATA_ID_TYPE_VARIANT", x.Variant)
}

// shoal is what those have in common who appear together.
type shoal struct {
	lot     float64 // that they have drawn
	variety int32   // of tropical fish
	settled bool    // whether they have one yet
}

// tropicalVariety draws the variety of a new fish. The rest of a school looks like the first of them with a usual one.
func (s *Entities) tropicalVariety(school *shoal) int32 {
	if school.settled {
		return school.variety
	}
	if s.rand.Float64() < tropicalOdds {
		school.variety, school.settled = tropicalUsual[s.rand.IntN(len(tropicalUsual))], true
		return school.variety
	}
	return tropicalPatterns[s.rand.IntN(len(tropicalPatterns))].number | s.rand.Int32N(tropicalColors)<<tropicalBody | s.rand.Int32N(tropicalColors)<<tropicalPattern
}

func tropicals() *species {
	k := schoolsOf(tropicalSchool, tropicalFlock, schoolFish("tropical_fish", func() nature { return &TropicalFish{} }))
	k.spawns = schoolAppears(true)
	k.born = func(s *Entities, _ *entity.Entity, m *Mob, b *birth) {
		school := &shoal{}
		if b.lot != alone {
			if school = &s.shoal; school.lot != b.lot {
				*school = shoal{lot: b.lot}
			}
		}
		m.Nature.(*TropicalFish).Variant = s.tropicalVariety(school)
	}
	return k
}
