package migrate

import (
	"bufio"
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/anvil"
	"github.com/sirin-interact/gopher/internal/adapter/store"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/platform/filesys"
	"github.com/sirin-interact/gopher/internal/platform/log"
)

// options are those of a server in dir that runs version.
func options(dir string, version registry.Version) Options {
	return Options{Dir: filepath.Join(dir, "world"), Own: filepath.Join(dir, ".gopher"), Version: version, Upgrader: fakeUpgrader{version: version}}
}

// kinds are all folders that an owner can come with.
var kinds = []struct {
	name     string
	make     func(testing.TB, string, registry.Version)
	from, to registry.Version
	software string
	convert  bool
	layout   string // of the result
}{
	{"vanilla up to 1.21.11", oldVanilla, v1211, v1211, vanilla, false, "old vanilla"},
	{"Paper up to 1.21.11", oldBukkit, v1211, v1211, "Paper", false, "old paper"},
	{"vanilla", newVanilla, v2641, v2641, vanilla, false, "vanilla"},
	{"Paper", newPaper, v2641, v2641, "Paper", false, "paper"},
	{"Spigot", newBukkit, v2641, v2641, "CraftBukkit or Spigot", true, "paper"},

	{"older vanilla for 1.21.11", oldVanilla, registry.Version{Name: "1.20.4", Data: 3700}, v1211, vanilla, true, "old vanilla"},
	{"older Paper for 1.21.11", oldBukkit, registry.Version{Name: "1.20.4", Data: 3700}, v1211, "Paper", true, "old paper"},
	{"vanilla up to 1.21.11 for 26.4.1", oldVanilla, v1211, v2641, vanilla, true, "vanilla"},
	{"Paper up to 1.21.11 for 26.4.1", oldBukkit, v1211, v2641, "Paper", true, "paper"},
	{"older vanilla for 26.4.1", newVanilla, v263, v2641, vanilla, true, "vanilla"},
	{"older Paper for 26.4.1", newPaper, v263, v2641, "Paper", true, "paper"},
	{"older Spigot for 26.4.1", newBukkit, v263, v2641, "CraftBukkit or Spigot", true, "paper"},
}

func TestEveryKindOfFolder(t *testing.T) {
	for _, k := range kinds {
		t.Run(k.name, func(t *testing.T) {
			dir := t.TempDir()
			o := options(dir, k.to)
			told := ""
			o.Moving = func() func(error) { told += "begun "; return func(err error) { told += fmt.Sprint(err) } }
			k.make(t, o.Dir, k.from)
			before := contentOf(t, dir)
			w, err := look(o.Dir)
			must(t, err)
			if w.software() != k.software {
				t.Errorf("it is taken for %s", w.software())
			}
			must(t, Run(t.Context(), o))
			if moves := k.from.Data < store.NewFolders && k.to.Data >= store.NewFolders; moves != (told == "begun <nil>") || !moves && told != "" {
				t.Errorf("whoever waits hears %q", told)
			}
			after := contentOf(t, dir)
			if !k.convert && !maps.Equal(before, after) {
				t.Errorf("the world has changed: %v", namesOf(after))
			}
			checkResult(t, o, k.layout)
			checkBackup(t, o, before, 1)
			if name, version, err := SavedBy(o.Dir); err != nil || name != k.to.Name || version != k.to.Data {
				t.Errorf("it belongs to %s %d, %v", name, version, err)
			}
			must(t, Run(t.Context(), o))
			if !maps.Equal(after, contentOf(t, dir)) {
				t.Error("the second start changes the world again")
			}
			checkBackup(t, o, before, 1)
		})
	}
}

// places says where the parts of a world are in every layout: region folders, players and what each dimension has of its own.
var places = map[string]struct {
	regions [3]string
	players string
	own     [3]string // folders with the saved data
}{
	"old vanilla": {[3]string{"world", "world/DIM-1", "world/DIM1"}, "world/playerdata", [3]string{}},
	"old paper":   {[3]string{"world", "world_nether/DIM-1", "world_the_end/DIM1"}, "world/playerdata", [3]string{}},
	"vanilla":     {[3]string{"world/" + overworld, "world/" + nether.folder, "world/" + theEnd.folder}, "world/players/data", [3]string{"world"}},
	"paper": {[3]string{"world/" + overworld, "world/" + nether.folder, "world/" + theEnd.folder}, "world/players/data",
		[3]string{"world/" + overworld, "world/" + nether.folder, "world/" + theEnd.folder}},
}

