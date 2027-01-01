package store

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

func arena(tb testing.TB, seed int64) port.NewWorld {
	return port.NewWorld{Key: "minecraft:arena", Name: "Arena", Kind: nether, Seed: seed, Generator: snbt(tb, `{type:"minecraft:flat",settings:{}}`), Difficulty: 1}
}

func TestWorldsAreAdded(t *testing.T) {
	files := map[int32][]string{
		4671: {"Arena/DIM-1/data/world_border.dat", "Arena/level.dat", "Arena/session.lock", "Arena/uid.dat"},
		5141: {
			"world/dimensions/minecraft/arena/data/minecraft/game_rules.dat", "world/dimensions/minecraft/arena/data/minecraft/world_border.dat",
			"world/dimensions/minecraft/arena/data/minecraft/world_gen_settings.dat",
			"world/dimensions/minecraft/arena/data/paper/level_overrides.dat", "world/dimensions/minecraft/arena/data/paper/metadata.dat",
		},
	}
	for version, want := range files {
		top := t.TempDir()
		o := Options{Dir: filepath.Join(top, "world"), Data: testData(t, version), New: &NewWorld{Seed: 7, Difficulty: 3}}
		l, info := openLevel(t, o)
		must(t, l.Save(info))
		before := filesBelow(t, top)
		order := arena(t, 42)
		order.Structures, order.BonusChest = true, true
		s, err := l.AddWorld(order)
		must(t, err)
		if s.Seed != 42 || !s.Structures || !s.BonusChest || s.State.Begun || s.State.Difficulty != 1 || s.Dimension.Key != "minecraft:arena" || s.Dimension.Sections != 16 || s.ID == info.WorldIDs[nether] {
			t.Errorf("version %d: got %+v", version, s)
		}
		if kind, _ := s.Generator.String("type"); kind != "minecraft:flat" {
			t.Errorf("version %d: terrain is %s", version, nbt.Format(s.Generator))
		}
		if _, err := l.AddWorld(arena(t, 1)); err == nil {
			t.Errorf("version %d: the world was opened twice", version)
		}
		state := port.WorldState{Spawn: geom.BlockPos{X: 1, Y: 70, Z: -3}, SpawnRot: geom.Rot{Yaw: 90}, Difficulty: 2, Locked: true, Begun: true}
		must(t, l.PutWorld(s.Dimension, state))
		must(t, l.PutSaved(s.Dimension, "minecraft:game_rules", snbt(t, `{"minecraft:pvp":0b}`)))
		must(t, l.PutSaved(s.Dimension, "minecraft:world_border", snbt(t, `{size:9.0d}`)))
		if rules, _ := l.Saved(nil, "minecraft:game_rules"); rules != nil {
			t.Errorf("version %d: the overworld has the rules of another world", version)
		}
		if added := slices.DeleteFunc(filesBelow(t, top), func(name string) bool {
			return slices.Contains(before, name) || strings.HasSuffix(name, "_old")
		}); !slices.Equal(added, want) {
			t.Errorf("version %d: new files %q", version, added)
		}
		info.GameTime, info.Dimensions = 99, append(info.Dimensions, s.Dimension)
		info.Raw.PutBool("initialized", true)
		must(t, l.Save(info))
		must(t, l.Close())

		l, info = openLevel(t, o)
		if len(info.Dimensions) != 3 || info.Seed != 7 || info.Difficulty != 3 || info.Spawn == state.Spawn {
			t.Errorf("version %d: the level is now %+v", version, info)
		}
		again, err := l.AddWorld(arena(t, 1))
		must(t, err)
		if again.Seed != 42 || !again.Structures || !again.BonusChest || again.ID != s.ID || again.State != state {
			t.Errorf("version %d: got %+v instead of %+v", version, again, s)
		}
		if version == 5141 { // a copy of the folder is a world like it
			copied := arena(t, 1)
			copied.Key, copied.Name = "minecraft:copy", "copy"
			must(t, os.CopyFS(l.Folder("minecraft:copy"), os.DirFS(l.Folder("minecraft:arena"))))
			if s, err := l.AddWorld(copied); err != nil || s.Seed != 42 || s.ID == again.ID {
				t.Errorf("a copied world: %+v, %v", s, err)
			}
		}
		folder := l.Folder("minecraft:arena")
		must(t, l.DropWorld(again.Dimension))
		if err := l.PutWorld(again.Dimension, state); !errors.Is(err, ErrClosed) {
			t.Errorf("version %d: a dropped world was saved: %v", version, err)
		}
		for folder != top && filepath.Base(folder) != "Arena" && filepath.Base(folder) != "arena" {
			folder = filepath.Dir(folder)
		}
		must(t, os.RemoveAll(folder))
		fresh, err := l.AddWorld(arena(t, 1))
		must(t, err)
		if fresh.Seed != 1 || fresh.Structures || fresh.BonusChest || fresh.ID == s.ID || fresh.State.Begun {
			t.Errorf("version %d: a deleted world came back as %+v", version, fresh)
		}
	}
}

