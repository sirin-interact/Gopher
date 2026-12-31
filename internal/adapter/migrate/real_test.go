package migrate

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/anvil"
	"github.com/sirin-interact/gopher/internal/adapter/helper"
	"github.com/sirin-interact/gopher/internal/adapter/provision"
	"github.com/sirin-interact/gopher/internal/adapter/store"
	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
)

// edition is an official server that is on this machine.
type edition struct {
	data    *registry.Data
	runtime helper.Runtime
}

func (e edition) String() string { return e.data.Version.Name }

// known are the editions, which are opened only once.
var known struct {
	sync.Mutex
	all []edition
	dir string // for as long as the tests run
}

func TestMain(m *testing.M) {
	code := m.Run()
	if known.dir != "" {
		_ = os.RemoveAll(known.dir)
	}
	os.Exit(code)
}

// editions opens <version>/server.jar below GOPHER_MOJANG. GOPHER_CACHE may name a folder that keeps what is made of them.
func editions(t *testing.T) []edition {
	mojang := os.Getenv("GOPHER_MOJANG")
	if mojang == "" {
		t.Skip("GOPHER_MOJANG is not set")
	}
	known.Lock()
	defer known.Unlock()
	if known.all != nil {
		return known.all
	}
	java, err := provision.FindJava(t.Context(), "")
	must(t, err)
	known.dir, err = os.MkdirTemp("", "")
	must(t, err)
	var all []edition
	for _, version := range provision.Versions() {
		server := filepath.Join(known.dir, version)
		for from, to := range map[string]string{"server.jar": ".jar", "server_mappings.txt": "_mappings.txt"} {
			if content, err := os.ReadFile(filepath.Join(mojang, version, from)); err == nil {
				write(t, filepath.Join(server, "cache", "mojang_"+version+to), string(content))
			}
		}
		p, err := provision.New(provision.Options{ServerDir: server, CacheDir: os.Getenv("GOPHER_CACHE"), Offline: true})
		must(t, err)
		pack, err := p.Pack(t.Context(), version)
		must(t, err)
		data, err := versionpack.Load(versionpack.Options{Pack: pack.Static, Bundle: pack.Datapack})
		must(t, err)
		jars, err := p.ServerJars(t.Context(), version)
		must(t, err)
		all = append(all, edition{data, helper.Runtime{Java: java.Path, Major: java.Major, ClassPath: jars}})
	}
	known.all = all
	return all
}

// helper claims the consent of the operator only for the files that the tests run with.
func (e edition) helper(t *testing.T) *helper.Helper {
	h := helper.New(helper.Options{
		EULAAccepted: true, Runtime: func(context.Context) (helper.Runtime, error) { return e.runtime, nil }, Data: e.data, Dir: t.TempDir(), Threads: 4,
	})
	t.Cleanup(func() { must(t, h.Close()) })
	return h
}

var arena = sync.OnceValues(func() (*offheap.Arena[world.Class, world.Ref], error) {
	return offheap.New[world.Class, world.Ref](1<<30, nil)
})

// opened is a world as the server sees it.
type opened struct {
	data   *registry.Data
	level  *store.Level
	info   *port.LevelInfo
	chunks *anvil.Store
	main   *world.Dimension
}

// open needs a helper only for a world whose chunks are from older versions.
func (e edition) open(t *testing.T, dir string, h *helper.Helper, change ...func(*helper.World)) *opened {
	t.Helper()
	w := &opened{data: e.data}
	var upgrader port.Upgrader
	if h != nil {
		upgrader = h
	}
	w.level = store.NewLevel(store.Options{Dir: dir, Data: e.data, Upgrader: upgrader})
	var err error
	w.info, err = w.level.Open(t.Context())
	must(t, err)
	t.Cleanup(func() { must(t, w.level.Close()) })
	if h != nil {
		settings, err := w.level.Saved(nil, "minecraft:world_gen_settings")
		must(t, err)
		about := helper.World{Dir: dir, Folder: w.level.Folder, Settings: settings, Level: w.info.Raw}
		for _, f := range change {
			f(&about)
		}
		must(t, h.Open(about))
		t.Cleanup(func() {
			dimensions, _ := settings.Compound("dimensions")
			for name := range dimensions.All() {
				h.Drop(key.Key(name))
			}
		})
	}
	w.chunks, err = anvil.New(anvil.Options{Data: e.data, Folder: w.level.Folder, Upgrader: upgrader})
	must(t, err)
	t.Cleanup(func() { must(t, w.chunks.Close()) })
	states, err := world.NewStates(e.data)
	must(t, err)
	slots, err := arena()
	must(t, err)
	w.main = w.info.Dimensions[0]
	must(t, w.main.Bind(slots, states))
	return w
}

