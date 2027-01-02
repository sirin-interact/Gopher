package entities

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	arrowHit  key.Key = "minecraft:arrow"
	thrown    key.Key = "minecraft:thrown"
	pearlFall key.Key = "minecraft:ender_pearl"

	eventArrowHit = 6 // code of out.Event

	mouthGap   = float64(float32(0.1)) // blocks below the eyes where projectiles start
	bowForce   = 3
	throwForce = 1.5
	pearlHurt  = 5
	chickOdds  = 8
	chickMany  = 32 // one of so many eggs with a chick has four
)

// Shot is a projectile that is about to fly.
type Shot struct {
	Kind   registry.ID // entity type
	By     *entity.Entity
	Item   item.Stack // empty for what is usual
	Weapon item.Stack
	At     geom.Vec3
	Way    geom.Vec3 // direction, of any length
	Force  float32   // blocks per tick
	Spread float32   // how far it may miss
	Damage float64   // of arrows, 0 for the usual one
	Crit   bool
	Pickup Pickup
	Pierce int8
	Fire   int32    // ticks
	Turn   float32  // degrees to the side, for ShootFrom
	Bow    *BowShot // nil for what no bow or crossbow shoots
	Thrown *Throw   // nil for what no player throws

	Dress func(*entity.Entity) // changes it before anybody else hears of it, may be nil

	costs *price // unless Bow or Thrown say that nothing is used up
}

// free reports whether a listener has decided that nothing is used up.
func (x *Shot) free() bool { return x.Bow != nil && !x.Bow.Uses || x.Thrown != nil && !x.Thrown.Uses }

// BowShot is what a listener may know about a shot from a bow. It can keep the arrow from being used up.
type BowShot struct {
	Bow, Arrow item.Stack
	Off        bool
	Force      float32
	Uses       bool
	Replaced   bool // by a projectile that somebody else takes care of
}

// Shoot lets a projectile fly. It returns nil when somebody objects, or the type is none.
func (s *Entities) Shoot(l *tick.Level, x Shot) *entity.Entity {
	if x.Kind < 0 || int(x.Kind) >= len(s.flights) || s.flights[x.Kind] == nil {
		return nil
	}
	e := s.Types.New(s.NewID(), s.newUUID(), x.Kind)
	p := &Projectile{
		Item: x.Item, Weapon: x.Weapon, Damage: x.Damage, Crit: x.Crit, Pickup: x.Pickup, Pierce: x.Pierce, Fire: x.Fire, flight: s.flights[x.Kind], dice: dice(s.rand.Uint64()),
	}
	switch {
	case p.Damage != 0:
	case p.flight.kept:
		p.Damage = tridentDamage
	default:
		p.Damage = arrowDamage
	}
	if p.Item.Count <= 0 && p.flight.fallback != "" {
		p.Item = s.one(p.flight.fallback)
	}
	p.Push, p.Power, p.Kindle = p.flight.push, 1, true
	if p.Item.Count > 0 && s.isRocket(x.Kind) {
		p.rocket = s.newRocket(p.Item)
	}
	if x.Weapon.Patch != nil {
		c := &loot.Context{Rand: s.rand, Tool: p.Item}
		p.Pierce = int8(min(max(s.env.Spells.Change(loot.Piercing, "", x.Weapon, float32(p.Pierce), c), 0), math.MaxInt8))
		for _, d := range s.env.Spells.Launched(nil, x.Weapon, c) {
			if d.Kind == loot.Ignites {
				p.Fire = max(p.Fire, int32(d.Amount*perSecond))
			}
		}
	}
	if p.Thud = p.usualThud(); s.isItem(x.Weapon, crossbow) {
		p.Thud = "minecraft:item.crossbow.hit"
	}
	if p.flight.kept {
		p.loyalty = s.loyalty(p.Item)
	}
	if x.By != nil {
		p.shooter, p.Owner = x.By.ID, x.By.UUID
	}
	e.Logic = p
	n := math.Sqrt(x.Way.X*x.Way.X + x.Way.Y*x.Way.Y + x.Way.Z*x.Way.Z)
	if n < tiny {
		n = 1
	}
	miss := func() float64 { return (s.rand.Float64() - s.rand.Float64()) * shotSpread * float64(x.Spread) }
	force := float64(x.Force)
	speed, ok := limited(geom.Vec3{X: (x.Way.X/n + miss()) * force, Y: (x.Way.Y/n + miss()) * force, Z: (x.Way.Z/n + miss()) * force})
	if !ok {
		return nil
	}
	b := &e.Body
	b.Pos, b.Vel = bounded(x.At), speed
	b.Rot = heading(speed)
	e.Next, e.Dim = *b, l.Dim.Key
	s.wrap(e, p)
	if p.flight.kept {
		s.mark(e, tridentClass, "ID_FOIL", s.glints(p.Item))
	}
	e.Dim = l.Dim.Key
	if x.Dress != nil {
		x.Dress(e)
	}
	by := LivingOf(x.By)
	lives := by != nil && !by.Dead()
	if p, ok := s.playerOf(x.By); ok && x.Thrown != nil && (!s.env.Listener.Throwing(p, e, x.Thrown) || !alive(x.By) || lives && by.Dead()) {
		return nil
	}
	if x.Bow != nil && x.By != nil {
		if !s.env.Listener.Bending(x.By, e, x.Bow) {
			return nil
		}
		if x.Bow.Replaced {
			if !x.free() && !x.costs.paid() {
				return nil
			}
			return e
		}
	}
	if !s.env.Listener.Launching(e, x.By) || !alive(e) || x.By != nil && !alive(x.By) || lives && by.Dead() {
		return nil
	}
	if x.free() {
		if p.Pickup == Anybody {
			p.Pickup = CreativeOnly
		}
	} else if !x.costs.paid() {
		return nil
	}
	s.enter(e, l)
	if x.By != nil {
		s.follow(e, x.By, p)
	}
	return e
}

