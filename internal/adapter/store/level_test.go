package store

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/filesys"
	"github.com/sirin-interact/gopher/internal/platform/log"
)

var background = context.Background()

func must(tb testing.TB, err error) {
	tb.Helper()
	if err != nil {
		tb.Fatal(err)
	}
}

func snbt(tb testing.TB, text string) *nbt.Compound {
	tb.Helper()
	v, err := nbt.Parse(text)
	must(tb, err)
	return v.(*nbt.Compound)
}

func testData(tb testing.TB, version int32) *registry.Data {
	kinds := &registry.Registry{ByKey: map[key.Key]registry.ID{}}
	for i, text := range []string{
		`{min_y:-64,height:384,has_skylight:1b,coordinate_scale:1.0d}`,
		`{min_y:0,height:256,has_skylight:0b,coordinate_scale:8.0d}`,
		`{min_y:0,height:256,has_skylight:1b,coordinate_scale:1.0d}`,
	} {
		k := []key.Key{overworld, nether, end}[i]
		kinds.Keys, kinds.Values, kinds.ByKey[k] = append(kinds.Keys, k), append(kinds.Values, snbt(tb, text)), registry.ID(i)
	}
	return &registry.Data{
		Version: registry.Version{Name: "test", Data: version},
		Reg:     map[key.Key]*registry.Registry{"minecraft:dimension_type": kinds},
	}
}

func openLevel(tb testing.TB, o Options) (*Level, *port.LevelInfo) {
	tb.Helper()
	l := NewLevel(o)
	info, err := l.Open(background)
	must(tb, err)
	tb.Cleanup(func() { _ = l.Close() })
	return l, info
}

func filesBelow(tb testing.TB, dir string) (out []string) {
	tb.Helper()
	must(tb, filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(dir, p)
			out = append(out, filepath.ToSlash(rel))
		}
		return err
	}))
	return out
}

func TestNewWorldsHaveTheLayoutOfPaper(t *testing.T) {
	want := map[int32]string{
		4671: `
			world/level.dat world/session.lock world/uid.dat
			world_nether/DIM-1/data/raids.dat world_nether/level.dat world_nether/session.lock world_nether/uid.dat
			world_the_end/DIM1/data/raids_end.dat world_the_end/level.dat world_the_end/session.lock world_the_end/uid.dat`,
		5141: `
			world/dimensions/minecraft/overworld/data/minecraft/world_gen_settings.dat
			world/dimensions/minecraft/overworld/data/paper/level_overrides.dat world/dimensions/minecraft/overworld/data/paper/metadata.dat
			world/dimensions/minecraft/the_end/data/minecraft/raids.dat world/dimensions/minecraft/the_end/data/minecraft/world_gen_settings.dat
			world/dimensions/minecraft/the_end/data/paper/level_overrides.dat world/dimensions/minecraft/the_end/data/paper/metadata.dat
			world/dimensions/minecraft/the_nether/data/minecraft/raids.dat world/dimensions/minecraft/the_nether/data/minecraft/world_gen_settings.dat
			world/dimensions/minecraft/the_nether/data/paper/level_overrides.dat world/dimensions/minecraft/the_nether/data/paper/metadata.dat
			world/level.dat world/session.lock`,
	}
	for version, files := range want {
		dir := t.TempDir()
		o := Options{Dir: filepath.Join(dir, "world"), Data: testData(t, version), New: &NewWorld{Seed: -7, Difficulty: 3, Hardcore: true, Structures: true}}
		l, info := openLevel(t, o)
		if info.Name != "world" || info.Seed != -7 || info.Difficulty != 3 || !info.Hardcore || len(info.Dimensions) != 3 || len(info.WorldIDs) != 3 {
			t.Errorf("version %d: %+v", version, info)
		}
		if done, _ := info.Raw.Bool("initialized"); done {
			t.Errorf("version %d: the spawn of a new world counts as chosen", version)
		}
		if d := info.Dimensions[1]; d.Key != nether || d.MinY != 0 || d.Sections != 16 || d.SkyLight || d.Coord != 8 {
			t.Errorf("version %d: nether is %+v", version, d)
		}
		for _, d := range info.Dimensions[1:] {
			must(t, l.PutSaved(d, "minecraft:raids", snbt(t, `{next_id:1}`)))
		}
		if got := filesBelow(t, dir); !slices.Equal(got, strings.Fields(files)) {
			t.Errorf("version %d has the files\n%s", version, strings.Join(got, "\n"))
		}
		ids := info.WorldIDs
		must(t, l.Close())
		o.New = nil
		if _, info = openLevel(t, o); !maps.Equal(info.WorldIDs, ids) {
			t.Errorf("version %d: ids changed", version)
		}
	}
}

