package codec

import (
	"github.com/sirin-interact/gopher/internal/app/out"
)

func addInterface(t *Table) {
	Out(t, func(e *Encoder, m *out.SystemChat) {
		e.Component(m.Text)
		e.Bool(m.ActionBar)
	}, "system_chat")
	Out(t, playerChat, "player_chat")
	OutOf(t, title, "clear_titles", "set_titles_animation", "set_subtitle_text", "set_title_text")
	Out(t, func(e *Encoder, m *out.TabHeader) {
		e.Component(m.Header)
		e.Component(m.Footer)
	}, "tab_list")
	Out(t, playerInfo, "player_info_update")
	Out(t, func(e *Encoder, m *out.PlayerInfoRemove) {
		e.VarInt(int32(len(m.IDs)))
		for _, id := range m.IDs {
			e.UUID(id)
		}
	}, "player_info_remove")
	Out(t, bossBar, "boss_event")
	Out(t, commands, "commands")
	Out(t, func(e *Encoder, m *out.Suggestions) {
		e.VarInt(m.ID)
		e.VarInt(m.Start)
		e.VarInt(m.Length)
		e.VarInt(int32(len(m.List)))
		for _, s := range m.List {
			e.String(s.Text)
			e.OptComponent(s.Tip)
		}
	}, "command_suggestions")
	Out(t, objective, "set_objective")
	OutOf(t, score, "set_score", "reset_score")
	Out(t, func(e *Encoder, m *out.ShowObjective) {
		e.VarInt(m.Slot)
		e.String(m.Name)
	}, "set_display_objective")
	Out(t, team, "set_player_team")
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
	infoAdd uint8 = 1 << iota
	infoSession
	infoMode
	infoListed
	infoLatency
	infoName
	infoOrder
	infoHat
)

func playerInfo(e *Encoder, m *out.PlayerInfo) {
	e.U8(m.Mask)
	e.VarInt(int32(len(m.Entries)))
	for i := range m.Entries {
		p := &m.Entries[i]
		e.UUID(p.ID)
		if m.Mask&infoAdd != 0 {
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
		if m.Mask&infoSession != 0 {
			e.Bool(false)
		}
		if m.Mask&infoMode != 0 {
			e.VarInt(p.Mode)
		}
		if m.Mask&infoListed != 0 {
			e.Bool(p.Listed)
		}
		if m.Mask&infoLatency != 0 {
			e.VarInt(p.Latency)
		}
		if m.Mask&infoName != 0 {
			e.OptComponent(p.Shown)
		}
		if m.Mask&infoOrder != 0 {
			e.VarInt(p.Order)
		}
		if m.Mask&infoHat != 0 {
			e.Bool(p.Hat)
		}
	}
}

func bossBar(e *Encoder, m *out.BossBar) {
	const add, remove, progress, name, style, properties = 0, 1, 2, 3, 4, 5
	e.UUID(m.ID)
	e.VarInt(int32(m.Op))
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
	if m.Op == add || m.Op == properties {
		e.U8(m.Flags)
	}
	if m.Op > properties {
		e.want("a boss bar operation", m.Op)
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

func team(e *Encoder, m *out.Team) {
	const add, change, join, leave = 0, 2, 3, 4
	e.String(m.Name)
	e.U8(m.Op)
	if m.Op == add || m.Op == change {
		e.Component(m.Title)
		e.Component(m.Prefix)
		e.Component(m.Suffix)
		e.VarInt(int32(m.Tags))
		e.VarInt(int32(m.Collision))
		if e.Bool(m.Color >= 0); m.Color >= 0 {
			e.VarInt(int32(m.Color))
		}
		e.U8(m.Flags)
	}
	if m.Op == add || m.Op == join || m.Op == leave {
		e.VarInt(int32(len(m.Members)))
		for _, name := range m.Members {
			e.String(name)
		}
	}
}
