package main

import (
	"encoding/binary"
	"encoding/hex"
	"hash/crc32"
	"math"
	"math/rand/v2"
	"reflect"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/codec"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
	"github.com/sirin-interact/gopher/tools/bots/capture"
	"github.com/sirin-interact/gopher/tools/bots/layout"
	"github.com/sirin-interact/gopher/tools/bots/mini"
)

type fields = map[string]any

// hot makes the messages behind most of the traffic, and those whose packet differs between versions, each with what the client should see.
type hot struct {
	*rand.Rand
	d *registry.Data
}

func (h hot) since(protocol int32) bool { return h.d.Version.Protocol >= protocol }

func (h hot) angle() float32         { return float32(h.IntN(1440)-720) / 2 }
func (h hot) coordinate() float64    { return float64(h.IntN(60_000_000)-30_000_000) + h.Float64() }
func (h hot) delta() int16           { return int16(h.Uint32()) }
func (h hot) state() registry.State  { return registry.State(h.IntN(len(h.d.States))) }
func (h hot) id() int32              { return int32(h.Uint32() >> h.IntN(31) >> 1) }
func (h hot) yes() bool              { return h.IntN(2) == 0 }
func (h hot) between(a, b int) int32 { return int32(a + h.IntN(b-a)) }
func (h hot) place() geom.Vec3 {
	return geom.Vec3{X: h.coordinate(), Y: h.coordinate() / 1e4, Z: h.coordinate()}
}
func (h hot) blockPos() geom.BlockPos {
	return geom.BlockPos{X: h.between(-3e7, 3e7), Y: h.between(-2048, 2048), Z: h.between(-3e7, 3e7)}
}

// step is how the client keeps an angle: 256 steps make a full turn.
func step(angle float32) float64 { return float64(int8(int32(math.Floor(float64(angle) * 256 / 360)))) }

func xyz(x, y, z float64) fields { return fields{"x": x, "y": y, "z": z} }
func at(v geom.Vec3) fields      { return xyz(v.X, v.Y, v.Z) }

type kind struct {
	packet string
	sample func() (out.Message, fields)
}