func TestLevelKeepsChanges(t *testing.T) {
	saved := map[key.Key]string{
		"minecraft:game_rules":            `{"minecraft:pvp":0b,"minecraft:random_tick_speed":9}`,
		"minecraft:weather":               `{clear_weather_time:1,rain_time:2,raining:1b,thunder_time:3,thundering:0b}`,
		"minecraft:world_clocks":          `{"minecraft:overworld":{total_ticks:77L}}`,
		"minecraft:scheduled_events":      `{events:[{id:"a",trigger_time:5L,callback:{type:"minecraft:function",id:"x:y"}}]}`,
		"minecraft:wandering_trader":      `{spawn_chance:25,spawn_delay:24000}`,
		"minecraft:custom_boss_events":    `{"a:b":{Name:"boss",Max:5}}`,
		"minecraft:ender_dragon_fight":    `{dragon_killed:1b,gateways:[1,2],exit_portal_location:[I;0,60,0]}`,
		"minecraft:scoreboard":            `{Objectives:[]}`,
		"minecraft:maps/last_id":          `{map:4}`,
		"minecraft:maps/4":                `{scale:1b}`,
		"minecraft:chunk_tickets":         `{tickets:[]}`,
		"paper:persistent_data_container": `{"plugin:key":[1,2]}`,
		"datapack:command_storage":        `{contents:{a:{b:1}}}`,
	}
	for _, version := range []int32{4671, 4790, 4903, 5023, 5141} {
		o := Options{Dir: filepath.Join(t.TempDir(), "world"), Data: testData(t, version), New: &NewWorld{Seed: 5}}
		l, info := openLevel(t, o)
		end := info.Dimensions[2]
		for name, text := range saved {
			if got, err := l.Saved(end, name); err != nil || got != nil && !(version < NewFolders && name == clocks) {
				t.Errorf("version %d: %s is %v, %v before the first save", version, name, got, err)
			}
			must(t, l.PutSaved(end, name, snbt(t, text)))
		}
		if info.Locked {
			t.Errorf("version %d: the difficulty of a new world is locked", version)
		}
		info.GameTime, info.Spawn, info.SpawnRot, info.Difficulty = 1234, geom.BlockPos{X: 1, Y: -2, Z: 3}, geom.Rot{Yaw: 90, Pitch: -10}, 1
		info.Locked = true
		info.Raw.PutBool("initialized", true).Put("plugin", "kept")
		must(t, l.Save(info))
		must(t, l.Close())
		if err := l.Save(info); !errors.Is(err, ErrClosed) {
			t.Errorf("saving after Close: %v", err)
		}

		l, again := openLevel(t, o)
		if again.GameTime != 1234 || again.Spawn != info.Spawn || again.SpawnRot != info.SpawnRot || again.Difficulty != 1 || !again.Locked || again.Seed != 5 {
			t.Errorf("version %d: %+v", version, again)
		}
		if v, _ := again.Raw.String("plugin"); v != "kept" {
			t.Errorf("version %d: unknown data is lost", version)
		}
		if v, _ := again.Raw.Bool("initialized"); !v {
			t.Errorf("version %d: the spawn counts as not chosen", version)
		}
		for name, text := range saved {
			got, err := l.Saved(end, name)
			if err != nil || !nbt.Equal(got, snbt(t, text)) {
				t.Errorf("version %d: %s is %s, %v", version, name, nbt.Format(got), err)
			}
			other, err := l.Saved(nil, name)
			if err != nil || (other != nil) != shared(name) && !(version < NewFolders && name == clocks) {
				t.Errorf("version %d: the overworld has %s for %s, %v", version, nbt.Format(other), name, err)
			}
		}
		if version >= NewFolders {
			own, err := l.Saved(end, overrides)
			if time, _ := own.Int64("game_time"); err != nil || time != 1234 {
				t.Errorf("version %d: game time of the end is %d, %v", version, time, err)
			}
		}
	}
}

