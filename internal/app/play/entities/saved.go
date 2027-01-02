package entities

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// ErrDuplicate is returned for an entity whose UUID is in the level already.
var ErrDuplicate = errors.New("an entity with this UUID exists")

func doubles(v geom.Vec3) *nbt.List { return nbt.NewList(nbt.Double, v.X, v.Y, v.Z) }

func vector(c *nbt.Compound, name string) (v geom.Vec3, ok bool) {
	l, _ := c.List(name)
	if l.Len() != 3 {
		return v, false
	}
	for i, to := range [...]*float64{&v.X, &v.Y, &v.Z} {
		if *to, ok = nbt.AsFloat64(nbt.Unwrap(l.Items[i])); !ok || math.IsNaN(*to) || math.IsInf(*to, 0) {
			return geom.Vec3{}, false
		}
	}
	return v, true
}

// brief reads a number whose field has 16 bits.
func brief(c *nbt.Compound, name string, fallback int32) int32 {
	if v, ok := c.Int32(name); ok {
		return int32(int16(v))
	}
	return fallback
}

func short(v int32) int16 { return int16(min(max(v, math.MinInt16), math.MaxInt16)) }

// Save returns the entity in the form of the region files, with everything it was read with that nobody here models.
func (s *Entities) Save(e *entity.Entity) *nbt.Compound {
	c := e.Extra.Clone()
	if c == nil {
		c = nbt.NewCompound()
	}
	c.Put("id", string(s.Types.Info(e.Type).Key))
	s.saveBody(e, c)
	switch l := e.Logic.(type) {
	case *Item:
		l.save(s, c)
	case *Orb:
		l.save(c)
	case saver:
		l.save(s, e, c)
	case interface{ Save(into *nbt.Compound) }: // falling blocks and lit TNT belong to the blocks
		l.Save(c)
	case nil:
		if s.shows(e.Type) {
			s.saveDisplay(e, c)
		}
	}
	s.savePassengers(e, c)
	if at, ok := OriginOf(e); ok && !c.Has(savedOrigin) {
		c.Put(savedOrigin, doubles(at))
	}
	return c
}

// OriginOf returns where something that is no being came into the world. It is false for players, whom that is not asked of, and for what comes from a file, where it may stand.
func OriginOf(e *entity.Entity) (geom.Vec3, bool) {
	return e.Origin, !e.Stored && !isPlayer(e)
}

// saver is logic that has a saved form.
type saver interface {
	save(s *Entities, e *entity.Entity, c *nbt.Compound)
}

func (s *Entities) saveBody(e *entity.Entity, c *nbt.Compound) {
	b := &e.Body
	c.Put("Pos", doubles(b.Pos)).Put("Motion", doubles(b.Vel)).Put("Rotation", nbt.NewList(nbt.Float, b.Rot.Yaw, b.Rot.Pitch))
	c.Put("UUID", uuidInts(e.UUID)).PutBool("OnGround", b.OnGround).Put(savedAge, e.Age)
	if len(e.Tags) > 0 {
		tags := nbt.NewList(nbt.String)
		for _, t := range e.Tags {
			tags.Append(t)
		}
		c.Put("Tags", tags)
	} else {
		c.Delete("Tags")
	}
	put := func(name string, on bool) {
		if on {
			c.PutBool(name, on)
		} else {
			c.Delete(name)
		}
	}
	for _, x := range s.switches() {
		on, _ := e.Meta[x.slot].(bool)
		put(x.name, on)
	}
	if ticks, _ := e.Meta[s.known.frozen].(int32); ticks > 0 {
		c.Put("TicksFrozen", ticks)
	} else {
		c.Delete("TicksFrozen")
	}
	if burns, _ := c.Bool("HasVisualFire"); !burns {
		c.Delete("HasVisualFire")
	}
	put("Glowing", e.Flag(s.known.flags, flagGlowing))
	if name, _ := e.Meta[s.known.customName].(*text.Text); name != nil {
		c.Put("CustomName", name.Value)
	} else {
		c.Delete("CustomName")
	}
}

// Load creates the entity that c describes, for Enter. What cannot be loaded the caller has to save again as it is.
func (s *Entities) Load(c *nbt.Compound) (*entity.Entity, error) {
	e, err := s.revive(c)
	if err != nil {
		return nil, err
	}
	if m, ok := e.Logic.(*Mob); ok {
		if x, ok := m.Nature.(*Wolf); ok && !x.owned() { // whatever its data say
			m.Register(s.known.maxHealth)
			m.SetBase(s.known.maxHealth, wildWolfHealth)
			s.SetHealth(e, m.Health)
		}
	}
	return e, nil
}

