package entities

import (
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Effect is a status effect of a being. Level is 0 for the first one, Ticks is Endless for one that stays.
type Effect struct {
	ID    registry.ID
	Level int32
	Ticks int32
	Flags uint8 // Ambient, Visible and Icon, as in out.Effect
}

const Endless = -1

const (
	Ambient uint8 = 1 << iota
	Visible
	Icon
	blends // lets the client fade an effect in that has just begun
)

const (
	effectTypes = "minecraft:mob_effect"
	savedList   = "active_effects"
	savedHidden = "hidden_effect"

	mostLevel     = 255
	deepestHidden = 16
	mostDoubling  = 24 // levels up to which healing and harm are doubled

	healedAtOnce = 4
	harmedAtOnce = 6
	fullShare    = 5 // levels of resistance that let nothing through
	burst        = 4 // absorption for every level
	pangs        = float32(0.005)
	liftSpeed    = 0.05
	liftShare    = 0.2
	softGravity  = 0.01
	hopHigher    = float32(0.1)
)

// ailment is an effect that works on somebody. Weaker ones that last longer wait behind it.
type ailment struct {
	Effect
	behind *ailment
	late   bool // its being has had its turn in this tick already
}

// remedy is what an effect does besides changing attributes.
type remedy struct {
	flag   uint8         // of the entity
	spares []registry.ID // types that it has no power over
	// work is called once in every rhythm of the effect. level counts from 1.
	work func(s *Entities, e *entity.Entity, l *Living, level int32)
	// atOnce is for effects that do not last. share is how much of a thrown potion reaches somebody.
	atOnce func(s *Entities, e *entity.Entity, l *Living, level int32, share float64, by Source)
	// struck is called when somebody is hurt, and dies after its death.
	struck, dies func(s *Entities, e *entity.Entity, l *Living)
}

// newRemedies has the effects that do something, by name.
func newRemedies() map[key.Key]remedy {
	return map[key.Key]remedy{
		"infested": {struck: infests}, "oozing": {dies: oozesOut}, "weaving": {dies: weavesWebs}, "wind_charged": {dies: blowsUp},
		"invisibility": {flag: flagInvisible}, "glowing": {flag: flagGlowing},
		"regeneration": {work: func(s *Entities, e *entity.Entity, _ *Living, _ int32) { s.Heal(e, 1, ByMagicOverTime) }},
		"poison": {work: func(s *Entities, e *entity.Entity, l *Living, _ int32) {
			if l.Health > 1 {
				src := s.Damage(magic)
				src.Manner = Poisoned
				s.Hurt(e, src, 1)
			}
		}},
		"wither": {work: func(s *Entities, e *entity.Entity, _ *Living, _ int32) { s.Hurt(e, s.Damage(withering), 1) }},
		"hunger": {work: func(s *Entities, e *entity.Entity, _ *Living, level int32) {
			if p, ok := e.Logic.(*Player); ok {
				s.Tire(p, pangs*float32(level), Hungering)
			}
		}},
		"saturation": {atOnce: func(s *Entities, e *entity.Entity, _ *Living, level int32, _ float64, _ Source) {
			if p, ok := e.Logic.(*Player); ok {
				s.Feed(p, level, float32(level)*2)
			}
		}},
		"instant_health": {atOnce: func(s *Entities, e *entity.Entity, _ *Living, level int32, share float64, by Source) {
			s.touchByMagic(e, level, share, by, s.inverted(e))
		}},
		"instant_damage": {atOnce: func(s *Entities, e *entity.Entity, _ *Living, level int32, share float64, by Source) {
			s.touchByMagic(e, level, share, by, !s.inverted(e))
		}},
		"absorption": {work: func(s *Entities, e *entity.Entity, l *Living, _ int32) {
			if l.Absorption <= 0 {
				s.RemoveEffect(e, s.known.absorbing, ByUnknown)
			}
		}},
	}
}

func (s *Entities) readEffects() {
	r := s.data.Reg[effectTypes]
	s.remedies = make([]remedy, len(s.data.Effects))
	for name, x := range newRemedies() {
		if id := r.ID(key.MC(string(name))); id != registry.None && int(id) < len(s.remedies) {
			s.remedies[id] = x
		}
	}
	for _, w := range []struct {
		to   *registry.ID
		name key.Key
	}{
		{&s.known.absorbing, "absorption"}, {&s.known.resistance, "resistance"}, {&s.known.fireproof, "fire_resistance"}, {&s.known.gills, "water_breathing"}, {&s.known.weaving, "weaving"}, {&s.known.nautilus, "breath_of_the_nautilus"},
		{&s.known.conduit, "conduit_power"}, {&s.known.lift, "levitation"}, {&s.known.softFall, "slow_falling"}, {&s.known.hop, "jump_boost"},
		{&s.known.regeneration, "regeneration"}, {&s.known.poison, "poison"}, {&s.known.wilting, "wither"}, {&s.known.healthBoost, "health_boost"}, {&s.known.haste, "haste"}, {&s.known.fatigue, "mining_fatigue"},
		{&s.known.blindness, "blindness"}, {&s.known.freezing, "freezing"},
	} {
		*w.to = r.ID(key.MC(string(w.name)))
	}
	tags := s.data.TagsOf(entityTypes)
	for id := range s.remedies {
		_, name, _ := strings.Cut(string(r.Key(registry.ID(id))), ":")
		s.remedies[id].spares = tags[key.MC("immune_to_"+name)]
	}
	// Up to 26.3 the undead have one tag for both, and spiders none.
	if undead := key.Key("minecraft:ignores_poison_and_regen"); s.data.Knows(entityTypes, undead) {
		for _, id := range [...]registry.ID{s.known.poison, s.known.regeneration} {
			if s.isEffect(id) {
				s.remedies[id].spares = tags[undead]
			}
		}
	}
	// Up to 26.3 the game knows these by heart.
	for effect, class := range map[registry.ID]string{r.ID("minecraft:wither"): "WitherSkeleton", r.ID("minecraft:weakness"): "Parched"} {
		if s.isEffect(effect) {
			s.remedies[effect].spares = slices.Concat(s.remedies[effect].spares, s.classes[class])
		}
	}
	if s.isEffect(s.known.poison) {
		x := &s.remedies[s.known.poison]
		x.spares = slices.Concat(x.spares, s.classes["Spider"], s.classes["Nautilus"])
	}
	for id := range s.remedies {
		s.remedies[id].spares = slices.Concat(s.remedies[id].spares, s.classes["WitherBoss"])
	}
}

func (s *Entities) inverted(e *entity.Entity) bool {
	return s.data.Tagged(entityTypes, "minecraft:inverted_healing_and_harm", e.Type)
}

// touchByMagic heals or hurts somebody at once.
func (s *Entities) touchByMagic(e *entity.Entity, level int32, share float64, by Source, harms bool) {
	n := min(level-1, mostDoubling)
	if !harms {
		s.Heal(e, float32(int32(share*float64(int32(healedAtOnce)<<n)+0.5)), ByMagic)
		return
	}
	if by.Type == registry.None {
		by.Type = s.Damage(magic).Type
	}
	s.Hurt(e, by, float32(int32(share*float64(int32(harmedAtOnce)<<n)+0.5)))
}

func (s *Entities) isEffect(id registry.ID) bool { return id >= 0 && int(id) < len(s.remedies) }

// Pace returns the levels of the effects that change how fast a player digs, 0 without.
func (s *Entities) Pace(p *Player) (haste, fatigue int) {
	return int(max(p.Effect(s.known.haste), p.Effect(s.known.conduit))), int(p.Effect(s.known.fatigue))
}

// WorksAtOnce reports whether an effect heals or hurts instead of lasting.
func (s *Entities) WorksAtOnce(id registry.ID) bool {
	return s.isEffect(id) && s.data.Effects[id].Instant
}

func (l *Living) ailment(id registry.ID) *ailment {
	for i := range l.ailments {
		if l.ailments[i].ID == id {
			return &l.ailments[i]
		}
	}
	return nil
}

// Effect returns the level of an effect counted from 1, or 0 without it.
func (l *Living) Effect(id registry.ID) int32 {
	if x := l.ailment(id); x != nil {
		return x.Level + 1
	}
	return 0
}

// Affected returns the effect of a kind that works on a being.
func (l *Living) Affected(id registry.ID) (Effect, bool) { return l.effect(id) }

// Ailing reports whether anything works on a being.
func (l *Living) Ailing() bool { return len(l.ailments) > 0 }

// Ailments returns how many effects work on a being.
func (l *Living) Ailments() int { return len(l.ailments) }

// Effects returns what works on a being, in the order of the numbers.
func (l *Living) Effects() []Effect {
	if len(l.ailments) == 0 {
		return nil
	}
	list := make([]Effect, len(l.ailments))
	for i := range l.ailments {
		list[i] = l.ailments[i].Effect
	}
	return list
}

// immune reports whether an effect has no power over a being.
func (s *Entities) immune(e *entity.Entity, id registry.ID) bool {
	if !slices.Contains(s.remedies[id].spares, e.Type) {
		return false
	}
	weak := func(on bool, effect registry.ID, class string) bool {
		return on && id == effect && contains(s.classes[class], e.Type)
	}
	r := s.roomOf(e)
	return r == nil || !weak(r.set.WeakWithers, s.known.wilting, "WitherBoss") && !weak(r.set.WeakBones, s.known.wilting, "WitherSkeleton") && !weak(r.set.WeakSpiders, s.known.poison, "Spider")
}

// lasts compares durations.
func lasts(a, b int32) bool { return a == Endless && b != Endless || b != Endless && a > b }

// AddEffect lets an effect work on a being. It returns false when nothing changes. by may be nil.
func (s *Entities) AddEffect(e *entity.Entity, x Effect, why Dose, by *entity.Entity) bool {
	l := LivingOf(e)
	if l == nil || !alive(e) || !s.isEffect(x.ID) || x.Ticks == 0 || x.Ticks < Endless || s.immune(e, x.ID) {
		return false
	}
	dead := l.Dead()
	if dead && (isPlayer(e) || why != ByHit && why != ByArrow) { // blows and arrows give theirs also to the mobs that they kill
		return false
	}
	x.Level, x.Flags = min(max(x.Level, 0), mostLevel), x.Flags&(Ambient|Visible|Icon)
	was, had := l.effect(x.ID)
	yields := had && l.ailment(x.ID).yields(x)
	if replaces, ok := s.env.Listener.Afflicting(e, was, x, Affliction{Why: why, By: by}, yields); !ok || yields && !replaces || l.Dead() != dead || !alive(e) {
		return false
	}
	now := l.ailment(x.ID)
	fresh := now == nil
	switch {
	case fresh:
		l.insert(ailment{Effect: x})
		s.listAiling(e, l)
	case !now.merge(x):
		return false
	default:
		x = now.Effect
	}
	l.ailment(x.ID).late = s.doser != nil && s.doser.ID > e.ID && !isPlayer(e)
	s.applyEffect(e, l, x)
	if x.ID == s.known.absorbing {
		s.SetAbsorption(e, max(l.Absorption, burst*float32(x.Level+1)))
	}
	s.showEffects(e, l)
	s.tellEffect(e, x, fresh)
	if fresh {
		s.announces(e, x.ID)
	}
	return true
}

// effect returns the state of an effect, without any ticks when there is none.
func (l *Living) effect(id registry.ID) (x Effect, ok bool) {
	if a := l.ailment(id); a != nil {
		return a.Effect, true
	}
	return Effect{ID: id}, false
}

// yields reports whether x would change an effect that works already.
func (a *ailment) yields(x Effect) bool {
	return x.Level > a.Level || x.Level == a.Level && lasts(x.Ticks, a.Ticks) || !(x.Level < a.Level && lasts(x.Ticks, a.Ticks)) && x.Flags != a.Flags
}

func (l *Living) insert(x ailment) {
	i := slices.IndexFunc(l.ailments, func(o ailment) bool { return o.ID > x.ID })
	if i < 0 {
		i = len(l.ailments)
	}
	l.ailments = slices.Insert(l.ailments, i, x)
}

// merge combines an effect with the same one that works already, and reports whether that one changed.
func (a *ailment) merge(x Effect) bool {
	switch {
	case x.Level > a.Level:
		if lasts(a.Ticks, x.Ticks) {
			behind := *a
			a.behind = &behind
		}
		a.Effect = x
		return true
	case x.Level == a.Level && lasts(x.Ticks, a.Ticks):
		a.Effect = x
		return true
	case x.Level < a.Level && lasts(x.Ticks, a.Ticks):
		if a.behind == nil {
			a.behind = &ailment{Effect: x}
		} else {
			a.behind.merge(x)
		}
		return false
	}
	changed := x.Flags != a.Flags
	a.Flags = x.Flags
	return changed
}

func (s *Entities) applyEffect(e *entity.Entity, l *Living, x Effect) {
	for _, b := range s.data.Effects[x.ID].Boosts {
		l.Modify(b.Attribute, out.Modifier{Key: b.Key, Amount: b.Amount * float64(x.Level+1), Op: b.Op}, false)
	}
	s.markEffect(e, x)
}

// markEffect shows an effect in the looks of who has it.
func (s *Entities) markEffect(e *entity.Entity, x Effect) {
	if flag := s.remedies[x.ID].flag; flag != 0 {
		e.SetFlag(s.known.flags, flag, true)
	}
}

func (s *Entities) undoEffect(e *entity.Entity, l *Living, id registry.ID) {
	for _, b := range s.data.Effects[id].Boosts {
		l.Unmodify(b.Attribute, b.Key)
	}
	if flag := s.remedies[id].flag; flag != 0 {
		p, ok := e.Logic.(*Player)
		e.SetFlag(s.known.flags, flag, ok && flag == flagInvisible && p.Mode == Spectator)
	}
	switch id {
	case s.known.absorbing:
		s.SetAbsorption(e, l.Absorption) // not more than is left of the maximum
	case s.known.healthBoost:
		s.SetHealth(e, l.Health)
	}
	if p, ok := e.Logic.(*Player); ok {
		p.send(&out.RemoveEffect{ID: int32(e.ID), Effect: id})
	}
}

// RemoveEffect ends an effect. It returns false when there is none, or somebody objects.
func (s *Entities) RemoveEffect(e *entity.Entity, id registry.ID, why Dose) bool {
	l := LivingOf(e)
	if l == nil || l.ailment(id) == nil || !alive(e) && !isPlayer(e) {
		return false
	}
	if _, ok := s.env.Listener.Afflicting(e, l.ailment(id).Effect, Effect{ID: id}, Affliction{Why: why}, true); !ok || l.ailment(id) == nil {
		return false
	}
	l.ailments = slices.DeleteFunc(l.ailments, func(x ailment) bool { return x.ID == id })
	s.undoEffect(e, l, id)
	s.showEffects(e, l)
	return true
}

// ClearEffects ends all effects. It returns false when there are none.
func (s *Entities) ClearEffects(e *entity.Entity, why Dose) bool {
	l := LivingOf(e)
	if l == nil || len(l.ailments) == 0 {
		return false
	}
	cleared := false
	for _, x := range l.Effects() {
		if !alive(e) && !isPlayer(e) {
			return cleared
		}
		_, ok := s.env.Listener.Afflicting(e, x, Effect{ID: x.ID}, Affliction{Why: why, Clear: true}, true)
		if !ok || l.ailment(x.ID) == nil {
			continue
		}
		l.ailments = slices.DeleteFunc(l.ailments, func(o ailment) bool { return o.ID == x.ID })
		s.undoEffect(e, l, x.ID)
		cleared = true
	}
	if cleared {
		s.showEffects(e, l)
	}
	return cleared
}

func effectMessage(e *entity.Entity, x Effect) *out.Effect {
	return &out.Effect{ID: int32(e.ID), Effect: x.ID, Amplifier: x.Level, Duration: x.Ticks, Flags: x.Flags}
}

// tellEffect shows an effect to the player who has it.
func (s *Entities) tellEffect(e *entity.Entity, x Effect, fresh bool) {
	if p, ok := e.Logic.(*Player); ok {
		m := effectMessage(e, x)
		if fresh {
			m.Flags |= blends
		}
		p.send(m)
	}
}

// EffectMessages adds what the client of a player needs that has forgotten everything.
func (s *Entities) EffectMessages(p *Player, dst []out.Message) []out.Message {
	for i := range p.ailments {
		dst = append(dst, effectMessage(p.Entity, p.ailments[i].Effect))
	}
	return dst
}

const RemindsEvery = 600 // an effect that has a multiple of so many ticks left is told to its client again

const (
	swirl       = 0xFF << 24 // opaque
	faintSwirl  = 38 << 24
	swirlOption = "minecraft:entity_effect"
)

// swirls are the particles of effects that have their own. Those of all others are bubbles in their color.
var swirls = map[key.Key]string{
	"minecraft:infested": "minecraft:infested", "minecraft:oozing": "minecraft:item_slime", "minecraft:weaving": "minecraft:item_cobweb",
	"minecraft:wind_charged": "minecraft:small_gust", "minecraft:raid_omen": "minecraft:raid_omen", "minecraft:trial_omen": "minecraft:trial_omen",
	"minecraft:freezing": "minecraft:freezing",
}

// showEffects lets others see the bubbles around a being with effects.
func (s *Entities) showEffects(e *entity.Entity, l *Living) {
	var bubbles []*nbt.Compound
	ambient := len(l.ailments) > 0
	for i := range l.ailments {
		x := &l.ailments[i]
		if x.Flags&Visible == 0 {
			continue
		}
		ambient = ambient && x.Flags&Ambient != 0
		if own := swirls[s.data.Reg[effectTypes].Keys[x.ID]]; own != "" {
			bubbles = append(bubbles, nbt.NewCompound().Put("type", own))
			continue
		}
		tint := uint32(swirl)
		if x.Flags&Ambient != 0 {
			tint = faintSwirl
		}
		bubbles = append(bubbles, nbt.NewCompound().Put("type", swirlOption).Put("color", int32(tint|uint32(s.data.Effects[x.ID].Color)&0xFFFFFF)))
	}
	if had, _ := e.Meta[s.known.bubbles].([]*nbt.Compound); !slices.EqualFunc(had, bubbles, func(a, b *nbt.Compound) bool {
		_, colored := b.Get("color") // these are told each time
		return !colored && nbt.Equal(a, b)
	}) {
		e.Replace(s.known.bubbles, bubbles)
	}
	e.Switch(s.known.ambience, ambient)
}

// listAiling makes the ticks of the effects of a being count.
func (s *Entities) listAiling(e *entity.Entity, l *Living) {
	if l.listed != e {
		l.listed = e
		s.ailing = append(s.ailing, e)
	}
}

// tickEffects lets effects work and end. Listeners may give effects to others meanwhile.
func (s *Entities) tickEffects(t *tick.Tick) {
	for i := 0; i < len(s.ailing); i++ {
		e := s.ailing[i]
		l := LivingOf(e)
		if l == nil || !alive(e) || len(l.ailments) == 0 {
			if l != nil && l.listed == e {
				l.listed = nil
			}
			s.ailing[i] = nil
			continue
		}
		if isPlayer(e) && !l.Dead() || !isPlayer(e) && !t.Still {
			s.ail(e, l)
		}
	}
	s.ailing = slices.DeleteFunc(s.ailing, func(e *entity.Entity) bool { return e == nil })
}

// ail lets a tick of the effects of a being pass. They end on a dead body, too, but do nothing to it.
func (s *Entities) ail(e *entity.Entity, l *Living) {
	dead := l.Dead()
	var few [32]registry.ID
	ids := few[:0]
	for i := range l.ailments {
		ids = append(ids, l.ailments[i].ID)
	}
	for _, id := range ids {
		if !alive(e) {
			return // whoever heard that the last effect ends took it away
		}
		x := l.ailment(id)
		if x == nil {
			continue
		} else if x.late {
			x.late = false
			continue
		}
		count, rhythm := x.Ticks, int32(0)
		if count == Endless {
			count = e.Age
		}
		if list := s.data.Effects[id].Rhythms; len(list) > 0 {
			rhythm = list[min(int(x.Level), len(list)-1)]
		}
		switch kind := &s.remedies[id]; {
		case dead:
		case kind.atOnce != nil:
			if s.aches(e, &x.Effect) {
				kind.atOnce(s, e, l, x.Level+1, 1, Source{Type: registry.None})
			}
		case kind.work != nil && rhythm > 0 && count%rhythm == 0:
			if s.aches(e, &x.Effect) {
				kind.work(s, e, l, x.Level+1)
			}
		}
		if !alive(e) || l.Dead() && !dead {
			return
		}
		if x = l.ailment(id); x == nil {
			continue
		}
		if !x.pass() {
			if x.Ticks > 0 && x.Ticks%RemindsEvery == 0 {
				s.tellEffect(e, x.Effect, false)
			}
			continue
		}
		if x.behind == nil {
			s.RemoveEffect(e, id, ByEnd)
			continue
		}
		*x = *x.behind
		s.applyEffect(e, l, x.Effect)
		s.showEffects(e, l)
		s.tellEffect(e, x.Effect, false)
	}
}

// aches reports whether nobody minds that an effect works now.
func (s *Entities) aches(e *entity.Entity, x *Effect) bool {
	return s.hears&Pangs == 0 || s.env.Listener.Aching(e, x.ID, x.Level) && alive(e) && !LivingOf(e).Dead()
}

// pass takes a tick off the time of an effect and of those behind it. It reports whether the effect is over.
func (a *ailment) pass() bool {
	if a.behind != nil && a.behind.pass() {
		a.behind = a.behind.behind
	}
	if a.Ticks == Endless {
		return false
	}
	a.Ticks = max(a.Ticks-1, 0) // somebody may have kept it from ending
	return a.Ticks == 0
}

// --- saved form -----------------------------------------------------------------------------------------------------------

func (s *Entities) saveEffects(l *Living, c *nbt.Compound) {
	c.Delete(savedList)
	if len(l.ailments)+len(l.strange) == 0 {
		return
	}
	list := nbt.NewList(nbt.CompoundKind)
	for i := range l.ailments {
		list.Append(s.saveEffect(&l.ailments[i]).Put("id", string(s.data.Reg[effectTypes].Key(l.ailments[i].ID))))
	}
	for _, x := range l.strange {
		list.Append(x)
	}
	c.Put(savedList, list)
}

// saveEffect leaves out what is as usual, as the game does.
func (s *Entities) saveEffect(x *ailment) *nbt.Compound {
	c := nbt.NewCompound().PutBool("show_icon", x.Flags&Icon != 0)
	if x.Level != 0 {
		c.Put("amplifier", int8(x.Level))
	}
	if x.Ticks != 0 {
		c.Put("duration", x.Ticks)
	}
	if x.Flags&Ambient != 0 {
		c.PutBool("ambient", true)
	}
	if x.Flags&Visible == 0 {
		c.PutBool("show_particles", false)
	}
	if x.behind != nil {
		c.Put(savedHidden, s.saveEffect(x.behind))
	}
	return c
}

// ReadEffect reads an effect in the form that items and entities are saved with. ok is false for one that this version does not have.
func (s *Entities) ReadEffect(c *nbt.Compound) (x Effect, ok bool) {
	name, _ := c.String("id")
	x.ID = s.data.ID(effectTypes, key.Full(name))
	s.readEffectState(c, &x)
	return x, s.isEffect(x.ID)
}

func (s *Entities) readEffectState(c *nbt.Compound, x *Effect) {
	level, _ := c.Int32("amplifier")
	x.Level = level & mostLevel // it is saved as a signed byte
	x.Ticks = number(c, "duration", 0)
	ambient, _ := c.Bool("ambient")
	shown, known := c.Bool("show_particles")
	shown = shown || !known
	icon, known := c.Bool("show_icon")
	if !known {
		icon = shown
	}
	for bit, on := range [...]bool{ambient, shown, icon} {
		if on {
			x.Flags |= 1 << bit
		}
	}
}

// loadEffects comes before the health is read, which effects may have raised above what is usual.
func (s *Entities) loadEffects(e *entity.Entity, l *Living, c *nbt.Compound) {
	for saved := range compounds(first(c.List(savedList))) {
		x, ok := s.ReadEffect(saved)
		if !ok {
			l.strange = append(l.strange, saved)
			continue
		}
		if x.Ticks == 0 || x.Ticks < Endless || l.ailment(x.ID) != nil {
			continue
		}
		a := ailment{Effect: x}
		last := &a
		for depth := 0; depth < deepestHidden; depth++ {
			hidden, ok := saved.Compound(savedHidden)
			if !ok {
				break
			}
			next := &ailment{Effect: Effect{ID: x.ID}}
			if s.readEffectState(hidden, &next.Effect); next.Ticks == 0 || next.Ticks < Endless {
				break
			}
			last.behind, last, saved = next, next, hidden
		}
		l.insert(a)
		s.markEffect(e, x) // what it does to attributes is in their own list
	}
	if len(l.ailments) > 0 {
		s.showEffects(e, l)
	}
}