func TestVanillaLayoutIsKept(t *testing.T) {
	for _, version := range []int32{4671, 5141} {
		dir := filepath.Join(t.TempDir(), "world")
		settings := nbt.NewCompound().Put("seed", int64(3)).Put("dimensions", normalTerrain())
		data := nbt.NewCompound().Put("DataVersion", version).Put("Time", int64(8))
		data.Put("difficulty_settings", snbt(t, `{difficulty:"hard",hardcore:0b,locked:1b}`)).Put("Difficulty", int8(3)).PutBool("DifficultyLocked", true)
		if version < NewFolders {
			intoLevel(data, genSettings, settings)
			must(t, os.MkdirAll(filepath.Join(dir, "DIM-1"), 0o755))
		} else {
			must(t, writeNBT(dataPath(dir, genSettings), "", nbt.NewCompound().Put("data", settings)))
		}
		must(t, writeNBT(levelFile(dir), "", nbt.NewCompound().Put("Data", data)))
		l, info := openLevel(t, Options{Dir: dir, Data: testData(t, version)})
		if info.Difficulty != 3 || !info.Locked || info.GameTime != 8 || info.Seed != 3 {
			t.Errorf("version %d: %+v", version, info)
		}
		must(t, l.PutSaved(info.Dimensions[1], "minecraft:weather", snbt(t, `{rain_time:4}`)))
		must(t, l.PutSaved(info.Dimensions[1], "minecraft:raids", snbt(t, `{}`)))
		must(t, l.Save(info))
		weather, err := l.Saved(nil, "minecraft:weather")
		if n, _ := weather.Int32("rain_time"); err != nil || n != 4 {
			t.Errorf("version %d: weather is %s, %v", version, nbt.Format(weather), err)
		}
		if other, _ := filepath.Glob(dir + "_*"); len(other) > 0 {
			t.Errorf("version %d: new folders %v", version, other)
		}
		for _, name := range filesBelow(t, dir) {
			if strings.Contains(name, "level_overrides") {
				t.Errorf("version %d: %s", version, name)
			}
		}
		must(t, l.Close())
		if again := findLayout(dir, version); again.paper {
			t.Errorf("version %d turned into the layout of Paper", version)
		}
	}
}

func TestOldWorldOfPaperInThreeFolders(t *testing.T) {
	dir := t.TempDir()
	o := Options{Dir: filepath.Join(dir, "survival"), Data: testData(t, 4671), New: &NewWorld{}}
	l, info := openLevel(t, o)
	for dim, want := range map[key.Key]string{overworld: "survival", nether: "survival_nether/DIM-1", end: "survival_the_end/DIM1", "my:big/world": "survival_my_big/world/dimensions/my/big/world"} {
		if got, _ := filepath.Rel(dir, l.Folder(dim)); filepath.ToSlash(got) != want {
			t.Errorf("%s is in %s, want %s", dim, got, want)
		}
	}
	for _, name := range []string{"", "_nether", "_the_end"} {
		root, err := ReadNBT(levelFile(o.Dir + name))
		must(t, err)
		if data, _ := root.Compound("Data"); !data.Has("DragonFight") {
			t.Errorf("Paper misses something in %s%s", o.Dir, name)
		}
	}
	must(t, l.PutSaved(info.Dimensions[1], "minecraft:weather", snbt(t, `{raining:1b}`)))
	if w, _ := l.Saved(nil, "minecraft:weather"); w != nil {
		t.Errorf("rain in the nether changed the overworld to %s", nbt.Format(w))
	}
	id := [16]byte{1, 2, 3}
	must(t, l.Close())
	must(t, os.WriteFile(filepath.Join(dir, "survival_nether", "uid.dat"), id[:], 0o644))
	if _, info = openLevel(t, o); info.WorldIDs[nether] != id {
		t.Errorf("id of the nether is %x", info.WorldIDs[nether])
	}
}

// TestBorderFromBefore1219: until 1.21.8 level.dat had the border, and Minecraft's upgrade leaves it there, in seconds and milliseconds.
func TestBorderFromBefore1219(t *testing.T) {
	const old = `{DataVersion:4671,world_border:{center_x:80.0d,center_z:-16.0d,size:500.0d,lerp_target:200.0d,lerp_time:5000L,warning_time:15,warning_blocks:9}}`
	const name = key.Key("minecraft:world_border")
	is := func(what string, l *Level, d *world.Dimension, x float64, warning int32) {
		t.Helper()
		c, err := l.Saved(d, name)
		must(t, err)
		gotX, _ := c.Float64("center_x")
		size, _ := c.Float64("size")
		time, _ := c.Int64("lerp_time")
		if w, _ := c.Int32("warning_time"); gotX != x || size != 500 || time != 100 || w != warning {
			t.Errorf("%s: the border is %s", what, nbt.Format(c))
		}
	}
	for _, vanilla := range []bool{false, true} {
		dir := filepath.Join(t.TempDir(), "world")
		folders, x := []string{dir}, 10.0
		if vanilla {
			must(t, os.MkdirAll(filepath.Join(dir, "DIM-1"), 0o755))
		} else {
			folders, x = append(folders, dir+"_nether"), 80
		}
		for _, folder := range folders {
			data := snbt(t, old)
			intoLevel(data, genSettings, nbt.NewCompound().Put("seed", int64(3)).Put("dimensions", normalTerrain()))
			must(t, writeNBT(levelFile(folder), "", nbt.NewCompound().Put("Data", data)))
		}
		o := Options{Dir: dir, Data: testData(t, 4671), New: &NewWorld{}}
		l, info := openLevel(t, o)
		is("overworld", l, nil, 80, 300)
		is("nether", l, info.Dimensions[1], x, 300)
		changed, _ := l.Saved(nil, name)
		must(t, l.PutSaved(info.Dimensions[1], name, changed.Clone().Put("center_x", 3.0)))
		is("overworld", l, nil, 80, 300)
		must(t, l.PutSaved(nil, name, changed.Clone().Put("warning_time", int32(7))))
		must(t, l.Save(info))
		must(t, l.Close())
		l, info = openLevel(t, o)
		is("overworld", l, nil, 80, 7)
		is("nether", l, info.Dimensions[1], 3, 300)
		must(t, l.Close())
		for _, folder := range folders {
			if root, err := ReadLevel(folder); err != nil || root.Has("world_border") {
				t.Errorf("%s still has the old border, %v", folder, err)
			}
		}
	}
}