// revive is Load for what may be in the world already.
func (s *Entities) revive(c *nbt.Compound) (*entity.Entity, error) {
	name, _ := c.String("id")
	kind := s.Types.ID(key.Full(name))
	if kind == registry.None || kind == s.known.player {
		return nil, fmt.Errorf("no entity of type %q can be loaded", name)
	}
	pos, ok := vector(c, "Pos")
	if !ok {
		return nil, fmt.Errorf("%s without a valid position", name)
	}
	id, ok := loadUUID(c)
	if !ok {
		id = s.newUUID()
	}
	e := s.Types.New(s.NewID(), id, kind)
	e.Extra, e.Stored = c, true
	e.Body.Pos = bounded(pos)
	s.loadBody(e, c)
	var err error
	switch kind {
	case s.known.item:
		err = s.loadItem(e, c)
	case s.known.orb:
		s.loadOrb(e, c)
	default:
		switch {
		case s.isMob(kind):
			s.loadMob(e, c)
		case s.flights[kind] != nil:
			s.loadProjectile(e, c)
		case s.Types.Info(kind).Is("VehicleEntity"):
			s.loadVessel(e, c)
		case s.Types.Info(kind).Class == "AreaEffectCloud":
			s.loadCloud(e, c)
		case s.Types.Info(kind).Is("HangingEntity"):
			s.loadHanging(e, c)
		case s.isBolt(kind):
			s.loadBolt(e, c)
		case s.isStand(kind):
			s.loadStand(e, c)
		case s.isMannequin(kind):
			s.loadMannequin(e, c)
		case s.Types.Info(kind).Class == crystalClass:
			s.loadCrystal(e)
		case s.Types.Info(kind).Class == cushionClass:
			s.loadCushion(e, c)
		case s.Types.Info(kind).Class == eyeClass:
			s.loadEye(e, c)
		case s.Types.Info(kind).Class == "EvokerFangs":
			s.loadFangs(e, c)
		case s.Types.Info(kind).Class == "LeashFenceKnotEntity":
			s.fasten(e, blockAt(e.Body.Pos))
		case s.shows(kind):
			s.loadDisplay(e, c)
		default:
			s.dressUp(e)
		}
	}
	if err != nil {
		return nil, fmt.Errorf("%s at %.0f %.0f %.0f: %w", name, pos.X, pos.Y, pos.Z, err)
	}
	return e, nil
}

func loadUUID(c *nbt.Compound) (entity.UUID, bool) {
	v, _ := c.Get("UUID")
	return entity.ReadUUID(v)
}

// Enter puts a loaded entity into a level.
func (s *Entities) Enter(e *entity.Entity, l *tick.Level) error {
	if l.Ents.ByUUID(e.UUID) != nil {
		return ErrDuplicate
	}
	s.admit(e, l)
	s.seat(e, 0)
	s.landed(e)
	return nil
}

// admit is enter for what was loaded. An item without anything in it stays outside, and only the command that has summoned it goes on with it.
func (s *Entities) admit(e *entity.Entity, l *tick.Level) {
	if it, ok := e.Logic.(*Item); ok && it.Stack.Count <= 0 {
		e.Dim, e.Removed = l.Dim.Key, entity.Discarded
		return
	}
	s.enter(e, l)
}

type savedSwitch struct {
	slot entity.Slot
	name string
}

// switches are the metadata fields that are saved as they are.
func (s *Entities) switches() [3]savedSwitch {
	return [...]savedSwitch{{s.known.silent, "Silent"}, {s.known.noGravity, "NoGravity"}, {s.known.nameShown, "CustomNameVisible"}}
}

const (
	savedAge    = "Spigot.ticksLived"
	savedUnseen = "Bukkit.invisible" // of those that no potion hides
)

const fastest = 10 // blocks per tick, a saved entity that is faster stands still

func savedTurn(c *nbt.Compound) (geom.Rot, bool) {
	l, _ := c.List("Rotation")
	if l.Len() != 2 {
		return geom.Rot{}, false
	}
	yaw, _ := nbt.AsFloat64(nbt.Unwrap(l.Items[0]))
	pitch, _ := nbt.AsFloat64(nbt.Unwrap(l.Items[1]))
	return turned(geom.Rot{Yaw: float32(yaw), Pitch: float32(pitch)}), true
}

// readText returns a text in the short form that files have, or nil for what is none.
func readText(v any) *text.Text {
	if saved, ok := item.Tidied(v); ok {
		return &text.Text{Value: saved}
	}
	return nil
}

