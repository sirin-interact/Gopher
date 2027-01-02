package entities

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Inventory is what a player carries: 36 slots starting with the hotbar, then feet, legs, chest, head, off hand, body and saddle.
type Inventory interface {
	Get(slot int) item.Stack
	// Rev grows with every change.
	Rev() uint64
	Set(slot int, s item.Stack)
	// Give adds a stack, first where the same item is, and returns the rest.
	Give(s item.Stack, held int) item.Stack
	Read(*nbt.List)
	Write() *nbt.List
}

const (
	mainSlots   = 36
	hotbarSlots = 9
	allSlots    = 43
)

// inventorySlots are the slots of the inventory behind the places for equipment. The first one is the held slot.
var inventorySlots = [gearSlots]int{MainHand: -1, OffHand: 40, Feet: 36, Legs: 37, Chest: 38, Head: 39, BodyArmor: 41, Saddle: 42}

// Client sends messages to the player's own client.
type Client interface {
	Send(out.Message)
}

// Player is the logic of a player. Its entity keeps its id when the player respawns or changes the level.
type Player struct {
	*entity.Entity
	Living

	Name      string
	Client    Client // nil while nobody plays
	Inventory Inventory
	Ender     Inventory // may be nil
	Held      int       // hotbar slot
	selected  func(int)
	worn      outfit // when it last got dressed
	wielded   registry.ID
	dread     dread
	Mode      Mode
	Previous  Mode      // NoMode when it never changed
	ModeWhy   ModeCause // while listeners are asked about another mode
	ModeNote  text.Text // what one that has refused the last one says to who wanted it
	Abilities Abilities
	Food      Food
	Meal      item.Stack // what it eats while listeners are asked about its food level
	XP        Experience
	Score     int32
	LastDeath *Spot // nil when it never died
	Home      *Home // nil for the spawn of the world
	Sleepless bool  // the night ends without its sleep
	Unnoticed bool  // no monsters appear because of it
	Away      bool  // it watches the end of the game, and nothing hurts it
	Keys      uint8 // that its client holds down, as in in.Input
	// FlightFall is what plugins say about damage from falls while it may fly.
	FlightFall FlightFall
	// HealthScale is what the own client believes the most health to be, 0 for the truth.
	HealthScale float32

	went        geom.Vec3        // since the last tick
	pace        geom.Vec3        // in the last tick
	facing      float32          // its yaw in the last tick, as beings know it that are stared at
	stride      float64          // to the side, as its client said last, 0 after a tick without word
	strode      bool             // in this tick
	coasting    bool             // still moving from a jump or a plugin's push
	velocityDue bool             // the client has not been told yet
	late        bool             // that is because of something during the tick
	restY       float64          // downward speed between turns on the ground
	sway        sway             // what the server alone knows of its speed
	touched     touched          // by its spear
	Blown       *Blown           // the last explosion that a fall can follow
	swung       int32            // ticks since its last hit
	waving      uint64           // clock from which on its arm shows again
	wants       uint8            // what its client wants a vehicle to do
	put         bool             // moved by the server without a teleport
	eyesFree    bool             // and its client may go on looking where it looks
	pressed     bool             // has just asked to get off
	mounted     bool             // its file has the vehicle that it left the game with
	thrown      []*entity.Entity // ender pearls that nobody has asked for yet
	levelTold   struct {
		known bool
		level int32
	}
	orbPause    int32
	using       using
	bed         Bed // while it sleeps
	sleeps      bool
	slept       int32
	rose        int32 // its age when it got up, 0 before the first sleep
	dreams      bool  // slept long enough once
	pauses      []pause
	seeks       bool      // the way for an eye of ender
	weary       bool      // for lack of sleep, as noteSleepers found
	patrol      int32     // ticks until the next try of its own
	spin        twirl     // with a trident
	glided      int32     // ticks of its flight
	flew        geom.Vec3 // in the last move of a flight, without up and down
	keepsLevels bool      // when it respawns
	left        bool      // it has left, or others hear of that right now. Its file is written already
	legacy      Legacy
	dying       bool
	returns     bool // to life
	afterwards  []func()
	line        line  // of its fishing rod
	level       int32 // tick of the last sound of a new level
	shown       status
	lent        bool // its pose is one that a plugin gave it until its next tick
	lending     bool // others still see such a pose instead of its own
	combat      combat
	data        *nbt.Compound // keys nobody models, saved unchanged
}