func TestIDOfAnUpgradedWorld(t *testing.T) {
	o := Options{Dir: filepath.Join(t.TempDir(), "world"), Data: testData(t, 5141), New: &NewWorld{}}
	l, _ := openLevel(t, o)
	must(t, l.Close())
	must(t, os.Remove(dataPath(l.Folder(overworld), metadata)))
	id := [16]byte{0xF0, 2, 3, 15: 0xFF}
	must(t, os.WriteFile(filepath.Join(o.Dir, "uid.dat"), id[:], 0o644))
	for range 2 {
		l, info := openLevel(t, o)
		if lobby, err := l.WorldID("plugin:lobby"); err != nil || lobby == id {
			t.Errorf("a world without an id has that of the overworld, %v", err)
		}
		if info.WorldIDs[overworld] != id {
			t.Errorf("id is %x", info.WorldIDs[overworld])
		}
		if data, _ := l.Saved(nil, metadata); !nbt.Equal(data, nbt.NewCompound().Put("uuid", entity.UUID(id).Ints())) {
			t.Errorf("metadata is %s", nbt.Format(data))
		}
		must(t, l.Close())
		_ = os.Remove(filepath.Join(o.Dir, "uid.dat"))
	}
}

func TestWorldsThatCannotBeOpened(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "world")
	o := Options{Dir: dir, Data: testData(t, 5141)}
	if _, err := NewLevel(o).Open(background); !errors.Is(err, fs.ErrNotExist) || filesys.Exists(dir) {
		t.Errorf("a missing world: %v", err)
	}
	o.New = &NewWorld{}
	l, _ := openLevel(t, o)
	if _, err := l.Open(background); err == nil {
		t.Error("opened twice")
	}
	if _, err := NewLevel(o).Open(background); !errors.Is(err, ErrLocked) {
		t.Errorf("a world in use: %v", err)
	}
	must(t, l.Close())
	for _, version := range []int32{5023, 6000} {
		_, err := NewLevel(Options{Dir: dir, Data: testData(t, version)}).Open(background)
		if v := new(VersionError); !errors.As(err, &v) || v.Have != 5141 || v.Want != version || v.Older() != (version == 6000) || !strings.Contains(v.Error(), "test") {
			t.Errorf("a world of version 5141 on %d: %v", version, err)
		}
	}
	name := dataPath(l.Folder(overworld), genSettings)
	must(t, os.WriteFile(name, []byte("garbage"), 0o644))
	if _, err := NewLevel(o).Open(background); !errors.Is(err, ErrCorrupted) {
		t.Errorf("damaged settings: %v", err)
	}
	must(t, os.Remove(name))
	if _, err := NewLevel(o).Open(background); err == nil {
		t.Error("a world without a seed was opened")
	}
	lock, err := lockFolder(dir)
	must(t, err)
	_ = lock.Close()
}

func TestDamagedLevelFile(t *testing.T) {
	o := Options{Dir: filepath.Join(t.TempDir(), "world"), Data: testData(t, 5141), New: &NewWorld{Seed: 9}}
	l, info := openLevel(t, o)
	info.Raw.Put("mark", int32(1))
	must(t, l.Save(info))
	info.Raw.Put("mark", int32(2))
	must(t, l.Save(info))
	must(t, l.Close())
	content, err := os.ReadFile(levelFile(o.Dir))
	must(t, err)
	broken := content[:len(content)/2]
	for range 2 {
		must(t, os.WriteFile(levelFile(o.Dir), broken, 0o644))
		l, info = openLevel(t, o)
		if mark, _ := info.Raw.Int32("mark"); mark != 1 {
			t.Errorf("mark is %d", mark)
		}
		must(t, l.Close())
	}
	copies, _ := filepath.Glob(filepath.Join(o.Dir, "level_corrupted_*.dat"))
	if len(copies) != 1 {
		t.Fatalf("copies: %v", copies)
	}
	if kept, _ := os.ReadFile(copies[0]); string(kept) != string(broken) {
		t.Error("the copy differs")
	}
	must(t, os.Remove(levelFile(o.Dir)))
	if _, info = openLevel(t, o); info.Seed != 9 {
		t.Error("a level without level.dat is not recognised")
	}
}

