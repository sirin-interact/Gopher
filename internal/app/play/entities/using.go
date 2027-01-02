package entities

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// usage is what a player does with an item for more than a moment.
type usage uint8

const (
	idle usage = iota
	consumes
	drawsBow
	loadsCrossbow // a crossbow
	aimsTrident
	holdsShield
	looksThrough
	holdsSpear
	blowsHorn
	brushes
	empties // a bundle
	shows   // what is not used for longer than a moment, when a plugin wants that
)

// using is the item that a player uses at the moment.
type using struct {
	what  usage
	off   bool
	st    item.Stack
	ticks int32
	lasts int32
	ready int32 // ticks until a shield protects
}

const (
	otherHand = 2 // bit of the flags of all beings, next to usesItem

	crossbow  key.Key = "minecraft:crossbow"
	trident   key.Key = "minecraft:trident"
	brushItem key.Key = "minecraft:brush"

	noShield = "#minecraft:bypasses_shield"

	crossbowTime        = 25 // ticks
	crossbowForce       = 3.15
	crossbowPitch       = 10 // degrees between the arrows of a volley
	mostLoaded          = 32 // arrows, whatever creative players or commands put into a crossbow
	tridentTime         = 10
	tridentForce        = 2.5
	tridentDamage       = 8
	shieldArc           = 90.0 // degrees to both sides
	usualMeal           = 1.6  // seconds
	quietShare          = 0.21875
	chewEvery           = 4
	forEver       int32 = 72000
	spyglass      int32 = 1200
	brushing      int32 = 200
	omenLasts     int32 = 120000
	shaking       int32 = 200
	shakeAfter          = 10 // ticks until a bundle gives out more than one item
	shakeEvery          = 2
	brushEvery          = 10 // ticks, in the middle of which dust flies
)

// UseItem lets a player begin to use what it holds, or use it up at once. It returns false when nothing happens.
func (s *Entities) UseItem(p *Player, off bool) bool {
	slot := p.slot(off)
	st := p.Inventory.Get(slot)
	if !alive(p.Entity) || p.Dead() || p.Mode == Spectator || st.Count <= 0 || p.using.what != idle || s.cools(p, st) {
		return false
	}
	begun, counts := s.startUse(p, slot, off, st)
	if counts {
		s.tally(p, st)
	}
	return begun
}

// startUse also tells whether the use counts at once, and not only when it is over.
func (s *Entities) startUse(p *Player, slot int, off bool, st item.Stack) (begun, counts bool) {
	name := s.data.Items[st.Item].Key
	switch {
	case s.part(st, consumablePart) != nil:
		return s.consume(p, off, st), false
	case name == bow:
		return s.CanDraw(p, st) && s.begin(p, using{what: drawsBow, off: off, st: st, lasts: forEver}), false
	case name == crossbow:
		if s.loaded(st) {
			return s.shootCrossbow(p, off, st), false
		}
		_, found := s.ammunition(p, st)
		if !found && !p.Abilities.Instabuild {
			return false, false
		}
		s.strained = [2]bool{}
		return s.begin(p, using{what: loadsCrossbow, off: off, st: st, lasts: forEver}), false
	case name == trident:
		return s.begin(p, using{what: aimsTrident, off: off, st: st, lasts: forEver}), false
	case s.part(st, shieldPart) != nil:
		return s.begin(p, using{what: holdsShield, off: off, st: st, lasts: forEver, ready: s.raised(st)}), false
	case name == "minecraft:spyglass":
		return s.begin(p, using{what: looksThrough, off: off, st: st, lasts: spyglass}), true
	case s.urge(p, slot, st):
		return true, false
	case name == rods["Pig"].item || name == rods["Strider"].item:
		return false, true
	case s.part(st, bundlePart) != nil:
		done := s.shake(p, off, st)
		return done, done
	case s.part(st, hornPart) != nil:
		done := s.blow(p, off, st)
		return done, done
	case s.part(st, kineticPart) != nil:
		p.touched = touched{}
		return s.begin(p, using{what: holdsSpear, off: off, st: st, lasts: forEver}), false
	case name == rocketItem:
		done := s.pull(p, off, st)
		return done, done
	case s.data.Hatches(st.Item) != registry.None:
		at, ok := s.pondAhead(p)
		done := ok && s.Hatch(s.roomOf(p.Entity).Level, &price{p, slot, st}, st, middle(at), Hatched) != nil
		return done, done
	case name == eyeItem:
		done := s.throwEye(p, off, st)
		return done, done
	case name == fishingRod:
		casts := s.roomOf(p.Entity).ents.ByID(p.line.hook) == nil
		if !s.fish(p, off) {
			return false, false
		}
		s.coolDown(p, st)
		return true, casts
	case name == "minecraft:glass_bottle":
		done := s.bottleBreath(p, slot, st)
		return done, done
	case s.part(st, bookPart) != nil:
		s.openBook(p, slot, off, st)
		return true, true
	case s.ThrowItem(p, off):
		s.coolDown(p, st)
		return true, true
	}
	done := s.putOn(p, slot, st) || s.launchBoat(p, off, st)
	return done, done
}

// raised returns the ticks until a shield protects.
func (s *Entities) raised(st item.Stack) int32 {
	return int32(min(decimal(s.compoundPart(st, shieldPart), "block_delay_seconds", 0)*perSecond, float64(forEver)))
}

