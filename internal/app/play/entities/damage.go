package entities

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const damageTypes = "minecraft:damage_type"

// Damage types the package deals out itself.
const (
	Fall       key.Key = "minecraft:fall"
	stalagmite key.Key = "minecraft:stalagmite"
	inFire     key.Key = "minecraft:in_fire"
	onFire     key.Key = "minecraft:on_fire"
	campfire   key.Key = "minecraft:campfire"
	inLava     key.Key = "minecraft:lava"
	cactus     key.Key = "minecraft:cactus"
	berryBush  key.Key = "minecraft:sweet_berry_bush"
	hotFloor   key.Key = "minecraft:hot_floor"
	drowning   key.Key = "minecraft:drown"
	starving   key.Key = "minecraft:starve"
	inWall     key.Key = "minecraft:in_wall"
	intoWall   key.Key = "minecraft:fly_into_wall"
	belowWorld key.Key = "minecraft:out_of_world"
	Killed     key.Key = "minecraft:generic_kill"
	anything   key.Key = "minecraft:generic"
	magic      key.Key = "minecraft:magic"

	indirectMagic key.Key = "minecraft:indirect_magic"
	tridentHit    key.Key = "minecraft:trident"
	withering     key.Key = "minecraft:wither"
)

// Manner tells damage apart that is of one type for the game and has several names for plugins.
type Manner uint8

const (
	Plain    Manner = iota
	Swept           // by a sword that has hit somebody next to them
	Poisoned        // by the effect
	Melted          // like a snow golem where it is too warm
	Touched         // by the block of the source
)

// Source says what hurts somebody.
type Source struct {
	Type   registry.ID
	By     *entity.Entity // who is to blame, nil for nobody
	Direct *entity.Entity // what hit when it was not By itself, such as an arrow
	At     *geom.Vec3     // where it came from without an entity
	from   *geom.Vec3     // where the attacker was, if it has moved on since

	Critical bool // by a player who falls, or an arrow of a bow that was drawn to the end
	alone    bool // nobody has shot what hit, so it is to blame itself
	late     bool // while an earlier hit still protected from it, so that no mob cries out, unless a command kills it

	kindles int32 // ticks that somebody burns for whom it hurts

	Manner Manner
	Block  geom.BlockPos
}

// touching names the block that hurts whoever touches it.
func (x Source) touching(block geom.BlockPos) Source {
	x.Manner, x.Block = Touched, block
	return x
}

// Damage returns a source without anybody to blame.
func (s *Entities) Damage(name key.Key) Source { return Source{Type: s.data.ID(damageTypes, name)} }

func (x *Source) position() (geom.Vec3, bool) {
	switch {
	case x.At != nil:
		return *x.At, true
	case x.from != nil:
		return *x.from, true
	case x.Direct != nil:
		return x.Direct.Body.Pos, true
	case x.By != nil:
		return x.By.Body.Pos, true
	}
	return geom.Vec3{}, false
}

// hurt is what there is to know about a damage type.
type hurt struct {
	message    string
	sound      key.Key // of a player it hurts, "" for the usual one
	exhaustion float32
	always     bool   // depends on the difficulty whoever caused it
	byMobs     bool   // depends on the difficulty when a mob caused it
	told       string // what kind of message tells of a death by it, "" for the usual one

	fire, fall, drowning, freezing           bool
	ignoresArmor, ignoresEffects             bool
	ignoresResistance, ignoresShields        bool
	ignoresEnchantments, ignoresInvulnerable bool
	ignoresCooldown, noKnockback, noImpact   bool
	onHelmet, blast, deepest                 bool
}

var painSounds = map[string]key.Key{
	"thorns":   "minecraft:enchant.thorns.hit",
	"drowning": "minecraft:entity.player.hurt_drown",
	"burning":  "minecraft:entity.player.hurt_on_fire",
	"poking":   "minecraft:entity.player.hurt_sweet_berry_bush",
	"freezing": "minecraft:entity.player.hurt_freeze",
}

