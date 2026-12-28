package game

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/plugapi"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	effectRegistry = "minecraft:mob_effect"
	savedEffects   = "active_effects"

	endless      = -1
	mostEffect   = 255
	invisible    = 5 // bits of the flags that all entities share
	glowing      = 6
	magicHealing = entities.Heal("MAGIC_REGEN")
)

// Bits of out.Effect.Flags.
const (
	effectAmbient uint8 = 1 << iota
	effectParticles
	effectIcon
)

// potency is what an effect does to an attribute at its first level. Every further level adds the same again.
type potency struct {
	attribute key.Key
	amount    float64
	op        uint8
}

const (
	plus  uint8 = 0
	times uint8 = 2
)

// effectKind is what an effect does. rhythm is the number of ticks between two times it works at the first level, 0 when it does not work by itself.
type effectKind struct {
	name    key.Key
	changes []potency
	instant bool
	halves  bool // every level doubles how often it works
	rhythm  int32
	work    func(g *Game, e *entity.Entity, l *entities.Living, level int32)
	flag    uint8 // of the entity
}

var effectKinds = map[key.Key]effectKind{
	"speed":          {changes: []potency{{"movement_speed", 0.2, times}}},
	"slowness":       {changes: []potency{{"movement_speed", -0.15, times}}},
	"haste":          {changes: []potency{{"attack_speed", 0.1, times}}},
	"mining_fatigue": {changes: []potency{{"attack_speed", -0.1, times}}},
	"strength":       {changes: []potency{{"attack_damage", 3, plus}}},
	"weakness":       {changes: []potency{{"attack_damage", -4, plus}}},
	"jump_boost":     {changes: []potency{{"safe_fall_distance", 1, plus}}},
	"health_boost":   {changes: []potency{{"max_health", 4, plus}}},
	"absorption":     {changes: []potency{{"max_absorption", 4, plus}}},
	"luck":           {changes: []potency{{"luck", 1, plus}}},
	"unluck":         {changes: []potency{{"luck", -1, plus}}},
	"invisibility":   {flag: invisible},
	"glowing":        {flag: glowing},

	"regeneration": {rhythm: 50, halves: true, work: func(g *Game, e *entity.Entity, _ *entities.Living, _ int32) { g.entities.Heal(e, 1, magicHealing) }},
	"poison": {rhythm: 25, halves: true, work: func(g *Game, e *entity.Entity, l *entities.Living, _ int32) {
		if l.Health > 1 {
			g.entities.Hurt(e, g.entities.Damage("minecraft:magic"), 1)
		}
	}},
	"wither": {rhythm: 40, halves: true, work: func(g *Game, e *entity.Entity, _ *entities.Living, _ int32) {
		g.entities.Hurt(e, g.entities.Damage("minecraft:wither"), 1)
	}},
	"hunger": {rhythm: 1, work: func(_ *Game, e *entity.Entity, _ *entities.Living, level int32) {
		if p, ok := e.Logic.(*entities.Player); ok {
			p.Tire(0.005 * float32(level))
		}
	}},
	"saturation": {instant: true, work: func(g *Game, e *entity.Entity, _ *entities.Living, level int32) {
		if p, ok := e.Logic.(*entities.Player); ok {
			g.entities.Feed(p, level, float32(level)*2)
		}
	}},
	"instant_health": {instant: true, work: func(g *Game, e *entity.Entity, _ *entities.Living, level int32) {
		g.entities.Heal(e, float32(int32(4)<<min(level-1, 24)), magicHealing)
	}},
	"instant_damage": {instant: true, work: func(g *Game, e *entity.Entity, _ *entities.Living, level int32) {
		g.entities.Hurt(e, g.entities.Damage("minecraft:magic"), float32(int32(6)<<min(level-1, 24)))
	}},
}

// effect is one that works at the moment.
type effect struct {
	id    registry.ID
	level int32 // 0 for the first one
	left  int32
	flags uint8
}

