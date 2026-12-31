package entities

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const (
	creakingWakesAt = 12.0 // blocks to a player who looks at it
	creakingSeen    = 32.0 // blocks from which a look holds it
	creakingGlance  = 0.5  // cosine of the angle between a look and the way to it
	creakingPause   = 40   // ticks between two blows
	creakingBored   = 20   // ticks between two looks whether anybody is left

	creakingStrays   = 32.0          // blocks from its heart from which it turns back
	creakingLost     = 34.0          // blocks from its heart from which it falls apart
	creakingCrumbles = 46            // ticks
	creakingSqueezed = 5 * perSecond // ticks in the place of a player that it stands
	creakingSways    = 5 * perSecond // ticks between two hits that its heart feels
	creakingWeb      = 0.5           // speed below which cobwebs hold it, which bushes and snow do not
	creakingSide     = 16            // blocks from its heart where it appears
	creakingUp       = 8             // the same upwards
	creakingTries    = 5             // columns
	creakingSplints  = 100           // particles of wood
	creakingEmbers   = 10            // the same of its heart
	creakingSight    = 32.0          // blocks from which one sees them
	creakingFling    = 4903          // data version of 26.2, where a weapon pushes one that somebody looks at

	creakingHeart = "CreakingHeartBlock"
)

// lucent are the classes of blocks that hide a creaking from nobody.
var lucent = []string{
	"IronBarsBlock", "PowderSnowBlock", "StainedGlassBlock", "StainedGlassPaneBlock", "TintedGlassBlock", "TransparentBlock", "WaterloggedTransparentBlock",
	"WeatheringCopperBarsBlock", "WeatheringCopperGrateBlock",
}

// lucid are the blocks of a level without those.
type lucid struct {
	world.Blocks
	data *registry.Data
}

func (x *lucid) Get(p geom.BlockPos) (registry.State, bool) {
	state, ok := x.Blocks.Get(p)
	if ok && slices.Contains(lucent, x.data.BlockOf(state).Class) {
		return 0, true
	}
	return state, ok
}

// Creaking is what is special about a creaking. One with a heart lives as long as that does.
type Creaking struct {
	Home *geom.BlockPos // its heart, nil without one

	awake   bool  // hunts
	stiff   bool  // is not allowed to move, as others see it
	still   bool  // the same in the last tick
	crumbs  int32 // ticks until it has fallen apart, once somebody has broken its heart
	stuck   int32 // ticks in the place of a player
	swayed  int32 // its age from which on its heart feels a hit again
	checked int32 // one more than its age when it was looked for the two below
	held    bool  // by the look of somebody
	noticed bool  // by somebody close by
}

// resinous are blocks with hearts.
type resinous interface {
	// Beats reports whether a heart belongs to a creaking. Bleed tells it that somebody has hit that one.
	Beats(l *tick.Level, heart geom.BlockPos, e *entity.Entity) bool
	Bleed(l *tick.Level, heart geom.BlockPos, e *entity.Entity)
}

