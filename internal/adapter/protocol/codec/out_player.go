package codec

import (
	"github.com/sirin-interact/gopher/internal/app/out"
)

const dimensionTypes = "minecraft:dimension_type"

func addPlayer(t *Table) {
	Out(t, login, "login")
	Out(t, func(e *Encoder, m *out.Respawn) {
		e.spawn(&m.Spawn)
		e.U8(m.Keep)
	}, "respawn")
	Out(t, func(e *Encoder, m *out.Event) {
		e.U8(m.Code)
		e.F32(m.Value)
	}, "game_event")
	Out(t, func(e *Encoder, m *out.Position) {
		e.VarInt(m.ID)
		e.Vec(m.Pos)
		e.Vec(m.Vel)
		e.F32(m.Rot.Yaw)
		e.F32(m.Rot.Pitch)
		e.I32(m.Relative)
	}, "player_position")
	Out(t, func(e *Encoder, m *out.Abilities) {
		e.U8(m.Flags)
		e.F32(m.Fly)
		e.F32(m.Walk)
	}, "player_abilities")
	Out(t, func(e *Encoder, m *out.Health) {
		e.F32(m.Health)
		e.VarInt(m.Food)
		e.F32(m.Saturation)
	}, "set_health")
	Out(t, func(e *Encoder, m *out.Experience) {
		e.F32(m.Bar)
		e.VarInt(m.Level)
		e.VarInt(m.Total)
	}, "set_experience")
	Out(t, func(e *Encoder, m *out.HeldSlot) { e.VarInt(m.Slot) }, "set_held_slot")
	Out(t, func(e *Encoder, m *out.KeepAlive) { e.I64(m.ID) }, "keep_alive")
	Out(t, func(e *Encoder, m *out.Pong) { e.I64(m.Time) }, "pong_response")
	Out(t, payload, "custom_payload")
	OutOf(t, resourcePack, "resource_pack_push", "resource_pack_pop")
	Out(t, func(e *Encoder, m *out.Disconnect) { e.Component(m.Reason) }, "disconnect")
	Out(t, func(*Encoder, *out.Reconfigure) {}, "start_configuration")
	Out(t, func(e *Encoder, m *out.OpenBook) { e.VarInt(int32(flag(m.Off))) }, "open_book")
	Out(t, func(e *Encoder, m *out.OpenSign) {
		e.Pos(m.Pos)
		e.VarInt(int32(flag(m.Front)))
	}, "open_sign_editor")
	OutOf(t, raw)
	OutOf(t, bundle, "bundle_delimiter")
}

func login(e *Encoder, m *out.Login) {
	e.I32(m.Entity)
	e.Bool(m.Hardcore)
	e.VarInt(int32(len(m.Worlds)))
	for _, w := range m.Worlds {
		e.Key(w)
	}
	e.VarInt(m.MaxPlayers)
	e.VarInt(m.View)
	e.VarInt(m.Simulation)
	e.Bool(m.ReducedDebug)
	e.Bool(m.DeathScreen)
	e.Bool(m.Crafting)
	e.spawn(&m.Spawn)
	e.Bool(m.Online)
	e.Bool(m.SecureChat)
}

func (e *Encoder) spawn(s *out.Spawn) {
	e.ID(dimensionTypes, s.Dimension)
	e.Key(s.World)
	e.VarInt(int32(s.Mode))
	e.VarInt(int32(s.Previous) + 1)
	e.Bool(s.Flat)
	if e.Bool(s.Death != nil); s.Death != nil {
		e.Key(s.Death.World)
		e.Pos(s.Death.Pos)
	}
	e.VarInt(s.PortalCooldown)
	e.VarInt(s.SeaLevel)
}

const maxPayload = 1 << 20

func payload(e *Encoder, m *out.Payload) {
	if len(m.Data) > maxPayload {
		e.want("at most 1 MiB of plugin data", len(m.Data))
		return
	}
	e.Key(m.Channel)
	e.Raw(m.Data)
}

func resourcePack(e *Encoder, m *out.Pack) {
	if m.URL == "" {
		e.Packet(1)
		one := m.ID != [16]byte{}
		if e.Bool(one); one {
			e.UUID(m.ID)
		}
		return
	}
	e.Packet(0)
	e.UUID(m.ID)
	e.String(m.URL)
	e.StringMax(m.SHA1, 40)
	e.Bool(m.Required)
	e.OptComponent(m.Prompt)
}

func raw(e *Encoder, m *out.Raw) {
	e.begin()
	e.Raw(m.Data)
}

// maxBundle is the most packets a client accepts between two delimiters.
const maxBundle = 4096

func bundle(e *Encoder, m *out.Bundle) {
	if len(m.Items) > maxBundle {
		e.want("at most 4096 messages in a bundle", len(m.Items))
		return
	}
	outer := e.bundle
	e.Batch()
	e.bundle = true
	if !outer {
		e.Packet(0)
	}
	for _, item := range m.Items {
		e.message(item)
	}
	if e.bundle = outer; !outer {
		e.Packet(0)
	}
}