func (s *Entities) readDamageTypes() {
	r := s.data.Reg[damageTypes]
	if r == nil {
		return
	}
	s.hurts = make([]hurt, len(r.Keys))
	for i := range s.hurts {
		h, id := &s.hurts[i], registry.ID(i)
		if i < len(r.Values) {
			v := r.Values[i]
			h.message, _ = v.String("message_id")
			exhaustion, _ := v.Float64("exhaustion")
			h.exhaustion = float32(exhaustion)
			scaling, _ := v.String("scaling")
			h.always, h.byMobs = scaling == "always", scaling == "when_caused_by_living_non_player"
			h.told, _ = v.String("death_message_type")
			effects, _ := v.String("effects")
			h.sound = painSounds[effects]
		}
		for tag, to := range map[key.Key]*bool{
			"is_fire": &h.fire, "is_fall": &h.fall, "is_drowning": &h.drowning, "is_freezing": &h.freezing,
			"bypasses_armor": &h.ignoresArmor, "bypasses_effects": &h.ignoresEffects, "bypasses_resistance": &h.ignoresResistance, "bypasses_shield": &h.ignoresShields,
			"bypasses_enchantments": &h.ignoresEnchantments, "bypasses_invulnerability": &h.ignoresInvulnerable,
			"bypasses_cooldown": &h.ignoresCooldown, "no_knockback": &h.noKnockback, "no_impact": &h.noImpact,
			"damages_helmet": &h.onHelmet, "is_explosion": &h.blast, "always_most_significant_fall": &h.deepest,
		} {
			*to = s.data.Tagged(damageTypes, "minecraft:"+tag, id)
		}
	}
}

func (s *Entities) hurtOf(t registry.ID) *hurt {
	if t < 0 || int(t) >= len(s.hurts) {
		return &hurt{message: "generic"}
	}
	return &s.hurts[t]
}

const (
	hurtPause    = 20 // ticks after a hit
	hitPush      = float64(float32(0.4))
	helmetShare  = 0.75
	armorDivisor = 25
	freezeExtra  = 5
	wearDivisor  = 4
	blameTicks   = 100
	fright       = 40 // ticks
)

// Hurt damages an entity and reports whether that did anything. The entity may be gone afterwards.
func (s *Entities) Hurt(e *entity.Entity, src Source, amount float32) bool {
	if !alive(e) || s.leaves(e) { // or a fish that a bucket has caught would leave its loot as well
		return false
	}
	switch l := e.Logic.(type) {
	case *Stand:
		return s.hurtStand(e, l, src, amount)
	case *Hanging:
		return s.hurtHanging(e, l, src, amount)
	case *Knot:
		return s.hurtKnot(e, src)
	case *Cushion:
		return s.hurtCushion(e, src, amount)
	case *Crystal:
		return s.hurtCrystal(e, l, src, amount)
	case being:
		return s.hurtLiving(e, l.living(), src, amount)
	case thing:
		return s.hurtThing(e, l, src, amount)
	case vessel:
		return s.hurtVessel(e, l, src, amount)
	case *Projectile:
		return s.hitBack(e, l, src)
	}
	return false
}

// Blow is Hurt by an explosion. It reports whether e may fly away: not when a listener protects it from the damage.
func (s *Entities) Blow(e *entity.Entity, src Source, amount float32) bool {
	_, cart := entityLogic[*Cart](src.Direct)
	if (cart || LivingOf(src.Direct) != nil) && s.Mates(e, src.Direct) {
		return true
	}
	s.protected = nil
	s.Hurt(e, src, amount)
	return s.protected != e
}

func (s *Entities) permits(e *entity.Entity, h *Hit) bool {
	ok := s.env.Listener.Hurting(e, h) && !h.Refused
	if !ok && !h.Warded {
		s.protected = e
	}
	return ok
}

// thing is an entity without a life of its own that breaks when it takes too much damage.
type thing interface {
	survives(s *Entities, damage registry.ID) bool
	wear(e *entity.Entity, amount float32) (left int32)
}

func (s *Entities) hurtThing(e *entity.Entity, l thing, src Source, amount float32) bool {
	about := s.hurtOf(src.Type)
	if about.fire && s.Types.Info(e.Type).FireImmune || l.survives(s, src.Type) {
		return false
	}
	if by, _ := s.playerOf(src.By); !about.ignoresInvulnerable && (by == nil || by.Mode != Creative) {
		if lasts, _ := e.Extra.Bool("Invulnerable"); lasts {
			return false
		}
	}
	h := Hit{Source: src, Amount: amount}
	if !s.permits(e, &h) || !alive(e) {
		return false
	}
	left := l.wear(e, countable(h.Amount))
	if left <= 0 || e.Age%hissPause == 0 {
		s.hiss(e, src.Type)
	}
	if left <= 0 {
		s.exit(e, entity.Killed)
		if it, ok := l.(*Item); ok {
			s.spill(e, it.Stack)
		}
	}
	return true
}

