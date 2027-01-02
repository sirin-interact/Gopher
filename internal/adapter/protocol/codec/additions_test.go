package codec

import (
	"bytes"
	"errors"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func TestServerOnlyEntries(t *testing.T) {
	c := small(t)
	client := registry.ID(len(c.items.Keys))
	c.items.ByKey["example:wand"] = client
	c.items.Keys = append(c.items.Keys, "example:wand")
	c.items.Display = []registry.ID{1}
	d := c.data
	state := registry.State(len(d.States))
	d.DisplayStates = []uint16{2}
	d.States = append(d.States, registry.StateInfo{Block: 1})
	got, err := encoded(c, func(e *Encoder) {
		e.State(state)
		e.ID(items, client)
		e.Named(items, "example:wand")
		e.Holder(items, client)
		Holder(items, Shape{}).Write(e, "example:wand")
		w := recipeWriter{Encoder: e, items: c.items}
		w.id(client)
		e.State(3)
	})
	if err != nil || !bytes.Equal(got, []byte{2, 1, 1, 2, 2, 1, 3}) {
		t.Fatalf("wire ids %x: %v", got, err)
	}
	for name, test := range map[string]struct {
		n    int32
		read func(*Decoder)
	}{
		"item":   {int32(client), func(d *Decoder) { d.ID(items) }},
		"holder": {int32(client + 1), func(d *Decoder) { Holder(items, Shape{}).Read(d) }},
		"state":  {int32(state), func(d *Decoder) { readBlockOption(d) }},
	} {
		r := decoder(c, wireVarInt(test.n))
		test.read(r)
		if !errors.Is(r.Err(), ErrID) {
			t.Errorf("read server-only %s: %v", name, r.Err())
		}
	}
	var w wire.Writer
	tag := map[key.Key]map[key.Key][]registry.ID{items: {"test:tools": {2, client}}}
	w.Tags(d, tag, func(key.Key) {})
	if !bytes.Equal(w.B, []byte{1, 1, 1, 2}) || len(tag[items]["test:tools"]) != 2 {
		t.Errorf("client tag %x, server tag %v", w.B, tag)
	}
}

func TestServerOnlyPacketFields(t *testing.T) {
	d, packets := smallData()
	add := func(name key.Key, visual registry.ID) registry.ID {
		r := d.Reg[name]
		id := registry.ID(len(r.Keys))
		r.Keys = append(r.Keys, "example:lamp")
		r.Display = []registry.ID{visual}
		return id
	}
	block, lamp := add(blocks, 1), add(items, 2)
	state := registry.State(len(d.States))
	d.States = append(d.States, registry.StateInfo{Block: block})
	d.DisplayStates = []uint16{3}
	d.LevelEvents = map[string]registry.LevelEvent{
		"PARTICLES_AND_SOUND_DESTROY_BLOCK": {Number: 2001}, "PARTICLES_DESTROY_BLOCK": {Number: 3001},
	}
	d.Reg["minecraft:stat_type"] = newRegistry("stat_type", []string{"mined", "used", "custom"})
	falling, pig := d.ID(entityTypes, "minecraft:falling_block"), d.ID(entityTypes, "minecraft:pig")
	c := newCodec(t, d, packets, Views{})
	check := func(got, want out.Message) {
		t.Helper()
		a, err := c.Append(nil, got)
		if err != nil {
			t.Fatal(err)
		}
		b, err := c.Append(nil, want)
		if err != nil || !bytes.Equal(a, b) {
			t.Fatalf("%T: %x, want %x (%v)", got, a, b, err)
		}
	}
	check(&out.BlockChange{State: state}, &out.BlockChange{State: 3})
	check(&out.BlockEvent{Block: block}, &out.BlockEvent{Block: 1})
	check(&out.SectionChange{Cells: []out.Cell{{Index: 0xFFF, State: state}}}, &out.SectionChange{Cells: []out.Cell{{Index: 0xFFF, State: 3}}})
	check(&out.AddEntity{Type: falling, Data: int32(state)}, &out.AddEntity{Type: falling, Data: 3})
	for _, event := range d.LevelEvents {
		check(&out.WorldEvent{Code: event, Data: int32(state)}, &out.WorldEvent{Code: event, Data: 3})
	}
	check(&out.Statistics{Values: []out.Statistic{{Kind: 0, Entry: block}, {Kind: 1, Entry: lamp}}},
		&out.Statistics{Values: []out.Statistic{{Kind: 0, Entry: 1}, {Kind: 1, Entry: 2}}})
	// An unrelated event can carry the very same number.
	plain := small(t)
	for _, msg := range []out.Message{&out.AddEntity{Type: pig, Data: int32(state)},
		&out.WorldEvent{Code: registry.LevelEvent{Number: 1000}, Data: int32(state)},
		&out.Statistics{Values: []out.Statistic{{Kind: 2, Entry: lamp}}}} {
		a, err := c.Append(nil, msg)
		b, plainErr := plain.Append(nil, msg)
		if err != nil || plainErr != nil || !bytes.Equal(a, b) {
			t.Errorf("changed unrelated %T: %x (%v), want %x (%v)", msg, a, err, b, plainErr)
		}
	}
}

func TestCustomStackLimit(t *testing.T) {
	for _, r := range releases {
		t.Run(r.name, func(t *testing.T) {
			c := smallOf(t, r)
			custom := registry.ID(len(c.items.Keys))
			c.items.Keys = append(c.items.Keys, "example:wand")
			c.items.Display = []registry.ID{1}
			c.data.DisplayStacks = []uint8{7}
			size := c.data.ID(componentTypes, "minecraft:max_stack_size")
			if size == registry.None {
				t.Fatal("missing stack size")
			}
			patch := func(n int32) *item.Patch {
				return &item.Patch{Set: []item.Value{{Type: size, Data: n}}}
			}
			for _, p := range []*item.Patch{nil, patch(4), {Removed: []registry.ID{size}}} {
				display := item.Stack{Item: 1, Count: 2, Patch: p}
				if p == nil {
					display.Patch = patch(7)
				}
				want, err := encoded(c, func(e *Encoder) {
					e.Item(display)
					e.Template(display)
				})
				if err != nil {
					t.Fatal(err)
				}
				s := item.Stack{Item: custom, Count: 2, Patch: p}
				e := &Encoder{codec: c}
				write := func() {
					e.B = e.B[:0]
					e.Item(s)
					e.Template(s)
				}
				write()
				if e.err != nil || !bytes.Equal(e.B, want) {
					t.Fatalf("got %x, %v, want %x", e.B, e.err, want)
				}
				expectNoAllocs(t, "custom stack", write)
			}
		})
	}
}

func TestCustomBlockContainers(t *testing.T) {
	c := small(t)
	d := c.data
	d.States = make([]registry.StateInfo, 1<<16)
	d.DisplayStates = []uint16{3, 42}
	for _, width := range []uint8{12, 13, 14, 15, 16} {
		d.StateBits = width
		layout := chunkLayoutOf(d)
		if layout.biomes.display != nil {
			t.Fatal("remapping biome ids")
		}
		for _, distinct := range []int{1, 2, 16, 17, 256, 257} {
			values, want := make([]uint16, 4096), make([]uint16, 4096)
			for i := range values {
				v := uint16(i % distinct)
				switch v {
				case 0:
					values[i], want[i] = 65535, 42
				case 1:
					values[i], want[i] = 65534, 3
				default:
					values[i], want[i] = v, v
				}
			}
			cells := packed(values, 4, 8, 16)
			before, palette := slices.Clone(cells.Words), slices.Clone(cells.Palette)
			e := &Encoder{codec: c}
			write := func() { e.B = e.B[:0]; e.cells(cells, &layout.blocks) }
			write()
			r := wire.NewReader(e.B)
			got := readTestContainer(r, 4096, 4, 8, int(width))
			if e.err != nil || r.Err() != nil || r.Remaining() != 0 || !slices.Equal(got, want) {
				t.Fatalf("width %d, %d distinct: encode %v, decode %v, remaining %d, first %v", width, distinct, e.err, r.Err(), r.Remaining(), got[:5])
			}
			expectNoAllocs(t, "block container", write)
			if !slices.Equal(cells.Words, before) || !slices.Equal(cells.Palette, palette) {
				t.Fatal("modified the column")
			}
		}
	}
}

func TestSharedBlockDisplay(t *testing.T) {
	c := small(t)
	d := c.data
	d.States = make([]registry.StateInfo, 1<<16)
	d.StateBits = 16
	d.DisplayStates = make([]uint16, 4096)
	for i := range d.DisplayStates {
		d.DisplayStates[i] = 513
	}
	layout := chunkLayoutOf(d)
	for _, count := range []int{2, 16, 17, 256, 257, 2000, 4096} {
		values := make([]uint16, 4096)
		for i := range values {
			values[i] = uint16(65535 - i%count)
			// A vanilla entry and custom ones can share a display too.
			if count == 17 && i%count == 0 {
				values[i] = 513
			}
		}
		cells := packed(values, 4, 8, 16)
		e := &Encoder{codec: c}
		write := func() { e.B = e.B[:0]; e.cells(cells, &layout.blocks) }
		write()
		if e.err != nil || !bytes.Equal(e.B, []byte{0, 0x81, 4}) {
			t.Fatalf("%d states: got %d bytes, want a single value (%v)", count, len(e.B), e.err)
		}
		expectNoAllocs(t, "single visible block", write)
		if cells.Bits != 16 {
			continue
		}
		// A single different block must survive in any of the four lanes.
		for _, pos := range []int{0, 2049, 2050, 4095} {
			saved := values[pos]
			values[pos] = 42
			cells = packed(values, 4, 8, 16)
			write()
			r := wire.NewReader(e.B)
			got := readTestContainer(r, 4096, 4, 8, int(d.StateBits))
			if len(e.B) != 2053 {
				t.Fatalf("one edit at %d took %d bytes, want 2053", pos, len(e.B))
			}
			if e.err != nil || r.Err() != nil || r.Remaining() != 0 || got[pos] != 42 || got[pos^1] != 513 {
				t.Fatalf("%d states, lost the block at %d (encode %v, decode %v)", count, pos, e.err, r.Err())
			}
			values[pos] = saved
		}
	}
}

func displayWall(tb testing.TB) (*Codec, []uint16) {
	c := small(tb)
	d := c.data
	d.States = make([]registry.StateInfo, 34000)
	d.StateBits = 15
	d.DisplayStates = make([]uint16, 2000)
	for i := range d.DisplayStates {
		d.DisplayStates[i] = 513
	}
	c.chunk = chunkLayoutOf(d)
	values := make([]uint16, 4096)
	for i := range values {
		values[i] = uint16(32000 + i%2000)
	}
	return c, values
}

// Direct storage can have thousands of states, but the client only needs
// a small palette until enough different blocks have been placed in it.
func TestEditedBlockDisplay(t *testing.T) {
	c, values := displayWall(t)
	want := make([]uint16, len(values))
	for i := range want {
		want[i] = 513
	}
	for n := 1; n <= 17; n++ {
		for lane := range 4 {
			i := 1024 + (n-1)*4 + lane
			values[i], want[i] = uint16(n-1), uint16(n-1)
		}
		cells := packed(values, 4, 8, 16)
		e := &Encoder{codec: c}
		write := func() { e.B = e.B[:0]; e.cells(cells, &c.chunk.blocks) }
		write()
		width := byte(4)
		if n >= 16 {
			width = 15
		}
		if e.err != nil || len(e.B) == 0 || e.B[0] != width {
			t.Fatalf("%d replacements: want width %d, got %d bytes, error %v", n, width, len(e.B), e.err)
		}
		r := wire.NewReader(e.B)
		got := readTestContainer(r, 4096, 4, 8, 15)
		if r.Err() != nil || r.Remaining() != 0 || !slices.Equal(got, want) {
			t.Fatalf("%d replacements: wrong display states, remaining %d, error %v", n, r.Remaining(), r.Err())
		}
		expectNoAllocs(t, "edited display", write)
	}
}

func BenchmarkEditedBlockDisplay(b *testing.B) {
	for _, test := range []struct {
		name  string
		edits int
	}{{"solid", 0}, {"hole", 1}, {"sparse", 16}, {"mixed", 64}} {
		b.Run(test.name, func(b *testing.B) {
			c, values := displayWall(b)
			for i := range test.edits {
				values[(2047+i*1113)%len(values)] = uint16(i % 4)
			}
			cells := packed(values, 4, 8, 16)
			e := Encoder{codec: c}
			e.B = make([]byte, 0, 8193)
			b.ReportAllocs()
			for b.Loop() {
				e.B = e.B[:0]
				e.cells(cells, &c.chunk.blocks)
			}
			b.ReportMetric(float64(len(e.B)), "raw-bytes")
		})
	}
}

// Both sides send the same column. The added states occur in a uniform section,
// a local palette and a direct section that needs repacking.
func BenchmarkChunkWithAdditions(b *testing.B) {
	for _, r := range []release{releases[0], latest} {
		b.Run(r.name, func(b *testing.B) { benchmarkMappedChunk(b, r) })
	}
}

func benchmarkMappedChunk(b *testing.B, r release) {
	const count = 2000
	first := 30000
	if r.stateBits == 16 {
		first = 36000
	}
	var want []byte
	for _, name := range []string{"vanilla", "custom"} {
		m := newMemory()
		c, column := chunkCodec(b, m, r, 68), terrain(m, r)
		base := 1
		if name == "custom" {
			base = first
			d := c.data
			d.States = make([]registry.StateInfo, first+count)
			d.DisplayStates = make([]uint16, count)
			for i := range d.DisplayStates {
				d.DisplayStates[i] = uint16(1 + i)
			}
			c.chunk = chunkLayoutOf(d)
		}
		for i, distinct := range []int{1, 32, count} {
			values := make([]uint16, 4096)
			for j := range values {
				values[j] = uint16(base + j%distinct)
			}
			m.blocks[&column.Sec[i+1]] = packed(values, 4, 8, 16)
		}
		packet, err := c.AppendChunk(nil, column)
		if err != nil {
			b.Fatal(err)
		}
		if want == nil {
			want = slices.Clone(packet)
		} else if !bytes.Equal(packet, want) {
			b.Fatal("different client data")
		}
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				packet, _ = c.AppendChunk(packet[:0], column)
			}
			b.ReportMetric(float64(len(packet)), "raw-bytes")
		})
	}
}
