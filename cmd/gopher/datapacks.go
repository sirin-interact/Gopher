package main

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/codec"
	"github.com/sirin-interact/gopher/internal/adapter/provision"
	"github.com/sirin-interact/gopher/internal/adapter/store"
	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/app/plugapi"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/platform/filesys"
	"github.com/sirin-interact/gopher/internal/platform/log"
)

const (
	inFolder    = "file/" // in front of the names of datapacks in the folder of the world
	vanillaPack = "vanilla"
	paperPack   = "paper" // in all worlds of Paper, for a few tags that nothing here needs
	packFile    = "pack.mcmeta"
)

// datapacks finds and reads those in the folder of a world and those that plugins bring along.
type datapacks struct {
	pack provision.Pack
	dir  string         // of the world
	safe bool           // leaves the datapacks out at the start
	data *registry.Data // that is in use, nil at the start

	initial [2][]string // the packs that a new world begins with, and those that it leaves out

	plugins []plugapi.FoundPack
	gone    []string              // that a plugin hides
	changes *versionpack.Datapack // of registries and tags by plugins, on top of everything else; may be nil
	said    map[string]bool       // problems, because the start may read the same files again
}

func (d *datapacks) options(packs []versionpack.Datapack, warn func(error)) versionpack.Options {
	return versionpack.Options{Pack: d.pack.Static, Bundle: d.pack.Datapack, Datapacks: packs, Layouts: codec.Layouts, Warn: warn}
}