func checkResult(t *testing.T, o Options, layout string) {
	t.Helper()
	dir, want := filepath.Dir(o.Dir), places[layout]
	files := contentOf(t, dir)
	for i, word := range []string{"overworld", "", "end"} {
		if !strings.Contains(files[want.regions[i]+"/region/r.0.0.mca"], word) || !strings.HasPrefix(files[want.regions[i]+"/entities/r.0.0.mca"], "entities of ") {
			t.Errorf("no chunks in %s: %v", want.regions[i], namesOf(files))
		}
	}
	p := readData(t, filepath.Join(dir, filepath.FromSlash(want.players), player+".dat"))
	if v, _ := p.Int32("DataVersion"); v != o.Version.Data {
		t.Errorf("the player has data version %d", v)
	}
	if files[want.players+"/33333333-2222-3333-4444-555555555555.dat"] != "damaged" {
		t.Error("a player that nobody can read is lost")
	}
	for i, folder := range want.own {
		if folder == "" {
			continue
		}
		for _, name := range perDimension {
			data, _ := readData(t, filepath.Join(dir, filepath.FromSlash(folder), savedFile(name))).Compound("data")
			if number, _ := data.Int32("number"); number != int32(i+1) {
				t.Errorf("%s of %s has number %d", name, folder, number)
			}
		}
	}
	for name := range files {
		if strings.Contains(name, workDir) || layout == "paper" && (strings.HasPrefix(name, "world_") || strings.HasPrefix(name, "world/data/minecraft/w")) {
			t.Errorf("%s is left behind", name)
		}
	}
	if layout != "paper" {
		return
	}
	for i, folder := range want.own {
		id, _ := readData(t, filepath.Join(dir, folder, "data", "paper", "metadata.dat")).Compound("data")
		words, _ := id.Get("uuid")
		if w := int32('a'+i) * 0x01010101; !slices.Equal(words.([]int32), []int32{w, w, w, w}) {
			t.Errorf("the id of %s is %x", folder, words)
		}
		overrides, _ := readData(t, filepath.Join(dir, folder, "data", "paper", "level_overrides.dat")).Compound("data")
		if want := snbt(t, fmt.Sprintf(`{game_time:%dL,game_type:0,initialized:1b,spawn:{pos:[I;%d,70,0],yaw:0f,pitch:0f}}`, i+1, i+1)); !nbt.Equal(overrides, want) {
			t.Errorf("%s has %s", folder, nbt.Format(overrides))
		}
		values, _ := readData(t, filepath.Join(dir, folder, "data", "paper", "persistent_data_container.dat")).Compound("data")
		if v, _ := values.String("myplugin:key"); v != "value" {
			t.Errorf("%s has lost what a plugin has stored: %s", folder, nbt.Format(values))
		}
		notes := folder + "/of a plugin/notes.txt"
		if i == 0 {
			notes = "world/of a plugin/notes.txt"
		}
		if files[notes] != fmt.Sprintf("notes %d", i) {
			t.Errorf("the unknown file %s is lost", notes)
		}
	}
	if w, err := look(o.Dir); err != nil || !w.paper {
		t.Errorf("Paper would not take it for its own world, %v", err)
	}
}

func checkBackup(t *testing.T, o Options, original map[string]string, wanted int) {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(o.Own, backups))
	must(t, err)
	if len(entries) != wanted {
		t.Fatalf("there are %d backups", len(entries))
	}
	if kept := contentOf(t, filepath.Join(o.Own, backups, entries[len(entries)-1].Name())); !maps.Equal(kept, original) {
		t.Errorf("the backup has %v instead of %v", namesOf(kept), namesOf(original))
	}
}

