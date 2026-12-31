package entities

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// sulfurTraits are what the blocks make of a sulfur cube that has swallowed them.
type sulfurTraits struct {
	list                   []*sulfurTrait
	bounces, slides, drags registry.ID // attributes
}

type sulfurTrait struct {
	tag       key.Key // of its items
	mods      []sulfurMod
	floats    bool
	ahead, up float64 // force of a hit

	hit, push key.Key // sounds, "" for silence
	pause     int32   // ticks between two pushes that sound
	loud      float64 // speed from which on a push sounds

	fuse  int32 // ticks, 0 for what does not explode
	power float32
	fire  bool

	harm   registry.ID // damage type of whoever touches it
	points float32

	freezes float64 // blocks around that it turns into ice
	ice     registry.State
	below   int32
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
	Items     string
	Knockback struct {
		Ahead float64 `json:"horizontal_power"`
		Up    float64 `json:"vertical_power"`
	} `json:"knockback_modifiers"`
	Sounds struct {
		Hit   key.Key `json:"hit_sound"`
		Push  key.Key `json:"push_sound"`
		Pause float64 `json:"push_sound_cooldown"`
		Loud  float64 `json:"push_sound_impulse_threshold"`
	} `json:"sound_settings"`
	Explosion struct {
		Fire  bool `json:"causes_fire"`
		Fuse  int32
		Power float32
	}
	Contact struct {
		Amount float32
		Type   key.Key `json:"damage_type"`
	} `json:"contact_damage"`
	Around []struct {
		Effect struct {
			Type   key.Key
			State  sulfurState `json:"block_state"`
			Offset [3]int32
			Radius json.RawMessage // others than disks have other kinds
		}
	} `json:"location_based_effects"`
}

type sulfurState struct {
	ID         key.Key
	Properties map[string]string
}

const sulfurFolder = "data/minecraft/sulfur_cube_archetype/"

func (s *Entities) readSulfurTraits() (*sulfurTraits, error) {
	d := s.data
	all := &sulfurTraits{
		bounces: d.ID(attributes, "minecraft:bounciness"), slides: d.ID(attributes, "minecraft:friction_modifier"), drags: d.ID(attributes, "minecraft:air_drag_modifier"),
	}
	if d.Dir == nil || d.Files == nil {
		return all, nil
	}
	for _, file := range d.List(sulfurFolder) {
		doc, ok := d.File(file)
		if !ok {
			continue
		}
		var f sulfurFile
		if err := json.Unmarshal(doc, &f); err != nil {
			return all, fmt.Errorf("%s: %w", file, err)
		}
		x, err := newSulfurTrait(d, &f)
		if err != nil {
			return all, fmt.Errorf("%s: %w", file, err)
		}
		all.list = append(all.list, x)
	}
	return all, nil
}

func newSulfurTrait(d *registry.Data, f *sulfurFile) (*sulfurTrait, error) {
	x := &sulfurTrait{
		tag: canonical(strings.TrimPrefix(f.Items, "#")), floats: f.Buoyant, ahead: f.Knockback.Ahead, up: f.Knockback.Up,
		hit: f.Sounds.Hit, push: f.Sounds.Push, pause: int32(math.Round(f.Sounds.Pause * perSecond)), loud: f.Sounds.Loud,
		fuse: f.Explosion.Fuse, power: f.Explosion.Power, fire: f.Explosion.Fire,
		harm: d.ID(damageTypes, f.Contact.Type), points: f.Contact.Amount,
	}
	for _, m := range f.Modifiers {
		id, op := d.ID(attributes, m.Attribute), slices.Index(operations[:], m.Operation)
		if id == registry.None || op < 0 {
			return nil, fmt.Errorf("no modifier %s of %s", m.Operation, m.Attribute)
		}
		x.mods = append(x.mods, sulfurMod{id, out.Modifier{Key: m.ID, Amount: m.Amount, Op: uint8(op)}})
	}
	for _, a := range f.Around {
		if a.Effect.Type != "minecraft:replace_disk" {
			continue
		}
		var props []string
		for _, name := range slices.Sorted(maps.Keys(a.Effect.State.Properties)) {
			props = append(props, name+"="+a.Effect.State.Properties[name])
		}
		ice, err := d.ParseState(string(a.Effect.State.ID) + "[" + strings.Join(props, ",") + "]")
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal(a.Effect.Radius, &x.freezes); err != nil {
			return nil, err
		}
		x.ice, x.below = ice, a.Effect.Offset[1]
	}
	return x, nil
}

// sulfurPlain is for blocks that only commands put into a cube.
var sulfurPlain = &sulfurTrait{ahead: 0.33, up: 0.06, harm: registry.None}

