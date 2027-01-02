package entities

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

const (
	cubeLarge = 4 // size of the largest that appear by themselves, who all need room for one

	magmaBite   = 2 // damage beyond its size
	magmaHigher = 0.1
	magmaRise   = float64(float32(0.22))
	magmaFaster = float64(float32(0.05))
)

func altersSlime(k *species) {
	k.hunts = append(k.hunts, hunts(3, "IronGolem", nil))
	k.uses, k.hit, k.moved = cubeEgg, cubeBites, slimeMoved
}

// cubeEgg keeps its own egg from making a baby of one that divides instead.
func cubeEgg(s *Entities, c *click) (done, swings bool) {
	return s.ownEgg(c), false
}

func cubeBites(s *Entities, e *entity.Entity, _ *Mob, _ *entity.Entity) {
	s.play(e, "minecraft:entity.slime.attack", 1, s.voice(), true)
}

func newMagmaCube(slime *species) *species {
	k := slime.like("magma_cube")
	k.cube = &cube{pause: 4, stings: true, higher: magmaHigher, grows: func(s *Entities, m *Mob, size int32) {
		m.SetBase(s.known.attackDamage, float64(size)+magmaBite)
	}}
	k.sound, k.moves = magmaSounds, magmaMoves
	k.spawns = func(w *worker, _ dice, at geom.BlockPos) bool {
		return w.cubeFits("minecraft:magma_cube", at, cubeLarge)
	}
	return k
}

// jumpsAnew takes from a magma cube the base that older builds have given its jumps, because their greater force comes on top of it now.
func (s *Entities) jumpsAnew(m *Mob) {
	x, ok := m.Nature.(*Slime)
	if !ok || m.kind.cube == nil || m.kind.cube.higher == 0 {
		return
	}
	usual := m.plain(s.known.jumpStrength)
	if old := usual + float64(m.kind.cube.higher)*float64(x.Size); math.Abs(m.Base(s.known.jumpStrength)-old) < tiny {
		m.SetBase(s.known.jumpStrength, usual)
	}
}

// cagedSize returns the room that a being needs to come out of a cage. Cubes need that of a large one, whatever their size will be.
func (s *Entities) cagedSize(kind registry.ID) entity.Size {
	size := s.sizeOf(kind)
	switch s.data.Entities[kind].Class {
	case "Slime", "MagmaCube":
		return entity.Size{Width: size.Width * cubeLarge, Height: size.Height * cubeLarge}
	case "SulfurCube":
		return entity.Size{Width: size.Width * sulfurLarge, Height: size.Height * sulfurLarge}
	}
	return size
}

// cubeFits reports whether a cube of some size has room at a place that is dry.
func (w *worker) cubeFits(kind key.Key, at geom.BlockPos, size float32) bool {
	one := w.s.sizeOf(w.s.Types.ID(kind))
	box := entity.Size{Width: one.Width * size, Height: one.Height * size}.At(middle(at))
	return w.space.Free(box, entity.Stance{}) && !w.s.flooded(w.space, box)
}

func magmaSounds(m *Mob, sound string) (name key.Key, volume, pitch float32) {
	x := m.Nature.(*Slime)
	if x.Size == smallSlime && sound != "jump" {
		sound += "_small"
	}
	return key.Key("minecraft:entity.magma_cube." + sound), 0.4 * float32(x.Size), 1
}

// magmaMoves lets a magma cube move through lava as if it was air, and jump out of it.
func magmaMoves(t *thought, g gait) bool {
	lava := t.m.fluids.Lava
	if lava <= 0 {
		return t.stride(g, &t.drift)
	}
	if g.jump {
		t.b.Vel.Y = magmaRise + magmaFaster*float64(t.m.Nature.(*Slime).Size)
	}
	t.m.fluids.Lava = 0
	ok := t.stride(g, &t.drift)
	t.m.fluids.Lava = lava
	return ok
}