func (h hot) kinds() []kind {
	return append([]kind{
		{"move_entity_pos", func() (out.Message, fields) {
			m := out.EntityMove{ID: h.id(), DX: h.delta(), DY: h.delta(), DZ: h.delta(), HasPos: true, OnGround: h.yes()}
			return &m, h.moved(&m)
		}},
		{"move_entity_pos_rot", func() (out.Message, fields) {
			m := out.EntityMove{ID: h.id(), DX: h.delta(), DY: h.delta(), DZ: h.delta(), HasPos: true, HasRot: true, OnGround: h.yes(),
				Rot: geom.Rot{Yaw: h.angle(), Pitch: h.angle()}}
			return &m, h.moved(&m)
		}},
		{"move_entity_rot", func() (out.Message, fields) {
			m := out.EntityMove{ID: h.id(), HasRot: true, OnGround: h.yes(), Rot: geom.Rot{Yaw: h.angle(), Pitch: h.angle()}}
			return &m, h.moved(&m)
		}},
		{"rotate_head", func() (out.Message, fields) {
			m := out.EntityHead{ID: h.id(), Yaw: h.angle()}
			return &m, fields{"entityId": float64(m.ID), "yHeadRot": step(m.Yaw)}
		}},
		{"entity_position_sync", func() (out.Message, fields) {
			m := out.EntitySync{ID: h.id(), Pos: h.place(), Vel: h.place(), Rot: geom.Rot{Yaw: h.angle(), Pitch: h.angle()}, HeadYaw: h.angle(), OnGround: h.yes()}
			want := fields{"yRot": float64(m.Rot.Yaw), "xRot": float64(m.Rot.Pitch)}
			if !h.since(777) {
				want["position"], want["deltaMovement"] = at(m.Pos), at(m.Vel)
				return &m, fields{"id": float64(m.ID), "values": want, "onGround": m.OnGround}
			}
			want["id"], want["position"], want["onGround"] = float64(m.ID), fields{"endPosition": at(m.Pos)}, m.OnGround
			if h.since(779) {
				want["yHeadRot"] = float64(m.HeadYaw)
			}
			return &m, want
		}},
		{"set_entity_motion", func() (out.Message, fields) {
			m := out.EntityVelocity{ID: h.id(), Vel: geom.Vec3{X: h.Float64()*8 - 4, Y: h.Float64()*8 - 4, Z: h.Float64()*8 - 4}}
			return &m, fields{"id": float64(m.ID), "movement": at(m.Vel)}
		}},
		{"block_update", func() (out.Message, fields) {
			m := out.BlockChange{Pos: h.blockPos(), State: h.state()}
			return &m, fields{"pos": xyz(float64(m.Pos.X), float64(m.Pos.Y), float64(m.Pos.Z)), "blockState": float64(m.State)}
		}},
		{"section_blocks_update", func() (out.Message, fields) {
			m := out.SectionChange{X: h.between(-1e6, 1e6), Y: h.between(-128, 128), Z: h.between(-1e6, 1e6)}
			positions, states := []any{}, []any{}
			for range 2 + h.IntN(30) {
				c := out.Cell{Index: uint16(h.IntN(4096)), State: h.state()}
				m.Cells = append(m.Cells, c)
				positions, states = append(positions, float64(c.Index)), append(states, float64(c.State))
			}
			return &m, fields{"sectionPos": xyz(float64(m.X), float64(m.Y), float64(m.Z)), "positions": positions, "states": states}
		}},
		{"block_changed_ack", func() (out.Message, fields) {
			m := out.BlockAck{Seq: h.id()}
			return &m, fields{"sequence": float64(m.Seq)}
		}},
		{"keep_alive", func() (out.Message, fields) {
			m := out.KeepAlive{ID: int64(h.Uint64() >> 11)}
			return &m, fields{"id": float64(m.ID)}
		}},
		{"remove_entities", func() (out.Message, fields) {
			m, ids := out.RemoveEntities{}, []any{}
			for range 1 + h.IntN(5) {
				id := h.id()
				m.IDs, ids = append(m.IDs, id), append(ids, float64(id))
			}
			return &m, fields{"entityIds": ids}
		}},
	}, append(append(h.changing(), h.away()...), h.asked()...)...)
}

// asked lists what plugins and commands ask a client to do.
func (h hot) asked() []kind {
	list := []kind{
		{"player_look_at", func() (out.Message, fields) {
			m := out.LookAt{At: h.place(), Entity: -1}
			return &m, fields{"x": m.At.X, "y": m.At.Y, "z": m.At.Z, "atEntity": false, "entity": 0.0, "fromAnchor": "FEET", "toAnchor": nil}
		}},
		{"custom_chat_completions", func() (out.Message, fields) {
			n := h.IntN(3)
			return &out.ChatWords{Op: uint8(n), List: []string{"hi"}}, fields{"action": [...]string{"ADD", "REMOVE", "SET"}[n], "entries": []any{"hi"}}
		}},
	}
	if h.since(777) {
		list = append(list, kind{"post_effects", func() (out.Message, fields) {
			return &out.PostEffects{List: []key.Key{"minecraft:invert"}}, fields{"postEffects": []any{"minecraft:invert"}}
		}})
	}
	return list
}

// away lists what a client is told about other servers and about this one, in the game and while it is being configured.
func (h hot) away() []kind {
	return []kind{
		{"store_cookie", func() (out.Message, fields) {
			return &out.StoreCookie{Key: "a:b", Data: []byte{1, 2}}, fields{"key": "a:b", "payload": []any{1.0, 2.0}}
		}},
		{"cookie_request", func() (out.Message, fields) { return &out.AskCookie{Key: "a:b"}, fields{"key": "a:b"} }},
		{"transfer", func() (out.Message, fields) {
			m := out.Transfer{Host: "next.example", Port: h.between(1, 65536)}
			want := fields{"host": m.Host, "port": float64(m.Port)}
			if h.since(779) {
				want["properties"] = fields{}
			}
			return &m, want
		}},
		{"server_links", func() (out.Message, fields) {
			title := text.Plain("Rules")
			return &out.Links{List: []out.Link{{Kind: 6, URL: "https://a.example"}, {Title: &title, URL: "https://b.example"}}},
				fields{"links": []any{fields{"link": "https://a.example", "type": "Left"}, fields{"link": "https://b.example", "type": "Right"}}}
		}},
		{"custom_report_details", func() (out.Message, fields) {
			return &out.ReportDetails{List: []out.Detail{{Title: "Door", Text: "front"}}}, fields{"details": fields{"Door": "front"}}
		}},
	}
}