// tally counts that a player has used an item.
func (s *Entities) tally(p *Player, st item.Stack) {
	s.env.Count.Add(p.Entity, feat.Used, s.data.Items[st.Item].Key, 1)
}

// openBook shows a book. One with names and scores in it is filled in first, and its reader gets it before it opens.
func (s *Entities) openBook(p *Player, slot int, off bool, book item.Stack) {
	if s.env.Open != nil {
		if now, changed := s.env.Open(p, book); changed {
			p.Inventory.Set(slot, now)
			at := int16(firstHotbar + p.Held)
			if off {
				at = shownOffhand
			}
			p.send(&out.Slot{Slot: at, Item: now})
		}
	}
	p.send(&out.OpenBook{Off: off})
}

// Slots of the window that a client always has open.
const (
	firstHotbar  = 36
	shownOffhand = 45
)

func (s *Entities) begin(p *Player, u using) bool {
	p.using = u
	p.SetFlag(s.known.living, usesItem, true)
	p.SetFlag(s.known.living, otherHand, u.off)
	if s.audible(u.st) {
		s.noise(p.Entity, noise.UseStart)
	}
	return true
}

// StopUsing ends the use of an item without any effect.
func (s *Entities) StopUsing(p *Player) {
	if p.using.what != idle {
		st := p.using.st
		p.using = using{}
		p.SetFlag(s.known.living, usesItem, false)
		p.SetFlag(s.known.living, otherHand, false)
		if s.audible(st) {
			s.noise(p.Entity, noise.UseFinish)
		}
	}
}

// audible reports whether sculk hears that somebody begins or ends to use an item.
func (s *Entities) audible(st item.Stack) bool {
	heard, told := s.compoundPart(st, effectsPart).Bool("interact_vibrations")
	return heard || !told
}

// Using returns the item that a player uses, for how many ticks, and how many are left. The stack is empty when it uses none.
func (p *Player) Using() (st item.Stack, ticks, left int32) {
	return p.using.st, p.using.ticks, p.using.lasts - p.using.ticks
}

// Blocking reports whether a player holds up a shield that protects it.
func (p *Player) Blocking() bool {
	return p.using.what == holdsShield && p.using.ticks >= p.using.ready
}

// Release ends the use of an item as its player wants: a bow shoots. It returns false when nothing flies that its client may
// have seen.
func (s *Entities) Release(p *Player) bool {
	if p.using.what != idle {
		s.env.Listener.Letting(p, p.using.st, p.using.ticks)
	}
	u := p.using
	s.StopUsing(p)
	now := p.Inventory.Get(p.slot(u.off))
	if u.what == idle || now.Count <= 0 || now.Item != u.st.Item || p.gone() {
		return true
	}
	u.st = now
	switch u.what {
	case drawsBow:
		return s.ShootBow(p, u.off, u.ticks)
	case loadsCrossbow:
		if u.ticks >= s.loadTime(u.st) && !s.loaded(u.st) {
			s.load(p, u.off, u.st)
		}
	case aimsTrident:
		if u.ticks >= tridentTime {
			return s.throwTrident(p, u.off, u.st)
		}
	}
	return true
}

// tickUsing goes on with the use of an item.
func (s *Entities) tickUsing(p *Player) {
	u := &p.using
	if u.what == idle {
		return
	}
	now := p.Inventory.Get(p.slot(u.off))
	if now.Item != u.st.Item || now.Count <= 0 || p.Dead() {
		s.StopUsing(p)
		return
	}
	u.st = now
	s.env.Feats.Tell(p.Entity, feat.Feat{Kind: "minecraft:using_item", Item: u.st})
	switch {
	case u.what == consumes && chewsAt(u.ticks, u.lasts):
		s.chew(p.Entity, u.st)
	case u.what == loadsCrossbow:
		if s.winds(p, u); u.what == idle {
			return
		}
	}
	u.ticks++
	if u.what == holdsSpear {
		s.charge(p, u.st, u.ticks)
	}
	if u.what == empties && u.ticks > shakeAfter && u.ticks%shakeEvery == 0 {
		s.shakeOut(p, u.off)
		return
	}
	if u.what == brushes && !s.brush(p, u) {
		s.StopUsing(p)
		return
	}
	if u.ticks != u.lasts {
		return
	}
	if u.what == consumes {
		s.finishMeal(p)
		return
	}
	s.StopUsing(p)
}

// --- meals and drinks ---------------------------------------------------------------------------------------------------

func (s *Entities) consume(p *Player, off bool, st item.Stack) bool {
	if food := s.compoundPart(st, foodPart); food != nil {
		always, _ := food.Bool("can_always_eat")
		if !always && p.Food.Level >= fullFood && !p.Abilities.Invulnerable {
			return false
		}
	}
	u := using{what: consumes, off: off, st: st, lasts: s.mealtime(st)}
	s.begin(p, u)
	if u.lasts <= 0 {
		s.finishMeal(p)
	}
	return true
}

func (s *Entities) mealtime(st item.Stack) int32 {
	return int32(decimal(s.compoundPart(st, consumablePart), "consume_seconds", usualMeal) * perSecond)
}

// chewsAt reports whether others hear a bite after so many ticks of a meal. The last one comes with its end.
func chewsAt(ticks, lasts int32) bool {
	return ticks > int32(float64(lasts)*quietShare) && ticks%chewEvery == 0
}