// SulfurCube is what only sulfur cubes have.
type SulfurCube struct {
	Wait   int32 // ticks until it takes blocks off the ground again
	Fuse   int32 // ticks until it explodes, -1 for never
	Bucket bool  // came out of one

	all   *sulfurTraits
	trait *sulfurTrait // of its block, nil without one
	block registry.ID  // item in it that it is fitted to
	size  int32        // one more than in files, at first as its age says
	young bool         // whether it was small for its age when it was asked last
	fixed int32        // the size that its health and speed are of, 0 while they are of none
	most  int32        // what its fuse began with
	quiet int32        // ticks until it sounds again when somebody pushes it

	hopper
	tempted bool
	lure    geom.Vec3
}

const (
	sulfurSmall = 1 // sizes
	sulfurLarge = 2
	sulfurMost  = 127

	sulfurSheds = 100 // ticks after shears in which it takes nothing
	sulfurSees  = 8   // blocks to each side in which it finds something on the ground
	sulfurParts = 2
	sulfurLoud  = 0.4 // of its voice, for each size

	sulfurMeals key.Key = "minecraft:sulfur_cube_swallowable"
)

func newSulfurCube(all *sulfurTraits) *species {
	k := &species{goals: []goal{
		habit("cube_mob_float", walks|jumps), habit("cube_mob_keep_on_jumping", walks|jumps), habit("cube_mob_random_direction", looks),
		habit("sulfur_cube_tempt", looks), habit("sulfur_cube_search_for_items", looks),
	}, voice: "sulfur_cube", loud: 1, diet: "minecraft:sulfur_cube_food", ever: sulfurHolds, undying: true, act: sulfurLives, heels: -1}
	k.nature = func() nature { return &SulfurCube{all: all, block: registry.None, Fuse: -1, size: sulfurLarge} }
	k.hooks = hooks{
		cube: &cube{}, gentle: true, uses: sulfurUses, shears: sulfurSheared, wards: sulfurWards, moves: sulfurRolls, moved: sulfurMoved, sound: sulfurVoice,
		wears: func(*Mob, uint8) bool { return false }, robed: robedNever, choosy: true,
		balks: func(_ *Entities, _ *entity.Entity, m *Mob) bool { return sulfurBlock(m) == registry.None },
		stays: func(m *Mob) bool { return m.Nature.(*SulfurCube).Bucket }, exempt: true,
		scale: func(m *Mob) float32 { return float32(m.Nature.(*SulfurCube).sized(m.Baby())) },
		grows: func(s *Entities, e *entity.Entity, m *Mob) { m.Nature.show(s, e) },
		pays: func(s *Entities, m *Mob) int32 {
			if m.Baby() {
				return 0
			}
			return 1 + s.rand.Int32N(2)
		},
		spawns: func(w *worker, _ dice, at geom.BlockPos) bool {
			return w.cubeFits("minecraft:sulfur_cube", at, sulfurLarge)
		},
	}
	return k
}

func (x *SulfurCube) load(s *Entities, e *entity.Entity, c *nbt.Compound) {
	m := e.Logic.(*Mob)
	x.size, x.young = min(max(number(c, "Size", 0), 0), sulfurMost-1)+1, m.Baby()
	x.rates(s, m) // the attributes in its data come after that
	x.Wait, x.Fuse = number(c, "pickup_timer", 0), max(number(c, "fuse", -1), -1)
	poured, _ := c.Bool(savedBucket)
	x.Bucket, _ = c.Bool("from_bucket")
	x.Bucket = x.Bucket || poured
	x.grounded, _ = c.Bool("wasOnGround")
	x.Homely, _ = c.Bool(savedHomely)
	x.most = x.Fuse
	x.fit(s, e, m)
}

func (x *SulfurCube) save(_ *Entities, c *nbt.Compound) {
	c.Put("Size", x.sized(number(c, "Age", 0) < 0)-1).PutBool("wasOnGround", x.grounded).Put("pickup_timer", x.Wait).Put("fuse", x.Fuse).PutBool("from_bucket", x.Bucket)
	x.settles(c)
}

