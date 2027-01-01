package building

import (
	"os"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// packFiles reads the files of a data pack out of the version pack.
type packFiles struct{ p *Planner }

func (s packFiles) JSON(kind, id string) ([]byte, error) { return nil, os.ErrNotExist }

func (s packFiles) Structure(id string) ([]byte, error) {
	if raw, ok := s.p.Data.File("data/minecraft/structure/" + id[len("minecraft:"):] + ".nbt"); ok {
		return raw, nil
	}
	return nil, os.ErrNotExist
}

// layTemplates returns three templates of different size, from the files of the version pack: an igloo, a shipwreck and a house of a village.
func layTemplates(tb testing.TB) (p *Planner, l []*template) {
	tb.Helper()
	p = drawnPlanner(tb)
	p.templates = map[string]*template{}
	p.Files = packFiles{p}
	for _, id := range []string{"igloo/top", "shipwreck/with_mast", "village/plains/houses/plains_temple_3"} {
		t, err := p.template("minecraft:" + id)
		if err != nil {
			tb.Fatal(err)
		}
		data := 0
		for _, one := range t.cells.data {
			if one != nil {
				data++
			}
		}
		if t.cells.len() == 0 {
			tb.Fatalf("%s has no blocks", id)
		}
		tb.Logf("%s: %d cells of %d palettes, %d entities, %d with data, %d marks, %d jigsaws", id, t.cells.len(), len(t.Palettes), len(t.Bodies), data, len(t.marks), len(t.jigsaws))
		l = append(l, t)
	}
	return p, l
}

// placeLay lays a template as the game does it for a piece of a structure that is one file: loose, and with the structure blocks left out.
func placeLay(p *Planner, t *template, j *job) {
	j.lay(t, posture{}, geom.BlockPos{}, p.marked, false, true)
}

// plainTemplates reads the templates of the game that are large enough and have neither an entity nor a block that holds something.
func plainTemplates(tb testing.TB, names ...string) (p *Planner, l []*template) {
	tb.Helper()
	p = drawnPlanner(tb)
	p.templates = map[string]*template{}
	p.Files = packFiles{p}
	for _, name := range names {
		t2, err := p.template(name)
		if err != nil {
			tb.Fatal(err)
		}
		if len(t2.cells.data) > 0 || len(t2.Bodies) > 0 {
			tb.Fatalf("%s holds something", name)
		}
		l = append(l, t2)
	}
	return p, l
}

// TestLayWithoutAllocs lays templates without entities and without loot again and again. After the first time they make nothing: the scratch
// of the job is used again.
func TestLayWithoutAllocs(t *testing.T) {
	p, l := plainTemplates(t, "minecraft:end_city/base_roof", "minecraft:end_city/tower_base", "minecraft:trial_chambers/corridor/addon/wall")
	a := flatArea(p.book.Facts, 200)
	for _, t2 := range l {
		j := &job{p: p, a: a, r: random.NewXoroshiro(3), box: Box{0, -63, 0, 15, 319, 15}}
		placeLay(p, t2, j)
		a.Chunks[4].Loose, a.Chunks[4].Ticks, a.Chunks[4].Tiles = a.Chunks[4].Loose[:0], a.Chunks[4].Ticks[:0], a.Chunks[4].Tiles[:0]
		if n := testing.AllocsPerRun(50, func() { placeLay(p, t2, j) }); n != 0 {
			t.Errorf("%s: laying it takes %v allocations", t2.id, n)
		}
	}
}

func BenchmarkLay(b *testing.B) {
	p, l := layTemplates(b)
	a := flatArea(p.book.Facts, 200)
	for _, t := range l {
		name := t.id[strings.IndexByte(t.id, ':')+1:]
		b.Run(name, func(b *testing.B) {
			j := &job{p: p, a: a, r: random.NewXoroshiro(3), box: Box{0, -63, 0, 15, 319, 15}}
			b.ReportAllocs()
			for b.Loop() {
				placeLay(p, t, j)
				a.Chunks[4].Loose, a.Chunks[4].Ticks, a.Chunks[4].Tiles = a.Chunks[4].Loose[:0], a.Chunks[4].Ticks[:0], a.Chunks[4].Tiles[:0]
			}
		})
	}
}
