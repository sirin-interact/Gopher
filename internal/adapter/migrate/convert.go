package migrate

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/klauspost/compress/gzip"

	"github.com/sirin-interact/gopher/internal/adapter/anvil"
	"github.com/sirin-interact/gopher/internal/adapter/store"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/platform/filesys"
)

const (
	upgraders = 8 // players at once
	namedLost = 5 // players named in the log
)

// convert makes the files that take the place of the old ones, and changes none of those. It returns the folders that need new files, and
// those that have become part of the level.
func (t *takeover) convert(ctx context.Context, w origin, files roots) (exchanged, gone []string, err error) {
	merge := t.merges(w)
	for _, suffix := range w.suffixes() {
		if err := os.RemoveAll(filepath.Join(w.dir+suffix, workDir)); err != nil {
			return nil, nil, err
		}
	}
	// Folders of dimensions are put together inside of the folder of the level, the others next to their own files.
	parts := map[string]string{"": filepath.Join(w.dir, workDir, fresh)}
	for _, s := range w.sides {
		parts[s.suffix] = filepath.Join(w.dir+s.suffix, workDir, fresh)
		if merge {
			parts[s.suffix] = filepath.Join(w.dir, workDir, strings.TrimPrefix(s.suffix, "_"))
		}
	}
	for suffix, dir := range parts {
		if err := t.prepare(ctx, files[suffix].without(w.leftOut(suffix, merge)), dir); err != nil {
			return nil, nil, err
		}
		if err := w.giveLevel(suffix, dir); err != nil {
			return nil, nil, err
		}
		if err := t.setAside(dir, files[suffix]); err != nil {
			return nil, nil, err
		}
		if err := t.upgrade(ctx, dir); err != nil {
			return nil, nil, err
		}
	}
	level := parts[""]
	if t.Version.Data >= newFolders && (len(w.sides) > 0 || w.old && w.bukkit) {
		p := paperWorld{dir: level, version: t.Version.Data}
		if err := p.arrange(w, files, parts); err != nil {
			return nil, nil, fmt.Errorf("arrange the files of the dimensions: %w", err)
		}
	}
	if w.version < t.Version.Data {
		if err := t.upgradePlayers(ctx, level); err != nil {
			return nil, nil, err
		}
	}
	if !merge {
		exchanged = w.suffixes()
	} else {
		exchanged, gone = []string{""}, w.suffixes()[1:]
	}
	for _, suffix := range exchanged {
		if err := syncFolder(parts[suffix]); err != nil {
			return nil, nil, err
		}
	}
	return exchanged, gone, nil
}

// leftOut tells which files the converted folder has no use for. All of them are in the backup.
func (w origin) leftOut(suffix string, merge bool) func(name string) bool {
	return func(name string) bool {
		return name == "level.dat_old" || merge && suffix == "" && slices.ContainsFunc(w.sides, func(s side) bool {
			return strings.HasPrefix(name, s.inside(w.old)+"/") // the server used the folder of its own instead
		})
	}
}

// unused returns a file that the converted world would not have although it may matter, or "".
func (w origin) unused(files roots, merge bool) string {
	left := w.leftOut("", merge)
	for _, f := range files[""] {
		if left(f.name) && f.name != "level.dat_old" {
			return f.name
		}
	}
	return ""
}

// giveLevel puts a usable level.dat into a converted folder: the save before a damaged one, or that of the first world when a dimension has none.
func (w origin) giveLevel(suffix, dir string) error {
	if root, err := store.ReadNBT(filepath.Join(dir, "level.dat")); err == nil && root.Has("Data") {
		return nil
	}
	level, err := store.ReadLevel(w.dir + suffix)
	if err != nil {
		level = w.level.Clone()
		level.Delete("BukkitValues") // plugins keep these for the first world only
	}
	return writeNBT(filepath.Join(dir, "level.dat"), nbt.NewCompound().Put("Data", level))
}

const linearGrows = 4 // times, at most, when files of the Linear format become .mca files