func (h hot) moved(m *out.EntityMove) fields {
	want := fields{"entityId": float64(m.ID), "onGround": m.OnGround, "hasPos": m.HasPos, "hasRot": m.HasRot, "yRot": 0.0, "xRot": 0.0}
	path := want
	if h.since(777) {
		path = fields{}
		want["delta"] = path
	}
	path["xa"], path["ya"], path["za"] = float64(m.DX), float64(m.DY), float64(m.DZ)
	if m.HasRot {
		want["yRot"], want["xRot"] = step(m.Rot.Yaw), step(m.Rot.Pitch)
	}
	return want
}

// changing lists the messages whose packets have other fields or numbers in older versions.
func (h hot) changing() []kind {
	const smoke, boom, flash = "minecraft:large_smoke", "minecraft:entity.generic.explode", "minecraft:explosion"
	d := h.d
	swing := kind{"swing_animation", func() (out.Message, fields) {
		m := out.Animation{ID: h.id(), Code: out.SwingMain + uint8(h.IntN(2))}
		return &m, fields{"entityId": float64(m.ID), "hand": [...]string{"MAIN_HAND", "OFF_HAND"}[m.Code], "animation": fields{"type": "WHACK", "duration": 6.0}}
	}}
	codes := [...]float64{0, 0, 0, 1, 2}
	if !h.since(777) {
		codes = [...]float64{0, 3, 2, 4, 5}
		swing = kind{"animate", func() (out.Message, fields) {
			m := out.Animation{ID: h.id(), Code: out.SwingMain + uint8(h.IntN(2))}
			return &m, fields{"id": float64(m.ID), "action": codes[m.Code]}
		}}
	}
	return []kind{
		swing,
		{"animate", func() (out.Message, fields) {
			m := out.Animation{ID: h.id(), Code: out.WakeUp + uint8(h.IntN(3))}
			return &m, fields{"id": float64(m.ID), "action": codes[m.Code]}
		}},
		{"login", func() (out.Message, fields) {
			m := out.Login{Entity: h.id(), Hardcore: h.yes(), Worlds: []key.Key{"a:b"}, MaxPlayers: h.id(), View: h.id(), Simulation: h.id(),
				ReducedDebug: h.yes(), DeathScreen: h.yes(), Crafting: h.yes(), Online: h.yes(), SecureChat: h.yes()}
			want := fields{"playerId": float64(m.Entity), "hardcore": m.Hardcore, "levels": []any{"a:b"}, "maxPlayers": float64(m.MaxPlayers),
				"chunkRadius": float64(m.View), "simulationDistance": float64(m.Simulation), "reducedDebugInfo": m.ReducedDebug,
				"showDeathScreen": m.DeathScreen, "doLimitedCrafting": m.Crafting, "enforcesSecureChat": m.SecureChat, "commonPlayerSpawnInfo": h.spawn(&m.Spawn)}
			if h.since(776) {
				want["onlineMode"] = m.Online
			}
			return &m, want
		}},
		{"respawn", func() (out.Message, fields) {
			m := out.Respawn{Keep: uint8(h.IntN(4))}
			return &m, fields{"commonPlayerSpawnInfo": h.spawn(&m.Spawn), "dataToKeep": float64(m.Keep)}
		}},
		{"set_time", func() (out.Message, fields) {
			ticks, runs := h.id(), h.IntN(2)
			m := out.Time{Game: int64(h.id()), Clocks: []out.Clock{{ID: d.ID("minecraft:world_clock", "minecraft:overworld"), Ticks: int64(ticks), Rate: float32(runs)}}}
			if !h.since(775) {
				return &m, fields{"gameTime": float64(m.Game), "dayTime": float64(ticks), "tickDayTime": runs == 1}
			}
			return &m, fields{"gameTime": float64(m.Game),
				"clockUpdates": fields{"minecraft:overworld": fields{"totalTicks": float64(ticks), "partialTick": 0.0, "rate": float64(runs)}}}
		}},
		{"level_particles", func() (out.Message, fields) {
			m := out.Particles{Type: d.ID("minecraft:particle_type", smoke), Force: h.yes(), Always: h.yes(), At: h.place(), Spread: [3]float32{1, 2, 3},
				Speed: float32(h.IntN(8)) / 4, Count: h.id()}
			want := fields{"particle": smoke, "overrideLimiter": m.Force, "alwaysShow": m.Always, "x": m.At.X, "y": m.At.Y, "z": m.At.Z,
				"xDist": 1.0, "yDist": 2.0, "zDist": 3.0, "count": float64(m.Count)}
			if !h.since(777) {
				want["maxSpeed"] = float64(m.Speed)
				return &m, want
			}
			want["xMaxSpeed"], want["yMaxSpeed"], want["zMaxSpeed"] = float64(m.Speed), float64(m.Speed), float64(m.Speed)
			want["randomizationType"] = "DEFAULT"
			return &m, want
		}},
		{"explode", func() (out.Message, fields) {
			push := h.place()
			m := out.Explosion{At: h.place(), Radius: float32(h.IntN(20)) / 4, Blocks: h.id(), Knock: &push,
				Particle: d.ID("minecraft:particle_type", flash), Sound: d.ID("minecraft:sound_event", boom)}
			want := fields{"center": at(m.At), "radius": float64(m.Radius), "blockCount": float64(m.Blocks), "explosionParticle": flash, "explosionSound": boom,
				"blockParticles": fields{"items": []any{}, "selector": nil, "totalWeight": 0.0}}
			if !h.since(779) {
				want["playerKnockback"] = at(push)
				if h.since(777) {
					want["playSound"] = true
				}
			}
			return &m, want
		}},
		{"set_player_team", func() (out.Message, fields) {
			m := out.Team{Name: "red", Title: text.Plain("Red"), Prefix: text.Plain("["), Suffix: text.Plain("]"), Flags: uint8(h.IntN(4)),
				Tags: uint8(h.IntN(4)), Collision: uint8(h.IntN(4)), Color: int8(h.IntN(3)) - 1, Members: []string{"Steve"}}
			color, tags := [...]any{nil, "BLACK", "DARK_BLUE"}[m.Color+1], "nameTagVisibility"
			if !h.since(776) {
				tags = "nametagVisibility"
				if color == nil {
					color = "RESET"
				}
			}
			return &m, fields{"method": 0.0, "name": "red", "players": []any{"Steve"}, "parameters": fields{"displayName": "Red", "playerPrefix": "[", "playerSuffix": "]",
				"options": float64(m.Flags), tags: [...]string{"ALWAYS", "NEVER", "HIDE_FOR_OTHER_TEAMS", "HIDE_FOR_OWN_TEAM"}[m.Tags],
				"collisionRule": [...]string{"ALWAYS", "NEVER", "PUSH_OTHER_TEAMS", "PUSH_OWN_TEAM"}[m.Collision], "color": color}}
		}},
	}
}