// TestWorldWithoutLevelFile is about a world whose chunks are all there, which a new seed would ruin.
func TestWorldWithoutLevelFile(t *testing.T) {
	o := Options{Dir: filepath.Join(t.TempDir(), "world"), Data: testData(t, 5141), New: &NewWorld{Seed: 1}}
	l, info := openLevel(t, o)
	info.GameTime = 50
	must(t, l.Save(info))
	must(t, l.Close())
	must(t, os.Remove(levelFile(o.Dir)))
	must(t, os.Remove(levelFile(o.Dir)+"_old"))
	o.New = &NewWorld{Seed: 2}
	if _, info = openLevel(t, o); info.Seed != 1 || info.GameTime != 50 {
		t.Errorf("the seed is %d and the time %d", info.Seed, info.GameTime)
	}
}

func TestVanillaLayoutIsFoundWithoutLevelFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "world")
	settings := nbt.NewCompound().Put("seed", int64(3)).Put("dimensions", normalTerrain())
	must(t, writeNBT(dataPath(dir, genSettings), "", nbt.NewCompound().Put("data", settings)))
	must(t, writeNBT(levelFile(dir)+"_old", "", snbt(t, `{Data:{DataVersion:5141}}`)))
	if l, _ := openLevel(t, Options{Dir: dir, Data: testData(t, 5141)}); l.layout.paper {
		t.Error("a vanilla world would be saved in the layout of Paper")
	}
}

// linkToItself puts a file in place that is there but cannot be read, whoever tries.
func linkToItself(t *testing.T, name string) {
	t.Helper()
	must(t, os.RemoveAll(name))
	if err := os.Symlink(filepath.Base(name), name); err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() {
		if info, err := os.Lstat(name); err != nil || info.Mode()&fs.ModeSymlink == 0 {
			t.Errorf("%s was replaced", name)
		}
	})
}

func TestFilesThatCannotBeReadStay(t *testing.T) {
	o := Options{Dir: filepath.Join(t.TempDir(), "world"), Data: testData(t, 5141), New: &NewWorld{}}
	l, info := openLevel(t, o)
	p := l.Players(nil)
	id := [16]byte{1}
	for range 2 {
		must(t, p.Save(background, id, nbt.NewCompound()))
		must(t, l.Save(info))
	}
	linkToItself(t, p.file(id))
	if data, err := p.Load(background, id); err == nil {
		t.Errorf("the save before the last one was used: %s", nbt.Format(data))
	}
	must(t, l.Close())
	linkToItself(t, levelFile(o.Dir))
	if _, err := NewLevel(o).Open(background); err == nil {
		t.Error("the save before the last one was used")
	}
	must(t, os.Remove(levelFile(o.Dir)+"_old"))
	if _, err := NewLevel(o).Open(background); err == nil {
		t.Error("a new world was created")
	}
}

func TestDamagedSettingsOfADimension(t *testing.T) {
	l, info := openLevel(t, Options{Dir: filepath.Join(t.TempDir(), "world"), Data: testData(t, 5141), New: &NewWorld{}})
	must(t, os.WriteFile(l.layout.own(nether, overrides), []byte("garbage"), 0o644))
	info.GameTime = 77
	must(t, l.Save(info))
	for _, d := range info.Dimensions {
		own, err := l.Saved(d, overrides)
		must(t, err)
		if n, _ := own.Int64("game_time"); n != 77 {
			t.Errorf("game time of %s is %d", d.Key, n)
		}
	}
}

// A server that lost its power can leave such files behind. Only what would spoil the rest of the world keeps it closed.
func TestDamagedSavedDataIsCopied(t *testing.T) {
	l, _ := openLevel(t, Options{Dir: filepath.Join(t.TempDir(), "world"), Data: testData(t, 5141), New: &NewWorld{}})
	for _, name := range []key.Key{genSettings, "minecraft:maps/last_id", "minecraft:maps/7", "mine:command_storage"} {
		file := dataPath(l.o.Dir, name)
		must(t, errors.Join(os.MkdirAll(filepath.Dir(file), 0o755), os.WriteFile(file, nil, 0o644), os.RemoveAll(l.layout.own(overworld, name))))
		if _, err := l.Saved(nil, name); !errors.Is(err, ErrCorrupted) {
			t.Errorf("%s: error is %v", name, err)
		}
	}
	name := dataPath(l.o.Dir, "minecraft:scoreboard")
	must(t, os.MkdirAll(filepath.Dir(name), 0o755))
	for i, content := range [][]byte{{0x1F, 0x8B, 1}, nbt.Encode(nil, "", snbt(t, `{Objectives:[]}`))} {
		must(t, os.WriteFile(name, content, 0o644))
		for range 2 {
			if data, err := l.Saved(nil, "minecraft:scoreboard"); data != nil || err != nil {
				t.Errorf("got %v, %v", data, err)
			}
		}
		if copies, _ := filepath.Glob(filepath.Join(filepath.Dir(name), "scoreboard_corrupted_*.dat")); len(copies) != i+1 {
			t.Errorf("copies: %v", copies)
		}
	}
}

