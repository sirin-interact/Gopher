// Package being writes down mobs that come with new land, in the form in which the game saves them in chunks.
package being

// Measured with src/measure/ani_sim.py and ani_const.py of the oracle: 42,000 animals of 19 kinds, all fields. What Sight draws is the same to the last bit for all of them,
// and for the mobs of ruins (pale_mob3.py, pale_mob4.py). Values that no seed rules are left out, such as the UUID: who reads the being gives it one.

import "github.com/sirin-interact/gopher/internal/domain/nbt"

// Numbers is a stream of random numbers.
type Numbers interface {
	Float() float32
	Double() float64
	IntN(n int32) int32
	Bool() bool
}

// Being is a mob that is being written down.
type Being struct {
	data       *nbt.Compound
	attributes *nbt.List // or nil while it has none of its own
	riders     *nbt.List // or nil
}

// New begins a mob with what all of them have in common. Put changes any of it.
func New(id string, x, y, z float64, yaw float32) *Being {
	c := nbt.NewCompound().Put("id", id).Put("Pos", nbt.NewList(nbt.Double, x, y, z)).Put("Rotation", nbt.NewList(nbt.Float, yaw, float32(0))).
		Put("Motion", nbt.NewList(nbt.Double, 0.0, 0.0, 0.0)).PutBool("OnGround", false).Put("fall_distance", 0.0).Put("Fire", int16(0)).Put("Air", int16(300)).
		PutBool("Invulnerable", false).Put("PortalCooldown", int32(0)).Put("AbsorptionAmount", float32(0)).Put("HurtTime", int16(0)).Put("DeathTime", int16(0)).
		PutBool("FallFlying", false).Put("current_impulse_context_reset_grace_time", int32(0)).Put("Brain", nbt.NewCompound().Put("memories", nbt.NewCompound())).
		PutBool("CanPickUpLoot", false).PutBool("PersistenceRequired", false).PutBool("LeftHanded", false)
	return &Being{data: c}
}

// Put gives the mob a value of NBT, in place of the one that it has under that name.
func (b *Being) Put(name string, v any) *Being {
	b.data.Put(name, v)
	return b
}

// PutBool is Put for what is true or not.
func (b *Being) PutBool(name string, v bool) *Being {
	b.data.PutBool(name, v)
	return b
}

const sightSpread = 0.11485000000000001

// Sight draws what every new mob gets: how much farther or less far than others of its kind it sees, and which hand it uses. far is how far its kind sees.
func (b *Being) Sight(r Numbers, far float64) *Being {
	more := r.Double()
	more -= r.Double()
	b.Base("minecraft:follow_range", far).Modify("minecraft:follow_range", "minecraft:random_spawn_bonus", float64(more*sightSpread), "add_multiplied_base")
	return b.PutBool("LeftHanded", r.Float() < 0.05)
}

// Base sets the value of an attribute before its modifiers.
func (b *Being) Base(attribute string, v float64) *Being {
	b.attribute(attribute).Put("base", v)
	return b
}

// Modify adds a modifier to an attribute. Its base is 0 as long as nobody sets it.
func (b *Being) Modify(attribute, id string, amount float64, operation string) *Being {
	a := b.attribute(attribute)
	l, ok := a.List("modifiers")
	if !ok {
		l = nbt.NewList(nbt.CompoundKind)
		a.Put("modifiers", l)
	}
	l.Items = append(l.Items, nbt.NewCompound().Put("id", id).Put("amount", amount).Put("operation", operation))
	return b
}

func (b *Being) attribute(id string) *nbt.Compound {
	if b.attributes == nil {
		b.attributes = nbt.NewList(nbt.CompoundKind)
		b.data.Put("attributes", b.attributes)
	}
	for _, v := range b.attributes.Items {
		if a, ok := v.(*nbt.Compound); ok {
			if name, _ := a.String("id"); name == id {
				return a
			}
		}
	}
	a := nbt.NewCompound().Put("id", id).Put("base", 0.0)
	b.attributes.Items = append(b.attributes.Items, a)
	return a
}

// Ride puts another mob onto this one. What is done to the rider later still counts.
func (b *Being) Ride(rider *Being) *Being {
	if b.riders == nil {
		b.riders = nbt.NewList(nbt.CompoundKind)
		b.data.Put("Passengers", b.riders)
	}
	b.riders.Items = append(b.riders.Items, rider.data)
	return b
}

// Tag returns the mob as it goes into a chunk. It is the being itself and not a copy.
func (b *Being) Tag() *nbt.Compound { return b.data }