func (h hot) spawn(s *out.Spawn) fields {
	modes := [...]any{nil, "SURVIVAL", "CREATIVE", "ADVENTURE", "SPECTATOR"}
	*s = out.Spawn{Dimension: h.d.ID("minecraft:dimension_type", "minecraft:the_end"), World: "a:b", Seed: int64(h.id()), Mode: int8(h.IntN(4)),
		Previous: int8(h.IntN(5)) - 1, Debug: h.yes(), Flat: h.yes(), PortalCooldown: h.id(), SeaLevel: h.between(-64, 320)}
	want := fields{"dimensionType": "minecraft:the_end", "dimension": "a:b", "gameType": modes[s.Mode+1], "previousGameType": modes[s.Previous+1],
		"isFlat": s.Flat, "lastDeathLocation": nil, "portalCooldown": float64(s.PortalCooldown), "seaLevel": float64(s.SeaLevel)}
	if !h.since(779) {
		want["seed"], want["isDebug"] = float64(s.Seed), s.Debug
	}
	return want
}

// tolerance covers velocities, which travel with 15 bits for each axis.
const tolerance = 4.0 / 16383

func same(got, want any) bool {
	switch want := want.(type) {
	case fields:
		got, ok := got.(fields)
		if !ok || len(got) != len(want) {
			return false
		}
		for name, v := range want {
			if !same(got[name], v) {
				return false
			}
		}
		return true
	case []any:
		got, ok := got.([]any)
		if !ok || len(got) != len(want) {
			return false
		}
		for i := range want {
			if !same(got[i], want[i]) {
				return false
			}
		}
		return true
	case float64:
		got, ok := got.(float64)
		return ok && math.Abs(got-want) <= tolerance
	}
	return got == want
}