func readWords(_ *Entities, v any) any {
	if t := readText(v); t != nil {
		return *t
	}
	return nil
}

func (s *Entities) loadBody(e *entity.Entity, c *nbt.Compound) {
	b := &e.Body
	if v, ok := vector(c, "Motion"); ok && max(math.Abs(v.X), math.Abs(v.Y), math.Abs(v.Z)) <= fastest {
		b.Vel = v
	}
	if r, ok := savedTurn(c); ok {
		b.Rot, b.HeadYaw = r, r.Yaw
	}
	b.OnGround, _ = c.Bool("OnGround")
	e.Next, e.Age, e.Friction = *b, max(number(c, savedAge, 0), 0), verdictIn(c, savedFriction)
	tags, _ := c.List("Tags")
	if tags != nil {
		for _, t := range tags.Items {
			if name, ok := nbt.Unwrap(t).(string); ok && !slices.Contains(e.Tags, name) {
				e.Tags = append(e.Tags, name)
			}
		}
	}
	for _, x := range s.switches() {
		if on, _ := c.Bool(x.name); on {
			e.Set(x.slot, true)
		}
	}
	if v, ok := c.Get("CustomName"); ok {
		if name := readText(v); name != nil {
			e.Set(s.known.customName, name)
		}
	}
	if ticks := number(c, "TicksFrozen", 0); ticks > 0 {
		e.SetInt(s.known.frozen, ticks)
	}
	if burns, _ := c.Bool("HasVisualFire"); burns {
		s.SetAlight(e, true)
	}
	if glows, _ := c.Bool("Glowing"); glows {
		e.SetFlag(s.known.flags, flagGlowing, true)
	}
	if hidden, _ := c.Bool(savedUnseen); hidden {
		e.SetFlag(s.known.flags, flagInvisible, true)
	}
}

func (it *Item) save(s *Entities, c *nbt.Compound) {
	if c.Delete("Item"); !it.Stack.Empty() { // it can be empty until its next tick
		c.Put("Item", s.env.Items.Encode(it.Stack))
	}
	c.Put("Age", short(it.age)).Put("PickupDelay", short(it.Delay)).Put("Health", short(it.Health)).Put("Fire", short(it.fire))
	for name, id := range map[string]entity.UUID{"Owner": it.Owner, "Thrower": it.Thrower} {
		if id != (entity.UUID{}) {
			c.Put(name, uuidInts(id))
		} else {
			c.Delete(name)
		}
	}
}

func number(c *nbt.Compound, name string, fallback int32) int32 {
	if v, ok := c.Int32(name); ok {
		return v
	}
	return fallback
}

// decimal reads a number. What is none counts as missing.
func decimal(c *nbt.Compound, name string, fallback float64) float64 {
	if v, ok := c.Float64(name); ok && drawable(v) {
		return v
	}
	return fallback
}

// drawable reports whether clients can work with a number.
func drawable(v float64) bool { return math.Abs(v) <= math.MaxFloat32 }

var errNoItem = errors.New("no item in it")

func (s *Entities) loadItem(e *entity.Entity, c *nbt.Compound) error {
	var st item.Stack // without an item it is air
	if c.Has("Item") {
		saved, _ := c.Compound("Item")
		var err error
		if st, err = s.env.Items.Decode(saved); err != nil {
			return err
		}
		if st.Count <= 0 {
			return errNoItem
		}
	}
	it := &Item{Health: brief(c, "Health", itemHealth), Delay: brief(c, "PickupDelay", 0)}
	it.age, it.fire = brief(c, "Age", 0), brief(c, "Fire", 0)
	owner, _ := c.Get("Owner")
	it.Owner, _ = entity.ReadUUID(owner)
	thrower, _ := c.Get("Thrower")
	it.Thrower, _ = entity.ReadUUID(thrower)
	e.Logic = it
	s.setStack(e, it, st)
	return nil
}

func (o *Orb) save(c *nbt.Compound) {
	c.Put("Age", short(o.age)).Put("Health", short(o.Health)).Put("Value", o.Value).Put("Count", o.Count).Put("Fire", short(o.fire))
}

func (s *Entities) loadOrb(e *entity.Entity, c *nbt.Compound) {
	o := &Orb{Value: number(c, "Value", 0), Count: max(number(c, "Count", 1), 1), Health: number(c, "Health", orbHealth)}
	o.age, o.fire = brief(c, "Age", 0), brief(c, "Fire", 0)
	e.Logic = o
	e.SetInt(s.known.value, o.Value)
}

