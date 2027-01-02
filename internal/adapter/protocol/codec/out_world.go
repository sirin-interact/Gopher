package codec

import (
	"fmt"
	"math/bits"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/chart"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

const worldClocks = "minecraft:world_clock"

func addWorld(t *Table) {
	Out(t, 774, func(e *Encoder, m *out.Center) {
		e.VarInt(m.X)
		e.VarInt(m.Z)
	}, "set_chunk_cache_center")
	Out(t, 774, func(e *Encoder, m *out.ViewDistance) { e.VarInt(m.Chunks) }, "set_chunk_cache_radius")
	Out(t, 774, func(e *Encoder, m *out.SimulationDistance) { e.VarInt(m.Chunks) }, "set_simulation_distance")
	Out(t, 774, func(*Encoder, *out.BatchStart) {}, "chunk_batch_start")
	Out(t, 774, func(e *Encoder, m *out.BatchEnd) { e.VarInt(m.Chunks) }, "chunk_batch_finished")
	Out(t, 774, func(e *Encoder, m *out.ForgetChunk) { e.I64(wire.PackChunkPos(m.Pos.X, m.Pos.Z)) }, "forget_level_chunk")
	Out(t, 774, func(e *Encoder, m *out.BlockChange) {
		e.Pos(m.Pos)
		e.State(m.State)
	}, "block_update")
	Out(t, 774, sectionChange, "section_blocks_update")
	Out(t, 774, func(e *Encoder, m *out.BlockAck) { e.VarInt(m.Seq) }, "block_changed_ack")
	Out(t, 774, blockEntityData, "block_entity_data")
	Out(t, 774, func(e *Encoder, m *out.BlockEvent) {
		e.Pos(m.Pos)
		e.U8(m.A)
		e.U8(m.B)
		e.ID(blocks, m.Block)
	}, "block_event")
	Out(t, 774, func(e *Encoder, m *out.BreakProgress) {
		e.VarInt(m.Entity)
		e.Pos(m.Pos)
		e.I8(m.Stage)
	}, "block_destruction")
	Out(t, 774, func(e *Encoder, m *out.WorldEvent) {
		e.I32(m.Code.Number)
		e.Pos(m.Pos)
		e.I32(m.Data)
		e.Bool(m.Global)
	}, "level_event")
	Out(t, 774, light, "light_update")
	OutOf(t, 774, mapData, "map_item_data")
	Out(t, 774, func(e *Encoder, m *out.Particles) {
		e.Bool(m.Force)
		e.Bool(m.Always)
		e.Vec(m.At)
		e.vec3f(m.Spread)
		e.F32(m.Speed)
		e.I32(m.Count)
		e.Particle(m.Type, m.Options)
	}, "level_particles")
	Out(t, 777, particles, "level_particles")
	for since, write := range map[int32]func(*Encoder, *out.Explosion, *out.Burst){774: olderExplosion, 777: func(e *Encoder, m *out.Explosion, own *out.Burst) {
		olderExplosion(e, m, own)
		e.Bool(loud(m, own))
	}, 779: explosion} {
		Out(t, since, func(e *Encoder, m *out.Explosion) { write(e, m, &usualBurst) }, "explode")
		Out(t, since, func(e *Encoder, m *out.Burst) { write(e, &m.Explosion, m) }, "explode")
	}
	OutOf(t, 774, dayTime, "set_time")
	Out(t, 775, clocks, "set_time")
	Out(t, 774, func(e *Encoder, m *out.SpawnPoint) {
		e.Key(m.World)
		e.Pos(m.Pos)
		e.F32(m.Rot.Yaw)
		e.F32(m.Rot.Pitch)
	}, "set_default_spawn_position")
	Out(t, 774, func(e *Encoder, m *out.Border) {
		e.F64(m.X)
		e.F64(m.Z)
		e.F64(m.From)
		e.F64(m.To)
		e.VarLong(m.Millis)
		e.VarInt(m.MaxSize)
		e.VarInt(m.Warn)
		e.VarInt(m.WarnTime)
	}, "initialize_border")
	OutOf(t, 774, sound, "sound", "sound_entity")
	Out(t, 774, stopSound, "stop_sound")
}

func sectionChange(e *Encoder, m *out.SectionChange) {
	e.I64(wire.PackSectionPos(m.X, m.Y, m.Z))
	e.VarInt(int32(len(m.Cells)))
	for _, c := range m.Cells {
		e.VarLong(int64(c.State)<<12 | int64(c.Index&0xFFF))
	}
}

func blockEntityData(e *Encoder, m *out.BlockEntityData) {
	e.Pos(m.Pos)
	e.ID(blockEntityTypes, m.Type)
	switch v := m.Data.(type) {
	case nil:
		e.NBT(nbt.NewCompound())
	case *nbt.Compound:
		e.NBT(v)
	default:
		e.want("a compound", v)
	}
}

func light(e *Encoder, m *out.Light) {
	e.VarInt(m.Pos.X)
	e.VarInt(m.Pos.Z)
	e.BitSet(m.SkyMask)
	e.BitSet(m.GlowMask)
	e.BitSet(m.SkyEmpty)
	e.BitSet(m.GlowEmpty)
	for layer, arrays := range [2][][]byte{m.Sky, m.Glow} {
		announced := 0
		for _, word := range [2][]uint64{m.SkyMask, m.GlowMask}[layer] {
			announced += bits.OnesCount64(word)
		}
		if len(arrays) != announced {
			e.Fail(fmt.Errorf("%d light arrays for %d sections", len(arrays), announced))
		}
		e.VarInt(int32(len(arrays)))
		for _, a := range arrays {
			if len(a) != lightSize {
				e.want("2048 bytes of light", len(a))
			}
			e.Bytes(a)
		}
	}
}

func particles(e *Encoder, m *out.Particles) {
	e.Particle(m.Type, m.Options)
	e.Bool(m.Force)
	e.Bool(m.Always)
	e.Vec(m.At)
	e.vec3f(m.Spread)
	e.vec3f([3]float32{m.Speed, m.Speed, m.Speed})
	e.VarInt(m.Count)
	e.VarInt(0)
}

const silence = "minecraft:intentionally_empty"

// usualBurst is what an explosion has that is not of a data pack.
var usualBurst out.Burst

// debris are the particles that clients draw where blocks were: how far and how fast they fly, and how likely each is.
func debris(e *Encoder, m *out.Explosion, own *out.Burst) {
	if !m.Debris {
		e.VarInt(int32(len(own.Pieces)))
		for i := range own.Pieces {
			x := &own.Pieces[i]
			e.Particle(x.Type, x.Options)
			e.F32(x.Scaling)
			e.F32(x.Speed)
			e.VarInt(x.Weight)
		}
		return
	}
	e.VarInt(2)
	for _, x := range [...]struct {
		name  string
		reach float32
	}{{"minecraft:poof", 0.5}, {"minecraft:smoke", 1}} {
		e.Named(particleTypes, x.name)
		e.F32(x.reach)
		e.F32(1)
		e.VarInt(1)
	}
}

func loud(m *out.Explosion, own *out.Burst) bool {
	if own.Tone != nil {
		return own.Tone.Name != ""
	}
	return m.Sound != registry.None
}

func (e *Encoder) explosionSound(m *out.Explosion, x *out.Tone) {
	if x == nil {
		e.Holder(sounds, m.Sound)
		return
	}
	if id, ok := e.codec.lookup(sounds, string(x.Name)); ok && x.Range <= 0 {
		e.Holder(sounds, id)
		return
	}
	e.VarInt(0)
	e.Key(x.Name)
	if e.Bool(x.Range > 0); x.Range > 0 {
		e.F32(x.Range)
	}
}

// olderExplosion stands for a missing particle with one of air, which clients do not draw, and for a missing sound with silence.
func olderExplosion(e *Encoder, m *out.Explosion, own *out.Burst) {
	e.Vec(m.At)
	e.F32(m.Radius)
	e.I32(m.Blocks)
	if e.Bool(m.Knock != nil); m.Knock != nil {
		e.Vec(*m.Knock)
	}
	if m.Particle != registry.None {
		e.Particle(m.Particle, own.Options)
	} else {
		e.Named(particleTypes, "minecraft:block")
		e.State(0)
	}
	if loud(m, own) {
		e.explosionSound(m, own.Tone)
	} else {
		e.VarInt(0)
		e.Key(silence)
		e.Bool(false)
	}
	debris(e, m, own)
}

func explosion(e *Encoder, m *out.Explosion, own *out.Burst) {
	e.Vec(m.At)
	e.F32(m.Radius)
	e.I32(m.Blocks)
	if e.Bool(m.Particle != registry.None); m.Particle != registry.None {
		e.Particle(m.Particle, own.Options)
	}
	if e.Bool(loud(m, own)); loud(m, own) {
		e.explosionSound(m, own.Tone)
	}
	debris(e, m, own)
}

// dayTime sends the only clock of 1.21.11, which is in no registry. Until the next message clients count on by themselves.
func dayTime(e *Encoder, m *out.Time) {
	if len(m.Clocks) == 0 {
		return
	}
	day := &m.Clocks[0]
	if day.ID != registry.None {
		e.want("the time of day", day.ID)
	}
	e.Packet(0)
	e.I64(m.Game)
	e.I64(day.Ticks)
	e.Bool(day.Rate != 0)
}

func clocks(e *Encoder, m *out.Time) {
	e.I64(m.Game)
	e.VarInt(int32(len(m.Clocks)))
	for _, c := range m.Clocks {
		e.ID(worldClocks, c.ID)
		e.VarLong(c.Ticks)
		e.F32(c.Partial)
		e.F32(c.Rate)
	}
}

func sound(e *Encoder, m *out.Sound) {
	follows := m.Entity >= 0
	if follows {
		e.Packet(1)
	} else {
		e.Packet(0)
	}
	if m.ID != registry.None {
		e.Holder(sounds, m.ID)
	} else {
		e.VarInt(0)
		e.Key(m.Name)
		if e.Bool(m.Range >= 0); m.Range >= 0 {
			e.F32(m.Range)
		}
	}
	e.Enum(soundSources, m.Source)
	if follows {
		e.VarInt(m.Entity)
	} else {
		e.I32(int32(m.At.X * 8))
		e.I32(int32(m.At.Y * 8))
		e.I32(int32(m.At.Z * 8))
	}
	e.F32(m.Volume)
	e.F32(m.Pitch)
	e.I64(m.Seed)
}

// mapData sends the marks with the first area.
func mapData(e *Encoder, m *out.MapData) {
	if len(m.Areas) > 1 {
		e.Batch()
	}
	for i := range max(len(m.Areas), 1) {
		e.Packet(0)
		e.VarInt(m.ID)
		e.U8(m.Scale)
		e.Bool(m.Locked)
		if e.Bool(m.Marked && i == 0); m.Marked && i == 0 {
			e.VarInt(int32(len(m.Marks)))
			for _, x := range m.Marks {
				e.ID("minecraft:map_decoration_type", x.Type)
				e.U8(uint8(x.X))
				e.U8(uint8(x.Y))
				e.U8(x.Turn)
				if e.Bool(x.Name != nil); x.Name != nil {
					e.Component(text.Text{Value: x.Name})
				}
			}
		}
		if i == len(m.Areas) {
			e.U8(0)
			return
		}
		a := m.Areas[i]
		e.U8(a.W)
		e.U8(a.H)
		e.U8(a.X)
		e.U8(a.Y)
		e.VarInt(int32(a.W) * int32(a.H))
		for y := int(a.Y); y < int(a.Y)+int(a.H); y++ {
			e.B = append(e.B, m.Pixels[y*chart.Side+int(a.X):][:a.W]...)
		}
	}
}

func stopSound(e *Encoder, m *out.StopSound) {
	var flags uint8
	if m.Source >= 0 {
		flags |= 1
	}
	if m.Name != "" {
		flags |= 2
	}
	e.U8(flags)
	if m.Source >= 0 {
		e.Enum(soundSources, uint8(m.Source))
	}
	if m.Name != "" {
		e.Key(m.Name)
	}
}