func TestSettingsOfAWorldGoToItsDimension(t *testing.T) {
	o := options(t.TempDir(), v2641)
	oldBukkit(t, o.Dir, v1211)
	must(t, Run(t.Context(), o))
	for i, folder := range places["paper"].own {
		content, err := os.ReadFile(filepath.Join(filepath.Dir(o.Dir), folder, "paper-world.yml"))
		if err != nil || string(content) != fmt.Sprintf("number: %d\n", i) {
			t.Errorf("%s has %q, %v", folder, content, err)
		}
	}
}

// TestBordersKeepTheirNumbers: up to 1.21.8 the border of the nether is in the level.dat next to it, and Minecraft divides its position by eight.
func TestBordersKeepTheirNumbers(t *testing.T) {
	for _, own := range []bool{false, true} {
		dir := t.TempDir()
		from, w := filepath.Join(dir, "nether"), filepath.Join(dir, "world")
		write(t, filepath.Join(from, overworld, savedFile("world_border")), "of level.dat")
		write(t, filepath.Join(from, nether.folder, savedFile("world_border")), "of the dimension")
		must(t, paperWorld{w, v2641.Data}.take(from, nether, own))
		content, err := os.ReadFile(filepath.Join(w, nether.folder, savedFile("world_border")))
		if want := map[bool]string{false: "of level.dat", true: "of the dimension"}[own]; err != nil || string(content) != want {
			t.Errorf("own border %t: got the one %s, %v", own, content, err)
		}
	}
}

func TestDamagedLevelFiles(t *testing.T) {
	o := options(t.TempDir(), v2641)
	oldBukkit(t, o.Dir, v1211)
	must(t, os.Rename(filepath.Join(o.Dir, "level.dat"), filepath.Join(o.Dir, "level.dat_old")))
	write(t, filepath.Join(o.Dir, "level.dat"), "damaged")
	must(t, os.Remove(filepath.Join(o.Dir+"_nether", "level.dat")))
	must(t, os.Remove(filepath.Join(o.Dir+"_nether", "level.dat_old")))
	before := contentOf(t, filepath.Dir(o.Dir))
	must(t, Run(t.Context(), o))
	checkBackup(t, o, before, 1)
	for i, want := range []int32{1, 1, 3} { // the nether has the rules of the first world
		folder := filepath.Join(filepath.Dir(o.Dir), places["paper"].own[i])
		data, _ := readData(t, filepath.Join(folder, savedFile("game_rules"))).Compound("data")
		if number, _ := data.Int32("number"); number != want {
			t.Errorf("%s has the rules of world %d", folder, number)
		}
		if filesys.Exists(filepath.Join(folder, "data", "paper", "persistent_data_container.dat")) != (i != 1) {
			t.Errorf("%s has the wrong data of plugins", folder)
		}
	}
}

func TestDimensionsOfDatapacks(t *testing.T) {
	o := options(t.TempDir(), v2641)
	oldBukkit(t, o.Dir, v1211)
	more := strings.Replace(oldSettings, `"minecraft:the_end":`, `"mine:sky/high":{type:"mine:sky"},"minecraft:the_end":`, 1)
	levelOf(t, o.Dir, v1211, 1, more)
	folder := filepath.Join(o.Dir+"_mine_sky", "high")
	levelOf(t, folder, v1211, 4, more)
	write(t, filepath.Join(folder, "uid.dat"), uid('d'))
	region(t, filepath.Join(folder, "dimensions", "mine", "sky", "high"), "sky")
	before := contentOf(t, filepath.Dir(o.Dir))
	must(t, Run(t.Context(), o))
	checkResult(t, o, "paper")
	checkBackup(t, o, before, 1)
	sky := filepath.Join(o.Dir, "dimensions", "mine", "sky", "high")
	if content, err := os.ReadFile(filepath.Join(sky, "region", "r.0.0.mca")); err != nil || !strings.HasPrefix(string(content), "sky") {
		t.Errorf("the chunks are lost: %.20q, %v", content, err)
	}
	if filesys.Exists(o.Dir + "_mine_sky") {
		t.Error("the old folder is left")
	}
	if rules, _ := readData(t, filepath.Join(sky, savedFile("game_rules"))).Compound("data"); nbt.Format(rules) != "{number:4L}" {
		t.Errorf("it has the rules %s", nbt.Format(rules))
	}
}