// outfit is what the equipment of a player follows from.
type outfit struct {
	rev  uint64 // of the inventory
	held int
}

// combat lasts from the first hit by a being until nothing has hurt the player for a while.
type combat struct {
	on          bool
	since, hurt int32 // ages
}

const (
	combatCheck = 20
	combatPause = 300
)

func (c *combat) ends(now int32) bool {
	return c.on && now%combatCheck == 0 && now-c.hurt > combatPause
}

func (p *Player) beginCombat(by *entity.Entity) {
	p.combat.hurt = p.Age
	if !p.combat.on && LivingOf(by) != nil {
		p.combat.on, p.combat.since = true, p.Age
		p.send(&out.CombatBegins{})
	}
}

func (p *Player) endCombat() {
	if p.combat.on {
		p.combat.on = false
		p.send(&out.CombatEnds{Ticks: p.Age - p.combat.since})
	}
}

// Blown is an explosion that has reached a player: where the player was, and what exploded. By is nil for a block.
type Blown struct {
	At   geom.Vec3
	By   *entity.Entity
	Amid bool  // the player is still in the fall in which it came, which does not count
	Fell bool  // the player has begun to fall since
	age  int32 // of the player then
}

// Spot is a block in a dimension.
type Spot struct {
	Dim key.Key
	Pos geom.BlockPos
}

// Home is where a player wants to wake up after its death.
type Home struct {
	Spot
	Rot    geom.Rot
	Forced bool // also without a bed or anchor
}

// status is what the own client knows.
type status struct {
	health, scale  float32
	food           int32
	hungry         bool // no saturation left
	xp             Experience
	known, xpKnown bool
}

// NewPlayer returns a player who is in no level yet, as somebody who joins for the first time.
func (s *Entities) NewPlayer(id entity.UUID, name string, inventory Inventory, mode Mode) *Player {
	p := &Player{
		Entity: s.Types.New(s.newPlayerID(), id, s.known.player), Living: newLiving(s.data, s.known.player),
		Name: name, Inventory: inventory, Previous: NoMode, Food: fed,
		Abilities: Abilities{FlySpeed: flySpeed, WalkSpeed: walkSpeed},
	}
	p.Logic = p
	p.Mode = mode
	p.Abilities.follow(mode)
	s.SetHealth(p.Entity, float32(p.Value(s.known.maxHealth)))
	p.reach(s)
	return p
}

// newPlayerID leaves out the ids whose row in the reports for plugins belongs to somebody who plays already. The one who came first would
// lose it, and plugins would have to ask for everything about that player until something changes.
func (s *Entities) newPlayerID() entity.ID {
	row := func(id entity.ID) uint32 { return uint32(id) % port.PlayerRows }
	id := s.NewID()
	if len(s.players) >= port.PlayerRows {
		return id
	}
	var taken [port.PlayerRows]bool
	for _, p := range s.players {
		taken[row(p.ID)] = true
	}
	for taken[row(id)] {
		id = s.NewID()
	}
	return id
}

func (p *Player) send(m out.Message) {
	if p.Client != nil {
		p.Client.Send(m)
	}
}

// Join puts a player into a level.
func (s *Entities) Join(p *Player, at Place) {
	s.setPlace(p.Entity, at.Pos, at.Rot)
	p.shown = status{}
	_, p.mounted = p.data.Compound(rootVehicle)
	s.enter(p.Entity, at.Level)
	s.players = append(s.players, p)
	s.byBody[p.ID], s.byProfile[p.UUID], p.left = p, p, false
	p.wear(s)
}

// Leave takes a player out of the world. It does nothing for somebody who never joined.
func (s *Entities) Leave(p *Player) {
	if s.byBody[p.ID] != p {
		return
	}
	if p.left = true; alive(p.Entity) {
		if e := s.roomOf(p.Entity).ents.ByID(p.line.hook); e != nil {
			s.exit(e, entity.Discarded) // nothing moves here once nobody is near
		}
		s.exit(p.Entity, entity.Quit)
	}
	s.players = slices.DeleteFunc(s.players, func(o *Player) bool { return o == p })
	delete(s.byBody, p.ID)
	if s.byProfile[p.UUID] == p {
		delete(s.byProfile, p.UUID)
	}
}