// chew lets others hear a bite or a sip.
func (s *Entities) chew(e *entity.Entity, st item.Stack) {
	name, drinks := s.soundOfMeal(st)
	volume, pitch := float32(0.5), s.voice()
	if drinks {
		pitch = s.gulp()
	} else if s.rand.IntN(2) == 0 {
		volume = 1
	}
	s.play(e, name, volume, pitch, false)
}

// swallow is heard at the end of food only. From 26.4 on players who eat are not told.
func (s *Entities) swallow(e *entity.Entity, st item.Stack) {
	if s.isSilent(e) {
		return
	}
	var except *entity.Entity
	name, _ := s.soundOfMeal(st)
	source := sourceNeutral
	if s.data.Version.Data > version263 {
		source, except = s.sourceOf(e), e
	}
	s.soundExcept(s.Level(e), e.Body.Pos, name, source, 1, 1+(s.rand.Float32()-s.rand.Float32())*0.4, except)
	if isPlayer(e) {
		s.soundExcept(s.Level(e), e.Body.Pos, "minecraft:entity.player.burp", sourcePlayers, 0.5, s.gulp(), except)
	}
}

func (s *Entities) gulp() float32 { return s.rand.Float32()*0.1 + 0.9 }

func (s *Entities) soundOfMeal(st item.Stack) (name key.Key, drinks bool) {
	about := s.compoundPart(st, consumablePart)
	way, _ := about.String("animation")
	name, own := soundOf(first(about.Get("sound")))
	if drinks = way == "drink"; own {
		return name, drinks
	}
	if drinks {
		return "minecraft:entity.generic.drink", drinks
	}
	return "minecraft:entity.generic.eat", drinks
}

// soundOf reads a sound in its saved form: a name, or a compound with one.
func soundOf(v any) (key.Key, bool) {
	name, ok := v.(string)
	if c, isCompound := v.(*nbt.Compound); isCompound {
		name, ok = c.String("sound_id")
	}
	return key.Full(name), ok && name != ""
}

// finishMeal is the end of eating or drinking.
func (s *Entities) finishMeal(p *Player) {
	u, slot := p.using, p.slot(p.using.off)
	s.StopUsing(p)
	st := p.Inventory.Get(slot)
	if st.Count <= 0 || st.Item != u.st.Item {
		return
	}
	eaten := st
	var instead *item.Stack
	if !s.env.Listener.Consuming(p, &eaten, u.off, &instead) || !alive(p.Entity) || p.Dead() || p.Inventory.Get(slot) != st {
		return
	}
	s.chew(p.Entity, eaten)
	p.send(&out.EntityStatus{ID: int32(p.ID), Code: s.known.eaten})
	s.tally(p, eaten)
	if st = p.Inventory.Get(slot); p.gone() || st.Count <= 0 || st.Item != u.st.Item { // plugins hear of the statistics
		return
	}
	left := s.petScraps(st)
	if instead != nil {
		left = *instead
	}
	switch rest := st.WithCount(st.Count - 1); {
	case p.Abilities.Instabuild:
	case rest.Count <= 0:
		p.Inventory.Set(slot, left)
	default:
		p.Inventory.Set(slot, rest)
		if left.Count > 0 {
			if more := p.Inventory.Give(left, p.Held); more.Count > 0 {
				s.Throw(p, more)
			}
		}
	}
	s.coolDown(p, st)
	s.hearsMeal(p.Entity, eaten)
	s.digestMeal(p, eaten)
}

func (s *Entities) hearsMeal(e *entity.Entity, st item.Stack) {
	if _, drinks := s.soundOfMeal(st); drinks {
		s.noise(e, noise.Drink)
	} else {
		s.noise(e, noise.Eat)
	}
}

// digestMeal lets what a player has consumed work.
func (s *Entities) digestMeal(p *Player, st item.Stack) {
	if food := s.compoundPart(st, foodPart); food != nil {
		p.Meal = st
		s.Feed(p, number(food, "nutrition", 0), float32(decimal(food, "saturation", 0)))
		p.Meal = item.Stack{}
		s.swallow(p.Entity, st)
	}
	s.digests(p.Entity, st)
}

// digests is digestMeal for somebody who is never hungry.
func (s *Entities) digests(e *entity.Entity, st item.Stack) {
	list, _ := s.potionIn(st, 1)
	stew, _ := s.part(st, stewPart).(*nbt.List)
	for c := range compounds(stew) {
		x := Effect{ID: s.data.ID(effectTypes, key.Full(first(c.String("id")))), Ticks: number(c, "duration", 160), Flags: Visible | Icon}
		list = append(list, x)
	}
	if level, ok := nbt.AsInt64(s.part(st, omenPart)); ok {
		list = append(list, Effect{ID: s.data.ID(effectTypes, "minecraft:bad_omen"), Level: int32(level), Ticks: omenLasts, Flags: Icon})
	}
	why := ByFood
	switch s.data.Items[st.Item].Key {
	case "minecraft:potion":
		why = ByDrink
	case "minecraft:milk_bucket":
		why = ByMilk
	}
	s.drink(e, list, why)
	s.workOf(e, first(s.compoundPart(st, consumablePart).List("on_consume_effects")), why)
}

