package codec

import (
	"bytes"
	"math"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/signed"
)

const (
	maxChat       = 256
	maxSuggestion = 32500
	maxCookie     = 5120
	maxAction     = 1 << 16
	maxHashes     = 256
	maxChanged    = 128
	maxSignLine   = 384
	maxPages      = 100
	maxPage       = 1024
	maxTitle      = 32
	maxLocale     = 16
	maxData       = 32767
	maxBrand      = 3*maxData + 3 // a string with its length
	maxSigned     = 8             // arguments of a command
	maxChatKey    = 512
	maxVoucher    = 4096

	maxStructureData = 128
	farthestCorner   = 48 // blocks from a structure block
)

// The game itself reads these two, so the limit for plugin data does not apply.
const (
	brandChannel   = "minecraft:brand"
	modListChannel = "minecraft:mod_list"
)

func addServerbound(t *Table) {
	t.In(774, "accept_teleportation", func(d *Decoder) in.Message { return in.TeleportDone{ID: d.VarInt()} })
	t.In(777, "accept_teleportation", func(d *Decoder) in.Message {
		return in.TeleportDone{ID: d.VarInt(), Pos: d.Vec(), Rot: d.Rot()}
	})
	t.In(774, "move_player_pos", func(d *Decoder) in.Message {
		return moved(d, in.Move{Pos: d.anyVec(), HasPos: true})
	})
	t.In(774, "move_player_pos_rot", func(d *Decoder) in.Message {
		return moved(d, in.Move{Pos: d.anyVec(), Rot: d.anyRot(), HasPos: true, HasRot: true})
	})
	t.In(774, "move_player_rot", func(d *Decoder) in.Message {
		return moved(d, in.Move{Rot: d.anyRot(), HasRot: true})
	})
	t.In(774, "move_player_status_only", func(d *Decoder) in.Message { return moved(d, in.Move{}) })
	t.In(774, "client_tick_end", func(*Decoder) in.Message { return in.TickEnd{} })
	t.In(774, "player_loaded", func(*Decoder) in.Message { return in.Loaded{} })
	t.In(774, "player_input", func(d *Decoder) in.Message { return in.Input{Flags: d.U8()} })
	t.In(774, "move_vehicle", func(d *Decoder) in.Message {
		return in.VehicleMove{Pos: d.Vec(), Rot: d.Rot(), OnGround: d.Bool()}
	})
	t.In(774, "player_command", func(d *Decoder) in.Message {
		d.VarInt()
		return in.Command{Action: in.PlayerAction(d.Enum(playerActions)), Data: d.VarInt()}
	})
	t.In(774, "player_action", func(d *Decoder) in.Message {
		return in.Dig{Action: in.DigAction(d.Enum(digActions)), Pos: d.Pos(), Face: geom.Face(d.U8() % 6), Seq: d.VarInt()}
	})
	t.In(774, "use_item_on", func(d *Decoder) in.Message {
		return in.UseOn{Off: d.offHand(), Pos: d.Pos(), Face: geom.Face(d.Wrapped(6)),
			Cursor: [3]float32{d.Finite32(), d.Finite32(), d.Finite32()}, Inside: d.Bool(), BorderHit: d.Bool(), Seq: d.VarInt()}
	})
	t.In(774, "use_item", func(d *Decoder) in.Message {
		return in.Use{Off: d.offHand(), Seq: d.VarInt(), Rot: d.Rot()}
	})
	t.In(775, "attack", func(d *Decoder) in.Message { return in.Attack{Entity: d.VarInt()} })
	t.In(774, "interact", useEntity)
	t.In(775, "interact", func(d *Decoder) in.Message {
		m := in.Interact{Entity: d.VarInt(), Off: d.offHand()}
		m.At.X, m.At.Y, m.At.Z = d.Velocity()
		m.Sneaking = d.Bool()
		return m
	})
	t.In(774, "swing", func(d *Decoder) in.Message { return in.Swing{Off: d.offHand()} })
	t.In(777, "swing", nil)
	t.In(777, "punch", func(*Decoder) in.Message { return in.Swing{} })
	t.In(774, "set_carried_item", func(d *Decoder) in.Message { return in.HeldSlot{Slot: d.I16()} })
	t.In(774, "container_click", click)
	t.In(774, "container_close", func(d *Decoder) in.Message { return in.CloseContainer{Container: d.VarInt()} })
	t.In(774, "container_button_click", func(d *Decoder) in.Message {
		return in.ContainerButton{Container: d.VarInt(), Button: d.VarInt()}
	})
	t.In(774, "container_slot_state_changed", func(d *Decoder) in.Message {
		return in.ToggleSlot{Slot: d.VarInt(), Container: d.VarInt(), On: d.Bool()}
	})
	t.In(774, "set_creative_mode_slot", func(d *Decoder) in.Message {
		return in.CreativeSlot{Slot: d.I16(), Item: d.Untrusted()}
	})
	t.In(774, "rename_item", func(d *Decoder) in.Message { return in.Rename{Name: d.String(maxData)} })
	t.In(774, "sign_update", func(d *Decoder) in.Message {
		return in.SignText{Pos: d.Pos(), Front: d.Bool(), Lines: d.signLines()}
	})
	t.In(777, "sign_update", func(d *Decoder) in.Message {
		m := in.SignText{Pos: d.Pos(), Lines: d.signLines()}
		m.Front = d.Choice(2) == 1
		return m
	})
	t.In(774, "edit_book", func(d *Decoder) in.Message {
		m := in.BookText{Slot: d.VarInt(), Pages: make([]string, d.Count(maxPages, 1))}
		for i := range m.Pages {
			m.Pages[i] = d.String(maxPage)
		}
		if m.Signed = d.Bool(); m.Signed {
			m.Title = d.String(maxTitle)
		}
		return m
	})
	t.In(774, "set_command_block", func(d *Decoder) in.Message {
		m := in.CommandBlock{Pos: d.Pos(), Command: d.String(maxData), Mode: d.Choice(3)}
		flags := d.U8()
		m.Track, m.Conditional, m.Always = flags&1 != 0, flags&2 != 0, flags&4 != 0
		return m
	})
	t.In(774, "set_command_minecart", func(d *Decoder) in.Message {
		return in.CommandCart{Entity: d.VarInt(), Command: d.String(maxData), Track: d.Bool()}
	})
	t.In(774, "chat", func(d *Decoder) in.Message {
		m := in.Chat{Text: d.String(maxChat), Time: d.I64(), Salt: d.I64()}
		if d.Bool() {
			m.Signature = d.signature()
		}
		m.Seen = d.seen()
		return m
	})
	t.In(774, "chat_session_update", func(d *Decoder) in.Message {
		return in.ChatSession{Session: signed.Session{ID: d.UUID(), Expires: d.I64(), Key: bytes.Clone(d.Bytes(maxChatKey)), Voucher: bytes.Clone(d.Bytes(maxVoucher))}}
	})
	t.In(774, "chat_ack", func(d *Decoder) in.Message { return in.ChatSeen{Passed: d.VarInt()} })
	t.In(774, "chat_command", func(d *Decoder) in.Message { return in.RunCommand{Line: d.String(maxData)} })
	t.In(774, "chat_command_signed", func(d *Decoder) in.Message {
		m := in.RunCommand{Line: d.String(maxData), Signed: &in.Signed{Time: d.I64(), Salt: d.I64()}}
		for range d.Count(maxSigned, signed.Size+1) {
			d.String(16) // the name of the argument
			m.Signed.Signatures = append(m.Signed.Signatures, d.signature())
		}
		m.Signed.Seen = d.seen()
		return m
	})
	t.In(774, "command_suggestion", func(d *Decoder) in.Message {
		return in.Suggest{ID: d.VarInt(), Line: d.String(maxSuggestion)}
	})
	t.In(774, "client_information", func(d *Decoder) in.Message {
		return in.Settings{Locale: d.String(maxLocale), ViewDistance: d.I8(), ChatMode: d.Wrapped(3), ChatColors: d.Bool(), SkinParts: d.U8(),
			LeftHanded: d.Choice(2) == 0, Filter: d.Bool(), Listed: d.Bool(), Particles: d.Wrapped(3)}
	})
	t.In(774, "custom_payload", func(d *Decoder) in.Message {
		m := in.Payload{Channel: d.Key()}
		limit := maxData
		switch m.Channel {
		case brandChannel:
			limit = maxBrand
		case modListChannel:
			limit = math.MaxInt
		}
		if d.Remaining() > limit {
			d.Failf("%d bytes of plugin data", d.Remaining())
		}
		m.Data = append([]byte{}, d.Rest()...)
		return m
	})
	t.In(774, "keep_alive", func(d *Decoder) in.Message { return in.KeepAlive{ID: d.I64()} })
	t.In(774, "pong", func(d *Decoder) in.Message { return in.Pong{ID: d.I32()} })
	t.In(774, "ping_request", func(d *Decoder) in.Message { return in.Ping{Time: d.I64()} })
	t.In(774, "chunk_batch_received", func(d *Decoder) in.Message {
		rate := d.F32()
		if rate != rate { // the game accepts this, unlike other numbers that are not finite
			rate = 0
		}
		return in.BatchDone{ChunksPerTick: rate}
	})
	t.In(774, "player_abilities", func(d *Decoder) in.Message { return in.Abilities{Flying: d.U8()&2 != 0} })
	t.In(774, "client_command", func(d *Decoder) in.Message {
		switch d.Enum(clientCommands) {
		case 0:
			return in.Respawn{}
		case 1:
			return in.WantStats{}
		case 2:
			return in.WantRules{}
		}
		return in.Ignored{Name: "client_command"}
	})
	t.In(775, "set_game_rule", func(d *Decoder) in.Message {
		return rulesFrom(d, func() key.Key { return d.Key() })
	})
	t.In(779, "set_game_rule", func(d *Decoder) in.Message {
		return rulesFrom(d, func() key.Key { return d.codec.data.Reg[gameRules].Key(d.ID(gameRules)) })
	})
	t.In(774, "resource_pack", func(d *Decoder) in.Message {
		return in.ResourcePack{ID: d.UUID(), Status: d.Enum(packStatuses)}
	})
	t.In(774, "configuration_acknowledged", func(*Decoder) in.Message { return in.Reconfigured{} })
	t.In(774, "place_recipe", func(d *Decoder) in.Message {
		return in.Recipe{Container: d.VarInt(), Display: d.VarInt(), All: d.Bool()}
	})
	t.In(774, "select_trade", func(d *Decoder) in.Message { return in.Trade{Index: d.VarInt()} })
	t.In(774, "set_beacon", func(d *Decoder) in.Message {
		return in.Beacon{Primary: d.optEffect(), Secondary: d.optEffect()}
	})
	t.In(774, "pick_item_from_block", func(d *Decoder) in.Message { return in.PickBlock{Pos: d.Pos(), Data: d.Bool()} })
	t.In(774, "pick_item_from_entity", func(d *Decoder) in.Message { return in.PickEntity{Entity: d.VarInt(), Data: d.Bool()} })
	t.In(774, "bundle_item_selected", func(d *Decoder) in.Message { return in.BundleItem{Slot: d.VarInt(), Item: d.VarInt()} })
	t.In(774, "change_game_mode", func(d *Decoder) in.Message { return in.ChooseMode{Mode: d.Wrapped(4)} })
	t.In(774, "lock_difficulty", func(d *Decoder) in.Message { return in.LockDifficulty{On: d.Bool()} })
	t.In(774, "change_difficulty", func(d *Decoder) in.Message { return in.ChooseDifficulty{Difficulty: d.Wrapped(4)} })
	t.In(774, "teleport_to_entity", func(d *Decoder) in.Message { return in.Visit{Who: d.UUID()} })
	t.In(775, "spectate_entity", func(d *Decoder) in.Message { return in.Spectate{Entity: d.VarInt(), Named: true} })
	t.In(776, "spectate_entity", nil)
	t.In(776, "spectator_action", func(d *Decoder) in.Message {
		n := d.VarInt()
		return in.Spectate{Entity: max(n-1, 0), Named: n > 0}
	})
	t.In(774, "block_entity_tag_query", func(d *Decoder) in.Message { return in.AskBlock{ID: d.VarInt(), Pos: d.Pos()} })
	t.In(774, "entity_tag_query", func(d *Decoder) in.Message { return in.AskEntity{ID: d.VarInt(), Entity: d.VarInt()} })
	t.In(774, "set_structure_block", func(d *Decoder) in.Message {
		m := in.StructureBlock{Pos: d.Pos(), Deed: d.Choice(4), Mode: d.Choice(4), Name: d.String(maxData),
			Offset: d.near(-farthestCorner), Size: d.near(0), Mirror: d.Choice(3), Turn: d.Choice(4), Data: d.String(maxStructureData), Integrity: d.F32(), Seed: d.VarLong()}
		flags := d.U8()
		m.Beings, m.Air, m.Box, m.Strict = flags&1 == 0, flags&2 != 0, flags&4 != 0, flags&8 != 0
		return m
	})
	t.In(774, "set_jigsaw_block", func(d *Decoder) in.Message {
		return in.Jigsaw{Pos: d.Pos(), Name: d.Key(), Target: d.Key(), Pool: d.Key(), Final: d.String(maxData), Joint: d.String(maxData), Selected: d.VarInt(), Placed: d.VarInt()}
	})
	t.In(774, "jigsaw_generate", func(d *Decoder) in.Message {
		return in.JigsawGenerate{Pos: d.Pos(), Levels: d.VarInt(), Keeps: d.Bool()}
	})
	t.In(774, "set_test_block", func(d *Decoder) in.Message {
		return in.TestBlock{Pos: d.Pos(), Mode: d.Wrapped(4), Text: d.String(maxData)}
	})
	t.In(774, "cookie_response", func(d *Decoder) in.Message {
		m := in.CookieReply{Key: d.Key()}
		if d.Bool() {
			m.Data = append([]byte{}, d.Bytes(maxCookie)...)
		}
		return m
	})
	t.In(774, "custom_click_action", func(d *Decoder) in.Message {
		m := in.ClickAction{ID: d.Key()}
		n := d.Len(maxAction)
		before := d.Remaining()
		m.Data = d.NBT()
		if d.Err() == nil && before-d.Remaining() != n {
			d.Failf("the payload has %d bytes, not %d", before-d.Remaining(), n)
		}
		return m
	})
}