// features returns what the world has, and nothing for one that is still to be made.
func (d *datapacks) features() []key.Key {
	level, err := store.ReadLevel(d.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	list := []key.Key{registry.Vanilla}
	saved, _ := level.List("enabled_features")
	for i := range saved.Len() {
		if name, ok := saved.Items[i].(string); ok {
			list = append(list, key.Full(name))
		}
	}
	return list
}

// found lists the names of what may be a datapack in the folder of the world.
func (d *datapacks) found() (names []string, err error) {
	entries, err := os.ReadDir(filepath.Join(d.dir, "datapacks"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	for _, e := range entries {
		file := filepath.Join(d.dir, "datapacks", e.Name())
		if _, err := os.Stat(filepath.Join(file, packFile)); err == nil || strings.HasSuffix(e.Name(), ".zip") {
			names = append(names, inFolder+e.Name())
		}
	}
	return names, nil
}

// chosen returns the datapacks that count at the start, lowest priority first.
func (d *datapacks) chosen(warn func(error)) ([]string, error) {
	found, err := d.list()
	if err != nil {
		return nil, err
	}
	level, _ := store.ReadLevel(d.dir)
	state, old := level.Compound("DataPacks")
	listed := func(list string) (names []string) {
		l, _ := state.List(list)
		for i := range l.Len() {
			if name, ok := l.Items[i].(string); ok {
				names = append(names, name)
			}
		}
		return names
	}
	on, off := listed("Enabled"), listed("Disabled")
	if !old {
		on, off = d.initial[0], d.initial[1]
	}
	for _, name := range on {
		known := slices.ContainsFunc(found, func(p port.Datapack) bool { return p.Name == name })
		if !known && !strings.Contains(name, "/") && name != paperPack {
			found = append(found, port.Datapack{Name: name, Source: port.Experiment}) // nobody knows before the data is there
		}
	}
	for _, p := range found {
		if p.Problem != "" && !slices.Contains(off, p.Name) {
			warn(fmt.Errorf("datapack %s: skipped, %s", p.Name, p.Problem))
		}
	}
	return port.OrderPacks(found, on, off, true), nil
}

// place returns where the files of a datapack are, and the folder in there.
func (d *datapacks) place(name string) (file, inside string) {
	for _, p := range d.plugins {
		if p.Name == name {
			return p.File, p.Inside
		}
	}
	return filepath.Join(d.dir, "datapacks", filepath.Base(name)), ""
}

// openPack returns the files of a datapack.
func (d *datapacks) openPack(name string) (files fs.FS, closer io.Closer, err error) {
	file, inside := d.place(name)
	info, err := os.Stat(file)
	if err != nil {
		return nil, nil, err
	}
	if info.IsDir() {
		files, closer = os.DirFS(file), io.NopCloser(nil)
	} else {
		z, err := zip.OpenReader(file)
		if err != nil {
			return nil, nil, err
		}
		files, closer = z, z
	}
	if inside != "" {
		if files, err = fs.Sub(files, inside); err != nil {
			return nil, nil, errors.Join(err, closer.Close())
		}
	}
	return files, closer, nil
}

func (d *datapacks) open(names []string, broken func(error)) (packs []versionpack.Datapack, done func()) {
	var open []io.Closer
	done = func() {
		for _, c := range open {
			_ = c.Close()
		}
	}
	for _, name := range names {
		if name == vanillaPack {
			continue
		}
		if !strings.Contains(name, "/") {
			packs = append(packs, versionpack.Experiment(name))
			continue
		}
		files, closer, err := d.openPack(name)
		if err != nil {
			broken(fmt.Errorf("datapack %s: %w", name, err))
			continue
		}
		open = append(open, closer)
		packs = append(packs, versionpack.Datapack{Name: name, FS: files})
	}
	if d.changes != nil {
		packs = append(packs, *d.changes)
	}
	return packs, done
}

func (d *datapacks) Datapacks() ([]port.Datapack, error) {
	list, err := d.list()
	if err == nil {
		list[0].Description = text.Text{Value: "The data of Minecraft " + d.data.Version.Name}
	}
	return list, err
}

// list begins with the one of the game.
func (d *datapacks) list() ([]port.Datapack, error) {
	names, err := d.found()
	if err != nil {
		return nil, err
	}
	list := []port.Datapack{{Name: vanillaPack, Source: port.OfGame}}
	for _, name := range names {
		if !slices.Contains(d.gone, name) {
			list = append(list, port.Datapack{Name: name, Source: port.OfWorld})
		}
	}
	for _, p := range d.plugins {
		list = append(list, port.Datapack{Name: p.Name, Source: port.OfPlugin, Always: p.Always, Bottom: p.Bottom, Fixed: p.Fixed})
	}
	if d.data != nil {
		names, metas := versionpack.Experiments(d.data)
		for i, name := range names {
			p := port.Datapack{Name: name, Source: port.Experiment, Features: versionpack.FeaturesOf(metas[i])}
			p.Description, _ = describePack(metas[i])
			list = append(list, p)
		}
	}
	for i := range list[1:] {
		p := &list[i+1]
		if p.Source == port.Experiment {
			continue
		}
		files, closer, err := d.openPack(p.Name)
		if err == nil {
			var meta []byte
			if meta, err = filesys.ReadPacked(files, packFile); err == nil {
				p.Features = versionpack.FeaturesOf(meta)
				p.Description, err = describePack(meta)
			}
			err = errors.Join(err, closer.Close())
		}
		if err != nil {
			p.Problem = err.Error()
		}
	}
	return list, nil
}

// warn says everything only once.
func (d *datapacks) warn(logger log.Logger, err error) {
	if d.said == nil {
		d.said = map[string]bool{}
	}
	if text := err.Error(); !d.said[text] {
		d.said[text] = true
		logger.Warnf("%s", text)
	}
}

// load reads everything at the start.
func (d *datapacks) load(logger log.Logger) (*registry.Data, error) {
	warn := func(err error) { d.warn(logger, err) }
	var names []string
	if !d.safe {
		var err error
		if names, err = d.chosen(warn); err != nil {
			warn(err)
		}
	}
	packs, done := d.open(names, warn)
	defer done()
	o := d.options(packs, warn)
	o.Features = d.features()
	var err error
	d.data, err = versionpack.Load(o)
	return d.data, err
}

// ofLand matches the files of a datapack that say how land is made.
var ofLand = regexp.MustCompile(`(^|/)data/[^/]+/(worldgen|dimension|dimension_type|structure|tags/worldgen)/`)

func (d *datapacks) hasLand(name string) (found bool) {
	files, closer, err := d.openPack(name)
	if err != nil {
		return false
	}
	defer closer.Close()
	_ = fs.WalkDir(files, ".", func(path string, _ fs.DirEntry, err error) error {
		if err != nil || ofLand.MatchString(path) {
			found = err == nil
			return fs.SkipAll
		}
		return nil
	})
	return found
}

// layOut copies the datapacks that count into one folder for those who only read folders, in the order of their names. It
// reports false when no plugin has one about land, so that the folder of the world is enough.
func (d *datapacks) layOut(folder string) (bool, error) {
	if err := os.RemoveAll(folder); err != nil {
		return false, err
	}
	if d.safe || !slices.ContainsFunc(d.plugins, func(p plugapi.FoundPack) bool { return d.hasLand(p.Name) }) {
		return false, nil
	}
	names, err := d.chosen(func(error) {})
	if err != nil {
		return false, err
	}
	for i, name := range names {
		if !strings.Contains(name, "/") {
			continue
		}
		files, closer, err := d.openPack(name)
		if err != nil {
			continue // the owner knows from reading the data
		}
		err = os.CopyFS(filepath.Join(folder, fmt.Sprintf("%04d", i)), files)
		if err = errors.Join(err, closer.Close()); err != nil {
			return false, fmt.Errorf("copy the datapack %s: %w", name, err)
		}
	}
	return true, nil
}

func describePack(b []byte) (t text.Text, err error) {
	var meta struct {
		Pack struct {
			Description json.RawMessage `json:"description"`
		} `json:"pack"`
	}
	if err := json.Unmarshal(b, &meta); err != nil {
		return t, fmt.Errorf("%s: %w", packFile, err)
	}
	if len(meta.Pack.Description) > 0 {
		if v, err := versionpack.NBT(meta.Pack.Description); err == nil {
			t.Value = v
		}
	}
	return t, nil
}

func (d *datapacks) ReadDatapacks(names []string, warn func(error)) (*registry.Fresh, error) {
	var broken []error
	packs, done := d.open(names, func(err error) { broken = append(broken, err) })
	defer done()
	if err := errors.Join(broken...); err != nil {
		return nil, err
	}
	return versionpack.Reload(d.options(packs, warn), d.data)
}

func (d *datapacks) MakeDatapack(name string, about text.Text) error {
	folder := filepath.Join(d.dir, "datapacks", name)
	if !filepath.IsLocal(name) {
		return fmt.Errorf("%q leads out of the folder", name)
	}
	if err := os.MkdirAll(filepath.Dir(folder), 0o755); err != nil {
		return err
	}
	if err := os.Mkdir(folder, 0o755); err != nil {
		return err
	}
	if err := os.Mkdir(filepath.Join(folder, "data"), 0o755); err != nil {
		return err
	}
	major, minor, _ := strings.Cut(d.data.Version.Packs, ".")
	format := make([]int, 2)
	format[0], _ = strconv.Atoi(major)
	format[1], _ = strconv.Atoi(minor)
	meta := map[string]any{"pack": map[string]any{"description": plainTree(about.Value), "min_format": format, "max_format": format}}
	b, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(folder, packFile), b, 0o644)
}

// plainTree turns NBT into what the JSON package writes.
func plainTree(v any) any {
	switch v := nbt.Unwrap(v).(type) {
	case *nbt.Compound:
		tree := map[string]any{}
		for name, x := range v.All() {
			tree[name] = plainTree(x)
		}
		return tree
	case *nbt.List:
		list := make([]any, v.Len())
		for i, x := range v.Items {
			list[i] = plainTree(x)
		}
		return list
	default:
		return v
	}
}

func (*datapacks) Bundle(d *registry.Data) []byte { return versionpack.Bundle(d) }