const savedShot = "HasBeenShot"

// tellShot lets sculk hear that something was shot, where it is after its first tick. A plugin or a command that takes this back makes it hear so
// again.
func (s *Entities) tellShot(e *entity.Entity, x *Projectile, by *entity.Entity) {
	if x.told = true; by == nil || !s.in(s.roomOf(e), by) {
		by = e
	}
	s.noiseAt(by, noise.Shoot, e.Body.Pos)
}

// wrap shows what a thrown item or a dipped arrow looks like.
func (s *Entities) wrap(e *entity.Entity, x *Projectile) {
	if slot := s.Types.Of(e.Type, "Arrow", "ID_EFFECT_COLOR"); slot != entity.NoSlot {
		color := int32(-1)
		if effects, tint := s.potionIn(x.Item, 1); len(effects) > 0 {
			color = int32(uint32(tint) | arrowTint)
		}
		e.SetInt(slot, color)
	}
	if slot := s.wrapOf(e.Type); slot != entity.NoSlot && x.Item.Count > 0 {
		e.Set(slot, x.Item)
	}
	if x.flight.kept {
		s.mark(e, tridentClass, "ID_LOYALTY", int8(x.loyalty))
	}
	if x.rocket != nil {
		e.Switch(s.Types.Slot(rocketClass, "DATA_SHOT_AT_ANGLE"), x.rocket.aimed)
	}
}

const dipLasts = 600 // ticks that a stuck arrow keeps the effects it was dipped into

// wipes makes a dipped arrow an ordinary one.
func (s *Entities) wipes(e *entity.Entity, x *Projectile) {
	if !alive(e) || s.Types.Info(e.Type).Class != "Arrow" {
		return
	}
	switch had := s.part(x.Item, potionPart).(type) {
	case nil:
		return
	case *nbt.Compound:
		if had.Len() == 0 {
			return
		}
	}
	x.Item = s.one("minecraft:arrow")
	s.wrap(e, x)
	s.show(e, &out.EntityStatus{ID: int32(e.ID)}) // the event with the number 0
}

