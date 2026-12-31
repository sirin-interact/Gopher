package migrate

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/store"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/platform/filesys"
	"github.com/sirin-interact/gopher/internal/platform/log"
)

var v1204 = registry.Version{Name: "1.20.4", Data: 3700}

// lobby makes the folder that a server up to 1.21.11 has for the world of a plugin.
func lobby(tb testing.TB, dir string, version registry.Version, kind string) {
	tb.Helper()
	levelOf(tb, dir, version, 9, strings.Replace(oldSettings, "seed:77L", "seed:99L", 1))
	folder := map[string]string{"minecraft:overworld": dir, nether.dim: filepath.Join(dir, nether.old), theEnd.dim: filepath.Join(dir, theEnd.old)}[kind]
	region(tb, folder, "lobby")
	writeSNBT(tb, filepath.Join(folder, "data", "raids.dat"), fmt.Sprintf(`{DataVersion:%d,data:{raids:9}}`, version.Data))
	write(tb, filepath.Join(dir, "uid.dat"), uid('l'))
	write(tb, filepath.Join(dir, "paper-world.yml"), "number: 9\n")
	write(tb, filepath.Join(dir, "of a plugin", "notes.txt"), "notes")
}

// guest is a server of a version whose level is ready, with a lobby beside it that a plugin is about to open.
func guest(tb testing.TB, from, to registry.Version, kind string) (Options, World) {
	tb.Helper()
	top := tb.TempDir()
	o := options(top, to)
	if to.Data >= store.NewFolders {
		newPaper(tb, o.Dir, to)
	} else {
		oldBukkit(tb, o.Dir, to)
	}
	w := World{Name: "Lobby", Kind: kind, Dir: filepath.Join(top, "Lobby")}
	if to.Data >= store.NewFolders {
		w.To = filepath.Join(o.Dir, "dimensions", "minecraft", "lobby")
	}
	lobby(tb, w.Dir, from, kind)
	return o, w
}

func backupsOf(tb testing.TB, o Options, name string) (found []string) {
	tb.Helper()
	found, err := filepath.Glob(filepath.Join(o.Own, backups, name+"_*"))
	must(tb, err)
	return found
}

func TestWorldsOfPluginsMoveIntoTheLevel(t *testing.T) {
	for _, from := range []registry.Version{v1204, v1211} {
		for _, kind := range []string{"minecraft:overworld", nether.dim, theEnd.dim} {
			t.Run(from.Name+" "+kind, func(t *testing.T) {
				o, w := guest(t, from, v2641, kind)
				before, level := contentOf(t, w.Dir), contentOf(t, o.Dir)
				must(t, NewWorlds(o).TakeOver(t.Context(), w))
				after := contentOf(t, w.To)
				if !strings.HasPrefix(after["region/r.0.0.mca"], "lobby") || !strings.HasPrefix(after["entities/r.0.0.mca"], "entities of lobby") ||
					after["paper-world.yml"] != "number: 9\n" || after["of a plugin/notes.txt"] != "notes" {
					t.Errorf("the world has %v", namesOf(after))
				}
				for _, name := range []string{"region/r.0.0.mca", "data/paper/metadata.dat", "data/paper/level_overrides.dat"} {
					if after[name] == "" {
						t.Errorf("%s is missing", name)
					}
				}
				if after["data/minecraft/raids.dat"]+after["data/raids.dat"] == "" { // the upgrade of these tests leaves the second one alone
					t.Error("the raids are missing")
				}
				settings, _ := readData(t, filepath.Join(w.To, savedFile("world_gen_settings"))).Compound("data")
				rules, _ := readData(t, filepath.Join(w.To, savedFile("game_rules"))).Compound("data")
				if seed, _ := settings.Int64("seed"); seed != 99 || nbt.Format(rules) != "{number:9L}" {
					t.Errorf("the seed is %d, the rules are %s", seed, nbt.Format(rules))
				}
				id, _ := readData(t, filepath.Join(w.To, "data", "paper", "metadata.dat")).Compound("data")
				if words, _ := id.Get("uuid"); fmt.Sprintf("%x", words) != "[6c6c6c6c 6c6c6c6c 6c6c6c6c 6c6c6c6c]" {
					t.Errorf("the id is %x", words)
				}
				own, _ := readData(t, filepath.Join(w.To, "data", "paper", "level_overrides.dat")).Compound("data")
				if want := snbt(t, `{game_time:9L,game_type:0,initialized:1b,spawn:{pos:[I;9,70,0],yaw:0f,pitch:0f}}`); !nbt.Equal(own, want) {
					t.Errorf("its own settings are %s", nbt.Format(own))
				}
				if filesys.Exists(w.Dir) || filesys.Exists(filepath.Join(o.Dir, workDir)) {
					t.Error("something is left behind")
				}
				for name, content := range contentOf(t, o.Dir) {
					if !strings.HasPrefix(name, "dimensions/minecraft/lobby/") && level[name] != content {
						t.Errorf("%s of the level has changed", name)
					}
				}
				kept := backupsOf(t, o, "Lobby")
				if len(kept) != 1 || !maps.Equal(contentOf(t, filepath.Join(kept[0], "Lobby")), before) {
					t.Errorf("the backups are %v", kept)
				}
				report, err := os.ReadFile(filepath.Join(o.Own, reportFile))
				if err != nil || !strings.Contains(string(report), "World Lobby") || !strings.Contains(string(report), kept[0]) {
					t.Errorf("the report says %s, %v", report, err)
				}
				must(t, NewWorlds(o).TakeOver(t.Context(), w))
				if !maps.Equal(contentOf(t, w.To), after) || len(backupsOf(t, o, "Lobby")) != 1 {
					t.Error("the next start changes the world again")
				}
			})
		}
	}
}