const mostSpilled = 256 // stacks

// spill lets the content of a shulker box or bundle fall out that is destroyed.
func (s *Entities) spill(e *entity.Entity, st item.Stack) {
	l, n := s.Level(e), 0
	if l == nil {
		return
	}
	for _, part := range [...]part{containerPart, bundlePart} {
		list, _ := s.part(st, part).(*nbt.List)
		for c := range compounds(list) {
			if slot, ok := c.Compound("item"); ok && part == containerPart {
				c = slot
			}
			if n++; n > mostSpilled {
				return
			}
			if one, err := s.env.Items.Decode(c); err == nil && one.Count > 0 {
				s.DropItem(l, e.Body.Pos, geom.Vec3{}, one, 0)
			}
		}
	}
}

// worn returns the health that is left after damage.
func worn(health int32, amount float32) int32 {
	return int32(min(max(float64(float32(health)-amount), math.MinInt32), math.MaxInt32))
}

// countable turns what is no number into the most damage there is.
func countable(amount float32) float32 {
	if !(amount <= math.MaxFloat32) {
		return math.MaxFloat32
	}
	return max(amount, 0)
}

const hissPause = 10 // ticks between the sounds of a thing in lava

func (s *Entities) hiss(e *entity.Entity, damage registry.ID) {
	if damage == s.Damage(inLava).Type {
		s.play(e, "minecraft:entity.generic.burn", 0.4, 2+s.rand.Float32()*0.4, true)
	}
}

func (s *Entities) spared(e *entity.Entity, l *Living, src *Source, h *hurt) bool {
	by, _ := s.playerOf(src.By)
	if !h.ignoresInvulnerable && (e.Age < l.immune || l.Invulnerable && (by == nil || by.Mode != Creative)) {
		return true
	}
	if s.spellbound(e, l, src) || h.fire && s.Types.Info(e.Type).FireImmune && !s.ghastOwn(e, src) || h.fall && s.data.Tagged(entityTypes, "minecraft:fall_damage_immune", e.Type) {
		return true
	}
	p, ok := e.Logic.(*Player)
	if !ok {
		return false
	}
	if (p.Abilities.Invulnerable || p.Away) && !h.ignoresInvulnerable {
		return true
	}
	level := s.Level(e)
	return h.drowning && !s.rule(level, "minecraft:drowning_damage") || h.fall && !s.rule(level, "minecraft:fall_damage") ||
		h.fire && !s.rule(level, "minecraft:fire_damage") || h.freezing && !s.rule(level, "minecraft:freeze_damage") ||
		by != nil && by != p && !s.rule(level, "minecraft:pvp")
}

// byDifficulty scales what a player suffers.
func (s *Entities) byDifficulty(l *tick.Level, src *Source, h *hurt, amount float32) float32 {
	_, byPlayer := s.playerOf(src.By)
	if !h.always && (!h.byMobs || src.By == nil || byPlayer || LivingOf(src.By) == nil) {
		return amount
	}
	switch s.env.Rules.Difficulty(l) {
	case peaceful:
		return 0
	case easy:
		return min(amount/2+1, amount)
	case hard:
		return amount * 3 / 2
	}
	return amount
}

const (
	peaceful uint8 = iota
	easy
	normal
	hard
)

func (h *Hit) over(x Harm) {
	if h.Done != nil {
		h.Done(x)
	}
}

// pushesAnyway reports whether something throws players back also without damage, as snowballs do since 26.4.1.
func (s *Entities) pushesAnyway(src *Source) bool {
	x, ok := entityLogic[*Projectile](src.Direct)
	return ok && s.Types.Info(src.Direct.Type).Class == "Snowball" && s.data.Tagged(itemTypes, "minecraft:knocks_back_players_even_with_zero_damage", x.Item.Item)
}

// goesOn reports whether a being still lives the life that was hit. Everybody who is asked about the hit may end it.
func (l *Living) goesOn(e *entity.Entity, life int32) bool {
	return alive(e) && LivingOf(e) == l && !l.Dead() && l.life == life
}

