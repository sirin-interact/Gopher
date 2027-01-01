package layout_test

import (
	"encoding/hex"
	"slices"
	"strings"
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
	"github.com/sirin-interact/gopher/tools/bots/layout"
	"github.com/sirin-interact/gopher/tools/bots/mini"
)

func reader(t testing.TB, d *registry.Data) *layout.Reader {
	t.Helper()
	v, err := layout.Bind(d)
	if err != nil {
		t.Fatal(err)
	}
	r := v.NewReader()
	for name, reg := range d.Reg {
		if reg.Synced {
			r.Learn(name, len(reg.Keys))
		}
	}
	return r
}

func encoder(t testing.TB, d *registry.Data) *codec.Codec {
	t.Helper()
	c, err := mini.NewCodec(d)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// eachVersion runs a test with the small data of every version.
func eachVersion(t *testing.T, test func(*testing.T, *registry.Data)) {
	for _, protocol := range layout.Protocols() {
		d := mini.Data(protocol)
		t.Run(d.Version.Name, func(t *testing.T) { test(t, d) })
	}
}

func TestMessages(t *testing.T) { eachVersion(t, testMessages) }

func testMessages(t *testing.T, d *registry.Data) {
	r, c := reader(t, d), encoder(t, d)
	styled := text.Text{Value: nbt.NewCompound().Put("translate", "chat.type.text").Put("bold", int8(1)).Put("extra", nbt.NewList(nbt.String, "a"))}
	for _, m := range []out.Message{
		&out.Login{Worlds: []key.Key{"minecraft:overworld"}, Spawn: out.Spawn{World: "minecraft:overworld", Previous: 1, Death: &out.Death{World: "a:b"}}},
		&out.AddEntity{ID: 300, Type: 1, Pos: geom.Vec3{X: 1.5}, Vel: geom.Vec3{Y: -7}},
		&out.EntityMove{ID: 1, DX: -5, HasPos: true, HasRot: true},
		&out.EntitySync{ID: 1},
		&out.EntityData{ID: 1, Type: 1, Fields: []out.Field{{Index: 0, Value: int8(1)}, {Index: 2, Value: &styled}, {Index: 19}}},
		&out.SectionChange{X: -1, Y: -4, Z: 2, Cells: []out.Cell{{Index: 7, State: mini.Stone}, {Index: 4095, State: mini.Chest}}},
		&out.PlayerInfo{Mask: 0xFF, Entries: []out.InfoEntry{{Name: "a", Shown: &styled, Properties: []out.Property{{Name: "n", Value: "v", Signature: "s"}}}}},
		&out.Team{Name: "t", Title: styled, Prefix: styled, Suffix: styled, Color: 3, Members: []string{"a"}},
		&out.Title{Title: &styled, Subtitle: &styled, Times: true, In: 1, Stay: 2, Out: 3},
		&out.ActionBar{Text: styled},
		&out.Time{Game: 1, Clocks: []out.Clock{{ID: d.ID("minecraft:world_clock", "minecraft:overworld"), Ticks: 6000, Rate: 1}}},
		&out.Animation{ID: 1, Code: out.SwingOff},
		&out.Explosion{Radius: 1, Knock: &geom.Vec3{Y: 1}, Particle: registry.None, Sound: registry.None},
		&out.Particles{Type: 1, Count: 3},
		&out.Light{SkyMask: []uint64{2}, GlowEmpty: []uint64{1 << 25}, Sky: [][]byte{make([]byte, 2048)}},
		&out.Commands{Nodes: []out.CommandNode{{Redirect: -1, Children: []int32{1}}, {Kind: 2, Name: "n", Redirect: 0, Executable: true, AskServer: true,
			Parser: out.Parser{Type: "minecraft:entity", Flags: 3}}}},
	} {
		b, err := c.Append(nil, m)
		if err != nil {
			t.Fatal(err)
		}
		for p := range wire.Packets(b) {
			if _, err := r.Check(layout.Play, p); err != nil {
				t.Errorf("%T: %v", m, err)
			}
			for n := 1; n < len(p); n++ {
				if _, err := r.Check(layout.Play, p[:n]); err == nil {
					t.Errorf("%T: the first %d of %d bytes are accepted", m, n, len(p))
				}
			}
		}
	}
}

func TestRefused(t *testing.T) {
	refused(t, mini.Newest, []refusal{
		{"set_player_inventory", "00 01 00 00 00", "invalid item"},
		{"set_player_inventory", "00 01 01 02 00 02 07 02 08", "same component twice"},
		{"set_player_inventory", "00 01 7f 00 00", "outside of its registry"},
		{"cooldown", "01 61 00", "malformed identifier"},
		{"cooldown", "03 41 3a 62 00", "malformed identifier"},
		{"set_action_bar_text", "0a 00", "without content"},
		{"set_action_bar_text", "0a 08 0004 74657874 0001 61 03 0004 626f6c64 00000001 00", "not a boolean"},
		{"set_action_bar_text", "00", "not a component"},
		{"stop_sound", "04", "unknown flag"},
		{"set_entity_data", "01 00 63 00 ff", "out of range"},
		{"set_equipment", "01 80 00 00 00", "out of range"},
		{"player_position", "01" + strings.Repeat("00", 56) + "00000200", "unknown flag"},
		{"entity_position_sync", "01 01 00", "without steps"},
		{"map_item_data", "00 00 00 00 80 80 01 00 00", "out of range"},
		{"light_update", "00 00 01 01 00 00 00 00 00", "out of range"},
		{"light_update", "00 00 01 01 00 01 01 00 01 00 00", "out of range"},
		{"set_objective", "01 61 05", "out of range"},
		{"open_book", "02", "out of range"},
		{"move_entity_pos", "01 fe ff ff ff 0f 01", "out of range"},
		{"level_event", "000007d2" + strings.Repeat("00", 13), "no event"},
		{"entity_event", "00000001 04", "no event"},
	})
	refused(t, 776, []refusal{
		{"respawn", "00 13" + hex.EncodeToString([]byte("minecraft:overworld")) + "0000000000000000 04 ff 00 00 00 00 00 00", "out of range"},
		{"respawn", "00 13" + hex.EncodeToString([]byte("minecraft:overworld")) + "0000000000000000 00 fe 00 00 00 00 00 00", "out of range"},
		{"animate", "01 01", "out of range"},
		{"light_update", "00 00 01 0000000000000000 00 00 00 00 00", "out of range"},
		{"light_update", "00 00 01 0000000000000001 00 01 0000000000000001 00 01 0000", "out of range"},
		{"commands", "02 00 01 01 16 00 01 61 00 00 03 61 3a 62 00", "invalid command tree"},
		{"commands", "02 00 01 01 06 00 01 61 03 03 61 3a 62 00", "a registry that clients do not have"},
	})
	refused(t, 774, []refusal{{"set_player_team", "01 61 02 080000 00 00 00 16 080000 080000", "out of range"}, {"set_time", strings.Repeat("00", 16) + "02", "out of range"}})
}

type refusal struct{ name, body, why string }

func refused(t *testing.T, protocol int32, cases []refusal) {
	t.Helper()
	r := reader(t, mini.Data(protocol))
	names := layout.PacketNames(protocol)["play.clientbound"]
	for _, c := range cases {
		body, err := hex.DecodeString(strings.ReplaceAll(c.body, " ", ""))
		if err != nil {
			t.Fatal(err)
		}
		packet := append(wire.AppendVarInt(nil, int32(slices.Index(names, c.name))), body...)
		if _, err := r.Check(layout.Play, packet); err == nil || !strings.Contains(err.Error(), c.why) {
			t.Errorf("%s %s: %v, want %q", c.name, c.body, err, c.why)
		}
	}
}

// chunk encodes a chunk with a floor, a chest and a pillar of many states.
func chunk(t testing.TB, d *registry.Data) (packet []byte, dim layout.Dimension, want *world.Column) {
	t.Helper()
	arena, err := offheap.New[world.Class, world.Ref](16<<20, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { arena.Close() })
	states, err := world.NewStates(d)
	if err != nil {
		t.Fatal(err)
	}
	w := &world.Dimension{MinY: -64, Sections: 24}
	if err := w.Bind(arena, states); err != nil {
		t.Fatal(err)
	}
	c := w.NewColumn(geom.ChunkPos{X: 3, Z: -4})
	for i := range int32(256) {
		c.Set(i&15, -64, i>>4, mini.Bedrock)
		c.Set(i&15, 20+i%50, i>>4, registry.State(1+i%5))
		c.SetBiome(i&15, 0, i>>4, registry.ID(i%2))
	}
	c.Set(1, 100, 2, mini.Chest)
	c.PutEntity(&world.BlockEntity{Pos: geom.BlockPos{X: 49, Y: 100, Z: -62}})
	b, err := encoder(t, d).AppendChunk(nil, c)
	if err != nil {
		t.Fatal(err)
	}
	return b, layout.Dimension{MinY: w.MinY, Sections: w.Sections}, c
}

func readChunk(r *layout.Reader, packet []byte, dim layout.Dimension) (*layout.Chunk, error) {
	if _, err := r.Check(layout.Play, packet); err != nil {
		return nil, err
	}
	r.Take(8)
	c, err := r.ReadChunk(dim)
	if err != nil {
		return nil, err
	}
	return c, r.Close()
}

func TestChunk(t *testing.T) { eachVersion(t, testChunk) }

func testChunk(t *testing.T, d *registry.Data) {
	r := reader(t, d)
	packet, dim, want := chunk(t, d)
	c, err := readChunk(r, packet, dim)
	if err != nil {
		t.Fatal(err)
	}
	for i := range c.Sections {
		for cell := range 4096 {
			if got, want := c.Sections[i].At(cell), want.StateAt(i+1, cell); got != want {
				t.Fatalf("section %d cell %d is %d, want %d", i, cell, got, want)
			}
		}
	}
	accepted, tried := 0, 0
	for i := 1; i < len(packet); i += 7 {
		damaged := slices.Clone(packet)
		damaged[i] ^= 1
		tried++
		if _, err := readChunk(r, damaged, dim); err == nil {
			accepted++
		}
	}
	// Other biomes, light and blocks of the same kind are as good as the right ones.
	if accepted > tried/2 {
		t.Errorf("%d of %d damaged chunks are accepted", accepted, tried)
	}
	t.Logf("%d of %d damaged chunks are accepted", accepted, tried)
	if _, err := readChunk(r, packet, layout.Dimension{MinY: 0, Sections: 16}); err == nil {
		t.Error("a chunk of another world is accepted")
	}
}

// TestPalettes reads a chunk of one section that is empty except for the containers of the test.
func TestPalettes(t *testing.T) { eachVersion(t, testPalettes) }

func testPalettes(t *testing.T, d *registry.Data) {
	r := reader(t, d)
	const air, oneBiome = "\x00\x00", "\x00\x00"
	words := func(cells, bits int) string { return strings.Repeat("\x00", (cells+64/bits-1)/(64/bits)*8) }
	cells := func(bits int) string { return words(4096, bits) }
	climates := func(bits int) string { return words(d.BiomeSize, bits) }
	counts := "\x00\x00\x00\x00"
	if d.Version.Protocol == 774 {
		counts = counts[2:]
	}
	for _, c := range []struct {
		name, containers, why string
		biomes                int
	}{
		{"single values", air + oneBiome, "", 2},
		{"palettes", "\x04\x01\x00" + cells(4) + "\x01\x02\x00\x01" + climates(1), "", 2},
		{"direct values", "\x10" + cells(3) + "\x09" + climates(1), "", 2},
		{"empty palette of blocks", "\x04\x00" + cells(4) + oneBiome, "an empty palette", 2},
		{"empty palette of biomes", air + "\x01\x00" + climates(1), "an empty palette", 2},
		{"direct values of the only biome", air + "\x09" + climates(1), "there is only one", 1},
		{"narrow palette", "\x03\x01\x00" + cells(3) + oneBiome, "a palette of 3 bits", 2},
		{"cell outside of the palette", "\x04\x01\x00\x10" + cells(4)[1:] + oneBiome, "the highest value is 0", 2},
	} {
		r.Learn("minecraft:worldgen/biome", c.biomes)
		var w wire.Writer
		w.VarInt(int32(slices.Index(d.Packets["play.clientbound"], "level_chunk_with_light")))
		w.Raw(make([]byte, 8))
		w.VarInt(3)
		for _, kind := range []int32{1, 4, 5} {
			w.VarInt(kind)
			w.VarInt(22)
			w.Raw(make([]byte, 22*8))
		}
		w.String(counts + c.containers)
		w.Raw(make([]byte, 7))
		_, err := readChunk(r, w.B, layout.Dimension{Sections: 1})
		if c.why == "" && err != nil || c.why != "" && (err == nil || !strings.Contains(err.Error(), c.why)) {
			t.Errorf("%s: %v, want %q", c.name, err, c.why)
		}
	}
}

func TestClientRegistrySizes(t *testing.T) {
	d := mini.Data(mini.Newest)
	// The first server-only state takes 16 bits. The client still reads 15.
	const first = 1 << 15
	d.States = append(d.States, make([]registry.StateInfo, first+1-len(d.States))...)
	d.StateBits = 15
	d.DisplayStates = []uint16{uint16(mini.Bedrock)}
	for i := range 257 {
		d.States[first-i] = d.States[mini.Bedrock]
	}
	items := d.Reg["minecraft:item"]
	hidden := len(items.Keys)
	items.Keys = append(items.Keys, "example:wand")
	items.Display = []registry.ID{1}
	_, dim, column := chunk(t, d)
	for i := range int32(257) {
		column.Set(i&15, 48+i>>8, i>>4&15, registry.State(first-i))
	}
	packet, err := encoder(t, d).AppendChunk(nil, column)
	if err != nil {
		t.Fatal(err)
	}
	got, err := readChunk(reader(t, d), packet, dim)
	if err != nil {
		t.Fatal(err)
	}
	s := &got.Sections[(48-dim.MinY)/16]
	if s.At(0) != mini.Bedrock || s.At(1) != first-1 || s.At(256) != first-256 {
		t.Fatalf("wrong direct palette: %d, %d, %d", s.At(0), s.At(1), s.At(256))
	}

	checkItem := func(id int) error {
		var w wire.Writer
		w.VarInt(int32(slices.Index(d.Packets["play.clientbound"], "set_cursor_item")))
		w.VarInt(1)
		w.VarInt(int32(id))
		w.VarInt(0)
		w.VarInt(0)
		_, err := reader(t, d).Check(layout.Play, w.B)
		return err
	}
	if err := checkItem(hidden - 1); err != nil {
		t.Fatal(err)
	}
	if err := checkItem(hidden); err == nil {
		t.Fatal("accepted a server-only item id")
	}
}

func TestBind(t *testing.T) {
	for _, c := range []struct {
		want   string
		change func(*registry.Data)
	}{
		{"has protocol 778", func(d *registry.Data) { d.Version.Protocol = 778 }},
		{"packets of", func(d *registry.Data) { d.Version.Protocol = 777 }},
		{"packets of play.clientbound differ", func(d *registry.Data) { d.Packets["play.clientbound"][5] = "x" }},
		{"no registry minecraft:menu", func(d *registry.Data) { delete(d.Reg, "minecraft:menu") }},
		{"no layout of minecraft:shiny in data_component_type", func(d *registry.Data) {
			r := d.Reg["minecraft:data_component_type"]
			r.Keys = append(r.Keys, "minecraft:shiny")
		}},
		{"no numbers of the events", func(d *registry.Data) { d.LevelEvents = nil }},
		{"no layout of the entity data type mood", func(d *registry.Data) { d.Enums["EntityDataSerializer"] = []string{"mood"} }},
	} {
		d := mini.Data(mini.Newest)
		c.change(d)
		if _, err := layout.Bind(d); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("got %v, want %q", err, c.want)
		}
	}
}