// workOf carries out what a component says about effects on whoever has consumed it.
func (s *Entities) workOf(e *entity.Entity, list *nbt.List, why Dose) {
	for c := range compounds(list) {
		if !alive(e) || LivingOf(e).Dead() {
			return
		}
		switch kind, _ := c.String("type"); key.Full(kind) {
		case "minecraft:apply_effects":
			if s.rand.Float64() < decimal(c, "probability", 1) {
				for one := range compounds(first(c.List("effects"))) {
					if x, ok := s.ReadEffect(one); ok {
						s.AddEffect(e, x, why, nil)
					}
				}
			}
		case "minecraft:remove_effects":
			v, _ := c.Get("effects")
			for _, id := range s.named(effectTypes, v) {
				s.RemoveEffect(e, id, why)
			}
		case "minecraft:clear_all_effects":
			s.ClearEffects(e, why)
		case "minecraft:teleport_randomly":
			s.scatter(e, decimal(c, "diameter", 16))
		case "minecraft:play_sound":
			if name, ok := soundOf(first(c.Get("sound"))); ok {
				s.play(e, name, 1, 1, true)
			}
		}
	}
}

// named returns the entries of a registry behind a name, a "#tag" or a list of names.
func (s *Entities) named(reg key.Key, v any) (ids []registry.ID) {
	switch x := v.(type) {
	case string:
		if len(x) > 0 && x[0] == '#' {
			return s.data.TagsOf(reg)[key.Full(x[1:])]
		}
		if id := s.data.ID(reg, key.Full(x)); id != registry.None {
			return []registry.ID{id}
		}
	case *nbt.List:
		for _, one := range x.Items {
			ids = append(ids, s.named(reg, one)...)
		}
	}
	return ids
}

const scatterTries = 16

// scatter takes a being to the ground somewhere around it.
func (s *Entities) scatter(e *entity.Entity, diameter float64) {
	r, from := s.roomOf(e), e.Body.Pos
	for range scatterTries {
		spot, ok := s.landing(r, r.space, e.Body.Size, s.somewhere(r, from, diameter))
		if !ok {
			continue
		}
		if s.Dismount(e); !s.in(r, e) {
			return
		}
		if e = s.Teleport(e, Place{Level: r.Level, Pos: spot, Rot: e.Body.Rot}, "CONSUMABLE_EFFECT"); e != nil {
			s.jumped(e, r.Level, blockAt(from), "PARTICLES_CONSUME_EFFECT_TELEPORT")
			s.sound(s.Level(e), e.Body.Pos, "minecraft:item.chorus_fruit.teleport", sourcePlayers, 1, 1)
		}
		return
	}
}

// somewhere draws a place around another one, below the upper end of the world and the roof of the nether also for those who are above.
func (s *Entities) somewhere(r *room, from geom.Vec3, diameter float64) geom.Vec3 {
	high := r.Dim.Height()
	if r.Dim.Logical > 0 {
		high = min(high, r.Dim.Logical)
	}
	at := geom.Vec3{X: from.X + (s.rand.Float64()-0.5)*diameter, Y: from.Y + (s.rand.Float64()-0.5)*diameter, Z: from.Z + (s.rand.Float64()-0.5)*diameter}
	at.Y = min(at.Y, float64(r.Dim.MinY+high-1))
	return at
}

// --- pauses between two uses --------------------------------------------------------------------------------------------

type pause struct {
	group key.Key
	until int32 // age of the player
}

func (s *Entities) groupOf(st item.Stack) key.Key {
	if name, ok := s.compoundPart(st, cooldownPart).String("cooldown_group"); ok {
		return key.Full(name)
	}
	return s.data.Items[st.Item].Key
}

func (s *Entities) cools(p *Player, st item.Stack) bool {
	if len(p.pauses) == 0 {
		return false
	}
	group := s.groupOf(st)
	return slices.ContainsFunc(p.pauses, func(x pause) bool { return x.group == group && x.until > p.Age })
}

// coolDown keeps a player from using an item again too soon.
func (s *Entities) coolDown(p *Player, st item.Stack) {
	if c := s.compoundPart(st, cooldownPart); c != nil {
		s.rest(p, st, s.groupOf(st), int32(decimal(c, "seconds", 0)*perSecond))
	}
}

// SetCooldown keeps a player from using a group of items for some ticks.
func (s *Entities) SetCooldown(p *Player, group key.Key, ticks int32) {
	s.rest(p, item.Stack{}, group, ticks)
}

func (s *Entities) rest(p *Player, st item.Stack, group key.Key, ticks int32) {
	if ticks > 0 && !s.env.Listener.Cooling(p, st, group, &ticks) {
		return
	}
	p.pauses = slices.DeleteFunc(p.pauses, func(x pause) bool { return x.until <= p.Age || x.group == group })
	if ticks > 0 {
		p.pauses = append(p.pauses, pause{group, p.Age + min(ticks, math.MaxInt32-p.Age)})
	}
	p.send(&out.Cooldown{Group: group, Ticks: max(ticks, 0)})
}

// recovers tells a client which items its player may use again.
func (p *Player) recovers() {
	p.pauses = slices.DeleteFunc(p.pauses, func(x pause) bool {
		over := x.until <= p.Age
		if over && x.group != shoulderPause {
			p.send(&out.Cooldown{Group: x.group})
		}
		return over
	})
}

// Cooldown returns the ticks until a player may use a group of items again.
func (p *Player) Cooldown(group key.Key) int32 {
	for _, x := range p.pauses {
		if x.group == group {
			return max(x.until-p.Age, 0)
		}
	}
	return 0
}

// --- armor --------------------------------------------------------------------------------------------------------------

