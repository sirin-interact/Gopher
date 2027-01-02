package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Blasts lets things explode.
type Blasts interface {
	Explode(l *tick.Level, x Blast)
}

// Blast is an explosion. It hurts what is near and breaks blocks.
type Blast struct {
	At     geom.Vec3
	Power  float32
	Fire   bool
	Spares bool    // blocks stay whole
	Decay  key.Key // game rule about what is left of broken blocks, empty for the one that fits to Source
	Push   float32 // it pushes with this force, 0 for a real explosion

	Works        bool          // it does not break blocks but works them, such as buttons and doors
	Walls        []registry.ID // only these let nothing through; nil for the usual ones
	Harm         key.Key       // damage type of one that pushes and hurts, empty when it does not hurt
	Small, Large *out.Look     // nil for the usual ones
	Sound        *out.Tone     // nil for the usual one

	Source *entity.Entity // what explodes
	By     *entity.Entity // who is to blame, nil when that is Source or nobody
}

// --- creepers -----------------------------------------------------------------------------------------------------------

// Creeper is what only creepers have.
type Creeper struct {
	Fuse   int32 // ticks from the first hiss to the explosion
	Radius int32
	Swell  int32 // ticks of the fuse that are over
	Charge bool  // struck by lightning
	Lit    bool  // cannot stop any more

	rising, skulled bool
	who             *entity.Entity // whom the fuse burns for, who was its prey when it began
	died            bool           // that one has
	seen            geom.Vec3      // where that one was last
	igniter         entity.UUID    // who has lit it
}

const (
	creeperFuse   = 30
	creeperRadius = 3
	swellNear     = 9.0
	swellFar      = 49.0
	creeperBlind  = 4671 // the last version of data in which the fuse burns on for who has died
)

func (x *Creeper) load(_ *Entities, _ *entity.Entity, c *nbt.Compound) {
	x.Fuse, x.Radius = number(c, "Fuse", creeperFuse), min(max(number(c, "ExplosionRadius", creeperRadius), 0), 100)
	x.Charge, _ = c.Bool("powered")
	x.Lit, _ = c.Bool("ignited")
}

func (x *Creeper) save(_ *Entities, c *nbt.Compound) {
	c.Put("Fuse", short(x.Fuse)).Put("ExplosionRadius", int8(x.Radius)).PutBool("ignited", x.Lit)
	if _, known := c.Get("powered"); known || x.Charge {
		c.PutBool("powered", x.Charge)
	}
}

func (x *Creeper) rereads(_ *Entities, fresh nature) {
	f := fresh.(*Creeper)
	x.Fuse, x.Radius, x.Charge, x.Lit = f.Fuse, f.Radius, f.Charge, f.Lit
}

func (x *Creeper) show(s *Entities, e *entity.Entity) {
	e.Set(s.known.charged, x.Charge)
	e.Set(s.known.lit, x.Lit)
	way := int32(-1)
	if x.rising || x.Lit {
		way = 1
	}
	e.SetInt(s.known.swelling, way)
}

// swells makes a creeper stand still close to its target while the fuse burns.
func swells(rank int8) goal {
	return goal{name: "creeper_swell", rank: rank, uses: walks, each: true, begin: func(t *thought) bool {
		o := t.prey()
		return t.m.Nature.(*Creeper).Swell > 0 || o != nil && between(o.Body.Pos, t.b.Pos) < swellNear
	}, stay: func(t *thought) bool {
		o := t.prey()
		return t.m.Nature.(*Creeper).Swell > 0 || o != nil && between(o.Body.Pos, t.b.Pos) < swellNear
	}, run: func(t *thought) {
		x := t.m.Nature.(*Creeper)
		if x.who == nil {
			x.who = t.prey()
		}
		t.halt()
		x.rising = x.minds(t)
	}, end: func(t *thought) { x := t.m.Nature.(*Creeper); x.rising, x.who, x.died = false, nil, false }}
}

// minds reports whether the fuse goes on burning. Only who has lit it counts, even in creative, and not whom the creeper hunts by now. Who
// has died does not count any more, not even when back. Only creepers that are blind for that go on next to the grave.
func (x *Creeper) minds(t *thought) bool {
	o := x.who
	l, blind := LivingOf(o), t.w.s.data.Version.Data <= creeperBlind
	if l == nil {
		return false
	}
	here := t.w.room.ents.ByID(o.ID) == o // the body of who has died may be gone already
	if here {
		x.seen = o.Body.Pos
	}
	x.died = x.died || l.Dead()
	switch {
	case l.Dead():
		return blind && between(x.seen, t.b.Pos) <= swellFar
	case x.died && !blind, !here:
		return false
	}
	return between(x.seen, t.b.Pos) <= swellFar && t.sees(o)
}