// TestEveryAddedWorldIsHardcoreByItself, although the file of a new one begins as a copy of that of the level.
func TestEveryAddedWorldIsHardcoreByItself(t *testing.T) {
	for _, version := range []int32{4671, 5141} {
		for _, hardcore := range []bool{false, true} {
			o := Options{Dir: filepath.Join(t.TempDir(), "world"), Data: testData(t, version), New: &NewWorld{Difficulty: 2, Hardcore: !hardcore}}
			l, info := openLevel(t, o)
			order, want := arena(t, 1), port.WorldState{Difficulty: 1, Hardcore: hardcore}
			if order.Hardcore = hardcore; hardcore {
				want.Difficulty = 3
			}
			for _, when := range []string{"new", "opened again"} {
				s, err := l.AddWorld(order)
				must(t, err)
				if s.State != want || info.Hardcore == hardcore {
					t.Errorf("version %d, %s: the world is %+v in the level %+v", version, when, s.State, info)
				}
				must(t, l.PutWorld(s.Dimension, s.State))
				must(t, l.Save(info))
				must(t, l.Close())
				l, info = openLevel(t, o)
				order.Hardcore = !hardcore // which only counts for a new one
			}
			must(t, l.Close())
		}
	}
}

func TestWorldsOfOtherServers(t *testing.T) {
	top := t.TempDir()
	other, _ := openLevel(t, Options{Dir: filepath.Join(top, "Arena"), Data: testData(t, 4671), New: &NewWorld{Seed: 5}})
	l, _ := openLevel(t, Options{Dir: filepath.Join(top, "world"), Data: testData(t, 4671), New: &NewWorld{}})
	if _, err := l.AddWorld(arena(t, 1)); !errors.Is(err, ErrLocked) {
		t.Errorf("a world in use: %v", err)
	}
	must(t, other.Close())
	s, err := l.AddWorld(arena(t, 1))
	must(t, err)
	if s.Seed != 5 {
		t.Errorf("seed is %d", s.Seed)
	}
}

func TestWorldsStayInTheirFolder(t *testing.T) {
	for _, version := range []int32{4671, 5141} {
		l, _ := openLevel(t, Options{Dir: filepath.Join(t.TempDir(), "world"), Data: testData(t, version), New: &NewWorld{}})
		for _, w := range []port.NewWorld{
			{Key: "minecraft:../../up", Name: "../up", Kind: overworld},
			{Key: "minecraft:.", Name: ".", Kind: overworld},
			{Key: "..:up", Name: "", Kind: overworld},
		} {
			w.Generator = nbt.NewCompound()
			if _, err := l.AddWorld(w); err == nil {
				t.Errorf("version %d: made %s", version, w.Key)
			}
		}
		w := arena(t, 1)
		w.Kind = "minecraft:moon"
		if _, err := l.AddWorld(w); err == nil {
			t.Errorf("version %d: made a moon", version)
		}
		if _, ok := l.layout.added.of(w.Key); ok {
			t.Errorf("version %d: the moon is still there", version)
		}
	}
	for _, version := range []int32{4671, 5141} {
		l, _ := openLevel(t, Options{Dir: filepath.Join(t.TempDir(), "world"), Data: testData(t, version), New: &NewWorld{}})
		_, err := l.AddWorld(arena(t, 1))
		must(t, err)
		for _, path := range []string{"arena.", "arena/", "x/../arena", "./arena", "arena/.", "arena..", "Arena", "overworld", "x/../overworld", "the_nether.", "con", "nul.txt", "arena/data", "overworld/region/x"} {
			w := arena(t, 1)
			w.Key, w.Name = key.Key("minecraft:"+path), path
			made, err := l.AddWorld(w)
			if err != nil {
				continue
			}
			// Where the system tells such names apart, they are other folders.
			for _, other := range []key.Key{"minecraft:arena", overworld, nether} {
				if sameFolder(l.Folder(w.Key), l.Folder(other)) {
					t.Errorf("version %d: %s is in the folder of %s", version, w.Key, other)
				}
			}
			must(t, l.DropWorld(made.Dimension))
		}
	}
	linked := t.TempDir()
	for _, version := range []int32{4671, 5141} {
		l, _ := openLevel(t, Options{Dir: filepath.Join(linked, fmt.Sprint(version), "world"), Data: testData(t, version), New: &NewWorld{}})
		_, err := l.AddWorld(arena(t, 1))
		must(t, err)
		w := arena(t, 1)
		w.Key, w.Name = "minecraft:link", "link"
		at, err := l.layout.placeOf(&w)
		must(t, err)
		must(t, os.MkdirAll(l.Folder("minecraft:arena"), 0o755))
		if err := os.Symlink(l.Folder("minecraft:arena"), at.folder); err != nil && filepath.Dir(at.folder) != filepath.Dir(at.root) {
			must(t, os.MkdirAll(filepath.Dir(at.folder), 0o755))
			err = os.Symlink(l.Folder("minecraft:arena"), at.folder)
			if err != nil {
				t.Skipf("no links here: %v", err)
			}
		} else if err != nil {
			t.Skipf("no links here: %v", err)
		}
		if _, err := l.AddWorld(w); err == nil {
			t.Errorf("version %d: a link gives a world a second name", version)
		}
	}
}

