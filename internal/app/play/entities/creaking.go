package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	creakingWakesAt = 12.0 // blocks to a player who looks at it
	creakingSeen    = 32.0 // blocks from which a look holds it
	creakingGlance  = 0.5  // cosine of the angle between a look and the way to it
	creakingPause   = 40   // ticks between two blows
	creakingBored   = 20   // ticks between two looks whether anybody is left

	creakingStrays   = 32.0            // blocks from its heart from which it turns back
	creakingLost     = 34.0            // blocks from its heart from which it falls apart
	creakingCrumbles = 45              // ticks
	creakingSqueezed = 5 * perSecond   // ticks in the place of a player that it stands
	creakingSways    = 5 * perSecond   // ticks between two hits that its heart feels
	creakingNight    = 12600           // time of the day
	creakingDay      = 23400           // the same
	creakingWeb      = 0.5             // speed below which cobwebs hold it, which bushes and snow do not
	creakingSide     = 16              // blocks from its heart where it appears
	creakingUp       = 8               // the same upwards
	creakingTries    = 10              // places
	creakingSplints  = 100             // particles
	creakingSap      = 10              // the same on the way to its heart
	creakingSapColor = int32(0xFF8000) // red, green and blue
	creakingSapTicks = int32(20)
	creakingSight    = 32.0 // blocks from which one sees them

	creakingHeart              = "CreakingHeartBlock"
	creakingHeartSound uint8   = 4 // source of the sounds of blocks
	creakingHeartVoice         = float32(1)
	creakingRoot               = "uprooted"
	creakingBond       key.Key = "minecraft:creaking_heart"
)

// Creaking is what is special about a creaking. One with a heart lives as long as that does.
type Creaking struct {
	Home *geom.BlockPos // its heart, nil without one

	awake   bool  // hunts
	stiff   bool  // is not allowed to move, as others see it
	still   bool  // the same in the last tick
	crumbs  int32 // ticks until it has fallen apart, 0 for one that is whole
	stuck   int32 // ticks in the place of a player
	swayed  int32 // its age from which on its heart feels a hit again
	checked int32 // one more than its age when it was looked for the two below
	held    bool  // by the look of somebody, or because it falls apart
	noticed bool  // by somebody close by
}

// resinous are blocks whose hearts bleed when their creaking is hurt.
type resinous interface {
	Bleed(l *tick.Level, heart geom.BlockPos)
}

func (x *Creaking) load(s *Entities, e *entity.Entity, c *nbt.Compound) {
	v, _ := c.Get("home_pos")
	if at, ok := v.([]int32); ok && len(at) == 3 {
		x.binds(s, e.Logic.(*Mob), geom.BlockPos{X: at[0], Y: at[1], Z: at[2]})
	}
}

func (x *Creaking) save(_ *Entities, c *nbt.Compound) {
	if x.Home != nil {
		c.Put("home_pos", []int32{x.Home.X, x.Home.Y, x.Home.Z})
	}
}

func (x *Creaking) show(s *Entities, e *entity.Entity) {
	s.mark(e, "Creaking", "CAN_MOVE", !x.stiff)
	s.mark(e, "Creaking", "IS_ACTIVE", x.awake)
	s.mark(e, "Creaking", "IS_TEARING_DOWN", x.crumbs > 0)
	if x.Home != nil {
		s.mark(e, "Creaking", "HOME_POS", x.Home)
	}
}

// binds ties a creaking to its heart, which nobody can push it away from.
func (x *Creaking) binds(s *Entities, m *Mob, heart geom.BlockPos) {
	x.Home = &heart
	m.Modify(s.known.steadiness, out.Modifier{Key: creakingBond, Amount: 1, Op: addValue}, true)
}

