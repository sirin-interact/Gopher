package codec

import (
	"github.com/sirin-interact/gopher/internal/app/out"
)

func addInterface(t *Table) {
	Out(t, 774, func(e *Encoder, m *out.SystemChat) {
		e.Component(m.Text)
		e.Bool(m.ActionBar)
	}, "system_chat")
	Out(t, 774, playerChat, "player_chat")
	OutOf(t, 774, title, "clear_titles", "set_titles_animation", "set_subtitle_text", "set_title_text")
	Out(t, 774, func(e *Encoder, m *out.TabHeader) {
		e.Component(m.Header)
		e.Component(m.Footer)
	}, "tab_list")
	Out(t, 774, playerInfo, "player_info_update")
	Out(t, 774, func(e *Encoder, m *out.PlayerInfoRemove) {
		e.VarInt(int32(len(m.IDs)))
		for _, id := range m.IDs {
			e.UUID(id)
		}
	}, "player_info_remove")
	Out(t, 774, bossBar, "boss_event")
	Out(t, 774, commands(commandForm{brigadier("color"), askServer}), "commands")
	Out(t, 776, commands(commandForm{brigadier("team_color"), askServer}), "commands")
	Out(t, 779, commands(commandForm{(*Encoder).argument, (*Encoder).suggestion}), "commands")
	Out(t, 774, func(e *Encoder, m *out.Suggestions) {
		e.VarInt(m.ID)
		e.VarInt(m.Start)
		e.VarInt(m.Length)
		e.VarInt(int32(len(m.List)))
		for _, s := range m.List {
			e.String(s.Text)
			e.OptComponent(s.Tip)
		}
	}, "command_suggestions")
	Out(t, 774, objective, "set_objective")
	OutOf(t, 774, score, "set_score", "reset_score")
	Out(t, 774, func(e *Encoder, m *out.ShowObjective) {
		e.VarInt(m.Slot)
		e.String(m.Name)
	}, "set_display_objective")
	Out(t, 774, team(func(e *Encoder, m *out.Team) {
		e.Component(m.Title)
		e.U8(m.Flags)
		e.VarInt(int32(m.Tags))
		e.VarInt(int32(m.Collision))
		if m.Color >= 0 {
			e.VarInt(int32(m.Color))
		} else {
			e.VarInt(resetColor)
		}
		e.Component(m.Prefix)
		e.Component(m.Suffix)
	}), "set_player_team")
	Out(t, 776, team(func(e *Encoder, m *out.Team) {
		e.Component(m.Title)
		e.Component(m.Prefix)
		e.Component(m.Suffix)
		e.VarInt(int32(m.Tags))
		e.VarInt(int32(m.Collision))
		if e.Bool(m.Color >= 0); m.Color >= 0 {
			e.VarInt(int32(m.Color))
		}
		e.U8(m.Flags)
	}), "set_player_team")
}

// playerChat starts with an index that counts per connection. The network adapter overwrites this zero.
func playerChat(e *Encoder, m *out.PlayerChat) {
	const index, noSignatures, notFiltered = 0, 0, 0
	e.VarInt(index)
	e.UUID(m.Sender)
	e.VarInt(index)
	e.Bool(false)
	e.StringMax(m.Content, 256)
	e.I64(m.Time)
	e.I64(m.Salt)
	e.VarInt(noSignatures)
	e.OptComponent(m.Shown)
	e.VarInt(notFiltered)
	e.Holder("minecraft:chat_type", m.Type)
	e.Component(m.Name)
	e.OptComponent(m.Target)
}

func title(e *Encoder, m *out.Title) {
	e.Batch()
	if m.Clear || m.Reset {
		e.Packet(0)
		e.Bool(m.Reset)
	}
	if m.Times {
		e.Packet(1)
		e.I32(m.In)
		e.I32(m.Stay)
		e.I32(m.Out)
	}
	if m.Subtitle != nil {
		e.Packet(2)
		e.Component(*m.Subtitle)
	}
	if m.Title != nil {
		e.Packet(3)
		e.Component(*m.Title)
	}
}

