package entities

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// sulfurTraits are what the blocks make of a sulfur cube that has swallowed them.
type sulfurTraits struct {
	list []*sulfurTrait
}

type sulfurTrait struct {
	items     []string // names, and tags with a #
	mods      []sulfurMod
	floats    bool
	ahead, up float64 // force of a hit

	hit, push key.Key // sounds, "" for silence
	pause     int32   // ticks between two pushes that sound
	loud      float64 // speed from which on a push sounds

	fuse  int32 // ticks, 0 for what does not explode
	power float32
	fire  bool

	habits []*loot.Habits
}

type sulfurMod struct {
	id registry.ID
	out.Modifier
}

// sulfurFile is a sulfur_cube_archetype of a data pack.
type sulfurFile struct {
	Modifiers []struct {
		Attribute key.Key
		ID        key.Key
		Amount    float64
		Operation string
	} `json:"attribute_modifiers"`
	Buoyant   bool
	Items     sulfurItems
	Knockback struct {
		Ahead float64 `json:"horizontal_power"`
		Up    float64 `json:"vertical_power"`
	} `json:"knockback_modifiers"`
	Sounds struct {
		Hit   sulfurSound `json:"hit_sound"`
		Push  sulfurSound `json:"push_sound"`
		Pause float64     `json:"push_sound_cooldown"`
		Loud  float64     `json:"push_sound_impulse_threshold"`
	} `json:"sound_settings"`
	Explosion struct {
		Fire  bool `json:"causes_fire"`
		Fuse  int32
		Power float32
	}
}

// sulfurItems is a name or a list of names.
type sulfurItems []string

func (x *sulfurItems) UnmarshalJSON(b []byte) error {
	if b[0] == '[' {
		return json.Unmarshal(b, (*[]string)(x))
	}
	*x = make([]string, 1)
	return json.Unmarshal(b, &(*x)[0])
}

// sulfurSound is the name of a sound, or an object that has it.
type sulfurSound key.Key

func (x *sulfurSound) UnmarshalJSON(b []byte) error {
	var sound struct {
		Name key.Key `json:"sound_id"`
	}
	err := json.Unmarshal(b, &sound.Name)
	if b[0] == '{' {
		err = json.Unmarshal(b, &sound)
	}
	if sound.Name != "" {
		*x = sulfurSound(key.Full(string(sound.Name)))
	}
	return err
}

const sulfurFolder = "/sulfur_cube_archetype/"

// readSulfurTraits reads the files of all namespaces. A broken one does not spoil the others.
func (s *Entities) readSulfurTraits() (*sulfurTraits, error) {
	d := s.data
	all := &sulfurTraits{}
	if d.Dir == nil || d.Files == nil || !s.has("minecraft:sulfur_cube") {
		return all, nil
	}
	var problems []error
	for _, file := range d.List("data/") {
		if space, name, ok := strings.Cut(strings.TrimPrefix(file, "data/"), sulfurFolder); !ok || strings.Contains(space, "/") || !strings.HasSuffix(name, ".json") {
			continue
		}
		doc, _ := d.File(file)
		if x, err := s.newSulfurTrait(doc); err != nil {
			problems = append(problems, fmt.Errorf("%s: %w", file, err))
		} else {
			all.list = append(all.list, x)
		}
	}
	return all, errors.Join(problems...)
}

func (s *Entities) newSulfurTrait(doc []byte) (*sulfurTrait, error) {
	var f sulfurFile
	if err := json.Unmarshal(doc, &f); err != nil {
		return nil, err
	}
	x := &sulfurTrait{
		items: f.Items, floats: f.Buoyant, ahead: f.Knockback.Ahead, up: f.Knockback.Up,
		hit: key.Key(f.Sounds.Hit), push: key.Key(f.Sounds.Push), pause: int32(math.Round(f.Sounds.Pause * perSecond)), loud: f.Sounds.Loud,
		fuse: f.Explosion.Fuse, power: f.Explosion.Power, fire: f.Explosion.Fire,
	}
	for _, m := range f.Modifiers {
		id, op := s.data.ID(attributes, key.Full(string(m.Attribute))), slices.Index(registry.Operations[:], m.Operation)
		if id == registry.None || op < 0 {
			return nil, fmt.Errorf("no modifier %s of %s", m.Operation, m.Attribute)
		}
		x.mods = append(x.mods, sulfurMod{id, out.Modifier{Key: m.ID, Amount: m.Amount, Op: uint8(op)}})
	}
	if tables, ok := s.env.Loot.(*loot.Tables); ok {
		habits, err := tables.Habits(doc, s.has("minecraft:frostbite"))
		if err != nil {
			return nil, err
		}
		if habits != nil {
			x.habits = []*loot.Habits{habits}
		}
	}
	return x, nil
}

