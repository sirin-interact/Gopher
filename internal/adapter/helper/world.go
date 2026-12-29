package helper

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net"
	"os"
	"path/filepath"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	addedFolder = "worlds" // for the begun chunks of worlds besides the level
	placeFile   = "place"  // names the folder of the world that begun chunks belong to
)

// opened is a world with the request that opens it, apart from the names.
type opened struct {
	world   World
	request []byte
	names   map[key.Key]string // of the dimensions, with those in the settings
	begun   string             // the folder of its begun chunks
}

// told is what a JVM knows of the worlds.
type told struct {
	edition int
	places  map[key.Key]*opened
}

// news returns the requests that bring a JVM up to date.
func (h *Helper) news(t *told) (all net.Buffers) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if t.edition == h.edition {
		return nil
	}
	t.edition = h.edition
	for name, w := range t.places {
		if h.places[name] != w {
			all = append(all, frame(0, closeWorld, appendText(nil, string(name)))...)
			delete(t.places, name)
		}
	}
	fresh := map[*opened][]key.Key{}
	for name, w := range h.places {
		if t.places[name] == nil {
			t.places[name] = w
			fresh[w] = append(fresh[w], name)
		}
	}
	for w, names := range fresh {
		request := binary.BigEndian.AppendUint32(slices.Clone(w.request), uint32(len(names)))
		for _, name := range names {
			request = appendText(appendText(request, string(name)), w.names[name])
		}
		all = append(all, frame(0, openWorld, request)...)
	}
	return all
}

func (h *Helper) describe(w World) (*opened, error) {
	dimensions, ok := w.Settings.Compound("dimensions")
	if !ok || !w.Settings.Has("seed") {
		return nil, errors.New("the seed or the dimensions of the world are missing")
	}
	made, folders, seeds := &opened{world: w, names: map[key.Key]string{}}, map[string]string{}, nbt.NewCompound()
	place := func(name key.Key, dimension string) (err error) {
		made.names[name] = dimension
		if w.Seeds != nil {
			w.Seeds(name).add(seeds, dimension)
		}
		folders[dimension], err = filepath.Abs(w.Folder(name))
		return err
	}
	if w.Name != "" {
		needed := nbt.NewCompound()
		for _, name := range [...]string{"minecraft:overworld", string(w.Kind)} { // no settings are read without an overworld
			if v, ok := dimensions.Get(name); ok {
				needed.Put(name, v)
			}
		}
		if !needed.Has(string(w.Kind)) {
			return nil, fmt.Errorf("the settings say nothing about %s", w.Kind)
		}
		dimensions = needed
		if err := place(w.Name, string(w.Kind)); err != nil {
			return nil, err
		}
	} else {
		for name := range dimensions.All() {
			if err := place(key.Key(name), name); err != nil {
				return nil, err
			}
		}
	}
	settings := w.Settings.Clone().Put("dimensions", dimensions)
	if structures, ok := settings.Get("generate_structures"); ok {
		settings.Put("generate_features", structures) // its name up to 1.21.11
	}
	level := nbt.NewCompound()
	for _, name := range [...]string{"DataPacks", "enabled_features"} {
		if v, ok := w.Level.Get(name); ok && !(h.o.Plain && name == "DataPacks") {
			level.Put(name, v)
		}
	}
	dir, err := filepath.Abs(w.Dir)
	if err != nil {
		return nil, err
	}
	root, err := filepath.Abs(h.o.Dir)
	if err != nil {
		return nil, err
	}
	packs := filepath.Join(dir, "datapacks")
	if h.packs != "" {
		if packs, err = filepath.Abs(h.packs); err != nil {
			return nil, err
		}
	}
	if h.o.Plain {
		packs = filepath.Join(root, "none")
	}
	from := dir
	if w.Name != "" {
		from = folders[string(w.Kind)]
		if root, err = h.addedChunks(root, from); err != nil {
			return nil, err
		}
	}
	begun, err := h.begunChunks(root, from, settings)
	if err != nil {
		return nil, err
	}
	request := appendCompound(nil, settings)
	request = appendCompound(request, level)
	request = appendCompound(request, seeds)
	request = appendText(request, packs)
	request = appendText(request, begun)
	request = binary.BigEndian.AppendUint32(request, uint32(len(folders)))
	for dimension, folder := range folders {
		request = appendText(appendText(request, dimension), folder)
	}
	made.request, made.begun = request, root
	return made, nil
}