// wrapOf returns the field that shows the item of a thing that flies.
func (s *Entities) wrapOf(kind registry.ID) entity.Slot {
	for _, class := range [...]string{"ThrowableItemProjectile", "Fireball"} {
		if slot := s.Types.Of(kind, class, "DATA_ITEM_STACK"); slot != entity.NoSlot {
			return slot
		}
	}
	return s.Types.Of(kind, rocketClass, "DATA_ID_FIREWORKS_ITEM")
}

// Wrap changes the item that a projectile is made of, and that clients see. It returns false for everything else.
func (s *Entities) Wrap(e *entity.Entity, st item.Stack) bool {
	x, ok := e.Logic.(*Projectile)
	if !ok || x.flight.arrow {
		return false
	}
	if x.Item = st; x.rocket != nil {
		x.rocket.lasts = s.rocketLife(st)
	}
	if slot := s.wrapOf(e.Type); slot != entity.NoSlot {
		e.Replace(slot, st)
	}
	return true
}

// ShootFrom is Shoot from the eyes of a being, the way it looks. lift raises the shot by some degrees.
func (s *Entities) ShootFrom(by *entity.Entity, x Shot, lift float32) *entity.Entity {
	x.By, x.At = by, by.Body.Pos
	x.At.Y += float64(s.eye(by)) - mouthGap
	look := by.Body.Rot
	yaw, pitch := float64(look.Yaw+x.Turn)*math.Pi/180, float64(look.Pitch)*math.Pi/180
	x.Way = geom.Vec3{X: -math.Sin(yaw) * math.Cos(pitch), Y: -math.Sin(pitch - float64(lift)*math.Pi/180), Z: math.Cos(yaw) * math.Cos(pitch)}
	e := s.Shoot(s.Level(by), x)
	if r := s.roomOf(by); e != nil && r != nil && !r.set.LooseShots {
		known := by.Body.Vel
		if p, ok := by.Logic.(*Player); ok {
			known = p.went
		}
		if by.Body.OnGround {
			known.Y = 0
		}
		s.SetVelocity(e, plus(e.Body.Vel, known))
	}
	return e
}

// SetShooter says who shot a projectile that is not on its way yet.
func (s *Entities) SetShooter(e, by *entity.Entity) {
	if x, ok := e.Logic.(*Projectile); ok {
		x.shooter, x.Owner, x.away = by.ID, by.UUID, false
	}
}

func (s *Entities) shooterOf(e *entity.Entity, x *Projectile) *entity.Entity {
	return s.roomOf(e).owner(&x.shooter, x.Owner)
}

// owner finds who belongs to an id, or to a UUID when the id is not known yet.
func (r *room) owner(id *entity.ID, u entity.UUID) *entity.Entity {
	if by := r.ents.ByID(*id); alive(by) && (u == entity.UUID{} || by.UUID == u) {
		return by
	}
	if u != (entity.UUID{}) {
		if by := r.ents.ByUUID(u); alive(by) {
			*id = by.ID
			return by
		}
	}
	return nil
}