func TestMessages(t *testing.T) {
	eachVersion(t, func(t *testing.T, g game, d *registry.Data) {
		c, err := mini.NewCodec(d)
		if err != nil {
			t.Fatal(err)
		}
		type sent struct {
			name string
			want fields
		}
		var all []sent
		results := record(t, g, d.Version.Protocol, func(w *capture.Writer) {
			configure(t, d, true, w)
			check := botCheck(t, d)
			for _, k := range (hot{rand.New(rand.NewPCG(1, 2)), d}).kinds() {
				for range 300 {
					m, want := k.sample()
					b, err := c.Append(nil, m)
					if err != nil {
						t.Fatal(err)
					}
					for p := range wire.Packets(b) {
						check(p)
						w.Record("play", true, p)
					}
					all = append(all, sent{"minecraft:" + k.packet, want})
				}
			}
		})
		if err := summarize(t.Output(), "messages", results); err != nil {
			t.Error(err)
		}
		results = results[len(results)-len(all):]
		for i, m := range all {
			if r := results[i]; r.Packet != m.name || !same(r.Value, m.want) {
				t.Fatalf("sent %s %v, the client reads %s %v", m.name, m.want, r.Packet, r.Value)
			}
		}
	})
}

// botCheck shows packets to the bots as well.
func botCheck(t *testing.T, d *registry.Data) func(packet []byte) {
	version, err := layout.Bind(d)
	if err != nil {
		t.Fatal(err)
	}
	reader := version.NewReader()
	for name, r := range d.Reg {
		if r.Synced {
			reader.Learn(name, len(r.Keys))
		}
	}
	return func(packet []byte) {
		id, err := reader.Check(layout.Play, packet)
		if err != nil {
			t.Errorf("the bots refuse a packet: %v", err)
		} else if version.Name(layout.Play, id) == "level_chunk_with_light" {
			reader.Take(8)
			if _, err := reader.ReadChunk(layout.Dimension{MinY: bottom, Sections: sections}); err != nil {
				t.Errorf("the bots refuse the chunk: %v", err)
			}
		}
	}
}

// scatter fills cells with n different values below limit.
func scatter(r *rand.Rand, cells []uint16, n, limit int) {
	palette := make([]uint16, n)
	for i := range palette {
		palette[i] = uint16(r.IntN(limit))
	}
	for i := range cells {
		cells[i] = palette[r.IntN(n)]
	}
}

func checksum(cells []uint16) uint32 {
	b := make([]byte, 0, 2*len(cells))
	for _, c := range cells {
		b = binary.BigEndian.AppendUint16(b, c)
	}
	return crc32.ChecksumIEEE(b)
}

// Extent of the worlds in the tests.
const bottom, sections = -64, 24

