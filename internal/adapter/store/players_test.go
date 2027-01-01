package store

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"syscall"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/platform/filesys"
)

type playerUpgrader struct{ err error }

func (u playerUpgrader) Player(_ context.Context, _ int32, data []byte) ([]byte, error) {
	_, c, err := nbt.Decode(data)
	if err != nil || u.err != nil {
		return nil, errors.Join(err, u.err)
	}
	return nbt.Encode(nil, "", c.PutBool("upgraded", true)), nil
}

func (playerUpgrader) Chunk(context.Context, key.Key, int32, []byte) ([]byte, error) {
	return nil, errors.New("no chunk")
}
func (playerUpgrader) Folder(context.Context, string) error { return errors.New("no folder") }

func (u playerUpgrader) Statistics(_ context.Context, from int32, data []byte) ([]byte, error) {
	if from == oldestStats {
		data = []byte(`{"stats":{"minecraft:custom":{"minecraft:jump":7}},"DataVersion":5141}`)
	}
	return data, u.err
}

func TestPlayersComeBack(t *testing.T) {
	for _, version := range []int32{4671, 5141} {
		l, info := openLevel(t, Options{Dir: filepath.Join(t.TempDir(), "world"), Data: testData(t, version), New: &NewWorld{}})
		p := l.Players(nil)
		id := [16]byte{0x11, 0x22, 15: 0x33}
		if data, err := p.Load(background, id); data != nil || err != nil {
			t.Errorf("a new player has %v, %v", data, err)
		}
		data := snbt(t, `{Dimension:"minecraft:the_nether",Pos:[1.0d,2.0d,3.0d],WorldUUIDMost:1L,Paper:{LastSeen:5L},unknown:[{a:1b}]}`)
		must(t, p.Save(background, id, data))
		if v, _ := data.Int64("WorldUUIDMost"); v != 1 || data.Has("DataVersion") {
			t.Error("the caller's data was changed")
		}
		got, err := p.Load(background, id)
		must(t, err)
		most, least := halves(info.WorldIDs[nether])
		data.Put("WorldUUIDMost", most).Put("WorldUUIDLeast", least).Put("DataVersion", version)
		if !nbt.Equal(got, data) {
			t.Errorf("version %d: player is %s", version, nbt.Format(got))
		}
		// Paper goes by the id of the world, not by the name of the dimension.
		most, least = halves(info.WorldIDs[end])
		data.Put("WorldUUIDMost", most).Put("WorldUUIDLeast", least)
		must(t, writeNBT(p.file(id), "", data))
		got, err = p.Load(background, id)
		must(t, err)
		if v, _ := got.String("Dimension"); v != string(end) {
			t.Errorf("version %d: the player is in %s", version, v)
		}
		want := map[int32]string{4671: "playerdata", 5141: "players/data"}[version]
		if !filesys.Exists(filepath.Join(l.o.Dir, want, "11220000-0000-0000-0000-000000000033.dat")) {
			t.Errorf("version %d: no file in %s", version, want)
		}
	}
}

func TestPlayersAfterClose(t *testing.T) {
	l, _ := openLevel(t, Options{Dir: filepath.Join(t.TempDir(), "world"), Data: testData(t, 5141), New: &NewWorld{}})
	p := l.Players(nil)
	must(t, l.Close())
	if err := p.Save(background, [16]byte{1}, nbt.NewCompound()); !errors.Is(err, ErrClosed) || filesys.Exists(p.file([16]byte{1})) {
		t.Errorf("a player was written into a world that others may use by now: %v", err)
	}
	if _, err := p.Load(background, [16]byte{1}); !errors.Is(err, ErrClosed) {
		t.Errorf("error is %v", err)
	}
}

func TestCopiedWorldsWithTheSameID(t *testing.T) {
	dir := t.TempDir()
	o := Options{Dir: filepath.Join(dir, "world"), Data: testData(t, 4671), New: &NewWorld{}}
	l, info := openLevel(t, o)
	id := info.WorldIDs[overworld]
	must(t, l.Close())
	must(t, os.WriteFile(filepath.Join(dir, "world_nether", "uid.dat"), id[:], 0o644))
	l, _ = openLevel(t, o)
	p := l.Players(nil)
	for _, dim := range []key.Key{overworld, nether} {
		must(t, p.Save(background, id, nbt.NewCompound().Put("Dimension", string(dim))))
		data, err := p.Load(background, id)
		must(t, err)
		if v, _ := data.String("Dimension"); v != string(dim) {
			t.Errorf("a player of %s is in %s", dim, v)
		}
	}
}