// Players returns everybody who joined, in that order. The result is valid until somebody joins or leaves.
func (s *Entities) Players() []*Player { return s.players }

// PlayerByID returns who has an entity id, or nil. It also finds the dead.
func (s *Entities) PlayerByID(id entity.ID) *Player { return s.byBody[id] }

// PlayerByUUID finds a joined player even after the body has left the level on death.
func (s *Entities) PlayerByUUID(id entity.UUID) *Player { return s.byProfile[id] }

func (s *Entities) playerOf(e *entity.Entity) (*Player, bool) {
	if e == nil {
		return nil, false
	}
	p, ok := e.Logic.(*Player)
	return p, ok
}

// room returns how many items like st fit into the inventory.
func (p *Player) room(s *Entities, st item.Stack) int32 {
	size, room := s.env.Items.StackSize(st), int32(0)
	for i := range mainSlots + 1 {
		slot := i
		if i == mainSlots {
			slot = inventorySlots[OffHand]
		}
		have := p.Inventory.Get(slot)
		switch {
		case have.Count <= 0 && slot < mainSlots:
			room += size
		case have.Count > 0 && have.Count < size && item.Same(have, st):
			room += size - have.Count
		}
	}
	return room
}

// EquipmentSlot returns the inventory slot of a piece of equipment, or -1 for an unknown place.
func (p *Player) EquipmentSlot(slot uint8) int {
	if slot == MainHand {
		return p.Held
	}
	if int(slot) >= len(inventorySlots) {
		return -1
	}
	return inventorySlots[slot]
}

func (p *Player) equipment(slot uint8) item.Stack {
	if i := p.EquipmentSlot(slot); i >= 0 {
		return p.Inventory.Get(i)
	}
	return item.Stack{}
}

// held returns what somebody has in its main hand. The equipment that others see follows a player only once in a tick.
func held(e *entity.Entity) item.Stack {
	if p, ok := e.Logic.(*Player); ok {
		return p.equipment(MainHand)
	}
	if l := LivingOf(e); l != nil {
		return l.Gear[MainHand]
	}
	return item.Stack{}
}

func (p *Player) wear(s *Entities) {
	now := outfit{p.Inventory.Rev(), p.Held}
	if p.dressed && p.worn == now {
		return
	}
	p.worn = now
	if s.dress(p.Entity, &p.Living, p.equipment); p.Gear[MainHand].Item != p.wielded {
		p.wielded, p.swung = p.Gear[MainHand].Item, 1 // the present tick counts
	}
}

// strides notes a message of a client about its movement, and rests the end of a tick.
func (p *Player) strides(d geom.Vec3) { p.stride, p.strode = math.Hypot(d.X, d.Z), true }

func (p *Player) rests() {
	if !p.strode {
		p.stride = 0
	}
	p.strode = false
}

// ready lets what somebody holds count now. Otherwise the damage of one item would go with the enchantments of another.
func (p *Player) ready(s *Entities) {
	if r := s.roomOf(p.Entity); r != nil && !r.set.LazyGear && !p.Dead() {
		s.dress(p.Entity, &p.Living, p.equipment)
	}
}

// WatchSelection reports the current slot and each subsequent change to it.
// Passing nil releases the previous function.
func (p *Player) WatchSelection(report func(slot int)) {
	p.selected = report
	if report != nil {
		report(p.Held)
	}
}

// Select changes the held hotbar slot. It ignores slots that do not exist.
func (s *Entities) Select(p *Player, slot int) {
	if slot >= 0 && slot < hotbarSlots && p.Held != slot {
		p.Held = slot
		if p.selected != nil {
			p.selected(slot)
		}
	}
}

func (p *Player) gravity(k *known, falling bool) float64 {
	if weightless, _ := p.Meta[k.noGravity].(bool); weightless {
		return 0
	}
	g := p.Value(k.gravity)
	if falling && len(p.ailments) > 0 && p.Effect(k.softFall) > 0 {
		g = min(g, softGravity)
	}
	return g
}

