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
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Stand is the logic of armor stands. Their pose and what they are like are only in their metadata.
type Stand struct {
	Living

	eyes   float32
	shaken uint64 // tick until which another hit breaks it
	ground entity.Contact
	grip   geom.Vec3
	rest   rest
	boots  item.Stack
	at     geom.Vec3 // where it rests
	nap    int32     // ticks until it looks at the blocks again
	floats bool      // while it rests
	fixed  bool      // plugins want that nothing moves it
	idle   bool      // or that nothing at all happens to it
	lively bool      // or that it moves although the settings are against it
}

// stands are the metadata fields of armor stands.
type stands struct {
	flags entity.Slot
	poses [6]entity.Slot
}

const standsVanish = 775 // protocol of the first version in which stands keep to the curse of vanishing

// Bits of the flags of armor stands.
const (
	standSmall  = 1
	standArms   = 4
	standBare   = 8 // without a base plate
	standMarker = 16
)

const (
	smallStand   = 0.5
	standWeight  = 0.08
	secondHit    = 5    // ticks within which another hit breaks it
	standBurns   = 5    // seconds
	scorched     = 0.15 // damage of a fire that it stands in already
	charred      = 4
	standLeast   = 0.5 // health with which it falls apart
	eighth       = 45  // degrees that a new one is turned by
	disabledTake = 8   // place of the bits for what cannot be taken off, and put on
	disabledPut  = 16
)

var (
	posedParts   = [...]string{"Head", "Body", "LeftArm", "RightArm", "LeftLeg", "RightLeg"}
	posedFields  = [...]string{"DATA_HEAD_POSE", "DATA_BODY_POSE", "DATA_LEFT_ARM_POSE", "DATA_RIGHT_ARM_POSE", "DATA_LEFT_LEG_POSE", "DATA_RIGHT_LEG_POSE"}
	disabledBits = [gearSlots]uint8{MainHand: 0, Feet: 1, Legs: 2, Chest: 3, Head: 4, OffHand: 5, BodyArmor: 6, Saddle: 7}
	standShapes  = [...]struct {
		name string
		bit  uint8
	}{{"Small", standSmall}, {"ShowArms", standArms}, {"NoBasePlate", standBare}, {"Marker", standMarker}}
)

func (s *Entities) readStands() {
	s.stands.flags = s.Types.Slot("ArmorStand", "DATA_CLIENT_FLAGS")
	for i, name := range posedFields {
		s.stands.poses[i] = s.Types.Slot("ArmorStand", name)
	}
}

func (s *Entities) isStand(kind registry.ID) bool { return s.Types.Info(kind).Class == "ArmorStand" }

// like reports whether a stand has one of its bits.
func (s *Entities) like(e *entity.Entity, bit uint8) bool { return e.Flag(s.stands.flags, bit) }

// shape brings the size of a stand in line with its flags.
func (s *Entities) shape(e *entity.Entity, x *Stand) {
	size, eyes := s.built(e, e.Body.Pose, false)
	switch {
	case s.prone(e, e.Body.Pose):
	case s.like(e, standMarker):
		size, eyes = entity.Size{}, 0
	case s.like(e, standSmall):
		size = entity.Size{Width: size.Width * smallStand, Height: size.Height * smallStand}
		eyes = size.Height
	}
	x.eyes, x.rest.now = eyes, false
	edit(e, func(b *entity.Body) { b.Size = size })
	if r := s.roomOf(e); r != nil && r.ents.ByID(e.ID) == e {
		r.ents.Moved(e)
	}
}

func (s *Entities) loadStand(e *entity.Entity, c *nbt.Compound) {
	x := &Stand{Living: newLiving(s.data, e.Type)}
	e.Logic = x
	s.restore(e, &x.Living, c)
	if may, said := c.Bool("Paper.CanMove"); said {
		x.fixed = !may
	}
	if may, said := c.Bool("Paper.CanTickOverride"); said {
		x.idle, x.lively = !may, may
	}
	s.dressUp(e)
	gear := s.savedGear(c)
	s.dress(e, &x.Living, func(slot uint8) item.Stack { return gear[slot] })
	s.shape(e, x)
}

