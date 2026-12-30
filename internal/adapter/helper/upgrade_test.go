package helper

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"compress/zlib"
	"encoding/binary"
	"io"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/anvil"
	"github.com/sirin-interact/gopher/internal/adapter/provision"
	"github.com/sirin-interact/gopher/internal/adapter/store"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

func snbt(tb testing.TB, text string) *nbt.Compound {
	tb.Helper()
	v, err := nbt.Parse(text)
	must(tb, err)
	return v.(*nbt.Compound)
}

func decoded(tb testing.TB, data []byte, err error) *nbt.Compound {
	tb.Helper()
	must(tb, err)
	_, c, err := nbt.Decode(data)
	must(tb, err)
	return c
}

// at follows a path of names and list indexes.
func at(tb testing.TB, v any, path ...any) any {
	tb.Helper()
	for _, step := range path {
		switch s := step.(type) {
		case string:
			c, _ := v.(*nbt.Compound)
			v, _ = c.Get(s)
		case int:
			l, _ := v.(*nbt.List)
			if l.Len() <= s {
				tb.Fatalf("no element %d of %v", s, path)
			}
			v = l.Items[s]
		}
	}
	return v
}

const oldPlayer = `{DataVersion:3700,Pos:[1.5d,80.0d,2.5d],Dimension:"minecraft:overworld",Health:17.5f,SpawnX:5,SpawnY:65,SpawnZ:6,
	Inventory:[{Slot:0b,id:"minecraft:diamond_sword",Count:1b,tag:{Damage:12,Enchantments:[{id:"minecraft:sharpness",lvl:5s}],PublicBukkitValues:{"myplugin:owner":"bob"}}}],
	Attributes:[{Name:"minecraft:generic.max_health",Base:30.0d}],BukkitValues:{"myplugin:rank":"vip"},bukkit:{lastKnownName:"Tester"},Paper:{LastSeen:1700000000000L}}`

func TestRealPlayersAreUpgraded(t *testing.T) {
	eachEdition(t, func(t *testing.T, e edition) {
		h := e.shared
		data, err := h.Player(t.Context(), 3700, nbt.Encode(nil, "", snbt(t, oldPlayer)))
		p := decoded(t, data, err)
		if v, _ := p.Int32("DataVersion"); v != e.data.Version.Data {
			t.Errorf("data version %d", v)
		}
		item := []any{"Inventory", 0, "components"}
		if v := at(t, p, append(item, "minecraft:damage")...); v != int32(12) {
			t.Errorf("damage %v", v)
		}
		if v := at(t, p, append(item, "minecraft:custom_data", "PublicBukkitValues", "myplugin:owner")...); v != "bob" {
			t.Errorf("owner %v", v)
		}
		if at(t, p, "BukkitValues", "myplugin:rank") != "vip" || at(t, p, "bukkit", "lastKnownName") != "Tester" || at(t, p, "Paper", "LastSeen") != int64(1700000000000) {
			t.Errorf("data of plugins or Paper is lost: %s", nbt.Format(p))
		}
	})
}

const oldEntities = `{DataVersion:3955,Position:[I;3,4],Entities:[{id:"minecraft:zombie",Pos:[50.0d,70.0d,70.0d],HandItems:[{id:"minecraft:iron_sword",count:1},{}],
	ArmorItems:[{},{},{},{id:"minecraft:iron_helmet",count:1}],attributes:[{id:"minecraft:generic.max_health",base:30.0d}],BukkitValues:{"myplugin:boss":1b}}]}`

func TestRealEntitiesAreUpgraded(t *testing.T) {
	eachEdition(t, func(t *testing.T, e edition) {
		h := e.shared
		data, err := h.Entities(t.Context(), 3955, nbt.Encode(nil, "", snbt(t, oldEntities)))
		c := decoded(t, data, err)
		zombie := []any{"Entities", 0}
		if v := at(t, c, append(zombie, "equipment", "mainhand", "id")...); v != "minecraft:iron_sword" {
			t.Errorf("sword %v in %s", v, nbt.Format(c))
		}
		if v := at(t, c, append(zombie, "attributes", 0, "id")...); v != "minecraft:max_health" {
			t.Errorf("attribute %v", v)
		}
		if at(t, c, append(zombie, "BukkitValues", "myplugin:boss")...) != int8(1) {
			t.Error("data of plugins is lost")
		}
	})
}

