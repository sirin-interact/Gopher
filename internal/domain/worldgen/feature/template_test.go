package feature

import (
	"encoding/json"
	"errors"
	"io/fs"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/structure"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// boxed are files with the blocks of structures.
type boxed map[string][]byte

func (boxed) JSON(kind, id string) ([]byte, error) { return nil, fs.ErrNotExist }

func (b boxed) Structure(id string) ([]byte, error) {
	if f, ok := b[id]; ok {
		return f, nil
	}
	return nil, fs.ErrNotExist
}

// row is a file with blocks along x.
func row(tb testing.TB, f *Facts, blocks ...string) []byte {
	tb.Helper()
	s := &structure.Structure{Size: geom.BlockPos{X: int32(len(blocks)), Y: 1, Z: 1}, Palettes: [][]registry.State{nil}}
	for i, b := range blocks {
		state, err := f.Parse(b)
		if err != nil {
			tb.Fatal(err)
		}
		s.Palettes[0] = append(s.Palettes[0], registry.State(state))
		s.Cells = append(s.Cells, structure.Cell{At: geom.BlockPos{X: int32(i)}, Kind: int32(i)})
	}
	raw, err := structure.Pack(structure.Write(f.Data, s, ""))
	if err != nil {
		tb.Fatal(err)
	}
	return raw
}

func templateOf(tb testing.TB, f *Facts, form string, blocks ...string) (Feature, error) {
	tb.Helper()
	return NewBook(f, boxed{"lab:row": row(tb, f, blocks...)}).Feature(json.RawMessage(form))
}

const oneRow = `{"type":"template","templates":[{"data":{"id":"lab:row"},"weight":1}]}`

// TestTemplateTurnsAroundItsMiddle puts a row of five down until all four ways were seen: the middle block never moves.
func TestTemplateTurnsAroundItsMiddle(t *testing.T) {
	f := realFacts(t)
	p, err := templateOf(t, f, oneRow, "minecraft:gold_block", "minecraft:dirt", "minecraft:glass", "minecraft:dirt", "minecraft:dirt")
	if err != nil {
		t.Fatal(err)
	}
	gold, _ := f.Parse("minecraft:gold_block")
	glass, _ := f.Parse("minecraft:glass")
	seen := map[[2]int32]bool{}
	for seed := range int64(40) {
		a := flatArea(f, 60)
		if !p.Place(a, random.NewXoroshiro(seed), 8, 70, 8) || a.Get(8, 70, 8) != glass {
			t.Fatalf("seed %d: the middle is not at the place", seed)
		}
		for _, d := range [][2]int32{{-2, 0}, {0, -2}, {2, 0}, {0, 2}} {
			if a.Get(8+d[0], 70, 8+d[1]) == gold {
				seen[d] = true
			}
		}
	}
	if len(seen) != 4 {
		t.Errorf("the first block was only at %v", seen)
	}
}

// TestTemplateTakesThreeNumbers holds what comes after a template in its place.
func TestTemplateTakesThreeNumbers(t *testing.T) {
	f := realFacts(t)
	p, err := templateOf(t, f, oneRow, "minecraft:stone")
	if err != nil {
		t.Fatal(err)
	}
	used, same := random.NewLegacy(5), random.NewLegacy(5)
	p.Place(flatArea(f, 60), used, 8, 70, 8)
	same.Consume(3)
	if got, want := used.Int(), same.Int(); got != want {
		t.Errorf("the next number is %d, want %d", got, want)
	}
}

// TestTemplateWakes looks at the blocks that fall or run, in the template and beside it, and at slabs that take the water of the sea.
func TestTemplateWakes(t *testing.T) {
	f := realFacts(t)
	p, err := templateOf(t, f, oneRow, "minecraft:sandstone_slab", "minecraft:sand", "minecraft:stone")
	if err != nil {
		t.Fatal(err)
	}
	a := flatArea(f, 60)
	water, _ := f.Parse("minecraft:water")
	wet, _ := f.Parse("minecraft:sandstone_slab[waterlogged=true]")
	for y := int32(60); y < 64; y++ {
		for x := int32(0); x < 16; x++ {
			for z := int32(0); z < 16; z++ {
				a.Set(x, y, z, water)
			}
		}
	}
	p.Place(a, random.NewXoroshiro(1), 8, 63, 8)
	slabs, sand, fluids := 0, 0, 0
	for _, k := range a.Chunks[4].Ticks {
		switch s := a.Get(k.X, k.Y, k.Z); {
		case s == wet && k.Fluid:
			slabs++
		case k.Fluid:
			fluids++
		default:
			sand++
		}
	}
	if slabs != 1 || sand != 1 || fluids != 11 { // eight places beside the row and three below it
		t.Errorf("%d slabs, %d sand and %d places of water are looked at, want 1, 1 and 11", slabs, sand, fluids)
	}
}

// TestTemplateLoot gives every block of a kind a table and a seed that comes from its place alone.
func TestTemplateLoot(t *testing.T) {
	f := realFacts(t)
	form := `{"type":"template","templates":[{"data":{"id":"lab:row"},"weight":1}],"processors":{"processors":[{"processor_type":"rule","rules":[
		{"block_entity_modifier":{"type":"append_loot","loot_table":"lab:loot"},"input_predicate":{"block":"suspicious_sand","predicate_type":"block_match"},
		"location_predicate":{"predicate_type":"always_true"},"output_state":"suspicious_sand"}]}]}}`
	p, err := templateOf(t, f, form, "minecraft:suspicious_sand")
	if err != nil {
		t.Fatal(err)
	}
	a := flatArea(f, 60)
	p.Place(a, random.NewXoroshiro(1), 8, 69, 8)
	d := a.Tile(8, 69, 8)
	if d == nil {
		t.Fatal("no loot")
	}
	table, _ := d.String("LootTable")
	seed, _ := d.Int64("LootTableSeed")
	if table != "lab:loot" || seed != 5310785517984955222 { // from a well of the game
		t.Errorf("%s with the seed %d", table, seed)
	}
	if _, err := templateOf(t, f, `{"type":"template","templates":[{"data":{"id":"lab:row"}}],"processors":{"processors":[{"processor_type":"gravity"}]}}`, "minecraft:stone"); !errors.Is(err, ErrUnsupported) {
		t.Errorf("another processor: %v", err)
	}
}

func BenchmarkTemplate(b *testing.B) {
	f := realFacts(b)
	p, err := templateOf(b, f, oneRow, "minecraft:stone", "minecraft:dirt", "minecraft:glass", "minecraft:oak_log", "minecraft:stone")
	if err != nil {
		b.Fatal(err)
	}
	a := flatArea(f, 60)
	var r random.Source = random.NewXoroshiro(1)
	b.ReportAllocs()
	for b.Loop() {
		p.Place(a, r, 8, 70, 8)
	}
}