// coastAtRest also runs on the workers. A player at rest meets the ground
// before gravity and drag take effect on each turn.
func (p *Player) coastAtRest(k *known) {
	p.restY = 0
	if p.Body.OnGround && !p.Abilities.Flying && p.Vehicle == 0 && p.Mode != Spectator && !p.sleeps && !p.Dead() &&
		p.fluids.Water == 0 && p.fluids.Lava == 0 && !p.Flag(k.flags, flagGliding) {
		p.restY = -p.gravity(k, true) * airDrag
	}
	edit(p.Entity, func(b *entity.Body) { b.Vel = geom.Vec3{} })
}

// The client owns the position. Advance the speed a plugin set or a jump
// started using a copy, so neither can move the player a second time.
func (p *Player) stepMotion(s *Entities, r *room) {
	e, k := p.Entity, &s.known
	if !p.Jumping && !p.coasting || p.Dead() || p.sleeps || p.Mode == Spectator || e.Vehicle != 0 || p.Abilities.Flying {
		p.coasting, p.jumpWait = false, 0
		p.coastAtRest(k)
		return
	}
	p.restY = 0
	b := e.Body
	// Use the combined horizontal speed to decide when a player stops.
	if b.Vel.X*b.Vel.X+b.Vel.Z*b.Vel.Z < halt*halt {
		b.Vel.X, b.Vel.Z = 0, 0
	}
	if math.Abs(b.Vel.Y) < halt {
		b.Vel.Y = 0
	}
	gravity := p.gravity(k, b.Vel.Y <= 0)
	var contact entity.Contact
	jumped := p.leap(s, r.space, &b, &contact, wadesAt(s.eye(e)), 0)
	falling, level := b.Vel.Y <= 0, b.Vel.Y == 0
	slip := float32(1)
	if b.OnGround && (b.Vel.X != 0 || b.Vel.Z != 0) {
		slip = r.space.Slip(&b, &contact)
	}
	traits := entity.Traits{Stance: s.feet(e, &p.Living), Gravity: gravity, Drag: float32(airDrag), Step: float32(p.Value(k.stepHeight)), Living: true}
	if _, ok := r.space.Move(&b, &traits); !ok {
		p.coasting = false
		p.coastAtRest(k)
		return
	}
	if level {
		b.OnGround = e.Body.OnGround
	}
	switch {
	case p.fluids.Water > 0:
		b.Vel = overlay(b.Vel, swimDrag, swimDrag, swimDrag)
		b.Vel.Y = sinking(b.Vel.Y, gravity, falling)
	case p.fluids.Lava > wadeDepth:
		b.Vel = overlay(b.Vel, 0.5, 0.5, 0.5)
		b.Vel.Y -= gravity / 4
	case p.fluids.Lava > 0:
		b.Vel = overlay(b.Vel, 0.5, swimDrag, 0.5)
		b.Vel.Y = sinking(b.Vel.Y, gravity, falling) - gravity/4
	default:
		if lift := p.Effect(k.lift); lift > 0 {
			b.Vel.Y += (liftSpeed*float64(lift) - b.Vel.Y) * liftShare
		} else {
			b.Vel.Y -= gravity
		}
		drag := float64(slip * legDrag)
		b.Vel = overlay(b.Vel, drag, airDrag, drag)
	}
	p.coasting = !b.OnGround && b.Vel.Y != 0 || b.Vel.X != 0 || b.Vel.Z != 0
	edit(e, func(current *entity.Body) { current.Vel, current.OnGround = b.Vel, b.OnGround })
	if jumped {
		s.env.Count.Add(e, feat.Custom, "minecraft:jump", 1)
		p.jump(s)
	}
}

// Faced returns the yaw it had at the end of the last tick, which counts until this one ends for all that looks at it.
func (p *Player) Faced() float32 { return p.facing }

