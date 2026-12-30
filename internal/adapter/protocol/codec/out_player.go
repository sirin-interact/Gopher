package codec

import (
	"maps"
	"slices"

	"errors"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

const dimensionTypes = "minecraft:dimension_type"

func addPlayer(t *Table) {
	Out(t, 774, login(spawnForm{byteModes: true, seed: true}, false), "login")
	Out(t, 776, login(spawnForm{byteModes: true, seed: true}, true), "login")
	Out(t, 777, login(spawnForm{seed: true}, true), "login")
	Out(t, 779, login(spawnForm{}, true), "login")
	Out(t, 774, respawn(spawnForm{byteModes: true, seed: true}), "respawn")
	Out(t, 777, respawn(spawnForm{seed: true}), "respawn")
	Out(t, 779, respawn(spawnForm{}), "respawn")
	Out(t, 774, func(e *Encoder, m *out.Event) {
		e.U8(m.Code)
		e.F32(m.Value)
	}, "game_event")
	Out(t, 774, func(e *Encoder, m *out.Position) {
		e.VarInt(m.ID)
		e.Vec(m.Pos)
		e.Vec(m.Vel)
		e.F32(m.Rot.Yaw)
		e.F32(m.Rot.Pitch)
		e.I32(m.Relative)
	}, "player_position")
	Out(t, 774, func(e *Encoder, m *out.Abilities) {
		e.U8(m.Flags)
		e.F32(m.Fly)
		e.F32(m.Walk)
	}, "player_abilities")
	Out(t, 774, func(e *Encoder, m *out.Health) {
		e.F32(m.Health)
		e.VarInt(m.Food)
		e.F32(m.Saturation)
	}, "set_health")
	Out(t, 774, func(e *Encoder, m *out.Experience) {
		e.F32(m.Bar)
		e.VarInt(m.Level)
		e.VarInt(m.Total)
	}, "set_experience")
	Out(t, 774, func(e *Encoder, m *out.Dying) {
		e.VarInt(m.ID)
		e.Component(m.Message)
	}, "player_combat_kill")
	Out(t, 774, func(*Encoder, *out.CombatBegins) {}, "player_combat_enter")
	Out(t, 774, func(e *Encoder, m *out.CombatEnds) { e.VarInt(m.Ticks) }, "player_combat_end")
	Out(t, 774, func(e *Encoder, m *out.Difficulty) {
		e.VarInt(int32(m.Level))
		e.Bool(m.Locked)
	}, "change_difficulty")
	Out(t, 774, func(e *Encoder, m *out.ServerInfo) {
		e.Component(m.MOTD)
		if e.Bool(len(m.Icon) > 0); len(m.Icon) > 0 {
			e.Bytes(m.Icon)
		}
	}, "server_data")
	Out(t, 774, func(e *Encoder, m *out.HeldSlot) { e.VarInt(m.Slot) }, "set_held_slot")
	Out(t, 774, func(e *Encoder, m *out.Cooldown) {
		e.Key(m.Group)
		e.VarInt(m.Ticks)
	}, "cooldown")
	Out(t, 774, func(e *Encoder, m *out.VehicleMove) {
		e.Vec(m.Pos)
		e.F32(m.Rot.Yaw)
		e.F32(m.Rot.Pitch)
	}, "move_vehicle")
	Out(t, 774, func(e *Encoder, m *out.KeepAlive) { e.I64(m.ID) }, "keep_alive")
	Out(t, 774, func(e *Encoder, m *out.Pong) { e.I64(m.Time) }, "pong_response")
	Out(t, 774, payload, "custom_payload")
	OutOf(t, 774, resourcePack, "resource_pack_push", "resource_pack_pop")
	Out(t, 774, func(e *Encoder, m *out.StoreCookie) {
		if len(m.Data) > maxCookie {
			e.want("at most 5 KiB in a cookie", len(m.Data))
			return
		}
		e.Key(m.Key)
		e.Bytes(m.Data)
	}, "store_cookie")
	Out(t, 774, func(e *Encoder, m *out.AskCookie) { e.Key(m.Key) }, "cookie_request")
	Out(t, 774, func(e *Encoder, m *out.Transfer) {
		e.String(m.Host)
		e.VarInt(m.Port)
	}, "transfer")
	Out(t, 779, func(e *Encoder, m *out.Transfer) {
		const parameters = 0
		e.String(m.Host)
		e.VarInt(m.Port)
		e.VarInt(parameters)
	}, "transfer")
	Out(t, 774, func(e *Encoder, m *out.Links) {
		e.VarInt(int32(len(m.List)))
		for _, l := range m.List {
			if e.Bool(l.Title == nil); l.Title == nil {
				e.VarInt(l.Kind)
			} else {
				e.Component(*l.Title)
			}
			e.String(l.URL)
		}
	}, "server_links")
	Out(t, 774, func(e *Encoder, m *out.ReportDetails) {
		if len(m.List) > maxDetails {
			e.want("at most 32 details", len(m.List))
			return
		}
		e.VarInt(int32(len(m.List)))
		for _, d := range m.List {
			e.StringMax(d.Title, maxDetailTitle)
			e.StringMax(d.Text, maxDetail)
		}
	}, "custom_report_details")
	t.Omit(774, &out.ClearChat{})
	Out(t, 774, func(e *Encoder, m *out.Disconnect) { e.Component(m.Reason) }, "disconnect")
	Out(t, 774, func(*Encoder, *out.Reconfigure) {}, "start_configuration")
	Out(t, 774, func(e *Encoder, m *out.QueriedData) {
		e.VarInt(m.ID)
		if m.Data == nil {
			e.NBT(nil)
		} else {
			e.NBT(m.Data)
		}
	}, "tag_query")
	Out(t, 774, func(e *Encoder, m *out.TickRate) {
		e.F32(m.Rate)
		e.Bool(m.Frozen)
	}, "ticking_state")
	Out(t, 774, func(e *Encoder, m *out.TickSteps) { e.VarInt(m.Steps) }, "ticking_step")
	Out(t, 774, tags, "update_tags")
	Out(t, 774, func(e *Encoder, m *out.Camera) { e.VarInt(m.ID) }, "set_camera")
	Out(t, 774, func(e *Encoder, m *out.LookAt) {
		e.VarInt(int32(flag(m.FromEyes)))
		e.Vec(m.At)
		if e.Bool(m.Entity >= 0); m.Entity >= 0 {
			e.VarInt(m.Entity)
			e.VarInt(int32(flag(m.ToEyes)))
		}
	}, "player_look_at")
	Out(t, 774, func(e *Encoder, m *out.ChatWords) {
		e.VarInt(int32(m.Op))
		e.VarInt(int32(len(m.List)))
		for _, word := range m.List {
			e.String(word)
		}
	}, "custom_chat_completions")
	t.Omit(774, &out.PostEffects{})
	Out(t, 777, postEffects, "post_effects")
	Out(t, 774, func(e *Encoder, m *out.OpenBook) { e.VarInt(int32(flag(m.Off))) }, "open_book")
	Out(t, 774, func(e *Encoder, m *out.OpenSign) {
		e.Pos(m.Pos)
		e.VarInt(int32(flag(m.Front)))
	}, "open_sign_editor")
	OutOf(t, 774, raw)
	OutOf(t, 774, bundle, "bundle_delimiter")
}

func login(form spawnForm, online bool) func(*Encoder, *out.Login) {
	return func(e *Encoder, m *out.Login) {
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
		e.spawn(&m.Spawn, form)
		if online {
			e.Bool(m.Online)
		}
		e.Bool(m.SecureChat)
	}
}

func respawn(form spawnForm) func(*Encoder, *out.Respawn) {
	return func(e *Encoder, m *out.Respawn) {
		e.spawn(&m.Spawn, form)
		e.U8(m.Keep)
	}
}

// spawnForm tells how a version describes the world a player spawns in.
type spawnForm struct {
	byteModes bool // game modes are bytes, and none is -1 instead of 0
	seed      bool // with the seed and the flag of a debug world
}

func (e *Encoder) spawn(s *out.Spawn, form spawnForm) {
	e.ID(dimensionTypes, s.Dimension)
	e.Key(s.World)
	if form.seed {
		e.I64(s.Seed)
	}
	if form.byteModes {
		e.I8(s.Mode)
		e.I8(s.Previous)
	} else {
		e.VarInt(int32(s.Mode))
		e.VarInt(int32(s.Previous) + 1)
	}
	if form.seed {
		e.Bool(s.Debug)
	}
	e.Bool(s.Flat)
	if e.Bool(s.Death != nil); s.Death != nil {
		e.Key(s.Death.World)
		e.Pos(s.Death.Pos)
	}
	e.VarInt(s.PortalCooldown)
	e.VarInt(s.SeaLevel)
}

const (
	maxPayload     = 1 << 20
	maxDetails     = 32
	maxDetailTitle = 128
	maxDetail      = 4096
)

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
	outer := e.bundle
	e.Batch()
	e.bundle = true
	if !outer {
		e.Packet(0)
	}
	for _, item := range m.Items {
		if e.message(item); e.parts > maxBundle+1 {
			e.Fail(errors.New("more than 4096 packets in a bundle"))
			break
		}
	}
	if e.bundle = outer; !outer {
		e.Packet(0)
	}
}

// tags leaves out registries that stay on the server. A client refuses tags of a registry that it does not know.
func tags(e *Encoder, m *out.Tags) {
	var names []key.Key
	for _, name := range slices.Sorted(maps.Keys(m.Tags)) {
		if r := e.codec.data.Reg[name]; r != nil && (r.Synced || r.Values == nil) && len(m.Tags[name]) > 0 {
			names = append(names, name)
		}
	}
	e.VarInt(int32(len(names)))
	for _, name := range names {
		e.Key(name)
		e.VarInt(int32(len(m.Tags[name])))
		for _, tag := range slices.Sorted(maps.Keys(m.Tags[name])) {
			e.Key(tag)
			ids := m.Tags[name][tag]
			e.VarInt(int32(len(ids)))
			for _, id := range ids {
				e.VarInt(int32(id))
			}
		}
	}
}