// sulfurPlain is for blocks that only commands put into a cube.
var sulfurPlain = &sulfurTrait{ahead: 0.33, up: 0.06}

func (x *sulfurTrait) has(d *registry.Data, kind registry.ID) bool {
	return slices.ContainsFunc(x.items, func(name string) bool {
		if tag, ok := strings.CutPrefix(name, "#"); ok {
			return d.Tagged(itemTypes, key.Full(tag), kind)
		}
		return d.Items[kind].Key == key.Full(name)
	})
}

// of returns what a block makes of a cube. Of several files for it all modifiers and habits count, and one of them for everything else.
func (all *sulfurTraits) of(d *registry.Data, st item.Stack) *sulfurTrait {
	if st.Count <= 0 {
		return nil
	}
	var found *sulfurTrait
	several := false
	for _, x := range all.list {
		if !x.has(d, st.Item) {
			continue
		}
		if found == nil {
			found = x
			continue
		}
		if !several {
			both := *found
			found, several = &both, true
		}
		found.mods, found.habits = slices.Concat(found.mods, x.mods), slices.Concat(found.habits, x.habits)
		if found.fuse <= 0 {
			found.fuse, found.power, found.fire = x.fuse, x.power, x.fire
		}
	}
	if found == nil {
		return sulfurPlain
	}
	return found
}

const (
	sulfurPunch = 0.125  // share that each level of an enchantment adds to a launch
	sulfurTilts = 0.8    // of the angle to who hits it
	sulfurTurns = 1.6    // times the angle by which somebody aims past the middle
	sulfurCore  = 0.0625 // share of its height at which it explodes

	sulfurLift  = 0.04 // speed up for each block that a floating cube is too deep
	sulfurDraft = 0.2  // share of its height that is below the surface when it floats
	sulfurSway  = 0.2  // blocks by which it bobs up and down
	sulfurBobs  = 0.4  // of a full circle's 2 pi in each tick

	sulfurImmune key.Key = "minecraft:sulfur_cube_with_block_immune_to"
)

// sulfurWards lets a hit launch a cube with a block instead of hurting it, and lights the one that explodes.
func sulfurWards(s *Entities, e *entity.Entity, m *Mob, h *Hit) bool {
	x, about := m.Nature.(*SulfurCube), s.hurtOf(h.Type)
	if x.trait == nil || about.ignoresInvulnerable {
		return false
	}
	switch fuse := x.trait.fuse; {
	case fuse <= 0 || x.Fuse >= 0:
	case about.blast:
		s.sulfurLights(e, x, fuse/8+s.rand.Int32N(max(fuse/4, 1)))
	case about.fire:
		s.sulfurLights(e, x, fuse)
	}
	if !alive(e) || x.trait == nil { // who is asked about the fuse may take the cube away, or the block out of it
		return !alive(e)
	}
	if !s.data.Tagged(damageTypes, sulfurImmune, h.Type) {
		return x.Fuse >= 0
	}
	// Spears push by themselves, and only those whom they hurt.
	if _, ok := h.position(); ok && !about.blast && (h.By != nil || !about.noKnockback) {
		s.sulfurFlies(e, m, h)
		s.aftermath(e, h.Source, weaponOf(&h.Source))
	}
	return true
}