func (s *Entities) tickPlayer(r *room, p *Player) {
	e, due := p.Entity, p.velocityDue
	e.Age++
	p.recovers()
	if p.orbPause > 0 {
		p.orbPause--
	}
	if s.misfits(e, &p.Living) {
		s.refit(e)
	}
	ghost := p.Mode == Spectator
	if p.mounted {
		s.remount(r, p)
	}
	s.glide(p)
	s.endure(r, e, &p.Living, ghost)
	if !alive(e) {
		return
	}
	p.dread.turn()
	if p.combat.ends(e.Age) {
		p.endCombat()
	}
	if below, ok := s.presses(r, p); ok {
		if s.feeling.Step(r.Level, below, e); !s.in(r, e) {
			return
		}
	}
	p.pace, p.went, p.facing = p.went, geom.Vec3{}, e.Body.Rot.Yaw
	p.rests()
	p.swung++
	if p.velocityDue && (due || e.Body.Vel != (geom.Vec3{})) { // what has just hurt it counts in the next turn
		p.sendVelocity(s)
		if !s.in(r, e) {
			return
		}
	}
	p.stepMotion(s, r)
	if !s.in(r, e) {
		return
	}
	if p.Dead() {
		if s.StopUsing(p); p.Dead() {
			s.rot(e, &p.Living)
		}
		if alive(e) {
			s.stand(s.roomOf(e), p)
		}
	} else {
		p.wear(s)
		s.enchant(r, e, &p.Living)
		s.spins(r, p)
		s.checkCompasses(r, p)
		s.breatheAhead(p)
		if n := falling(e, s.known.arrows, &p.ArrowCooldown); n > 0 {
			s.lodge(e, n-1, false)
			if !s.in(r, e) {
				return
			}
		}
		s.tickUsing(p)
		if p.sleeps {
			if p.slept = min(p.slept+1, DeeplyAfter); p.slept == DeeplyAfter && !p.dreams {
				if p.dreams = true; !s.env.Listener.Dreaming(p) {
					p.slept = math.MinInt32 // until it goes to bed again
				}
			}
		}
		s.fares(p, ghost)
	}
	s.news(p)
}

// fares is what food and everything around do to a player in its turn. Every step may ask a listener, who may send it to another level.
func (s *Entities) fares(p *Player, ghost bool) {
	e := p.Entity
	if !ghost {
		s.digest(s.roomOf(e), p)
		if !p.gone() { // or its body would take what it has just dropped
			s.gather(s.roomOf(e), p)
		}
	}
	if alive(e) {
		s.stand(s.roomOf(e), p)
	}
	if alive(e) && !ghost && !s.frozen { // who does not move would gather all pushes
		s.sways(s.roomOf(e), p)
	}
	if alive(e) {
		s.cramp(s.roomOf(e), p)
	}
}

// news ends the turn of a player.
func (s *Entities) news(p *Player) {
	if !p.levelTold.known {
		p.levelTold.known, p.levelTold.level = true, p.XP.Level
	} else if was := p.levelTold.level; was != p.XP.Level {
		p.levelTold.level = p.XP.Level
		s.env.Listener.Levelled(p, was)
	}
	s.Inform(p)
}

// presses returns the block that has to know in every tick that a player stands on it. One that walks tells it with every step.
func (s *Entities) presses(r *room, p *Player) (below geom.BlockPos, ok bool) {
	b := &p.Body
	if !b.OnGround || p.went != (geom.Vec3{}) || p.Vehicle != 0 || p.Dead() || p.Mode == Spectator || s.feeling == nil {
		return below, false
	}
	below = blockAt(geom.Vec3{X: b.Pos.X, Y: b.Pos.Y - sole, Z: b.Pos.Z})
	state, _ := r.Blocks.Get(below)
	return below, s.touches[s.data.States[state].Block].under
}

// informed reports whether the own client knows everything that Inform tells about.
func (p *Player) informed() bool {
	return p.shown == status{health: p.Health, scale: p.HealthScale, food: p.Food.Level, hungry: p.Food.Saturation == 0, xp: p.XP, known: true, xpKnown: true}
}

