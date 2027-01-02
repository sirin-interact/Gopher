package entities

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Thunder says why lightning strikes, in the words of the plugin API.
type Thunder string

const (
	ByWeather     Thunder = "WEATHER"
	ByTrident     Thunder = "TRIDENT"
	ByTrap        Thunder = "TRAP"
	BoltByCommand Thunder = "COMMAND"
	BoltByPlugin  Thunder = "CUSTOM"
	BoltBySpell   Thunder = "ENCHANTMENT" // of anything but a trident
)

// StruckByLightning is the reason for beings that lightning brings.
const StruckByLightning Reason = "LIGHTNING"

// Bolt is the logic of lightning.
type Bolt struct {
	Life    int32       // ticks of the present flash, below 0 while it is dark
	Flashes int32       // that are still to come
	Effect  bool        // it does nothing but flash
	By      entity.UUID // the player who has called it, zero for nobody

	turned []entity.ID // mooshrooms and copper golems, each of which changes only once
	struck []*entity.Entity
	fires  int32 // that it has lit
	work   func(*tick.Tick)
}

const (
	boltClass = "LightningBolt"

	boltLife     = 2
	mostFlashes  = 3
	longestDark  = 10 // ticks between two flashes
	boltFires    = 4  // around the place, when it is not easy
	boltSide     = 3.0
	boltTall     = 6.0
	boltDamage   = 5
	boltBurns    = 8 * perSecond
	strikesBelow = 1e-6

	lightning     key.Key = "minecraft:lightning_bolt"
	trapOdds              = 0.01 // of a skeleton horse, for each point of difficulty
	savedTrap             = "SkeletonTrap"
	savedTrapTime         = "SkeletonTrapTime"
	usualSkulls   key.Key = "minecraft:charged_creeper/root"
)

func (s *Entities) isBolt(kind registry.ID) bool { return s.Types.Info(kind).Class == boltClass }

func (s *Entities) loadBolt(e *entity.Entity, c *nbt.Compound) {
	x := &Bolt{Life: number(c, "life", boltLife), Flashes: min(number(c, "flashes", 1+s.rand.Int32N(mostFlashes)), 1<<10)}
	x.Effect, _ = c.Bool("visualOnly")
	by, _ := c.Get("cause")
	x.By, _ = entity.ReadUUID(by)
	e.Logic = x
}

func (x *Bolt) save(_ *Entities, _ *entity.Entity, c *nbt.Compound) {
	c.Put("life", x.Life).Put("flashes", x.Flashes).PutBool("visualOnly", x.Effect).Delete("cause")
	if x.By != (entity.UUID{}) {
		c.Put("cause", uuidInts(x.By))
	}
}

// Flash lets lightning strike a place. It returns nil when somebody objects. by may be nil.
func (s *Entities) Flash(l *tick.Level, at geom.Vec3, why Thunder, effect bool, by *entity.Entity) *entity.Entity {
	kind := s.Types.ID(lightning)
	if kind == registry.None {
		return nil
	}
	e := s.Types.New(s.NewID(), s.newUUID(), kind)
	e.Extra = nbt.NewCompound()
	e.Body.Pos = bounded(at)
	e.Next = e.Body
	s.loadBolt(e, e.Extra)
	x := e.Logic.(*Bolt)
	if x.Effect = effect; by != nil {
		x.By = by.UUID
	}
	e.Dim = l.Dim.Key
	if !s.env.Listener.Flashing(e, why) || !alive(e) {
		return nil
	}
	s.enter(e, l)
	return e
}

// Thunder is lightning of a thunderstorm. rod says whether it hits a lightning rod, where no skeleton horse appears.
func (s *Entities) Thunder(l *tick.Level, at geom.BlockPos, rod bool) {
	place, trap := middle(at), false
	if !rod && s.rule(l, "minecraft:spawn_mobs") && s.rand.Float64() < float64(s.adversity(l, at))*s.rooms[l.Index].set.TrapOdds {
		if kind := s.Types.ID("minecraft:skeleton_horse"); kind != registry.None {
			horse := s.newMob(kind, place)
			horse.Extra.PutBool(savedTrap, true)
			s.present(horse, horse.Logic.(*Mob))
			s.appear(horse, l, StruckByLightning)
			trap = true
		}
	}
	why := ByWeather
	if trap {
		why = ByTrap
	}
	s.Flash(l, place, why, trap, nil)
}

// trap is a skeleton horse that waits for a player.
type trap struct {
	level *tick.Level
	horse entity.ID
	seen  int32 // its age when it looked last
}

const (
	trapClass  = "SkeletonHorse"
	trapWaits  = 18000 // ticks
	trapReach  = 10.0
	trapOthers = 3 // riders besides the first
)