func (x *Stand) save(s *Entities, e *entity.Entity, c *nbt.Compound) {
	x.keep(s, c)
	for _, shape := range standShapes {
		on := s.like(e, shape.bit)
		note(c, shape.name, switched(on), !on)
	}
	hidden := e.Flag(s.known.flags, flagInvisible)
	note(c, "Invisible", switched(hidden), !hidden)
	pose := nbt.NewCompound()
	for i, slot := range s.stands.poses {
		if a, ok := e.Meta[slot].([3]float32); ok {
			pose.Put(posedParts[i], nbt.NewList(nbt.Float, a[0], a[1], a[2]))
		}
	}
	note(c, "Pose", pose, pose.Len() == 0)
}

// --- how it moves -------------------------------------------------------------------------------------------------------

// weightless reports whether nothing moves a stand.
func (x *Stand) weightless(s *Entities, e *entity.Entity) bool {
	hovers, _ := e.Meta[s.known.noGravity].(bool)
	return hovers || x.fixed || s.like(e, standMarker)
}

func (x *Stand) act(w *worker, e *entity.Entity, dst []tick.Intent) []tick.Intent {
	if w.s.misfits(e, &x.Living) {
		dst = append(dst, tick.Intent{Kind: tick.Custom, Do: func(*tick.Tick) { w.s.refits(e, x) }})
	}
	if x.idle || w.room.set.StillStands && !x.lively || e.Vehicle != 0 && x.Fire <= 0 || !x.Jumping && x.jumpWait == 0 && !x.charms.due(e.Body.Pos) && x.rests(w, e) {
		return dst
	}
	b := &e.Next
	e.Next = e.Body
	dst = append(dst, moved(e))
	s := w.s
	if b.Pos.Y < float64(w.room.Dim.MinY-voidDepth) {
		dst = append(dst, hurtLater(e.ID, s.Damage(belowWorld).Type, voidDamage))
	}
	if x.Fire > 0 {
		if x.Fire%burnEvery == 0 {
			dst = append(dst, hurtLater(e.ID, s.Damage(onFire).Type, 1))
		}
		x.Fire--
	}
	if x.charms.due(b.Pos) {
		l, id := w.room.Level, e.ID
		dst = append(dst, tick.Intent{Kind: tick.Custom, Do: func(*tick.Tick) { s.charmsStand(l, id) }})
	}
	x.floats = x.weightless(s, e)
	if x.floats || e.Vehicle != 0 {
		x.settleDown(w, e)
		return dst
	}
	x.fluids = w.fluidsAround(b, x.eyes)
	b.Vel = halted(b.Vel)
	x.leap(s, w.space, b, &x.ground, wadesAt(x.eyes), 0)
	speed, d := b.Vel, drift{grip: x.grip, fallen: x.Fallen}
	stood, loses := b.OnGround, x.losses(&s.known)
	_, up := loses.keeps(1)
	up = e.Keeps(up)
	traits := entity.Traits{Stance: entity.Stance{Snow: s.Treads(e) || s.lightFooted(x.Gear[Feet])}, Gravity: standWeight, Drag: float32(up), Bounce: loses.bounce, Easy: loses.easy, Living: true}
	contact, ok := w.travel(b, &d, &traits)
	if !ok {
		e.Next = e.Body
		return dst
	}
	x.ground = contact
	w.space.Stick(b, &x.ground, entity.Stance{})
	f := w.s.feel(w.space, newWay(b.Size, e.Body.Pos, b.Pos, speed), d.fallen)
	b.Vel.Y = f.carry(b.Vel.Y)
	x.grip = s.clutch(&x.Living, &f, false)
	if deep := x.falls(b, b.Pos.Y-e.Body.Pos.Y, f.caught, f.wet); deep > 0 && len(e.Riders) > 0 {
		dst = append(dst, tick.Intent{Kind: tick.Custom, Do: func(*tick.Tick) {
			if s.in(w.room, e) {
				s.jolts(w.room, e, &e.Body, deep)
			}
		}})
	}
	switch {
	case x.fluids.Water > 0:
		_, side := loses.wades(0, swimDrag, stood)
		b.Vel = overlay(b.Vel, side, swimDrag, side)
		b.Vel.Y = sinking(b.Vel.Y, standWeight, speed.Y <= 0)
	case x.fluids.Lava > 0:
		b.Vel = overlay(b.Vel, 0.5, 0.5, 0.5)
		b.Vel.Y -= standWeight / 4
	default:
		slip := float32(1)
		if stood {
			slip = w.space.Slip(b, &x.ground)
		}
		side, _ := loses.keeps(slip)
		side = e.Keeps(side)
		b.Vel.Y -= standWeight
		b.Vel = overlay(b.Vel, side, up, side)
	}
	f.brake(b)
	switch {
	case f.wet:
		x.Fire = 0
	case f.lavas > 0:
		x.Fire = max(x.Fire, lavaFire)
	case f.flame > 0:
		dst = append(dst, hurtLater(e.ID, s.Damage(inFire).Type, f.flame))
	case f.embers > 0:
		dst = append(dst, touchedLater(e.ID, s.Damage(campfire).Type, f.embers, f.ember))
	}
	if f.noticed || w.treads(b) {
		l, id := w.room.Level, e.ID
		dst = append(dst, tick.Intent{Kind: tick.Custom, Do: func(*tick.Tick) { s.weighsOn(l, id) }})
	}
	if f.strung {
		dst = append(dst, w.flies(e, speed))
	}
	x.settleDown(w, e)
	return dst
}