func writeSaved(tb testing.TB, name string, c *nbt.Compound) {
	tb.Helper()
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	_, err := w.Write(nbt.Encode(nil, "", c))
	must(tb, err)
	must(tb, w.Close())
	must(tb, os.MkdirAll(filepath.Dir(name), 0o755))
	must(tb, os.WriteFile(name, b.Bytes(), 0o644))
}

func readSaved(tb testing.TB, name string) *nbt.Compound {
	tb.Helper()
	f, err := os.Open(name)
	must(tb, err)
	defer f.Close()
	r, err := gzip.NewReader(f)
	must(tb, err)
	data, err := io.ReadAll(r)
	return decoded(tb, data, err)
}

const oldLevel = `{Data:{DataVersion:3955,version:19133,Version:{Id:3955,Name:"1.21.1",Series:"main",Snapshot:0b},LevelName:"world",Time:123456L,DayTime:6000L,
	SpawnX:10,SpawnY:70,SpawnZ:-20,SpawnAngle:90.0f,GameType:0,Difficulty:2b,DifficultyLocked:0b,hardcore:0b,allowCommands:0b,initialized:1b,clearWeatherTime:0,raining:1b,
	rainTime:777,thundering:0b,thunderTime:888,BorderCenterX:5.0d,BorderCenterZ:6.0d,BorderSize:4000.0d,BorderSafeZone:5.0d,BorderDamagePerBlock:0.2d,BorderWarningBlocks:5.0d,
	BorderWarningTime:15.0d,BorderSizeLerpTarget:4000.0d,BorderSizeLerpTime:0L,GameRules:{keepInventory:"true",randomTickSpeed:"7"},WanderingTraderSpawnChance:50,
	WanderingTraderSpawnDelay:1200,ScheduledEvents:[],CustomBossEvents:{},DataPacks:{Enabled:["vanilla"],Disabled:[]},WorldGenSettings:{seed:4242424242L,generate_features:1b,
	bonus_chest:0b,dimensions:{"minecraft:overworld":{type:"minecraft:overworld",generator:{type:"minecraft:noise",settings:"minecraft:overworld",biome_source:{
	type:"minecraft:multi_noise",preset:"minecraft:overworld"}}},"minecraft:the_nether":{type:"minecraft:the_nether",generator:{type:"minecraft:noise",
	settings:"minecraft:nether",biome_source:{type:"minecraft:multi_noise",preset:"minecraft:nether"}}},"minecraft:the_end":{type:"minecraft:the_end",generator:{
	type:"minecraft:noise",settings:"minecraft:end",biome_source:{type:"minecraft:the_end"}}}}},BukkitValues:{"myplugin:world_key":"hello"}}}`