// putOn exchanges a piece of armor in the hand with the one that is worn.
func (s *Entities) putOn(p *Player, slot int, st item.Stack) bool {
	about := s.compoundPart(st, wornPart)
	if about == nil {
		return false
	}
	if swaps, known := about.Bool("swappable"); known && !swaps {
		return false
	}
	place, _ := about.String("slot")
	gear := slices.Index(gearNames[:], place)
	if gear < 0 || inventorySlots[gear] < 0 || !s.suitsPlayers(about) {
		return false
	}
	to := inventorySlots[gear]
	was := p.Inventory.Get(to)
	if to == slot || item.Same(was, st) || s.env.Spells.Binds(was) && !p.Abilities.Instabuild {
		return false
	}
	if !s.env.Listener.Exchanging(p, st, uint8(gear), was) || p.gone() || p.Inventory.Get(slot) != st || p.Inventory.Get(to) != was {
		return false
	}
	p.Inventory.Set(to, st.WithCount(1))
	switch {
	case st.Count == 1 && was.Count > 0:
		p.Inventory.Set(slot, was)
		return true
	case !p.Abilities.Instabuild:
		p.Inventory.Set(slot, shrunk(st))
	}
	if left := p.Inventory.Give(was, p.Held); left.Count > 0 {
		s.release(s.throwItem(p.Entity, left), s.Level(p.Entity), left)
	}
	return true
}

func (s *Entities) suitsPlayers(about *nbt.Compound) bool {
	v, limited := about.Get("allowed_entities")
	return !limited || slices.Contains(s.named(entityTypes, v), s.known.player)
}

// --- crossbows ----------------------------------------------------------------------------------------------------------

func (s *Entities) loaded(st item.Stack) bool {
	list, _ := s.part(st, loadedPart).(*nbt.List)
	return list.Len() > 0
}

func (s *Entities) loadTime(st item.Stack) int32 {
	seconds := s.env.Spells.Change(loot.ChargeTime, "", st, crossbowTime/float32(perSecond), &loot.Context{Rand: s.rand, Tool: st})
	return max(int32(seconds*perSecond), 0)
}

const (
	windStart  = 0.2 // parts of the time that a crossbow takes, after which it can be heard
	windMiddle = 0.5
)

// winds lets everybody hear how a crossbow is drawn, and loads it as soon as that is done.
func (s *Entities) winds(p *Player, u *using) {
	gone, total := u.ticks-1, max(s.loadTime(u.st), 1) // measured: the tick in which the player begins does not count
	s.strain(p.Entity, u.st, gone, total)
	if gone >= total && !s.loaded(u.st) {
		s.load(p, u.off, u.st)
	}
}

// strain is heard at the start and in the middle of drawing a crossbow. Measured: all who draw one share what has been heard.
func (s *Entities) strain(e *entity.Entity, st item.Stack, gone, total int32) {
	for n, share := range [...]float32{windStart, windMiddle} {
		if gone := float32(gone); gone < windStart*float32(total) {
			s.strained[n] = false
		} else if gone >= share*float32(total) && !s.strained[n] {
			s.strained[n] = true
			s.creaks(e, st, n)
		}
	}
}

// creaks is the sound of a crossbow that somebody begins to draw, or has half drawn when n is 1.
func (s *Entities) creaks(e *entity.Entity, st item.Stack, n int) {
	sound := s.ownVoice(loot.CrossbowStart+loot.Voice(n), st, [...]key.Key{"minecraft:item.crossbow.loading_start", "minecraft:item.crossbow.loading_middle"}[n])
	if sound.Name != "" && !s.isSilent(e) {
		s.tone(s.Level(e), e.Body.Pos, sound, sourcePlayers, 0.5, 1, nil)
	}
}

// load puts an arrow into a crossbow.
func (s *Entities) load(p *Player, off bool, st item.Stack) {
	arrow, at, free, ok := s.takeAmmunition(p, st)
	if !ok {
		return
	}
	uses := !free
	if !s.env.Listener.Loading(p.Entity, st, off, &uses) || p.Inventory.Get(p.slot(off)) != st || at >= 0 && p.Inventory.Get(at).Item != arrow.Item {
		return
	}
	paid := uses && at >= 0 && !p.Abilities.Instabuild && p.use(at, arrow)
	count := s.volley(st)
	list := nbt.NewList(nbt.CompoundKind)
	for i := range count {
		if i == 0 && paid {
			list.Append(s.env.Items.Encode(arrow))
		} else { // nobody may get an arrow back that has cost nothing
			list.Append(s.env.Items.Encode(s.with(arrow, freeArrow, nbt.NewCompound())))
		}
	}
	p.Inventory.Set(p.slot(off), s.withPart(p.Inventory.Get(p.slot(off)), loadedPart, list))
	s.clicks(p.Entity, st)
}

// freeArrow marks an arrow in a crossbow that was not taken from anybody.
const freeArrow key.Key = "minecraft:intangible_projectile"

// countsNot returns an arrow without its mark, and whether it had one.
func (s *Entities) countsNot(arrow item.Stack) (item.Stack, bool) {
	if marked, _ := s.component(arrow, freeArrow); marked == nil {
		return arrow, false
	}
	return s.with(arrow, freeArrow, nil), true
}

// clicks is the sound of a crossbow that is loaded.
func (s *Entities) clicks(e *entity.Entity, st item.Stack) {
	sound, pitch := s.ownVoice(loot.CrossbowEnd, st, "minecraft:item.crossbow.loading_end"), 1/(s.rand.Float32()*0.5+1)+0.2
	if sound.Name != "" && !s.isSilent(e) {
		s.tone(s.Level(e), e.Body.Pos, sound, s.sourceOf(e), 1, pitch, nil)
	}
}