func TestChunkSections(t *testing.T) {
	eachVersion(t, func(t *testing.T, g game, d *registry.Data) {
		c, err := mini.NewCodec(d)
		if err != nil {
			t.Fatal(err)
		}
		arena, err := offheap.New[world.Class, world.Ref](256<<20, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer arena.Close()
		states, err := world.NewStates(d)
		if err != nil {
			t.Fatal(err)
		}
		dim := &world.Dimension{Key: "minecraft:overworld", Type: d.ID("minecraft:dimension_type", "minecraft:overworld"), MinY: bottom, Sections: sections, SkyLight: true}
		if err := dim.Bind(arena, states); err != nil {
			t.Fatal(err)
		}
		climates := len(d.Reg["minecraft:worldgen/biome"].Keys)
		r := rand.New(rand.NewPCG(3, 4))
		blockKinds, biomeKinds := []int{1, 2, 4, 5, 16, 17, 100, 256, 257, 1000}, []int{1, 2, 3, 5, 16, 30, climates}
		var want []section
		results := record(t, g, d.Version.Protocol, func(w *capture.Writer) {
			configure(t, d, true, w)
			play(t, c, w, &out.Login{Worlds: []key.Key{dim.Key}, Spawn: out.Spawn{Dimension: dim.Type, World: dim.Key, Previous: -1}})
			check := botCheck(t, d)
			for x := range int32(6) {
				column := dim.NewColumn(geom.ChunkPos{X: x, Z: -x})
				for i := 1; i <= int(dim.Sections); i++ {
					var blocks, biomes [world.Volume]uint16
					scatter(r, blocks[:], blockKinds[r.IntN(len(blockKinds))], len(d.States))
					scatter(r, biomes[:d.BiomeSize], biomeKinds[r.IntN(len(biomeKinds))], climates)
					if err := column.Fill(i, &blocks); err != nil {
						t.Fatal(err)
					}
					if err := column.FillBiomes(i, biomes[:d.BiomeSize]); err != nil {
						t.Fatal(err)
					}
					if d.BiomeSize == 64 {
						small := biomes
						for cell := range biomes {
							biomes[cell] = small[cell>>10<<4|cell>>6&3<<2|cell>>2&3]
						}
					}
					s := section{NonAir: int(column.Sec[i].NonAir), Blocks: checksum(blocks[:]), Biomes: checksum(biomes[:])}
					if d.Version.Protocol >= 775 {
						fluids := int(column.Sec[i].WithFluid)
						s.Fluids = &fluids
					}
					want = append(want, s)
				}
				column.BuildHeights()
				b, err := c.AppendChunk(nil, column)
				if err != nil {
					t.Fatal(err)
				}
				w.Record("play", true, b)
				check(b)
			}
		})
		if err := summarize(t.Output(), "chunks", results); err != nil {
			t.Error(err)
		}
		var got []section
		for i := range results {
			got = append(got, results[i].Sections...)
		}
		if len(got) != len(want) {
			t.Fatalf("the client reads %d sections, want %d", len(got), len(want))
		}
		for i := range want {
			if !reflect.DeepEqual(got[i], want[i]) {
				t.Errorf("section %d is %+v, want %+v", i, got[i], want[i])
			}
		}
	})
}

func play(t *testing.T, c *codec.Codec, w *capture.Writer, m out.Message) {
	t.Helper()
	b, err := c.Append(nil, m)
	if err != nil {
		t.Fatal(err)
	}
	for p := range wire.Packets(b) {
		w.Record("play", true, p)
	}
}

func TestSameText(t *testing.T) {
	packet := func(text string, rest ...byte) []byte {
		v, err := nbt.Parse(text)
		if err != nil {
			t.Fatal(err)
		}
		w := wire.Writer{B: []byte{5}}
		w.NBT(v)
		return append(w.B, rest...)
	}
	const ours = `{translate:"a",with:[{text:"x"},{translate:"b",hover_event:{action:"show_item",id:"minecraft:stone",count:1}}]}`
	for _, c := range []struct {
		game string
		rest byte
		want bool
	}{
		{`{with:[{"":"x"},{hover_event:{action:"show_item",id:"minecraft:stone"},translate:"b"}],translate:"a"}`, 0, true},
		{`{with:[{"":"x"},{hover_event:{action:"show_item",id:"minecraft:stone"},translate:"b"}],translate:"a"}`, 1, false},
		{`{with:[{"":"y"},{hover_event:{action:"show_item",id:"minecraft:stone"},translate:"b"}],translate:"a"}`, 0, false},
		{`{with:[{"":"x"},{translate:"b"}],translate:"a"}`, 0, false},
	} {
		if got := sameText(packet(ours, 0), hex.EncodeToString(packet(c.game, c.rest))); got != c.want {
			t.Errorf("%s: got %v", c.game, got)
		}
	}
	if sameText([]byte{5, 1}, "0501") || sameText(nil, "x") {
		t.Error("packets without a text are the same text")
	}
}