func TestUnusedNetherStaysInTheBackup(t *testing.T) {
	o := options(t.TempDir(), v2641)
	oldBukkit(t, o.Dir, v1211)
	region(t, filepath.Join(o.Dir, "DIM-1"), "nether of another server")
	before := contentOf(t, filepath.Dir(o.Dir))
	must(t, Run(t.Context(), o))
	checkResult(t, o, "paper")
	checkBackup(t, o, before, 1)
	content, err := os.ReadFile(filepath.Join(o.Dir, nether.folder, "region", "r.0.0.mca"))
	if err != nil || !strings.HasPrefix(string(content), "netherx") {
		t.Errorf("the wrong nether is used: %.40s, %v", content, err)
	}
}

func TestWorldsOfGopher(t *testing.T) {
	t.Run("new", func(t *testing.T) {
		o := options(t.TempDir(), v2641)
		must(t, Run(t.Context(), o))
		newPaper(t, o.Dir, v2641)
		levelOf(t, o.Dir, v2641, 1, `,ServerBrands:["Gopher"]`)
		must(t, Run(t.Context(), o))
		if filesys.Exists(filepath.Join(o.Own, backups)) {
			t.Error("the world of this server got a backup")
		}
	})
	t.Run("of an earlier version", func(t *testing.T) {
		o := options(t.TempDir(), v2641)
		newVanilla(t, o.Dir, v2641)
		levelOf(t, o.Dir, v2641, 1, `,ServerBrands:["Gopher"]`)
		must(t, Run(t.Context(), o))
		if filesys.Exists(filepath.Join(o.Own, backups)) {
			t.Error("the world of this server got a backup")
		}
	})
	t.Run("upgraded", func(t *testing.T) {
		o := options(t.TempDir(), v263)
		newPaper(t, o.Dir, v263)
		must(t, Run(t.Context(), o))
		before := contentOf(t, filepath.Dir(o.Dir))
		o.Version, o.Upgrader = v2641, fakeUpgrader{version: v2641}
		time.Sleep(1100 * time.Millisecond) // the backups are named after the second
		write(t, filepath.Join(o.Dir, "changed.txt"), "by a player")
		before["world/changed.txt"] = "by a player"
		must(t, Run(t.Context(), o))
		checkResult(t, o, "paper")
		checkBackup(t, o, before, 2)
	})
}

func TestWorldWithoutLevelFile(t *testing.T) {
	o := options(t.TempDir(), v2641)
	newVanilla(t, o.Dir, v2641)
	must(t, os.Remove(filepath.Join(o.Dir, "level.dat")))
	must(t, os.Remove(filepath.Join(o.Dir, "level.dat_old")))
	before := contentOf(t, filepath.Dir(o.Dir))
	must(t, Run(t.Context(), o))
	checkBackup(t, o, before, 1)
}

func TestWorldsThatAreRefused(t *testing.T) {
	for name, c := range map[string]struct {
		make func(t *testing.T, o Options)
		want func(error) bool
	}{
		"newer": {func(t *testing.T, o Options) { newPaper(t, o.Dir, registry.Version{Name: "27.1", Data: 9000}) }, func(err error) bool {
			var wrong *store.VersionError
			return errors.As(err, &wrong) && wrong.Name == "27.1" && !wrong.Older()
		}},
		"too old": {func(t *testing.T, o Options) {
			writeSNBT(t, filepath.Join(o.Dir, "level.dat"), `{Data:{version:19132}}`)
		}, func(err error) bool { return strings.Contains(err.Error(), "before Minecraft 1.2") }},
		"in use": {func(t *testing.T, o Options) {
			oldBukkit(t, o.Dir, v1211)
			l, err := store.Lock(o.Dir+"_nether", store.Links{})
			must(t, err)
			t.Cleanup(func() { _ = l.Close() })
		}, func(err error) bool { return errors.Is(err, store.ErrLocked) }},
		"damaged": {func(t *testing.T, o Options) {
			write(t, filepath.Join(o.Dir, "level.dat"), "damaged")
			write(t, filepath.Join(o.Dir, "level.dat_old"), "damaged")
		}, func(err error) bool { return strings.Contains(err.Error(), "level.dat_old") }},
	} {
		t.Run(name, func(t *testing.T) {
			o := options(t.TempDir(), v2641)
			c.make(t, o)
			before := contentOf(t, filepath.Dir(o.Dir))
			if err := Run(t.Context(), o); err == nil || !c.want(err) {
				t.Errorf("got %v", err)
			}
			if !maps.Equal(before, contentOf(t, filepath.Dir(o.Dir))) || filesys.Exists(filepath.Join(o.Own, backups)) {
				t.Error("something was changed")
			}
		})
	}
}