func TestDamagedPlayers(t *testing.T) {
	l, _ := openLevel(t, Options{Dir: filepath.Join(t.TempDir(), "world"), Data: testData(t, 5141), New: &NewWorld{}})
	p := l.Players(nil)
	id := [16]byte{1}
	for n := range int32(3) {
		must(t, p.Save(background, id, nbt.NewCompound().Put("n", n)))
	}
	expect := func(want int32) {
		t.Helper()
		data, err := p.Load(background, id)
		must(t, err)
		if n, _ := data.Int32("n"); n != want {
			t.Errorf("n is %d, want %d", n, want)
		}
	}
	expect(2)
	for _, damage := range []func() error{
		func() error { return os.WriteFile(p.file(id), nil, 0o644) },
		func() error { return os.Remove(p.file(id)) },
	} {
		must(t, damage())
		expect(1)
		if _, err := readNBT(p.file(id), ""); err != nil {
			t.Errorf("the next save would replace the only good file: %v", err)
		}
	}
	must(t, os.WriteFile(p.file(id), []byte("garbage"), 0o644))
	must(t, os.WriteFile(p.file(id)+"_old", []byte("rubbish"), 0o644))
	if _, err := p.Load(background, id); !errors.Is(err, ErrCorrupted) {
		t.Errorf("a player without a good file: %v", err)
	}
	copies, _ := filepath.Glob(filepath.Join(p.dir, "*_corrupted_*"))
	if len(copies) != 3 {
		t.Errorf("copies: %v", copies)
	}
}