func TestMoreDimensions(t *testing.T) {
	dims := normalTerrain()
	dims.Put("my:cave", snbt(t, `{type:"minecraft:the_nether",generator:{type:"minecraft:flat"}}`))
	o := Options{Dir: filepath.Join(t.TempDir(), "world"), Data: testData(t, 5141), New: &NewWorld{Dimensions: dims}}
	l, info := openLevel(t, o)
	if d := info.Dimensions[3]; d.Key != "my:cave" || d.Type != 1 {
		t.Errorf("fourth dimension is %+v", d)
	}
	id, err := l.WorldID("plugin:lobby")
	if again, _ := l.WorldID("plugin:lobby"); err != nil || id == [16]byte{} || again != id {
		t.Errorf("id of a new world is %x, then %x, %v", id, again, err)
	}
	players := l.Players(nil)
	for dim, want := range map[string][16]byte{"plugin:lobby": id, "plugin:gone": {}} {
		must(t, players.Save(background, id, snbt(t, `{WorldUUIDMost:1L,WorldUUIDLeast:2L}`).Put("Dimension", dim)))
		data, err := players.Load(background, id)
		must(t, err)
		most, _ := data.Int64("WorldUUIDMost")
		least, _ := data.Int64("WorldUUIDLeast")
		if v, _ := data.String("Dimension"); v != dim || whole(most, least) != want {
			t.Errorf("a player of %s is in %s, %x", dim, v, whole(most, least))
		}
	}
	must(t, l.Close())
	dims.Put(string(overworld), snbt(t, `{type:"my:unknown"}`))
	o.Dir += "2"
	if _, err := NewLevel(o).Open(background); err == nil || !strings.Contains(err.Error(), "my:unknown") {
		t.Errorf("an overworld of an unknown type: %v", err)
	}
}

func TestDimensionsOfDatapacks(t *testing.T) {
	for _, version := range []int32{4671, 5141} {
		var lines strings.Builder
		out, err := log.Open("", &lines, false)
		must(t, err)
		data := testData(t, version)
		kinds := data.Reg["minecraft:dimension_type"]
		for name, text := range map[key.Key]string{"my:high": `{min_y:-64,height:704,has_skylight:1b}`, "my:higher": `{min_y:-2032,height:4064,has_skylight:1b}`, "my:highest": `{min_y:-2032,height:4080}`} {
			kinds.ByKey[name] = registry.ID(len(kinds.Keys))
			kinds.Keys, kinds.Values = append(kinds.Keys, name), append(kinds.Values, snbt(t, text))
		}
		o := Options{Dir: filepath.Join(t.TempDir(), "world"), Data: data, New: &NewWorld{Seed: 3}, Log: out.Logger()}
		l, info := openLevel(t, o)
		must(t, l.Save(info))
		must(t, l.Close())
		o.Dimensions = snbt(t, `{"my:deep/cave":{type:"my:high",generator:{type:"minecraft:flat"}},"my:sky":{type:"my:higher",generator:{}},"my:gone":{type:"my:unknown",generator:{}},"my:tower":{type:"my:highest",generator:{}},
			"minecraft:the_end":{type:"minecraft:the_end",generator:{type:"minecraft:flat"}}}`)
		l, info = openLevel(t, o)
		var names []key.Key
		for _, d := range info.Dimensions {
			names = append(names, d.Key)
		}
		if !slices.Equal(names, []key.Key{overworld, nether, end, "my:deep/cave", "my:sky"}) || info.Dimensions[3].Sections != 44 || info.Dimensions[4].Sections != 254 {
			t.Errorf("version %d: the dimensions are %q", version, names)
		}
		if version >= NewFolders && !filesys.Exists(l.layout.own("my:sky", genSettings)) {
			t.Errorf("version %d: Paper would move the world", version)
		}
		settings, err := l.Saved(info.Dimensions[0], genSettings)
		must(t, err)
		dims, _ := settings.Compound("dimensions")
		entry, _ := dims.Compound(string(end))
		generator, _ := entry.Compound("generator")
		if kind, _ := generator.String("type"); kind != "minecraft:flat" {
			t.Errorf("version %d: the end is %s", version, nbt.Format(entry))
		}
		must(t, l.Save(info))
		must(t, l.Close())
		out.Close()
		for _, want := range []string{"my:highest is 4080 blocks high", `"my:unknown"`} {
			if !strings.Contains(lines.String(), want) {
				t.Errorf("version %d: nobody says %s in %s", version, want, lines.String())
			}
		}
		o.Dimensions = nil
		o.Log = log.Logger{}
		delete(kinds.ByKey, "my:high")
		delete(kinds.ByKey, "my:higher")
		if _, info = openLevel(t, o); len(info.Dimensions) != 3 {
			t.Errorf("version %d: without the datapack there are %d dimensions", version, len(info.Dimensions))
		}
	}
}

