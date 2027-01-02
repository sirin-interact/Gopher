package bind

import (
	"math"
	"math/rand/v2"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Build lets a being appear that somebody has made of blocks.
func (b *Beings) Build(l *tick.Level, kind key.Key, at geom.Vec3, why string, of []geom.BlockPos) (ok bool) {
	b.Ents.Built(of, func() { ok = b.Hatch(l, kind, at, why) })
	return ok
}

// Release dresses what comes out of a spawner before anybody sees it.
func (b *Beings) Release(at blocks.Place, brood *blocks.Brood) (birth blocks.Birth) {
	b.Ents.Outfitted(brood.Gear, func() { birth = b.Others.Release(at, brood) })
	return birth
}

func floor(v float64) int32 { return int32(math.Floor(v)) }

// Others is what entities do that this server may not know yet.
type Others interface {
	Hatch(l *tick.Level, kind key.Key, at geom.Vec3, why string) bool
	Revive(l *tick.Level, at geom.Vec3, yaw float32, name any) bool
	Release(at blocks.Place, b *blocks.Brood) blocks.Birth
	InPortal(e *entity.Entity, at blocks.Place)
	Dispense(at blocks.Place, way geom.Face, kind string, s item.Stack, how *registry.Dispense) (item.Stack, bool)
}

// Beings implements blocks.Beings with the entity package.
type Beings struct {
	Ents *entities.Entities
	Others
	blocks.Wildlife

	data  *registry.Data
	flags entity.Slot
	stack entity.Slot
	firm  registry.ID // attribute
	solid []bool      // entity types that leave no room for blocks
	light []bool      // entity types that press nothing
	hush  []bool      // entity types that sculk does not hear
	soft  []bool      // items that it does not hear either
	rand  *rand.Rand
	hands *Hands
}

var _ blocks.Beings = (*Beings)(nil)

const (
	sneakingFlag  = 2
	invisibleFlag = 32
)

func NewBeings(d *registry.Data, ents *entities.Entities, others Others, seed uint64) *Beings {
	b := &Beings{
		Ents: ents, Others: others, Wildlife: ents, data: d, flags: ents.Types.Slot("Entity", "DATA_SHARED_FLAGS_ID"), stack: ents.Types.Slot("ItemEntity", "DATA_ITEM"),
		firm: d.ID("minecraft:attribute", "minecraft:explosion_knockback_resistance"), solid: make([]bool, len(d.Entities)), light: make([]bool, len(d.Entities)),
		rand: rand.New(rand.NewPCG(seed, 1)), hush: make([]bool, len(d.Entities)), soft: make([]bool, len(d.Items)),
	}
	b.Renew()
	for i := range d.Entities {
		class := d.Entities[i].Class
		switch {
		case strings.HasPrefix(class, "Minecart"), strings.HasSuffix(class, "Boat"), strings.HasSuffix(class, "Raft"),
			class == "PrimedTnt", class == "EndCrystal":
			b.solid[i] = true
		}
		b.light[i] = class == "Bat"
	}
	return b
}

// Renew follows the tags as they are now.
func (b *Beings) Renew() {
	for i := range b.hush {
		b.hush[i] = b.data.Entities[i].Class == "Warden" || b.data.Tagged("minecraft:entity_type", "minecraft:dampens_vibrations", registry.ID(i))
	}
	for i := range b.soft {
		b.soft[i] = b.data.Tagged("minecraft:item", "minecraft:dampens_vibrations", registry.ID(i))
	}
}

// InPortal keeps bobbers and creakings with a heart where they are, because portals do not take them along.
func (b *Beings) InPortal(e *entity.Entity, at blocks.Place) {
	if _, ok := e.Logic.(*entities.Bobber); !ok && !entities.Bound(e) {
		b.Others.InPortal(e, at)
	}
}

func (b *Beings) PlayerOf(e *entity.Entity) blocks.Player {
	if p, ok := e.Logic.(*entities.Player); ok && b.hands != nil {
		return b.hands.Of(p)
	}
	return nil
}

func (b *Beings) Describe(e *entity.Entity) blocks.Being {
	_, eyes := b.Ents.Types.Size(e.Type, e.Body.Pose, false)
	d := blocks.Being{Eyes: eyes, Sneaking: e.Flag(b.flags, sneakingFlag), Burning: entities.Burns(e), InTheWay: b.solid[e.Type], Weighs: !b.light[e.Type], Noisy: !b.hush[e.Type]}
	if st := b.Stack(e); st.Item > 0 && b.soft[st.Item] {
		d.Soft = true
	}
	if l := entities.LivingOf(e); l != nil {
		d.Living, d.Dead, d.InTheWay, d.Burning, d.Eyes = true, l.Dead(), true, l.Fire > 0, b.Ents.Eyes(e)
		if b.firm != registry.None {
			d.Firm = l.Value(b.firm)
		}
	}
	if e.Body.Hold != nil || b.Ents.Rooted(e) {
		d.Firm = 1
	}
	switch e.Logic.(type) {
	case *entities.Stand:
		d.BlastOff = e.Body.Size == (entity.Size{}) || e.Flag(b.flags, invisibleFlag)
	case *entities.Hanging, *entities.Knot:
		d.Hangs = true
	}
	if p, ok := e.Logic.(*entities.Player); ok {
		if p.Mode == entities.Spectator {
			return blocks.Being{Eyes: eyes, BlastOff: true}
		}
		d.Creative = p.Mode == entities.Creative
		d.Flies = d.Creative && p.Abilities.Flying
	}
	return d
}

func (b *Beings) ShotMayGrief(e *entity.Entity) bool { return b.Ents.Griefs(e) }

func (b *Beings) Spawn(l *tick.Level, kind registry.ID, at, speed geom.Vec3, logic any) *entity.Entity {
	e := b.embody(kind, at, speed, logic)
	if e == nil || !b.Ents.Become(e, l) {
		return nil
	}
	return e
}

func (b *Beings) Fall(at blocks.Place, kind registry.ID, to registry.State, logic any, leave func()) *entity.Entity {
	e := b.embody(kind, at.Pos.Foot(), geom.Vec3{}, logic)
	if e == nil || !b.Ents.Loosen(e, at.Level, at.Pos, to, leave) {
		return nil
	}
	return e
}

// embody makes an entity that is in no level yet, or nil for a kind that the version does not have.
func (b *Beings) embody(kind registry.ID, at, speed geom.Vec3, logic any) *entity.Entity {
	if kind < 0 || int(kind) >= len(b.data.Entities) {
		return nil
	}
	var id entity.UUID
	high, low := b.rand.Uint64(), b.rand.Uint64()
	for i := range 8 {
		id[i], id[i+8] = byte(high>>(8*i)), byte(low>>(8*i))
	}
	id[6], id[8] = id[6]&0x0F|0x40, id[8]&0x3F|0x80
	e := b.Ents.Types.New(b.Ents.NewID(), id, kind)
	e.Logic, e.Body.Pos, e.Body.Vel = logic, at, speed
	e.Next = e.Body
	return e
}

func (b *Beings) Hang(l *tick.Level, at geom.Vec3, s item.Stack, after int64) *entity.Entity {
	return b.Ents.HangItem(l, at, s, after)
}

func (b *Beings) LetGo(e *entity.Entity, how func(item.Stack) *registry.Dispense) bool {
	return b.Ents.LetGo(e, how)
}

func (b *Beings) Pour(l *tick.Level, at geom.BlockPos, bucket item.Stack) {
	b.Ents.Hatch(l, nil, bucket, at.Foot(), entities.FromBucket)
}

func (b *Beings) Pop(l *tick.Level, p geom.BlockPos, s item.Stack) { b.Ents.Pop(l, p, s) }

func (b *Beings) Withhold(l *tick.Level, do func()) []*entity.Entity { return b.Ents.Withhold(l, do) }

func (b *Beings) Let(l *tick.Level, items []*entity.Entity) { b.Ents.Let(l, items) }

func (b *Beings) Wearer(at blocks.Place, way geom.Face, s item.Stack) *entity.Entity {
	return b.Ents.Wearer(entities.Dispenser{Level: at.Level, At: at.Pos, Way: way, Item: s})
}

const throwPause = 10 // ticks until a thrown item can be picked up

func (b *Beings) Throw(l *tick.Level, at, speed geom.Vec3, s item.Stack) {
	b.Ents.Spill(l, at, speed, s, throwPause)
}

func (b *Beings) Serve(l *tick.Level, at, speed geom.Vec3, s item.Stack) {
	b.Ents.Spill(l, at, speed, s, 0)
}

func (b *Beings) Award(l *tick.Level, at geom.Vec3, points int32) { b.Ents.Award(l, at, points) }

func (b *Beings) Stack(e *entity.Entity) item.Stack {
	if it, ok := e.Logic.(*entities.Item); ok {
		return it.Stack
	}
	return item.Stack{}
}

func (b *Beings) SetStack(l *tick.Level, e *entity.Entity, s item.Stack) {
	it, ok := e.Logic.(*entities.Item)
	if !ok {
		return
	}
	if s.Count <= 0 {
		b.Ents.Erase(e, entities.Taken)
		return
	}
	it.Stack = s
	e.Set(b.stack, s)
}

func (b *Beings) Hurt(e *entity.Entity, damage key.Key, amount float32, by, direct *entity.Entity) {
	if src := b.Ents.Damage(damage); src.Type != registry.None {
		src.By, src.Direct = by, direct
		b.Ents.Hurt(e, src, amount)
	}
}

func (b *Beings) Blow(e *entity.Entity, damage key.Key, amount float32, by, direct *entity.Entity, from *geom.Vec3) bool {
	src := b.Ents.Damage(damage)
	src.By, src.Direct, src.At = by, direct, from
	return src.Type == registry.None || b.Ents.Blow(e, src, amount)
}

func (b *Beings) Afflict(e *entity.Entity, effect key.Key, level, ticks int32, ambient bool, cause string) {
	x := entities.Effect{ID: b.data.ID("minecraft:mob_effect", effect), Level: level, Ticks: ticks, Flags: entities.Visible | entities.Icon}
	if ambient {
		x.Flags |= entities.Ambient
	}
	b.Ents.AddEffect(e, x, entities.Dose(cause), nil)
}

// trialOmen is how many ticks each level of a bad omen lasts in a trial.
const trialOmen = 18000

func (b *Beings) Omen(e *entity.Entity) bool {
	l := entities.LivingOf(e)
	if l == nil {
		return false
	}
	trial, bad := b.data.ID("minecraft:mob_effect", "minecraft:trial_omen"), b.data.ID("minecraft:mob_effect", "minecraft:bad_omen")
	if l.Effect(trial) > 0 {
		return true
	}
	level := l.Effect(bad)
	if level == 0 {
		return false
	}
	b.Ents.RemoveEffect(e, bad, entities.ByUnknown)
	return b.Ents.AddEffect(e, entities.Effect{ID: trial, Ticks: trialOmen * level, Flags: entities.Visible | entities.Icon}, entities.ByUnknown, nil)
}

func (b *Beings) Dismiss(e *entity.Entity) { b.Ents.Dismiss(e) }

func (b *Beings) Erase(e *entity.Entity, why string) { b.Ents.Erase(e, entities.Exit(why)) }

func (b *Beings) Catch(e *entity.Entity) {
	if l := entities.LivingOf(e); l != nil {
		l.Fallen = 0
	}
}

func (b *Beings) Skid(e *entity.Entity) { b.Ents.Skid(e) }

func (b *Beings) Push(e *entity.Entity, speed geom.Vec3) {
	if p, ok := e.Logic.(*entities.Player); ok && (p.Mode == entities.Spectator || p.Abilities.Flying) {
		return
	}
	if !b.Ents.Rooted(e) {
		b.Ents.SetVelocity(e, speed)
	}
}

func (b *Beings) Lift(e *entity.Entity, up float64) {
	at := e.Body.Pos
	at.Y += up
	b.Ents.Teleport(e, entities.Place{Level: b.Ents.Level(e), Pos: at, Rot: e.Body.Rot, Nudge: true}, "UNKNOWN")
}

func (b *Beings) Scald(e *entity.Entity, block geom.BlockPos) { b.Ents.Scald(e, block) }

func (b *Beings) Douse(e *entity.Entity) bool { return b.Ents.Douse(e) }

func (b *Beings) PlayerNear(l *tick.Level, at geom.Vec3, distance float64, draws bool) bool {
	for _, p := range b.Ents.Players() {
		if (distance < 0 || between(p.Entity.Body.Pos, at) < distance*distance) && p.Mode != entities.Spectator && !(draws && p.Unnoticed) && p.Entity.Dim == l.Dim.Key {
			return true
		}
	}
	return false
}

func (b *Beings) PlayerAround(l *tick.Level, x, z, distance float64) bool {
	for _, p := range b.Ents.Players() {
		if at := p.Entity.Body.Pos; b.Ents.Level(p.Entity) == l && p.Mode != entities.Spectator && between(geom.Vec3{X: at.X, Z: at.Z}, geom.Vec3{X: x, Z: z}) < distance*distance {
			return true
		}
	}
	return false
}

func between(a, b geom.Vec3) float64 {
	return (a.X-b.X)*(a.X-b.X) + (a.Y-b.Y)*(a.Y-b.Y) + (a.Z-b.Z)*(a.Z-b.Z)
}

func (b *Beings) MayTouch(e *entity.Entity, at geom.BlockPos) bool {
	p, ok := e.Logic.(*entities.Player)
	return !ok || b.hands == nil || b.hands.Allows == nil || b.hands.Allows(p, at)
}

func (b *Beings) Signal(l *tick.Level, at geom.BlockPos, side geom.Face) int {
	return b.Ents.Signal(l, at, side)
}

func (b *Beings) Dislodge(e *entity.Entity) bool { return b.Ents.Dislodge(e) }

func (b *Beings) Tie(by *entity.Entity, at geom.BlockPos, off bool) bool {
	p, ok := by.Logic.(*entities.Player)
	return ok && b.Ents.Tie(p, at, off)
}

func (b *Beings) CargoIn(l *tick.Level, in geom.AABB) (*entity.Entity, blocks.Inventory) {
	e := b.Ents.CargoIn(l, in)
	return e, b.Cargo(e)
}

func (b *Beings) OrderIn(l *tick.Level, in geom.AABB) (int32, bool) { return b.Ents.OrderIn(l, in) }

func (b *Beings) Cargo(e *entity.Entity) blocks.Inventory {
	if v := b.Ents.Cargo(e); v != nil {
		return v
	}
	return nil
}

const blastHeard = 64

func (b *Beings) Blasted(l *tick.Level, m *out.Burst, by *entity.Entity, pushed map[entity.ID]geom.Vec3) {
	told := out.Message(&m.Explosion)
	if m.Tone != nil {
		told = m
	}
	for _, p := range b.Ents.Players() {
		if p.Client == nil || between(p.Entity.Body.Pos, m.At) >= blastHeard*blastHeard || p.Entity.Dim != l.Dim.Key {
			continue
		}
		m.Knock = nil
		if v, ok := pushed[p.Entity.ID]; ok {
			m.Knock = &v
			p.Client.Send(&out.EntityImpulse{ID: int32(p.Entity.ID), Vel: v}) // since 26.4, where the explosion says nothing about it
			b.Ents.BlownBy(p, by)
		}
		p.Client.Send(told)
	}
	m.Knock = nil
}

func (b *Beings) Thunder(l *tick.Level, at geom.BlockPos, rod bool) { b.Ents.Thunder(l, at, rod) }

func (b *Beings) Shatter(e *entity.Entity, off bool) {
	gear := entities.MainHand
	if off {
		gear = entities.OffHand
	}
	b.Ents.Shatter(e, gear)
}

func (b *Beings) PlayerBehind(e *entity.Entity) entity.ID { return b.Ents.PlayerBehind(e) }

func (b *Beings) Warn(l *tick.Level, at geom.BlockPos, who *entity.Entity) (level int32, ok bool) {
	return b.Ents.Warn(l, at, who)
}

func (b *Beings) Keen(l *tick.Level) []*entity.Entity { return b.Ents.Keen(l) }

func (b *Beings) Hear(e *entity.Entity, what registry.ID, at geom.Vec3, by *entity.Entity) {
	b.Ents.Hear(e, what, at, by)
}

func (b *Beings) CreakingAt(l *tick.Level, heart geom.BlockPos) *entity.Entity {
	return b.Ents.CreakingAt(l, heart)
}
func (b *Beings) CreakingHolds(e *entity.Entity, heart geom.BlockPos, night bool) bool {
	return b.Ents.CreakingHolds(e, heart, night)
}
func (b *Beings) CreakingFalls(e *entity.Entity)      { b.Ents.CreakingFalls(e) }
func (b *Beings) CreakingBreaks(e, by *entity.Entity) { b.Ents.CreakingBreaks(e, by) }

func (b *Beings) Smashes(e *entity.Entity, may func(item.Stack) bool) bool {
	return b.Ents.Smashes(e, may)
}

func (b *Beings) Darken(l *tick.Level, at geom.BlockPos, level int32) { b.Ents.Darken(l, at, level) }
