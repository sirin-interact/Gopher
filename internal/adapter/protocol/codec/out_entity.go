package codec

import (
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// maxAttributes is the most a client accepts in one packet.
const maxAttributes = 128

func addEntities(t *Table) {
	Out(t, 774, func(e *Encoder, m *out.AddEntity) {
		e.VarInt(m.ID)
		e.UUID(m.UUID)
		e.ID(entityTypes, m.Type)
		e.Vec(m.Pos)
		e.velocity(m.Vel)
		e.Angle(m.Rot.Pitch)
		e.Angle(m.Rot.Yaw)
		e.Angle(m.HeadYaw)
		data := m.Data
		if m.Type == e.codec.fallingBlock {
			data = int32(e.codec.data.ClientState(registry.State(data)))
		}
		e.VarInt(data)
	}, "add_entity")
	Out(t, 774, func(e *Encoder, m *out.RemoveEntities) { e.VarInts(m.IDs) }, "remove_entities")
	OutOf(t, 774, entityMove, "move_entity_pos", "move_entity_pos_rot", "move_entity_rot")
	OutOf(t, 777, entityPath, "move_entity_pos", "move_entity_pos_rot", "move_entity_rot")
	Out(t, 774, func(e *Encoder, m *out.EntitySync) {
		e.VarInt(m.ID)
		e.Vec(m.Pos)
		e.Vec(m.Vel)
		e.F32(m.Rot.Yaw)
		e.F32(m.Rot.Pitch)
		e.Bool(m.OnGround)
	}, "entity_position_sync")
	Out(t, 777, func(e *Encoder, m *out.EntitySync) {
		e.path(m)
		e.Bool(m.OnGround)
	}, "entity_position_sync")
	Out(t, 779, func(e *Encoder, m *out.EntitySync) {
		e.path(m)
		e.F32(m.HeadYaw)
		e.Bool(m.OnGround)
	}, "entity_position_sync")
	Out(t, 774, func(e *Encoder, m *out.EntityHead) {
		e.VarInt(m.ID)
		e.Angle(m.Yaw)
	}, "rotate_head")
	Out(t, 774, func(e *Encoder, m *out.EntityVelocity) {
		e.VarInt(m.ID)
		e.velocity(m.Vel)
	}, "set_entity_motion")
	Out(t, 774, func(e *Encoder, m *out.CartPath) {
		e.VarInt(m.ID)
		e.VarInt(int32(len(m.Steps)))
		for i := range m.Steps {
			s := &m.Steps[i]
			e.Vec(s.Pos)
			e.Vec(s.Vel)
			e.Angle(s.Rot.Yaw)
			e.Angle(s.Rot.Pitch)
			e.F32(s.Weight)
		}
	}, "move_minecart_along_track")
	t.Omit(774, &out.EntityImpulse{})
	Out(t, 779, func(e *Encoder, m *out.EntityImpulse) {
		e.VarInt(m.ID)
		e.velocity(m.Vel)
	}, "add_entity_motion")
	Out(t, 774, entityData, "set_entity_data")
	Out(t, 774, func(e *Encoder, m *out.EntityStatus) {
		e.I32(m.ID)
		e.I8(m.Code.Number)
	}, "entity_event")
	Out(t, 774, equipment, "set_equipment")
	Out(t, 774, entityAttributes, "update_attributes")
	Out(t, 774, func(e *Encoder, m *out.Passengers) {
		e.VarInt(m.ID)
		e.VarInts(m.Riders)
	}, "set_passengers")
	Out(t, 774, func(e *Encoder, m *out.Leash) {
		e.I32(m.ID)
		e.I32(m.Holder)
	}, "set_entity_link")
	Out(t, 774, func(e *Encoder, m *out.Animation) {
		e.VarInt(m.ID)
		e.U8(e.Ordinal(animations, m.Code))
	}, "animate")
	OutOf(t, 777, animation, "animate", "swing_animation")
	Out(t, 774, func(e *Encoder, m *out.ArmSwing) {
		code := out.SwingMain
		if m.Off {
			code = out.SwingOff
		}
		e.VarInt(m.ID)
		e.U8(e.Ordinal(animations, code))
	}, "animate")
	Out(t, 777, func(e *Encoder, m *out.ArmSwing) {
		if m.Kind > swingStab {
			e.want("a kind of swing", m.Kind)
			return
		}
		e.VarInt(m.ID)
		hand := int32(0)
		if m.Off {
			hand = 1
		}
		e.VarInt(hand)
		e.VarInt(int32(m.Kind))
		e.VarInt(m.Ticks)
	}, "swing_animation")
	Out(t, 774, func(e *Encoder, m *out.Hurt) {
		e.VarInt(m.ID)
		e.ID(damageTypes, m.Type)
		e.VarInt(m.Cause + 1)
		e.VarInt(m.Direct + 1)
		if e.Bool(m.At != nil); m.At != nil {
			e.Vec(*m.At)
		}
	}, "damage_event")
	Out(t, 774, func(e *Encoder, m *out.HurtTilt) {
		e.VarInt(m.ID)
		e.F32(m.Yaw)
	}, "hurt_animation")
	Out(t, 774, func(e *Encoder, m *out.Effect) {
		e.VarInt(m.ID)
		e.ID(effects, m.Effect)
		e.VarInt(m.Amplifier)
		e.VarInt(m.Duration)
		e.U8(m.Flags)
	}, "update_mob_effect")
	Out(t, 774, func(e *Encoder, m *out.RemoveEffect) {
		e.VarInt(m.ID)
		e.ID(effects, m.Effect)
	}, "remove_mob_effect")
	Out(t, 774, func(e *Encoder, m *out.Pickup) {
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

// path writes a sync up to the rotation. This server uses no other kind of path.
func (e *Encoder) path(m *out.EntitySync) {
	e.VarInt(m.ID)
	e.VarInt(linearPath)
	e.Vec(m.Pos)
	e.F32(m.Rot.Yaw)
	e.F32(m.Rot.Pitch)
}

func entityMove(e *Encoder, m *out.EntityMove) {
	switch {
	case m.HasPos && m.HasRot:
		e.Packet(1)
	case m.HasPos:
		e.Packet(0)
	case m.HasRot:
		e.Packet(2)
	default:
		return
	}
	e.VarInt(m.ID)
	if m.HasPos {
		e.I16(m.DX)
		e.I16(m.DY)
		e.I16(m.DZ)
	}
	if m.HasRot {
		e.Angle(m.Rot.Yaw)
		e.Angle(m.Rot.Pitch)
	}
	e.Bool(m.OnGround)
}

func entityPath(e *Encoder, m *out.EntityMove) {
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
		e.Shown(m.Slots[i].Item)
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
	swingStab     = 2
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
	default:
		e.Packet(0)
		e.VarInt(m.ID)
		e.U8(e.Ordinal(animations, m.Code))
	}
}