func creaking() *species {
	awake := func(t *thought) bool {
		x := t.m.Nature.(*Creaking)
		return x.awake && x.crumbs == 0
	}
	k := &species{
		hunts: []goal{huntsPlayers(1, awake)},
		goals: []goal{creakingFreezes(0), staysAfloat(1), creakingReturns(1), creakingFights(2), stroll(5, 0.3)},
		costs: path.Plain, act: creakingLives, voice: "creaking", calls: 80, prowls: true,
		nature: func() nature { return &Creaking{} }, hooks: hooks{keen: true},
	}
	for _, kind := range [...]path.Kind{path.Fire, path.Thorns, path.Snow, path.Lava, path.NearFire, path.NearThorns} {
		k.costs[kind] = 0
	}
	k.stays = func(m *Mob) bool { return m.Nature.(*Creaking).Home != nil }
	k.spares = func(t *thought, o *entity.Entity) bool {
		x := t.m.Nature.(*Creaking)
		return x.Home != nil && between(o.Body.Pos, middle(*x.Home)) > creakingStrays*creakingStrays
	}
	k.wards = creakingShrugs
	k.sound = func(m *Mob, sound string) (key.Key, float32, float32) {
		switch {
		case sound == "hurt":
			return "minecraft:entity.hostile.hurt", 1, 1
		case sound == "ambient" && !m.Nature.(*Creaking).awake:
			return "", 0, 0
		}
		return key.Key("minecraft:entity.creaking." + sound), 1, 1
	}
	return k
}

// creakingHeld reports whether a creaking may not move now. Players are asked once in a tick, their looks first.
func (t *thought) creakingHeld() bool {
	x := t.m.Nature.(*Creaking)
	if x.checked == t.e.Age+1 {
		return x.held
	}
	x.checked, x.held, x.noticed = t.e.Age+1, x.crumbs > 0, false
	eyes := t.b.Pos
	eyes.Y += float64(t.m.eyes)
	for _, p := range t.w.room.players {
		far := between(p.Body.Pos, t.b.Pos)
		near := far <= creakingWakesAt*creakingWakesAt
		if x.held && (x.noticed || !near) { // another look changes nothing
			continue
		}
		if p.Dead() || p.Mode != Survival && p.Mode != Adventure || far > creakingSeen*creakingSeen || !t.w.s.creakingSeenBy(p, eyes) || !t.sees(p.Entity) {
			continue
		}
		x.noticed = x.noticed || near
		head := p.Gear[Head]
		x.held = x.held || head.Count <= 0 || !t.w.s.data.Tagged(itemTypes, "minecraft:gaze_disguise_equipment", head.Item)
	}
	return x.held
}

// creakingSeenBy reports whether a player looks more or less at a place.
func (s *Entities) creakingSeenBy(p *Player, at geom.Vec3) bool {
	from := p.Body.Pos
	from.Y += float64(s.eye(p.Entity))
	look := direction(geom.Rot{Yaw: p.Body.HeadYaw, Pitch: p.Body.Rot.Pitch})
	return look.X*(at.X-from.X)+look.Y*(at.Y-from.Y)+look.Z*(at.Z-from.Z) >= creakingGlance*math.Sqrt(between(from, at))
}

// creakingFreezes keeps a creaking from doing anything while somebody looks at it.
func creakingFreezes(rank int8) goal {
	return goal{rank: rank, uses: walks | looks | jumps, begin: (*thought).creakingHeld, stay: (*thought).creakingHeld}
}

// creakingReturns takes a creaking back when it has gone too far from its heart.
func creakingReturns(rank int8) goal {
	strays := func(t *thought) bool {
		x := t.m.Nature.(*Creaking)
		return x.Home != nil && between(t.b.Pos, middle(*x.Home)) > creakingStrays*creakingStrays
	}
	return goal{rank: rank, uses: walks | looks, begin: func(t *thought) bool {
		return strays(t) && t.mayLook() && t.leave(middle(*t.m.Nature.(*Creaking).Home), 1)
	}, stay: func(t *thought) bool { return t.walking() && strays(t) }, end: halts}
}

func creakingFights(rank int8) goal {
	g := fightsWith(rank, 1, nil, creakingPause, creakingStrikes)
	run := g.run
	g.run = func(t *thought) {
		if !t.creakingHeld() {
			run(t)
		}
	}
	return g
}

func creakingStrikes(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	s.emit(e, "START_ATTACKING")
	s.play(e, "minecraft:entity.creaking.attack", 1, s.voice(), true)
	strikes(s, e, m, d)
}