// sulfurFlies launches a cube, the farther the more a hit would have hurt it. What nobody does, and what does no harm, only pushes it.
func (s *Entities) sulfurFlies(e *entity.Entity, m *Mob, h *Hit) {
	trait, by, why := m.Nature.(*SulfurCube).trait, h.By, ShovedByHit
	if trait.hit != "" {
		s.play(e, trait.hit, 1, 1, true)
	}
	if by == nil {
		by, why = h.Direct, ShovedByDamage
	}
	if by == nil || h.Amount <= 0 {
		at, _ := h.position()
		s.Knock(e, &m.Living, h.By, why, hitPush, at.X-e.Body.Pos.X, at.Z-e.Body.Pos.Z)
		return
	}
	punch := 0.0
	if h.Manner != Swept {
		if punch = float64(s.punch(weaponOf(&h.Source), e, h.Source, 0)); LivingOf(by) != nil {
			punch += LivingOf(by).Value(s.known.attackPush)
		}
	}
	force := hitPush * math.Sqrt(float64(h.Amount)) * (1 + punch*sulfurPunch) * (1 - m.Value(s.known.steadiness))
	if force <= 0 {
		return
	}
	way := geom.Vec3{X: e.Body.Pos.X - by.Body.Pos.X, Z: e.Body.Pos.Z - by.Body.Pos.Z}
	turn := sulfurTurns * float64(between180(by.Body.Rot.Yaw-yawTo(way)))
	if h.Direct != nil {
		if _, ok := h.Direct.Logic.(*Projectile); ok {
			way = geom.Vec3{X: h.Direct.Body.Vel.X, Z: h.Direct.Body.Vel.Z}
		}
	}
	ahead, up := trait.launch(&e.Body, &by.Body, float64(s.eye(by)))
	flies := func(why Shove, yaw float32) {
		push := geom.Vec3{Y: up * force}
		if way != (geom.Vec3{}) {
			sin, cos := math.Sincos((float64(yaw) - turn) * math.Pi / 180)
			push.X, push.Z = -sin*ahead*force, cos*ahead*force
		}
		if push, ok := s.env.Listener.Shoving(e, h.By, why, hitPush, push); ok && alive(e) {
			s.SetVelocity(e, plus(e.Body.Vel, push))
		}
	}
	flies(why, yawTo(way))
	if h.Manner == Swept && alive(e) && alive(by) { // a sweep pushes twice, the second time from where somebody looks
		flies(ShovedBySweep, by.Body.Rot.Yaw)
	}
}

// launch returns how far ahead and up a hit sends a cube: up when somebody aims at its foot, ahead at its top, all of it
// tilted when they are not at the same height.
func (x *sulfurTrait) launch(b, by *entity.Body, eye float64) (ahead, up float64) {
	far, height := math.Hypot(b.Pos.X-by.Pos.X, b.Pos.Z-by.Pos.Z), b.Pos.Y-by.Pos.Y
	low, high, share := math.Atan2(height-eye, far), math.Atan2(height-eye+float64(b.Size.Height), far), 0.0
	if low, high = math.Sin(low), math.Sin(high); high > low {
		share = min(max((by.Rot.Direction().Y-low)/(high-low), 0), 1)
	}
	ahead, up = x.ahead*(1+2*share), x.up*(3-2*share)
	sin, cos := math.Sincos(sulfurTilts * math.Atan2(height, far))
	ahead, up = (ahead*cos-up*sin)/2, (ahead*sin+up*cos)*1.5
	less := 1.0
	if n := math.Abs(ahead); n > x.ahead {
		less = x.ahead / n
	}
	if n := math.Abs(up); n > 3*x.up {
		less = min(less, 3*x.up/n)
	}
	return ahead * less, up * less
}

// sulfurLights lights a cube with a block that explodes. It returns false where nothing may, or when somebody objects.
func (s *Entities) sulfurLights(e *entity.Entity, x *SulfurCube, fuse int32) bool {
	if !s.rule(s.Level(e), "minecraft:tnt_explodes") {
		return false
	}
	lights := s.env.Listener.Igniting(e, &fuse)
	if !alive(e) || LivingOf(e).Dead() {
		return false
	}
	x.fit(s, e, e.Logic.(*Mob)) // somebody may have changed its block
	if !lights || x.trait == nil || x.trait.fuse <= 0 {
		return false
	}
	x.Fuse = max(fuse, 0)
	x.most = x.Fuse
	x.show(s, e)
	s.play(e, "minecraft:entity.tnt.primed", sulfurLoud*sulfurLarge, s.voice(), true)
	return true
}

// sulfurFeels lights a cube whose middle is where redstone would light TNT.
func sulfurFeels(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	x, at := m.Nature.(*SulfurCube), e.Body.Pos
	at.Y += float64(e.Body.Size.Height) / 2
	if x.trait != nil && x.Fuse < 0 && s.feeling != nil && s.feeling.Powered(s.Level(e), blockAt(at)) {
		s.sulfurLights(e, x, x.trait.fuse)
	}
}