func TestWorldsOfPluginsStayInTheirFolder(t *testing.T) {
	for _, c := range []struct {
		from  registry.Version
		saved int32
	}{{v1204, v1211.Data}, {v1211, v1211.Data}} {
		o, w := guest(t, c.from, v1211, "minecraft:overworld")
		write(t, filepath.Join(w.Dir+"_nether", "level.dat"), "of another plugin")
		before := contentOf(t, w.Dir)
		must(t, NewWorlds(o).TakeOver(t.Context(), w))
		after := contentOf(t, w.Dir)
		if version, err := versionOf(w.Dir); err != nil || version != c.saved || !strings.HasPrefix(after["region/r.0.0.mca"], "lobby") || after["uid.dat"] != uid('l') {
			t.Errorf("version %d with %v, %v", version, namesOf(after), err)
		}
		if kept := backupsOf(t, o, "Lobby"); len(kept) != 1 || !maps.Equal(contentOf(t, filepath.Join(kept[0], "Lobby")), before) {
			t.Errorf("the backups are %v", kept)
		}
		must(t, NewWorlds(o).TakeOver(t.Context(), w))
		if len(backupsOf(t, o, "Lobby")) != 1 {
			t.Error("the next start makes another backup")
		}
		if content, err := os.ReadFile(filepath.Join(w.Dir+"_nether", "level.dat")); err != nil || string(content) != "of another plugin" {
			t.Errorf("the world beside it has changed, %v", err)
		}
	}
}

func TestWorldsOfPluginsThatAreRefused(t *testing.T) {
	for name, c := range map[string]struct {
		make func(t *testing.T, w World)
		want string
	}{
		"newer": {func(t *testing.T, w World) {
			levelOf(t, w.Dir, registry.Version{Name: "27.1", Data: 9000}, 1, oldSettings)
		}, "Minecraft 27.1"},
		"without level": {func(t *testing.T, w World) {
			must(t, errors.Join(os.Remove(filepath.Join(w.Dir, "level.dat")), os.Remove(filepath.Join(w.Dir, "level.dat_old"))))
		}, "level.dat is missing"},
		"damaged":    {func(t *testing.T, w World) { write(t, filepath.Join(w.Dir, "level.dat"), "damaged") }, "level.dat"},
		"in the way": {func(t *testing.T, w World) { write(t, filepath.Join(w.To, "notes.txt"), "of the owner") }, "in the way"},
		"in use": {func(t *testing.T, w World) {
			l, err := store.Lock(w.Dir, store.Links{})
			must(t, err)
			t.Cleanup(func() { _ = l.Close() })
		}, store.ErrLocked.Error()},
	} {
		t.Run(name, func(t *testing.T) {
			o, w := guest(t, v1211, v2641, "minecraft:overworld")
			c.make(t, w)
			before := contentOf(t, filepath.Dir(o.Dir))
			if err := NewWorlds(o).TakeOver(t.Context(), w); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("got %v", err)
			}
			if !maps.Equal(before, contentOf(t, filepath.Dir(o.Dir))) || filesys.Exists(filepath.Join(o.Own, backups)) {
				t.Error("something was changed")
			}
		})
	}
}