// setTrap remembers a horse that just came into a level.
func (s *Entities) setTrap(e *entity.Entity, l *tick.Level) {
	if on, _ := e.Extra.Bool(savedTrap); on && s.Types.Info(e.Type).Class == trapClass {
		s.traps = append(s.traps, trap{l, e.ID, e.Age})
	}
}

// tickTraps lets the horses spring their traps that somebody comes close to.
func (s *Entities) tickTraps(*tick.Tick) {
	if len(s.traps) == 0 {
		return
	}
	list := s.traps
	s.traps = nil
	for _, t := range list {
		r := s.rooms[t.level.Index]
		if r == nil || r.Level != t.level {
			continue
		}
		e := r.ents.ByID(t.horse)
		if on, _ := entityOf(e).Extra.Bool(savedTrap); !alive(e) || !on {
			continue
		}
		if t.seen == e.Age { // the world stands still
			s.traps = append(s.traps, t)
			continue
		}
		waited := number(e.Extra, savedTrapTime, 0)
		if t.seen = e.Age; !e.Logic.(*Mob).Stays || !s.modernMounts(e) {
			if waited >= trapWaits {
				s.exit(e, entity.Discarded)
				continue
			}
			waited++
		}
		var near []*Player
		for _, p := range r.players {
			if p.Mode != Spectator && !p.Dead() && between(p.Body.Pos, e.Body.Pos) <= trapReach*trapReach {
				near = append(near, p)
			}
		}
		if len(near) == 0 || !s.env.Listener.Springing(e, near) {
			e.Extra.Put(savedTrapTime, waited)
			s.traps = append(s.traps, t)
			continue
		}
		if s.in(r, e) {
			s.spring(r, e)
		}
	}
}

func (s *Entities) spring(r *room, e *entity.Entity) {
	e.Extra.Delete(savedTrap)
	e.Extra.Delete(savedTrapTime)
	e.Extra.PutBool("Tame", true)
	e.Logic.(*Mob).Nature.show(s, e)
	s.Flash(r.Level, e.Body.Pos, ByTrap, true, nil)
	if !s.in(r, e) {
		return
	}
	s.saddleUp(r, e)
	for range trapOthers {
		horse := s.newMob(e.Type, e.Body.Pos)
		horse.Extra.PutBool("Tame", true)
		m := horse.Logic.(*Mob)
		m.Stays = true
		s.spare(m, trapSpared)
		s.finish(horse, r.Level, "TRAP")
		if s.appear(horse, r.Level, "TRAP") {
			s.saddleUp(r, horse)
			push := func() float64 { return (s.rand.Float64() - s.rand.Float64()) * trapPush }
			s.SetVelocity(horse, plus(horse.Body.Vel, geom.Vec3{X: push(), Z: push()}))
		}
	}
}

const (
	trapSpared = 60  // ticks in which nobody hurts what comes out of a trap since 26.3
	trapPush   = 1.1 // blocks per tick to each side that part its horses, at most
)

// saddleUp puts a skeleton with a bow and a helmet on a horse.
func (s *Entities) saddleUp(r *room, horse *entity.Entity) {
	kind := s.Types.ID("minecraft:skeleton")
	if kind == registry.None {
		return
	}
	rider := s.newMob(kind, horse.Body.Pos)
	s.finish(rider, r.Level, "JOCKEY")
	m := rider.Logic.(*Mob)
	m.Stays = true
	s.spare(m, trapSpared)
	if m.Gear[Head].Count <= 0 {
		m.Gear[Head] = s.one("minecraft:iron_helmet")
	}
	hard := s.Harshness(r.Level, blockAt(horse.Body.Pos))
	m.Gear[Head], m.Gear[MainHand] = s.imbue(ofMonster, m.Gear[Head], hard), s.imbue(ofMonster, m.Gear[MainHand], hard)
	s.present(rider, m)
	if s.appear(rider, r.Level, "JOCKEY") && s.in(r, horse) {
		s.Seat(rider, horse)
	}
}

func (x *Bolt) bind(s *Entities, l *tick.Level, id entity.ID) {
	x.work = func(*tick.Tick) { s.flash(l, id) }
}

func (x *Bolt) act(_ *worker, e *entity.Entity, dst []tick.Intent) []tick.Intent {
	e.Next = e.Body
	return append(dst, moved(e), tick.Intent{Kind: tick.Custom, Do: x.work})
}

func (*Bolt) settle(*Entities, *entity.Entity) {}