func fuses(t *thought) {
	x := t.m.Nature.(*Creeper)
	if t.m.Fallen > 0 && x.Swell > 0 {
		x.Swell = min(x.Swell+int32(t.m.Fallen*1.5), max(x.Fuse-5, 0))
	}
	switch burns := x.rising || x.Lit; {
	case burns && x.Swell == 0:
		t.plan(deed{do: hisses})
		x.Swell++
	case burns:
		if x.Swell++; x.Swell >= x.Fuse {
			x.Swell = x.Fuse
			t.plan(deed{do: explodes})
		}
	case x.Swell > 0:
		if x.Swell--; x.Swell == 0 {
			t.plan(deed{do: showsItself})
		}
	}
	if t.odd() && x.Swell > 0 {
		t.plan(deed{do: showsItself})
	}
}

func hisses(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	m.Nature.show(s, e)
	s.play(e, "minecraft:entity.creeper.primed", 1, 0.5, true)
	s.noise(e, noise.PrimeFuse)
}

// Deeds that many beings have in common.

func showsItself(s *Entities, e *entity.Entity, m *Mob, _ *deed) { m.Nature.show(s, e) }

// mends gives back half a heart.
func mends(s *Entities, e *entity.Entity, _ *Mob, _ *deed) { s.Heal(e, 1, Peaceful) }

// callsOut makes one of the sounds of a being, which differ with its type and age.
func callsOut(s *Entities, e *entity.Entity, _ *Mob, d *deed) { s.call(e, string(d.name)) }

// makesSound makes a sound that is always the same.
func makesSound(s *Entities, e *entity.Entity, _ *Mob, d *deed) { s.play(e, d.name, 1, 1, true) }

func goesAway(s *Entities, e *entity.Entity, _ *Mob, _ *deed) {
	s.exitAs(e, entity.Discarded, Despawned)
}

// BlowUp lets a creeper explode at once, and is false for everybody else.
func (s *Entities) BlowUp(e *entity.Entity) bool {
	_, ok := natureIn[*Creeper](e)
	if ok {
		explodes(s, e, e.Logic.(*Mob), nil)
	}
	return ok
}

func explodes(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	x, l := m.Nature.(*Creeper), s.Level(e)
	power, fire := float32(x.Radius), false
	if x.Charge {
		power *= 2
	}
	if !s.env.Listener.Priming(e, &power, &fire) || !alive(e) {
		if now, ok := natureIn[*Creeper](e); ok { // another one than x if a plugin has changed its data
			m = e.Logic.(*Mob)
			now.Swell, now.rising, now.Lit = 0, now.rising || now.Lit && (m.Still || m.Dull), false // nothing else stops the fuse of these
			now.show(s, e)
		}
		return
	}
	if s.env.Blasts != nil {
		s.env.Blasts.Explode(l, Blast{At: e.Body.Pos, Power: power, Fire: fire, Spares: !s.rule(l, "minecraft:mob_griefing"), Source: e})
	}
	if alive(e) {
		s.leavesCloud(e, m)
	}
	if alive(e) {
		s.exitAs(e, entity.Killed, Exploded)
	}
}

// fierce reports whether zombies are allowed to hunt villagers.
func fierce(t *thought) bool { return !t.w.room.set.MildZombies }

// --- spiders ------------------------------------------------------------------------------------------------------------

const brightEnough = 12 // light in which spiders are peaceful

// dim reports whether it is dark enough for a spider to look for somebody.
func dim(t *thought) bool { return t.w.room.brightness(blockAt(t.b.Pos)) < brightEnough }

// stubborn lets a spider in the light lose interest some time. When it strikes back it only begins anew.
func stubborn(t *thought) bool {
	if !dim(t) && t.m.mind.dice.below(100) == 0 {
		if strikesBack := t.m.mind.hunts&1 != 0; !strikesBack {
			gives(t)
		}
		return false
	}
	return true
}

func clings(t *thought) {
	if inWeb(t.m.grip) { // cobwebs do not hold spiders
		t.m.grip = geom.Vec3{}
	}
	touching := (t.m.ground.X || t.m.ground.Z) && !(t.w.room.set.SlickBorder && t.w.room.ends.Touches(t.b.Box()))
	if touching != t.m.clings {
		t.m.clings = touching
		t.plan(deed{do: climbs})
	}
	if to, on := t.climbsOn(); on {
		t.m.mind.want = steering{to: to, pace: t.m.mind.pace, on: true}
	}
}