// Inform tells clients what changed about a player.
func (s *Entities) Inform(p *Player) {
	if p.stale() {
		if p.Health > float32(p.Value(s.known.maxHealth)) {
			s.SetHealth(p.Entity, p.Health)
		}
		if list := p.news(false); list != nil {
			s.show(p.Entity, &out.Attributes{ID: int32(p.ID), Values: list})
			p.shown.scale = 0
		}
	}
	s.scale(p)
	if hungry := p.Food.Saturation == 0; !p.shown.known || p.shown.health != p.Health || p.shown.food != p.Food.Level || p.shown.hungry != hungry {
		p.shown.known, p.shown.health, p.shown.food, p.shown.hungry = true, p.Health, p.Food.Level, hungry
		p.send(&out.Health{Health: s.shownHealth(p), Saturation: p.Food.Saturation, Food: p.Food.Level})
	}
	if !p.shown.xpKnown || p.shown.xp != p.XP {
		p.shown.xpKnown, p.shown.xp = true, p.XP
		p.send(&out.Experience{Bar: p.XP.Progress, Level: p.XP.Level, Total: p.XP.Total})
	}
}

// scale makes the own client believe in another number of hearts.
func (s *Entities) scale(p *Player) {
	if p.shown.scale == p.HealthScale {
		return
	}
	most := float64(p.HealthScale)
	if most == 0 {
		most = p.Value(s.known.maxHealth)
	}
	p.shown.scale, p.shown.known = p.HealthScale, false
	p.send(&out.Attributes{ID: int32(p.ID), Values: []out.Attribute{{ID: s.known.maxHealth, Base: most}}})
}

func (s *Entities) shownHealth(p *Player) float32 {
	if p.HealthScale == 0 {
		return p.Health
	}
	return p.Health * p.HealthScale / float32(p.Value(s.known.maxHealth))
}

// Refresh makes the next tick send everything again that the own client knows about its player.
func (s *Entities) Refresh(p *Player) {
	p.shown = status{}
	p.renew()
}

// Traits returns what somebody has to know about the attributes and the equipment of a being it starts to see.
func (l *Living) Traits() ([]out.Attribute, []out.EquipmentSlot) {
	var worn []out.EquipmentSlot
	for slot, st := range l.Gear {
		if st.Count > 0 {
			worn = append(worn, out.EquipmentSlot{Slot: uint8(slot), Item: st})
		}
	}
	return l.news(true), worn
}

const (
	gatherSide = 1.0
	gatherUp   = 0.5
)

// grasp is where a player takes what lies around. In a saddle or a boat that reaches as far as its mount and itself, but not above or below.
func (r *room) grasp(p *Player) geom.AABB {
	box := p.Body.Box()
	if p.Vehicle != 0 {
		if on := r.ents.ByID(p.Vehicle); on != nil {
			b := on.Body.Box()
			box.Min = geom.Vec3{X: min(box.Min.X, b.Min.X), Y: min(box.Min.Y, b.Min.Y), Z: min(box.Min.Z, b.Min.Z)}
			box.Max = geom.Vec3{X: max(box.Max.X, b.Max.X), Y: max(box.Max.Y, b.Max.Y), Z: max(box.Max.Z, b.Max.Z)}
			return entity.Grow(box, gatherSide, 0, gatherSide)
		}
	}
	return entity.Grow(box, gatherSide, gatherUp, gatherSide)
}

func gathers(e *entity.Entity) bool {
	switch e.Logic.(type) {
	case *Item, *Orb, *Projectile:
		return true
	}
	return false
}

// gather lets a player take the items and one of the orbs it touches.
func (s *Entities) gather(r *room, p *Player) {
	s.near = s.near[:0]
	r.ents.OthersWithin(r.grasp(p), func(e *entity.Entity) bool {
		if gathers(e) {
			s.near = append(s.near, e)
		}
		return true
	})
	list, orbs := s.near, 0
	s.near = nil
	for _, e := range list {
		if !s.in(r, e) || !s.in(r, p.Entity) {
			continue
		}
		switch x := e.Logic.(type) {
		case *Item:
			s.pick(p, e, x)
		case *Projectile:
			s.collect(p, e, x)
		case *Orb:
			if x.ripe <= s.clock {
				list[orbs] = e
				orbs++
			}
		}
	}
	if orbs > 0 && s.in(r, p.Entity) {
		if e := list[s.rand.IntN(orbs)]; alive(e) {
			s.takeOrb(p, e, e.Logic.(*Orb))
		}
	}
	clear(list)
	s.near = list[:0]
}