// rereads leaves the block as it was, so that fit takes back what it did when the new data have another one.
func (x *SulfurCube) rereads(_ *Entities, fresh nature) {
	f := fresh.(*SulfurCube)
	if x.Fuse != f.Fuse {
		x.Fuse, x.most = f.Fuse, f.most
	}
	x.Wait, x.Bucket, x.grounded, x.Homely = f.Wait, f.Bucket, f.grounded, f.Homely
	x.size, x.young, x.fixed = f.size, f.young, f.fixed
}

func (x *SulfurCube) show(s *Entities, e *entity.Entity) {
	x.fit(s, e, e.Logic.(*Mob))
	e.SetInt(s.known.size, x.size)
	if x.Fuse < 0 {
		x.most = -1
	}
	s.mark(e, "SulfurCube", "MAX_FUSE", x.most)
	s.mark(e, "SulfurCube", "FROM_BUCKET", x.Bucket)
}

func (x *SulfurCube) detail(_, name string) any {
	if name == "size" {
		return x.size
	}
	return nil
}

// sized returns the size of a cube, which changes only when it grows up or gets young again.
func (x *SulfurCube) sized(young bool) int32 {
	switch {
	case x.young == young:
		return x.size
	case young:
		return sulfurSmall
	}
	return sulfurLarge
}

// fits reports whether a cube is what its age and its block ask for.
func (x *SulfurCube) fits(m *Mob) bool {
	return x.fixed == x.sized(m.Baby()) && x.block == sulfurBlock(m)
}

func sulfurBlock(m *Mob) registry.ID {
	if st := m.Gear[BodyArmor]; st.Count > 0 {
		return st.Item
	}
	return registry.None
}

// rates gives a cube the health and the speed of its size.
func (x *SulfurCube) rates(s *Entities, m *Mob) {
	x.fixed = x.size
	m.SetBase(s.known.maxHealth, float64(4*x.size))
	m.SetBase(s.known.speed, float64(float32(0.2)+float32(0.1)*float32(x.size)))
}

func (x *SulfurCube) fit(s *Entities, e *entity.Entity, m *Mob) {
	grown := x.young && !m.Baby()
	if x.size, x.young = x.sized(m.Baby()), m.Baby(); x.fixed != x.size {
		x.rates(s, m)
		if s.SetHealth(e, m.Health); grown {
			s.SetHealth(e, float32(m.Value(s.known.maxHealth)))
		}
		s.resize(e, m)
	}
	if x.block == sulfurBlock(m) {
		return
	}
	if x.trait != nil {
		for _, mod := range x.trait.mods {
			m.Unmodify(mod.id, mod.Key)
		}
	}
	x.block, x.trait = sulfurBlock(m), x.all.of(s.data, m.Gear[BodyArmor])
	if x.trait == nil || x.trait.fuse <= 0 {
		x.Fuse = -1
	}
	if x.trait != nil {
		for _, mod := range x.trait.mods {
			m.Modify(mod.id, mod.Modifier, true)
		}
	}
	m.dwell(x.block, x.habits())
}

// habits returns what it does by itself where it gets to.
func (x *SulfurCube) habits() (list []*loot.Habits) {
	if x.trait == nil {
		return nil
	}
	for _, h := range x.trait.habits {
		if h.Moves() {
			list = append(list, h)
		}
	}
	return list
}

func sulfurFits(s *Entities, e *entity.Entity, m *Mob, _ *deed) { m.Nature.(*SulfurCube).show(s, e) }

func sulfurVoice(m *Mob, sound string) (name key.Key, volume, pitch float32) {
	name, volume, pitch = "minecraft:entity.sulfur_cube.", sulfurLoud*sulfurLarge, 1
	if m.Baby() || sound == "eat" {
		name, volume = "minecraft:entity.small_sulfur_cube.", sulfurLoud
	}
	switch sound {
	case "eat":
		pitch = 1.5
	case "squish", "bounce":
		pitch = 1 / 0.8
	case "jump":
		if pitch = 0.8; m.Baby() {
			pitch = 1.4
		}
	}
	return name + key.Key(sound), volume, pitch
}

// sulfurHolds is what a sulfur cube does with its block, also without a will of its own.
func sulfurHolds(t *thought) {
	if x := t.m.Nature.(*SulfurCube); x.trait != nil {
		t.sulfurActs(x)
	}
}