func (s *Entities) hurtLiving(e *entity.Entity, l *Living, src Source, amount float32) bool {
	h, life := s.hurtOf(src.Type), l.life
	if l.Dead() || s.spared(e, l, &src, h) || h.fire && l.Effect(s.known.fireproof) > 0 {
		return false
	}
	if s.ducks(e, &src) || !alive(e) || LivingOf(e) != l || l.Dead() {
		return false
	}
	if _, ok := e.Logic.(*Player); ok {
		if amount = s.byDifficulty(s.Level(e), &src, h, amount); amount == 0 && !s.pushesAnyway(&src) {
			return false
		}
	}
	amount = max(amount, 0)
	harm := Harm{Dealt: countable(amount)}
	cold := h.freezing && s.data.Tagged(entityTypes, "minecraft:freeze_hurts_extra_types", e.Type)
	if cold {
		amount *= freezeExtra
	}
	struck := amount
	helmet := h.onHelmet && l.Gear[Head].Count > 0
	if helmet {
		amount *= helmetShare
	}
	amount = countable(amount)
	fresh := l.pause <= l.MostPause()/2 || h.ignoresCooldown // later only the difference to a harder hit counts
	hit := Hit{Source: src, Amount: amount, layering: layering{of: s, victim: e, about: h, fresh: fresh, base: harm.Dealt, cold: cold, helmet: helmet, last: amount}}
	if !fresh {
		if amount <= l.lastHurt {
			if helmet {
				s.wearOff(e, l, src.Type, struck, Head)
			}
			s.shrugs(e, l, &hit)
			return false
		}
		hit.earlier = l.lastHurt
		hit.Amount -= l.lastHurt
	}
	hit.whole = hit.Amount
	earlier := amount - hit.Amount
	if s.wards(e, &hit) {
		return hit.felt && alive(e)
	}
	if !s.permits(e, &hit) || !l.goesOn(e, life) {
		return false
	}
	if helmet {
		s.wearOff(e, l, src.Type, struck, Head)
	}
	hit.Amount = countable(hit.Amount)
	armored(e, &hit)
	layers := *hit.layered()
	l.lastHurt = hit.last
	before := l.pause
	if fresh {
		l.pause = l.MostPause()
	}
	harm.Taken = earlier + hit.Amount
	if hit.guarded {
		blocked := hit.Amount - layers.Until(LayerShield)
		if p, ok := e.Logic.(*Player); ok && p.Blocking() { // a listener may have lowered the shield
			s.blocks(p, &src, hit.Amount, blocked, fresh)
		}
		if blocked >= hit.Amount {
			if at, ok := src.position(); ok && fresh && !h.noKnockback {
				s.staggers(e, src.By, at)
			}
			if l.lastHurt = 0; alive(e) && s.roomOf(e).set.QuickShields {
				l.pause = before
			}
			hit.over(Harm{Dealt: harm.Dealt, Blocked: true})
			return false
		}
		hit.Amount -= blocked
		l.lastHurt = max(l.lastHurt-blocked, 0)
		harm.Taken, harm.Blocked = harm.Taken-blocked, true
	}
	if p, ok := e.Logic.(*Player); ok && p.sleeps {
		if s.WakeUp(p); !p.sleeps {
			p.rose = 0 // it is wide awake at once
		}
	}
	m, mob := e.Logic.(*Mob)
	if s.angers(e, src.Type) {
		l.blame(e, src.By)
	} else if _, ok := s.playerOf(src.By); ok { // who gets the credit for its death all the same
		if mob && e.Age-m.blamedAt > blameTicks {
			m.mind.grudge = 0
		} else if mob && m.blamedAt != m.mind.noted { // it has not thought since somebody else hurt it
			m.mind.grudge = m.attacker
		}
		if l.attacker, l.byPlayer, l.blamedAt = 0, true, e.Age; mob {
			m.mind.noted = e.Age
		}
	}
	s.credit(e, l, src.By)
	if LivingOf(src.By) != nil && !s.data.Tagged(damageTypes, "minecraft:no_anger", src.Type) {
		l.hurtBy, l.hurtAt, l.hearsay = src.By.UUID, e.Age, false
	}
	if s.dreaded(e, src.Type) {
		l.scared = e.Age + fright
	}
	if mob {
		m.mind.idle, m.Love = 0, 0
	}
	if src.kindles > 0 { // before it dies, or its meat would be raw
		spark := Spark{By: src.By}
		if src.Direct != nil {
			spark.By = src.Direct
		}
		if s.inflame(e, src.kindles, spark); !l.goesOn(e, life) {
			return true
		}
	}
	if !s.takeHealth(e, l, &src, h, &layers, life) {
		return true // whoever was asked about its armor or a statistic has ended it already
	}
	ends := l.Dead() // of this hit, before anybody hears of it who may kill as well
	hit.over(harm)
	s.smarts(e, l)
	s.noise(e, noise.Hurt)
	if s.wounded(e, &hit); alive(e) && !hit.Unseen {
		s.tells(e, l, &hit)
	}
	e = s.followed(e) // a plugin may have sent it into another world
	if !alive(e) || l.Dead() && !ends {
		return true // what the hit has set off has ended it already
	}
	if src.late = !fresh && src.Type != s.Damage(Killed).Type; l.Dead() && !s.savedByTotem(e, l, h) {
		s.die(s.followed(e), l, src)
	} else if fresh {
		s.cry(e, src.Type)
	}
	s.recoils(e, &hit)
	return true
}

