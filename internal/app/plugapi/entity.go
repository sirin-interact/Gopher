package plugapi

import (
	"encoding/binary"
	"fmt"
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/session"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

func (o ops) EntityInfo(id int32) (EntityInfo, error) {
	for _, e := range o.api.parted {
		if int32(e.ID) == id {
			return o.api.infoOf(e), nil
		}
	}
	e, err := o.api.look(id)
	if err != nil {
		return EntityInfo{}, err
	}
	return o.api.infoOf(e), nil
}

func (o ops) EntityLoc(id int32) (Loc, error) {
	e, err := o.api.look(id)
	if err != nil {
		return Loc{}, err
	}
	return o.api.locOf(e), nil
}

// EntityRemove refuses players, whose sessions would go on without them.
func (o ops) EntityRemove(id int32) error {
	e, err := o.api.entity(id)
	if err != nil {
		return err
	}
	if _, ok := e.Logic.(*entities.Player); ok {
		return ErrArgument
	}
	l := o.api.game.Entities.Level(e)
	if l == nil || l.Ents.ByID(e.ID) != e {
		o.api.abort(e)
		return nil
	}
	o.api.free(e, 0)
	o.api.game.Entities.Vanish(e)
	o.api.goodbye(e)
	return nil
}

// free takes an entity off its vehicle and everything off the entity, except for what the bits of Keep say.
func (a *API) free(e *entity.Entity, keep uint32) {
	l, game := a.game.Entities.Level(e), a.game.Entities
	if l == nil {
		return
	}
	if keep>>KeepVehicle&1 == 0 {
		game.Unseat(e)
	}
	if keep>>KeepPassengers&1 == 0 {
		for _, id := range e.Riders {
			if r := l.Ents.ByID(id); r != nil {
				game.Unseat(r)
			}
		}
	}
}

// justTurns are the flags of Entity.setRotation. Nobody hears of that, and who rides on the entity looks on as before.
const justTurns = 1<<KeepPassengers | 1<<KeepVehicle | 1<<KeepView | 1<<KeepVelocityX | 1<<KeepVelocityY | 1<<KeepVelocityZ

// EntityTeleport loads the chunk an entity goes to first. In another world everything but a player becomes a new entity, so
// that nobody can go there together with a vehicle or a rider.
func (o ops) EntityTeleport(id int32, to Loc, cause string, flags uint32) (bool, error) {
	a := o.api
	if _, err := a.entity(id); err != nil {
		return false, err
	}
	l, p, r, err := a.place(to)
	if err != nil {
		return false, err
	}
	if _, _, err := a.chunk(to.W, blockAt(p).Chunk()); err != nil {
		return false, err
	}
	// Waiting for the chunk may have fired events.
	e, err := a.entity(id)
	if err != nil {
		return false, err
	}
	if flags&justTurns == justTurns && a.game.Entities.Level(e) == l && p == e.Body.Pos && a.game.Sessions.Of(e.ID) == nil {
		a.game.Entities.Look(e, r)
		return true, nil
	}
	if l := entities.LivingOf(e); l != nil && l.Dead() {
		return false, nil
	}
	from, target := a.game.Entities.Level(e), entities.Place{Level: l, Pos: p, Rot: r}
	if from != l && (len(e.Riders) > 0 && flags>>KeepPassengers&1 != 0 || e.Vehicle != 0 && flags>>KeepVehicle&1 != 0) {
		return false, nil
	}
	if s := a.game.Sessions.Of(e.ID); s != nil {
		return a.teleportPlayer(s, session.Place{Level: l, Pos: p, Rot: r, Relative: int32(flags & relativeBits)}, cause, flags), nil
	}
	if from == nil || from.Ents.ByID(e.ID) != e {
		return a.relocate(e, target), nil
	}
	defer entities.KeepFall(e)()
	vehicle := e.Vehicle
	a.free(e, flags)
	moved := a.game.Entities.Teleport(e, target, cause)
	if moved == nil {
		return false, nil
	}
	if moved != e {
		a.goodbye(e)
		if a.game.Entered != nil {
			a.game.Entered(l, moved)
		}
	}
	a.brake(moved, flags)
	if v := l.Ents.ByID(vehicle); v != nil && flags>>KeepVehicle&1 != 0 {
		a.game.Entities.Seat(moved, v)
	}
	return true, nil
}

// brake stops whoever a plugin has teleported, as far as the flags do not say that it keeps its speed.
func (a *API) brake(e *entity.Entity, flags uint32) {
	a.game.Entities.Brake(e, flags>>KeepVelocityX&1 != 0, flags>>KeepVelocityY&1 != 0, flags>>KeepVelocityZ&1 != 0)
}

// relativeBits are the parts of a teleport that clients can take as an offset.
const relativeBits = 1<<(KeepTurnVelocity+1) - 1

// teleportPlayer lets the session do the work, which ends every ride.
func (a *API) teleportPlayer(s *session.Player, to session.Place, cause string, flags uint32) bool {
	e, l := s.Body(), s.Level()
	vehicle, riders := e.Vehicle, e.Riders
	defer entities.KeepFall(e)()
	if !s.Teleport(to, cause) {
		return false
	}
	if s.Gone() {
		return true
	}
	a.brake(e, flags)
	if s.Level() == l {
		if v := l.Ents.ByID(vehicle); v != nil && flags>>KeepVehicle&1 != 0 {
			a.game.Entities.Seat(e, v)
		}
		if flags>>KeepPassengers&1 != 0 {
			for _, id := range riders {
				if r := l.Ents.ByID(id); r != nil {
					a.game.Entities.Seat(r, e)
				}
			}
		}
	}
	if screen := a.game.Screen(bodyOf(s)); flags>>KeepView&1 == 0 && screen.Window().Kind != "" {
		screen.Close(container.Teleported)
	}
	return true
}

// EntityTeleportAsync answers with a note once the chunk is there and the entity has moved or not.
func (o ops) EntityTeleportAsync(id int32, to Loc, cause string, flags uint32, token int64) error {
	done := o.api.promise(token)
	_, p, _, err := o.api.place(to)
	if err != nil {
		o.api.later(func() { done(false) })
		return err
	}
	o.api.request(to.W, blockAt(p).Chunk(), true, func(err error) {
		moved := false
		if err == nil {
			moved, err = o.EntityTeleport(id, to, cause, flags)
		}
		done(moved && err == nil)
	})
	return nil
}

func (o ops) EntityVelocity(id int32, v geom.Vec3) error {
	e, err := o.api.entity(id)
	if err != nil {
		return err
	}
	if !finite(v.X, v.Y, v.Z) {
		return ErrArgument
	}
	o.api.game.Entities.OfferVelocity(e, v)
	return nil
}

func (o ops) EntitySetName(id int32, name *text.Text, shown bool) error {
	e, err := o.api.entity(id)
	if err != nil {
		return err
	}
	if name == nil || name.Value == nil {
		e.Replace(o.api.known.name, nil)
	} else {
		e.Replace(o.api.known.name, name)
	}
	e.Set(o.api.known.nameShown, shown)
	return nil
}

func (o ops) EntityRiders(id int32) ([]int32, error) {
	e, err := o.api.entity(id)
	if err != nil {
		return nil, err
	}
	l := o.api.game.Entities.Level(e)
	var list []int32
	for _, r := range e.Riders {
		if r := l.Ents.ByID(r); r != nil {
			list = append(list, idOf(r))
		}
	}
	return list, nil
}

func (o ops) EntityEject(id int32) (bool, error) {
	e, err := o.api.entity(id)
	if err != nil {
		return false, err
	}
	l := o.api.game.Entities.Level(e)
	if len(e.Riders) == 0 || l == nil {
		return false, nil
	}
	for _, r := range e.Riders {
		if r := l.Ents.ByID(r); r != nil {
			o.api.game.Entities.Dismount(r)
		}
	}
	return len(e.Riders) == 0, nil
}

// EntityRide puts a rider on an entity or takes it off. It refuses circles and riders from other worlds.
func (o ops) EntityRide(id, rider int32, on bool) (bool, error) {
	e, err := o.api.entity(id)
	if err != nil {
		return false, err
	}
	r, err := o.api.entity(rider)
	if err != nil {
		return false, err
	}
	game := o.api.game.Entities
	if !on {
		return r.Vehicle == e.ID && game.Dismount(r), nil
	}
	return game.Ride(r, e), nil
}

// EntityItem returns what a dropped item is, or what another entity shows, such as an item frame.
func (o ops) EntityItem(id int32) (item.Stack, error) {
	e, err := o.api.entity(id)
	if err != nil {
		return item.Stack{}, err
	}
	if it, ok := e.Logic.(*entities.Item); ok {
		return it.Stack, nil
	}
	return meta[item.Stack](e, o.api.known.kinds[e.Type].item), nil
}

func (o ops) EntityEffectAdd(id, kind, ticks, amplifier int32, flags uint8) (bool, error) {
	e, err := o.api.being(id)
	if err != nil {
		return false, err
	}
	if o.api.game.Effects == nil {
		return false, ErrUnsupported
	}
	if r := o.api.data.Reg["minecraft:mob_effect"]; r == nil || kind < 0 || int(kind) >= len(r.Keys) || ticks == 0 || ticks < -1 {
		return false, ErrArgument
	}
	return o.api.game.Effects.Add(e, Effect{registry.ID(kind), ticks, amplifier, flags}), nil
}

func (o ops) EntityEffectRemove(id, kind int32) error {
	e, err := o.api.being(id)
	if err != nil {
		return err
	}
	if o.api.game.Effects == nil {
		return ErrUnsupported
	}
	o.api.game.Effects.Remove(e, registry.ID(kind))
	return nil
}

func (o ops) EntityEffects(id int32) ([]byte, error) {
	e, err := o.api.entity(id)
	if err != nil {
		return nil, err
	}
	var all []Effect
	if o.api.game.Effects != nil {
		all = o.api.game.Effects.All(e)
	}
	b := binary.LittleEndian.AppendUint32(nil, uint32(len(all)))
	for _, x := range all {
		b = binary.LittleEndian.AppendUint32(b, uint32(x.Type))
		b = binary.LittleEndian.AppendUint32(b, uint32(x.Ticks))
		b = binary.LittleEndian.AppendUint32(b, uint32(x.Amplifier))
		b = append(b, x.Flags)
	}
	return b, nil
}

func (a *API) attribute(id int32) (registry.ID, error) {
	if id < 0 || int(id) >= len(a.data.Attributes) {
		return registry.None, fmt.Errorf("%w: no attribute %d", ErrArgument, id)
	}
	return registry.ID(id), nil
}

// EntityAttribute returns nil for an attribute that the entity does not have.
func (o ops) EntityAttribute(id, attribute int32) (*AttrState, error) {
	e, err := o.api.look(id)
	if err != nil {
		return nil, err
	}
	x, err := o.api.attribute(attribute)
	if err != nil {
		return nil, err
	}
	usual, has := o.api.data.Entities[e.Type].Attributes[x]
	l := entities.LivingOf(e)
	if l == nil && has {
		return &AttrState{Base: usual, Value: usual}, nil
	}
	if l == nil || !l.Has(x) {
		return nil, nil
	}
	state, _ := readAttribute(l, x, math.MaxInt)
	return &state, nil
}

func readAttribute(l *entities.Living, x registry.ID, left int) (AttrState, bool) {
	s := AttrState{Base: l.Base(x), Value: l.Value(x)}
	complete := l.VisitModifiers(x, func(m out.Modifier, passing bool) bool {
		left -= 4 + len(m.Key) + 8 + 1 + 1 // string, amount, operation and passing
		if left < 0 {
			return false
		}
		s.Mods = append(s.Mods, AttrMod{Key: string(m.Key), Amount: m.Amount, Op: m.Op, Passing: passing})
		return true
	})
	return s, complete
}

// EntitySetAttribute gives an entity an attribute if it has none. No number is the usual base.
func (o ops) EntitySetAttribute(id, attribute int32, base float64) error {
	_, l, err := o.api.living(id)
	if err != nil {
		return err
	}
	x, err := o.api.attribute(attribute)
	if err != nil {
		return err
	}
	if math.IsInf(base, 0) {
		return ErrArgument
	}
	if l.Register(x); !math.IsNaN(base) {
		l.SetBase(x, base)
	}
	return nil
}

func (o ops) EntityPDC(id int32) (any, error) {
	e, err := o.api.look(id)
	if err != nil {
		return nil, err
	}
	if c, ok := saved(e).Compound(savedValues); ok {
		return c, nil
	}
	return nbt.NewCompound(), nil
}

func (o ops) EntitySetPDC(id int32, data any) error {
	e, err := o.api.look(id)
	if err != nil {
		return err
	}
	c, ok := data.(*nbt.Compound)
	if !ok && data != nil {
		return ErrArgument
	}
	if c.Len() == 0 {
		kept(e).Delete(savedValues)
	} else {
		kept(e).Put(savedValues, c)
	}
	return nil
}

// EntityShooter returns who threw an item or shot a projectile, as long as that is in a world.
func (o ops) EntityShooter(id int32) (int32, error) {
	e, err := o.api.entity(id)
	if err != nil {
		return nobody, err
	}
	if it, ok := e.Logic.(*entities.Item); ok {
		return idOf(o.api.byUUID(it.Thrower)), nil
	}
	if x, ok := e.Logic.(*entities.Projectile); ok {
		return idOf(o.api.byUUID(x.Owner)), nil
	}
	owner, _ := saved(e).Get("Owner")
	if id, ok := entity.ReadUUID(owner); ok {
		return idOf(o.api.byUUID(id)), nil
	}
	return nobody, nil
}

func (a *API) byUUID(id entity.UUID) *entity.Entity {
	if id == (entity.UUID{}) {
		return nil
	}
	if s := a.game.Sessions.ByID(id); s != nil {
		return s.Body()
	}
	for _, l := range *a.levels.Load() {
		if l != nil && l.Ents != nil {
			if e := l.Ents.ByUUID(id); e != nil {
				return e
			}
		}
	}
	return nil
}

func (o ops) EntityByUUID(id [16]byte) (int32, error) { return idOf(o.api.byUUID(id)), nil }

func (o ops) EntityDamage(id int32, amount float64, kind, by int32) error {
	e, err := o.api.entity(id)
	if err != nil {
		return err
	}
	culprit, err := o.api.optional(by)
	if err != nil {
		return err
	}
	types := o.api.data.Reg["minecraft:damage_type"]
	if types == nil || kind < 0 || int(kind) >= len(types.Keys) || !(amount >= 0) {
		return ErrArgument
	}
	o.api.game.Entities.Hurt(e, entities.Source{Type: registry.ID(kind), By: culprit}, float32(amount))
	return nil
}

const gearSlots = int(entities.Saddle) + 1

// EntityEquip returns what is worn, in the order of the EquipmentSlot enum of the Bukkit API.
func (o ops) EntityEquip(id int32) ([]item.Stack, error) {
	e, l, err := o.api.living(id)
	if err != nil {
		return nil, err
	}
	list := make([]item.Stack, gearSlots)
	copy(list, l.Gear[:])
	if p, ok := e.Logic.(*entities.Player); ok {
		for slot := range list {
			if at := p.EquipmentSlot(uint8(slot)); at >= 0 {
				list[slot] = p.Inventory.Get(at)
			}
		}
	}
	return list, nil
}

// EntitySetEquip leaves the chance that a mob drops it as it is when chance is below 0.
func (o ops) EntitySetEquip(id int32, slot uint8, it item.Stack, chance float32) error {
	e, _, err := o.api.living(id)
	if err != nil {
		return err
	}
	if int(slot) >= gearSlots {
		return ErrArgument
	}
	return o.setEquip(e, slot, it, chance)
}

// EntitySetGear replaces consecutive slots in equipment order. Check the
// entire range before the first change, including slots a player lacks.
func (o ops) EntitySetGear(id int32, first uint8, items []item.Stack) error {
	e, _, err := o.api.living(id)
	if err != nil {
		return err
	}
	if int(first) >= gearSlots || len(items) > gearSlots-int(first) {
		return ErrArgument
	}
	if p, ok := e.Logic.(*entities.Player); ok {
		for i := range items {
			if p.EquipmentSlot(first+uint8(i)) < 0 {
				return ErrArgument
			}
		}
	}
	for i, it := range items {
		if err := o.setEquip(e, first+uint8(i), it, -1); err != nil {
			return err
		}
	}
	return nil
}

func (o ops) setEquip(e *entity.Entity, slot uint8, it item.Stack, chance float32) error {
	if p, ok := e.Logic.(*entities.Player); ok {
		at := p.EquipmentSlot(slot)
		if at < 0 {
			return ErrArgument
		}
		p.Inventory.Set(at, it)
		return nil
	}
	o.api.game.Entities.Wear(e, slot, it)
	if _, ok := e.Logic.(*entities.Mob); ok && chance >= 0 {
		entities.SetDropChance(e, slot, chance)
	}
	return nil
}

// EntitySetModifiers replaces what changes the base of an attribute. Modifiers that stay the same keep their origin, such as
// a piece of armor.
func (o ops) EntitySetModifiers(id, attribute int32, mods []AttrMod) error {
	_, l, err := o.api.living(id)
	if err != nil {
		return err
	}
	x, err := o.api.attribute(attribute)
	if err != nil {
		return err
	}
	wanted := make([]out.Modifier, len(mods))
	for i, m := range mods {
		if !finite(m.Amount) || m.Op > lastOperation {
			return fmt.Errorf("%w: modifier %q", ErrArgument, m.Key)
		}
		wanted[i] = out.Modifier{Key: key.Key(m.Key), Amount: m.Amount, Op: m.Op}
	}
	before := l.Modifiers(x)
	for _, m := range before {
		if !slices.ContainsFunc(wanted, func(w out.Modifier) bool { return w.Key == m.Key }) {
			l.Unmodify(x, m.Key)
		}
	}
	for i, m := range wanted {
		if !slices.Contains(before, m) {
			l.Modify(x, m, mods[i].Passing)
		}
	}
	return nil
}

const lastOperation = 2