// falls follows how deep a stand falls, and returns it at the end of a fall. Its boots hear of that.
func (x *Stand) falls(b *entity.Body, rise float64, caught, wet bool) (deep float64) {
	switch x.Fallen = max(x.Fallen, x.Fallen-rise); {
	case caught, wet, x.fluids.Water > 0:
		x.Fallen = 0
	case x.fluids.Lava > 0:
		x.Fallen *= lavaCushion
	}
	if b.OnGround && x.Fallen > 0 {
		x.charms.again()
		deep, x.Fallen = x.Fallen, 0
	}
	return deep
}

func (s *Entities) charmsStand(l *tick.Level, id entity.ID) {
	if e := l.Ents.ByID(id); e != nil {
		if x, ok := e.Logic.(*Stand); ok {
			s.enchant(s.rooms[l.Index], e, &x.Living)
		}
	}
}

// rests reports whether nothing has changed for a stand that stood still. Nearly all of them do, and there may be thousands.
func (x *Stand) rests(w *worker, e *entity.Entity) bool {
	r := &x.rest
	if !r.now || x.Fire > 0 || e.Body.Vel != r.speed || e.Body.Pos != x.at || x.boots != x.Gear[Feet] || x.floats != x.weightless(w.s, e) {
		return false
	}
	if x.floats {
		return true
	}
	base, _ := w.room.Blocks.Get(x.ground.Support)
	if x.nap--; x.nap > 0 {
		return base == r.base
	}
	x.nap = restingGap
	here, _ := w.room.Blocks.Get(blockAt(e.Body.Pos))
	return base == r.base && here == r.here
}

// settleDown remembers how a stand rests. What it may be next to, such as fire or pressure plates, keeps it awake.
func (x *Stand) settleDown(w *worker, e *entity.Entity) {
	b, r := &e.Next, &x.rest
	if x.at, x.boots, r.speed = b.Pos, x.Gear[Feet], b.Vel; x.floats {
		r.now = true
		return
	}
	r.now = b.OnGround && x.ground.Supported && !x.ground.Sprung && b.Pos == e.Body.Pos && b.Vel.X == 0 && b.Vel.Z == 0 && x.fluids.Water <= 0 && x.fluids.Lava <= 0 && x.grip == (geom.Vec3{})
	r.base, _ = w.room.Blocks.Get(x.ground.Support)
	r.here, _ = w.room.Blocks.Get(blockAt(b.Pos))
	if t := &w.s.touches[w.s.data.States[r.here].Block]; t.kind != harmless || t.inside || w.treads(b) || w.space.Drives(x.ground.Support) {
		r.now = false
	}
}