// affected is a being with effects, in the order of their numbers.
type affected struct {
	body *entity.Entity
	list []effect
}

// effects keeps what works on whom.
type effects struct {
	*Game
	kinds []effectKind // by registry id
	flags entity.Slot
	by    map[entity.ID]*affected
	turn  []*affected // in the order they were first affected

	resistance, fireproof registry.ID
	haste, fatigue        registry.ID
}

func newEffects(g *Game) *effects {
	f := &effects{Game: g, by: map[entity.ID]*affected{}, flags: g.entities.Types.Slot("Entity", "DATA_SHARED_FLAGS_ID")}
	id := func(name key.Key) registry.ID { return g.data.ID(effectRegistry, key.MC(string(name))) }
	f.resistance, f.fireproof, f.haste, f.fatigue = id("resistance"), id("fire_resistance"), id("haste"), id("mining_fatigue")
	if r := g.data.Reg[effectRegistry]; r != nil {
		f.kinds = make([]effectKind, len(r.Keys))
		for name, kind := range effectKinds {
			if i := id(name); i != registry.None {
				kind.name = name
				f.kinds[i] = kind
			}
		}
	}
	return f
}

func (f *effects) known(id registry.ID) bool { return id >= 0 && int(id) < len(f.kinds) }

func (f *effects) find(e *entity.Entity, id registry.ID) *effect {
	if a := f.by[e.ID]; a != nil {
		if i, ok := slices.BinarySearchFunc(a.list, id, func(x effect, id registry.ID) int { return int(x.id - id) }); ok {
			return &a.list[i]
		}
	}
	return nil
}

// level counts from 1 and is 0 without the effect.
func (f *effects) level(e *entity.Entity, id registry.ID) int32 {
	if x := f.find(e, id); x != nil {
		return x.level + 1
	}
	return 0
}

func (f *effects) add(e *entity.Entity, x effect) bool {
	l := entities.LivingOf(e)
	if l == nil || l.Dead() || e.Removed != entity.Alive || !f.known(x.id) || x.left == 0 || x.left < endless {
		return false
	}
	x.level = min(max(x.level, 0), mostEffect)
	kind := &f.kinds[x.id]
	if kind.instant {
		kind.work(f.Game, e, l, x.level+1)
		return true
	}
	now := f.find(e, x.id)
	if now != nil && !stronger(x, *now) {
		return false
	}
	if now == nil {
		a := f.by[e.ID]
		if a == nil {
			a = &affected{body: e}
			f.by[e.ID], f.turn = a, append(f.turn, a)
		}
		i, _ := slices.BinarySearchFunc(a.list, x.id, func(x effect, id registry.ID) int { return int(x.id - id) })
		a.list = slices.Insert(a.list, i, x)
	} else {
		*now = x
	}
	if f.apply(e, l, x); kind.name == "absorption" {
		f.entities.SetAbsorption(e, max(l.Absorption, 4*float32(x.level+1)))
	}
	f.tell(e, x)
	return true
}

// stronger tells whether an effect takes the place of the same one that works already.
func stronger(x, now effect) bool {
	longer := x.left == endless && now.left != endless || now.left != endless && x.left > now.left
	return x.level > now.level || x.level == now.level && (longer || x.flags != now.flags)
}

func (f *effects) modifier(kind *effectKind) key.Key { return key.MC("effect." + string(kind.name)) }

func (f *effects) apply(e *entity.Entity, l *entities.Living, x effect) {
	kind := &f.kinds[x.id]
	for _, c := range kind.changes {
		if id := f.data.ID("minecraft:attribute", key.MC(string(c.attribute))); id != registry.None {
			l.Modify(id, out.Modifier{Key: f.modifier(kind), Amount: c.amount * float64(x.level+1), Op: c.op}, true)
		}
	}
	if kind.flag != 0 {
		e.SetFlag(f.flags, 1<<kind.flag, true)
	}
}