const (
	infoAdd int16 = iota
	infoSession
	infoMode
	infoListed
	infoLatency
	infoName
	infoOrder
	infoHat
)

// maxProperties is the most a client accepts for one profile.
const maxProperties = 16

func playerInfo(e *Encoder, m *out.PlayerInfo) {
	order := e.codec.fromWire[infoActions]
	var mask uint8
	for bit, action := range order {
		mask |= m.Mask >> action & 1 << bit
	}
	e.U8(mask)
	e.VarInt(int32(len(m.Entries)))
	for i := range m.Entries {
		p := &m.Entries[i]
		e.UUID(p.ID)
		for _, action := range order {
			if m.Mask>>action&1 == 0 {
				continue
			}
			switch action {
			case infoAdd:
				e.gameProfile(p)
			case infoSession:
				e.Bool(false)
			case infoMode:
				e.VarInt(p.Mode)
			case infoListed:
				e.Bool(p.Listed)
			case infoLatency:
				e.VarInt(p.Latency)
			case infoName:
				e.OptComponent(p.Shown)
			case infoOrder:
				e.VarInt(p.Order)
			case infoHat:
				e.Bool(p.Hat)
			}
		}
	}
}

func (e *Encoder) gameProfile(p *out.InfoEntry) {
	if len(p.Properties) > maxProperties {
		e.want("at most 16 profile properties", len(p.Properties))
		return
	}
	e.StringMax(p.Name, 16)
	e.VarInt(int32(len(p.Properties)))
	for _, x := range p.Properties {
		e.StringMax(x.Name, 64)
		e.String(x.Value)
		if e.Bool(x.Signature != ""); x.Signature != "" {
			e.StringMax(x.Signature, 1024)
		}
	}
}

func bossBar(e *Encoder, m *out.BossBar) {
	const add, progress, name, style, flags = 0, 2, 3, 4, 5
	e.UUID(m.ID)
	e.Enum(bossBarActions, m.Op)
	if m.Op == add || m.Op == name {
		e.Component(m.Title)
	}
	if m.Op == add || m.Op == progress {
		e.F32(m.Value)
	}
	if m.Op == add || m.Op == style {
		e.Enum(bossBarColors, m.Color)
		e.Enum(bossBarOverlays, m.Style)
	}
	if m.Op == add || m.Op == flags {
		e.U8(m.Flags)
	}
}

func objective(e *Encoder, m *out.Objective) {
	const remove = 1
	e.String(m.Name)
	e.U8(m.Op)
	if m.Op == remove {
		return
	}
	e.Component(m.Title)
	e.Enum(renderTypes, uint8(flag(m.Hearts)))
	e.Bool(false)
}

func score(e *Encoder, m *out.Score) {
	if m.Remove {
		e.Packet(1)
		e.String(m.Owner)
		if e.Bool(m.Objective != ""); m.Objective != "" {
			e.String(m.Objective)
		}
		return
	}
	e.Packet(0)
	e.String(m.Owner)
	e.String(m.Objective)
	e.VarInt(m.Value)
	e.OptComponent(m.Shown)
	e.Bool(false)
}

// resetColor follows the 16 colours and the 5 styles in the enum that older teams use.
const resetColor = 21

func team(look func(*Encoder, *out.Team)) func(*Encoder, *out.Team) {
	const add, change, join, leave = 0, 2, 3, 4
	return func(e *Encoder, m *out.Team) {
		e.String(m.Name)
		e.U8(m.Op)
		if m.Op == add || m.Op == change {
			look(e, m)
		}
		if m.Op == add || m.Op == join || m.Op == leave {
			e.VarInt(int32(len(m.Members)))
			for _, name := range m.Members {
				e.String(name)
			}
		}
	}
}