func climbs(s *Entities, e *entity.Entity, m *Mob, _ *deed) { e.SetFlag(s.known.climbing, 1, m.clings) }

// --- slimes -------------------------------------------------------------------------------------------------------------

// Slime is what only slimes have. Size is 1 for the smallest.
type Slime struct {
	Size int32
	hopper
}

// hopper is what those have who get around in hops. They only make up their mind in every second tick, and in their first one.
type hopper struct {
	heading  float32
	turning  int32 // looks until it takes another direction
	resting  int32 // looks until the next jump
	begun    bool
	floats   bool
	grounded bool
	free     bool // to jump, because others have been asked

	Homely bool // it hops nowhere by itself, because a plugin wants it so
}

const (
	mostSlime  = 127
	smallSlime = 1
	magmaArmor = 3
)

func (x *Slime) load(s *Entities, e *entity.Entity, c *nbt.Compound) {
	x.grounded, _ = c.Bool("wasOnGround")
	x.Homely, _ = c.Bool(savedHomely)
	x.become(s, e, number(c, "Size", 0)+1)
}

func (x *Slime) save(_ *Entities, c *nbt.Compound) {
	c.Put("Size", x.Size-1).PutBool("wasOnGround", x.grounded)
	x.settles(c)
}

func (x *Slime) rereads(_ *Entities, fresh nature) {
	f := fresh.(*Slime)
	x.Size, x.grounded, x.Homely = f.Size, f.grounded, f.Homely
}

// settles saves what plugins have said about a cube.
func (x *hopper) settles(c *nbt.Compound) {
	if c.Delete(savedHomely); x.Homely {
		c.PutBool(savedHomely, true)
	}
}

func (x *Slime) show(s *Entities, e *entity.Entity) { e.SetInt(s.known.size, x.Size) }

// become gives a slime a size and everything that depends on it.
func (x *Slime) become(s *Entities, e *entity.Entity, size int32) {
	x.Size = min(max(size, smallSlime), mostSlime)
	x.show(s, e)
	s.bulge(e, e.Logic.(*Mob), x.Size)
}

// isCube reports whether a type has the size of slimes.
func (s *Entities) isCube(kind registry.ID) bool {
	return s.Types.Of(kind, "AbstractCubeMob", "ID_SIZE") != entity.NoSlot
}

// bulge makes slimes and their like as strong and as large as their size says.
func (s *Entities) bulge(e *entity.Entity, m *Mob, size int32) {
	class := s.Types.Info(e.Type).Class
	if class == "Slime" || class == "MagmaCube" {
		m.SetBase(s.known.maxHealth, float64(size)*float64(size))
		m.SetBase(s.known.speed, float64(float32(0.2)+float32(0.1)*float32(size)))
		m.SetBase(s.known.attackDamage, float64(size))
	}
	if class == "MagmaCube" {
		m.SetBase(s.known.armor, float64(size)*magmaArmor)
	}
	if m.kind != nil && m.kind.cube != nil && m.kind.cube.grows != nil {
		m.kind.cube.grows(s, m, size)
	}
	s.resize(e, m)
}

func level(t *thought) bool {
	p, _ := t.nearest()
	return p != nil && math.Abs(p.Body.Pos.Y-t.b.Pos.Y) <= 4
}

const (
	slimeHopRest     = 10 // looks that a cube stays on the ground at least
	slimeHopRestMore = 20 // at random
	hopStraight      = 40 // ticks for which it keeps its direction at least
	hopsStraight     = 60 // at random
	hopHaste         = 3  // so many times less it rests on its way to somebody
	hopSwims         = 1.2
)

// looks reports whether a cube makes up its mind in this tick.
func (x *hopper) looks(t *thought) bool { return !t.odd() || !x.begun }

// turnsTo turns a cube towards a place, where it wants to go.
func (x *hopper) turnsTo(t *thought, to geom.Vec3) {
	x.heading = towards(t.b.Rot.Yaw, yawTo(geom.Vec3{X: to.X - t.b.Pos.X, Z: to.Z - t.b.Pos.Z}), headTurn)
}

// lands reports whether a cube has just come to the ground.
func (x *hopper) lands(b *entity.Body) bool {
	was := x.grounded
	x.grounded = b.OnGround
	return b.OnGround && !was
}

