package helper

import (
	"context"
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
	"strings"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	addedFolder = "worlds" // for the begun chunks of worlds besides the level
	placeFile   = "place"  // names the folder of the world that begun chunks belong to

	gameFolder = "terrain" // in which the game keeps the files of a world
	newFolders = 4772      // the data version from which on it has every dimension below dimensions/
)

// opened is a world with the request that opens it, apart from the names.
type opened struct {
	world   World
	request []byte
	names   map[key.Key]string // of the dimensions, with those in the settings
	begun   string             // the folder of its begun chunks
	level   string             // below that, where the game has them

	tidy  func() error  // removes what earlier worlds have left there
	ready chan struct{} // closed after that
	err   error         // of that, to be read afterwards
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
		if t.places[name] == nil && w.isReady() {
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

func (w *opened) isReady() bool {
	select {
	case <-w.ready:
		return true
	default:
		return false
	}
}

// makeReady waits for the world that was opened before, because one may be the successor of the other.
func (h *Helper) makeReady(w *opened, before <-chan struct{}) {
	if before != nil {
		<-before
	}
	w.err = w.tidy()
	h.mu.Lock()
	defer h.mu.Unlock()
	h.edition++ // from now on a JVM may hear of it
	close(w.ready)
}

// await returns when a JVM can work for a dimension.
func (h *Helper) await(ctx context.Context, name key.Key) error {
	h.mu.Lock()
	w := h.places[name]
	h.mu.Unlock()
	if w == nil {
		return ErrNoWorld
	}
	select {
	case <-w.ready:
		return w.err
	case <-ctx.Done():
		return context.Cause(ctx)
	}
}

func (h *Helper) describe(w World) (*opened, error) {
	dimensions, ok := w.Settings.Compound("dimensions")
	if !ok || !w.Settings.Has("seed") {
		return nil, errors.New("the seed or the dimensions of the world are missing")
	}
	made, folders, seeds := &opened{world: w, names: map[key.Key]string{}, ready: make(chan struct{})}, map[string]string{}, nbt.NewCompound()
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
	begun := settings
	if w.Without&port.Structures != 0 {
		settings = settings.Clone().PutBool("generate_structures", false).PutBool("generate_features", false)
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
	from, added := dir, func() error { return nil }
	if w.Name != "" {
		from = folders[string(w.Kind)]
		own, name := addedChunks(root, from)
		all, fresh := filepath.Dir(own), isGone(from)
		added = func() error { return h.keepAdded(all, own, name, fresh) }
		root = own
	}
	scratch := begunChunks(root, from, begun)
	made.tidy = func() error {
		if err := added(); err != nil {
			return err
		}
		return h.dropOthers(root, scratch)
	}
	if w.Without&inDatapacks != 0 {
		tidy, all := made.tidy, packs
		packs = filepath.Join(root, trimFolder)
		made.tidy = func() error { return errors.Join(tidy(), h.trimmed(packs, all, w.Without)) }
	}
	request := appendCompound(nil, settings)
	request = appendCompound(request, level)
	request = appendCompound(request, seeds)
	request = appendText(request, packs)
	request = appendText(request, scratch)
	request = binary.BigEndian.AppendUint32(request, uint32(len(folders)))
	for dimension, folder := range folders {
		request = appendText(appendText(request, dimension), folder)
	}
	made.request, made.begun, made.level = request, root, filepath.Join(scratch, gameFolder)
	return made, nil
}

// Begun returns the folders with the region files of chunks that are only begun, by the open worlds they belong to. Nobody writes there after
// Close. Worlds whose chunks somebody changes are not among them: another server would take those steps of a begun chunk for done.
func (h *Helper) Begun() map[key.Key]string {
	h.mu.Lock()
	open := maps.Clone(h.places)
	h.mu.Unlock()
	all := map[key.Key]string{}
	for name, w := range open {
		if !w.isReady() || w.err != nil || strings.HasPrefix(string(name), twinPrefix) || w.world.Changed != nil && w.world.Changed(name) {
			continue
		}
		all[name] = filepath.Join(w.level, dimensionFolder(w.names[name], h.o.Data.Version.Data), "region")
	}
	return all
}

// dimensionFolder returns where the game has a dimension in the folder of a world.
func dimensionFolder(name string, version int32) string {
	if version < newFolders {
		switch name {
		case "minecraft:overworld":
			return ""
		case "minecraft:the_nether":
			return "DIM-1"
		case "minecraft:the_end":
			return "DIM1"
		}
	}
	namespace, path, _ := strings.Cut(name, ":")
	return filepath.Join("dimensions", namespace, filepath.FromSlash(path))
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

// addedChunks returns the folder for the begun chunks of a world besides the level, and what the place file in it says.
func addedChunks(root, world string) (own, name string) {
	root = filepath.Join(root, addedFolder)
	name = relative(root, world)
	sum := sha256.Sum256([]byte(name))
	return filepath.Join(root, fmt.Sprintf("%x", sum[:8])), name
}

// isGone reports whether a world has no chunks, because it is new or somebody has deleted it.
func isGone(world string) bool {
	_, err := os.Stat(filepath.Join(world, "region"))
	return errors.Is(err, fs.ErrNotExist)
}

// keepAdded makes the folder of addedChunks. Those of worlds that somebody has deleted go, and so does what a fresh world finds there.
func (h *Helper) keepAdded(root, own, name string, fresh bool) error {
	others, err := filepath.Glob(filepath.Join(root, "*", placeFile))
	if err != nil {
		return err
	}
	for _, file := range others {
		if filepath.Dir(file) == own {
			if !fresh { // the server may have saved chunks since it was opened
				continue
			}
			h.ended(own)
		} else {
			of, err := os.ReadFile(file)
			if err != nil || h.uses(filepath.Dir(file)) {
				continue
			}
			at := filepath.FromSlash(string(of))
			if !filepath.IsAbs(at) {
				at = filepath.Join(root, at)
			}
			if !isGone(at) {
				continue
			}
		}
		if err := os.RemoveAll(filepath.Dir(file)); err != nil {
			h.o.Log.Warn("Cannot remove the begun chunks of a world that is gone", "error", err)
		}
	}
	if err := os.MkdirAll(own, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(own, placeFile), []byte(name), 0o644)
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

// begunChunks returns the folder for chunks that are only begun.
func begunChunks(root, world string, settings *nbt.Compound) string {
	sum := sha256.Sum256(nbt.Encode([]byte(relative(root, world)), "", nbt.InOrder(settings).(*nbt.Compound)))
	return filepath.Join(root, fmt.Sprintf("terrain-%x", sum[:6]))
}

// dropOthers removes the begun chunks of other worlds, because they fit no other one.
func (h *Helper) dropOthers(root, folder string) error {
	others, err := filepath.Glob(filepath.Join(root, "terrain-*"))
	if err != nil {
		return err
	}
	for _, other := range others {
		if other != folder {
			h.ended(root)
			if err := os.RemoveAll(other); err != nil {
				h.o.Log.Warn("Cannot remove the begun chunks of another world", "error", err)
			}
		}
	}
	return nil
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