func TestRealFolderIsUpgraded(t *testing.T) {
	eachEdition(t, func(t *testing.T, e edition) {
		disk := t.TempDir()
		dir := filepath.Join(t.TempDir(), "world")
		if os.Symlink(disk, dir) != nil { // not everybody may do that on Windows
			dir = filepath.Join(disk, "world")
		}
		writeSaved(t, filepath.Join(dir, "level.dat"), snbt(t, strings.NewReplacer("\n", "", "\t", "").Replace(oldLevel)))
		writeSaved(t, filepath.Join(dir, "playerdata", "11111111-2222-3333-4444-555555555555.dat"), snbt(t, oldPlayer))
		writeSaved(t, filepath.Join(dir, "data", "scoreboard.dat"), snbt(t, `{DataVersion:3955,data:{Objectives:[{Name:"kills",CriteriaName:"dummy",DisplayName:'{"text":"Kills"}',
			RenderType:"integer",display_auto_update:0b}],PlayerScores:[{Name:"Tester",Objective:"kills",Score:9,Locked:0b}],Teams:[],DisplaySlots:{sidebar:"kills"}}}`))
		must(t, os.WriteFile(filepath.Join(dir, "data", "plugin.txt"), []byte("mine"), 0o644))
		h := e.shared
		must(t, h.Folder(t.Context(), dir))
		l := store.NewLevel(store.Options{Dir: dir, Data: e.data, Upgrader: h})
		info, err := l.Open(t.Context())
		must(t, err)
		defer l.Close()
		if info.Seed != 4242424242 || info.GameTime != 123456 || (info.Spawn != geom.BlockPos{X: 10, Y: 70, Z: -20}) || info.Difficulty != 2 {
			t.Errorf("%+v", info)
		}
		rules, err := l.Saved(nil, "minecraft:game_rules")
		must(t, err)
		if v, _ := rules.Bool("minecraft:keep_inventory"); !v {
			t.Errorf("game rules %s", nbt.Format(rules))
		}
		weather, err := l.Saved(nil, "minecraft:weather")
		must(t, err)
		if v, _ := weather.Int32("rain_time"); v != 777 {
			t.Errorf("weather %s", nbt.Format(weather))
		}
		scores := filepath.Join(dir, "data", "minecraft", "scoreboard.dat")
		if e.version == "1.21.11" {
			scores = filepath.Join(dir, "data", "scoreboard.dat")
		}
		saved := readSaved(t, scores)
		if v, _ := saved.Int32("DataVersion"); v != e.data.Version.Data || at(t, saved, "data", "Objectives", 0, "Name") != "kills" {
			t.Errorf("scoreboard %s", nbt.Format(saved))
		}
		player, err := l.Players(nil).Load(t.Context(), [16]byte{0x11, 0x11, 0x11, 0x11, 0x22, 0x22, 0x33, 0x33, 0x44, 0x44, 0x55, 0x55, 0x55, 0x55, 0x55, 0x55})
		must(t, err)
		if at(t, player, "Inventory", 0, "components", "minecraft:damage") != int32(12) {
			t.Errorf("player %s", nbt.Format(player))
		}
	})
}

func TestRealStatisticsAreUpgraded(t *testing.T) {
	eachEdition(t, func(t *testing.T, e edition) {
		h := e.shared
		for from, c := range map[int32][2]string{
			1343: {`{"stat.jump":7,"stat.mineBlock.minecraft.stone":5,"achievement.openInventory":1}`, `"minecraft:jump":7 "minecraft:stone":5`},
			3700: {`{"stats":{"minecraft:used":{"minecraft:scute":3},"myplugin:kind":{"a:b":4}},"DataVersion":3700}`, `"minecraft:turtle_scute":3 "a:b":4`},
		} {
			got, err := h.Statistics(t.Context(), from, []byte(c[0]))
			must(t, err)
			for _, want := range strings.Fields(c[1]) {
				if !strings.Contains(string(got), want) {
					t.Errorf("%d: %s is missing in %s", from, want, got)
				}
			}
		}
		if _, err := h.Statistics(t.Context(), 3700, []byte("{")); err == nil {
			t.Error("a damaged file was upgraded")
		}
	})
}

// TestBrokenSavedDataIsLeftAlone has files that a full disk or a crash leaves behind.
func TestBrokenSavedDataIsLeftAlone(t *testing.T) {
	eachEdition(t, func(t *testing.T, e edition) {
		dir := filepath.Join(t.TempDir(), "world")
		writeSaved(t, filepath.Join(dir, "level.dat"), snbt(t, strings.NewReplacer("\n", "", "\t", "").Replace(oldLevel)))
		writeSaved(t, filepath.Join(dir, "data", "map_3.dat"), snbt(t, `{DataVersion:3955,data:{scale:0b,dimension:"minecraft:overworld",locked:1b,xCenter:0,zCenter:0}}`))
		broken := map[string]string{"map_1.dat": "", "map_2.dat": "\x1f\x8b broken", "raids.dat": strings.Repeat("\x00", 4096)}
		for name, content := range broken {
			must(t, os.WriteFile(filepath.Join(dir, "data", name), []byte(content), 0o644))
		}
		var log bytes.Buffer
		h := e.helper(t, func(o *Options) { o.Log = slog.New(slog.NewTextHandler(&log, nil)) })
		must(t, h.Folder(t.Context(), dir))
		left, whole := 0, 0
		must(t, filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
			if err != nil || filepath.Ext(path) != ".dat" {
				return err
			}
			content, err := os.ReadFile(path)
			if slices.Contains(slices.Collect(maps.Values(broken)), string(content)) {
				left++
			} else if v, _ := readSaved(t, path).Int32("DataVersion"); v == e.data.Version.Data && strings.HasPrefix(filepath.ToSlash(path), filepath.ToSlash(filepath.Join(dir, "data"))) {
				whole++
			}
			return err
		}))
		if left != len(broken) || whole == 0 {
			t.Errorf("%d broken files are left and %d are upgraded", left, whole)
		}
		if n := strings.Count(log.String(), "level=WARN"); n != len(broken) {
			t.Errorf("%d warnings: %s", n, log.String())
		}
	})
}

