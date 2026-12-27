package main

import (
	"encoding/binary"
	"hash/crc32"
	"maps"
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/codec"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
	"github.com/sirin-interact/gopher/tools/bots/capture"
	"github.com/sirin-interact/gopher/tools/bots/layout"
	"github.com/sirin-interact/gopher/tools/bots/mini"
)

type fields = map[string]any

// hot makes messages of the kinds that make up most of the traffic, each with the values that the client should see.
type hot struct {
	*rand.Rand
	states int
}

func (h hot) angle() float32         { return float32(h.IntN(1440)-720) / 2 }
func (h hot) coordinate() float64    { return float64(h.IntN(60_000_000)-30_000_000) + h.Float64() }
func (h hot) delta() int16           { return int16(h.Uint32()) }
func (h hot) state() registry.State  { return registry.State(h.IntN(h.states)) }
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

func (h hot) messages() map[string]func() (out.Message, fields) {
	return map[string]func() (out.Message, fields){
		"move_entity_pos": func() (out.Message, fields) {
			m := out.EntityMove{ID: h.id(), DX: h.delta(), DY: h.delta(), DZ: h.delta(), HasPos: true, OnGround: h.yes()}
			return &m, moved(&m)
		},
		"move_entity_pos_rot": func() (out.Message, fields) {
			m := out.EntityMove{ID: h.id(), DX: h.delta(), DY: h.delta(), DZ: h.delta(), HasPos: true, HasRot: true, OnGround: h.yes(),
				Rot: geom.Rot{Yaw: h.angle(), Pitch: h.angle()}}
			return &m, moved(&m)
		},
		"move_entity_rot": func() (out.Message, fields) {
			m := out.EntityMove{ID: h.id(), HasRot: true, OnGround: h.yes(), Rot: geom.Rot{Yaw: h.angle(), Pitch: h.angle()}}
			return &m, moved(&m)
		},
		"rotate_head": func() (out.Message, fields) {
			m := out.EntityHead{ID: h.id(), Yaw: h.angle()}
			return &m, fields{"entityId": float64(m.ID), "yHeadRot": step(m.Yaw)}
		},
		"entity_position_sync": func() (out.Message, fields) {
			m := out.EntitySync{ID: h.id(), Pos: h.place(), Rot: geom.Rot{Yaw: h.angle(), Pitch: h.angle()}, HeadYaw: h.angle(), OnGround: h.yes()}
			return &m, fields{"id": float64(m.ID), "position": fields{"endPosition": xyz(m.Pos.X, m.Pos.Y, m.Pos.Z)}, "yRot": float64(m.Rot.Yaw),
				"xRot": float64(m.Rot.Pitch), "yHeadRot": float64(m.HeadYaw), "onGround": m.OnGround}
		},
		"set_entity_motion": func() (out.Message, fields) {
			m := out.EntityVelocity{ID: h.id(), Vel: geom.Vec3{X: h.Float64()*8 - 4, Y: h.Float64()*8 - 4, Z: h.Float64()*8 - 4}}
			return &m, fields{"id": float64(m.ID), "movement": xyz(m.Vel.X, m.Vel.Y, m.Vel.Z)}
		},
		"block_update": func() (out.Message, fields) {
			m := out.BlockChange{Pos: h.blockPos(), State: h.state()}
			return &m, fields{"pos": xyz(float64(m.Pos.X), float64(m.Pos.Y), float64(m.Pos.Z)), "blockState": float64(m.State)}
		},
		"section_blocks_update": func() (out.Message, fields) {
			m := out.SectionChange{X: h.between(-1e6, 1e6), Y: h.between(-128, 128), Z: h.between(-1e6, 1e6)}
			positions, states := []any{}, []any{}
			for range 2 + h.IntN(30) {
				c := out.Cell{Index: uint16(h.IntN(4096)), State: h.state()}
				m.Cells = append(m.Cells, c)
				positions, states = append(positions, float64(c.Index)), append(states, float64(c.State))
			}
			return &m, fields{"sectionPos": xyz(float64(m.X), float64(m.Y), float64(m.Z)), "positions": positions, "states": states}
		},
		"block_changed_ack": func() (out.Message, fields) {
			m := out.BlockAck{Seq: h.id()}
			return &m, fields{"sequence": float64(m.Seq)}
		},
		"keep_alive": func() (out.Message, fields) {
			m := out.KeepAlive{ID: int64(h.Uint64() >> 11)}
			return &m, fields{"id": float64(m.ID)}
		},
		"remove_entities": func() (out.Message, fields) {
			m, ids := out.RemoveEntities{}, []any{}
			for range 1 + h.IntN(5) {
				id := h.id()
				m.IDs, ids = append(m.IDs, id), append(ids, float64(id))
			}
			return &m, fields{"entityIds": ids}
		},
	}
}