// hops takes a cube further, to somebody or anywhere. Only the eager ones hurry then, and pause makes all rests longer.
// It reports whether it jumps.
func (x *hopper) hops(t *thought, somewhere, eager bool, pause int32) bool {
	m, b, looks := &t.m.mind, t.b, x.looks(t)
	if looks {
		x.floats = swimming(t) && t.may("cube_mob_float")
	}
	idles := x.Homely && !somewhere
	if idles {
		x.heading = b.Rot.Yaw
	} else if !x.begun && !somewhere {
		x.heading = float32(m.dice.share() * 360)
	}
	x.begun = true
	_, slime := t.m.Nature.(*Slime)
	asks := slime && t.w.s.hears&Bounces != 0
	if looks && !somewhere && !idles && (b.OnGround || x.floats) && t.may("cube_mob_random_direction") {
		if x.turning--; x.turning <= 0 {
			x.turning = (hopStraight + m.dice.below(hopsStraight) + 1) / 2
			if heading := float32(m.dice.below(360)); asks {
				t.plan(deed{do: slimeTurns, n: heading})
			} else {
				x.heading = heading
			}
		}
	}
	b.Rot.Yaw = turned(geom.Rot{Yaw: towards(b.Rot.Yaw, x.heading, sharpestTurn)}).Yaw
	b.HeadYaw = b.Rot.Yaw
	speed := t.m.power(&t.w.s.known).speed
	if x.floats {
		speed *= hopSwims
		t.gait.jump = m.dice.share() < 0.8
		if asks {
			t.gait.jump, x.free = t.gait.jump && x.free, false
			t.plan(deed{do: slimeWants, n: float32(Paddles)})
		}
	} else if !looks && !x.free {
		return false
	}
	if idles || !x.floats && !t.may("cube_mob_keep_on_jumping") {
		return false
	}
	if t.gait.pace = float32(speed); x.floats || !b.OnGround {
		t.gait.ahead = speed
	} else if x.resting--; x.resting < 0 && asks && !x.free {
		what := deed{do: slimeWants, n: float32(Leaps)}
		if o := t.prey(); somewhere && o != nil {
			what.n, what.other = float32(Pounces), o.ID
		}
		t.plan(what)
	} else if x.resting < 0 {
		x.free = false
		if x.resting = (slimeHopRest + m.dice.below(slimeHopRestMore)) * pause; somewhere && eager {
			x.resting /= hopHaste
		}
		t.gait.ahead, t.gait.jump = speed, true
		return true
	}
	return false
}

// hops is how slimes get around.
func hops(t *thought) {
	x, o, pause := t.m.Nature.(*Slime), t.prey(), int32(1)
	if t.m.mind.rule.lame() {
		return
	}
	if !t.may("cube_mob_attack") {
		o = nil
	}
	if o != nil {
		x.turnsTo(t, o.Body.Pos)
	}
	if t.m.kind.cube != nil {
		pause = max(t.m.kind.cube.pause, 1)
	}
	if x.hops(t, o != nil, x.hurts(t.m), pause) {
		t.plan(deed{do: bounces})
	}
	if x.hurts(t.m) {
		t.squash()
	}
}

// hurts reports whether a slime is more than a nuisance. Those that are not do not hurry after anybody either.
func (x *Slime) hurts(m *Mob) bool {
	return x.Size > smallSlime || m.kind.cube != nil && m.kind.cube.stings
}

func slimeMoved(t *thought) {
	x := t.m.Nature.(*Slime)
	if x.lands(t.b) {
		t.plan(deed{do: splats})
	}
	if x.hurts(t.m) && !t.m.mind.rule.lame() {
		t.rams()
	}
}

func slimeTurns(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	yaw := d.n
	if s.env.Listener.Bouncing(e, Turns, nil, &yaw) {
		m.Nature.(*Slime).heading = yaw
	}
}

func slimeWants(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	what := Bounce(d.n)
	var o *entity.Entity
	if what == Pounces {
		if o = s.roomOf(e).ents.ByID(d.other); o == nil {
			return
		}
	}
	m.Nature.(*Slime).free = s.env.Listener.Bouncing(e, what, o, nil)
}

// squash hurts the players that a slime touches.
func (t *thought) squash() {
	for _, g := range t.w.humans(nearSight) {
		if p := t.w.room.players[g.who]; t.reaches(p.Entity) && t.fair(p.Entity) != nil && t.sees(p.Entity) {
			t.plan(deed{do: hits, other: p.ID})
		}
	}
}

// rams hurts others than players only where a jump has brought a slime into them: its prey, and iron golems also when it is after somebody
// else or in their team.
func (t *thought) rams() {
	if t.m.Dead() {
		return
	}
	touches := func(o *entity.Entity, l *Living) bool {
		return l != nil && o.Vehicle != t.e.ID && t.player(o.ID) == nil && entity.Overlap(t.b.Box(), o.Body.Box())
	}
	o := t.prey()
	if o == nil || !touches(o, LivingOf(o)) {
		o = t.closestOf(t.w.s.classes["IronGolem"], 1, 1, func(o *entity.Entity, m *Mob) bool { return touches(o, &m.Living) })
	}
	if o != nil {
		t.plan(deed{do: hits, other: o.ID})
	}
}