// layouts turn a world of vanilla into the folders of other servers.
var layouts = map[string]func(t *testing.T, dir string, version registry.Version){
	"vanilla": func(*testing.T, string, registry.Version) {},
	"spigot":  toBukkit,
	"paper": func(t *testing.T, dir string, version registry.Version) {
		toBukkit(t, dir, version)
		if version.Data >= store.NewFolders { // before, both are the same
			must(t, Run(t.Context(), Options{Dir: dir, Own: t.TempDir(), Version: version}))
		}
	},
}

func toBukkit(t *testing.T, dir string, version registry.Version) {
	for i, s := range []side{nether, theEnd} {
		folder := dir + s.suffix
		inside := filepath.FromSlash(s.inside(version.Data < store.NewFolders))
		must(t, os.MkdirAll(filepath.Dir(filepath.Join(folder, inside)), 0o755))
		must(t, os.Rename(filepath.Join(dir, inside), filepath.Join(folder, inside)))
		root := readData(t, filepath.Join(dir, "level.dat"))
		level, _ := root.Compound("Data")
		level.Put("Time", int64(1000+i))
		must(t, writeNBT(filepath.Join(folder, "level.dat"), root))
		write(t, filepath.Join(folder, "uid.dat"), uid(byte('b'+i)))
		if version.Data >= store.NewFolders {
			must(t, os.CopyFS(filepath.Join(folder, "data"), os.DirFS(filepath.Join(dir, "data"))))
		}
	}
	write(t, filepath.Join(dir, "uid.dat"), uid('a'))
}

// TestRealWorlds converts worlds that the game itself has written to every newer version. It needs world/<version> below GOPHER_REFERENCE.
func TestRealWorlds(t *testing.T) {
	t.Parallel()
	all, reference := editions(t), os.Getenv("GOPHER_REFERENCE")
	if reference == "" {
		t.Skip("GOPHER_REFERENCE is not set")
	}
	for i, to := range all[1:] {
		t.Run(to.String(), func(t *testing.T) {
			t.Parallel()
			h := to.helper(t)
			for _, from := range all[:i+1] {
				for _, layout := range slices.Sorted(maps.Keys(layouts)) {
					t.Run("from "+from.String()+"/"+layout, func(t *testing.T) {
						convertWorld(t, h, from, to, filepath.Join(reference, "world", from.String(), "universe", "world"), layout)
					})
				}
			}
		})
	}
}

func convertWorld(t *testing.T, h *helper.Helper, from, to edition, original, layout string) {
	dir := t.TempDir()
	o := Options{Dir: filepath.Join(dir, "world"), Own: filepath.Join(dir, ".gopher"), Version: to.data.Version, Upgrader: h}
	must(t, os.CopyFS(o.Dir, os.DirFS(original)))
	layouts[layout](t, o.Dir, from.data.Version)
	must(t, Run(t.Context(), o))

	backup, err := filepath.Glob(filepath.Join(o.Own, backups, "world_*", "world"))
	must(t, err)
	if len(backup) != 1 {
		t.Fatalf("the backups are %v", backup)
	}
	before, after := from.open(t, backup[0], nil), to.open(t, o.Dir, h)
	if a, b := before.info, after.info; a.Seed != b.Seed || a.Spawn != b.Spawn || a.GameTime != b.GameTime || a.Difficulty != b.Difficulty {
		t.Errorf("%+v is %+v now", a, b)
	}
	for i, id := range []key.Key{"minecraft:overworld", "minecraft:the_nether", "minecraft:the_end"} {
		if got := after.info.WorldIDs[id]; layout != "vanilla" && string(got[:]) != uid(byte('a'+i)) {
			t.Errorf("the id of %s is %q now", id, got)
		}
	}
	for _, name := range []key.Key{"minecraft:game_rules", "minecraft:weather", "minecraft:world_clocks", "minecraft:scoreboard", "minecraft:world_border"} {
		a, err := before.level.Saved(nil, name)
		must(t, err)
		b, err := after.level.Saved(nil, name)
		must(t, err)
		if a != nil && b == nil {
			t.Errorf("%s is lost", name)
		}
	}
	players, err := filepath.Glob(filepath.Join(playerFolder(o.Dir, to.data.Version.Data), "*.dat"))
	must(t, err)
	if len(players) == 0 {
		t.Error("no players")
	}
	for _, name := range players {
		if v, _ := readData(t, name).Int32("DataVersion"); v != to.data.Version.Data {
			t.Errorf("the player %s has data version %d", name, v)
		}
	}
	compareChunks(t, before, after)
}