func (f *effects) undo(e *entity.Entity, x effect) {
	l, kind := entities.LivingOf(e), &f.kinds[x.id]
	for _, c := range kind.changes {
		if id := f.data.ID("minecraft:attribute", key.MC(string(c.attribute))); id != registry.None {
			l.Unmodify(id, f.modifier(kind))
		}
	}
	if p, ok := e.Logic.(*entities.Player); kind.flag != 0 && !(ok && kind.flag == invisible && p.Mode == entities.Spectator) {
		e.SetFlag(f.flags, 1<<kind.flag, false)
	}
	switch kind.name {
	case "absorption":
		f.entities.SetAbsorption(e, 0)
	case "health_boost":
		f.entities.SetHealth(e, l.Health) // not more than is left of the maximum
	}
	if p := f.personOf(e); p != nil {
		p.Send(&out.RemoveEffect{ID: int32(e.ID), Effect: x.id})
	}
}

func message(e *entity.Entity, x effect) *out.Effect {
	return &out.Effect{ID: int32(e.ID), Effect: x.id, Amplifier: x.level, Duration: x.left, Flags: x.flags}
}

// messages are what a client needs that has forgotten everything.
func (f *effects) messages(e *entity.Entity, dst []out.Message) []out.Message {
	if a := f.by[e.ID]; a != nil {
		for _, x := range a.list {
			dst = append(dst, message(e, x))
		}
	}
	return dst
}

// tell shows an effect to the player who has it.
func (f *effects) tell(e *entity.Entity, x effect) {
	if p := f.personOf(e); p != nil {
		p.Send(message(e, x))
	}
}

func (f *effects) remove(e *entity.Entity, id registry.ID) bool {
	x := f.find(e, id)
	if x == nil {
		return false
	}
	was, a := *x, f.by[e.ID]
	a.list = slices.DeleteFunc(a.list, func(x effect) bool { return x.id == id })
	f.undo(e, was)
	return true
}

func (f *effects) clear(e *entity.Entity) bool {
	a := f.by[e.ID]
	if a == nil || len(a.list) == 0 {
		return false
	}
	list := a.list
	a.list = nil
	for _, x := range list {
		f.undo(e, x)
	}
	return true
}

// Run lets effects work and end. Plugins may hear of it and give effects to others meanwhile.
func (f *effects) Run(*tick.Tick) {
	for i := 0; i < len(f.turn); i++ {
		a := f.turn[i]
		if a.body.Removed != entity.Alive && f.personOf(a.body) == nil || len(a.list) == 0 {
			delete(f.by, a.body.ID)
			f.turn[i] = nil
			continue
		}
		if l := entities.LivingOf(a.body); !l.Dead() {
			f.work(a, l)
		}
	}
	f.turn = slices.DeleteFunc(f.turn, func(a *affected) bool { return a == nil })
}

func (*effects) Name() string { return "status effects" }

func (f *effects) work(a *affected, l *entities.Living) {
	for i := 0; i < len(a.list); i++ {
		x := &a.list[i]
		if x.left > 0 {
			x.left--
		}
		kind, count := &f.kinds[x.id], x.left
		if count == endless {
			count = a.body.Age
		}
		if x.left == 0 {
			f.remove(a.body, x.id)
			i--
			continue
		}
		if kind.rhythm > 0 && kind.work != nil {
			every := kind.rhythm
			if kind.halves {
				every = max(kind.rhythm>>min(x.level, 31), 1)
			}
			if count%every == 0 {
				if kind.work(f.Game, a.body, l, x.level+1); l.Dead() || i >= len(a.list) {
					return
				}
			}
		}
	}
}

// save writes the effects into the saved form of a being.
func (f *effects) save(e *entity.Entity, c *nbt.Compound) {
	c.Delete(savedEffects)
	a := f.by[e.ID]
	if a == nil || len(a.list) == 0 {
		return
	}
	list := nbt.NewList(nbt.CompoundKind)
	for _, x := range a.list {
		list.Append(nbt.NewCompound().Put("id", string(f.data.Reg[effectRegistry].Key(x.id))).Put("amplifier", int8(x.level)).Put("duration", x.left).
			PutBool("ambient", x.flags&effectAmbient != 0).PutBool("show_particles", x.flags&effectParticles != 0).PutBool("show_icon", x.flags&effectIcon != 0))
	}
	c.Put(savedEffects, list)
}