// countPain adds to a statistic of the player who suffers, or else of the one who hits.
func (s *Entities) countPain(e *entity.Entity, src *Source, suffered, dealt key.Key, amount float32) {
	if _, ok := e.Logic.(*Player); ok {
		s.env.Count.Add(e, feat.Custom, suffered, tenths(amount))
	} else if p, ok := s.playerOf(src.By); ok {
		s.env.Count.Add(p.Entity, feat.Custom, dealt, tenths(amount))
	}
}

// takeHealth takes what armor, enchantments and absorption leave of a hit, and wears them off. It returns false when that life has ended meanwhile.
func (s *Entities) takeHealth(e *entity.Entity, l *Living, src *Source, h *hurt, x *Layers, life int32) bool {
	if _, ok := e.Logic.(*Player); ok && !h.ignoresArmor {
		s.wearOff(e, l, src.Type, x.Until(LayerShield), Feet, Legs, Chest, Head)
	}
	if resisted := x.Until(LayerArmor) - x.Until(LayerResistance); resisted > 0 {
		s.countPain(e, src, "minecraft:damage_resisted", "minecraft:damage_dealt_resisted", resisted)
	}
	left, absorbed := x.Until(LayerAbsorption), min(countable(float32(-x[LayerAbsorption])), x.Until(LayerMagic))
	s.countPain(e, src, "minecraft:damage_absorbed", "minecraft:damage_dealt_absorbed", absorbed)
	if !l.goesOn(e, life) {
		return false
	}
	s.SetAbsorption(e, l.Absorption-absorbed)
	if left == 0 {
		return true
	}
	m, _ := e.Logic.(*Mob)
	if p, ok := s.playerOf(src.By); ok && s.striking && src.Manner != Swept && min(left, l.Health) > 2 && (m == nil || m.Limb() < 0) {
		s.spray(p.Entity, e, "minecraft:damage_indicator", int32(min(left, l.Health)/2), [3]float32{0.1, 0, 0.1}, 0.2)
	}
	if p, ok := e.Logic.(*Player); ok {
		s.Tire(p, h.exhaustion, Suffering)
		s.env.Count.Add(e, feat.Custom, "minecraft:damage_taken", tenths(left))
		p.beginCombat(src.By)
	}
	if !l.goesOn(e, life) {
		return false
	}
	s.record(e, l, src, left)
	s.SetHealth(e, l.Health-left)
	return true
}

func (s *Entities) wearOff(e *entity.Entity, l *Living, damage registry.ID, amount float32, slots ...uint8) {
	p, ok := e.Logic.(*Player)
	if amount <= 0 || !ok {
		return
	}
	points := int32(min(max(1, float64(amount)/wearDivisor), math.MaxInt32))
	for _, slot := range slots {
		if st := p.Inventory.Get(inventorySlots[slot]); st.Count > 0 && !s.resists(st, damage) && s.wearsOnHits(st) {
			s.wearSlot(p, inventorySlots[slot], slot, st, points)
		}
	}
}

// wearsOnHits reports whether an item suffers when its wearer is hit.
func (s *Entities) wearsOnHits(st item.Stack) bool {
	c := s.compoundPart(st, wornPart)
	on, known := c.Bool("damage_on_hurt")
	return c != nil && (on || !known)
}