func moved(m *out.EntityMove) fields {
	want := fields{"entityId": float64(m.ID), "delta": fields{"xa": float64(m.DX), "ya": float64(m.DY), "za": float64(m.DZ)}, "onGround": m.OnGround,
		"hasPos": m.HasPos, "hasRot": m.HasRot, "yRot": 0.0, "xRot": 0.0}
	if m.HasRot {
		want["yRot"], want["xRot"] = step(m.Rot.Yaw), step(m.Rot.Pitch)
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

func TestHotMessages(t *testing.T) {
	g, d := files(t, "26.4.1")
	c, err := mini.NewCodec(d)
	if err != nil {
		t.Fatal(err)
	}
	version, err := layout.Bind(d)
	if err != nil {
		t.Fatal(err)
	}
	type sent struct {
		name string
		want fields
	}
	var all []sent
	h := hot{rand.New(rand.NewPCG(1, 2)), len(d.States)}
	results := record(t, g, d.Version.Protocol, func(w *capture.Writer) {
		configure(t, d, true, w)
		reader := version.NewReader()
		messages := h.messages()
		for _, name := range slices.Sorted(maps.Keys(messages)) { // in the same order every time, because the kinds share the random numbers
			for range 300 {
				m, want := messages[name]()
				b, err := c.Append(nil, m)
				if err != nil {
					t.Fatal(err)
				}
				for p := range wire.Packets(b) {
					if _, err := reader.Check(layout.Play, p); err != nil {
						t.Errorf("the bots refuse %T: %v", m, err)
					}
					w.Record("play", true, p)
				}
				all = append(all, sent{"minecraft:" + name, want})
			}
		}
	})
	if err := summarize(t.Output(), "hot messages", results); err != nil {
		t.Error(err)
	}
	results = results[len(results)-len(all):]
	for i, m := range all {
		if r := results[i]; r.Packet != m.name || !same(r.Value, m.want) {
			t.Fatalf("sent %s %v, the client reads %s %v", m.name, m.want, r.Packet, r.Value)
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

func TestChunkSections(t *testing.T) {
	g, d := files(t, "26.4.1")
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
	dim := &world.Dimension{Key: "minecraft:overworld", Type: d.ID("minecraft:dimension_type", "minecraft:overworld"), MinY: -64, Sections: 24, SkyLight: true}
	if err := dim.Bind(arena, states); err != nil {
		t.Fatal(err)
	}
	r := rand.New(rand.NewPCG(3, 4))
	blockKinds, biomeKinds := []int{1, 2, 4, 5, 16, 17, 100, 256, 257, 1000}, []int{1, 2, 3, 5, 16, 30, 68}
	var want []section
	results := record(t, g, d.Version.Protocol, func(w *capture.Writer) {
		configure(t, d, true, w)
		play(t, c, w, &out.Login{Worlds: []key.Key{dim.Key}, Spawn: out.Spawn{Dimension: dim.Type, World: dim.Key, Previous: -1}})
		version, err := layout.Bind(d)
		if err != nil {
			t.Fatal(err)
		}
		reader := version.NewReader()
		reader.Learn("minecraft:worldgen/biome", len(d.Reg["minecraft:worldgen/biome"].Keys))
		for x := range int32(6) {
			column := dim.NewColumn(geom.ChunkPos{X: x, Z: -x})
			for i := 1; i <= int(dim.Sections); i++ {
				var blocks, biomes [world.Volume]uint16
				scatter(r, blocks[:], blockKinds[r.IntN(len(blockKinds))], len(d.States))
				scatter(r, biomes[:], biomeKinds[r.IntN(len(biomeKinds))], len(d.Reg["minecraft:worldgen/biome"].Keys))
				if err := column.Fill(i, &blocks); err != nil {
					t.Fatal(err)
				}
				if err := column.FillBiomes(i, biomes[:]); err != nil {
					t.Fatal(err)
				}
				fluids := int(column.Sec[i].WithFluid)
				want = append(want, section{int(column.Sec[i].NonAir), &fluids, checksum(blocks[:]), checksum(biomes[:])})
			}
			column.BuildHeights()
			b, err := c.AppendChunk(nil, column)
			if err != nil {
				t.Fatal(err)
			}
			w.Record("play", true, b)
			if _, err := reader.Check(layout.Play, b); err != nil {
				t.Fatal(err)
			}
			reader.Take(8)
			if _, err := reader.ReadChunk(layout.Dimension{MinY: dim.MinY, Sections: dim.Sections}); err != nil {
				t.Errorf("the bots refuse the chunk: %v", err)
			}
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
		if g, w := got[i], want[i]; g.Fluids == nil || g.NonAir != w.NonAir || *g.Fluids != *w.Fluids || g.Blocks != w.Blocks || g.Biomes != w.Biomes {
			t.Errorf("section %d is %+v, want %+v", i, g, w)
		}
	}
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
