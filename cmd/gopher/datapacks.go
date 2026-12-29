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
	"slices"
	"strconv"
	"strings"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/codec"
	"github.com/sirin-interact/gopher/internal/adapter/provision"
	"github.com/sirin-interact/gopher/internal/adapter/store"
	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

const (
	inFolder    = "file/" // in front of the names of datapacks in the folder of the world
	vanillaPack = "vanilla"
	packFile    = "pack.mcmeta"
)

// datapacks finds and reads those in the folder of a world.
type datapacks struct {
	pack provision.Pack
	dir  string         // of the world
	data *registry.Data // that is in use, nil at the start
}

func (d *datapacks) options(packs []versionpack.Datapack, warn func(error)) versionpack.Options {
	return versionpack.Options{Pack: d.pack.Static, Bundle: d.pack.Datapack, Datapacks: packs, Layouts: codec.Layouts, Warn: warn}
}

// found lists the names of what may be a datapack.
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

// chosen returns the datapacks that count at the start, lowest priority first. Those that the world does not know yet come last.
func (d *datapacks) chosen() ([]string, error) {
	found, err := d.found()
	if err != nil {
		return nil, err
	}
	level, _ := store.ReadLevel(d.dir) // a new world has none
	state, _ := level.Compound("DataPacks")
	listed := func(list string) (names []string) {
		l, _ := state.List(list)
		for i := range l.Len() {
			if name, ok := l.Items[i].(string); ok && slices.Contains(found, name) {
				names = append(names, name)
			}
		}
		return names
	}
	names, off := listed("Enabled"), listed("Disabled")
	for _, name := range found {
		if !slices.Contains(names, name) && !slices.Contains(off, name) {
			names = append(names, name)
		}
	}
	return names, nil
}

// openPack returns the files of a datapack.
func (d *datapacks) openPack(name string) (fs.FS, io.Closer, error) {
	file := filepath.Join(d.dir, "datapacks", filepath.Base(name))
	info, err := os.Stat(file)
	if err != nil {
		return nil, nil, err
	}
	if info.IsDir() {
		return os.DirFS(file), io.NopCloser(nil), nil
	}
	z, err := zip.OpenReader(file)
	if err != nil {
		return nil, nil, err
	}
	return z, z, nil
}

func (d *datapacks) open(names []string, broken func(error)) (packs []versionpack.Datapack, done func()) {
	var open []io.Closer
	done = func() {
		for _, c := range open {
			_ = c.Close()
		}
	}
	for _, name := range names {
		if !strings.HasPrefix(name, inFolder) {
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
	return packs, done
}

func (d *datapacks) Datapacks() ([]port.Datapack, error) {
	names, err := d.found()
	if err != nil {
		return nil, err
	}
	list := []port.Datapack{{Name: vanillaPack, Own: true, Description: text.Text{Value: "The data of Minecraft " + d.data.Version.Name}}}
	for _, name := range names {
		p := port.Datapack{Name: name}
		files, closer, err := d.openPack(name)
		if err == nil {
			p.Description, err = describePack(files)
			err = errors.Join(err, closer.Close())
		}
		if err != nil {
			p.Problem = err.Error()
		}
		list = append(list, p)
	}
	return list, nil
}

func describePack(files fs.FS) (t text.Text, err error) {
	b, err := fs.ReadFile(files, packFile)
	if err != nil {
		return t, err
	}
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