// weaponOf returns what a hit was made with.
func weaponOf(src *Source) item.Stack {
	if src.Direct != nil {
		if x, ok := src.Direct.Logic.(*Projectile); ok {
			return x.Weapon
		}
	}
	if src.By != nil && (src.Direct == nil || src.Direct == src.By) {
		return held(src.By)
	}
	return item.Stack{}
}

// tells shows a hit to everybody, unless it is the rest of a harder one or they know already.
func (s *Entities) tells(e *entity.Entity, l *Living, h *Hit) {
	if h.fresh {
		h.fresh = false
		s.showHit(e, l, &h.Source, h.about)
	}
}

func (s *Entities) showHit(e *entity.Entity, l *Living, src *Source, h *hurt) {
	m := out.Hurt{ID: int32(e.ID), Type: src.Type, Cause: -1, Direct: -1, At: src.At}
	if src.By != nil {
		m.Cause, m.Direct = int32(src.By.ID), int32(src.By.ID)
	}
	if src.Direct != nil {
		if m.Direct = int32(src.Direct.ID); src.alone {
			m.Cause = m.Direct
		}
	}
	s.show(e, &m)
	p, player := e.Logic.(*Player)
	if player {
		p.jolted = p.jolted || !h.noImpact
	}
	if h.noKnockback {
		return
	}
	var x, z float64 // stay 0 when the harm comes from somewhere
	by, why := src.By, ShovedByDamage
	if at, ok := src.position(); ok {
		if by != nil {
			why = ShovedByHit
		}
		x, z = at.X-e.Body.Pos.X, at.Z-e.Body.Pos.Z
		if src.Direct != nil {
			if shot, ok := src.Direct.Logic.(*Projectile); ok && shot.flew != (geom.Vec3{}) {
				x, z = -shot.flew.X, -shot.flew.Z // wherever it hits
			}
		}
	} else {
		by = nil
	}
	if player {
		p.send(&out.HurtTilt{ID: int32(e.ID), Yaw: float32(math.Atan2(z, x)*180/math.Pi) - e.Body.Rot.Yaw})
	}
	s.Knock(e, l, by, why, hitPush, x, z)
}

// Knock pushes a being away from where x and z point to. by may be nil.
func (s *Entities) Knock(e *entity.Entity, l *Living, by *entity.Entity, why Shove, strength, x, z float64) {
	if strength *= 1 - l.Value(s.known.steadiness); strength <= 0 || s.Rooted(e) && (!Bound(e) || s.data.Version.Data != creakingFling) {
		return
	}
	n := math.Hypot(x, z)
	for n*n < tiny {
		x, z = (s.rand.Float64()-s.rand.Float64())*0.01, (s.rand.Float64()-s.rand.Float64())*0.01
		n = math.Hypot(x, z)
	}
	was := s.paceOf(e)
	v := geom.Vec3{X: was.X/2 - x/n*strength, Y: was.Y, Z: was.Z/2 - z/n*strength}
	if e.Body.OnGround {
		v.Y = min(0.4, v.Y/2+strength)
	}
	if push, ok := s.env.Listener.Shoving(e, by, why, strength, geom.Vec3{X: v.X - was.X, Y: v.Y - was.Y, Z: v.Z - was.Z}); ok && alive(e) {
		s.hurl(e, plus(was, push))
	}
}

const (
	fallSpeed = 0.08
	flatDrag  = float64(float32(0.91))
	footing   = 0.5 // blocks below the feet where the ground slows a being down
)

// paceOf is the speed that a being has before a push. A player in the air has that of its last step, and the ground holds the others.
func (s *Entities) paceOf(e *entity.Entity) geom.Vec3 {
	v := e.Body.Vel
	p, ok := e.Logic.(*Player)
	switch {
	case !ok || v != (geom.Vec3{}) || p.Abilities.Flying || p.Vehicle != 0 || p.fluids.Water > 0:
		return v
	case p.Flag(s.known.flags, flagGliding):
		if p.went != (geom.Vec3{}) {
			return p.went
		}
		return p.pace
	}
	return s.paceAfoot(p)
}

func (s *Entities) paceAfoot(p *Player) geom.Vec3 {
	g := p.gravity(&s.known, true)
	y := -g * airDrag
	switch {
	case p.fluids.Water > 0:
		y = -g / 16
	case p.fluids.Lava > 0:
		y = -g / 4
	case !p.Body.OnGround:
		if y = p.went.Y; y == 0 {
			y = p.pace.Y
		}
	}
	return geom.Vec3{X: p.sway.vel.X, Y: y, Z: p.sway.vel.Z}
}