func moved(d *Decoder, m in.Move) in.Message {
	flags := d.U8()
	m.OnGround, m.Bumped = flags&1 != 0, flags&2 != 0
	d.move = m
	return &d.move
}

// useEntity ignores clicks without a place: clients of 1.21.11 send them right behind the same click with its place.
func useEntity(d *Decoder) in.Message {
	const click, hit, clickAt = 0, 1, 2
	m := in.Interact{Entity: d.VarInt()}
	action := d.VarInt()
	switch action {
	case click:
	case hit:
		d.Bool()
		return in.Attack{Entity: m.Entity}
	case clickAt:
		m.At.X, m.At.Y, m.At.Z = float64(d.Finite32()), float64(d.Finite32()), float64(d.Finite32())
	default:
		d.Fail(ErrOrdinal)
		return nil
	}
	m.Off, m.Sneaking = d.offHand(), d.Bool()
	if action == click {
		return in.Ignored{Name: "interact"}
	}
	return m
}

func (d *Decoder) signLines() (lines [4]string) {
	for i := range lines {
		lines[i] = d.String(maxSignLine)
	}
	return lines
}

// near reads the place of a corner of a structure.
func (d *Decoder) near(least int8) (v [3]int8) {
	for i := range v {
		v[i] = min(max(d.I8(), least), farthestCorner)
	}
	return v
}