func (t *takeover) prepare(ctx context.Context, files tree, dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	linear, both := files.without(func(name string) bool { return !anvil.IsLinear(name) }), map[string]bool{}
	for _, f := range linear {
		both[strings.TrimSuffix(f.name, ".linear")+".mca"] = true // becomes one with that
	}
	files = files.without(func(name string) bool { return anvil.IsLinear(name) || both[name] })
	copied, err := files.withoutLinks(dir)
	if err != nil {
		return err
	}
	for _, f := range linear {
		copied += linearGrows * f.space()
	}
	if err := needSpace(filepath.Dir(dir), copied, "the conversion of the world"); err != nil {
		return err
	}
	if err := files.copyTo(ctx, dir, isRegion, func(int64) {}); err != nil || len(linear) == 0 {
		return err
	}
	progress := t.progress("Files of the Linear format", linear.size())
	defer progress.stop()
	return linear.each(ctx, largeCopiers, func(f file) error {
		folder := filepath.Join(dir, filepath.Dir(filepath.FromSlash(f.name)))
		if err := os.MkdirAll(folder, 0o755); err != nil {
			return err
		}
		defer progress.add(f.size)
		if err := anvil.FromLinear(f.path, folder); err != nil {
			return fmt.Errorf("%w. If the server can do without the chunks in it, put it somewhere else and start again", err)
		}
		return nil
	})
}

// withoutLinks returns how much space the files take in dir. Those with chunks are shared, except where links are not possible.
func (t tree) withoutLinks(dir string) (bytes int64, err error) {
	canLink := map[string]bool{} // by folder, because each can be on a device of its own
	for _, f := range t {
		if isRegion(f.name) {
			from := filepath.Dir(f.path)
			can, known := canLink[from]
			if !known {
				probe := filepath.Join(dir, "probe")
				if can = os.Link(f.path, probe) == nil; can {
					if err := os.Remove(probe); err != nil {
						return 0, err
					}
				}
				canLink[from] = can
			}
			if can {
				continue
			}
		}
		bytes += f.space()
	}
	return bytes, nil
}

// structures matches the files with the structures of worlds from before Minecraft 1.13.
var structures = regexp.MustCompile(`(^|/)data/(EndCity|Fortress|Mansion|Mineshaft|Monument|Stronghold|Temple|Village)(_index)?\.dat$`)

// setAside gives damaged files another name when Minecraft's own upgrade would give up because of them.
func (t *takeover) setAside(dir string, files tree) error {
	for _, f := range files {
		if !structures.MatchString(f.name) {
			continue
		}
		name := filepath.Join(dir, filepath.FromSlash(f.name))
		if _, err := store.ReadNBT(name); err == nil || errors.Is(err, fs.ErrNotExist) {
			continue
		} else if renamed := store.Rename(name, name+"_damaged"); renamed != nil {
			return renamed
		} else {
			t.Log.Warnf("Structures of old chunks may be incomplete, because %s is damaged: %v", f.path, err)
		}
	}
	return nil
}

func (t *takeover) upgrade(ctx context.Context, dir string) error {
	version, err := versionOf(dir)
	if err != nil || version >= t.Version.Data {
		return err
	}
	quiet := t.waiting("Minecraft's own code is still at work on the files of the world. Large worlds take a few minutes, once")
	err = t.Upgrader.Folder(ctx, dir)
	quiet()
	if err != nil {
		return err
	}
	if version, err = versionOf(dir); err != nil {
		return err
	}
	if version != t.Version.Data {
		return fmt.Errorf("the upgrade of the world ended at data version %d instead of %d", version, t.Version.Data)
	}
	return nil
}

func versionOf(dir string) (int32, error) {
	level, err := store.ReadLevel(dir)
	if err != nil {
		return 0, err
	}
	version, _ := level.Int32("DataVersion")
	return version, nil
}

func playerFolder(dir string, version int32) string {
	if version < newFolders {
		return filepath.Join(dir, "playerdata")
	}
	return filepath.Join(dir, "players", "data")
}