// flash is one tick of lightning.
func (s *Entities) flash(l *tick.Level, id entity.ID) {
	e := l.Ents.ByID(id)
	if !alive(e) {
		return
	}
	x := e.Logic.(*Bolt)
	if x.Life == boltLife {
		if d := s.env.Rules.Difficulty(l); d >= normal {
			s.kindle(e, x, boltFires)
		}
		if s.feeling != nil {
			below := e.Body.Pos
			below.Y -= strikesBelow
			s.feeling.Discharge(l, blockAt(below), e)
		}
	}
	if x.Life--; x.Life < 0 {
		if x.Flashes == 0 {
			s.tellBolt(l, e, x)
			s.exit(e, entity.Discarded)
			return
		}
		if x.Life < -s.rand.Int32N(longestDark) {
			x.Flashes--
			x.Life = 1
			s.kindle(e, x, 0)
		}
	}
	if x.Life < 0 || x.Effect || !alive(e) {
		return
	}
	at := e.Body.Pos
	box := geom.AABB{Min: geom.Vec3{X: at.X - boltSide, Y: at.Y - boltSide, Z: at.Z - boltSide}, Max: geom.Vec3{X: at.X + boltSide, Y: at.Y + boltTall + boltSide, Z: at.Z + boltSide}}
	var near []*entity.Entity
	l.Ents.InBox(box, func(o *entity.Entity) bool {
		near = append(near, o)
		return true
	})
	r := s.rooms[l.Index]
	for _, o := range near {
		if s.in(r, o) && s.in(r, e) {
			if len(x.struck) < mostStruck && !slices.Contains(x.struck, o) {
				x.struck = append(x.struck, o)
			}
			s.zap(l, o, e, x)
		}
	}
}

const (
	mostStruck  = 256
	boltAura    = 15          // blocks in which somebody stands by
	boltWitness = 256.0 * 256 // squared blocks
)

// tellBolt tells whoever made the lightning whom it has struck, and those who saw it who stood by.
func (s *Entities) tellBolt(l *tick.Level, e *entity.Entity, x *Bolt) {
	if by := l.Ents.ByUUID(x.By); by != nil {
		s.env.Feats.Tell(by, feat.Feat{Kind: "minecraft:channeled_lightning", Victims: x.struck})
	}
	var stoodBy []*entity.Entity
	at := e.Body.Pos
	l.Ents.InBox(geom.AABB{Min: geom.Vec3{X: at.X - boltAura, Y: at.Y - boltAura, Z: at.Z - boltAura}, Max: geom.Vec3{X: at.X + boltAura, Y: at.Y + boltTall + boltAura, Z: at.Z + boltAura}}, func(o *entity.Entity) bool {
		if l := LivingOf(o); o != e && alive(o) && (l == nil || !l.Dead()) && !slices.Contains(x.struck, o) {
			stoodBy = append(stoodBy, o)
		}
		return len(stoodBy) < mostStruck
	})
	for _, p := range s.players {
		if s.roomOf(p.Entity) != s.rooms[l.Index] || between(p.Body.Pos, at) >= boltWitness {
			continue
		}
		s.env.Feats.Tell(p.Entity, feat.Feat{Kind: "minecraft:lightning_strike", Entity: e, Victims: stoodBy})
	}
}

func (s *Entities) kindle(e *entity.Entity, x *Bolt, more int) {
	if !x.Effect && s.feeling != nil {
		x.fires += int32(s.feeling.Scorch(s.Level(e), blockAt(e.Body.Pos), more, e))
	}
}

// zap is what lightning does to somebody near.
func (s *Entities) zap(l *tick.Level, e, bolt *entity.Entity, x *Bolt) {
	switch e.Logic.(type) {
	case *Hanging, *Knot, *Bolt:
		return
	}
	peace := s.env.Rules.Difficulty(l) == peaceful
	switch s.Types.Info(e.Type).Class {
	case "Pig":
		if !peace && s.turnsInto(l, e, bolt, "minecraft:zombified_piglin") {
			return
		}
	case "Villager":
		if !peace && s.turnsInto(l, e, bolt, "minecraft:witch") {
			return
		}
	case "MushroomCow":
		if !slices.Contains(x.turned, e.ID) {
			x.turned = append(x.turned, e.ID)
			kind, _ := e.Extra.String("Type")
			if kind == "brown" {
				kind = "red"
			} else {
				kind = "brown"
			}
			e.Extra.Put("Type", kind)
			s.dressUp(e)
			s.play(e, "minecraft:entity.mooshroom.convert", 2, 1, true)
		}
		return
	case "Turtle":
		s.Hurt(e, Source{Type: s.Damage(lightning).Type, Direct: bolt}, 1<<20)
		return
	}
	s.singed(e)
	s.Hurt(e, Source{Type: s.Damage(lightning).Type, Direct: bolt}, boltDamage)
	if m, ok := e.Logic.(*Mob); ok && alive(e) && !m.Dead() {
		if c, ok := m.Nature.(*Creeper); ok && !c.Charge && s.env.Listener.Charging(e, bolt) && alive(e) {
			c.Charge = true
			c.show(s, e)
		}
		if g, ok := m.Nature.(*CopperGolem); ok && !slices.Contains(x.turned, e.ID) {
			x.turned = append(x.turned, e.ID)
			g.brightens(s, e)
		}
	}
}

