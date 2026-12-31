package migrate

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/sirin-interact/gopher/internal/adapter/anvil"
	"github.com/sirin-interact/gopher/internal/adapter/store"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/platform/filesys"
)

const (
	lockFile = "session.lock"
	brand    = "Gopher"
	vanilla  = "vanilla Minecraft"

	// newFolders is the data version from which on every dimension has its folder below dimensions/.
	newFolders = 4772
	// levelFormat is that of level.dat since Minecraft 1.2.
	levelFormat = 19133

	overworld = "dimensions/minecraft/overworld"
)

// side is a dimension that has a world folder of its own, as on Bukkit servers.
type side struct {
	dim    string
	suffix string // after the name of the level
	old    string // folder of the dimension up to 1.21.11
	folder string // folder of the dimension since 26.1
}

var (
	nether = side{"minecraft:the_nether", "_nether", "DIM-1", "dimensions/minecraft/the_nether"}
	theEnd = side{"minecraft:the_end", "_the_end", "DIM1", "dimensions/minecraft/the_end"}
)

// sidesOf returns where the dimensions of a world besides the overworld would have folders of their own.
func sidesOf(dimensions *nbt.Compound) []side {
	all := []side{nether, theEnd}
	for name := range dimensions.All() {
		if name == "minecraft:overworld" || name == nether.dim || name == theEnd.dim {
			continue
		}
		folder := dimensionFolder(name) // the same in all versions, as datapacks add these
		all = append(all, side{name, "_" + strings.Replace(name, ":", "_", 1), folder, folder})
	}
	return all
}

func dimensionFolder(name string) string {
	namespace, rest, _ := strings.Cut(name, ":")
	return path.Join("dimensions", namespace, rest)
}

func (s side) inside(old bool) string {
	if old {
		return s.old
	}
	return s.folder
}

// origin is a world as it was found, what the files of a level tell before anything is changed.
type origin struct {
	dir     string
	level   *nbt.Compound // nil when level.dat is lost
	name    string        // of the version that saved it
	version int32
	old     bool   // folders as up to 1.21.11
	paper   bool   // folders as Paper has them since 26.1
	linear  bool   // there are chunks in files of the Linear format
	bukkit  bool   // it belongs to a server with plugins
	sides   []side // dimensions with a folder of their own

	// These also look at the sides. A dimension that was switched off stays as the last version that opened it has left it.
	oldest, newest int32
	newestName     string
}

// look fails with fs.ErrNotExist when there is no level.dat.
func look(dir string) (origin, error) {
	w, err := lookAlone(dir)
	if err != nil {
		return w, err
	}
	for _, s := range sidesOf(w.dimensions()) {
		if !w.paper && (filesys.Exists(filepath.Join(dir+s.suffix, s.inside(w.old))) || w.old && filesys.Exists(filepath.Join(dir+s.suffix, "level.dat"))) {
			linear, err := hasLinear(dir + s.suffix)
			if err != nil {
				return w, err
			}
			w.linear = w.linear || linear
			w.sides = append(w.sides, s)
			w.compare(dir + s.suffix)
		}
	}
	w.bukkit = w.bukkit || len(w.sides) > 0
	return w, nil
}

// lookAlone does not ask for dimensions in folders beside this one.
func lookAlone(dir string) (origin, error) {
	w := origin{dir: dir}
	var err error
	if w.level, err = store.ReadLevel(dir); err != nil {
		return w, err
	}
	w.version, _ = w.level.Int32("DataVersion")
	version, _ := w.level.Compound("Version")
	if w.name, _ = version.String("Name"); w.name == "" {
		w.name = "1.8 or older" // since 1.9 the name is there
	}
	if format, ok := w.level.Int32("version"); ok && format < levelFormat {
		return w, fmt.Errorf("the world %s is from before Minecraft 1.2. Open it once with a newer Minecraft, then come back", dir)
	}
	w.old = w.version < newFolders
	if !w.old {
		w.paper = true
		for _, name := range []string{"paper/metadata", "paper/level_overrides", "minecraft/world_gen_settings"} {
			w.paper = w.paper && filesys.Exists(filepath.Join(dir, overworld, "data", name+".dat"))
		}
	}
	for _, settings := range w.settings() {
		dimensions, _ := settings.Compound("dimensions")
		for name := range dimensions.All() {
			if !store.HasFolder(key.Key(name)) {
				return w, fmt.Errorf("the world %s has a dimension %q, whose files would not be in a folder of their own", dir, name)
			}
		}
	}
	if w.linear, err = hasLinear(dir); err != nil {
		return w, err
	}
	w.oldest, w.newest, w.newestName = w.version, w.version, w.name
	w.bukkit = w.paper || w.level.Has("Bukkit.Version")
	return w, nil
}

