package migrate

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/klauspost/compress/gzip"

	"github.com/sirin-interact/gopher/internal/adapter/store"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	upgraders = 8 // players at once
	namedLost = 5 // players named in the log
)

// convert makes the files that take the place of the old ones, and changes none of those. It returns the folders that need new files, and
// those that have become part of the level.
func (t *takeover) convert(ctx context.Context, w origin, files roots) (exchanged, gone []string, err error) {
	merge := t.Version.Data >= newFolders && len(w.sides) > 0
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
		if w.version >= t.Version.Data {
			continue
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

func (t *takeover) prepare(ctx context.Context, files tree, dir string) error {
	var copied int64
	if links, err := canLink(files, dir); err != nil {
		return err
	} else if links {
		copied = files.without(isRegion).size()
	} else {
		copied = files.size()
	}
	if err := needSpace(filepath.Dir(dir), copied, "the conversion of the world"); err != nil {
		return err
	}
	return files.copyTo(ctx, dir, isRegion, func(int64) {})
}

// canLink tries whether the files with chunks can be shared instead of copied.
func canLink(files tree, dir string) (bool, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return false, err
	}
	for _, f := range files {
		if isRegion(f.name) {
			probe := filepath.Join(dir, "probe")
			if os.Link(f.path, probe) != nil {
				return false, nil
			}
			return true, os.Remove(probe)
		}
	}
	return true, nil
}

func (t *takeover) upgrade(ctx context.Context, dir string) error {
	if err := t.Upgrader.Folder(ctx, dir); err != nil {
		return err
	}
	level, err := store.ReadLevel(dir)
	if err != nil {
		return err
	}
	if v, _ := level.Int32("DataVersion"); v != t.Version.Data {
		return fmt.Errorf("the upgrade of the world ended at data version %d instead of %d", v, t.Version.Data)
	}
	return nil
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
	files, err := list(from)
	if err != nil {
		return err
	}
	if err := os.RemoveAll(p.path(s.folder)); err != nil { // made of what the level says about a dimension that it does not have
		return err
	}
	// The files in the folder of the dimension count more than those that were made of its level.dat.
	type place struct{ from, to string }
	places := []place{{s.folder + "/", ""}, {s.old + "/", ""}, {overworld + "/data/", "data/"}, {"", ""}}
	if !border {
		// The upgrade also makes one for the dimension, but it takes the numbers for those of the overworld.
		name := savedFile("world_border")
		places = slices.Insert(places, 0, place{overworld + "/" + name, name})
	}
	placed := map[string]bool{}
	for _, place := range places {
		for _, f := range files {
			rest, ok := strings.CutPrefix(f.name, place.from)
			if !ok || placed[f.name] || belongsToServer(rest) || strings.HasPrefix(rest, "dimensions/") {
				continue
			}
			placed[f.name] = true
			to := p.path(path.Join(s.folder, place.to, rest))
			if exists(to) {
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
		if exists(to) {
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
		return writeNBT(p.path(folder+"/data/paper/"+name+".dat"), nbt.NewCompound().Put("DataVersion", p.version).Put("data", data))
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
	words := make([]int32, 4)
	for i := range words {
		words[i] = int32(binary.BigEndian.Uint32(id[4*i:]))
	}
	return words, nil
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
	if to := p.path(overworld + "/" + config); exists(p.path(config)) && !exists(to) {
		return store.Rename(p.path(config), to)
	}
	return nil
}