func (x *Stand) settle(s *Entities, e *entity.Entity) {
	s.flame(e, x.Fire > 0)
}

// --- hits ---------------------------------------------------------------------------------------------------------------

func (s *Entities) hurtStand(e *entity.Entity, x *Stand, src Source, amount float32) bool {
	about := s.hurtOf(src.Type)
	l := s.Level(e)
	p, _ := s.playerOf(src.By)
	creative := p != nil && p.Abilities.Instabuild
	is := func(tag key.Key) bool { return s.data.Tagged(damageTypes, "minecraft:"+tag, src.Type) }
	marker, hidden := s.like(e, standMarker), e.Flag(s.known.flags, flagInvisible)
	switch {
	case x.Dead() || s.spares(l, src.By):
		return false
	case about.ignoresInvulnerable:
	case x.Invulnerable && !creative, marker, about.fire && s.Types.Info(e.Type).FireImmune:
		return false
	}
	// Plugins hear of hits on one that nobody sees, too, but have to allow them.
	hit := Hit{Source: src, Amount: amount, Refused: hidden && !about.ignoresInvulnerable}
	if !s.permits(e, &hit) || !alive(e) || x.Dead() {
		return false
	}
	switch {
	case about.ignoresInvulnerable:
		s.fell(e, x, src, nil)
		return false
	case is("is_explosion"):
		s.shatterStand(e, x, src)
		return false
	case is("ignites_armor_stands"):
		if x.Fire > 0 {
			s.wound(e, x, src, scorched)
		} else {
			s.Ignite(e, standBurns*perSecond)
		}
		return false
	case is("burns_armor_stands"):
		if x.Health > standLeast {
			s.wound(e, x, src, charred)
		}
		return false
	}
	kills := is("always_kills_armor_stands")
	if !kills && !is("can_break_armor_stand") || p != nil && !p.Abilities.MayBuild {
		return src.Type == s.Damage(goatButt).Type // a goat only throws it
	}
	if creative {
		s.play(e, "minecraft:entity.armor_stand.break", 1, 1, true)
		s.splinter(e)
		s.breakStand(e, src.By)
		return true
	}
	if s.clock >= x.shaken && !kills {
		x.shaken = s.clock + secondHit + 1
		if code, err := s.data.EntityEvent("ARMORSTAND_WOBBLE"); err == nil {
			s.show(e, &out.EntityStatus{ID: int32(e.ID), Code: code})
		}
		s.noiseBy(e, noise.Hurt, src.By)
		return true
	}
	itself := s.one(s.Types.Info(e.Type).Key)
	if name, _ := e.Meta[s.known.customName].(*text.Text); name != nil && itself.Count > 0 {
		itself = s.env.Items.With(itself, s.data.ID(components, "minecraft:custom_name"), name.Value)
	}
	s.fell(e, x, src, []item.Stack{itself})
	return true
}

// wound takes health away from a stand until it falls apart.
func (s *Entities) wound(e *entity.Entity, x *Stand, src Source, amount float32) {
	if x.Health-amount <= standLeast {
		s.shatterStand(e, x, src)
		return
	}
	s.SetHealth(e, x.Health-amount)
	s.noiseBy(e, noise.Hurt, src.By)
}

func (s *Entities) shatterStand(e *entity.Entity, x *Stand, src Source) {
	s.fell(e, x, src, []item.Stack{})
}

// breakStand takes a stand away. Catalysts feel the death of a being that is worth nothing.
func (s *Entities) breakStand(e, by *entity.Entity) {
	l, at := s.Level(e), e.Body.Pos
	if s.breaks(e, by); !alive(e) && s.feeling != nil {
		s.feeling.Dies(l, at, 0)
	}
}

