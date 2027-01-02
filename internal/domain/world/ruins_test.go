package world

import (
	"reflect"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

type ruined map[geom.ChunkPos]*Column

func TestRuins(t *testing.T) {
	piece := func(b ...int32) *nbt.Compound { return nbt.NewCompound().Put("id", "minecraft:jigsaw").Put("BB", b) }
	start := nbt.NewCompound().Put("id", "minecraft:village_plains").Put("ChunkX", int32(-1)).Put("ChunkZ", int32(2)).
		Put("Children", nbt.NewList(nbt.CompoundKind, piece(-16, 60, 32, -10, 70, 40), piece(-9, 60, 32, 20, 66, 40)))
	home, near := geom.ChunkPos{X: -1, Z: 2}, geom.ChunkPos{X: 0, Z: 2}
	structures := func(starts, references *nbt.Compound) *nbt.Compound {
		return nbt.NewCompound().Put("structures", nbt.NewCompound().Put("starts", starts).Put("References", references))
	}
	around := nbt.NewCompound().Put("minecraft:village_plains", []int64{int64(uint32(home.X)) | int64(home.Z)<<32})
	land := ruined{
		home: {Pos: home, Status: Full, Extra: structures(nbt.NewCompound().Put("minecraft:village_plains", start).Put("minecraft:mineshaft", nbt.NewCompound().Put("id", "INVALID")), around)},
		near: {Pos: near, Status: Full, Extra: structures(nbt.NewCompound(), around)},
	}
	r, ok := land[home].Ruin("minecraft:village_plains")
	if !ok || r.Name != "minecraft:village_plains" || len(r.Pieces) != 2 || r.Box != (Extent{geom.BlockPos{X: -16, Y: 60, Z: 32}, geom.BlockPos{X: 20, Y: 70, Z: 40}}) {
		t.Fatalf("%+v", r)
	}
	if _, ok := land[home].Ruin("minecraft:mineshaft"); ok {
		t.Error("a structure without pieces")
	}
	view := columns{land}
	for _, x := range []struct {
		at   geom.BlockPos
		want int
	}{{geom.BlockPos{X: 5, Y: 63, Z: 35}, 1}, {geom.BlockPos{X: 5, Y: 69, Z: 35}, 0}, {geom.BlockPos{X: -12, Y: 69, Z: 35}, 1}, {geom.BlockPos{X: 900, Y: 63, Z: 35}, 0}} {
		if got := RuinsAt(view, x.at, nil); len(got) != x.want {
			t.Errorf("%v is in %d structures", x.at, len(got))
		}
	}
	if got := RuinsAt(view, geom.BlockPos{X: 5, Y: 63, Z: 35}, func(string) bool { return false }); got != nil {
		t.Errorf("nobody asked for %v", got)
	}
}

// allRuins reads every structure that begins in a chunk.
func allRuins(c *Column) (list []Ruin) {
	all, _ := c.Extra.Compound("structures")
	starts, _ := all.Compound("starts")
	for name, v := range starts.All() {
		start, _ := v.(*nbt.Compound)
		children, _ := start.List("Children")
		if children == nil {
			continue
		}
		r := Ruin{Name: name}
		for _, v := range children.Items {
			piece, _ := v.(*nbt.Compound)
			raw, _ := piece.Get("BB")
			b, _ := raw.([]int32)
			if len(b) != 6 {
				continue
			}
			box := Extent{geom.BlockPos{X: b[0], Y: b[1], Z: b[2]}, geom.BlockPos{X: b[3], Y: b[4], Z: b[5]}}
			if r.Pieces == nil {
				r.Box = box
			}
			r.Box.Min = geom.BlockPos{X: min(r.Box.Min.X, box.Min.X), Y: min(r.Box.Min.Y, box.Min.Y), Z: min(r.Box.Min.Z, box.Min.Z)}
			r.Box.Max = geom.BlockPos{X: max(r.Box.Max.X, box.Max.X), Y: max(r.Box.Max.Y, box.Max.Y), Z: max(r.Box.Max.Z, box.Max.Z)}
			r.Pieces = append(r.Pieces, box)
		}
		if len(r.Pieces) > 0 {
			list = append(list, r)
		}
	}
	return list
}

func TestRuinsAreAsInAllOfTheChunk(t *testing.T) {
	r := seeded(13, 14)
	names := []string{"a", "b", "c", "d"}
	found := 0
	for range 300 {
		land := ruined{}
		for x := range int32(3) {
			starts, references := nbt.NewCompound(), nbt.NewCompound()
			for _, name := range names {
				start, pieces := nbt.NewCompound(), nbt.NewList(nbt.CompoundKind)
				for range r.IntN(6) {
					low := []int32{r.Int32N(48), r.Int32N(40), r.Int32N(16)}
					box := append(low, low[0]+r.Int32N(20), low[1]+r.Int32N(20), low[2]+r.Int32N(10))
					pieces.Append(nbt.NewCompound().Put("BB", box[:6-r.IntN(8)/7]))
				}
				if r.IntN(5) > 0 {
					start.Put("Children", pieces)
				}
				if r.IntN(5) > 0 {
					starts.Put(name, start)
				}
				places := []int64{}
				for range r.IntN(4) {
					places = append(places, r.Int64N(4)) // one of them is not loaded
				}
				references.Put(name, places)
			}
			p := geom.ChunkPos{X: x}
			land[p] = &Column{Pos: p, Status: Full, Extra: nbt.NewCompound().Put("structures", nbt.NewCompound().Put("starts", starts).Put("References", references))}
		}
		for _, c := range land {
			all := allRuins(c)
			for _, name := range names {
				got, ok := c.Ruin(name)
				i := slices.IndexFunc(all, func(r Ruin) bool { return r.Name == name })
				if ok != (i >= 0) || ok && !reflect.DeepEqual(got, all[i]) {
					t.Fatalf("%s is %+v, want %+v", name, got, all)
				}
			}
		}
		wanted := func(name string) bool { return name != "c" }
		for range 20 {
			at := geom.BlockPos{X: r.Int32N(48), Y: r.Int32N(60), Z: r.Int32N(16)}
			var want []Ruin
			for name, p := range land[at.Chunk()].RuinsAround(wanted) {
				if from := land[p]; from != nil {
					for _, r := range allRuins(from) {
						if r.Name == name && slices.ContainsFunc(r.Pieces, func(piece Extent) bool { return piece.Has(at) }) {
							want = append(want, r)
						}
					}
				}
			}
			found += len(want)
			if got := RuinsAt(columns{land}, at, wanted); !reflect.DeepEqual(got, want) {
				t.Fatalf("at %v are %+v, want %+v", at, got, want)
			}
		}
	}
	if found < 100 {
		t.Errorf("only %d structures at all places", found)
	}
}

// ruinedColumn has structures of one piece that begin in it, and refers to chunks where others do.
func ruinedColumn(w *World, p geom.ChunkPos, begins []string, from map[string][]geom.ChunkPos) *Column {
	starts, references := nbt.NewCompound(), nbt.NewCompound()
	for i, name := range begins {
		box := []int32{p.X * 16, int32(10 * i), p.Z * 16, p.X*16 + 99, int32(10*i + 5), p.Z*16 + 15}
		starts.Put(name, nbt.NewCompound().Put("Children", nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("BB", box))))
	}
	for name, list := range from {
		var places []int64
		for _, at := range list {
			places = append(places, int64(uint32(at.X))|int64(at.Z)<<32)
		}
		references.Put(name, places)
	}
	c := w.Dim.NewColumn(p)
	c.Extra = nbt.NewCompound().Put("structures", nbt.NewCompound().Put("starts", starts).Put("References", references))
	return c
}