// upgradePlayers leaves those alone that cannot be converted. The server tries again when they join.
func (t *takeover) upgradePlayers(ctx context.Context, dir string) error {
	folder := playerFolder(dir, t.Version.Data)
	files, err := list(folder)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	files = files.without(func(name string) bool { return !strings.HasSuffix(name, ".dat") })
	if len(files) == 0 {
		return nil
	}
	t.Log.Infof("Upgrading %d players", len(files))
	progress := t.progress("Players", int64(len(files)))
	defer progress.stop()
	var lost atomic.Int64
	err = files.each(ctx, upgraders, func(f file) error {
		if err := t.upgradePlayer(ctx, f.path); err != nil && ctx.Err() == nil && lost.Add(1) <= namedLost {
			t.Log.Warnf("The player file %s was not upgraded: %v", f.name, err)
		}
		progress.add(1)
		return nil
	})
	if n := lost.Load(); n > namedLost {
		t.Log.Warnf("%d player files were not upgraded", n)
	}
	return err
}

func (t *takeover) upgradePlayer(ctx context.Context, name string) error {
	data, err := store.ReadNBT(name)
	if err != nil {
		return err
	}
	if data, err = store.UpgradePlayer(ctx, t.Upgrader, data, t.Version.Data); err != nil {
		return err
	}
	return writeNBT(name, data)
}

// writeNBT is for files that nobody relies on yet, so it does not wait for the device.
func writeNBT(name string, root *nbt.Compound) error {
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	_, err := w.Write(nbt.Encode(nil, "", root))
	if err := errors.Join(err, w.Close()); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return err
	}
	return os.WriteFile(name, b.Bytes(), 0o644)
}

// paperWorld arranges a world as Paper has it since 26.1, where every dimension keeps rules, weather and more of its own.
type paperWorld struct {
	dir     string
	version int32
}

// perDimension lists what vanilla has once for the whole server and Paper once for every dimension.
var perDimension = []string{"game_rules", "scheduled_events", "wandering_trader", "weather", "world_clocks", "world_gen_settings"}

func (p paperWorld) path(name string) string { return filepath.Join(p.dir, filepath.FromSlash(name)) }

func savedFile(name string) string { return "data/minecraft/" + name + ".dat" }

func (p paperWorld) arrange(w origin, files roots, parts map[string]string) error {
	settings, err := store.ReadNBT(p.path(savedFile("world_gen_settings")))
	if err != nil {
		return err
	}
	data, _ := settings.Compound("data")
	dimensions, ok := data.Compound("dimensions")
	if !ok {
		return errors.New("the world does not say which dimensions it has")
	}
	for name := range dimensions.All() {
		folder, from, ids := dimensionFolder(name), p.dir, ""
		if name == "minecraft:overworld" {
			ids = w.dir
		}
		for _, s := range w.sides {
			if s.dim == name {
				from, ids = parts[s.suffix], w.dir+s.suffix
				if err := p.take(from, s, hasBorder(files[s.suffix], s)); err != nil {
					return err
				}
			}
		}
		if err := p.describe(folder, from, ids); err != nil {
			return err
		}
	}
	return p.tidy()
}

// hasBorder reports whether a dimension has a border of its own, as since 1.21.9. Before, it is in the level.dat next to it.
func hasBorder(files tree, s side) bool {
	return slices.ContainsFunc(files, func(f file) bool {
		return f.name == s.old+"/data/world_border.dat" || f.name == s.folder+"/"+savedFile("world_border")
	})
}

// take moves the files of a dimension from its own world folder into the level.
func (p paperWorld) take(from string, s side, border bool) error {
	if err := os.RemoveAll(p.path(s.folder)); err != nil { // made of what the level says about a dimension that it does not have
		return err
	}
	return p.gather(from, s.folder, placesIn(s, border), false)
}

// place is a folder of a dimension's own world and where its files belong in the folder of the dimension.
type place struct{ from, to string }

// placesIn is for a dimension that is not like the overworld. The files in its folder count more than those that were made of its level.dat.
func placesIn(s side, border bool) []place {
	places := []place{{s.folder + "/", ""}, {s.old + "/", ""}, {overworld + "/data/", "data/"}, {"", ""}}
	if !border {
		// The upgrade also makes one for the dimension, but it takes the numbers for those of the overworld.
		name := savedFile("world_border")
		places = slices.Insert(places, 0, place{overworld + "/" + name, name})
	}
	return places
}