// ownVoice is the sound that an enchantment gives to an item, or else the usual one.
func (s *Entities) ownVoice(v loot.Voice, st item.Stack, usual key.Key) loot.Tone {
	if own, ok := s.env.Spells.Voice(v, st); ok {
		return own
	}
	return loot.Tone{Name: usual}
}

func (s *Entities) isSilent(e *entity.Entity) bool {
	silent, _ := e.Meta[s.known.silent].(bool)
	return silent
}

// withPart returns a stack with another component.
func (s *Entities) withPart(st item.Stack, p part, v any) item.Stack {
	return s.env.Items.With(st, s.partTypes[p], v)
}

func (s *Entities) shootCrossbow(p *Player, off bool, st item.Stack) bool {
	list, _ := s.part(st, loadedPart).(*nbt.List)
	var arrows []item.Stack
	for c := range compounds(list) {
		if arrow, err := s.env.Items.Decode(c); err == nil && arrow.Count > 0 {
			arrows = append(arrows, arrow)
		}
		if len(arrows) == mostLoaded {
			break
		}
	}
	slot := p.slot(off)
	p.Inventory.Set(slot, s.withPart(st, loadedPart, nbt.NewList(nbt.CompoundKind)))
	flew, wear := false, int32(1)
	look := p.Body.Rot
	for i, arrow := range arrows {
		arrow, free := s.countsNot(arrow)
		shot := Shot{Kind: s.arrowKind(arrow), Item: arrow, Weapon: st, Force: crossbowForce, Spread: 1, Crit: true, Pickup: Anybody}
		if i > 0 || free || p.Abilities.Instabuild {
			shot.Pickup = CreativeOnly
		}
		if s.isItem(arrow, rocketItem) {
			shot.Kind, shot.Force, wear = s.Types.ID(rocketItem), rocketForce, rocketWear
		}
		// The arrows of a volley fly to the middle, to one side, to the other and so on.
		turn := float32((i+1)/2) * crossbowPitch
		if i%2 == 0 {
			turn = -turn
		}
		shot.Bow = &BowShot{Bow: st, Arrow: arrow, Off: off, Force: 1, Uses: true}
		shot.Turn = turn
		flew = s.ShootFrom(p.Entity, shot, 0) != nil || flew
		if !alive(p.Entity) || p.Body.Rot != look {
			break
		}
	}
	if flew {
		s.play(p.Entity, "minecraft:item.crossbow.shoot", 1, 1, true)
		s.tally(p, st)
		s.blunt(p, slot, st, wear*int32(max(len(arrows), 1)))
	}
	return true
}

// --- tridents -----------------------------------------------------------------------------------------------------------

func (s *Entities) throwTrident(p *Player, off bool, st item.Stack) bool {
	slot := p.slot(off)
	if s.env.Items.Damageable(st) && s.env.Items.Damage(st) >= s.env.Items.MaxDamage(st)-1 {
		return true // the last use is not for throwing
	}
	if spin := s.env.Spells.Change(loot.SpinForce, "", st, 0, &loot.Context{Rand: s.rand, Tool: st}); spin > 0 {
		s.whirl(p, slot, st, float64(spin))
		return true
	}
	left, broke := s.wornDown(st, 1)
	if broke {
		return true
	}
	shot := Shot{Kind: s.Types.ID("minecraft:trident"), Item: left.WithCount(1), Weapon: left.WithCount(1), Force: tridentForce, Spread: 1, Damage: tridentDamage, Pickup: Anybody}
	if p.Abilities.Instabuild {
		shot.Pickup = CreativeOnly
	}
	shot.Thrown, shot.costs = &Throw{Item: st, Uses: true}, &price{p, slot, st}
	thrown := s.ShootFrom(p.Entity, shot, 0)
	if thrown == nil {
		return false
	}
	if quiet, _ := p.Meta[s.known.silent].(bool); !quiet && alive(thrown) {
		s.farmTellsAs(thrown, sourcePlayers, "minecraft:item.trident.throw", 1, 1)
	}
	s.tally(p, st)
	return true
}

// --- shields ------------------------------------------------------------------------------------------------------------

// guards returns how much of a hit a raised shield keeps away, if it stops the hit at all.
func (s *Entities) guards(e *entity.Entity, src *Source, h *hurt, amount float32) (blocked float32, ok bool) {
	p, ok := e.Logic.(*Player)
	if !ok || !p.Blocking() {
		return 0, false
	}
	if missile, _ := entityLogic[*Projectile](src.Direct); missile != nil && missile.Pierce > 0 {
		return 0, false
	}
	about := s.compoundPart(p.using.st, shieldPart)
	if through, ok := about.Get("bypassed_by"); ok {
		if through == noShield && h.ignoresShields || through != noShield && slices.Contains(s.named(damageTypes, through), src.Type) {
			return 0, false
		}
	}
	// A hit without damage is stopped like the weakest one, but the statistics do not count it.
	blocked = s.kept(about, src.Type, s.aside(e, src), max(amount, float32(tiny)))
	return min(blocked, amount), blocked > 0
}