func TestRuinsOfChunksThatAreNotLoaded(t *testing.T) {
	w, _ := testWorld(t, 4)
	home, far, farther := geom.ChunkPos{X: -2, Z: -3}, geom.ChunkPos{X: 3, Z: -3}, geom.ChunkPos{X: 4, Z: -3}
	refers := map[string][]geom.ChunkPos{"fort": {home}, "mine": {home}, "lost": {{X: 9, Z: 9}}}
	add := func(c *Column) *Column { t.Helper(); must(t, w.Add(c)); return c }
	found := func(what string, want ...string) {
		t.Helper()
		var got []string
		for _, y := range []int32{2, 12, 22} {
			for _, r := range RuinsAt(w, geom.BlockPos{X: 50, Y: y, Z: -40}, nil) {
				if len(r.Pieces) != 1 || r.Pieces[0] != r.Box {
					t.Errorf("%s: %+v", what, r)
				}
				got = append(got, r.Name)
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: %q, not %q", what, got, want)
		}
	}
	add(ruinedColumn(w, far, nil, refers))
	found("nobody knows the start")
	add(ruinedColumn(w, home, []string{"fort", "mine"}, map[string][]geom.ChunkPos{"fort": {home}}))
	found("the start is loaded", "fort", "mine")
	w.Remove(home)
	found("the start has gone", "fort", "mine")
	add(ruinedColumn(w, farther, nil, refers))
	w.Remove(far)
	add(ruinedColumn(w, far, nil, refers))
	found("somebody has referred to it all the time", "fort", "mine")
	w.Remove(far)
	w.Remove(farther)
	if len(w.begun) != 0 {
		t.Errorf("%d starts are kept for nobody", len(w.begun))
	}
	add(ruinedColumn(w, far, nil, refers))
	found("everybody has gone meanwhile")
	w.Remove(far)

	c := ruinedColumn(w, far, nil, refers)
	c.Learn(home, ruinedColumn(w, home, []string{"fort"}, nil).Ruins())
	add(c)
	found("the files know it", "fort")
	unfinished := w.Dim.NewColumn(home)
	unfinished.Status = Partial
	add(unfinished)
	found("the chunk of the start is not finished", "fort")
	w.Remove(home)
	found("it has gone again", "fort")
	add(ruinedColumn(w, home, []string{"ship", "mine"}, nil))
	found("the world knows better than the files", "mine")
	for _, x := range []struct {
		at         geom.BlockPos
		margin     int32
		piece, box bool
	}{{geom.BlockPos{X: 67, Y: 15, Z: -33}, 0, true, true}, {geom.BlockPos{X: 68, Y: 15, Z: -33}, 0, false, false}, {geom.BlockPos{X: 68, Y: 15, Z: -33}, 1, false, true}, {geom.BlockPos{X: 69, Y: 15, Z: -33}, 1, false, false}} {
		for _, loaded := range []bool{true, false} {
			if !loaded {
				w.Remove(home)
			}
			if piece, box := Reaches(w, home, "mine", x.at, x.margin); piece != x.piece || box != x.box {
				t.Errorf("%v with %d around it, loaded %v: %v %v", x.at, x.margin, loaded, piece, box)
			}
		}
		add(ruinedColumn(w, home, []string{"ship", "mine"}, nil))
	}
}

// BenchmarkRuinsAt looks for a stronghold beside which other structures begin, as a player outside of its rooms does.
func BenchmarkRuinsAt(b *testing.B) {
	starts, references := nbt.NewCompound(), nbt.NewCompound()
	for _, name := range []string{"minecraft:mineshaft", "minecraft:stronghold", "minecraft:village_plains"} {
		pieces := nbt.NewList(nbt.CompoundKind)
		for i := range int32(80) {
			pieces.Append(nbt.NewCompound().Put("id", "x").Put("GD", int32(0)).Put("O", int32(1)).Put("BB", []int32{i, i, 0, i + 5, i + 4, 10}))
		}
		starts.Put(name, nbt.NewCompound().Put("Children", pieces))
		references.Put(name, []int64{0})
	}
	land := ruined{{}: {Status: Full, Extra: nbt.NewCompound().Put("structures", nbt.NewCompound().Put("starts", starts).Put("References", references))}}
	b.ReportAllocs()
	for b.Loop() {
		if RuinsAt(columns{land}, geom.BlockPos{X: 1, Y: 200}, func(name string) bool { return name == "minecraft:stronghold" }) != nil {
			b.Fatal("it is far below")
		}
	}
}

// columns has chunks without blocks.
type columns struct{ m ruined }

func (columns) Get(geom.BlockPos) (s registry.State, ok bool)                   { return 0, false }
func (columns) Set(geom.BlockPos, registry.State) (old registry.State, ok bool) { return 0, false }
func (c columns) Column(p geom.ChunkPos) *Column                                { return c.m[p] }