func (x *Slime) voice(sound string) key.Key {
	if x.Size == smallSlime {
		sound += "_small"
	}
	return key.Key("minecraft:entity.slime." + sound)
}

func bounces(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	x := m.Nature.(*Slime)
	if pitch := s.voice() * x.lift(); !s.voiced(e, m, "jump", pitch) {
		s.play(e, x.voice("jump"), 0.4*float32(x.Size), pitch, true)
	}
}

func splats(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	x := m.Nature.(*Slime)
	if pitch := s.voice() / 0.8; !s.voiced(e, m, "squish", pitch) {
		s.play(e, x.voice("squish"), 0.4*float32(x.Size), pitch, true)
	}
}

// lift is how much higher than others small ones sound when they jump.
func (x *Slime) lift() float32 {
	if x.Size == smallSlime {
		return 1.4
	}
	return 0.8
}

// divide leaves smaller slimes when the body of a big one goes away.
func (x *Slime) divide(s *Entities, e *entity.Entity) {
	if x.Size <= smallSlime {
		return
	}
	count := 2 + s.rand.Int32N(3)
	if !s.env.Listener.Dividing(e, &count) || count <= 0 {
		return
	}
	l, body := s.Level(e), e.Body
	children := make([]*entity.Entity, 0, min(count, mostParts))
	for i := range min(count, mostParts) {
		off := s.girth(e, e.Logic.(*Mob)) / 4
		side, front := float64(i%2)*2-1, float64(i/2)*2-1
		child := s.newMob(e.Type, plus(body.Pos, geom.Vec3{X: side * off, Y: 0.5, Z: front * off}))
		child.Logic.(*Mob).Nature.(*Slime).become(s, child, x.Size/2)
		s.SetHealth(child, float32(child.Logic.(*Mob).Value(s.known.maxHealth)))
		s.handsDown(e, child)
		child.Dim = l.Dim.Key
		children = append(children, child)
	}
	if alive(e) && !s.env.Listener.Transforming(e, children, "SPLIT") {
		return
	}
	s.partsAppear(e, children)
}

const mostParts = 1024 // of a slime, however many a plugin wants

// --- endermen -----------------------------------------------------------------------------------------------------------

// Enderman is what only endermen have.
type Enderman struct {
	Carries registry.State // 0 for nothing
	Fury

	staring int32 // looks that a player still has to hold until it attacks
	stared  entity.ID
	dared   entity.ID // whom others let it attack
	hurried int32     // looks since its target looked at it, while that is far away
	was     entity.ID // its target in the last tick
	hunting int32     // ticks that it has had it, or none
}

func (x *Enderman) load(s *Entities, _ *entity.Entity, c *nbt.Compound) {
	x.Fury.load(s, c)
	if saved, ok := c.Get("carriedBlockState"); ok {
		x.Carries = s.readState(saved)
	}
}

func (x *Enderman) save(s *Entities, c *nbt.Compound) {
	x.Fury.save(c)
	if x.Carries != 0 {
		c.Put("carriedBlockState", s.writeState(x.Carries))
	} else if was, ok := c.Get("carriedBlockState"); ok && s.readState(was) != 0 {
		c.Delete("carriedBlockState")
	}
}

func (x *Enderman) rereads(_ *Entities, fresh nature) {
	f := fresh.(*Enderman)
	x.Carries, x.Fury = f.Carries, f.Fury
}

func (x *Enderman) show(s *Entities, e *entity.Entity) {
	if x.Carries != 0 {
		e.Set(s.known.carried, x.Carries)
	} else {
		e.Set(s.known.carried, nil)
	}
	e.Set(s.known.creepy, e.Logic.(*Mob).mind.target != 0)
	e.Set(s.known.staredAt, x.stared != 0)
}

const (
	stareReach  = 64.0
	gazeWidth   = 0.025
	startled    = 3 // looks, one in every second tick
	stareFar    = 256.0
	jumpSide    = 32
	jumpUp      = 64
	waterDamage = 1

	endermanNear  = 4.0  // blocks from one who looks at it, within which it jumps away
	endermanFar   = 16.0 // blocks from its prey, beyond which it jumps there
	endermanWaits = 15   // looks at prey that far away, before the first jump
)