func TestPlayersOfOtherVersions(t *testing.T) {
	o := Options{Dir: filepath.Join(t.TempDir(), "world"), Data: testData(t, 5141), New: &NewWorld{}}
	id := [16]byte{1}
	for _, c := range []struct {
		name     string
		saved    int32
		upgrader *playerUpgrader
		older    bool
		want     string
	}{
		{"newer", 6000, &playerUpgrader{}, false, ""},
		{"older without upgrade", 4000, nil, true, ""},
		{"older", 4000, &playerUpgrader{}, false, `{upgraded:1b,DataVersion:5141,RootVehicle:{Entity:{id:"boat",Passengers:[{id:"pig"}]}}}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			if o.Upgrader = nil; c.upgrader != nil {
				o.Upgrader = c.upgrader
			}
			l, _ := openLevel(t, o)
			defer l.Close()
			p := l.Players(nil)
			data := snbt(t, `{ArmorItems:[],RootVehicle:{Entity:{id:"boat",Attributes:[],Passengers:[{id:"pig",HandItems:[]}]}}}`)
			must(t, writeNBT(p.file(id), "", data.Put("DataVersion", c.saved)))
			got, err := p.Load(background, id)
			if c.want != "" {
				if err != nil || !nbt.Equal(got, snbt(t, c.want)) {
					t.Errorf("player is %s, %v", nbt.Format(got), err)
				}
				return
			}
			if v := new(VersionError); !errors.As(err, &v) || v.Older() != c.older {
				t.Errorf("error is %v", err)
			}
		})
	}
	stopped := errors.New("helper stopped")
	o.Upgrader = playerUpgrader{stopped}
	l, _ := openLevel(t, o)
	if _, err := l.Players(nil).Load(background, id); !errors.Is(err, stopped) {
		t.Errorf("error is %v", err)
	}
}

func TestNamesOfPlayers(t *testing.T) {
	dir := t.TempDir()
	l, _ := openLevel(t, Options{Dir: filepath.Join(dir, "world"), Data: testData(t, 5141), New: &NewWorld{}})
	names, err := OpenNames(filepath.Join(dir, "usercache.json"), 10)
	must(t, err)
	must(t, names.Add([16]byte{1}, "Cached"))
	p := l.Players(names)
	for i, text := range []string{`{bukkit:{lastKnownName:"Other"}}`, `{bukkit:{lastKnownName:"Seen"}}`, `{}`} {
		must(t, p.Save(background, [16]byte{byte(i + 1)}, snbt(t, text)))
		must(t, p.Save(background, [16]byte{byte(i + 1)}, snbt(t, text)))
	}
	must(t, os.WriteFile(filepath.Join(p.dir, "notes.dat"), nil, 0o644))
	got, err := p.Names(background)
	must(t, err)
	if len(got) != 3 || got[[16]byte{1}] != "Cached" || got[[16]byte{2}] != "Seen" || got[[16]byte{3}] != "" {
		t.Errorf("names are %v", got)
	}
}

func TestFailedWriteKeepsTheFile(t *testing.T) {
	name := filepath.Join(t.TempDir(), "file.dat")
	must(t, replaceFile(name, name+"_old", []byte("good")))
	must(t, os.Mkdir(name+".tmp", 0o755))
	must(t, os.WriteFile(filepath.Join(name+".tmp", "x"), nil, 0o644))
	if err := replaceFile(name, name+"_old", []byte("new")); err == nil {
		t.Fatal("no error")
	}
	if got, err := os.ReadFile(name); string(got) != "good" || err != nil {
		t.Errorf("content is %q, %v", got, err)
	}
}

// TestReplacedFilesKeepTheirRights: a group that may edit ops.json still may after the server has changed it.
func TestReplacedFilesKeepTheirRights(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no such rights")
	}
	for _, kept := range []bool{false, true} {
		for _, rights := range []fs.FileMode{0o600, 0o664} {
			name := filepath.Join(t.TempDir(), "ops.json")
			must(t, os.WriteFile(name, nil, 0o644))
			must(t, os.Chmod(name, rights))
			old := ""
			if kept {
				old = name + "_old"
			}
			must(t, replaceFile(name, old, []byte("[]")))
			about, err := os.Stat(name)
			must(t, err)
			if about.Mode().Perm() != rights {
				t.Errorf("%v instead of %v", about.Mode(), rights)
			}
		}
	}
}

// TestFilesThatCannotBeReplaced: a file that is mounted alone into a container keeps its place.
func TestFilesThatCannotBeReplaced(t *testing.T) {
	name := filepath.Join(t.TempDir(), "ops.json")
	must(t, os.WriteFile(name, []byte("a longer list"), 0o644))
	busy := &os.LinkError{Op: "rename", Err: syscall.EBUSY}
	for _, content := range []string{"short", "a list that is longer"} {
		must(t, overwrite(name, []byte(content), busy))
		if got, err := os.ReadFile(name); string(got) != content || err != nil {
			t.Errorf("content is %q, %v", got, err)
		}
	}
	if err := overwrite(filepath.Join(t.TempDir(), "gone.json"), nil, busy); !errors.Is(err, syscall.EBUSY) {
		t.Errorf("got %v", err)
	}
}

func TestLeftoversOfAKilledProcessGo(t *testing.T) {
	o := Options{Dir: filepath.Join(t.TempDir(), "world"), Data: testData(t, 5141), New: &NewWorld{}}
	l, _ := openLevel(t, o)
	must(t, l.Close())
	left := []string{"level.dat.tmp", "players/data/x.dat.tmp", "players/data/x.dat_old.tmp", "players/stats/x.json.tmp", "dimensions/minecraft/overworld/data/minecraft/weather.dat.tmp",
		"data/minecraft/scoreboard.dat.tmp", "data/minecraft/maps/7.dat.tmp", "data/shop/command_storage.dat.tmp", "dimensions/minecraft/overworld/region/c.1.2.mcc.tmp", "dimensions/minecraft/the_nether/entities/c.1.2.mcc.tmp"}
	others := []string{"notes.tmp", "players/data/y.dat", "data/minecraft/maps/8.dat", "dimensions/minecraft/overworld/region/c.1.2.mcc", "dimensions/minecraft/overworld/region/mine.tmp"}
	for _, name := range slices.Concat(left, others) {
		file := filepath.Join(o.Dir, filepath.FromSlash(name))
		must(t, errors.Join(os.MkdirAll(filepath.Dir(file), 0o755), os.WriteFile(file, []byte("half"), 0o644)))
	}
	l, _ = openLevel(t, o)
	for _, name := range left {
		if filesys.Exists(filepath.Join(o.Dir, filepath.FromSlash(name))) {
			t.Errorf("%s is still there", name)
		}
	}
	for _, name := range others {
		if !filesys.Exists(filepath.Join(o.Dir, filepath.FromSlash(name))) {
			t.Errorf("%s is gone", name)
		}
	}
}