func TestFailedUpgradeChangesNothing(t *testing.T) {
	o := options(t.TempDir(), v2641)
	oldBukkit(t, o.Dir, v1211)
	before := contentOf(t, filepath.Dir(o.Dir))
	broken := errors.New("wanted by the test")
	o.Upgrader = fakeUpgrader{version: v2641, broken: broken}
	if err := Run(t.Context(), o); !errors.Is(err, broken) {
		t.Errorf("got %v", err)
	}
	if after := contentOf(t, filepath.Dir(o.Dir)); !maps.Equal(before, after) {
		t.Errorf("the world has changed: %v", namesOf(after))
	}
	o.Upgrader = fakeUpgrader{version: v263}
	if err := Run(t.Context(), o); err == nil || !strings.Contains(err.Error(), "5023 instead of 5141") {
		t.Errorf("got %v", err)
	}
	o.Upgrader = fakeUpgrader{version: v2641}
	must(t, Run(t.Context(), o))
	checkResult(t, o, "paper")
	checkBackup(t, o, before, 1) // the first one is used again
}

func TestNoSpace(t *testing.T) {
	var full *SpaceError
	if err := needSpace(t.TempDir(), 1<<60, "a backup"); !errors.As(err, &full) || full.Need <= 1<<60 || full.Free <= 0 {
		t.Errorf("got %v", err)
	}
	must(t, needSpace(t.TempDir(), 1, "a backup"))
}

func TestWithoutBackup(t *testing.T) {
	o := options(t.TempDir(), v2641)
	o.NoBackup = true
	oldBukkit(t, o.Dir, v1211)
	must(t, Run(t.Context(), o))
	checkResult(t, o, "paper")
	if filesys.Exists(filepath.Join(o.Own, backups)) {
		t.Error("there is a backup")
	}
}

var errKilled = errors.New("killed by the test")

// killedAfter lets an exchange of files get a number of steps further, and then none, as when the process ends.
func killedAfter(steps int) func(string) error {
	return func(string) error {
		if steps--; steps < 0 {
			return errKilled
		}
		return nil
	}
}

// halfway interrupts the exchange of files at the first step that wanted accepts.
func halfway(t *testing.T, o Options, wanted func(journal) bool) {
	t.Helper()
	for steps := 0; ; steps = 1 {
		o.before = killedAfter(steps)
		if err := Run(t.Context(), o); !errors.Is(err, errKilled) {
			t.Fatalf("it was never interrupted at the right moment, %v", err)
		}
		j, err := readJournal(o.Dir)
		must(t, err)
		if wanted(j) {
			return
		}
	}
}

// TestInterruptedAtEveryStep stops the exchange of the files before each rename and lets the next start go on.
func TestInterruptedAtEveryStep(t *testing.T) {
	for _, k := range kinds {
		if k.from == k.to || k.name == "older vanilla for 1.21.11" || k.from == v263 {
			continue
		}
		t.Run(k.name, func(t *testing.T) {
			t.Parallel()
			begun := t.TempDir()
			o := options(begun, k.to)
			k.make(t, o.Dir, k.from)
			before := contentOf(t, begun)
			halfway(t, o, func(j journal) bool { return j.Step == stepOut })
			stops, stride := 0, 1
			if runtime.GOOS == "windows" {
				stride = 7 // files are slow there
			}
			for done := false; !done; stops += stride {
				dir := t.TempDir()
				must(t, os.CopyFS(dir, os.DirFS(begun)))
				o := options(dir, k.to)
				o.before = killedAfter(stops)
				err := Run(t.Context(), o)
				done = err == nil
				if err != nil && !errors.Is(err, errKilled) {
					t.Fatalf("stop %d: %v", stops, err)
				}
				o.before = nil
				if name, _, err := SavedBy(o.Dir); err != nil || name != k.to.Name {
					t.Fatalf("stop %d: the world is one of %s, %v", stops, name, err)
				}
				must(t, Run(t.Context(), o))
				checkResult(t, o, k.layout)
				checkBackup(t, o, before, 1)
			}
			if stops < 10 {
				t.Errorf("only %d stops", stops)
			}
		})
	}
}

