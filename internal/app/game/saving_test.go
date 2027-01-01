package game

import (
	"bytes"
	"errors"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/encounters"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

type recordSaves struct {
	port.LevelStore
	files []storedKey
	fail  *world.Dimension
}

func (r *recordSaves) PutSaved(d *world.Dimension, name key.Key, _ *nbt.Compound) error {
	r.files = append(r.files, storedKey{d.Key, name})
	if d == r.fail {
		return errors.New("failed to write")
	}
	return nil
}

func (*recordSaves) Save(*port.LevelInfo) error { return nil }

// The files of two dimensions can share a name on disk. A write to either
// must repeat both, in order, and a failed file must be tried again.
func TestSharedSavesRetryAndPreserveBytes(t *testing.T) {
	store := &recordSaves{}
	s := &levels{LevelStore: store}
	main, other := &world.Dimension{Key: overworld}, &world.Dimension{Key: theNether}
	a, b := nbt.NewCompound().Put("size", int32(10)), nbt.NewCompound().Put("size", int32(20))
	first, second := storedKey{other.Key, borderData}, storedKey{main.Key, borderData}
	clock := storedKey{main.Key, clocksData}
	save := func(seq uint64, fail *world.Dimension, want ...storedKey) {
		t.Helper()
		store.fail, store.files = fail, nil
		x := &snapshot{seq: seq}
		x.add(other, borderData, a)
		x.add(main, borderData, b)
		x.add(main, clocksData, nbt.NewCompound().Put("day", int64(77)))
		if err := s.write(x); (err != nil) != (fail != nil) || !slices.Equal(store.files, want) {
			t.Fatalf("save %d wrote %v, want %v, error %v", seq, store.files, want, err)
		}
	}
	save(1, nil, first, second, clock)
	save(2, nil)
	a.Put("size", int32(11))
	save(3, main, first, second)
	if _, ok := s.stored[second]; ok || s.written != 2 {
		t.Fatal("remembered an unsuccessful write")
	}
	save(3, nil, first, second)
	save(4, nil)
	b.Put("size", int32(21))
	save(2, nil) // late
	save(5, nil, first, second)
	if !bytes.Equal(s.stored[first], nbt.Encode(nil, "", a)) || !bytes.Equal(s.stored[second], nbt.Encode(nil, "", b)) {
		t.Fatal("a comparison overwrote saved bytes")
	}
}

// A large file outgrows the comparison scratch space. Smaller files before
// and after it still need their own bytes until all the writes are finished.
func TestSavedDataOfDifferentSizes(t *testing.T) {
	s := levels{LevelStore: &recordSaves{}}
	d := &world.Dimension{Key: overworld}
	x := &snapshot{seq: 1}
	for i, name := range []key.Key{borderData, valuesData, clocksData} {
		n := []int{500, 512 << 10, 300}[i]
		x.add(d, name, nbt.NewCompound().Put("payload", bytes.Repeat([]byte{byte(i + 1)}, n)))
	}
	if err := s.write(x); err != nil {
		t.Fatal(err)
	}
	if cap(s.compare) > 64<<10 {
		t.Fatal("kept the oversize buffer")
	}
	for _, file := range x.data {
		if !bytes.Equal(s.stored[file.key()], nbt.Encode(nil, "", file.body)) {
			t.Errorf("wrong bytes for %s", file.name)
		}
	}
	if got := s.changed(x.data); len(got) != 0 {
		t.Errorf("rewrote %d unchanged files", len(got))
	}
}

func savedLand(t testing.TB) (*Game, *land) {
	t.Helper()
	d := newDisk(testData())
	g := &Game{data: d.data}
	items, err := item.NewCatalog(d.data)
	if err != nil {
		t.Fatal(err)
	}
	g.encounters, err = encounters.New(encounters.Env{Data: d.data, Items: items, Warn: func(string, ...any) {}})
	if err != nil {
		t.Fatal(err)
	}
	g.levels = &levels{game: g, LevelStore: &d.levels, info: &d.levels.Info}
	l := &land{dim: d.home, level: &tick.Level{Dim: d.home}, seed: -7531, generator: nbt.NewCompound().Put("type", "minecraft:noise").Put("settings", "minecraft:nether")}
	if err := l.load(g.levels, g); err != nil {
		t.Fatal(err)
	}
	g.lands = []*land{l}
	return g, l
}

func TestLandSnapshotsStayIndependent(t *testing.T) {
	g, l := savedLand(t)
	l.ruleData = nbt.NewCompound().Put("plugin:other", int32(42))
	l.wallData = nbt.NewCompound().Put("extra", "preserve")
	const name = "minecraft:respawn_radius"
	id := g.data.ID(ruleRegistry, name)
	a, b := l.saveRules(g.data), l.saveBorder()
	was, size := l.rules[id], l.border.Size
	(rules{g}).SetRule(l.level, name, was+1)
	l.border.Size--
	c, d := l.saveRules(g.data), l.saveBorder()
	if n, _ := a.Int32(name); n != was || number(b, "size", 0) != size {
		t.Fatal("changed an outstanding snapshot")
	}
	if n, _ := c.Int32(name); n != was+1 || number(d, "size", 0) != size-1 || !c.Has("plugin:other") || !d.Has("extra") {
		t.Fatal("stale or incomplete rules or border")
	}
	if got := (scenery{g}).Login(l.level).Spawn; got.Seed != veiled(l.seed) || got.Flat || got.SeaLevel != 32 {
		t.Fatalf("unexpected spawn %+v", got)
	}
}

func TestLoginFollowsTheCurrentGenerator(t *testing.T) {
	g, l := savedLand(t)
	login := scenery{g}
	check := func(flat bool, sea int32) {
		t.Helper()
		if got := login.Login(l.level).Spawn; got.Flat != flat || got.SeaLevel != sea || got.Seed != veiled(l.seed) {
			t.Fatalf("spawn %+v, want flat %t and sea %d", got, flat, sea)
		}
	}
	check(false, 32)
	l.generator = nbt.NewCompound().Put("type", "minecraft:flat")
	check(true, flatSeaLevel)
	l.generator.Put("type", "minecraft:noise").Put("settings", "minecraft:nether")
	check(false, 32)
}

func TestUnchangedLandDoesNotAllocate(t *testing.T) {
	g, l := savedLand(t)
	x := &snapshot{seq: 1}
	x.add(l.dim, rulesData, l.saveRules(g.data))
	x.add(l.dim, borderData, l.saveBorder())
	s := levels{LevelStore: &recordSaves{}}
	if err := s.write(x); err != nil {
		t.Fatal(err)
	}
	n := testing.AllocsPerRun(100, func() {
		x.data[0].body = l.saveRules(g.data)
		x.data[1].body = l.saveBorder()
		if len(s.changed(x.data)) != 0 {
			t.Fatal("unchanged files")
		}
	})
	if n != 0 {
		t.Errorf("%v allocations to check rules and border", n)
	}
}

func BenchmarkLand(b *testing.B) {
	g, l := savedLand(b)
	b.Run("save", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			l.saveRules(g.data)
			l.saveBorder()
		}
	})
	b.Run("login", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			(scenery{g}).Login(l.level)
		}
	})
	b.Run("rule", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			(rules{g}).Rule(l.level, "minecraft:respawn_radius")
		}
	})
}

// Time the level service between taking a snapshot and the adapter's disk I/O.
func BenchmarkCompareSavedData(b *testing.B) {
	for _, change := range []bool{true, false} {
		name := "same"
		if change {
			name = "changed"
		}
		b.Run(name, func(b *testing.B) {
			store := &recordSaves{}
			s := levels{LevelStore: store}
			d := &world.Dimension{Key: overworld}
			body := nbt.NewCompound().Put("payload", make([]byte, 32<<10)).Put("turn", int64(0))
			x := &snapshot{}
			x.add(d, valuesData, body)
			b.ReportAllocs()
			for b.Loop() {
				x.seq++
				if change {
					body.Put("turn", int64(x.seq))
				}
				store.files = store.files[:0]
				if err := s.write(x); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