// gather moves files into the folder of a dimension, those of the first places first. Without all it leaves out what servers read only from
// the first world.
func (p paperWorld) gather(from, folder string, places []place, all bool) error {
	files, err := list(from)
	if err != nil {
		return err
	}
	placed := map[string]bool{}
	for _, place := range places {
		for _, f := range files {
			rest, ok := strings.CutPrefix(f.name, place.from)
			made := strings.HasPrefix(rest, "dimensions/") && !isRegion(rest) // by the upgrade, for dimensions that are elsewhere
			if !ok || placed[f.name] || !all && belongsToServer(rest) || made {
				continue
			}
			placed[f.name] = true
			to := p.path(path.Join(folder, place.to, rest))
			if filesys.Exists(to) {
				continue
			}
			if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
				return err
			}
			if err := store.Rename(f.path, to); err != nil {
				return err
			}
		}
	}
	return nil
}

// belongsToServer reports whether a file of a dimension's own world folder is one that servers read only from the first world.
func belongsToServer(name string) bool {
	switch name {
	case "level.dat", "uid.dat", savedFile("scoreboard"), savedFile("custom_boss_events"), savedFile("random_sequences"), savedFile("stopwatches"):
		return true
	}
	return strings.HasPrefix(name, "data/minecraft/maps/")
}

// describe writes what Paper keeps for every dimension. ids is the folder of the world that has its id, if there is one.
func (p paperWorld) describe(folder, from, ids string) error {
	for _, name := range perDimension {
		to := p.path(folder + "/" + savedFile(name))
		if filesys.Exists(to) {
			continue
		}
		content, err := os.ReadFile(p.path(savedFile(name)))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err == nil {
			err = os.MkdirAll(filepath.Dir(to), 0o755)
		}
		if err == nil {
			err = os.WriteFile(to, content, 0o644)
		}
		if err != nil {
			return err
		}
	}
	level, err := store.ReadLevel(from)
	if err != nil {
		return err
	}
	id, err := worldID(ids)
	if err != nil {
		return err
	}
	save := func(name string, data *nbt.Compound) error {
		to := p.path(folder + "/data/paper/" + name + ".dat")
		if filesys.Exists(to) {
			return nil
		}
		return writeNBT(to, nbt.NewCompound().Put("DataVersion", p.version).Put("data", data))
	}
	if err := errors.Join(save("metadata", nbt.NewCompound().Put("uuid", id)), save("level_overrides", overridesOf(level))); err != nil {
		return err
	}
	if values, ok := level.Compound("BukkitValues"); ok && values.Len() > 0 {
		return save("persistent_data_container", values)
	}
	return nil
}

// overridesOf returns the part of level.dat that Paper keeps for every dimension.
func overridesOf(level *nbt.Compound) *nbt.Compound {
	out := nbt.NewCompound()
	for _, k := range [...][2]string{{"Time", "game_time"}, {"GameType", "game_type"}, {"initialized", "initialized"}, {"difficulty_settings", "difficulty_settings"}} {
		if v, ok := level.Get(k[0]); ok {
			out.Put(k[1], nbt.Clone(v))
		}
	}
	if spawn, ok := level.Compound("spawn"); ok {
		spawn = spawn.Clone()
		spawn.Delete("dimension")
		out.Put("spawn", spawn)
	}
	return out
}

// worldID returns the id that plugins know a world by, as Paper stores it. A world that has none gets one.
func worldID(dir string) ([]int32, error) {
	var id []byte
	if dir != "" {
		var err error
		if id, err = os.ReadFile(filepath.Join(dir, "uid.dat")); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	if len(id) != 16 {
		id = make([]byte, 16)
		_, _ = rand.Read(id) // never fails
		id[6], id[8] = id[6]&0x0F|0x40, id[8]&0x3F|0x80
	}
	return entity.UUID(id).Ints(), nil
}

// tidy removes what every dimension has now from where vanilla keeps it.
func (p paperWorld) tidy() error {
	for _, name := range perDimension {
		if err := os.Remove(p.path(savedFile(name))); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	if err := os.Remove(p.path("uid.dat")); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	const config = "paper-world.yml"
	if to := p.path(overworld + "/" + config); filesys.Exists(p.path(config)) && !filesys.Exists(to) {
		return store.Rename(p.path(config), to)
	}
	return nil
}