func (s Seeds) add(to *nbt.Compound, dimension string) {
	own := nbt.NewCompound()
	for group, seeds := range map[string]map[string]int64{"structures": s.Structures, "features": s.Features} {
		if len(seeds) == 0 {
			continue
		}
		list := nbt.NewCompound()
		for name, seed := range seeds {
			list.Put(name, seed)
		}
		own.Put(group, list)
	}
	if own.Len() > 0 {
		to.Put(dimension, own)
	}
}

// addedChunks returns the folder for the begun chunks of a world besides the level. Those of worlds that somebody has deleted go.
func (h *Helper) addedChunks(root, world string) (string, error) {
	root = filepath.Join(root, addedFolder)
	name := relative(root, world)
	sum := sha256.Sum256([]byte(name))
	own := filepath.Join(root, fmt.Sprintf("%x", sum[:8]))
	others, err := filepath.Glob(filepath.Join(root, "*", placeFile))
	if err != nil {
		return "", err
	}
	for _, file := range others {
		of, err := os.ReadFile(file)
		if err != nil || filepath.Dir(file) != own && h.uses(filepath.Dir(file)) {
			continue
		}
		at := filepath.FromSlash(string(of))
		if !filepath.IsAbs(at) {
			at = filepath.Join(root, at)
		}
		if _, err := os.Stat(filepath.Join(at, "region")); !errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if filepath.Dir(file) == own {
			h.ended(own)
		}
		if err := os.RemoveAll(filepath.Dir(file)); err != nil {
			h.o.Log.Warn("Cannot remove the begun chunks of a world that is gone", "error", err)
		}
	}
	if err := os.MkdirAll(own, 0o755); err != nil {
		return "", err
	}
	return own, os.WriteFile(filepath.Join(own, placeFile), []byte(name), 0o644)
}

func (h *Helper) uses(begun string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, w := range h.places {
		if w.begun == begun {
			return true
		}
	}
	return h.ending[begun] != nil
}

// relative lets the server move as a whole.
func relative(root, dir string) string {
	if short, err := filepath.Rel(root, dir); err == nil {
		dir = short
	}
	return filepath.ToSlash(dir)
}

// begunChunks returns the folder for chunks that are only begun. They fit no other world, so those of another one are removed.
func (h *Helper) begunChunks(root, world string, settings *nbt.Compound) (string, error) {
	sum := sha256.Sum256(nbt.Encode([]byte(relative(root, world)), "", sorted(settings).(*nbt.Compound)))
	folder := filepath.Join(root, fmt.Sprintf("terrain-%x", sum[:6]))
	others, err := filepath.Glob(filepath.Join(root, "terrain-*"))
	if err != nil {
		return "", err
	}
	for _, other := range others {
		if other != folder {
			h.ended(root)
			if err := os.RemoveAll(other); err != nil {
				h.o.Log.Warn("Cannot remove the begun chunks of another world", "error", err)
			}
		}
	}
	return folder, nil
}

// sorted returns a copy with all keys in order, because every server saves them in another one.
func sorted(v any) any {
	switch v := v.(type) {
	case *nbt.Compound:
		c, values := nbt.NewCompound(), maps.Collect(v.All())
		for _, name := range slices.Sorted(maps.Keys(values)) {
			c.Put(name, sorted(values[name]))
		}
		return c
	case *nbt.List:
		l := nbt.NewList(v.Kind)
		for _, item := range v.Items {
			l.Items = append(l.Items, sorted(item))
		}
		return l
	}
	return v
}

func appendText(b []byte, text string) []byte {
	return append(binary.BigEndian.AppendUint32(b, uint32(len(text))), text...)
}

func appendCompound(b []byte, c *nbt.Compound) []byte {
	at := len(b)
	b = nbt.Encode(append(b, 0, 0, 0, 0), "", c)
	binary.BigEndian.PutUint32(b[at:], uint32(len(b)-at-4))
	return b
}