func sulfurExplodes(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	x, l := m.Nature.(*SulfurCube), s.Level(e)
	if x.trait == nil {
		return
	}
	power, fire := x.trait.power, x.trait.fire
	if !s.env.Listener.Priming(e, &power, &fire) || !alive(e) {
		x.Fuse = -1
		x.show(s, e)
		return
	}
	if s.env.Blasts != nil {
		at := e.Body.Pos
		at.Y += float64(e.Body.Size.Height) * sulfurCore
		s.env.Blasts.Explode(l, Blast{
			At: at, Power: power, Fire: fire, Spares: !s.rule(l, "minecraft:mob_griefing"), Decay: "minecraft:tnt_explosion_drop_decay", Source: e,
		})
	}
	if alive(e) {
		s.exitAs(e, entity.Killed, Exploded)
	}
}

// sulfurRolls moves a cube with a block, which is a ball.
func sulfurRolls(t *thought, g gait) bool {
	x, m, b := t.m.Nature.(*SulfurCube), t.m, t.b
	if deep := max(m.fluids.Water, m.fluids.Lava); x.trait == nil || deep > 0 || m.Effect(t.w.s.known.lift) > 0 || m.Effect(t.w.s.known.softFall) > 0 {
		ok := t.stride(g, &t.drift)
		if ok && deep > 0 && x.trait != nil && x.trait.floats {
			b.Vel.Y += sulfurLift * max(deep-sulfurDraft*float64(b.Size.Height)+sulfurSway*math.Sin(sulfurBobs*float64(t.e.Age+1)), 0)
		}
		return ok
	}
	able := m.power(&t.w.s.known)
	gravity := able.gravity
	if weightless, _ := t.e.Meta[t.w.s.known.noGravity].(bool); weightless {
		gravity = 0
	}
	drag := t.e.Keeps(lost(legDrag, able.losses.air))
	aside := drag
	if b.OnGround {
		aside *= t.e.Keeps(lost(t.w.space.Slip(b, &m.ground), able.losses.ground))
	}
	if t.climbs(b) {
		m.Fallen = 0
		b.Vel.X, b.Vel.Z = min(max(b.Vel.X, -climbRate), climbRate), min(max(b.Vel.Z, -climbRate), climbRate)
		b.Vel.Y = max(b.Vel.Y, -climbRate)
	}
	traits := entity.Traits{
		Stance: t.w.s.feet(t.e, &m.Living), Gravity: gravity, Drag: float32(drag), Living: true,
	}
	if !t.step(&t.drift, &traits, false) {
		return false
	}
	b.Vel.Y -= gravity
	b.Vel = overlay(b.Vel, aside, drag, aside)
	return true
}

// sulfurActs is what a cube does with its block in each tick. One that dies still hurts others, and explodes if it was about to.
func (t *thought) sulfurActs(x *SulfurCube) {
	trait, b := x.trait, t.b
	if x.Fuse >= 0 {
		if x.Fuse = max(x.Fuse-1, 0); x.Fuse == 0 {
			t.plan(deed{do: sulfurExplodes})
			return
		}
	} else if trait.fuse > 0 && !t.m.Dead() {
		t.plan(deed{do: sulfurFeels})
	}
	if x.quiet > 0 {
		x.quiet--
	} else if trait.push != "" && math.Hypot(b.Vel.X, b.Vel.Z) >= trait.loud {
		for _, p := range t.w.room.players {
			if p.Mode != Spectator && entity.Overlap(p.Body.Box(), b.Box()) {
				x.quiet = trait.pause
				t.plan(deed{do: makesSound, name: trait.push})
				break
			}
		}
	}
	if slices.ContainsFunc(trait.habits, (*loot.Habits).Harms) {
		t.w.room.ents.Around(b.Box(), func(o *entity.Entity) bool {
			if o != t.e && LivingOf(o) != nil {
				t.plan(deed{do: sulfurTouched, other: o.ID})
			}
			return true
		})
	}
}

// sulfurTouched hurts whoever a cube touches.
func sulfurTouched(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	r, trait := s.roomOf(e), m.Nature.(*SulfurCube).trait
	if trait == nil {
		return
	}
	for _, h := range trait.habits {
		o := r.ents.ByID(d.other)
		if o == nil || !s.in(r, e) || e.Logic != m {
			return
		}
		if damage, points, ok := h.Touch(s.rand); ok {
			src := Source{Type: damage}
			if h.Owned {
				src.By = e
			}
			s.Hurt(o, src, points)
		}
	}
}