// creakingLives is what goes on in a creaking whatever it does.
func creakingLives(t *thought) {
	x, m := t.m.Nature.(*Creaking), t.m
	m.Fire = min(m.Fire, 0)
	if m.grip.X > creakingWeb {
		m.grip = geom.Vec3{}
	}
	held := t.creakingHeld()
	if held {
		t.creakingStands(x.still)
	}
	if x.still = held; held != x.stiff {
		t.plan(deed{do: creakingStiffens, n: float32(switched(held))})
	}
	switch {
	case x.noticed && !x.awake:
		t.plan(deed{do: creakingWakes, n: 1})
	case x.awake && !held && !x.noticed && t.prey() == nil && (t.e.Age+int32(t.e.ID))%creakingBored == 0 && !t.creakingNotices():
		t.plan(deed{do: creakingWakes})
	}
	if x.crumbs > 0 {
		if x.crumbs--; x.crumbs == 0 {
			t.plan(deed{do: creakingFalls})
		}
	} else if x.Home != nil && t.creakingEnds(x) {
		t.plan(deed{do: creakingBreaks})
	}
}

// creakingStands stops everything that moves a creaking by itself. One that was held before may still be pushed.
func (t *thought) creakingStands(before bool) {
	b, m := t.b, t.m
	if !before {
		b.Vel.X, b.Vel.Z = 0, 0
	}
	t.halt()
	m.mind.want, t.gait = steering{}, gait{}
	at := plus(b.Pos, direction(geom.Rot{Yaw: b.HeadYaw, Pitch: b.Rot.Pitch}))
	at.Y += float64(m.eyes)
	t.lookAt(at, 0)
}

// creakingNotices reports whether there is anybody left whom a creaking could hunt.
func (t *thought) creakingNotices() bool {
	for _, p := range t.w.room.players {
		reach := t.sight() * t.visible(p)
		if between(p.Body.Pos, t.b.Pos) <= reach*reach && t.fair(p.Entity) != nil && t.sees(p.Entity) {
			return true
		}
	}
	return false
}

// creakingEnds reports whether the bond between a creaking and its heart breaks.
func (t *thought) creakingEnds(x *Creaking) bool {
	r, s, box := t.w.room, t.w.s, t.b.Box()
	squeezed := false
	for _, p := range r.players {
		squeezed = squeezed || p.Mode != Spectator && !p.Dead() && entity.Overlap(box, p.Body.Box())
	}
	if x.stuck++; !squeezed {
		x.stuck = 0
	}
	if x.stuck > creakingSqueezed || between(t.b.Pos, middle(*x.Home)) > creakingLost*creakingLost {
		return true
	}
	if state, loaded := r.Blocks.Get(*x.Home); loaded {
		b := s.data.BlockOf(state)
		if v, _ := b.Value(state, "creaking_heart_state"); b.Class != creakingHeart || v == creakingRoot {
			return true
		}
	}
	return !t.deepRemains() && !s.creakingHour(r)
}

// creakingHour reports whether hearts are awake.
func (s *Entities) creakingHour(r *room) bool {
	if s.env.Sky == nil {
		return false
	}
	now := s.env.Sky.DayTime(r.Level) % 24000
	return now >= creakingNight && now < creakingDay || s.env.Sky.Thundering(r.Level)
}

func creakingStiffens(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	x := m.Nature.(*Creaking)
	x.stiff = d.n > 0
	x.show(s, e)
	name := key.Key("minecraft:entity.creaking.unfreeze")
	if x.stiff {
		name = "minecraft:entity.creaking.freeze"
	}
	s.play(e, name, 1, 1, true)
	s.noise(e, noise.Action)
}

func creakingWakes(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	x := m.Nature.(*Creaking)
	x.awake = d.n > 0
	x.show(s, e)
	name := key.Key("minecraft:entity.creaking.deactivate")
	if x.awake {
		name = "minecraft:entity.creaking.activate"
	}
	s.play(e, name, 1, 1, true)
}

// creakingBreaks is the beginning of the end.
func creakingBreaks(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	x := m.Nature.(*Creaking)
	x.crumbs = creakingCrumbles
	x.show(s, e)
	s.play(e, "minecraft:entity.creaking.twitch", 1, 1, true)
}