// compareChunks wants the same blocks by name in all chunks that were finished.
func compareChunks(t *testing.T, before, after *opened) {
	t.Helper()
	chunks, other := 0, map[string]int{}
	for i := range int32(32 * 32) {
		p := geom.ChunkPos{X: i%32 - 16, Z: i/32 - 16}
		a, _, err := before.chunks.Load(t.Context(), before.main, p)
		must(t, err)
		if a == nil {
			continue
		}
		if a.Status != world.Full {
			a.Release()
			continue
		}
		b, _, err := after.chunks.Load(t.Context(), after.main, p)
		must(t, err)
		if b == nil || b.Status != world.Full {
			t.Fatalf("chunk %v is not finished any more", p)
		}
		chunks++
		for section := 1; section <= int(a.Dim.Sections); section++ {
			for k := range world.Volume {
				was, is := string(before.data.AppendState(nil, a.StateAt(section, k))), string(after.data.AppendState(nil, b.StateAt(section, k)))
				if was != is {
					other[was+" is "+is]++
				}
			}
		}
		a.Release()
		b.Release()
	}
	if chunks < 30 || len(other) > 0 {
		t.Errorf("%d chunks, other blocks: %v", chunks, other)
	}
}

// TestRealChunksOfOldVersions converts a world with chunks that Minecraft 1.12 to 1.17 have made. It needs <version>/r.X.Z.mca below GOPHER_OLD_WORLDS.
func TestRealChunksOfOldVersions(t *testing.T) {
	t.Parallel()
	old := os.Getenv("GOPHER_OLD_WORLDS")
	if old == "" {
		t.Skip("GOPHER_OLD_WORLDS is not set")
	}
	for _, to := range editions(t) {
		t.Run(to.String(), func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			h := to.helper(t)
			o := Options{Dir: filepath.Join(dir, "world"), Own: filepath.Join(dir, ".gopher"), Version: to.data.Version, Upgrader: h}
			writeOldLevel(t, o.Dir, "")
			writeOldLevel(t, o.Dir+"_nether", "DIM-1")
			writeOldLevel(t, o.Dir+"_the_end", "DIM1")
			for _, version := range []string{"1.12.2", "1.13.2", "1.17.1"} { // these files have different places
				must(t, os.CopyFS(filepath.Join(o.Dir, "region"), os.DirFS(filepath.Join(old, version))))
			}
			for _, name := range []string{"data/Fortress.dat", "data/Village_index.dat", "data/map_7.dat", "region/r.9.9.mca"} {
				write(t, filepath.Join(o.Dir, name), "damaged")
			}
			must(t, Run(t.Context(), o))
			w := to.open(t, o.Dir, h)
			if w.info.Seed != 4242 || w.info.Spawn != (geom.BlockPos{X: 10, Y: 70, Z: -20}) || w.info.Difficulty != 2 {
				t.Errorf("%+v", w.info)
			}
			for i, d := range w.info.Dimensions {
				rules, err := w.level.Saved(d, "minecraft:game_rules")
				must(t, err)
				if speed, _ := rules.Int32("minecraft:random_tick_speed"); speed != int32(len(sideName(i))) {
					t.Errorf("%s has the rules %s", d.Key, nbt.Format(rules))
				}
			}
			kinds, chunks := map[key.Key]bool{}, 0
			for i := range int32(64 * 64) {
				p := geom.ChunkPos{X: i%64 - 32, Z: i/64 - 32}
				c, _, err := w.chunks.Load(t.Context(), w.main, p)
				must(t, err)
				if c == nil || c.Status != world.Full {
					continue
				}
				if chunks++; chunks == 40 {
					break
				}
				for k := range world.Volume {
					kinds[to.data.BlockOf(c.StateAt(6, k)).Key] = true
				}
				c.Release()
			}
			if chunks < 40 || len(kinds) < 5 {
				t.Errorf("%d chunks with %d kinds of blocks", chunks, len(kinds))
			}
		})
	}
}

