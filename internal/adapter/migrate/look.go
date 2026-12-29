package migrate

import (
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/sirin-interact/gopher/internal/adapter/store"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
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
		all = append(all, side{name, "_" + strings.NewReplacer(":", "_", "/", "_").Replace(name), folder, folder})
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
		if !w.paper && (exists(filepath.Join(dir+s.suffix, s.inside(w.old))) || w.old && exists(filepath.Join(dir+s.suffix, "level.dat"))) {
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
			w.paper = w.paper && exists(filepath.Join(dir, overworld, "data", name+".dat"))
		}
	}
	for name := range w.dimensions().All() {
		if namespace, rest, _ := strings.Cut(name, ":"); !filepath.IsLocal(namespace) || !filepath.IsLocal(filepath.FromSlash(rest)) || path.Clean(rest) == "." {
			return w, fmt.Errorf("the world %s has a dimension %q, whose files would not be in a folder of their own", dir, name)
		}
	}
	w.oldest, w.newest, w.newestName = w.version, w.version, w.name
	w.bukkit = w.paper || w.level.Has("Bukkit.Version")
	return w, nil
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

// dimensions returns what the world says about its dimensions, nil when that is nowhere.
func (w origin) dimensions() *nbt.Compound {
	settings, ok := w.level.Compound("WorldGenSettings")
	if !ok {
		root, _ := store.ReadNBT(filepath.Join(w.dir, savedFile("world_gen_settings")))
		settings, _ = root.Compound("data")
	}
	dimensions, _ := settings.Compound("dimensions")
	return dimensions
}

// seed returns "" when it is nowhere.
func (w origin) seed() string {
	settings, _ := w.level.Compound("WorldGenSettings")
	if seed, ok := settings.Int64("seed"); ok {
		return strconv.FormatInt(seed, 10)
	}
	if seed, ok := w.level.Int64("RandomSeed"); ok { // up to 1.15
		return strconv.FormatInt(seed, 10)
	}
	for _, name := range []string{savedFile("world_gen_settings"), overworld + "/" + savedFile("world_gen_settings")} {
		root, _ := store.ReadNBT(filepath.Join(w.dir, filepath.FromSlash(name)))
		settings, _ := root.Compound("data")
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