// refills lets a sulfur cube take over a block that somebody else has put into it, before its effects are asked.
func (t *thought) refills() bool {
	x, ok := t.m.Nature.(*SulfurCube)
	if !ok {
		return false
	}
	if x.fits(t.m) {
		if t.m.charms == nil {
			t.m.charms = &charms{}
		}
		t.m.charms.stays(t.b.Pos)
		return false
	}
	t.plan(deed{do: sulfurFits})
	return true
}

// sulfurLives is one tick in the life of a sulfur cube: it hops around until it has swallowed a block.
func sulfurLives(t *thought) {
	x := t.m.Nature.(*SulfurCube)
	if x.Wait > 0 {
		x.Wait--
	}
	if x.trait != nil {
		return
	}
	if x.looks(t) {
		t.sulfurTempted(x)
	}
	t.sulfurHops(x)
}

// sulfurTempted looks for the closest player with something that a cube likes, or for a block on the ground.
func (t *thought) sulfurTempted(x *SulfurCube) {
	reach := t.m.Value(t.w.s.known.temptRange)
	best := math.Inf(1)
	x.tempted = false
	likes := func(st item.Stack) bool {
		if t.m.Baby() {
			return t.m.kind.eats(st)
		}
		return st.Count > 0 && t.w.s.data.Tagged(itemTypes, sulfurMeals, st.Item)
	}
	var feeder *Player
	for _, g := range t.w.humans(reach) {
		if d := between(g.at, t.b.Pos); d <= reach*reach && d < best && t.may("sulfur_cube_tempt") {
			if p := t.w.room.players[g.who]; likes(p.Gear[MainHand]) || likes(p.Gear[OffHand]) {
				best, feeder = d, p
			}
		}
	}
	if feeder != nil {
		if o := t.comesTo(feeder, false); o != nil {
			x.lure, x.tempted = o.Body.Pos, true
		} else {
			best = math.Inf(1)
		}
	}
	if t.m.Baby() || x.Wait > 0 || !t.may("sulfur_cube_search_for_items") || t.w.room.ents.Count(t.w.s.known.item) == 0 || !t.w.room.griefs {
		return
	}
	t.w.items(entity.Grow(t.b.Box(), sulfurSees, sulfurSees, sulfurSees), func(o *entity.Entity, it *Item) bool {
		if !it.forMobs(o) || !likes(it.Stack) {
			return true
		}
		if entity.Overlap(o.Body.Box(), entity.Grow(t.b.Box(), itemReach, 0, itemReach)) {
			t.plan(deed{do: sulfurTakes, other: o.ID})
			return false
		}
		if d := between(o.Body.Pos, t.b.Pos); d < best {
			best, x.lure, x.tempted = d, o.Body.Pos, true
		}
		return true
	})
}

func (t *thought) sulfurHops(x *SulfurCube) {
	if x.tempted && x.looks(t) {
		x.turnsTo(t, x.lure)
	}
	if x.hops(t, x.tempted, true, 1) {
		t.plan(deed{do: sulfurCries, name: "jump"})
	}
}

func sulfurMoved(t *thought) {
	x := t.m.Nature.(*SulfurCube)
	if !x.lands(t.b) {
		return
	}
	sound := key.Key("squish")
	if x.trait != nil {
		sound = "bounce"
	}
	t.plan(deed{do: sulfurCries, name: sound})
}

func sulfurCries(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	s.voiced(e, m, string(d.name), s.voice())
}

func sulfurTakes(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	o, x := s.roomOf(e).ents.ByID(d.other), m.Nature.(*SulfurCube)
	if !alive(o) || m.Baby() || sulfurBlock(m) != registry.None || x.Wait > 0 {
		return
	}
	if it, ok := o.Logic.(*Item); ok && s.data.Tagged(itemTypes, sulfurMeals, it.Stack.Item) {
		if got := s.grab(e, m, o, it, 1); got.Count > 0 {
			s.sulfurSwallows(e, m, got)
		}
	}
}