func creakingFalls(s *Entities, e *entity.Entity, _ *Mob, _ *deed) {
	at, size := e.Body.Pos, e.Body.Size
	at.Y += float64(size.Height) / 2
	s.env.Audience.Near(s.Level(e), at, creakingSight, nil, &out.Particles{
		Type: s.data.ID(particleTypes, "minecraft:block_crumble"), Options: s.plainState("minecraft:creaking_heart"), At: at,
		Spread: [3]float32{size.Width / 4, size.Height / 4, size.Width / 4}, Count: creakingSplints,
	})
	s.call(e, "death")
	s.exit(e, entity.Killed)
}

// creakingShrugs is its wards. Nothing but its heart can hurt a creaking that has one, but that feels some of the hits.
func creakingShrugs(s *Entities, e *entity.Entity, m *Mob, h *Hit) bool {
	x, about := m.Nature.(*Creaking), s.hurtOf(h.Type)
	if about.ignoresInvulnerable {
		return false
	}
	if x.Home == nil {
		return about.fire || about.freezing || h.Type == s.Damage(cactus).Type || h.Type == s.Damage(berryBush).Type
	}
	if x.crumbs == 0 && e.Age >= x.swayed && creakingHurtBy(h.By) {
		x.swayed = e.Age + creakingSways
		s.creakingBleeds(e, *x.Home)
		s.noise(e, noise.Action)
	}
	return true
}

// creakingHurtBy reports whether a heart feels the hits of somebody: of players and of their pets.
func creakingHurtBy(by *entity.Entity) bool {
	if by == nil {
		return false
	}
	if m, ok := by.Logic.(*Mob); ok {
		x, ok := m.Nature.(pet)
		return ok && x.pet().owned()
	}
	return isPlayer(by)
}

func (s *Entities) creakingBleeds(e *entity.Entity, heart geom.BlockPos) {
	l, from, to := s.Level(e), e.Body.Pos, middle(heart)
	from.Y += float64(e.Body.Size.Height) / 2
	to.Y += 0.5
	s.emit(e, "SHAKE")
	s.play(e, "minecraft:entity.creaking.sway", 1, 1, true)
	s.sound(l, to, "minecraft:block.creaking_heart.hurt", creakingHeartSound, creakingHeartVoice, 1)
	way := nbt.NewCompound().Put("target", doubles(to)).Put("color", creakingSapColor).Put("duration", creakingSapTicks)
	size := e.Body.Size
	s.env.Audience.Near(l, from, creakingSight, nil, &out.Particles{
		Type: s.data.ID(particleTypes, "minecraft:trail"), Options: way, At: from,
		Spread: [3]float32{size.Width / 4, size.Height / 4, size.Width / 4}, Count: creakingSap,
	})
	if f, ok := s.feeling.(resinous); ok {
		f.Bleed(l, heart)
	}
}

// CreakingAt lets a creaking appear that belongs to a heart. It returns nil when there is no room, or somebody objects.
func (s *Entities) CreakingAt(l *tick.Level, heart geom.BlockPos) *entity.Entity {
	kind, r := s.Types.ID("minecraft:creaking"), s.rooms[l.Index]
	if kind == registry.None {
		return nil
	}
	size, _ := s.Types.Size(kind, s.known.standing, false)
	for range creakingTries {
		p := geom.BlockPos{X: heart.X + s.rand.Int32N(2*creakingSide+1) - creakingSide, Z: heart.Z + s.rand.Int32N(2*creakingSide+1) - creakingSide}
		for p.Y = heart.Y + creakingUp; p.Y >= heart.Y-creakingUp; p.Y-- {
			below, _ := r.Blocks.Get(geom.BlockPos{X: p.X, Y: p.Y - 1, Z: p.Z})
			if s.terrain.Top(below) != 1 || s.terrain.Kind(below) == path.Leaves || !r.space.Free(size.At(middle(p)), entity.Stance{}) || s.wetAt(r.Blocks, middle(p)) {
				continue
			}
			e := s.newMob(kind, middle(p))
			m := e.Logic.(*Mob)
			m.Nature.(*Creaking).binds(s, m, heart)
			s.finish(e, l, Naturally)
			if !s.appear(e, l, Naturally) {
				return nil
			}
			s.play(e, "minecraft:entity.creaking.spawn", 1, 1, true)
			s.noise(e, noise.Place)
			return e
		}
	}
	return nil
}