// shootsArrow is the shot of a skeleton.
func shootsArrow(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	o := s.roomOf(e).ents.ByID(d.other)
	if !alive(o) {
		return
	}
	at := e.Body.Pos
	at.Y += float64(m.eyes) - mouthGap
	way := geom.Vec3{X: o.Body.Pos.X - e.Body.Pos.X, Y: o.Body.Pos.Y + float64(o.Body.Size.Height)/3 - at.Y, Z: o.Body.Pos.Z - e.Body.Pos.Z}
	way.Y += math.Hypot(way.X, way.Z) * 0.2
	level := float64(s.env.Rules.Difficulty(s.Level(e)))
	shot := Shot{
		Kind: s.known.arrow, By: e, Weapon: m.Gear[MainHand], At: at, Way: way, Force: 1.6, Spread: float32(14 - 4*level),
		Damage: float64(d.n)*2 + level*0.11 + (s.rand.Float64()-s.rand.Float64())*0.57425,
	}
	arrow := s.one("minecraft:arrow")
	if off := m.Gear[OffHand]; off.Count > 0 && s.data.Tagged(itemTypes, "minecraft:arrows", off.Item) {
		arrow = off.WithCount(1)
	}
	if m.kind != nil && m.kind.darts != nil {
		arrow, shot.Fire = m.kind.darts(s, m, arrow)
	}
	shot.Kind, shot.Item = s.arrowKind(arrow), arrow
	shot.Bow = &BowShot{Bow: shot.Weapon, Arrow: arrow, Force: d.n}
	if s.Shoot(s.Level(e), shot) != nil {
		s.play(e, "minecraft:entity.skeleton.shoot", 1, 1/(s.rand.Float32()*0.4+0.8), true)
	}
}

// --- what players shoot and throw ---------------------------------------------------------------------------------------

// throws are the items that fly when a player uses them.
var throws = map[key.Key]struct {
	kind   key.Key
	lift   float32
	force  float32
	sound  key.Key
	player bool // the sound counts as one of a player, not of a peaceful being
}{
	"minecraft:snowball":          {"minecraft:snowball", 0, throwForce, "minecraft:entity.snowball.throw", false},
	"minecraft:ice_ball":          {"minecraft:ice_ball", 0, throwForce, "minecraft:entity.ice_ball.throw", true},
	"minecraft:egg":               {"minecraft:egg", 0, throwForce, "minecraft:entity.egg.throw", true},
	"minecraft:blue_egg":          {"minecraft:egg", 0, throwForce, "minecraft:entity.egg.throw", true},
	"minecraft:brown_egg":         {"minecraft:egg", 0, throwForce, "minecraft:entity.egg.throw", true},
	"minecraft:ender_pearl":       {"minecraft:ender_pearl", 0, throwForce, "minecraft:entity.ender_pearl.throw", false},
	"minecraft:experience_bottle": {"minecraft:experience_bottle", 20, 0.7, "minecraft:entity.experience_bottle.throw", false},
	"minecraft:splash_potion":     {"minecraft:splash_potion", 20, 0.5, "minecraft:entity.splash_potion.throw", true},
	"minecraft:lingering_potion":  {"minecraft:lingering_potion", 20, 0.5, "minecraft:entity.lingering_potion.throw", false},
	"minecraft:wind_charge":       {"minecraft:wind_charge", 0, throwForce, "minecraft:entity.wind_charge.throw", false},
}

// ThrowItem lets a player throw what it holds, such as a snowball. It returns false when that does not fly.
func (s *Entities) ThrowItem(p *Player, off bool) bool {
	slot := p.slot(off)
	st := p.Inventory.Get(slot)
	if !alive(p.Entity) || p.Dead() || p.Mode == Spectator || st.Count <= 0 {
		return false
	}
	how, ok := throws[s.data.Items[st.Item].Key]
	if !ok {
		return false
	}
	flying := st
	flying.Count = 1
	shot := Shot{Kind: s.Types.ID(how.kind), Item: flying, Force: how.force, Spread: 1, Thrown: &Throw{Item: st, Uses: true}, costs: &price{p, slot, st}}
	if s.ShootFrom(p.Entity, shot, how.lift) == nil {
		return false
	}
	source := sourceNeutral
	if how.player {
		source = sourcePlayers
	}
	s.sound(s.Level(p.Entity), p.Body.Pos, how.sound, source, 0.5, 0.4/(s.rand.Float32()*0.4+0.8))
	return true
}

// use takes one item out of a slot. It is false when a listener has put something else there, or nothing.
func (p *Player) use(slot int, was item.Stack) bool {
	if p.Abilities.Instabuild {
		return true
	}
	st := p.Inventory.Get(slot)
	if st.Count <= 0 || st.Item != was.Item {
		return false
	}
	p.Inventory.Set(slot, shrunk(st))
	return true
}