func TestWorldsOfPluginsThatAreThereAlready(t *testing.T) {
	o, w := guest(t, v1211, v2641, "minecraft:overworld")
	region(t, w.To, "the new one")
	before := contentOf(t, filepath.Dir(o.Dir))
	var lines strings.Builder
	out, err := log.Open("", &lines, false)
	must(t, err)
	o.Log = out.Logger()
	must(t, NewWorlds(o).TakeOver(t.Context(), w))
	out.Close()
	if !maps.Equal(before, contentOf(t, filepath.Dir(o.Dir))) {
		t.Error("something was changed")
	}
	if !strings.Contains(lines.String(), "is not used") {
		t.Errorf("nobody tells about the old folder: %s", lines.String())
	}
	// Folders of other things with the name of a world are none of our business.
	must(t, os.RemoveAll(w.To))
	must(t, os.RemoveAll(w.Dir))
	write(t, filepath.Join(w.Dir, "config.yml"), "of a plugin")
	must(t, NewWorlds(o).TakeOver(t.Context(), w))
	if filesys.Exists(w.To) || filesys.Exists(filepath.Join(o.Own, backups)) {
		t.Error("a folder without a world was taken over")
	}
}

func TestInterruptedMoveOfAWorld(t *testing.T) {
	for stops := range 3 {
		o, w := guest(t, v1211, v2641, "minecraft:overworld")
		before := contentOf(t, w.Dir)
		o.before = killedAfter(stops)
		err := NewWorlds(o).TakeOver(t.Context(), w)
		if stops < 2 && !errors.Is(err, errKilled) || stops == 2 && err != nil {
			t.Fatalf("stop %d: %v", stops, err)
		}
		if stops < 2 {
			now := contentOf(t, w.Dir)
			delete(now, workDir+"/"+movedFile)
			if !maps.Equal(before, now) {
				t.Fatalf("stop %d: the old folder has changed", stops)
			}
		}
		o.before = nil
		must(t, NewWorlds(o).TakeOver(t.Context(), w))
		if after := contentOf(t, w.To); !strings.HasPrefix(after["region/r.0.0.mca"], "lobby") || filesys.Exists(w.Dir) || len(backupsOf(t, o, "Lobby")) != 1 {
			t.Errorf("stop %d: the world has %v", stops, namesOf(after))
		}
	}
}

// TestWorldsAreCompleteBeforePlugins: plugins look into the folder of a world first and forget one without its files, so the next start has to
// end an interrupted takeover before they do.
func TestWorldsAreCompleteBeforePlugins(t *testing.T) {
	for stops, done := 0, false; !done; stops++ {
		o, w := guest(t, v1204, v1211, "minecraft:overworld")
		o.before = killedAfter(stops)
		err := NewWorlds(o).TakeOver(t.Context(), w)
		if done = err == nil; !done && !errors.Is(err, errKilled) {
			t.Fatal(err)
		}
		o.before = nil
		worlds := NewWorlds(o)
		worlds.Finish(t.Context())
		if seen := contentOf(t, w.Dir); !strings.HasPrefix(seen["region/r.0.0.mca"], "lobby") || !store.HasLevel(w.Dir) || seen["uid.dat"] != uid('l') {
			t.Fatalf("stop %d: plugins find %v", stops, namesOf(seen))
		}
		must(t, worlds.TakeOver(t.Context(), w))
		report, _ := os.ReadFile(filepath.Join(o.Own, reportFile))
		if filesys.Exists(filepath.Join(w.Dir, workDir)) || len(backupsOf(t, o, "Lobby")) != 1 || !strings.Contains(string(report), "World Lobby") {
			t.Errorf("stop %d: %d backups, the report says %s", stops, len(backupsOf(t, o, "Lobby")), report)
		}
	}
	o, w := guest(t, v1211, v2641, "minecraft:overworld")
	o.before = killedAfter(1)
	if err := NewWorlds(o).TakeOver(t.Context(), w); !errors.Is(err, errKilled) {
		t.Fatal(err)
	}
	must(t, os.Remove(filepath.Join(w.Dir, "level.dat")))
	o.before = nil
	NewWorlds(o).Finish(t.Context())
	if filesys.Exists(w.Dir) || !hasChunks(w.To) {
		t.Error("the former folder of a world is still there")
	}
}