// TestFinishedChunksNeverComeBackUnfinished has no world open, so that nothing can add what is new since their version. Whoever gets an
// unfinished chunk may replace it.
func TestFinishedChunksNeverComeBackUnfinished(t *testing.T) {
	root := os.Getenv("GOPHER_OLD_WORLDS")
	if root == "" {
		t.Skip("GOPHER_OLD_WORLDS is not set")
	}
	files, err := filepath.Glob(filepath.Join(root, "*", "r.*.mca"))
	must(t, err)
	eachEdition(t, func(t *testing.T, e edition) {
		h := e.shared
		d := dimension(t, e.data, "minecraft:overworld")
		for _, file := range files {
			dir := t.TempDir()
			e.place(t, dir, d.Key, file)
			c, _, err := e.chunks(t, dir, h).Load(t.Context(), d, finishedIn(t, file)[0])
			if err == nil && c.Status != world.Full {
				t.Errorf("%s: the chunk is only begun", filepath.Base(filepath.Dir(file)))
			}
			if err == nil {
				c.Release()
			}
		}
	})
}

// place puts a region file into a level.
func (e edition) place(tb testing.TB, level string, dim key.Key, file string) {
	tb.Helper()
	content, err := os.ReadFile(file)
	must(tb, err)
	region := filepath.Join(e.folder(level, dim), "region")
	must(tb, os.MkdirAll(region, 0o755))
	must(tb, os.WriteFile(filepath.Join(region, filepath.Base(file)), content, 0o644))
}

// TestOldChunksAreUpgradedLikeByTheGame reads <version>/r.X.Z.mca below GOPHER_OLD_WORLDS. The game alone and the helper get the same files.
func TestOldChunksAreUpgradedLikeByTheGame(t *testing.T) {
	root := os.Getenv("GOPHER_OLD_WORLDS")
	if root == "" {
		t.Skip("GOPHER_OLD_WORLDS is not set")
	}
	files, err := filepath.Glob(filepath.Join(root, "*", "r.*.mca"))
	must(t, err)
	eachEdition(t, func(t *testing.T, e edition) {
		h := e.helper(t, func(o *Options) { o.Threads = alone })
		all := make([]*upgradedLand, len(files))
		areas := make([]area, len(files))
		for i, file := range files {
			all[i] = e.upgradeLand(t, h, file)
			areas[i] = area{e.blank(t), all[i].dim.Key, all[i].places}
			e.place(t, levelIn(areas[i].dir), areas[i].dim, file)
		}
		e.play(t, alone, areas...)
		for i, l := range all {
			t.Run(filepath.Base(filepath.Dir(files[i])), func(t *testing.T) { e.compareUpgraded(t, e.chunks(t, levelIn(areas[i].dir), nil), l) })
		}
	})
}

type upgradedLand struct {
	dim    *world.Dimension
	places []geom.ChunkPos
	chunks map[geom.ChunkPos]*world.Column
}