// staredAt reports whether a player looks into the eyes of a being.
func (t *thought) staredAt(p *Player) bool {
	if p.Gear[Head].Count > 0 && t.w.s.data.Tagged(itemTypes, "minecraft:gaze_disguise_equipment", p.Gear[Head].Item) {
		return false
	}
	eyes := p.Body.Pos
	eyes.Y += float64(t.w.s.eye(p.Entity))
	d := geom.Vec3{X: t.b.Pos.X - eyes.X, Y: t.b.Pos.Y + float64(t.m.eyes) - eyes.Y, Z: t.b.Pos.Z - eyes.Z}
	n := math.Sqrt(d.X*d.X + d.Y*d.Y + d.Z*d.Z)
	if n < tiny {
		return false
	}
	look := geom.Rot{Yaw: p.facing, Pitch: p.Body.Rot.Pitch}.Direction()
	return (look.X*d.X+look.Y*d.Y+look.Z*d.Z)/n > 1-gazeWidth/n && t.sees(p.Entity)
}

// notices makes an enderman attack players who go on looking into its eyes, and whom it sees while it is angry at them.
func notices(rank int8) goal {
	minds := func(t *thought, p *Player) bool {
		x := t.m.Nature.(*Enderman)
		return t.staredAt(p) || p.UUID == x.At && x.raging(t.w.s.now(t.w.room.Level, t.e)) && t.sees(p.Entity)
	}
	return goal{name: "enderman_look_for_player", rank: rank, uses: aims, begin: func(t *thought) bool {
		x := t.m.Nature.(*Enderman)
		for _, g := range t.w.humans(stareReach) {
			d := between(g.at, t.b.Pos)
			if d >= stareReach*stareReach {
				continue
			}
			p := t.w.room.players[g.who]
			if t.chooses(p.Entity) == nil {
				continue
			}
			if reach := stareReach * t.visible(p); t.dares(p, d < reach*reach && minds(t, p)) {
				x.stared, x.staring = p.ID, startled
				t.plan(deed{do: showsItself})
				return true
			}
		}
		return false
	}, stay: func(t *thought) bool {
		x := t.m.Nature.(*Enderman)
		if x.staring == 0 {
			return endermanKeeps(t)
		}
		p := t.player(x.stared)
		return p != nil && t.fair(p.Entity) != nil && t.dares(p, minds(t, p))
	}, run: func(t *thought) {
		x := t.m.Nature.(*Enderman)
		if x.staring > 0 {
			if x.staring--; x.staring == 0 {
				t.aim(t.player(x.stared).Entity, AtPlayer)
			}
		} else if p := t.player(t.m.mind.target); p != nil {
			x.closesIn(t, p)
		}
	}, end: func(t *thought) {
		x := t.m.Nature.(*Enderman)
		x.stared, x.staring = 0, 0
		t.plan(deed{do: showsItself})
		gives(t)
	}}
}

// dares reports whether an enderman gets angry at a player. The game says stared. Others who want a say are asked about the next time.
func (t *thought) dares(p *Player, stared bool) bool {
	if t.w.s.hears&Stares == 0 {
		return stared
	}
	asks := deed{do: endermanDares, other: p.ID}
	if stared {
		asks.n = 1
	}
	t.plan(asks)
	return t.m.Nature.(*Enderman).dared == p.ID
}

func endermanDares(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	x := m.Nature.(*Enderman)
	if o := s.roomOf(e).ents.ByID(d.other); alive(o) {
		if p, ok := o.Logic.(*Player); ok && !p.Dead() && s.env.Listener.Daring(e, p, d.n > 0) {
			x.dared = d.other
			return
		}
	}
	if x.dared == d.other {
		x.dared = 0
	}
}

// closesIn is how an enderman jumps to the player that it hunts, and away from one who looks at it from close by.
func (x *Enderman) closesIn(t *thought, p *Player) {
	far := between(p.Body.Pos, t.b.Pos)
	if t.staredAt(p) {
		if far < endermanNear*endermanNear {
			t.jumpAway(nil, FromStares)
		}
		x.hurried = 0
	} else if far > endermanFar*endermanFar {
		if x.hurried++; x.hurried > endermanWaits && t.jumpAway(p.Entity, 0) {
			x.hurried = 0
		}
	}
}

// stares makes an enderman stand still while its victim looks at it.
func stares(rank int8) goal {
	watched := func(t *thought) bool {
		o := t.prey()
		if o == nil || between(o.Body.Pos, t.b.Pos) > stareFar {
			return false
		}
		p, ok := o.Logic.(*Player)
		return ok && t.staredAt(p)
	}
	return goal{name: "enderman_freeze_when_looked_at", rank: rank, uses: walks | jumps, begin: watched, stay: watched, run: func(t *thought) {
		t.halt()
		t.lookAtEntity(t.prey(), headTurn)
	}}
}