// sulfurSwallows puts a block into a cube. The one that it had falls down.
func (s *Entities) sulfurSwallows(e *entity.Entity, m *Mob, st item.Stack) {
	was, l := m.Gear[BodyArmor], s.Level(e)
	SetDropChance(e, BodyArmor, alwaysDropped) // before rearm, which may be the end of it
	m.Stays = true
	s.rearm(e, m, BodyArmor, st)
	if s.Level(e) != nil {
		m.Nature.show(s, e)
		s.play(e, "minecraft:entity.sulfur_cube.absorb", 1, 1, true)
	}
	s.shed(e, l, sulfurTop(e), s.hopping(), was)
}

// sulfurTop is where the block of a cube comes out.
func sulfurTop(e *entity.Entity) geom.Vec3 {
	return plus(e.Body.Pos, geom.Vec3{Y: float64(e.Body.Size.Height)})
}

// sulfurSpits takes the block out of a cube.
func (s *Entities) sulfurSpits(e *entity.Entity, m *Mob) item.Stack {
	was := m.Gear[BodyArmor]
	s.rearm(e, m, BodyArmor, item.Stack{})
	return was
}

func sulfurSheared(s *Entities, e *entity.Entity, m *Mob, by *Shears) bool {
	x, st, r := m.Nature.(*SulfurCube), m.Gear[BodyArmor], s.roomOf(e)
	if st.Count <= 0 || x.Fuse >= 0 {
		return false
	}
	by.Drops = []item.Stack{st}
	if !s.env.Listener.Shearing(e, by) || !s.still(r, e, m) || m.Gear[BodyArmor] != st || x.Fuse >= 0 {
		return false
	}
	s.sulfurSpits(e, m)
	x.Wait = sulfurSheds
	x.show(s, e)
	s.play(e, "minecraft:entity.sulfur_cube.eject", 1, 1, true)
	for _, st := range by.Drops {
		s.shed(e, r.Level, sulfurTop(e), s.hopping(), st)
	}
	return true
}

// dispenseSulfur puts a block into the first cube in front that takes it.
func (s *Entities) dispenseSulfur(d Dispenser, front geom.BlockPos) bool {
	if !s.data.Tagged(itemTypes, sulfurMeals, d.Item.Item) {
		return false
	}
	for _, e := range s.beingsIn(d.Level, front) {
		m, _ := e.Logic.(*Mob)
		if m == nil || m.Baby() || sulfurBlock(m) == d.Item.Item {
			continue
		}
		if x, ok := m.Nature.(*SulfurCube); ok && x.Fuse < 0 {
			s.sulfurSwallows(e, m, d.Item.WithCount(1))
			return true
		}
	}
	return false
}

// dispenseFire lights the first cube in front that explodes.
func (s *Entities) dispenseFire(d Dispenser, front geom.BlockPos) bool {
	for _, e := range s.beingsIn(d.Level, front) {
		if m, ok := e.Logic.(*Mob); ok {
			if x, ok := m.Nature.(*SulfurCube); ok && x.trait != nil && x.trait.fuse > 0 && x.Fuse < 0 {
				return s.sulfurLights(e, x, x.trait.fuse) || !s.has("minecraft:frostbite") // up to 26.3 nothing else burns then
			}
		}
	}
	return false
}