// upgradeLand has the helper upgrade the first chunks of a file, which it only knows for that time.
func (e edition) upgradeLand(t *testing.T, h *Helper, file string) *upgradedLand {
	t.Helper()
	l := &upgradedLand{dim: dimension(t, e.data, "minecraft:overworld"), chunks: map[geom.ChunkPos]*world.Column{}}
	dir := t.TempDir()
	e.place(t, dir, l.dim.Key, file)
	e.open(t, h, dir)
	defer func() {
		for _, name := range allDimensions {
			h.Drop(name)
		}
	}()
	saved := e.chunks(t, dir, h)
	add := func(p geom.ChunkPos, c *world.Column) { l.places, l.chunks[p] = append(l.places, p), c }
	for _, p := range finishedIn(t, file) {
		if len(l.places) == number(t, "GOPHER_OLD_CHUNKS", 6) {
			break
		}
		c := load(t, saved, l.dim, p)
		if c.Status != world.Full {
			t.Fatalf("%s: chunk %v is not finished any more", file, p)
		}
		add(p, c)
	}
	if p, ok := begunIn(t, file); ok {
		if c := load(t, saved, l.dim, p); c.Status != world.Partial || !c.Extra.Has("status") {
			t.Fatalf("%s: chunk %v is not only begun", file, p)
		}
		c, _, err := h.Generate(t.Context(), l.dim, p)
		must(t, err)
		add(p, c)
	}
	return l
}

func (e edition) compareUpgraded(t *testing.T, want *anvil.Store, l *upgradedLand) {
	var sum difference
	for _, p := range l.places {
		other := load(t, want, l.dim, p)
		for _, c := range []*world.Column{other, l.chunks[p]} {
			c.Extra.Delete("LastUpdate")
			c.Extra.Delete("blending_data") // the game completes it when it loads the chunk
		}
		sum.add(t, e, other, l.chunks[p])
	}
	t.Logf("%+v", sum)
	if len(l.places) == 0 || !sum.tolerable() {
		t.Error("not the same")
	}
}

var (
	finished  = []string{"full", "minecraft:full", "fullchunk", "postprocessed"}
	decorated = append([]string{"decorated", "features", "minecraft:features", "minecraft:initialize_light", "minecraft:light"}, finished...)
)

// statesIn returns how far each chunk of a region file is, in the words of its version.
func statesIn(tb testing.TB, name string) map[geom.ChunkPos]string {
	tb.Helper()
	b, err := os.ReadFile(name)
	must(tb, err)
	states := map[geom.ChunkPos]string{}
	for i := range 1024 {
		at := int(binary.BigEndian.Uint32(b[4*i:])>>8) * 4096
		if at == 0 || b[at+4] != 2 { // the largest ones are in files of their own
			continue
		}
		size := int(binary.BigEndian.Uint32(b[at:]))
		r, err := zlib.NewReader(bytes.NewReader(b[at+5 : at+4+size]))
		must(tb, err)
		data, err := io.ReadAll(r)
		c := decoded(tb, data, err)
		if old, ok := c.Compound("Level"); ok {
			c = old
		}
		x, _ := c.Int32("xPos")
		z, _ := c.Int32("zPos")
		status, _ := c.String("Status")
		populated, _ := c.Bool("TerrainPopulated")
		if lit, _ := c.Bool("LightPopulated"); populated && lit {
			status = "full"
		} else if populated {
			status = "features"
		}
		states[geom.ChunkPos{X: x, Z: z}] = status
	}
	return states
}

func inOrder(places []geom.ChunkPos) []geom.ChunkPos {
	slices.SortFunc(places, func(a, b geom.ChunkPos) int { return cmp.Or(cmp.Compare(a.X, b.X), cmp.Compare(a.Z, b.Z)) })
	return places
}

// finishedIn lists the chunks that were finished in their version and whose neighbours had their trees and ores. Otherwise the game would
// add those of the neighbours, even to a finished chunk.
func finishedIn(tb testing.TB, name string) (all []geom.ChunkPos) {
	tb.Helper()
	states := statesIn(tb, name)
	for p, state := range states {
		inside := slices.Contains(finished, state)
		for dx := range int32(3) {
			for dz := range int32(3) {
				inside = inside && slices.Contains(decorated, states[geom.ChunkPos{X: p.X + dx - 1, Z: p.Z + dz - 1}])
			}
		}
		if inside {
			all = append(all, p)
		}
	}
	return inOrder(all)
}