// SavePlayer returns a player in the form of the player files.
func (s *Entities) SavePlayer(p *Player) *nbt.Compound {
	c := p.data.Clone()
	if c == nil {
		c = nbt.NewCompound()
	}
	s.saveBody(p.Entity, c)
	c.Put("Motion", doubles(s.paceOf(p.Entity)))
	c.Put("DataVersion", s.data.Version.Data).Put("Dimension", string(p.Dim))
	c.Put("Health", p.Health).Put("AbsorptionAmount", p.Absorption).Put("DeathTime", short(p.DeadFor)).Put("HurtTime", p.hurtTime())
	c.Put("Air", short(p.Air)).Put("Fire", short(p.Fire)).Put("fall_distance", p.Fallen).PutBool("Invulnerable", p.Invulnerable)
	c.PutBool("FallFlying", p.Flag(s.known.flags, flagGliding)).Put("SleepTimer", short(p.sleepTimer()))
	s.saveWronged(p.Entity, &p.Living, c)
	s.saveEffects(&p.Living, c)
	c.Put("attributes", p.Attributes.save()).Put("Score", p.Score).Put("SelectedItemSlot", int32(p.Held))
	p.Food.save(c)
	p.XP.save(c)
	c.Put("playerGameType", int32(p.Mode)).Delete("previousPlayerGameType")
	if p.Previous.Valid() {
		c.Put("previousPlayerGameType", int32(p.Previous))
	}
	c.Put("abilities", p.Abilities.save())
	p.saveInventory(c)
	if p.Ender != nil {
		c.Put("EnderItems", p.Ender.Write())
	}
	if c.Delete(savedKeepsLevels); p.keepsLevels && p.Dead() {
		c.PutBool(savedKeepsLevels, true)
	}
	if c.Delete(savedLegacy); p.legacy != (Legacy{}) && p.Dead() {
		c.Put(savedLegacy, []int32{p.legacy.Level, p.legacy.Total, p.legacy.Points})
	}
	c.Delete("LastDeathLocation")
	if d := p.LastDeath; d != nil {
		c.Put("LastDeathLocation", d.save())
	}
	c.Put(savedDread, p.dread.save())
	c.Delete("respawn")
	if h := p.Home; h != nil {
		c.Put("respawn", h.save().Put("yaw", h.Rot.Yaw).Put("pitch", h.Rot.Pitch).PutBool("forced", h.Forced))
	}
	s.addUsual(p.Entity, c)
	return c
}

// LoadPlayer fills a new player with what its file says, and returns where it was. at.Level is nil when the file does
// not name a level that exists.
func (s *Entities) LoadPlayer(p *Player, c *nbt.Compound) (at Place) {
	p.data = c
	s.loadBody(p.Entity, c)
	p.Attributes.load(first(c.List("attributes")))
	s.loadEffects(p.Entity, &p.Living, c)
	p.Invulnerable, _ = c.Bool("Invulnerable")
	gliding, _ := c.Bool("FallFlying")
	p.SetFlag(s.known.flags, flagGliding, gliding)
	p.Air, p.Fire, p.DeadFor = brief(c, "Air", fullAir), brief(c, "Fire", -playerFirePause), brief(c, "DeathTime", 0)
	p.Fallen = decimal(c, "fall_distance", 0)
	loadWronged(p.Entity, &p.Living, c)
	p.Score, p.Held = number(c, "Score", 0), min(max(int(number(c, "SelectedItemSlot", 0)), 0), hotbarSlots-1)
	p.SetInt(s.known.score, p.Score)
	p.Food.load(c)
	if p.XP.load(c); p.XP.Seed == 0 {
		p.XP.Seed = s.rand.Int32()
	}
	if m := Mode(number(c, "playerGameType", int32(p.Mode))); m.Valid() {
		p.Mode = m
	}
	if m := Mode(number(c, "previousPlayerGameType", int32(NoMode))); m.Valid() {
		p.Previous = m
	}
	p.Abilities.load(first(c.Compound("abilities")))
	p.Abilities.follow(p.Mode)
	p.reach(s)
	p.SetFlag(s.known.flags, flagInvisible, p.Mode == Spectator)
	p.loadInventory(c)
	if p.Ender != nil {
		p.Ender.Read(first(c.List("EnderItems")))
	}
	if health, ok := c.Float64("Health"); ok {
		s.SetHealth(p.Entity, float32(health))
	}
	absorption, _ := c.Float64("AbsorptionAmount")
	s.SetAbsorption(p.Entity, float32(absorption))
	p.keepsLevels, _ = c.Bool(savedKeepsLevels)
	if v, _ := c.Get(savedLegacy); v != nil {
		if n, _ := v.([]int32); len(n) == 3 {
			p.legacy = Legacy{Level: n[0], Total: n[1], Points: n[2]}
		}
	}
	if spot, ok := readSpot(first(c.Compound("LastDeathLocation"))); ok {
		p.LastDeath = &spot
	}
	p.dread.load(first(c.Compound(savedDread)))
	home := first(c.Compound("respawn"))
	if spot, ok := readSpot(home); ok {
		yaw, _ := home.Float64("yaw")
		pitch, _ := home.Float64("pitch")
		forced, _ := home.Bool("forced")
		p.Home = &Home{spot, turned(geom.Rot{Yaw: float32(yaw), Pitch: float32(pitch)}), forced}
	}
	at = s.SavedPlace(c)
	// Somebody who leaves before joining is saved where it was.
	dim, _ := c.String("Dimension")
	p.Dim = key.Full(dim)
	s.setPlace(p.Entity, at.Pos, at.Rot)
	return at
}