func (p *Player) slot(off bool) int {
	if off {
		return inventorySlots[OffHand]
	}
	return p.Held
}

// ammunition finds the arrows that a player would shoot with a weapon: in its hands first, then anywhere. Rockets only count in a hand, and for a crossbow.
func (s *Entities) ammunition(p *Player, weapon item.Stack) (slot int, ok bool) {
	rockets := s.isItem(weapon, crossbow)
	fits := func(i int, rocket bool) bool {
		st := p.Inventory.Get(i)
		return st.Count > 0 && (s.data.Tagged(itemTypes, "minecraft:arrows", st.Item) || rocket && s.isItem(st, rocketItem)) && s.env.Listener.Readying(p, weapon, st)
	}
	hands := [...]int{inventorySlots[OffHand], p.Held}
	for _, i := range hands {
		if fits(i, rockets) {
			return i, true
		}
	}
	for i := range allSlots {
		if i != hands[0] && i != hands[1] && fits(i, false) {
			return i, true
		}
	}
	return 0, false
}

// CanDraw reports whether a player has something to shoot with its bow.
func (s *Entities) CanDraw(p *Player, weapon item.Stack) bool {
	_, ok := s.ammunition(p, weapon)
	return ok || p.Abilities.Instabuild
}

// takeAmmunition finds what a player shoots with a weapon. free is set when it is not used up, slot is -1 when it comes from nowhere.
func (s *Entities) takeAmmunition(p *Player, weapon item.Stack) (arrow item.Stack, slot int, free, ok bool) {
	at, found := s.ammunition(p, weapon)
	if !found {
		return s.one("minecraft:arrow"), -1, true, p.Abilities.Instabuild
	}
	arrow = p.Inventory.Get(at).WithCount(1)
	used := float32(1)
	if weapon.Patch != nil {
		used = s.env.Spells.Change(loot.Ammunition, "", weapon, 1, &loot.Context{Rand: s.rand, Tool: arrow})
	}
	return arrow, at, p.Abilities.Instabuild || used <= 0, true
}

// arrowKind returns the entity that an arrow becomes.
func (s *Entities) arrowKind(arrow item.Stack) registry.ID {
	if s.isItem(arrow, "minecraft:spectral_arrow") {
		return s.Types.ID("minecraft:spectral_arrow")
	}
	return s.known.arrow
}

// ShootBow lets a player shoot the bow that it has drawn for some ticks. It returns false when nothing flies.
func (s *Entities) ShootBow(p *Player, off bool, ticks int32) bool {
	slot := p.slot(off)
	weapon, force := p.Inventory.Get(slot), drawn(ticks)
	if !alive(p.Entity) || p.Dead() || !s.isItem(weapon, bow) || float64(force) < 0.1 {
		return false
	}
	arrow, at, free, ok := s.takeAmmunition(p, weapon)
	if !ok {
		return false
	}
	shot := Shot{Kind: s.arrowKind(arrow), Item: arrow, Weapon: weapon, Force: force * bowForce, Spread: 1, Crit: force >= 1, Pickup: Anybody}
	if free {
		shot.Pickup = CreativeOnly
	}
	if at >= 0 {
		shot.costs = &price{p, at, arrow}
	}
	look := p.Body.Rot
	for i := range s.volley(weapon) {
		if shot.Turn = float32((i+1)/2) * crossbowPitch; i%2 == 1 {
			shot.Turn = -shot.Turn
		}
		if i > 0 { // only the one in the middle has cost something
			shot.Pickup, shot.costs = CreativeOnly, nil
		}
		shot.Bow = &BowShot{Bow: weapon, Arrow: arrow, Off: off, Force: force, Uses: i == 0 && !free}
		broke := false
		if s.ShootFrom(p.Entity, shot, 0) != nil {
			broke = s.blunt(p, slot, weapon, 1)
		} else if i == 0 {
			return false
		}
		if broke || p.gone() || p.Body.Rot != look {
			break
		}
	}
	s.play(p.Entity, "minecraft:entity.arrow.shoot", 1, 1/(s.rand.Float32()*0.4+1.2)+force*0.5, true)
	s.tally(p, weapon)
	return true
}