// begunIn returns the first chunk that had its trees and ores but was not finished.
func begunIn(tb testing.TB, name string) (geom.ChunkPos, bool) {
	tb.Helper()
	var all []geom.ChunkPos
	for p, state := range statesIn(tb, name) {
		if slices.Contains(decorated, state) && !slices.Contains(finished, state) {
			all = append(all, p)
		}
	}
	if len(all) == 0 {
		return geom.ChunkPos{}, false
	}
	return inOrder(all)[0], true
}

// words turns the content of a chunk into names, which other versions share.
func (e edition) words(c *world.Column) (blocks, biomes []string) {
	names := e.data.Reg["minecraft:worldgen/biome"].Keys
	for y := c.Dim.MinY; y < c.Dim.MinY+c.Dim.Height(); y++ {
		for i := range int32(256) {
			x, z := c.Pos.X*16+i&15, c.Pos.Z*16+i>>4
			blocks = append(blocks, string(e.data.AppendState(nil, c.Get(x, y, z))))
			biomes = append(biomes, string(names[c.Biome(x, y, z)]))
		}
	}
	return blocks, biomes
}

// TestNothingIsLostFromVersionToVersion has each version upgrade what the one before it has made and saved. The chunks that are only begun are
// found again, otherwise the trees and ores of new ones would grow into those that are finished.
func TestNothingIsLostFromVersionToVersion(t *testing.T) {
	eachEdition(t, func(t *testing.T, e edition) {
		all := provision.Versions()
		i := slices.Index(all, e.version)
		if i == 0 {
			t.Skip("nothing is older")
		}
		old := openEdition(t, os.Getenv("GOPHER_MOJANG"), all[i-1])
		type made struct {
			blocks, biomes, bodies []string
			furniture              int
		}
		dir, own, chunks := filepath.Join(t.TempDir(), "world"), t.TempDir(), map[key.Key]map[geom.ChunkPos]*made{}
		h := old.helper(t, func(o *Options) { o.Dir = own })
		old.open(t, h, dir)
		saved := old.store(t, dir, nil)
		for _, dim := range allDimensions {
			d := dimension(t, old.data, dim)
			chunks[dim] = map[geom.ChunkPos]*made{}
			var images []*world.Image
			for _, p := range square(5) {
				p.X, p.Z = p.X-300, p.Z+100
				c, entities, err := h.Generate(t.Context(), d, p)
				must(t, err)
				blocks, biomes := old.words(c)
				chunks[dim][p] = &made{blocks, biomes, places(entities), len(c.Entities)}
				images = append(images, saved.Freeze(c, entities))
				c.Release()
			}
			must(t, saved.Save(t.Context(), images))
		}
		must(t, saved.Close())
		must(t, h.Close())

		was := filepath.Join(t.TempDir(), "was")
		must(t, os.Rename(dir, was))
		for _, dim := range allDimensions {
			must(t, os.CopyFS(filepath.Join(e.folder(dir, dim), "region"), os.DirFS(filepath.Join(old.folder(was, dim), "region"))))
			if _, err := os.Stat(filepath.Join(old.folder(was, dim), "entities")); err == nil {
				must(t, os.CopyFS(filepath.Join(e.folder(dir, dim), "entities"), os.DirFS(filepath.Join(old.folder(was, dim), "entities"))))
			}
		}
		h = e.helper(t, func(o *Options) { o.Dir = own })
		e.open(t, h, dir)
		upgraded := e.store(t, dir, h)
		for _, dim := range allDimensions {
			d := dimension(t, e.data, dim)
			for p, want := range chunks[dim] {
				c, entities, err := upgraded.Load(t.Context(), d, p)
				must(t, err)
				blocks, biomes := e.words(c)
				if old.data.BiomeSize != e.data.BiomeSize {
					want.biomes = biomes // finer ones follow the seed at the borders
				}
				if c.Status != world.Full || !slices.Equal(blocks, want.blocks) || !slices.Equal(biomes, want.biomes) || len(c.Entities) != want.furniture || !slices.Equal(places(entities), want.bodies) {
					t.Errorf("%s: chunk %v is not the same after %s", dim, p, old.version)
				}
				c.Release()
			}
		}
		must(t, upgraded.Close())
	})
}