// load also reads the health again, which effects may have raised above what is usual.
func (f *effects) load(e *entity.Entity, c *nbt.Compound) {
	list, ok := c.List(savedEffects)
	if !ok || entities.LivingOf(e) == nil {
		return
	}
	defer func() {
		if health, ok := c.Float64("Health"); ok {
			f.entities.SetHealth(e, float32(health))
		}
		absorption, _ := c.Float64("AbsorptionAmount")
		f.entities.SetAbsorption(e, float32(absorption))
	}()
	for i := range list.Len() {
		saved, ok := list.Items[i].(*nbt.Compound)
		if !ok {
			continue
		}
		name, _ := saved.String("id")
		level, _ := saved.Int32("amplifier")
		left, _ := saved.Int32("duration")
		x := effect{id: f.data.ID(effectRegistry, key.Key(name)), level: level & mostEffect, left: left}
		for flag, field := range map[uint8]string{effectAmbient: "ambient", effectParticles: "show_particles", effectIcon: "show_icon"} {
			if on, known := saved.Bool(field); on || !known && flag != effectAmbient {
				x.flags |= flag
			}
		}
		if f.known(x.id) && !f.kinds[x.id].instant {
			f.add(e, x)
		}
	}
}

// Add, Remove and All are what plugins do with effects.
func (f *effects) Add(e *entity.Entity, x plugapi.Effect) bool {
	return f.add(e, effect{x.Type, x.Amplifier, x.Ticks, x.Flags})
}

func (f *effects) Remove(e *entity.Entity, id registry.ID) { f.remove(e, id) }

func (f *effects) All(e *entity.Entity) []plugapi.Effect {
	a := f.by[e.ID]
	if a == nil {
		return nil
	}
	list := make([]plugapi.Effect, len(a.list))
	for i, x := range a.list {
		list[i] = plugapi.Effect{Type: x.id, Ticks: x.left, Amplifier: x.level, Flags: x.flags}
	}
	return list
}

// vitals is what commands do to the condition of beings.
type vitals struct{ *Game }

func (v vitals) Kill(e *entity.Entity) { v.entities.Kill(e) }

func (v vitals) AddEffect(e *entity.Entity, x cmds.Effect) bool {
	flags := effectIcon
	if x.Particles {
		flags |= effectParticles
	}
	return v.effects.add(e, effect{x.ID, int32(x.Amplifier), x.Ticks, flags})
}

func (v vitals) RemoveEffect(e *entity.Entity, id registry.ID) bool { return v.effects.remove(e, id) }
func (v vitals) ClearEffects(e *entity.Entity) bool                 { return v.effects.clear(e) }

func (v vitals) Instant(id registry.ID) bool {
	return v.effects.known(id) && v.effects.kinds[id].instant
}

// shield lets effects protect beings, after the plugins have had their say about the damage.
type shield struct {
	entities.Listener
	game *Game
}

const resisted = 0.2 // share of the damage for every level

func (s shield) Hurting(e *entity.Entity, h *entities.Hit) bool {
	f := s.game.effects
	if f == nil {
		return s.Listener.Hurting(e, h)
	}
	if f.level(e, f.fireproof) > 0 && s.game.data.Tagged("minecraft:damage_type", "minecraft:is_fire", h.Type) || !s.Listener.Hurting(e, h) {
		return false
	}
	if level := f.level(e, f.resistance); level > 0 && !s.game.data.Tagged("minecraft:damage_type", "minecraft:bypasses_resistance", h.Type) {
		h.Amount *= max(1-resisted*float32(level), 0)
	}
	return h.Amount > 0
}
