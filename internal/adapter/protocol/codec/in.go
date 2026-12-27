package codec

import (
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	maxChat       = 256
	maxSuggestion = 32500
	maxCookie     = 5120
	maxAction     = 1 << 16
	maxHashes     = 256
	maxChanged    = 128
	maxSignLine   = 384
	maxLocale     = 16
	maxData       = 32767
	signature     = 256
	seenBits      = 3
)

func addServerbound(t *Table) {
	t.In("accept_teleportation", func(d *Decoder) in.Message {
		return in.TeleportDone{ID: d.VarInt(), Pos: d.Vec(), Rot: d.Rot()}
	})
	t.In("move_player_pos", func(d *Decoder) in.Message {
		return moved(d, in.Move{Pos: d.Vec(), HasPos: true})
	})
	t.In("move_player_pos_rot", func(d *Decoder) in.Message {
		return moved(d, in.Move{Pos: d.Vec(), Rot: d.Rot(), HasPos: true, HasRot: true})
	})
	t.In("move_player_rot", func(d *Decoder) in.Message {
		return moved(d, in.Move{Rot: d.Rot(), HasRot: true})
	})
	t.In("move_player_status_only", func(d *Decoder) in.Message { return moved(d, in.Move{}) })
	t.In("client_tick_end", func(*Decoder) in.Message { return in.TickEnd{} })
	t.In("player_loaded", func(*Decoder) in.Message { return in.Loaded{} })
	t.In("player_input", func(d *Decoder) in.Message { return in.Input{Flags: d.U8()} })
	t.In("move_vehicle", func(d *Decoder) in.Message {
		return in.VehicleMove{Pos: d.Vec(), Rot: d.Rot(), OnGround: d.Bool()}
	})
	t.In("player_command", func(d *Decoder) in.Message {
		d.VarInt()
		return in.Command{Action: in.PlayerAction(d.Enum(playerActions)), Data: d.VarInt()}
	})
	t.In("player_action", func(d *Decoder) in.Message {
		return in.Dig{Action: in.DigAction(d.Enum(digActions)), Pos: d.Pos(), Face: geom.Face(d.U8() % 6), Seq: d.VarInt()}
	})
	t.In("use_item_on", func(d *Decoder) in.Message {
		return in.UseOn{Off: d.offHand(), Pos: d.Pos(), Face: geom.Face(d.Wrapped(6)),
			Cursor: [3]float32{d.Finite32(), d.Finite32(), d.Finite32()}, Inside: d.Bool(), BorderHit: d.Bool(), Seq: d.VarInt()}
	})
	t.In("use_item", func(d *Decoder) in.Message {
		return in.Use{Off: d.offHand(), Seq: d.VarInt(), Rot: d.Rot()}
	})
	t.In("attack", func(d *Decoder) in.Message { return in.Attack{Entity: d.VarInt()} })
	t.In("interact", func(d *Decoder) in.Message {
		m := in.Interact{Entity: d.VarInt(), Off: d.offHand()}
		m.At.X, m.At.Y, m.At.Z = d.Velocity()
		m.Sneaking = d.Bool()
		return m
	})
	t.In("punch", func(*Decoder) in.Message { return in.Swing{} })
	t.In("set_carried_item", func(d *Decoder) in.Message { return in.HeldSlot{Slot: d.I16()} })
	t.In("container_click", click)
	t.In("container_close", func(d *Decoder) in.Message { return in.CloseContainer{Container: d.VarInt()} })
	t.In("container_button_click", func(d *Decoder) in.Message {
		return in.ContainerButton{Container: d.VarInt(), Button: d.VarInt()}
	})
	t.In("set_creative_mode_slot", func(d *Decoder) in.Message {
		return in.CreativeSlot{Slot: d.I16(), Item: d.Untrusted()}
	})
	t.In("rename_item", func(d *Decoder) in.Message { return in.Rename{Name: d.String(maxData)} })
	t.In("sign_update", func(d *Decoder) in.Message {
		m := in.SignText{Pos: d.Pos()}
		for i := range m.Lines {
			m.Lines[i] = d.String(maxSignLine)
		}
		m.Front = d.Choice(2) == 1
		return m
	})
	t.In("chat", func(d *Decoder) in.Message {
		m := in.Chat{Text: d.String(maxChat), Time: d.I64(), Salt: d.I64(), Signed: d.Bool()}
		if m.Signed {
			d.Take(signature)
		}
		d.lastSeen()
		return m
	})
	t.In("chat_command", func(d *Decoder) in.Message { return in.RunCommand{Line: d.String(maxData)} })
	t.In("chat_command_signed", func(d *Decoder) in.Message {
		m := in.RunCommand{Line: d.String(maxData)}
		d.Take(16)
		for range d.Count(8, signature+1) {
			d.String(16)
			d.Take(signature)
		}
		d.lastSeen()
		return m
	})
	t.In("command_suggestion", func(d *Decoder) in.Message {
		return in.Suggest{ID: d.VarInt(), Line: d.String(maxSuggestion)}
	})
	t.In("client_information", func(d *Decoder) in.Message {
		return in.Settings{Locale: d.String(maxLocale), ViewDistance: d.I8(), ChatMode: d.Wrapped(3), ChatColors: d.Bool(), SkinParts: d.U8(),
			LeftHanded: d.Choice(2) == 0, Filter: d.Bool(), Listed: d.Bool(), Particles: d.Wrapped(3)}
	})
	t.In("custom_payload", func(d *Decoder) in.Message {
		m := in.Payload{Channel: d.Key()}
		if d.Remaining() > maxData {
			d.Failf("%d bytes of plugin data", d.Remaining())
		}
		m.Data = append([]byte{}, d.Rest()...)
		return m
	})
	t.In("keep_alive", func(d *Decoder) in.Message { return in.KeepAlive{ID: d.I64()} })
	t.In("pong", func(d *Decoder) in.Message { return in.Pong{ID: d.I32()} })
	t.In("ping_request", func(d *Decoder) in.Message { return in.Ping{Time: d.I64()} })
	t.In("chunk_batch_received", func(d *Decoder) in.Message { return in.BatchDone{ChunksPerTick: d.F32()} })
	t.In("player_abilities", func(d *Decoder) in.Message { return in.Abilities{Flying: d.U8()&2 != 0} })
	t.In("client_command", func(d *Decoder) in.Message {
		switch d.Enum(clientCommands) {
		case 0:
			return in.Respawn{}
		case 1:
			return in.WantStats{}
		}
		return in.Ignored{Name: "client_command"}
	})
	t.In("resource_pack", func(d *Decoder) in.Message {
		return in.ResourcePack{ID: d.UUID(), Status: d.Enum(packStatuses)}
	})
	t.In("configuration_acknowledged", func(*Decoder) in.Message { return in.Reconfigured{} })
	t.In("place_recipe", func(d *Decoder) in.Message {
		return in.Recipe{Container: d.VarInt(), Display: d.VarInt(), All: d.Bool()}
	})
	t.In("select_trade", func(d *Decoder) in.Message { return in.Trade{Index: d.VarInt()} })
	t.In("set_beacon", func(d *Decoder) in.Message {
		return in.Beacon{Primary: d.optEffect(), Secondary: d.optEffect()}
	})
	t.In("pick_item_from_block", func(d *Decoder) in.Message { return in.PickBlock{Pos: d.Pos(), Data: d.Bool()} })
	t.In("pick_item_from_entity", func(d *Decoder) in.Message { return in.PickEntity{Entity: d.VarInt(), Data: d.Bool()} })
	t.In("cookie_response", func(d *Decoder) in.Message {
		m := in.CookieReply{Key: d.Key()}
		if d.Bool() {
			m.Data = append([]byte{}, d.Bytes(maxCookie)...)
		}
		return m
	})
	t.In("custom_click_action", func(d *Decoder) in.Message {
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
	return m
}

func (d *Decoder) offHand() bool { return d.Choice(2) == 1 }

func (d *Decoder) optEffect() registry.ID {
	if d.Bool() {
		return d.ID(effects)
	}
	return registry.None
}

// lastSeen skips the acknowledgement of signed messages, which this server never sends.
func (d *Decoder) lastSeen() {
	d.VarInt()
	d.Take(seenBits)
	d.I8()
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
