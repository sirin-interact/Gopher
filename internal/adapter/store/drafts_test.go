package store

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// ways are all that write to a world.
var ways = map[string]func(*Level, *port.LevelInfo, *world.Dimension) error{
	"finish": func(l *Level, _ *port.LevelInfo, d *world.Dimension) error { return l.FinishWorld(d) },
	"chunks": func(l *Level, _ *port.LevelInfo, d *world.Dimension) error { return l.Settle(d.Key) },
	"state": func(l *Level, _ *port.LevelInfo, d *world.Dimension) error {
		return l.PutWorld(d, port.WorldState{Spawn: geom.BlockPos{Y: 9}, Begun: true})
	},
	"data": func(l *Level, _ *port.LevelInfo, d *world.Dimension) error {
		return l.PutSaved(d, "minecraft:game_rules", nbt.NewCompound().PutBool("minecraft:pvp", false))
	},
	"save":  func(l *Level, info *port.LevelInfo, _ *world.Dimension) error { return l.Save(info) },
	"drop":  func(l *Level, _ *port.LevelInfo, d *world.Dimension) error { return l.DropWorld(d) },
	"close": func(l *Level, _ *port.LevelInfo, _ *world.Dimension) error { return l.Close() },
}

// dataBelow leaves out the lock, which nobody can wait with.
func dataBelow(t *testing.T, dir string) []string {
	return slices.DeleteFunc(filesBelow(t, dir), func(name string) bool { return strings.HasSuffix(name, "session.lock") })
}

func TestNobodyWritesToAWorldBeforeItsSeed(t *testing.T) {
	for _, version := range []int32{4671, 5141} {
		for name, write := range ways {
			top := t.TempDir()
			o := Options{Dir: filepath.Join(top, "world"), Data: testData(t, version), New: &NewWorld{Seed: 7}}
			l, info := openLevel(t, o)
			must(t, l.Save(info))
			before := dataBelow(t, top)
			s, err := l.AddWorld(arena(t, 42))
			must(t, err)
			if now := dataBelow(t, top); !slices.Equal(now, before) {
				t.Errorf("version %d: a new world waits for %q", version, now)
			}
			if _, err := os.Stat(l.WorldFolder(s.Dimension)); err != nil {
				t.Errorf("version %d: plugins find no folder: %v", version, err)
			}
			if settings, err := l.Saved(s.Dimension, genSettings); err != nil {
				t.Error(err)
			} else if seed, _ := settings.Int64("seed"); seed != 42 {
				t.Errorf("version %d: the seed is %d", version, seed)
			}
			if err := write(l, info, s.Dimension); err != nil {
				t.Errorf("version %d, %s: %v", version, name, err)
			}
			if n := l.drafts.count.Load(); n != 0 {
				t.Errorf("version %d, %s: %d drafts are left", version, name, n)
			}
			l.unlock() // as if the process had been killed
			l, _ = openLevel(t, o)
			if again, err := l.AddWorld(arena(t, 1)); err != nil || again.Seed != 42 || again.ID != s.ID {
				t.Errorf("version %d, %s: the world came back as %+v, %v", version, name, again, err)
			}
			must(t, l.Close())
		}
	}
}

func TestDraftsThatCannotBeWritten(t *testing.T) {
	o := Options{Dir: filepath.Join(t.TempDir(), "world"), Data: testData(t, 5141), New: &NewWorld{}}
	l, info := openLevel(t, o)
	s, err := l.AddWorld(arena(t, 42))
	must(t, err)
	folder := l.Folder("minecraft:arena")
	inTheWay := filepath.Join(folder, "data", "minecraft")
	must(t, os.MkdirAll(filepath.Dir(inTheWay), 0o755))
	must(t, os.WriteFile(inTheWay, nil, 0o644))
	info.Dimensions = append(info.Dimensions, s.Dimension)
	for name, write := range ways {
		if name == "drop" || name == "close" {
			continue
		}
		if err := write(l, info, s.Dimension); err == nil {
			t.Errorf("%s: nobody hears that the seed is not on the disk", name)
		}
		if files := filesBelow(t, folder); !slices.Equal(files, []string{"data/minecraft"}) {
			t.Errorf("%s: written without the seed: %q", name, files)
		}
	}
	info.GameTime = 77
	if err := l.Save(info); err == nil {
		t.Error("nobody hears that a world is not saved")
	}
	if own, err := l.savedOverrides(overworld); err != nil {
		t.Error(err)
	} else if at, _ := own.Int64("game_time"); at != 77 {
		t.Errorf("a world that cannot be written has stopped the overworld at %d", at)
	}
	must(t, os.Remove(inTheWay))
	must(t, l.PutWorld(s.Dimension, port.WorldState{Spawn: geom.BlockPos{Y: 9}, Begun: true}))
	must(t, l.Close())
	l, _ = openLevel(t, o)
	if again, err := l.AddWorld(arena(t, 1)); err != nil || again.Seed != 42 || again.ID != s.ID || again.State.Spawn.Y != 9 {
		t.Errorf("the world came back as %+v, %v", again, err)
	}
}

func TestWorldsThatCannotBeOpenedLeaveNoDrafts(t *testing.T) {
	for _, version := range []int32{4671, 5141} {
		l, _ := openLevel(t, Options{Dir: filepath.Join(t.TempDir(), "world"), Data: testData(t, version), New: &NewWorld{}})
		w := arena(t, 1)
		w.Kind = "minecraft:moon"
		if _, err := l.AddWorld(w); err == nil {
			t.Errorf("version %d: made a moon", version)
		}
		if n := l.drafts.count.Load(); n != 0 || l.drafts.of != "" {
			t.Errorf("version %d: %d drafts of the moon", version, n)
		}
	}
}

// TestSaveKnowsWhoIsThere saves with a list of worlds that is older than the last changes.
func TestSaveKnowsWhoIsThere(t *testing.T) {
	for _, version := range []int32{4671, 5141} {
		top := t.TempDir()
		l, info := openLevel(t, Options{Dir: filepath.Join(top, "world"), Data: testData(t, version), New: &NewWorld{}})
		info.Raw.PutBool("initialized", true)
		s, err := l.AddWorld(arena(t, 42))
		must(t, err)
		info.Dimensions = append(info.Dimensions, s.Dimension)
		must(t, l.Save(info))
		folder := l.WorldFolder(s.Dimension)
		must(t, l.DropWorld(s.Dimension))
		again, err := l.AddWorld(arena(t, 1))
		must(t, err)
		if again.State.Begun {
			t.Errorf("version %d: the spawn of the level counts as that of the arena", version)
		}
		must(t, l.DropWorld(again.Dimension))
		must(t, os.RemoveAll(folder))
		must(t, l.Save(info))
		if _, err := os.Stat(folder); !os.IsNotExist(err) {
			t.Errorf("version %d: the folder of a dropped world is back: %v", version, err)
		}
	}
}