// flickers is what endermen do besides their goals: water hurts them, and they hurry after their target.
func flickers(t *thought) {
	m, s := &t.m.mind, t.w.s
	if t.m.fluids.Water > 0 || s.soaked(t.w.room, t.b) {
		t.hurt(drowning, waterDamage)
	}
	if t.m.modified(s.known.speed, hurriedKey) != (m.target != 0) {
		t.plan(deed{do: hurries, other: m.target})
	}
}

const hurriedKey key.Key = "minecraft:attacking"

var hurried = out.Modifier{Key: hurriedKey, Amount: float64(float32(0.15)), Op: addValue}

func hurries(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	m.Nature.show(s, e)
	if d.other != 0 {
		m.Modify(s.known.speed, hurried, true)
	} else {
		m.Unmodify(s.known.speed, hurriedKey)
	}
}

// jumpAway plans a jump through space, away from something or closer to somebody. It returns false when there is no room.
func (t *thought) jumpAway(to *entity.Entity, from Scare) bool {
	m := &t.m.mind
	at := plus(t.b.Pos, geom.Vec3{X: (m.dice.share() - 0.5) * 2 * jumpSide, Y: float64(m.dice.below(jumpUp) - jumpUp/2), Z: (m.dice.share() - 0.5) * 2 * jumpSide})
	if to != nil {
		eyes := to.Body.Pos.Y + float64(t.w.s.eye(to))
		d := geom.Vec3{X: t.b.Pos.X - to.Body.Pos.X, Y: t.b.Pos.Y + float64(t.b.Size.Height)/2 - eyes, Z: t.b.Pos.Z - to.Body.Pos.Z}
		if n := math.Sqrt(d.X*d.X + d.Y*d.Y + d.Z*d.Z); n > tiny {
			const far = 16
			at = geom.Vec3{
				X: t.b.Pos.X + (m.dice.share()-0.5)*8 - d.X/n*far, Y: t.b.Pos.Y + float64(m.dice.below(16)-8) - d.Y/n*far, Z: t.b.Pos.Z + (m.dice.share()-0.5)*8 - d.Z/n*far,
			}
		}
	}
	spot, ok := t.w.s.landing(t.w.room, t.w.space, t.b.Size, at)
	if ok = ok && t.e.Vehicle == 0 && t.w.s.endermanLikes(t.w.room, t.b.Size, spot); ok && to != nil {
		t.plan(deed{do: jumpsAway, at: spot})
	} else if ok {
		t.plan(deed{do: escapes, at: spot, n: float32(from)})
	}
	return ok
}

// landing goes down by whole blocks from a place to the first ground, and returns false when that is wet or the being has no room there.
// It may end up a bit above the ground. From 26.3 on a place outside of the border becomes the closest one inside, and later the body has to
// fit in as well.
func (s *Entities) landing(r *room, sp *entity.Space, size entity.Size, at geom.Vec3) (geom.Vec3, bool) {
	d := s.data
	if d.Version.Data >= version263 {
		at = r.ends.Nearest(at)
	}
	p := blockAt(at)
	above := at.Y - math.Floor(at.Y)
	ground, named := d.TagsOf(blocks)[landable], d.Knows(blocks, landable)
	for p.Y = min(p.Y-1, r.Dim.MinY+r.Dim.Height()); p.Y > r.Dim.MinY; p.Y-- {
		state, ok := r.Blocks.Get(p)
		if !ok {
			return at, false
		}
		info := &d.States[state]
		if named && !isOne(ground, info.Block) || info.Flags&registry.Solid == 0 {
			continue
		}
		spot := geom.Vec3{X: at.X, Y: float64(p.Y) + 1 + above, Z: at.Z}
		box := size.At(spot)
		return spot, d.Fluids[info.Fluid].Amount == 0 && sp.Free(box, entity.Stance{}) && !s.flooded(sp, box) && (d.Version.Data <= version263 || !r.ends.Reaches(box))
	}
	return at, false
}

// landable names what one can land on from 26.3 on.
const landable key.Key = "minecraft:entities_can_teleport_to"

const byItself = "ENTITY"

func escapes(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	if s.env.Listener.Escaping(e, Scare(d.n)) && alive(e) && !m.Dead() {
		jumpsAway(s, e, m, d)
	}
}

func jumpsAway(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	from, l := blockAt(e.Body.Pos), s.Level(e)
	e = s.Teleport(e, Place{Level: l, Pos: d.at, Rot: e.Body.Rot}, byItself)
	if e == nil {
		return
	}
	s.jumped(e, l, from, "PARTICLES_ENDERMAN_TELEPORT")
	s.noise(e, noise.Teleport)
	for range 2 {
		s.sound(l, e.Body.Pos, "minecraft:entity.enderman.teleport", sourceHostile, 1, 1)
	}
}