// slipUnder returns the friction of what a being stands on.
func (s *Entities) slipUnder(e *entity.Entity) float64 {
	feet := e.Body.Pos
	feet.Y -= footing
	if below, ok := s.Level(e).Blocks.Get(blockAt(feet)); ok {
		return float64(s.data.BlockOf(below).Friction)
	}
	return 1
}

// believed is the speed of a player as its data name it.
func (s *Entities) believed(p *Player) geom.Vec3 {
	if v := s.paceOf(p.Entity); v != (geom.Vec3{}) || p.Abilities.Flying || p.Vehicle != 0 {
		return v
	}
	return s.paceAfoot(p)
}

// stops tells the client of a player that was hurt how fast it is for the server, which does not know how it runs: it stops for a moment.
func (s *Entities) stops(p *Player) {
	p.jolted = false
	v := p.Body.Vel
	if p.Dead() || p.sleeps || p.Abilities.Flying || p.Vehicle != 0 || p.Flag(s.known.flags, flagGliding) { // the client knows better
		return
	}
	if p.coasting && v != (geom.Vec3{}) {
		s.tellSpeed(p, v)
		return
	}
	pace := s.paceAfoot(p)
	if v != (geom.Vec3{}) { // an explosion has pushed it as well
		s.hurl(p.Entity, plus(pace, v))
		return
	}
	s.tellSpeed(p, pace)
}

// hurl pushes a being. Up to 26.3 a player that is hit during a tick has slowed down once before its client hears of it, unlike one that
// another player strikes between the ticks.
func (s *Entities) hurl(e *entity.Entity, v geom.Vec3) {
	if _, ok := e.Logic.(*Player); !ok {
		s.SetVelocity(e, v)
		return
	}
	if s.striking {
		if v, ok := limited(v); ok {
			edit(e, func(b *entity.Body) { b.Vel = v })
			if !slices.Contains(s.struck, e) {
				s.struck = append(s.struck, e)
			}
		}
		return
	}
	if s.data.Version.Data > version263 {
		s.SetVelocity(e, v)
		return
	}
	drag := flatDrag
	if e.Body.OnGround {
		drag *= s.slipUnder(e)
	}
	s.setVelocity(e, v, geom.Vec3{X: v.X * drag, Y: (v.Y - fallSpeed) * airDrag, Z: v.Z * drag})
}

const tiny = float64(float32(1e-5))

// commitDamage hurts an entity as an intent of hurtLater asks for.
func (s *Entities) commitDamage(_ *tick.Tick, l *tick.Level, in *tick.Intent) {
	src := Source{Type: registry.ID(in.State), Manner: Manner(in.Expect), Block: in.Pos}
	if by := l.Ents.ByID(in.Other); alive(by) {
		src.By = by
	}
	e := l.Ents.ByID(in.Entity)
	x := LivingOf(e)
	if x == nil || x.dropped == (drop{}) || !s.hurtOf(src.Type).fall {
		if s.Hurt(e, src, float32(in.Amount)) && x != nil && alive(e) { // things see to that themselves
			s.hiss(e, src.Type)
		}
		return
	}
	s.thuds(e, x.dropped.dust, float32(in.Amount))
	fell, r := x.dropped, s.roomOf(e)
	x.dropped = drop{}
	if s.jolts(r, e, &e.Body, fell.fallen); !s.in(r, e) {
		return
	}
	now := drop{fallen: x.Fallen, clung: x.clung}
	x.Fallen, x.clung = fell.fallen, fell.clung
	s.Hurt(e, src, float32(in.Amount))
	x.Fallen, x.clung = now.fallen, now.clung
}

// hurtLater is an intent to damage an entity. The damage type travels in the field for block states.
func hurtLater(victim entity.ID, damage registry.ID, amount float32) tick.Intent {
	return tick.Intent{Kind: tick.Damage, Entity: victim, State: registry.State(damage), Amount: float64(amount)}
}

// touchedLater is hurtLater for the touch of a block. Its manner travels in the field for the block that is expected.
func touchedLater(victim entity.ID, damage registry.ID, amount float32, block geom.BlockPos) tick.Intent {
	in := hurtLater(victim, damage, amount)
	in.Expect, in.Pos = registry.State(Touched), block
	return in
}