// TestReferenceLevels opens the worlds that Mojang's own classes saved. See the package anvil for GOPHER_REFERENCE.
func TestReferenceLevels(t *testing.T) {
	root := os.Getenv("GOPHER_REFERENCE")
	if root == "" {
		t.Skip("GOPHER_REFERENCE is not set")
	}
	for _, version := range []string{"1.21.11", "26.1.2", "26.2", "26.3", "26.4.1"} {
		t.Run(version, func(t *testing.T) {
			pack := filepath.Join(root, "packs", version)
			data, err := versionpack.Load(versionpack.Options{Pack: pack + ".gvp", Bundle: pack + ".gvpd"})
			must(t, err)
			from, dir := filepath.Join(root, "world", version, "universe", "world"), filepath.Join(t.TempDir(), "world")
			must(t, os.CopyFS(dir, os.DirFS(from)))
			before := treesBelow(t, dir)
			l, info := openLevel(t, Options{Dir: dir, Data: data})
			if info.Seed != 1234 || info.GameTime != 40 || info.Difficulty != 2 || info.Hardcore || info.Spawn.Y < 60 || len(info.Dimensions) != 3 {
				t.Errorf("%+v", info)
			}
			for i, want := range []world.Dimension{{Key: overworld, MinY: -64, Sections: 24, SkyLight: true}, {Key: nether, Sections: 16}, {Key: end, Sections: 16}} {
				if d := info.Dimensions[i]; d.Key != want.Key || d.MinY != want.MinY || d.Sections != want.Sections || d.SkyLight != want.SkyLight && i < 2 {
					t.Errorf("dimension %d is %+v", i, d)
				}
			}
			rewriteSaved(t, l, info)
			must(t, l.Save(info))
			players := l.Players(nil)
			id, _ := ParseUUID("00000000-0000-4000-8000-000000000001")
			player, err := players.Load(background, id)
			must(t, err)
			if v, _ := player.String("Dimension"); v != "minecraft:overworld" {
				t.Errorf("the player is in %q", v)
			}
			must(t, players.Save(background, id, player))
			if names, err := players.Names(background); err != nil || len(names) != 1 {
				t.Errorf("players are %v, %v", names, err)
			}
			must(t, l.Close())
			after := treesBelow(t, dir)
			for name, want := range before {
				got := after[name]
				if got == nil {
					t.Errorf("%s is gone", name)
					continue
				}
				got.Delete("WorldUUIDMost")
				got.Delete("WorldUUIDLeast")
				for _, tree := range []*nbt.Compound{got, want} {
					if data, ok := tree.Compound("Data"); ok {
						data.Delete("LastPlayed")
					}
				}
				if !nbt.Equal(got, want) {
					t.Errorf("%s is\n%s, was\n%s", name, nbt.Format(got), nbt.Format(want))
				}
			}
		})
	}
}

// rewriteSaved writes everything back that the names of this package reach.
func rewriteSaved(t *testing.T, l *Level, info *port.LevelInfo) {
	t.Helper()
	found := 0
	for _, d := range info.Dimensions {
		for _, name := range []key.Key{
			genSettings, clocks, "minecraft:game_rules", "minecraft:weather", "minecraft:scheduled_events", "minecraft:custom_boss_events",
			"minecraft:scoreboard", "minecraft:random_sequences", "minecraft:stopwatches", "minecraft:chunk_tickets", "minecraft:world_border",
			"minecraft:raids", "minecraft:ender_dragon_fight",
		} {
			data, err := l.Saved(d, name)
			must(t, err)
			if data != nil {
				found++
				must(t, l.PutSaved(d, name, data))
			}
		}
	}
	if found < 3*12+1 {
		t.Errorf("only %d files of saved data", found)
	}
}

func treesBelow(t *testing.T, dir string) map[string]*nbt.Compound {
	t.Helper()
	out := map[string]*nbt.Compound{}
	for _, name := range filesBelow(t, dir) {
		if !strings.HasSuffix(name, ".dat") || strings.Contains(name, "/paper/") || strings.HasSuffix(name, "uid.dat") {
			continue
		}
		tree, err := readNBT(filepath.Join(dir, name), "")
		must(t, err)
		out[name] = tree
	}
	return out
}