// TestCopiesOfAWorldHaveOneBackup: minigames copy a map for every round.
func TestCopiesOfAWorldHaveOneBackup(t *testing.T) {
	for _, to := range []registry.Version{v1211, v2641} {
		o, w := guest(t, v1204, to, "minecraft:overworld")
		copied := filepath.Join(filepath.Dir(o.Dir), "plugins", "map")
		must(t, os.MkdirAll(filepath.Dir(copied), 0o755))
		must(t, os.CopyFS(copied, os.DirFS(w.Dir)))
		worlds := NewWorlds(o)
		must(t, worlds.TakeOver(t.Context(), w))
		for round := range 3 {
			next := w
			next.Name = fmt.Sprintf("round%d", round)
			next.Dir = filepath.Join(filepath.Dir(o.Dir), next.Name)
			if w.To != "" {
				next.To = filepath.Join(filepath.Dir(w.To), next.Name)
			}
			must(t, os.CopyFS(next.Dir, os.DirFS(copied)))
			must(t, worlds.TakeOver(t.Context(), next))
			if w.To != "" && !filesys.Exists(filepath.Join(next.To, "region", "r.0.0.mca")) {
				t.Errorf("round %d has no land", round)
			}
		}
		if entries, err := os.ReadDir(filepath.Join(o.Own, backups)); err != nil || len(entries) != 1 {
			t.Errorf("there are %d backups, %v", len(entries), err)
		}
	}
}

func TestWorldsWithoutABackupLoseNothing(t *testing.T) {
	o, w := guest(t, v1211, v2641, "minecraft:overworld")
	o.NoBackup = true
	write(t, filepath.Join(w.Dir, "data", "scoreboard.dat"), "of the old server")
	region(t, filepath.Join(w.Dir, nether.old), "nether")
	must(t, NewWorlds(o).TakeOver(t.Context(), w))
	all := strings.Join(namesOf(contentOf(t, w.To)), " ")
	for _, name := range []string{"scoreboard.dat", "the_nether/region/r.0.0.mca", " region/r.0.0.mca"} {
		if !strings.Contains(all, name) {
			t.Errorf("%s is missing in %s", name, all)
		}
	}
}

// Many plugins copy only the land of a map, without its level.dat.
func TestCopiesOfLandAloneHaveNoBackup(t *testing.T) {
	o, w := guest(t, v1211, v1211, "minecraft:overworld")
	worlds := NewWorlds(o)
	for round := range 3 {
		next := w
		next.Name = fmt.Sprintf("round%d", round)
		next.Dir = filepath.Join(filepath.Dir(o.Dir), next.Name)
		region(t, next.Dir, "a map")
		must(t, worlds.TakeOver(t.Context(), next))
	}
	if filesys.Exists(filepath.Join(o.Own, backups)) {
		t.Error("the copies fill the disk with backups")
	}
	must(t, os.Remove(filepath.Join(w.Dir, "level.dat")))
	must(t, os.Remove(filepath.Join(w.Dir, "level.dat_old")))
	must(t, worlds.TakeOver(t.Context(), w))
	if len(backupsOf(t, o, "Lobby")) != 1 {
		t.Error("a world that was there before has no backup")
	}
}

// A folder that comes while the server runs may be the only one of its kind, although a world of the same seed has a backup.
func TestWorldsWithTheSeedOfAnotherLoseNothing(t *testing.T) {
	o, w := guest(t, v1211, v2641, "minecraft:overworld")
	worlds := NewWorlds(o)
	must(t, worlds.TakeOver(t.Context(), w))
	other := World{Name: "Older", Kind: w.Kind, Dir: filepath.Join(filepath.Dir(o.Dir), "Older"), To: filepath.Join(filepath.Dir(w.To), "older")}
	lobby(t, other.Dir, v1211, w.Kind)
	write(t, filepath.Join(other.Dir, "data", "scoreboard.dat"), "of this world")
	must(t, worlds.TakeOver(t.Context(), other))
	if len(backupsOf(t, o, "Older")) != 0 {
		t.Skip("it has a backup")
	}
	if all := strings.Join(namesOf(contentOf(t, other.To)), " "); !strings.Contains(all, "scoreboard.dat") {
		t.Errorf("the scoreboard is gone: %s", all)
	}
}
