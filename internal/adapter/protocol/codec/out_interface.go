package codec

import (
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/signed"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

func addInterface(t *Table) {
	Out(t, 774, func(e *Encoder, m *out.SystemChat) {
		e.Component(m.Text)
		e.Bool(m.ActionBar)
	}, "system_chat")
	Out(t, 774, func(e *Encoder, m *out.ActionBar) { e.Component(m.Text) }, "set_action_bar_text")
	Out(t, 774, playerChat, "player_chat")
	Out(t, 774, func(e *Encoder, m *out.DisguisedChat) {
		e.Component(m.Text)
		e.chatType(m.Type, m.Name, m.Target)
	}, "disguised_chat")
	Out(t, 774, func(e *Encoder, m *out.DeleteChat) { e.signature(m.Signature) }, "delete_chat")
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
	Out(t, 774, waypoint, "waypoint")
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
	OutOf(t, 774, dialog, "clear_dialog", "show_dialog")
	Out(t, 774, statistics, "award_stats")
	t.Omit(774, &out.Rules{})
	Out(t, 775, rules, "game_rule_values")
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

// playerChat starts with an index that counts per connection. The network adapter overwrites this zero, and it writes numbers for
// the signatures that a client knows.
func playerChat(e *Encoder, m *out.PlayerChat) {
	const index, none, notFiltered = 0, 0, 0
	e.VarInt(index)
	e.UUID(m.Sender)
	if p := m.Proof; p != nil {
		e.VarInt(p.Index)
		e.Bool(true)
		e.Raw(p.Signature[:])
		e.StringMax(p.Content, maxChat)
		e.I64(p.Time)
		e.I64(p.Salt)
		e.VarInt(int32(len(p.Seen)))
		for _, s := range p.Seen {
			e.signature(s)
		}
	} else {
		e.VarInt(index)
		e.Bool(false)
		e.StringMax(m.Content, maxChat)
		e.I64(m.Time)
		e.I64(m.Salt)
		e.VarInt(none)
	}
	e.OptComponent(m.Shown)
	e.VarInt(notFiltered)
	e.chatType(m.Type, m.Name, m.Target)
}

// signature writes one that a client need not know yet.
func (e *Encoder) signature(s *signed.Signature) {
	const whole = 0
	e.VarInt(whole)
	e.Raw(s[:])
}

func (e *Encoder) chatType(kind registry.ID, name text.Text, target *text.Text) {
	const own, content = 0, 2
	if kind == registry.None {
		e.VarInt(own)
		for range 2 { // for the screen and for the narrator
			e.String("%s")
			e.VarInt(1)
			e.VarInt(content)
			e.NBT(nbt.NewCompound())
		}
	} else {
		e.Holder("minecraft:chat_type", kind)
	}
	e.Component(name)
	e.OptComponent(target)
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
				s := p.Session
				if e.Bool(s != nil); s != nil {
					e.UUID(s.ID)
					e.I64(s.Expires)
					e.Bytes(s.Key)
					e.Bytes(s.Voucher)
				}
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

func waypoint(e *Encoder, m *out.Waypoint) {
	const block, chunk, angle = 1, 2, 3
	e.VarInt(int32(m.Op))
	e.Bool(true) // an id, not a name
	e.UUID(m.ID)
	if m.Style == "" {
		e.String("minecraft:default")
	} else {
		e.Key(m.Style)
	}
	if e.Bool(m.Color >= 0); m.Color >= 0 {
		e.U8(uint8(m.Color >> 16))
		e.U8(uint8(m.Color >> 8))
		e.U8(uint8(m.Color))
	}
	e.VarInt(int32(m.Kind))
	switch m.Kind {
	case block:
		e.VarInt(m.Place.X)
		e.VarInt(m.Place.Y)
		e.VarInt(m.Place.Z)
	case chunk:
		e.VarInt(m.Place.X)
		e.VarInt(m.Place.Z)
	case angle:
		e.F32(m.Angle)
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
	e.numberFormat(m.Format)
}

// numberFormat takes the form of files, where the type is a name and a style has its parts next to it.
func (e *Encoder) numberFormat(c *nbt.Compound) {
	if e.Bool(c != nil); c == nil {
		return
	}
	kind, _ := c.String("type")
	e.Named("minecraft:number_format_type", kind)
	switch string(key.Named(kind)) {
	case "minecraft:styled":
		e.U8(uint8(nbt.CompoundKind))
		for name, v := range c.All() {
			if k, _ := nbt.KindOf(v); name != "type" {
				e.B = nbt.AppendValue(nbt.AppendHeader(e.B, k, name), v)
			}
		}
		e.U8(uint8(nbt.End))
	case "minecraft:fixed":
		value, _ := c.Get("value")
		e.Component(text.Text{Value: value})
	}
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
	e.numberFormat(m.Format)
}

func postEffects(e *Encoder, m *out.PostEffects) {
	e.VarInt(int32(len(m.List)))
	for _, name := range m.List {
		e.Key(name)
	}
}

func dialog(e *Encoder, m *out.Dialog) {
	const inline = 0
	switch {
	case m.ID != registry.None:
		e.Packet(1)
		e.Holder("minecraft:dialog", m.ID)
	case m.Body != nil:
		e.Packet(1)
		e.VarInt(inline)
		checkDialog(e, m.Body)
		e.NBT(m.Body)
	default:
		e.Packet(0)
	}
}

func rules(e *Encoder, m *out.Rules) {
	e.VarInt(int32(len(m.Values)))
	for _, r := range m.Values {
		e.String(string(r.Name))
		e.String(r.Value)
	}
}

func statistics(e *Encoder, m *out.Statistics) {
	e.VarInt(int32(len(m.Values)))
	for _, s := range m.Values {
		e.ID("minecraft:stat_type", s.Kind)
		entry := s.Entry
		if regs := e.codec.counted; uint(s.Kind) < uint(len(regs)) && regs[s.Kind] != nil {
			entry = regs[s.Kind].ClientID(entry)
		}
		e.VarInt(int32(entry))
		e.VarInt(s.Value)
	}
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