func (x *Creaking) load(_ *Entities, _ *entity.Entity, c *nbt.Compound) {
	v, _ := c.Get("home_pos")
	if at, ok := v.([]int32); ok && len(at) == 3 {
		x.Home = &geom.BlockPos{X: at[0], Y: at[1], Z: at[2]}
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

func creaking() *species {
	awake := func(t *thought) bool { return t.m.Nature.(*Creaking).awake }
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
		x := m.Nature.(*Creaking)
		switch {
		case sound == "hurt":
			return "minecraft:entity.hostile.hurt", 1, 1
		case sound == "ambient" && !x.awake:
			return "", 0, 0
		case sound == "death" && x.crumbs > 0:
			sound = "twitch"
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
	x.checked, x.held, x.noticed = t.e.Age+1, false, false
	eyes := t.b.Pos
	eyes.Y += float64(t.m.eyes)
	for _, g := range t.w.humans(creakingSeen) {
		p, far := t.w.room.players[g.who], between(g.at, t.b.Pos)
		near := far <= creakingWakesAt*creakingWakesAt
		if x.held && (x.noticed || !near) { // another look changes nothing
			continue
		}
		if p.Mode != Survival && p.Mode != Adventure || far > creakingSeen*creakingSeen || !t.w.s.creakingSeenBy(p, eyes) || !t.creakingShows(p) {
			continue
		}
		x.noticed = x.noticed || near
		head := p.Gear[Head]
		x.held = x.held || head.Count <= 0 || !t.w.s.data.Tagged(itemTypes, "minecraft:gaze_disguise_equipment", head.Item)
	}
	return x.held
}

// creakingShows reports whether nothing hides a creaking from a player. Glass and bars do not.
func (t *thought) creakingShows(p *Player) bool {
	w := t.w
	w.lucid = lucid{Blocks: w.room.Blocks, data: w.s.data}
	w.space.Blocks = &w.lucid
	shows := t.sees(p.Entity)
	w.space.Blocks = w.room.Blocks
	return shows
}

// creakingSeenBy reports whether a player looks more or less at a place.
func (s *Entities) creakingSeenBy(p *Player, at geom.Vec3) bool {
	from := p.Body.Pos
	from.Y += float64(s.eye(p.Entity))
	look := geom.Rot{Yaw: p.Body.HeadYaw, Pitch: p.Body.Rot.Pitch}.Direction()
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
	g := fightsWith(rank, 1, nil, fighting{pause: creakingPause, hit: creakingStrikes})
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
	if x.Home == nil {
		return
	}
	if x.stuck++; !t.creakingSqueezed() {
		x.stuck = 0
	}
	if t.creakingOrphaned(*x.Home) {
		t.plan(deed{do: creakingWithers})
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
	at := plus(b.Pos, geom.Rot{Yaw: b.HeadYaw, Pitch: b.Rot.Pitch}.Direction())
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

func (t *thought) creakingSqueezed() bool {
	box := t.b.Box()
	return slices.ContainsFunc(t.w.humans(nearSight), func(g human) bool { return entity.Overlap(box, t.w.room.players[g.who].Body.Box()) })
}

// creakingOrphaned reports whether the heart of a creaking is gone, or belongs to another one. One that somebody has sent so far away that
// its heart is not loaded has lost it, too.
func (t *thought) creakingOrphaned(heart geom.BlockPos) bool {
	r, s := t.w.room, t.w.s
	state, loaded := r.Blocks.Get(heart)
	if !loaded {
		return between(t.b.Pos, middle(heart)) > creakingLost*creakingLost
	}
	f, ok := s.feeling.(resinous)
	return s.data.BlockOf(state).Class != creakingHeart || ok && !f.Beats(r.Level, heart, t.e)
}

func creakingWithers(s *Entities, e *entity.Entity, _ *Mob, _ *deed) { s.SetHealth(e, 0) }

// Bound reports whether a being belongs to a place that it cannot leave through a portal.
func Bound(e *entity.Entity) bool {
	m, ok := e.Logic.(*Mob)
	if !ok {
		return false
	}
	x, ok := m.Nature.(*Creaking)
	return ok && x.Home != nil
}

// CreakingHolds reports whether a creaking can stay with its heart, which looks after it from time to time.
func (s *Entities) CreakingHolds(e *entity.Entity, night bool) bool {
	m, ok := e.Logic.(*Mob)
	if !ok {
		return false
	}
	x, ok := m.Nature.(*Creaking)
	return ok && x.Home != nil && x.stuck <= creakingSqueezed && between(e.Body.Pos, middle(*x.Home)) <= creakingLost*creakingLost && (night || m.Stays)
}

func creakingStiffens(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	x := m.Nature.(*Creaking)
	x.stiff = d.n > 0
	x.show(s, e)
	name := key.Key("minecraft:entity.creaking.unfreeze")
	if x.stiff {
		name = "minecraft:entity.creaking.freeze"
	}
	s.play(e, name, 1, s.voice(), true)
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
	s.play(e, name, 1, s.voice(), true)
}

// CreakingBreaks lets a creaking fall apart whose heart somebody has broken. A player gets the kill. One that may not die lives on
// without a heart.
func (s *Entities) CreakingBreaks(e, by *entity.Entity) {
	m, ok := e.Logic.(*Mob)
	if !ok || m.Dead() {
		return
	}
	if x, ok := m.Nature.(*Creaking); ok {
		x.crumbs = creakingCrumbles
		x.show(s, e)
		s.SetHealth(e, 0)
		if s.die(e, &m.Living, Source{Type: s.Damage(playerAttack).Type, By: by}); alive(e) && !m.Dead() { // somebody objects
			x.crumbs, x.Home = 0, nil
			x.show(s, e)
			s.mark(e, "Creaking", "HOME_POS", x.Home)
		}
	}
}

// CreakingFalls takes a creaking away.
func (s *Entities) CreakingFalls(e *entity.Entity) {
	at, size := e.Body.Pos, e.Body.Size
	at.Y += float64(size.Height) / 2
	splints := out.Particles{Type: s.data.ID(particleTypes, "minecraft:block_crumble"), At: at, Spread: [3]float32{size.Width * 0.3, size.Height * 0.3, size.Width * 0.3}}
	wood, heart := splints, splints
	wood.Options, wood.Count = s.plainState("minecraft:pale_oak_wood"), creakingSplints
	state := s.plainState("minecraft:creaking_heart")
	state, _ = s.data.BlockOf(state).With(state, "creaking_heart_state", "awake")
	heart.Options, heart.Count = state, creakingEmbers
	for _, m := range []*out.Particles{&wood, &heart} {
		s.env.Audience.Near(s.Level(e), at, creakingSight, nil, m)
	}
	s.play(e, "minecraft:entity.creaking.death", 1, s.voice(), true)
	s.exit(e, entity.Killed)
}

// creakingCrumbles is what goes on in one that falls apart.
func (t *thought) creakingCrumbles(x *Creaking) {
	t.m.DeadFor = 1
	if x.crumbs--; x.crumbs == 0 {
		t.plan(deed{do: func(s *Entities, e *entity.Entity, _ *Mob, _ *deed) { s.CreakingFalls(e) }})
	}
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
	if e.Age >= x.swayed && (h.By != nil || h.Direct != nil) {
		x.swayed = e.Age + creakingSways
		s.emit(e, "SHAKE")
		s.play(e, "minecraft:entity.creaking.sway", 1, s.voice(), true)
		if f, ok := s.feeling.(resinous); ok && creakingHurtBy(h.By) {
			f.Bleed(s.Level(e), *x.Home, e)
		}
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

// creakingYields lets the weapon of a player push a creaking that it cannot hurt, but none that may not move or falls apart.
func (s *Entities) creakingYields(e, by *entity.Entity, points float32) {
	if m, ok := e.Logic.(*Mob); ok && !m.Dead() {
		if x, ok := m.Nature.(*Creaking); ok && x.Home != nil && (!x.stiff || s.data.Version.Data == creakingFling) {
			s.shove(e, by, points)
		}
	}
}

// creakingStands reports whether a creaking can appear on the block below a place: on any full top but leaves, with nothing wet around it.
func (s *Entities) creakingStands(r *room, p geom.BlockPos) bool {
	below, _ := r.Blocks.Get(geom.BlockPos{X: p.X, Y: p.Y - 1, Z: p.Z})
	if s.terrain.Top(below) != 1 || s.data.States[below].Sturdy>>(3*uint(geom.Up))&1 == 0 || s.terrain.Kind(below) == path.Leaves {
		return false
	}
	for y := range 3 {
		if s.wetAt(r.Blocks, plus(middle(p), geom.Vec3{Y: float64(y)})) {
			return false
		}
	}
	return true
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
			if !s.creakingStands(r, p) || !r.space.Free(size.At(middle(p)), entity.Stance{}) {
				continue
			}
			e := s.newMob(kind, middle(p))
			m := e.Logic.(*Mob)
			m.Nature.(*Creaking).Home = &heart
			s.finish(e, l, Naturally)
			if !s.appear(e, l, Naturally) {
				return nil
			}
			s.show(e, &out.EntityStatus{ID: int32(e.ID), Code: s.known.poof})
			s.play(e, "minecraft:entity.creaking.ambient", 1, s.voice(), true)
			s.play(e, "minecraft:entity.creaking.spawn", 1, s.voice(), true)
			s.noise(e, noise.Place)
			return e
		}
	}
	return nil
}