func (all *sulfurTraits) of(d *registry.Data, st item.Stack) *sulfurTrait {
	if st.Count <= 0 {
		return nil
	}
	for _, x := range all.list {
		if d.Tagged(itemTypes, x.tag, st.Item) || d.Items[st.Item].Key == x.tag {
			return x
		}
	}
	return sulfurPlain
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
	punch := float64(s.punch(weaponOf(&h.Source), e, h.Source, 0))
	if l := LivingOf(by); l != nil {
		punch += l.Value(s.known.attackPush)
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
	push := geom.Vec3{Y: up * force}
	if way != (geom.Vec3{}) {
		sin, cos := math.Sincos((float64(yawTo(way)) - turn) * math.Pi / 180)
		push.X, push.Z = -sin*ahead*force, cos*ahead*force
	}
	if push, ok := s.env.Listener.Shoving(e, h.By, why, trait.ahead*force, push); ok && alive(e) {
		s.SetVelocity(e, plus(e.Body.Vel, push))
	}
}

// launch returns how far ahead and up a hit sends a cube: up when somebody aims at its foot, ahead at its top, all of it
// tilted when they are not at the same height.
func (x *sulfurTrait) launch(b, by *entity.Body, eye float64) (ahead, up float64) {
	far, height := math.Hypot(b.Pos.X-by.Pos.X, b.Pos.Z-by.Pos.Z), b.Pos.Y-by.Pos.Y
	low, high, share := math.Atan2(height-eye, far), math.Atan2(height-eye+float64(b.Size.Height), far), 0.0
	if low, high = math.Sin(low), math.Sin(high); high > low {
		share = min(max((direction(by.Rot).Y-low)/(high-low), 0), 1)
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

// sulfurLights lights a cube with a block that explodes. It returns false where nothing may.
func (s *Entities) sulfurLights(e *entity.Entity, x *SulfurCube, fuse int32) bool {
	if !s.rule(s.Level(e), "minecraft:tnt_explodes") {
		return false
	}
	x.Fuse, x.most = fuse, fuse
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
	drag := sulfurKeeps(legDrag, m.Value(x.all.drags))
	aside := drag
	if b.OnGround {
		aside *= sulfurKeeps(t.w.space.Slip(b, &m.ground), m.Value(x.all.slides))
	}
	if t.climbs(b) {
		m.Fallen = 0
		b.Vel.X, b.Vel.Z = min(max(b.Vel.X, -climbRate), climbRate), min(max(b.Vel.Z, -climbRate), climbRate)
		b.Vel.Y = max(b.Vel.Y, -climbRate)
	}
	traits := entity.Traits{
		Stance: t.w.s.feet(t.e, &m.Living), Gravity: gravity, Drag: float32(drag), Bounce: m.Value(x.all.bounces), Living: true,
	}
	if !t.step(&t.drift, &traits, false) {
		return false
	}
	b.Vel.Y -= gravity
	b.Vel = overlay(b.Vel, aside, drag, aside)
	return true
}

// sulfurKeeps returns the share of its speed that something keeps when an attribute changes how much it loses.
func sulfurKeeps(share float32, factor float64) float64 {
	return min(max(1-(1-float64(share))*factor, 0), 1)
}

func sulfurSounds(s *Entities, e *entity.Entity, _ *Mob, d *deed) { s.play(e, d.name, 1, 1, true) }

// sulfurActs is what a cube does with its block in each tick.
func (t *thought) sulfurActs(x *SulfurCube) {
	trait, b := x.trait, t.b
	if x.Fuse >= 0 {
		if x.Fuse = max(x.Fuse-1, 0); x.Fuse == 0 {
			t.plan(deed{do: sulfurExplodes})
			return
		}
	} else if trait.fuse > 0 {
		t.plan(deed{do: sulfurFeels})
	}
	if x.quiet > 0 {
		x.quiet--
	} else if trait.push != "" && math.Hypot(b.Vel.X, b.Vel.Z) >= trait.loud {
		for _, p := range t.w.room.players {
			if p.Mode != Spectator && entity.Overlap(p.Body.Box(), b.Box()) {
				x.quiet = trait.pause
				t.plan(deed{do: sulfurSounds, name: trait.push})
				break
			}
		}
	}
	if trait.harm != registry.None {
		t.w.room.ents.Around(b.Box(), func(o *entity.Entity) bool {
			if o != t.e && LivingOf(o) != nil {
				t.dst = append(t.dst, hurtLater(o.ID, trait.harm, trait.points))
			}
			return true
		})
	}
	if at := blockAt(b.Pos); trait.freezes > 0 && b.OnGround && at != x.froze {
		x.froze = at
		t.plan(deed{do: sulfurFreezes})
	}
}

// sulfurFreezes turns the still water below a cube into ice.
func sulfurFreezes(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	r, trait, at := s.roomOf(e), m.Nature.(*SulfurCube).trait, e.Body.Pos
	if trait == nil || !s.rule(r.Level, "minecraft:mob_griefing") {
		return
	}
	here, reach := blockAt(at), int32(math.Ceil(trait.freezes))
	for x := here.X - reach; x <= here.X+reach; x++ {
		for z := here.Z - reach; z <= here.Z+reach; z++ {
			p := geom.BlockPos{X: x, Y: here.Y + trait.below, Z: z}
			if side, front := float64(x)+0.5-at.X, float64(z)+0.5-at.Z; side*side+front*front >= trait.freezes*trait.freezes || !s.sulfurWater(r, p) {
				continue
			}
			if s.change(e, p, trait.ice); !s.still(r, e, m) {
				return
			}
		}
	}
}

// sulfurWater reports whether a block is a source of water with nothing above it and nobody in it.
func (s *Entities) sulfurWater(r *room, p geom.BlockPos) bool {
	state, _ := r.Blocks.Get(p)
	above, _ := r.Blocks.Get(geom.BlockPos{X: p.X, Y: p.Y + 1, Z: p.Z})
	if fluid := &s.data.Fluids[s.data.States[state].Fluid]; s.data.BlockOf(state).Key != "minecraft:water" || !fluid.Source || !s.data.Tagged(blocks, "minecraft:air", s.data.States[above].Block) {
		return false
	}
	free := true
	in := geom.Vec3{X: float64(p.X), Y: float64(p.Y), Z: float64(p.Z)}
	r.ents.InBox(geom.AABB{Min: in, Max: plus(in, geom.Vec3{X: 1, Y: 1, Z: 1})}, func(o *entity.Entity) bool {
		free = LivingOf(o) == nil
		return free
	})
	return free
}