// blocks wears off a shield that has stopped a hit. Those who hit with their hands are not pushed, but an axe disables the shield.
// Hits shortly after another one wear it off, too, but without the sound.
func (s *Entities) blocks(p *Player, src *Source, amount, blocked float32, heard bool) {
	e, st, slot := p.Entity, p.using.st, p.slot(p.using.off)
	about := s.compoundPart(st, shieldPart)
	if amount > 0 {
		s.tally(p, st)
		s.env.Count.Add(e, feat.Custom, "minecraft:damage_blocked_by_shield", tenths(blocked))
	}
	wear, _ := about.Compound("item_damage")
	if float64(amount) >= decimal(wear, "threshold", 1) {
		points := math.Floor(decimal(wear, "base", 0) + decimal(wear, "factor", 1)*float64(amount))
		s.blunt(p, slot, st, int32(min(max(points, 0), math.MaxInt32/2)))
	}
	if name, ok := soundOf(first(about.Get("block_sound"))); ok && heard {
		s.play(e, name, 1, 0.8+s.rand.Float32()*0.4, true)
	}
	by := src.By
	if missile, _ := entityLogic[*Projectile](src.Direct); by != nil && missile == nil && LivingOf(by) != nil && alive(by) && (src.Direct == nil || src.Direct == by) {
		seconds := decimal(s.compoundPart(held(by), weaponPart), "disable_blocking_for_seconds", 0) * decimal(about, "disable_cooldown_scale", 1)
		ticks := int32(min(seconds*perSecond, math.MaxInt32))
		if ticks > 0 && s.env.Listener.Disabling(p, by, &ticks) {
			s.rest(p, st, s.groupOf(st), ticks)
			s.StopUsing(p)
			if name, ok := soundOf(first(about.Get("disabled_sound"))); ok {
				s.play(e, name, 0.8, 0.8+s.rand.Float32()*0.4, true)
			}
		}
	}
}

// kept returns how much of a hit a shield keeps away that comes from some degrees beside the look of its owner.
func (s *Entities) kept(about *nbt.Compound, by registry.ID, beside float64, amount float32) float32 {
	list, given := about.List("damage_reductions")
	if !given {
		if beside > shieldArc {
			return 0
		}
		return amount
	}
	kept := 0.0
	for _, one := range list.Items {
		c, _ := one.(*nbt.Compound)
		types, limited := c.Get("type")
		if beside > decimal(c, "horizontal_blocking_angle", shieldArc) || limited && !slices.Contains(s.named(damageTypes, types), by) {
			continue
		}
		kept += decimal(c, "base", 0) + decimal(c, "factor", 0)*float64(amount)
	}
	return float32(min(max(kept, 0), float64(amount)))
}

// aside returns the degrees between the look of a being and where a hit comes from. What comes from nowhere comes from behind.
func (s *Entities) aside(e *entity.Entity, src *Source) float64 {
	at, ok := src.position()
	if !ok {
		return 180
	}
	d := geom.Vec3{X: at.X - e.Body.Pos.X, Z: at.Z - e.Body.Pos.Z}
	n := math.Hypot(d.X, d.Z)
	if n == 0 {
		return 180
	}
	look := geom.Rot{Yaw: e.Body.HeadYaw}.Direction()
	return math.Acos(min(max((look.X*d.X+look.Z*d.Z)/n, -1), 1)) * 180 / math.Pi
}

func entityLogic[T any](e *entity.Entity) (x T, ok bool) {
	if e != nil {
		x, ok = e.Logic.(T)
	}
	return x, ok
}

// NoTotem stands for the hand of somebody who holds no totem.
const NoTotem = math.MaxUint8

// savedByTotem keeps somebody alive who holds a totem, or whom a listener does not want to die.
func (s *Entities) savedByTotem(e *entity.Entity, l *Living, h *hurt) bool {
	if h.ignoresInvulnerable {
		return false
	}
	hand, _ := s.totemOf(e, l)
	saves := s.env.Listener.Reviving(e, hand)
	if e = s.followed(e); !saves || !l.Dead() || s.roomOf(e) == nil {
		return !l.Dead()
	}
	hand, st := s.totemOf(e, l) // the listener may have taken it
	if hand == NoTotem {
		st = item.Stack{Item: s.data.ID("minecraft:item", "minecraft:totem_of_undying"), Count: 1}
	} else if p, ok := e.Logic.(*Player); ok {
		p.Inventory.Set(p.slot(hand == OffHand), shrunk(st))
		s.tally(p, st)
		p.wear(s)
	} else {
		s.wear(e, l, hand, shrunk(st))
	}
	s.SetHealth(e, 1)
	s.workOf(e, first(s.compoundPart(st, totemPart).List("death_effects")), ByTotem)
	s.show(e, &out.EntityStatus{ID: int32(e.ID), Code: s.known.revived})
	return true
}

func (s *Entities) totemOf(e *entity.Entity, l *Living) (hand uint8, st item.Stack) {
	for _, gear := range [...]uint8{MainHand, OffHand} {
		st := l.Gear[gear]
		if p, ok := e.Logic.(*Player); ok {
			st = p.equipment(gear)
		}
		if s.compoundPart(st, totemPart) != nil {
			return gear, st
		}
	}
	return NoTotem, item.Stack{}
}

func shrunk(st item.Stack) item.Stack {
	if st.Count--; st.Count <= 0 {
		return item.Stack{}
	}
	return st
}

// --- entities out of items ----------------------------------------------------------------------------------------------