// TestRealChunksStayShallow: the owner decides whether chunks of Minecraft 1.16 get land below zero.
func TestRealChunksStayShallow(t *testing.T) {
	t.Parallel()
	old := os.Getenv("GOPHER_OLD_WORLDS")
	if old == "" {
		t.Skip("GOPHER_OLD_WORLDS is not set")
	}
	for _, to := range editions(t) {
		for _, shallow := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/%v", to, shallow), func(t *testing.T) {
				t.Parallel()
				dir := t.TempDir()
				h := to.helper(t)
				o := Options{Dir: filepath.Join(dir, "world"), Own: filepath.Join(dir, ".gopher"), Version: to.data.Version, Upgrader: h}
				writeOldLevel(t, o.Dir, "")
				must(t, os.CopyFS(filepath.Join(o.Dir, "region"), os.DirFS(filepath.Join(old, "1.16"))))
				must(t, Run(t.Context(), o))
				w := to.open(t, o.Dir, h, func(w *helper.World) { w.Shallow = func(key.Key) bool { return shallow } })
				bedrock := to.data.Blocks[to.data.ID("minecraft:block", "minecraft:bedrock")].Default
				chunks, deep, floor := 0, 0, 0
				for i := range int32(64 * 64) {
					c, _, err := w.chunks.Load(t.Context(), w.main, geom.ChunkPos{X: i%64 - 32, Z: i/64 - 32})
					must(t, err)
					if c == nil || c.Status != world.Full {
						continue
					}
					below, rocks := 0, 0
					for i := range int32(256) {
						for y := int32(-64); y < 0; y++ {
							if c.Get(i&15, y, i>>4) != 0 {
								below++
							}
						}
						if c.Get(i&15, 0, i>>4) == bedrock {
							rocks++
						}
					}
					if below > 0 {
						deep++
					}
					if rocks > 0 {
						floor++
					}
					c.Release()
					if chunks++; chunks == 12 {
						break
					}
				}
				if want := [2]int{chunks, 0}; !shallow && [2]int{deep, floor} != want || shallow && [2]int{floor, deep} != want || chunks < 12 {
					t.Errorf("%d of %d chunks have land below zero, and %d have bedrock at zero", deep, chunks, floor)
				}
			})
		}
	}
}

func sideName(i int) string { return []string{"", "_nether", "_the_end"}[i] }

// writeOldLevel writes what Minecraft 1.20.4 on Paper had. The speed of random ticks tells the three folders apart.
func writeOldLevel(t *testing.T, dir, inside string) {
	t.Helper()
	noise := func(kind, settings, biomes string) string {
		return `"minecraft:` + kind + `":{type:"minecraft:` + kind + `",generator:{type:"minecraft:noise",settings:"minecraft:` + settings + `",biome_source:{` + biomes + `}}}`
	}
	speed := len(strings.TrimPrefix(filepath.Base(dir), "world"))
	level := snbt(t, `{Data:{DataVersion:3700,version:19133,Version:{Id:3700,Name:"1.20.4",Series:"main",Snapshot:0b},LevelName:"world",Time:123456L,DayTime:6000L,
		SpawnX:10,SpawnY:70,SpawnZ:-20,SpawnAngle:90.0f,GameType:0,Difficulty:2b,DifficultyLocked:0b,hardcore:0b,allowCommands:0b,initialized:1b,clearWeatherTime:0,
		raining:1b,rainTime:777,thundering:0b,thunderTime:888,GameRules:{randomTickSpeed:"`+string(rune('0'+speed))+`"},ScheduledEvents:[],CustomBossEvents:{},
		DataPacks:{Enabled:["vanilla"],Disabled:[]},Bukkit.Version:"Paper/git-Paper-496/1.20.4",WorldGenSettings:{seed:4242L,generate_features:1b,bonus_chest:0b,dimensions:{`+
		noise("overworld", "overworld", `type:"minecraft:multi_noise",preset:"minecraft:overworld"`)+","+
		noise("the_nether", "nether", `type:"minecraft:multi_noise",preset:"minecraft:nether"`)+","+noise("the_end", "end", `type:"minecraft:the_end"`)+`}}}}`)
	must(t, writeNBT(filepath.Join(dir, "level.dat"), level))
	write(t, filepath.Join(dir, "uid.dat"), uid(byte('a'+speed)))
	must(t, os.MkdirAll(filepath.Join(dir, inside, "region"), 0o755))
}