func (d *Decoder) offHand() bool { return d.Choice(2) == 1 }

func (d *Decoder) optEffect() registry.ID {
	if d.Bool() {
		return d.ID(effects)
	}
	return registry.None
}

func (d *Decoder) signature() *signed.Signature {
	s := new(signed.Signature)
	copy(s[:], d.Take(len(s)))
	return s
}

func (d *Decoder) seen() signed.Seen {
	s := signed.Seen{Passed: d.VarInt()}
	for i, b := range d.Take((signed.Width + 7) / 8) {
		s.Shown |= uint32(b) << (8 * i)
	}
	s.Sum = d.I8()
	return s
}

func click(d *Decoder) in.Message {
	m := in.Click{Container: d.VarInt(), State: d.VarInt(), Slot: d.I16(), Button: d.I8(), Mode: in.ClickMode(d.Choice(int32(in.PickupAll) + 1))}
	if n := d.Count(maxChanged, 3); n > 0 {
		m.Changed = make(map[int16]in.Claim, n)
		for range n {
			slot := d.I16()
			m.Changed[slot] = d.claim()
		}
	}
	m.Carried = d.claim()
	return m
}

func (d *Decoder) claim() in.Claim {
	if !d.Bool() {
		return in.Claim{}
	}
	c := in.Claim{Item: d.ID(items), Count: d.VarInt()}
	if n := d.Count(maxHashes, 5); n > 0 {
		c.Added = make(map[registry.ID]int32, n)
		for range n {
			id := d.ID(componentTypes)
			c.Added[id] = d.I32()
		}
	}
	for range d.Count(maxHashes, 1) {
		c.Removed = append(c.Removed, d.ID(componentTypes))
	}
	return c
}

const (
	gameRules = "minecraft:game_rule"
	mostRules = 256
	longRule  = 64
)

func rulesFrom(d *Decoder, name func() key.Key) in.Message {
	var m in.SetRules
	for range d.Count(mostRules, 2) {
		m.Rules = append(m.Rules, in.Rule{Name: name(), Value: d.String(longRule)})
	}
	return m
}