// volley returns how many projectiles a weapon shoots at once.
func (s *Entities) volley(st item.Stack) int {
	return int(min(max(s.env.Spells.Change(loot.ProjectileCount, "", st, 1, &loot.Context{Rand: s.rand, Tool: st}), 1), mostLoaded))
}

// collect lets a player take an arrow that is stuck.
func (s *Entities) collect(p *Player, e *entity.Entity, x *Projectile) {
	if !x.flight.arrow || !x.stuck && !x.returning || x.shake > 0 || x.Pickup == Nobody || x.Pickup == CreativeOnly && !p.Abilities.Instabuild ||
		x.flight.kept && x.Owner != (entity.UUID{}) && x.Owner != p.UUID {
		return
	}
	s.unseen = nil
	if x.Pickup == Anybody && !p.Abilities.Instabuild {
		if p.room(s, x.Item) <= 0 {
			return
		}
		st, ok := s.env.Listener.Taking(p, e, x.Item, max(x.Item.Count-p.room(s, x.Item), 0))
		if !ok || !alive(e) || p.gone() || p.room(s, st) < st.Count || p.Inventory.Give(st, p.Held).Count > 0 {
			return
		}
	}
	s.taken(e, p.Entity, 1)
	s.exitAs(e, entity.Discarded, Taken)
}

// --- what they do when they land ----------------------------------------------------------------------------------------

func hatches(s *Entities, e *entity.Entity, x *Projectile, victim *entity.Entity) {
	b := Burst{N: 1, Shown: s.rand.IntN(chickOdds) == 0, Kind: s.Types.ID("minecraft:chicken")}
	if s.rand.IntN(chickMany) == 0 {
		b.N = 4
	}
	if !b.Shown {
		b.N = 0
	}
	p, _ := s.playerOf(s.shooterOf(e, x))
	s.env.Listener.Bursting(e, p, victim, &b)
	kind := b.Kind
	if !b.Shown || !alive(e) || kind < 0 || int(kind) >= len(s.data.Entities) || !s.Types.Info(kind).Is("Mob") {
		return
	}
	for range min(b.N, mostChicks) {
		if !alive(e) {
			return
		}
		chick := s.newMob(kind, e.Body.Pos)
		if s.Types.Info(kind).Class == "Chicken" {
			s.outOfEgg(chick, x.Item)
		} else {
			s.finish(chick, s.Level(e), Thrown)
		}
		s.SetGrowth(chick, -childhood)
		chick.Body.Rot = geom.Rot{Yaw: e.Body.Rot.Yaw}
		chick.Next = chick.Body
		s.appear(chick, s.Level(e), Thrown)
	}
}

// outOfEgg gives a chick the look that its egg stands for. Nothing about it is up to chance.
func (s *Entities) outOfEgg(e *entity.Entity, egg item.Stack) {
	look, _ := s.part(egg, chickPart).(string)
	if look == "" {
		look = "minecraft:temperate"
	}
	m := e.Logic.(*Mob)
	e.Extra.Put("variant", string(key.Full(look)))
	if b := s.breeds[e.Type]; b != nil && len(b.voices) > 0 {
		e.Extra.Put("sound_variant", "minecraft:classic")
	}
	s.SetHealth(e, float32(m.Value(s.known.maxHealth)))
	s.present(e, m)
}

// PearlOf returns who threw an ender pearl, or nil for everything else.
func (s *Entities) PearlOf(e *entity.Entity) *entity.Entity {
	if x, ok := e.Logic.(*Projectile); ok && s.Types.Info(e.Type).Class == "ThrownEnderpearl" {
		if by := s.throwerOf(e, x); by != nil && LivingOf(by) != nil && !LivingOf(by).Dead() {
			return by
		}
	}
	return nil
}