// fell ends a stand. It leaves drops and what it wears, or nothing at all when drops is nil.
func (s *Entities) fell(e *entity.Entity, x *Stand, src Source, drops []item.Stack) {
	l, at := s.Level(e), blockAt(e.Body.Pos)
	d := Death{Source: src, Drops: drops}
	if drops != nil {
		for _, st := range x.Gear {
			if st.Count > 0 && (s.data.Version.Protocol < standsVanish || !s.env.Spells.Vanishes(st)) {
				d.Drops = append(d.Drops, st)
			}
		}
	}
	if !s.env.Listener.Dying(e, &d) || !alive(e) && e.Removed != entity.Discarded {
		return
	}
	if alive(e) && drops != nil {
		s.play(e, "minecraft:entity.armor_stand.break", 1, 1, true)
		s.splinter(e)
	}
	if alive(e) {
		s.breakStand(e, src.By)
	}
	for _, st := range d.Drops {
		if st.Count > 0 {
			s.Pop(l, at, st)
		}
	}
	s.Award(l, e.Body.Pos, d.Experience)
}

// splinter shows the wood of a broken stand.
func (s *Entities) splinter(e *entity.Entity) {
	kind := s.data.ID("minecraft:particle_type", "minecraft:block")
	wood := s.plainState("minecraft:oak_planks")
	if kind == registry.None || wood == 0 {
		return
	}
	size, at := e.Body.Size, e.Body.Pos
	at.Y += float64(size.Height) * 2 / 3
	s.env.Audience.Watchers(e, &out.Particles{
		Type: kind, Options: wood, At: at, Spread: [3]float32{size.Width / 4, size.Height / 4, size.Width / 4}, Speed: 0.05, Count: 10,
	})
}

// --- what players do with them ------------------------------------------------------------------------------------------

// slotFor returns where a stand wears an item.
func (s *Entities) slotFor(e *entity.Entity, st item.Stack, disabled int32) uint8 {
	about := s.compoundPart(st, wornPart)
	name, _ := about.String("slot")
	if wearers, limited := about.Get("allowed_entities"); limited && !slices.Contains(s.named(entityTypes, wearers), e.Type) {
		return MainHand
	}
	for gear := range uint8(BodyArmor) {
		if gearNames[gear] == name && disabled>>disabledBits[gear]&1 == 0 {
			return gear
		}
	}
	return MainHand
}

// touched returns which piece of a stand a click at a height is meant for.
func (s *Entities) touched(e *entity.Entity, x *Stand, height float64) uint8 {
	small := s.like(e, standSmall)
	if small {
		height /= smallStand
	}
	within := func(low, usual, forSmall float64) bool {
		if small {
			usual = forSmall
		}
		return height >= low && height < low+usual
	}
	worn := func(gear uint8) bool { return x.Gear[gear].Count > 0 }
	chest := 0.9
	if small {
		chest += 0.3
	}
	switch {
	case within(0.1, 0.45, 0.8) && worn(Feet):
		return Feet
	case within(chest, 0.7, 1) && worn(Chest):
		return Chest
	case within(0.4, 0.8, 1) && worn(Legs):
		return Legs
	case height >= 1.6 && worn(Head):
		return Head
	case !worn(MainHand) && worn(OffHand):
		return OffHand
	}
	return MainHand
}

// useStand lets a player exchange something with a stand.
func (s *Entities) useStand(p *Player, e *entity.Entity, x *Stand, t Touch) bool {
	slot := p.slot(t.Off)
	st := p.Inventory.Get(slot)
	if s.like(e, standMarker) || s.isItem(st, "minecraft:name_tag") {
		return false
	}
	disabled, _ := e.Extra.Int32("DisabledSlots")
	gear := s.slotFor(e, st, disabled)
	if st.Count <= 0 {
		if gear = s.touched(e, x, t.At.Y); disabled>>disabledBits[gear]&1 != 0 {
			gear = MainHand
		}
		if x.Gear[gear].Count <= 0 || gear == OffHand && !s.like(e, standArms) {
			return false
		}
	} else if disabled>>disabledBits[gear]&1 != 0 || (gear == MainHand || gear == OffHand) && !s.like(e, standArms) {
		return false
	}
	old := x.Gear[gear]
	shut := disabledPut
	if old.Count > 0 {
		shut = disabledTake
	}
	if disabled>>(int32(disabledBits[gear])+int32(shut))&1 != 0 {
		return false
	}
	r := s.roomOf(e)
	if !s.env.Listener.Arming(p, e, st, old, gear, t.Off) || !s.in(r, e) || !s.in(r, p.Entity) || p.Dead() || p.Inventory.Get(slot) != st || x.Gear[gear] != old || e.Logic != any(x) {
		return true
	}
	switch {
	case p.Abilities.Instabuild && old.Count <= 0 && st.Count > 0:
		s.wear(e, &x.Living, gear, st.WithCount(1))
	case st.Count <= 1:
		p.Inventory.Set(slot, old) // before anybody hears of it
		s.wear(e, &x.Living, gear, st)
	case old.Count > 0:
		return false
	default:
		p.Inventory.Set(slot, shrunk(st))
		s.wear(e, &x.Living, gear, st.WithCount(1))
	}
	if st.Count > 0 {
		s.waves(p, slot)
	}
	return true
}