// singed sets somebody on fire. Players catch it only after a while.
func (s *Entities) singed(e *entity.Entity) {
	if l := LivingOf(e); l != nil {
		if _, ok := e.Logic.(*Player); ok && l.Fire < 0 {
			if l.Fire++; l.Fire < 0 {
				return
			}
		}
		if l.Fire <= 0 && !s.Types.Info(e.Type).FireImmune {
			l.Fire = s.burnsFor(l, boltBurns) // plugins hear only of the harm, as on Paper
		}
		return
	}
	if Fire(e) <= 0 {
		SetFire(e, boltBurns)
	}
}

// turnsInto lets a being become another one. It returns false when the version has none of these.
func (s *Entities) turnsInto(l *tick.Level, e, bolt *entity.Entity, name key.Key) bool {
	kind := s.Types.ID(name)
	was, ok := e.Logic.(*Mob)
	if kind == registry.None || !ok || was.Dead() {
		return false
	}
	o := s.newMob(kind, e.Body.Pos)
	m := o.Logic.(*Mob)
	s.finish(o, l, StruckByLightning)
	if was.Baby() && s.babies[kind] != entity.NoSlot {
		s.SetGrowth(o, forever)
	}
	m.Stays, m.Still, o.Tags = true, was.Still, slices.Clone(e.Tags)
	if name, _ := e.Meta[s.known.customName].(*text.Text); name != nil {
		o.Set(s.known.customName, name)
		shown, _ := e.Meta[s.known.nameShown].(bool)
		o.Set(s.known.nameShown, shown)
	}
	edit(o, func(b *entity.Body) { b.Rot, b.HeadYaw, b.Vel = e.Body.Rot, e.Body.HeadYaw, e.Body.Vel })
	s.present(o, m)
	o.Dim = l.Dim.Key
	r := s.rooms[l.Index]
	if !s.env.Listener.Zapping(e, bolt, o) || !s.still(r, e, was) || !alive(o) {
		return true
	}
	if x := villagerIn(e); x != nil && x.slumber.asleep {
		leavesBed(s, e, was, nil)
		edit(o, func(b *entity.Body) { b.Pos, b.Rot, b.HeadYaw = e.Body.Pos, e.Body.Rot, e.Body.HeadYaw })
	}
	riders, vehicle := e.Riders, r.ents.ByID(e.Vehicle)
	tied := r.takeLead(e)
	s.exitAs(e, entity.Discarded, Transformed)
	appears := s.appear(o, l, StruckByLightning)
	s.giveLead(r, tied, o)
	if appears {
		s.seatsAgain(r, o, vehicle, riders)
	}
	return true
}

// skulls is what a charged creeper makes one of its victims leave besides.
func (s *Entities) skulls(e *entity.Entity, src Source, d *Death) {
	by, ok := entityLogic[*Mob](src.By)
	if !ok {
		return
	}
	if x, ok := by.Nature.(*Creeper); ok && x.Charge && !x.skulled {
		if heads := s.roll(e, usualSkulls, Occasion{Source: src, Damage: true}); len(heads) > 0 {
			d.Drops, x.skulled = append(d.Drops, heads...), true
		}
	}
}

// conjure carries out what an enchantment of an item lets appear or sound at a place, where it works on something.
func (s *Entities) conjure(l *tick.Level, at geom.Vec3, d *loot.Deed, of item.Stack, on, by *entity.Entity) {
	switch d.Kind {
	case loot.Summons:
		if s.isBolt(d.Entity) {
			if _, ok := s.playerOf(by); !ok {
				by = nil
			}
			why := BoltBySpell
			if s.isItem(of, trident) {
				why = ByTrident
			}
			s.Flash(l, at, why, false, by)
			return
		}
		e, err := s.Load(nbt.NewCompound().Put("id", string(s.Types.Info(d.Entity).Key)).Put("Pos", doubles(at)))
		if err != nil {
			return
		}
		s.Vary(e, l, ByEnchantment)
		if came, err := s.Introduce(e, l, ByEnchantment); !came || err != nil {
			return
		}
		if d.Joins && s.env.Join != nil {
			s.env.Join(e, on)
		}
		s.greets(e)
	case loot.Sounds:
		if !s.isSilent(on) {
			s.tone(l, at, d.Sound, s.sourceOf(on), d.Amount, d.Pitch, nil)
		}
	}
}