// regionFolders returns the folders with chunks that a world folder has, in the places of all versions.
func regionFolders(dir string) (found []string) {
	for _, folder := range []string{"", nether.old, theEnd.old} {
		if folder = filepath.Join(dir, folder, "region"); filesys.Exists(folder) {
			found = append(found, folder)
		}
	}
	_ = filepath.WalkDir(filepath.Join(dir, "dimensions"), func(path string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return nil // whoever needs what is in there will complain
		case !d.IsDir():
			return nil
		case d.Name() == "region":
			found = append(found, path)
		case d.Name() != "entities" && d.Name() != "poi" && d.Name() != "data":
			return nil
		}
		return filepath.SkipDir
	})
	return found
}

// ErrFormat means that chunks are in files that only some servers can read.
var ErrFormat = errors.New("a format that Gopher cannot read")

// hasLinear reports whether a world has files in the Linear format. It fails for those of its relatives, so that no new land is made next to
// chunks that nobody here can see.
func hasLinear(dir string) (found bool, err error) {
	for _, region := range regionFolders(dir) {
		for _, kind := range []string{"region", "entities", "poi"} {
			folder := filepath.Join(filepath.Dir(region), kind)
			files, err := os.ReadDir(folder)
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return false, err
			}
			for _, f := range files {
				if !anvil.IsLinear(f.Name()) {
					continue
				}
				name := filepath.Join(folder, f.Name())
				if known, err := anvil.KnownLinear(name); err != nil {
					return false, err
				} else if !known {
					return false, fmt.Errorf("%s is in %w. Have the server that wrote it, or a tool for its format, turn the files of the world into "+
						".mca files, then start again. Nothing was changed", name, ErrFormat)
				}
				found = true
			}
		}
	}
	return found, nil
}

// compare takes the version of a side into account. One without a usable level.dat gets that of the first world.
func (w *origin) compare(side string) {
	level, err := store.ReadLevel(side)
	if err != nil {
		return
	}
	version, _ := level.Int32("DataVersion")
	w.oldest = min(w.oldest, version)
	if version > w.newest {
		names, _ := level.Compound("Version")
		w.newest = version
		w.newestName, _ = names.String("Name")
	}
}

// settings returns world_gen_settings from each of the places that it had up to 1.21.11, in vanilla and on Paper. Some are nil.
func (w origin) settings() (all [3]*nbt.Compound) {
	all[0], _ = w.level.Compound("WorldGenSettings")
	for i, folder := range []string{"", overworld} {
		root, _ := store.ReadNBT(filepath.Join(w.dir, filepath.FromSlash(folder), savedFile("world_gen_settings")))
		all[i+1], _ = root.Compound("data")
	}
	return all
}

// dimensions returns what the world says about its dimensions, nil when that is nowhere. On Paper all of them are in one folder anyway.
func (w origin) dimensions() *nbt.Compound {
	settings := w.settings()
	dimensions, _ := cmp.Or(settings[0], settings[1]).Compound("dimensions")
	return dimensions
}

// seed returns "" when it is nowhere.
func (w origin) seed() string {
	all := w.settings()
	if seed, ok := all[0].Int64("seed"); ok {
		return strconv.FormatInt(seed, 10)
	}
	if seed, ok := w.level.Int64("RandomSeed"); ok { // up to 1.15
		return strconv.FormatInt(seed, 10)
	}
	for _, settings := range all[1:] {
		if seed, ok := settings.Int64("seed"); ok {
			return strconv.FormatInt(seed, 10)
		}
	}
	return ""
}

// software names the server that the world comes from, as far as it can be told.
func (w origin) software() string {
	brands, _ := w.level.List("ServerBrands")
	has := func(name string) bool {
		return brands != nil && slices.ContainsFunc(brands.Items, func(v any) bool {
			text, _ := v.(string)
			return strings.EqualFold(text, name)
		})
	}
	by, _ := w.level.String("Bukkit.Version")
	by, _, _ = strings.Cut(by, "/")
	switch {
	case w.level == nil:
		return "an unknown server"
	case by != "" && !strings.EqualFold(by, "CraftBukkit"):
		return by
	case has("Paper") || w.paper:
		return "Paper"
	case by != "":
		return "CraftBukkit or Spigot"
	case w.bukkit:
		return "a Bukkit server"
	case has("forge") || has("neoforge") || has("fabric"):
		return "a server with mods"
	}
	return vanilla
}

func (w origin) modded() bool { return w.software() == "a server with mods" }

// ours reports whether Gopher has created the world.
func (w origin) ours() bool {
	brands, _ := w.level.List("ServerBrands")
	return brands != nil && slices.Contains(brands.Items, any(brand))
}

// SavedBy returns the name and the data version of the Minecraft version that saved a world. It fails with fs.ErrNotExist when there is none.
func SavedBy(dir string) (name string, version int32, err error) {
	if j, err := readJournal(dir); err == nil {
		return j.To, j.Version, nil // the converted world is only not in its place yet
	}
	w, err := look(dir)
	return w.name, w.version, err
}