// wear puts one piece on a being.
func (s *Entities) wear(e *entity.Entity, l *Living, gear uint8, st item.Stack) {
	s.dress(e, l, func(slot uint8) item.Stack {
		if slot == gear {
			return st
		}
		return l.Gear[slot]
	})
}

// Wear puts a piece of equipment on a being that is no player, and shows it to everybody.
func (s *Entities) Wear(e *entity.Entity, gear uint8, st item.Stack) {
	if l := LivingOf(e); l != nil && gear < gearSlots {
		s.wear(e, l, gear, st)
	}
}

// putStand lets a player put an armor stand on a block. It returns false when nothing happens.
func (s *Entities) putStand(p *Player, slot int, off bool, kind registry.ID, st item.Stack, on geom.BlockPos, side geom.Face) bool {
	if side == geom.Down {
		return false
	}
	r, at := s.roomOf(p.Entity), on
	if state, _ := r.Blocks.Get(on); s.data.States[state].Flags&registry.Replaceable == 0 {
		at = beside(on, side)
	}
	size, _ := s.Types.Size(kind, 0, false)
	may := func() bool {
		box := size.At(middle(at))
		free := r.space.Free(box, entity.Stance{})
		r.ents.InBox(box, func(o *entity.Entity) bool {
			p, isPlayer := o.Logic.(*Player)
			free = free && isPlayer && p.Mode == Spectator
			return free
		})
		return free && s.in(r, p.Entity) && !p.Dead() && p.Inventory.Get(slot) == st
	}
	if !may() {
		return false
	}
	yaw := math.Floor((float64(between180(p.Body.Rot.Yaw-180))+eighth/2)/eighth) * eighth
	e := s.unpack(s.roomOf(p.Entity), kind, st, middle(at), nbt.NewCompound().Put("Rotation", nbt.NewList(nbt.Float, float32(yaw), float32(0))))
	if e == nil {
		return false
	}
	e.Dim = r.Dim.Key
	if !s.env.Listener.Placing(p, e, on, side, off, st) || !may() || !s.bring(&price{p, slot, st}, e, r.Level, BySomebody) {
		return false
	}
	s.play(e, "minecraft:entity.armor_stand.place", 0.75, 0.8, true)
	s.noiseBy(e, noise.Place, p.Entity)
	return true
}

func (s *Entities) dispenseStand(d Dispenser, front geom.BlockPos) bool {
	kind := s.Types.ID(s.data.Items[d.Item.Item].Key)
	if kind == registry.None || !s.isStand(kind) {
		return false
	}
	c := nbt.NewCompound().Put("Rotation", nbt.NewList(nbt.Float, yawTo(facing(d.Way)), float32(0)))
	e := s.unpack(s.rooms[d.Level.Index], kind, d.Item, middle(front), c)
	if e == nil {
		return false
	}
	e.Dim = d.Level.Dim.Key
	if !s.appear(e, d.Level, "DISPENSER") {
		return false
	}
	if s.has("minecraft:frostbite") {
		s.sound(d.Level, e.Body.Pos, "minecraft:entity.armor_stand.place", sourceBlocks, 0.75, 0.8)
	}
	return true
}
