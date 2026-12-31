package entities

import (
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Cat is what only cats have.
type Cat struct {
	Pet
	stalker

	spot  geom.BlockPos // the block it wants to sit on
	seeks int32         // looks until it asks for one again
	tries int32         // ticks that it has not been on it, less those that it has
	lasts int32         // ticks on it, at most
	there bool          // on it
	pose  catPose
	posed catPose // that others see
	seat          // on a block, as others see it
	abed  int32   // ticks that it has been with its sleeping owner
	slept bool    // its owner beside it
}

// catPose is how a cat rests beside its owner.
type catPose uint8

const (
	catStands  catPose = iota
	catNestles         // before it lies down beside its owner
	catLies
)

const (
	catOdds       = 3   // one of so many fish tames
	catMeal       = 1   // health for each point of nutrition
	catSeek       = 8   // blocks to what it sits on
	catSeekLeast  = 100 // looks until it asks for a seat again, which come every other tick
	catSeekMore   = 100
	catSitsLeast  = 1200
	catSitsMore   = 1200
	catTires      = 1200 // ticks to get there
	catLooksAgain = 40
	catArrives    = 1 // blocks to the middle of the space over its seat
	catBegPause   = 100
	catPurrPause  = 5
	catPurreows   = 4   // one of so many calls
	catPurrLoud   = 0.6 // volume beside its owner
	catPurrVaries = 0.4

	catDyes key.Key = "minecraft:cat_collar_dyes"
)

func newCat(f *petFinds) *species {
	return &species{
		goals: []goal{
			staysAfloat(0), petStaysDown(), petPanics(1, 1.5), petSits(2), catGoesToBed(2), petWhen(stalkLured(3, petStray), petStray),
			shunsPlayers(4, stalkAwe, stalkUsual, stalkFast, func(t *thought, _ *Player) bool { return petStray(t) }),
			petFollows(5, 1, 5, 10), catSitsOnBlocks(6), leapsAt(7, stalkHop), stalkPrey(8), breeds(9, stalkUsual), stroll(10, stalkUsual), watches(11, 10),
		},
		hunts: []goal{onlyWhen(petStray, huntsAny(2, huntOdds, &f.catPrey, f.stalkNear))},
		costs: path.Plain, act: catLives, voice: "cat", loud: 1, calls: 120, worth: 1, diet: "minecraft:cat_food", grazes: true, breeds: true,
		nature: func() nature { return &Cat{Pet: Pet{Collar: petRed, finds: f}} },
		hooks:  hooks{spares: sparesOwn, uses: catUses, bears: catBears, wounded: catWounded, pairs: catPairs, sound: catSound, even: true},
	}
}

func (x *Cat) takesOver(s *Entities, was nature) {
	x.Pet.takesOver(s, was)
	x.stalker.takesOver(s, was)
	if old, ok := was.(*Cat); ok {
		x.spot, x.seeks, x.tries, x.lasts, x.there = old.spot, old.seeks, old.tries, old.lasts, old.there
		x.pose, x.seat, x.abed, x.slept = old.pose, old.seat, old.abed, old.slept
	}
}

func (x *Cat) load(_ *Entities, _ *entity.Entity, c *nbt.Compound) { x.Pet.load(c) }

func (x *Cat) save(_ *Entities, c *nbt.Compound) { x.Pet.save(c) }

func (x *Cat) show(s *Entities, e *entity.Entity) {
	x.voice = petVoiceOf(e, x.finds.catVoices)
	x.Pet.show(s, e, x.seat.sits)
	s.mark(e, "Cat", "DATA_COLLAR_COLOR", int32(x.Collar))
	s.mark(e, "Cat", "IS_LYING", x.pose == catLies)
	s.mark(e, "Cat", "RELAX_STATE_ONE", x.pose == catNestles)
	x.posed = x.pose
}

func catSound(m *Mob, sound string) (key.Key, float32, float32) {
	x := m.Nature.(*Cat)
	switch {
	case sound != "ambient":
	case !x.owned():
		sound = "stray_ambient"
	case m.Love > 0:
		sound = "purr"
	case m.mind.dice.below(catPurreows) == 0:
		sound = "purreow"
	}
	return x.voice.of(m, sound), 1, 1
}

// catPairs reports whether two cats can have kittens: one of them at least has to stand.
func catPairs(a, b *entity.Entity) bool {
	m, ok := b.Logic.(*Mob)
	if !ok || a.Type != b.Type {
		return false
	}
	one, two := petOf(a.Logic.(*Mob)), petOf(m)
	return one.owned() && two.owned() && !(one.Sits && two.Sits)
}

func catBears(s *Entities, child, a, b *entity.Entity) {
	one, two := petOf(a.Logic.(*Mob)), petOf(b.Logic.(*Mob))
	heir := one
	if one.Sits || !two.Sits && s.rand.IntN(2) == 0 {
		heir = two
	}
	s.petBears(child, heir, one, two)
}

// catWounded lets a cat run, but it keeps its order to sit.
func catWounded(_ *Entities, e *entity.Entity, m *Mob, h *Hit) {
	petOf(m).suffers(e, m, h)
}

// CatOn reports whether a cat sits on a block, which keeps a chest shut.
func (s *Entities) CatOn(l *tick.Level, at geom.BlockPos) (found bool) {
	low := geom.Vec3{X: float64(at.X), Y: float64(at.Y) + 1, Z: float64(at.Z)}
	l.Ents.InBox(geom.AABB{Min: low, Max: plus(low, geom.Vec3{X: 1, Y: 1, Z: 1})}, func(e *entity.Entity) bool {
		if m, ok := e.Logic.(*Mob); ok && !m.Dead() {
			x, cat := m.Nature.(*Cat)
			found = cat && x.shown&sitting != 0
		}
		return !found
	})
	return found
}

// --- in every tick ------------------------------------------------------------------------------------------------------

func catLives(t *thought) {
	x := t.m.Nature.(*Cat)
	petHeeds(t)
	stalkMoves(t)
	x.waits(t)
	if x.pose != x.posed || x.there != x.seat.wants {
		t.plan(deed{do: catShows})
	}
	beat := t.e.Age + int32(t.e.ID)
	if x.lured && beat%catBegPause == 0 {
		t.plan(deed{do: catSays, name: "beg_for_food", n: 1})
	}
	if x.abed > 0 && t.e.Age%catPurrPause == 0 {
		t.plan(deed{do: catSays, name: "purr", n: float32(catPurrLoud + catPurrVaries*(t.m.mind.dice.share()-t.m.mind.dice.share()))})
	}
	if !x.owned() {
		petStrays(t)
	}
}

// catShows shows how a cat rests. One that sits on a block and is told to sit, or may not get up, sits like any other from then on.
func catShows(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	x := m.Nature.(*Cat)
	if x.sits && (x.Sits || x.alone) {
		x.down, x.seat = true, seat{}
	}
	s.settles(e, m, x.there)
	if x = e.Logic.(*Mob).Nature.(*Cat); x.refused() {
		x.stays()
		x.seat = seat{}
	}
}

// catSays makes a sound at its own pitch.
func catSays(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	if name := petOf(m).voice.of(m, string(d.name)); name != "" {
		s.play(e, name, d.n, 1, true)
	}
}

// catSeats returns the states that cats sit on: chests, burning furnaces and the feet of beds.
func (s *Entities) catSeats() []registry.State {
	const named key.Key = "minecraft:cats_can_sit_on"
	tags := s.data.TagsOf(blocks)
	_, known := tags[named]
	list := s.statesOf(func(b *registry.Block, id registry.ID) bool {
		if known {
			return contains(tags[named], id)
		}
		return b.Key == "minecraft:chest" || b.Key == "minecraft:furnace" || contains(tags["minecraft:beds"], id)
	})
	fit := list[:0]
	for _, v := range list {
		b := s.data.BlockOf(v)
		lit, burns := b.Value(v, "lit")
		half, _ := b.Value(v, "part")
		if (!burns || lit == "true") && half != "head" {
			fit = append(fit, v)
		}
	}
	return fit
}

// catSitsOnBlocks takes a tame cat to a block that it likes, where it stays for a while.
func catSitsOnBlocks(rank int8) goal {
	fits := func(t *thought, at geom.BlockPos) bool {
		state, _ := t.w.room.Blocks.Get(at)
		above, _ := t.w.room.Blocks.Get(geom.BlockPos{X: at.X, Y: at.Y + 1, Z: at.Z})
		return isOne(t.m.Nature.(*Cat).finds.perches, state) && t.w.s.data.States[above].Flags&registry.Air != 0
	}
	return goal{name: "cat_sit_on_block", rank: rank, uses: walks | jumps, each: true, begin: func(t *thought) bool {
		x, dice := t.m.Nature.(*Cat), &t.m.mind.dice
		if !x.owned() || x.Sits {
			return false
		}
		if x.seeks--; x.seeks > 0 || !t.mayLook() {
			return false
		}
		x.seeks = catSeekLeast + dice.below(catSeekMore)
		here := blockAt(t.b.Pos)
		at, ok := t.seekFrom(here, catSeek, 1, x.finds.perches, func(p geom.BlockPos) bool {
			dx, dz := p.X-here.X, p.Z-here.Z
			return p.Y <= here.Y && dx*dx+dz*dz < catSeek*catSeek && fits(t, p)
		})
		if !ok {
			return false
		}
		x.spot, x.tries, x.lasts = at, 0, catSitsLeast+dice.below(catSitsMore+dice.below(catSitsMore))
		t.climbsOnto(at, stalkUsual)
		return true
	}, stay: func(t *thought) bool {
		x := t.m.Nature.(*Cat)
		return x.owned() && !x.Sits && x.tries > -x.lasts && x.tries < catTires && fits(t, x.spot)
	}, run: func(t *thought) {
		x, top := t.m.Nature.(*Cat), middle(t.m.Nature.(*Cat).spot)
		if top.Y += 1.5; petNear(t.b.Pos, top, catArrives) {
			x.there = true
			x.tries--
			return
		}
		x.there = false
		if x.tries++; x.tries%catLooksAgain == 0 && t.mayLook() {
			t.climbsOnto(x.spot, stalkUsual)
		}
	}, end: func(t *thought) {
		t.m.Nature.(*Cat).there = false
		t.halt()
	}}
}

// climbsOnto looks for a way to the top of a block.
func (t *thought) climbsOnto(at geom.BlockPos, pace float64) {
	at.Y++
	t.walk(middle(at), pace, 1)
}

// --- what players do with it --------------------------------------------------------------------------------------------

func catUses(s *Entities, c *click) (done, swings bool) {
	x := c.m.Nature.(*Cat)
	eats := c.m.kind.eats(c.st)
	switch {
	case s.ownEgg(c):
		return false, false
	case !x.owned():
		if !eats {
			return false, false
		}
		if s.munches(c.e, c.m); s.tame(c, catOdds) {
			x = c.m.Nature.(*Cat)
			x.Sits = true
			x.show(s, c.e)
		}
		return true, true
	case x.Owner != c.p.UUID:
		return eats, s.petFeeds(c)
	case s.petDyes(c, catDyes), s.petHeals(c, catMeal), s.petFeeds(c):
		return true, true
	}
	return s.petToggles(c, catDyes)
}