func TestWorldUsedWhileItWasHalfConverted(t *testing.T) {
	o := options(t.TempDir(), v2641)
	oldBukkit(t, o.Dir, v1211)
	halfway(t, o, func(j journal) bool { return j.Step == stepIn && !filesys.Exists(filepath.Join(o.Dir, "level.dat")) })
	write(t, filepath.Join(o.Dir, "level.dat"), "of another server")
	if err := Run(t.Context(), o); err == nil || !strings.Contains(err.Error(), "put its backup in that place") {
		t.Errorf("got %v", err)
	}
	if content, err := os.ReadFile(filepath.Join(o.Dir, "level.dat")); err != nil || string(content) != "of another server" {
		t.Errorf("the file of the other server is %q, %v", content, err)
	}
}

const killedEnv = "GOPHER_TEST_MIGRATE"

// TestRunUntilKilled is a process that TestKilledProcess ends.
func TestRunUntilKilled(t *testing.T) {
	dir := os.Getenv(killedEnv)
	if dir == "" {
		t.Skip("only for TestKilledProcess")
	}
	fmt.Println("begins")
	must(t, Run(t.Context(), options(dir, v2641)))
	fmt.Println("done")
}

func TestKilledProcess(t *testing.T) {
	if testing.Short() {
		t.Skip("starts processes")
	}
	t.Parallel()
	kills, rounds := 0, 20
	if runtime.GOOS == "windows" {
		rounds = 2 // files are slow there
	}
	for range rounds {
		dir := t.TempDir()
		o := options(dir, v2641)
		oldBukkit(t, o.Dir, v1211)
		for i := range 40 { // so that it takes a while
			write(t, filepath.Join(o.Dir, "region", fmt.Sprintf("r.%d.1.mca", i)), strings.Repeat("chunk", 20000))
		}
		before := contentOf(t, dir)
		for limit, done := 4000, false; !done; limit += limit / 3 {
			cmd := exec.Command(os.Args[0], "-test.run=^TestRunUntilKilled$")
			cmd.Env = append(os.Environ(), killedEnv+"="+dir)
			out, err := cmd.StdoutPipe()
			must(t, err)
			must(t, cmd.Start())
			lines := bufio.NewScanner(out)
			for lines.Scan() {
				if lines.Text() == "begins" {
					time.AfterFunc(time.Duration(rand.IntN(limit))*time.Microsecond, func() { _ = cmd.Process.Kill() })
				}
				done = done || lines.Text() == "done"
			}
			_ = cmd.Wait()
			kills++
			if name, _, err := SavedBy(o.Dir); err != nil || name != v1211.Name && name != v2641.Name {
				t.Fatalf("after a kill the world is one of %q, %v", name, err)
			}
		}
		must(t, Run(t.Context(), o))
		checkResult(t, o, "paper")
		checkBackup(t, o, before, 1)
	}
	t.Logf("%d processes", kills)
}

func TestLinkedFolders(t *testing.T) {
	dir, elsewhere := t.TempDir(), t.TempDir()
	o := options(dir, v2641)
	oldBukkit(t, filepath.Join(elsewhere, "world"), v1211)
	before := contentOf(t, elsewhere)
	for _, name := range []string{"world", "world_nether", "world_the_end"} {
		if err := os.Symlink(filepath.Join(elsewhere, name), filepath.Join(dir, name)); err != nil {
			t.Skipf("no links here: %v", err)
		}
	}
	must(t, Run(t.Context(), o))
	checkBackup(t, o, before, 1)
	if content, err := os.ReadFile(filepath.Join(elsewhere, "world", nether.folder, "region", "r.0.0.mca")); err != nil || !strings.HasPrefix(string(content), "nether") {
		t.Errorf("the nether is not where the link leads to: %.20s, %v", content, err)
	}
}