// UseOn lets a player use what it holds on the side of a block: eggs hatch there, frames hang, minecarts stand on rails, and rockets start.
func (s *Entities) UseOn(p *Player, off bool, at geom.BlockPos, side geom.Face, cursor [3]float32) bool {
	slot := p.slot(off)
	st := p.Inventory.Get(slot)
	if !alive(p.Entity) || p.Dead() || p.Mode == Spectator || st.Count <= 0 {
		return false
	}
	r := s.roomOf(p.Entity)
	state, ok := r.Blocks.Get(at)
	if !ok {
		return false
	}
	if s.data.Hatches(st.Item) != registry.None {
		firm := s.data.States[state].Collision != 0
		if firm {
			at = beside(at, side)
		}
		return s.Hatch(r.Level, &price{p, slot, st}, st, s.nestIn(r.Level, at, s.inside(st), firm && side == geom.Up), Hatched) != nil
	}
	if s.isItem(st, brushItem) {
		return p.using.what == idle && s.begin(p, using{what: brushes, off: off, st: st, lasts: brushing})
	}
	if s.isItem(st, "minecraft:lead") {
		return s.Tie(p, at, off)
	}
	if s.isItem(st, rocketItem) {
		spot := at.Corner()
		for i, to := range [...]*float64{&spot.X, &spot.Y, &spot.Z} {
			if v := cursor[i]; v >= 0 && v <= 1 {
				*to += float64(v)
			}
		}
		return s.setOff(p, slot, st, spot, side)
	}
	if s.isItem(st, compass) && s.data.BlockOf(state).Key == lodestone {
		return s.bindCompass(p, slot, st, at)
	}
	if s.part(st, cushionPart) != nil {
		return s.putCushion(p, slot, off, st, at, side, cursor)
	}
	kind := s.Types.ID(s.data.Items[st.Item].Key)
	if kind == registry.None {
		return false
	}
	switch info := s.Types.Info(kind); {
	case info.Class == crystalClass:
		return s.putCrystal(p, slot, off, kind, st, at, side)
	case info.Is("HangingEntity"):
		return s.putUp(p, slot, off, kind, st, at, side)
	case s.isStand(kind):
		return s.putStand(p, slot, off, kind, st, at, side)
	case !info.Is("AbstractMinecart") || s.tracks[state] == nil:
		return false
	}
	spot := middle(at)
	spot.Y += railHeight
	if s.tracks[state].rise != 0 {
		spot.Y += 0.5
	}
	return s.launch(r.Level, kind, spot, 0, st, &price{p, slot, st}, func(e *entity.Entity) bool {
		return s.env.Listener.Setting(p, e, at, side, off)
	}) != nil
}

func beside(p geom.BlockPos, side geom.Face) geom.BlockPos {
	d := [...]geom.BlockPos{geom.Down: {Y: -1}, geom.Up: {Y: 1}, geom.North: {Z: -1}, geom.South: {Z: 1}, geom.West: {X: -1}, geom.East: {X: 1}}[side]
	return geom.BlockPos{X: p.X + d.X, Y: p.Y + d.Y, Z: p.Z + d.Z}
}

// pondAhead finds the source of a fluid that a player looks at.
func (s *Entities) pondAhead(p *Player) (at geom.BlockPos, ok bool) {
	r, from, way, far := s.roomOf(p.Entity), p.Body.Pos, p.Body.Rot.Direction(), p.Value(s.known.blockReach)
	from.Y += float64(s.eye(p.Entity))
	if hit, blocked := r.space.Trace(from, plus(from, overlay(way, far, far, far))); blocked {
		far = math.Sqrt(between(from, hit.At))
	}
	for d := 0.0; d < far; d += boatStep {
		at = blockAt(plus(from, overlay(way, d, d, d)))
		state, _ := r.Blocks.Get(at)
		if s.data.Fluids[s.data.States[state].Fluid].Source {
			return at, true
		}
	}
	return at, false
}

const boatStep = 0.1 // blocks between two looks for water

// launchBoat puts the boat in a hand where its player looks, on the ground or on water.
func (s *Entities) launchBoat(p *Player, off bool, st item.Stack) bool {
	kind := s.Types.ID(s.data.Items[st.Item].Key)
	if kind == registry.None || !s.Types.Info(kind).Is("AbstractBoat") {
		return false
	}
	r, from, way, far := s.roomOf(p.Entity), p.Body.Pos, p.Body.Rot.Direction(), p.Value(s.known.blockReach)
	from.Y += float64(s.eye(p.Entity))
	along := func(far float64) geom.Vec3 {
		return plus(from, geom.Vec3{X: way.X * far, Y: way.Y * far, Z: way.Z * far})
	}
	hit, found := r.space.Trace(from, along(far))
	if found {
		far = math.Sqrt(between(from, hit.At))
	}
	at := hit.At
	for d := 0.0; d < far; d += boatStep {
		point := along(d)
		b := blockAt(point)
		state, _ := r.Blocks.Get(b)
		if water, _ := r.space.Fluids(state, b); water > 0 && point.Y <= float64(b.Y)+float64(water) {
			at, found = point, true
			break
		}
	}
	side, clicked := geom.Up, blockAt(at)
	if hit.At == at {
		side, clicked = hit.Face, hit.Block
	}
	return found && s.launch(r.Level, kind, at, p.Body.Rot.Yaw, st, &price{p, p.slot(off), st}, func(e *entity.Entity) bool {
		return s.env.Listener.Setting(p, e, clicked, side, off)
	}) != nil
}
