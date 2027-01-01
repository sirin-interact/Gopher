package entities

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	codSchool      = 9 // most of them together
	salmonSchool   = 7
	tropicalSchool = 7
	codFlock       = 8 // most of them that appear at once
	salmonFlock    = 5
	tropicalFlock  = 8

	schoolLooks = 200  // least ticks between two looks for mates. A leader counts its own that often
	schoolLater = 20   // and less than that many more
	schoolSide  = 8.0  // blocks around in which one is looked for
	schoolLoses = 11.0 // blocks from which on a fish gives its leader up
	schoolRenew = 10   // ticks between two ways to the leader
	schoolHop   = 0.4  // blocks per tick, up
	schoolFlop  = 0.05 // and to each side
	schoolFear  = 8.0
	schoolRiver = 0.02 // chance of a try in a river

	schoolStrolls = 20   // one of so many checks starts a swim
	schoolPush    = 0.01 // blocks per tick along the ground, for each point of its pace
	schoolCruise  = 0.1  // and what comes of it after a while
)

// School is what fish have that swim together. Workers look at the leader and the mates of others, so that only deeds change them.
type School struct {
	Leader entity.ID // whom it follows, 0 for nobody
	Mates  int32     // that follow it
	looks  int32     // age at which it looks for mates, 0 before it has thought
	renews int32     // age at which it looks for a new way to its leader

	seaDips
	fins
}

type schooling interface{ school() *School }

func (x *School) school() *School { return x }

func (*School) load(*Entities, *entity.Entity, *nbt.Compound) {}

func (*School) save(*Entities, *nbt.Compound) {}

func (*School) show(*Entities, *entity.Entity) {}
func (*School) rereads(*Entities, nature)      {}

func schoolIn(m *Mob) *School {
	if x, ok := m.Nature.(schooling); ok {
		return x.school()
	}
	return nil
}

// schoolFish is a fish of any kind. Those that swim together get a goal more.
func schoolFish(voice string, nature func() nature) *species {
	return &species{
		goals: []goal{panics(0, 1.25), shunsPlayers(2, schoolFear, 1.6, 1.4, nil), strolls(4, 1, schoolStrolls)}, costs: path.Wet, voice: voice, loud: 1, calls: 120, worth: 1,
		act: schoolActs, nature: nature,
		hooks: hooks{
			roams: swims, cruise: schoolCruise, strict: true, tires: true, airs: dries, moves: schoolMoves, spawns: schoolAppears(false),
			strokes: func(*Mob) key.Key { return "minecraft:entity.fish.swim" },
		},
	}
}

// schoolMoves lets a fish swim. It rises a little while it rests, and lies still on land.
func schoolMoves(t *thought, g gait) bool {
	if t.m.Dead() {
		t.schoolFlops()
	}
	if !t.free() {
		return t.stride(gait{}, &t.drift)
	}
	lift := t.buoyed()
	t.b.Vel.Y += lift
	schoolIn(t.m).push(t, g, schoolPush)
	return t.seaGlides(lift)
}

func schoolsOf(most, flock int32, k *species) *species {
	k.goals, k.flock, k.school = slices.Insert(k.goals, 2, schoolSwims(3, most)), flock, most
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
		return w.seaDeep(at) && (w.seaUsual(at) || anywhere && w.s.data.Tagged(biomes, "minecraft:allows_tropical_fish_spawns_at_any_height", biome))
	}
}

func (t *thought) schoolFlops() {
	if t.m.ground.Y && t.seaFlops(schoolFlop, schoolHop) {
		t.plan(deed{do: callsOut, name: "flop"})
	}
}

func schoolActs(t *thought) {
	x := schoolIn(t.m)
	t.schoolFlops()
	x.dips(t, seaSplash)
	if x.Mates > 0 && (t.e.Age+int32(t.e.ID))%schoolLooks == 0 {
		t.plan(deed{do: schoolCounts})
	}
}

// schoolSwims keeps a fish with its leader. One without looks around now and then, and all that are near and alone then follow the same one.
func schoolSwims(rank int8, most int32) goal {
	follows := func(t *thought) bool { return t.schoolLeader() != nil }
	return goal{name: "schoolable_fish_follow_flock_leader", rank: rank, uses: walks, begin: func(t *thought) bool {
		x := schoolIn(t.m)
		if x.Leader != 0 {
			return follows(t)
		}
		if at := x.looks; x.Mates == 0 && t.e.Age >= at {
			x.looks = t.e.Age + schoolLooks + t.m.mind.dice.below(schoolLater)
			if at != 0 {
				t.plan(deed{do: schoolGathers, n: float32(most)})
			}
		}
		return false
	}, stay: follows, run: func(t *thought) {
		o, _ := t.mob(schoolIn(t.m).Leader)
		if o == nil {
			return
		}
		if x := schoolIn(t.m); t.e.Age >= x.renews && t.mayLook() {
			x.renews = t.e.Age + schoolRenew
			t.walk(o.Body.Pos, 1, 1)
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
		if y := fishIn(o); y != nil && !LivingOf(o).Dead() && y.Leader == e.ID {
			x.Mates++
		}
		return true
	})
}

// schoolGathers makes a school of all fish around that have none. They join one that has room, or else follow the one that looks.
func schoolGathers(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	if schoolIn(m).Leader != 0 { // since it has planned this
		return
	}
	leader, room := e, int32(d.n)-1
	var mates []*School
	s.roomOf(e).ents.InBox(entity.Grow(e.Body.Box(), schoolSide, schoolSide, schoolSide), func(o *entity.Entity) bool {
		y, ok := o.Logic.(*Mob)
		if !ok || o.Type != e.Type || y.Dead() || schoolIn(y).Leader != 0 {
			return true
		}
		if x := schoolIn(y); x.Mates == 0 {
			mates = append(mates, x)
		} else if left := int32(d.n) - 1 - x.Mates; o == e || left > 0 && leader == e {
			leader, room = o, left
		}
		return true
	})
	x := schoolIn(leader.Logic.(*Mob))
	for _, y := range mates {
		if y != x && room > 0 {
			y.Leader = leader.ID
			x.Mates++
			room--
		}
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

func (x *Salmon) rereads(_ *Entities, fresh nature) { x.Size = fresh.(*Salmon).Size }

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

func (x *TropicalFish) rereads(_ *Entities, fresh nature) { x.Variant = fresh.(*TropicalFish).Variant }

func (x *TropicalFish) show(s *Entities, e *entity.Entity) {
	s.mark(e, "TropicalFish", "DATA_ID_TYPE_VARIANT", x.Variant)
}

// shoal is what those have in common who appear together.
type shoal struct {
	lot     float64 // that they have drawn
	variety int32   // of tropical fish, or the color of horses
	settled bool    // whether they have one yet
	size    int32   // those who have appeared so far
}

// shoalOf returns what a being has in common with those who appear together with it.
func (s *Entities) shoalOf(b *birth) *shoal {
	if b.lot == alone {
		return &shoal{}
	}
	if s.shoal.lot != b.lot {
		s.shoal = shoal{lot: b.lot}
	}
	return &s.shoal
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
		m.Nature.(*TropicalFish).Variant = s.tropicalVariety(s.shoalOf(b))
	}
	return k
}
