package codec

import (
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// maxAttributes is the most a client accepts in one packet.
const maxAttributes = 128

func addEntities(t *Table) {
	Out(t, func(e *Encoder, m *out.AddEntity) {
		e.VarInt(m.ID)
		e.UUID(m.UUID)
		e.ID(entityTypes, m.Type)
		e.Vec(m.Pos)
		e.velocity(m.Vel)
		e.Angle(m.Rot.Pitch)
		e.Angle(m.Rot.Yaw)
		e.Angle(m.HeadYaw)
		e.VarInt(m.Data)
	}, "add_entity")
	Out(t, func(e *Encoder, m *out.RemoveEntities) { e.VarInts(m.IDs) }, "remove_entities")
	OutOf(t, entityMove, "move_entity_pos", "move_entity_pos_rot", "move_entity_rot")
	Out(t, func(e *Encoder, m *out.EntitySync) {
		e.VarInt(m.ID)
		e.VarInt(linearPath)
		e.Vec(m.Pos)
		e.F32(m.Rot.Yaw)
		e.F32(m.Rot.Pitch)
		e.F32(m.HeadYaw)
		e.Bool(m.OnGround)
	}, "entity_position_sync")
	Out(t, func(e *Encoder, m *out.EntityHead) {
		e.VarInt(m.ID)
		e.Angle(m.Yaw)
	}, "rotate_head")
	Out(t, func(e *Encoder, m *out.EntityVelocity) {
		e.VarInt(m.ID)
		e.velocity(m.Vel)
	}, "set_entity_motion")
	Out(t, func(e *Encoder, m *out.EntityImpulse) {
		e.VarInt(m.ID)
		e.velocity(m.Vel)
	}, "add_entity_motion")
	Out(t, entityData, "set_entity_data")
	Out(t, func(e *Encoder, m *out.EntityStatus) {
		e.I32(m.ID)
		e.I8(m.Code)
	}, "entity_event")
	Out(t, equipment, "set_equipment")
	Out(t, entityAttributes, "update_attributes")
	Out(t, func(e *Encoder, m *out.Passengers) {
		e.VarInt(m.ID)
		e.VarInts(m.Riders)
	}, "set_passengers")
	OutOf(t, animation, "animate", "swing_animation")
	Out(t, func(e *Encoder, m *out.Hurt) {
		e.VarInt(m.ID)
		e.ID(damageTypes, m.Type)
		e.VarInt(m.Cause + 1)
		e.VarInt(m.Direct + 1)
		if e.Bool(m.At != nil); m.At != nil {
			e.Vec(*m.At)
		}
	}, "damage_event")
	Out(t, func(e *Encoder, m *out.Effect) {
		e.VarInt(m.ID)
		e.ID(effects, m.Effect)
		e.VarInt(m.Amplifier)
		e.VarInt(m.Duration)
		e.U8(m.Flags)
	}, "update_mob_effect")
	Out(t, func(e *Encoder, m *out.RemoveEffect) {
		e.VarInt(m.ID)
		e.ID(effects, m.Effect)
	}, "remove_mob_effect")
	Out(t, func(e *Encoder, m *out.Pickup) {
		e.VarInt(m.Item)
		e.VarInt(m.By)
		e.VarInt(m.Count)
	}, "take_item_entity")
}

const linearPath = 0

func (e *Encoder) velocity(v geom.Vec3) { e.Velocity(v.X, v.Y, v.Z) }

func (e *Encoder) VarInts(list []int32) {
	e.VarInt(int32(len(list)))
	for _, v := range list {
		e.VarInt(v)
	}
}

func entityMove(e *Encoder, m *out.EntityMove) {
	switch {
	case m.HasPos && m.HasRot:
		e.Packet(1)
	case m.HasPos:
		e.Packet(0)
	case m.HasRot:
		e.Packet(2)
		e.VarInt(m.ID)
		e.Bool(m.OnGround)
		e.Angle(m.Rot.Yaw)
		e.Angle(m.Rot.Pitch)
		return
	default:
		return
	}
	e.VarInt(m.ID)
	e.Bool(m.OnGround) // a step count of zero shares this byte
	e.I16(m.DX)
	e.I16(m.DY)
	e.I16(m.DZ)
	if m.HasRot {
		e.Angle(m.Rot.Yaw)
		e.Angle(m.Rot.Pitch)
	}
}

func equipment(e *Encoder, m *out.Equipment) {
	if len(m.Slots) == 0 {
		e.want("at least one slot", m.Slots)
	}
	e.VarInt(m.ID)
	for i := range m.Slots {
		slot := e.Ordinal(equipmentSlots, m.Slots[i].Slot)
		if i < len(m.Slots)-1 {
			slot |= 0x80
		}
		e.U8(slot)
		e.Item(m.Slots[i].Item)
	}
}

func entityAttributes(e *Encoder, m *out.Attributes) {
	if len(m.Values) > maxAttributes {
		e.want("at most 128 attributes", len(m.Values))
		return
	}
	e.VarInt(m.ID)
	e.VarInt(int32(len(m.Values)))
	for i := range m.Values {
		a := &m.Values[i]
		e.ID(attributes, a.ID)
		e.F64(a.Base)
		e.VarInt(int32(len(a.Modifiers)))
		for _, mod := range a.Modifiers {
			e.Key(mod.Key)
			e.F64(mod.Amount)
			e.VarInt(int32(mod.Op))
		}
	}
}

const (
	swingWhack    = 1
	swingDuration = 6
)

func animation(e *Encoder, m *out.Animation) {
	switch m.Code {
	case out.SwingMain, out.SwingOff:
		e.Packet(1)
		e.VarInt(m.ID)
		e.VarInt(int32(m.Code - out.SwingMain))
		e.VarInt(swingWhack)
		e.VarInt(swingDuration)
	case out.WakeUp, out.CriticalHit, out.MagicCriticalHit:
		e.Packet(0)
		e.VarInt(m.ID)
		e.U8(m.Code - out.WakeUp)
	default:
		e.want("a known animation", m.Code)
	}
}