func TestWorldsAsideOfTheOthers(t *testing.T) {
	l, _ := openLevel(t, Options{Dir: filepath.Join(t.TempDir(), "world"), Data: testData(t, 4671), New: &NewWorld{}})
	w := port.NewWorld{Key: key.Key("minecraft:arena"), Name: "world_nether", Kind: overworld, Generator: nbt.NewCompound()}
	if _, err := l.AddWorld(w); err == nil {
		t.Error("two worlds share a folder")
	}
}

// TestWorldsFromBefore261 wants the caller to take the folder over that servers up to 1.21.11 have for a world.
func TestWorldsFromBefore261(t *testing.T) {
	top := t.TempDir()
	other, _ := openLevel(t, Options{Dir: filepath.Join(top, "Arena"), Data: testData(t, 4671), New: &NewWorld{Seed: 5}})
	must(t, other.Close())
	l, _ := openLevel(t, Options{Dir: filepath.Join(top, "world"), Data: testData(t, 5141), New: &NewWorld{}})
	folder, belongs, err := l.Beside(arena(t, 1))
	if want := filepath.Join(top, "world", "dimensions", "minecraft", "arena"); err != nil || folder != filepath.Join(top, "Arena") || belongs != want {
		t.Errorf("got %s and %s, %v", folder, belongs, err)
	}
	if made, err := l.AddWorld(arena(t, 1)); err == nil {
		t.Errorf("an empty world took the place of the one in the old folder: %+v", made)
	}
	must(t, os.Rename(filepath.Join(top, "Arena"), filepath.Join(top, "elsewhere")))
	s, err := l.AddWorld(arena(t, 1))
	must(t, err)
	must(t, l.DropWorld(s.Dimension))
	for name, want := range map[string]string{"world": "", "world/datapacks": "", ".": "", "../world": "", "maps/arena": filepath.Join(top, "maps", "arena")} {
		w := arena(t, 1)
		w.Name = name
		if folder, _, err := l.Beside(w); err != nil || folder != want {
			t.Errorf("%s was in %q, %v", name, folder, err)
		}
	}
	must(t, l.Close())
	l, _ = openLevel(t, Options{Dir: filepath.Join(top, "older"), Data: testData(t, 4671), New: &NewWorld{}})
	if folder, belongs, err := l.Beside(arena(t, 1)); err != nil || folder != filepath.Join(top, "Arena") || belongs != "" {
		t.Errorf("got %s and %s, %v", folder, belongs, err)
	}
}

// The spawn of a new world is chosen when its chunks can be made, which may be only after the next start.
func TestWorldsWithoutASpawnStayNew(t *testing.T) {
	for _, version := range []int32{4671, 5141} {
		o := Options{Dir: filepath.Join(t.TempDir(), "world"), Data: testData(t, version), New: &NewWorld{}}
		l, info := openLevel(t, o)
		s, err := l.AddWorld(arena(t, 1))
		must(t, err)
		info.Dimensions = append(info.Dimensions, s.Dimension)
		info.Raw.PutBool("initialized", true)
		must(t, l.Save(info))
		must(t, l.Close())
		l, _ = openLevel(t, o)
		if s, err = l.AddWorld(arena(t, 1)); err != nil || s.State.Begun {
			t.Errorf("version %d: got %+v, %v", version, s, err)
		}
	}
}

// Whatever is wrong with the folder of a plugin's world, the level itself is saved.
func TestABrokenWorldDoesNotStopTheLevel(t *testing.T) {
	for _, version := range []int32{4671, 5141} {
		o := Options{Dir: filepath.Join(t.TempDir(), "world"), Data: testData(t, version), New: &NewWorld{}}
		l, info := openLevel(t, o)
		var names []string
		for i := range 4 {
			w := arena(t, 1)
			w.Name = fmt.Sprintf("arena%d", i)
			w.Key = key.MC(w.Name)
			s, err := l.AddWorld(w)
			must(t, err)
			info.Dimensions = append(info.Dimensions, s.Dimension)
			file := filepath.Join(l.layout.root(w.Key), "level.dat")
			if version == 5141 {
				file = l.layout.own(w.Key, overrides)
			}
			names = append(names, file)
		}
		for _, name := range names[1:] {
			must(t, os.MkdirAll(filepath.Join(name+".tmp", "x"), 0o755))
		}
		info.GameTime = 1234
		if err := l.Save(info); err == nil {
			t.Errorf("version %d: nobody hears of the trouble", version)
		}
		for _, name := range []string{filepath.Join(o.Dir, "level.dat"), names[0]} {
			root, err := ReadNBT(name)
			must(t, err)
			data, ok := root.Compound("Data")
			field := "Time"
			if !ok {
				data, _ = root.Compound("data")
				field = "game_time"
			}
			if at, _ := data.Int64(field); at != 1234 {
				t.Errorf("version %d: %s has the time %d", version, name, at)
			}
		}
	}
}