func TestMessages(t *testing.T) {
	var lines strings.Builder
	out, err := log.Open("", &lines, false)
	must(t, err)
	o := options(t.TempDir(), v2641)
	o.Log = out.Logger()
	oldBukkit(t, o.Dir, v1211)
	must(t, Run(t.Context(), o))
	out.Close()
	for _, want := range []string{"comes from Minecraft 1.21.11 and Paper", "before anything is changed", "Older versions cannot open it afterwards", "report.txt"} {
		if !strings.Contains(lines.String(), want) {
			t.Errorf("%q is missing in\n%s", want, lines.String())
		}
	}
}

// TestFormatsOfOtherServers: Purpur, Leaf and others can keep chunks in files that would look like land without chunks.
func TestFormatsOfOtherServers(t *testing.T) {
	for _, name := range []string{"world/region/r.0.0.linear", "world_nether/DIM-1/region/r.-1.0.b_linear", "world/entities/r.5.5.linear"} {
		o := options(t.TempDir(), v2641)
		oldBukkit(t, o.Dir, v1211)
		write(t, filepath.Join(filepath.Dir(o.Dir), name), "chunks")
		before := contentOf(t, filepath.Dir(o.Dir))
		if err := Run(t.Context(), o); !errors.Is(err, ErrFormat) || !strings.Contains(err.Error(), filepath.Base(name)) {
			t.Errorf("got %v", err)
		}
		if !maps.Equal(before, contentOf(t, filepath.Dir(o.Dir))) || filesys.Exists(o.Own) {
			t.Error("something was changed")
		}
	}
	o, w := guest(t, v1211, v2641, "minecraft:overworld")
	write(t, filepath.Join(w.Dir, "region", "r.3.3.linear"), "chunks")
	if err := NewWorlds(o).TakeOver(t.Context(), w); !errors.Is(err, ErrFormat) || filesys.Exists(w.To) {
		t.Errorf("the world of a plugin: %v", err)
	}
}

// TestLinearFormat takes over a world whose server kept its chunks in files of the Linear format, which is documented.
func TestLinearFormat(t *testing.T) {
	const file = "r.0.0.linear" // made by the tool that comes with the format, with the chunks 0,0 and 5,1
	content, err := os.ReadFile(filepath.Join("testdata", file))
	must(t, err)
	for _, to := range []registry.Version{v1211, v2641} {
		dir := t.TempDir()
		o := options(dir, to)
		oldBukkit(t, o.Dir, v1211)
		for _, folder := range []string{"world/region", "world/entities", "world_nether/DIM-1/region"} {
			write(t, filepath.Join(dir, folder, file), string(content))
			must(t, os.RemoveAll(filepath.Join(dir, folder, "r.0.0.mca")))
		}
		before := contentOf(t, dir)
		must(t, Run(t.Context(), o))
		checkBackup(t, o, before, 1)
		main, below := "region", filepath.Join(dir, "world_nether", nether.old, "region")
		if to == v2641 {
			main, below = filepath.Join(filepath.FromSlash(overworld), "region"), filepath.Join(o.Dir, filepath.FromSlash(nether.folder), "region")
		}
		for _, folder := range []string{filepath.Join(o.Dir, main), below} {
			files, err := anvil.RegionFiles(folder)
			must(t, err)
			if len(files) != 1 || filesys.Exists(filepath.Join(folder, file)) {
				t.Errorf("%s has %v", folder, files)
			}
		}
		if report, err := os.ReadFile(filepath.Join(o.Own, reportFile)); err != nil || !strings.Contains(string(report), "set to the Linear format") {
			t.Errorf("the report says %s, %v", report, err)
		}
		again := contentOf(t, dir)
		must(t, Run(t.Context(), o))
		if !maps.Equal(again, contentOf(t, dir)) {
			t.Error("the second start changes something")
		}
	}
}