// SavedPlace is where a player with this data was. The level is nil when it is not open.
func (s *Entities) SavedPlace(c *nbt.Compound) (at Place) {
	dim, _ := c.String("Dimension")
	pos, ok := vector(c, "Pos")
	if r := s.byName[key.Full(dim)]; r != nil && ok {
		at.Level = r.Level
	}
	at.Pos = bounded(pos)
	at.Rot, _ = savedTurn(c)
	return at
}

func first[T any](v T, _ bool) T { return v }

func readSpot(c *nbt.Compound) (Spot, bool) {
	dim, _ := c.String("dimension")
	v, _ := c.Get("pos")
	pos, _ := v.([]int32)
	if dim == "" || len(pos) != 3 {
		return Spot{}, false
	}
	return Spot{key.Full(dim), geom.BlockPos{X: pos[0], Y: pos[1], Z: pos[2]}}, true
}

func (s Spot) save() *nbt.Compound {
	return nbt.NewCompound().Put("dimension", string(s.Dim)).Put("pos", []int32{s.Pos.X, s.Pos.Y, s.Pos.Z})
}

func (a *Abilities) save() *nbt.Compound {
	return nbt.NewCompound().PutBool("invulnerable", a.Invulnerable).PutBool("flying", a.Flying).PutBool("mayfly", a.MayFly).
		PutBool("instabuild", a.Instabuild).PutBool("mayBuild", a.MayBuild).Put("flySpeed", a.FlySpeed).Put("walkSpeed", a.WalkSpeed)
}

func (a *Abilities) load(c *nbt.Compound) {
	a.Flying, _ = c.Bool("flying")
	a.FlySpeed = float32(decimal(c, "flySpeed", float64(a.FlySpeed)))
	a.WalkSpeed = float32(decimal(c, "walkSpeed", float64(a.WalkSpeed)))
}

// saveInventory writes worn items to a place of their own, as the game does.
func (p *Player) saveInventory(c *nbt.Compound) {
	main, worn := nbt.NewList(nbt.CompoundKind), nbt.NewCompound()
	// Places without a slot stay as they were read.
	before, _ := c.Compound("equipment")
	for place, slot := range inventorySlots {
		if entry, ok := before.Compound(gearNames[place]); ok && slot < 0 {
			worn.Put(gearNames[place], entry)
		}
	}
	for entry := range compounds(p.Inventory.Write()) {
		slot := int(number(entry, "Slot", 0))
		place := slices.Index(inventorySlots[:], slot)
		if place >= 0 {
			// An item that could not be read may have the slot of one that is worn now.
			if _, taken := worn.Get(gearNames[place]); taken {
				place = -1
			}
		}
		if place < 0 {
			main.Append(entry)
			continue
		}
		entry = entry.Clone()
		entry.Delete("Slot")
		worn.Put(gearNames[place], entry)
	}
	c.Put("Inventory", main).Put("equipment", worn)
}

func (p *Player) loadInventory(c *nbt.Compound) {
	all := nbt.NewList(nbt.CompoundKind)
	for entry := range compounds(first(c.List("Inventory"))) {
		all.Append(entry)
	}
	worn, _ := c.Compound("equipment")
	for place, slot := range inventorySlots {
		if entry, ok := worn.Compound(gearNames[place]); ok && slot >= 0 {
			all.Append(entry.Clone().Put("Slot", int8(slot)))
		}
	}
	p.Inventory.Read(all)
}