// carries takes who threw a pearl to where it landed.
func carries(s *Entities, e *entity.Entity, x *Projectile, _ *entity.Entity) {
	by, l := s.throwerOf(e, x), s.Level(e)
	if i := slices.IndexFunc(s.players, func(p *Player) bool { return p.UUID == x.Owner }); by == nil && i >= 0 && !s.roomOf(e).set.LoosePearls {
		by = s.players[i].Entity // from another level
	}
	if by == nil || LivingOf(by) == nil || LivingOf(by).Dead() {
		return
	}
	at := x.start
	if !isPlayer(by) { // plugins decide first whether a player goes there
		if s.Dismount(by); !alive(by) {
			return
		}
	}
	if by = s.Teleport(by, Place{Level: l, Pos: at, Rot: by.Body.Rot}, "ENDER_PEARL"); by == nil {
		return
	}
	s.sound(l, at, "minecraft:entity.player.teleport", sourcePlayers, 1, 1)
	s.noise(by, noise.Teleport)
	s.Hurt(by, Source{Type: s.Damage(pearlFall).Type, Direct: e}, pearlHurt)
}

func teaches(s *Entities, e *entity.Entity, x *Projectile, victim *entity.Entity) {
	b := Burst{N: 3 + s.rand.Int32N(5) + s.rand.Int32N(5), Shown: true}
	s.env.Listener.Bursting(e, nil, victim, &b)
	if !alive(e) {
		return
	}
	if b.Shown {
		s.happen(s.Level(e), blockAt(e.Body.Pos), "PARTICLES_SPELL_POTION_SPLASH", lessonTint)
	}
	s.award(s.Level(e), e.Body.Pos, b.N, orbOrigin{reason: "EXP_BOTTLE", source: e.UUID, trigger: x.Owner})
}

const (
	lessonTint = -13083194
	mostChicks = 127
)

// evades lets an enderman jump away from something that hurts it or flies at it.
func (s *Entities) evades(e *entity.Entity, m *Mob) bool {
	if e.Vehicle != 0 || !s.env.Listener.Escaping(e, FromShots) || !alive(e) || m.Dead() {
		return false
	}
	for range 64 {
		if s.flees(e) {
			return true
		}
	}
	return false
}

// flees tries once to let an enderman jump somewhere.
func (s *Entities) flees(e *entity.Entity) bool {
	if e.Vehicle != 0 {
		return false
	}
	r := s.roomOf(e)
	at := plus(e.Body.Pos, geom.Vec3{X: (s.rand.Float64() - 0.5) * 2 * jumpSide, Y: float64(s.rand.Int32N(jumpUp) - jumpUp/2), Z: (s.rand.Float64() - 0.5) * 2 * jumpSide})
	spot, ok := s.landing(r, r.space, e.Body.Size, at)
	if ok = ok && s.endermanLikes(r, e.Body.Size, spot); ok {
		jumpsAway(s, e, nil, &deed{at: spot})
	}
	return ok
}

// --- saved forms --------------------------------------------------------------------------------------------------------