func sulfurUses(s *Entities, c *click) (done, swings bool) {
	x := c.m.Nature.(*SulfurCube)
	if c.st.Count <= 0 || s.ownEgg(c) || c.m.Baby() || x.Fuse >= 0 {
		return x.Fuse >= 0 && s.isItem(c.st, "minecraft:bucket"), false // nobody catches one that is lit
	}
	switch {
	case s.data.Tagged(itemTypes, sulfurMeals, c.st.Item):
		if sulfurBlock(c.m) == c.st.Item {
			return false, false
		}
		r, own := s.roomOf(c.e), c.st.WithCount(1)
		st := own
		if !s.env.Listener.Swallowing(c.e, c.p, c.m.Gear[BodyArmor], &st) || !s.still(r, c.e, c.m) || c.p.gone() || item.Same(st, own) && !s.takeOne(c) {
			return true, false
		}
		s.sulfurSwallows(c.e, c.m, st)
		s.waves(c.p, c.slot)
		return true, true
	case x.trait != nil && x.trait.fuse > 0 && s.data.Tagged(itemTypes, "minecraft:creeper_igniters", c.st.Item):
		l, at := s.Level(c.e), plus(middle(blockAt(c.e.Body.Pos)), geom.Vec3{Y: 0.5})
		if !s.rule(l, "minecraft:tnt_explodes") {
			c.p.Tell(text.Text{Value: nbt.NewCompound().Put("translate", "block.minecraft.tnt.disabled")}, true)
			return false, false
		}
		if s.sulfurLights(c.e, x, x.trait.fuse); c.p.gone() || c.p.Inventory.Get(c.slot) != c.st { // also who is refused has used it
			return false, false
		}
		wears, pitch := s.carries(c.st, "minecraft:max_damage"), s.rand.Float32()*0.4+0.8
		switch heard := s.has("minecraft:frostbite"); { // up to 26.3 one hears only the fuse
		case heard && wears:
			s.sound(l, at, "minecraft:item.flintandsteel.use", sourcePlayers, 1, pitch)
		case heard:
			s.sound(l, at, "minecraft:item.firecharge.use", sourceBlocks, 1, pitch)
		}
		if wears {
			s.blunt(c.p, c.slot, c.st, 1)
		} else {
			s.takeOne(c)
		}
		s.waves(c.p, c.slot)
		return true, true
	}
	return false, false
}

// divide leaves two small cubes when the body of a large one goes away. One that was about to explode leaves none.
func (x *SulfurCube) divide(s *Entities, e *entity.Entity) {
	m, count := e.Logic.(*Mob), int32(sulfurParts)
	if x.size < sulfurLarge || x.Fuse >= 0 || !s.env.Listener.Dividing(e, &count) || count <= 0 {
		return
	}
	// Up to 26.3 the small ones do not remember the bucket.
	l, body, name, scooped := s.Level(e), e.Body, e.Meta[s.known.customName], x.Bucket && s.has("minecraft:frostbite")
	children := make([]*entity.Entity, 0, min(count, mostParts))
	for i := range min(count, mostParts) {
		off := s.girth(e, m) / 4
		child := s.newMob(e.Type, plus(body.Pos, geom.Vec3{X: (float64(i%2)*2 - 1) * off, Y: 0.5, Z: (float64(i/2%2)*2 - 1) * off}))
		own := child.Logic.(*Mob)
		s.SetGrowth(child, -childhood)
		s.handsDown(e, child)
		own.Stays = m.Stays && (!x.Bucket || scooped || name != nil)
		part := own.Nature.(*SulfurCube)
		part.size, part.young, part.Bucket = x.size/2, true, scooped
		own.Nature.show(s, child)
		s.SetHealth(child, float32(own.Value(s.known.maxHealth)))
		child.Dim = l.Dim.Key
		children = append(children, child)
	}
	if alive(e) && !s.env.Listener.Transforming(e, children, "SPLIT") {
		return
	}
	s.partsAppear(e, children)
}

// handsDown gives a part of a cube that died what it has of it, besides its effects.
func (s *Entities) handsDown(e, part *entity.Entity) {
	m, own := e.Logic.(*Mob), part.Logic.(*Mob)
	own.Stays, own.Still, own.Invulnerable, part.Tags = m.Stays, m.Still, m.Invulnerable, slices.Clone(e.Tags)
	for _, f := range s.switches() {
		part.Set(f.slot, e.Meta[f.slot])
	}
	if name := e.Meta[s.known.customName]; name != nil {
		part.Replace(s.known.customName, name)
	}
	if v, ok := e.Extra.Get("data"); ok {
		part.Extra.Put("data", v)
	}
}

// partsAppear lets the parts of a cube appear, with its effects.
func (s *Entities) partsAppear(e *entity.Entity, parts []*entity.Entity) {
	effects := e.Logic.(*Mob).Effects()
	for _, o := range parts {
		if alive(o) && s.appear(o, s.Level(e), Divided) {
			for _, a := range effects {
				s.AddEffect(o, a, ByUnknown, nil)
			}
		}
	}
}