func TestChecksDoNotAllocate(t *testing.T) { eachVersion(t, testAllocations) }

func testAllocations(t *testing.T, d *registry.Data) {
	r, c := reader(t, d), encoder(t, d)
	for _, m := range []out.Message{&out.EntityMove{ID: 1, HasPos: true, HasRot: true}, &out.EntityHead{ID: 1}, &out.EntitySync{ID: 1}, &out.EntityVelocity{ID: 1},
		&out.BlockChange{State: 1}, &out.SectionChange{Cells: []out.Cell{{State: 1}, {Index: 1}}}, &out.KeepAlive{}} {
		b, err := c.Append(nil, m)
		if err != nil {
			t.Fatal(err)
		}
		if n := testing.AllocsPerRun(100, func() { r.Check(layout.Play, b) }); n != 0 {
			t.Errorf("%T: %v allocations", m, n)
		}
	}
}

func BenchmarkCheckMove(b *testing.B) {
	d := mini.Data(mini.Newest)
	r := reader(b, d)
	p, err := encoder(b, d).Append(nil, &out.EntityMove{ID: 300, HasPos: true, HasRot: true})
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		r.Check(layout.Play, p)
	}
}

func BenchmarkReadChunk(b *testing.B) {
	d := mini.Data(mini.Newest)
	r := reader(b, d)
	p, dim, _ := chunk(b, d)
	b.ReportAllocs()
	for b.Loop() {
		if _, err := readChunk(r, p, dim); err != nil {
			b.Fatal(err)
		}
	}
}

func FuzzCheck(f *testing.F) {
	var readers []*layout.Reader
	var extent layout.Dimension
	chunks := map[*layout.Reader]int{}
	for i, protocol := range layout.Protocols() {
		d := mini.Data(protocol)
		r := reader(f, d)
		p, dim, _ := chunk(f, d)
		readers, extent = append(readers, r), dim
		chunks[r] = slices.Index(d.Packets["play.clientbound"], "level_chunk_with_light")
		f.Add(uint8(i), uint8(layout.Play), p)
		f.Add(uint8(i), uint8(layout.Login), []byte{2, 1})
	}
	f.Fuzz(func(_ *testing.T, version, state uint8, packet []byte) {
		s, r := layout.State(state%3), readers[int(version)%len(readers)]
		if id, err := r.Check(s, packet); err == nil && s == layout.Play && int(id) == chunks[r] {
			readChunk(r, packet, extent)
		}
	})
}