func (x *Projectile) save(s *Entities, e *entity.Entity, c *nbt.Compound) {
	if x.Owner != (entity.UUID{}) {
		c.Put("Owner", uuidInts(x.Owner))
	}
	note(c, "Fire", short(x.Fire), x.Fire == 0)
	note(c, "LeftOwner", switched(x.away), !x.away)
	c.PutBool(savedShot, x.told)
	if !x.flight.arrow {
		switch {
		case x.rocket != nil:
			x.rocket.save(s, x, c)
		case x.Item.Count > 0:
			c.Put("Item", s.env.Items.Encode(x.Item))
		}
		if x.flight.push != 0 || x.flight.gusts {
			c.Put("acceleration_power", x.Push)
		}
		if x.flight.steers != nil {
			x.saveWay(c)
		}
		if x.flight.burns {
			note(c, "ExplosionPower", int8(x.Power), s.Types.Info(e.Type).Class != "LargeFireball")
			note(c, "yield", x.Power, true)
			note(c, "incendiary", switched(x.Kindle), true)
		}
		return
	}
	c.Put("damage", x.Damage).Put("pickup", int8(x.Pickup)).Put("life", short(x.life)).PutBool("inGround", x.stuck).PutBool("crit", x.Crit)
	c.Put("shake", int8(x.shake)).Put("PierceLevel", x.Pierce).Put(savedThud, string(x.Thud))
	if x.flight.kept {
		c.PutBool("DealtDamage", x.dealt)
		if c.Delete(savedTrident); x.Damage != tridentDamage {
			c.Put(savedTrident, x.Damage)
		}
	}
	if x.Item.Count > 0 {
		c.Put("item", s.env.Items.Encode(x.Item))
	}
	if x.Weapon.Count > 0 {
		c.Put("weapon", s.env.Items.Encode(x.Weapon))
	}
}

const savedThud = "SoundEvent"

func (s *Entities) loadProjectile(e *entity.Entity, c *nbt.Compound) {
	x := &Projectile{flight: s.flights[e.Type], dice: dice(s.rand.Uint64())}
	id, _ := c.Get("Owner")
	x.Owner, _ = entity.ReadUUID(id)
	x.Fire = number(c, "Fire", 0)
	name := "Item"
	if x.flight.arrow {
		name = "item"
		x.Damage, x.Pickup, x.life = decimal(c, "damage", arrowDamage), Pickup(min(max(number(c, "pickup", 0), 0), int32(CreativeOnly))), number(c, "life", 0)
		if x.flight.kept {
			x.Damage = decimal(c, savedTrident, tridentDamage) // whatever the game has noted
		}
		x.stuck, _ = c.Bool("inGround")
		x.dealt, _ = c.Bool("DealtDamage")
		x.Crit, _ = c.Bool("crit")
		x.shake, x.Pierce = number(c, "shake", 0), int8(min(max(number(c, "PierceLevel", 0), 0), math.MaxInt8))
		x.in, x.held = blockAt(e.Body.Pos), unknownState
		x.Weapon, x.Thud = s.savedStack(c, "weapon"), x.usualThud()
		if name, ok := c.String(savedThud); ok && s.data.ID(sounds, key.Full(name)) >= 0 {
			x.Thud = key.Full(name)
		}
	}
	push := x.flight.push
	if x.flight.gusts {
		push = ballPush
	}
	x.Push = decimal(c, "acceleration_power", push)
	if x.flight.steers != nil {
		x.loadWay(c)
	}
	if blue, _ := c.Bool("dangerous"); blue {
		x.Drag = BlueDrag
	}
	x.Power = float32(min(max(decimal(c, "yield", decimal(c, "ExplosionPower", 1)), 0), mostYield))
	kindle, known := c.Bool("incendiary")
	x.Kindle = kindle || !known
	if s.isRocket(e.Type) {
		name = savedRocket
	}
	if x.Item = s.savedStack(c, name); x.Item.Count <= 0 && x.flight.fallback != "" {
		x.Item = s.one(x.flight.fallback)
	}
	if x.flight.kept {
		x.loyalty = s.loyalty(x.Item)
	}
	if s.isRocket(e.Type) {
		x.loadRocket(s, c)
	}
	x.away, _ = c.Bool("LeftOwner")
	told, said := c.Bool(savedShot)
	x.told = told || !said && e.Age > 0
	e.Logic = x
	s.dressUp(e)
	s.wrap(e, x)
}

// unknownState is no block state, so that a loaded arrow looks what holds it.
const unknownState = registry.State(math.MaxUint32)

func (s *Entities) savedStack(c *nbt.Compound, name string) item.Stack {
	saved, ok := c.Compound(name)
	if !ok {
		return item.Stack{}
	}
	st, err := s.env.Items.Decode(saved)
	if err != nil {
		return item.Stack{}
	}
	return st
}