func TestHardcoreIsAlwaysHard(t *testing.T) {
	normal := uint8(2)
	for _, version := range []int32{4671, 4790, 4903, 5023, 5141} {
		o := Options{Dir: filepath.Join(t.TempDir(), "world"), Data: testData(t, version), New: &NewWorld{Difficulty: 1, Hardcore: true}, Difficulty: &normal}
		for _, when := range []string{"new", "after a change by another program"} {
			l, info := openLevel(t, o)
			if info.Difficulty != 3 || !info.Hardcore || info.Locked {
				t.Errorf("version %d, %s: %+v", version, when, info)
			}
			info.Difficulty = 1
			must(t, l.Save(info))
			must(t, l.Close())
		}
	}
}

func TestDifficultyOfEachStart(t *testing.T) {
	for _, version := range []int32{4671, 4790, 4903, 5023, 5141} {
		o := Options{Dir: filepath.Join(t.TempDir(), "world"), Data: testData(t, version), New: &NewWorld{Difficulty: 1}}
		start := func(what string, difficulty uint8, locked bool, then uint8) {
			t.Helper()
			l, info := openLevel(t, o)
			if info.Difficulty != difficulty || info.Locked != locked {
				t.Errorf("version %d, %s: %+v", version, what, info)
			}
			info.Difficulty, info.Locked = then, true
			must(t, l.Save(info))
			must(t, l.Close())
		}
		start("new", 1, false, 3)
		start("without a setting", 3, true, 3)
		wanted := uint8(2)
		o.Difficulty = &wanted
		start("with a setting", 2, true, 0)
		start("once more", 2, true, 2)
	}
}

// TestDimensionsHaveTheirOwnDifficulty as on Paper, and their own spawn.
func TestDimensionsHaveTheirOwnDifficulty(t *testing.T) {
	for _, version := range []int32{4671, 4790, 4903, 5023, 5141} {
		o := Options{Dir: filepath.Join(t.TempDir(), "world"), Data: testData(t, version), New: &NewWorld{Difficulty: 1}}
		l, info := openLevel(t, o)
		if s := info.Apart[nether]; len(info.Apart) != 2 || s.Difficulty != 1 {
			t.Errorf("version %d: a new world has %+v", version, info.Apart)
		}
		want := port.WorldState{Spawn: geom.BlockPos{X: 4, Y: 70, Z: -9}, SpawnRot: geom.Rot{Yaw: 90}, Difficulty: 3, Locked: true, Begun: true}
		must(t, l.PutWorld(info.Dimensions[1], want))
		info.Raw.PutBool("initialized", true)
		must(t, l.Save(info))
		must(t, l.Close())
		l, info = openLevel(t, o)
		if info.Apart[nether] != want || info.Difficulty != 1 || info.Spawn == want.Spawn {
			t.Errorf("version %d: got %+v for the nether of %+v", version, info.Apart, info)
		}
		must(t, l.Close())
		wanted := uint8(2)
		o.Difficulty = &wanted
		if _, info = openLevel(t, o); info.Apart[nether].Difficulty != 2 || info.Difficulty != 2 {
			t.Errorf("version %d: the setting counts for %+v and %d", version, info.Apart, info.Difficulty)
		}
	}
}

func TestAnAlmostFullDiskIsNamedWithEachSave(t *testing.T) {
	for _, x := range []struct {
		version int32
		free    int64
		err     error
		told    bool
	}{{4671, 0, nil, false}, {4790, 1 << 20, nil, true}, {5141, 64<<20 - 1, nil, true}, {5141, 64 << 20, nil, false}, {5141, 0, errors.New("no answer"), false}} {
		var lines strings.Builder
		heard := 0
		out, err := log.Open("", &lines, false)
		must(t, err)
		l, info := openLevel(t, Options{Dir: filepath.Join(t.TempDir(), "world"), Data: testData(t, x.version), New: &NewWorld{}, Log: out.Logger(), Scarce: func() { heard++ }})
		l.free = func(dir string) (int64, error) {
			if dir != l.o.Dir {
				t.Errorf("asked about %s", dir)
			}
			return x.free, x.err
		}
		must(t, l.Save(info))
		must(t, l.Save(info))
		l.o.Ending = func() bool { return true } // the official server says nothing when it stops
		must(t, l.Save(info))
		must(t, l.Close())
		out.Close()
		want := 0
		if x.told {
			want = 2
		}
		if n := strings.Count(lines.String(), "WARN]: Low disk space! Might not be able to save the world."); n != want || heard != want {
			t.Errorf("%+v: %d lines in the log and %d calls, want %d", x, n, heard, want)
		}
	}
}