// jumped shows that somebody has teleported away from a block. Older versions have no trail, and it only tells of short ways.
func (s *Entities) jumped(e *entity.Entity, l *tick.Level, from geom.BlockPos, trail string) {
	s.show(e, &out.EntityStatus{ID: int32(e.ID), Code: s.known.jump})
	at := blockAt(e.Body.Pos)
	x, y, z := at.X-from.X+127, at.Y-from.Y+127, at.Z-from.Z+127
	if s.Level(e) == l && (x|y|z)>>8 == 0 { // a plugin may have sent it elsewhere
		s.happen(l, from, trail, x<<16|y<<8|z)
	}
}

// picksUp lets an enderman take a block.
func picksUp(rank int8) goal {
	return goal{name: "enderman_take_block", rank: rank, begin: func(t *thought) bool {
		m := &t.m.mind
		if t.m.Nature.(*Enderman).Carries != 0 || m.dice.below(10) != 0 {
			return false
		}
		p := geom.BlockPos{
			X: int32(math.Floor(t.b.Pos.X - 2 + m.dice.share()*4)), Y: int32(math.Floor(t.b.Pos.Y + m.dice.share()*3)), Z: int32(math.Floor(t.b.Pos.Z - 2 + m.dice.share()*4)),
		}
		state, _ := t.w.room.Blocks.Get(p)
		if !t.w.s.data.Tagged(blocks, "minecraft:enderman_holdable", t.w.s.data.States[state].Block) {
			return false
		}
		hit, ok := t.w.space.Trace(geom.Vec3{X: math.Floor(t.b.Pos.X) + 0.5, Y: float64(p.Y) + 0.5, Z: math.Floor(t.b.Pos.Z) + 0.5}, plus(middle(p), geom.Vec3{Y: 0.5}))
		if ok && hit.Block == p {
			t.plan(deed{do: takesBlock, at: middle(p)})
		}
		return false
	}}
}

func takesBlock(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	x, r, p := m.Nature.(*Enderman), s.roomOf(e), blockAt(d.at)
	state, _ := r.Blocks.Get(p)
	if x.Carries != 0 || !s.data.Tagged(blocks, "minecraft:enderman_holdable", s.data.States[state].Block) || !s.rule(r.Level, "minecraft:mob_griefing") {
		return
	}
	if s.change(e, p, 0) {
		x.Carries = s.data.BlockOf(state).Default
		x.show(s, e)
	}
}

// putsDown lets an enderman get rid of its block.
func putsDown(rank int8) goal {
	return goal{name: "enderman_leave_block", rank: rank, begin: func(t *thought) bool {
		m := &t.m.mind
		if t.m.Nature.(*Enderman).Carries == 0 || m.dice.below(1000) != 0 {
			return false
		}
		p := geom.BlockPos{
			X: int32(math.Floor(t.b.Pos.X - 1 + m.dice.share()*2)), Y: int32(math.Floor(t.b.Pos.Y + m.dice.share()*2)), Z: int32(math.Floor(t.b.Pos.Z - 1 + m.dice.share()*2)),
		}
		t.plan(deed{do: putsBlock, at: middle(p)})
		return false
	}}
}

func putsBlock(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	x, r, p := m.Nature.(*Enderman), s.roomOf(e), blockAt(d.at)
	here, ok := r.Blocks.Get(p)
	below := geom.BlockPos{X: p.X, Y: p.Y - 1, Z: p.Z}
	if x.Carries == 0 || !ok || s.data.States[here].Flags&registry.Air == 0 || !r.space.Solid(below) || !s.rule(r.Level, "minecraft:mob_griefing") {
		return
	}
	if ground, _ := r.Blocks.Get(below); s.data.BlockOf(ground).Key == "minecraft:bedrock" {
		return
	}
	state, stays := x.Carries, true
	if s.feeling != nil {
		state, stays = s.feeling.Settles(r.Level, p, state)
	}
	box := geom.AABB{Min: p.Corner(), Max: geom.Vec3{X: float64(p.X) + 1, Y: float64(p.Y) + 1, Z: float64(p.Z) + 1}}
	free := true
	r.ents.InBox(box, func(*entity.Entity) bool { free = false; return false })
	if !free || !stays {
		return
	}
	carried := x.Carries
	x.Carries = 0 // before anybody hears of it, who may kill the enderman
	if state != 0 && !s.change(e, p, state) {
		x.Carries = carried
		return
	}
	x.show(s, e) // a flower on stone is lost
}
