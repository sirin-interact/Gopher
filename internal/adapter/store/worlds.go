package store

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/filesys"
)

var _ port.WorldStore = (*Level)(nil)

// place is where a world is that was added to a level. Up to 1.21.11 its folder is next to that of the level.
type place struct{ root, folder string }

// places has a lock of its own, because the folder of a world is asked for while files are written.
type places struct {
	mu sync.RWMutex
	by map[key.Key]place
}

func (p *places) of(dim key.Key) (place, bool) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	at, ok := p.by[dim]
	return at, ok
}

func (p *places) put(dim key.Key, at place) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.by == nil {
		p.by = map[key.Key]place{}
	}
	p.by[dim] = at
}

func (p *places) remove(dim key.Key) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.by, dim)
}

// sameFolder also knows links and the names that some systems do not tell apart, such as those that end with a dot.
func sameFolder(a, b string) bool {
	if filepath.Clean(a) == filepath.Clean(b) {
		return true
	}
	x, err := os.Stat(a)
	if err != nil {
		return false
	}
	y, err := os.Stat(b)
	return err == nil && os.SameFile(x, y)
}

func (l layout) placeOf(w *port.NewWorld) (place, error) {
	if !HasFolder(w.Key) {
		return place{}, fmt.Errorf("%s cannot have a folder", w.Key)
	}
	if !l.old || w.Key == nether || w.Key == end {
		return place{l.root(w.Key), l.folder(w.Key)}, nil
	}
	if !filepath.IsLocal(w.Name) || filepath.Clean(w.Name) == "." {
		return place{}, fmt.Errorf("a world cannot be in the folder %q", w.Name)
	}
	root := filepath.Join(filepath.Dir(l.dir), w.Name)
	switch w.Kind {
	case nether:
		return place{root, filepath.Join(root, "DIM-1")}, nil
	case end:
		return place{root, filepath.Join(root, "DIM1")}, nil
	}
	return place{root, root}, nil
}

// placeFor also makes sure that nobody has the world or its folder yet.
func (l *Level) placeFor(w *port.NewWorld) (at place, err error) {
	if !l.open {
		return at, ErrClosed
	}
	if _, ok := l.ids.id(w.Key); ok {
		return at, fmt.Errorf("the world %s is open already", w.Key)
	}
	if at, err = l.layout.placeOf(w); err != nil {
		return at, err
	}
	if l.layout.old && l.levels[at.root] != nil {
		return at, fmt.Errorf("another world is in %s", at.root)
	}
	for dim := range l.ids.ids {
		if other := l.layout.folder(dim); sameFolder(at.folder, other) {
			return at, fmt.Errorf("the world %s is in %s already", dim, other)
		}
	}
	return at, nil
}

// Beside returns the folder next to the level that a world is in, or was in up to 1.21.11. Since 26.1 it belongs to another place, which is
// empty when the world stays in its folder. There is no folder for a world of the level itself.
func (l *Level) Beside(w port.NewWorld) (folder, belongs string, err error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	at, err := l.placeFor(&w)
	if err != nil || w.Key == nether || w.Key == end {
		return "", "", err
	}
	if l.layout.old {
		return at.root, "", nil
	}
	return l.layout.former(w.Name), at.folder, nil
}

// former returns where a world was up to 1.21.11, or "" when nothing there can be one.
func (l layout) former(name string) string {
	if !filepath.IsLocal(name) || filepath.Clean(name) == "." {
		return ""
	}
	top := filepath.Dir(l.dir)
	folder := filepath.Join(top, name)
	for at := folder; at != top; at = filepath.Dir(at) {
		if sameFolder(at, l.dir) {
			return ""
		}
	}
	return folder
}

// AddWorld makes the folder of a new world, but its files are only drafts until FinishWorld or somebody who writes to the world.
func (l *Level) AddWorld(w port.NewWorld) (*port.StoredWorld, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	at, err := l.placeFor(&w)
	if err != nil {
		return nil, err
	}
	if !l.layout.old && !filesys.Exists(at.folder) {
		if former := l.layout.former(w.Name); former != "" && HasLevel(former) {
			return nil, fmt.Errorf("the world in %s has to be taken over first", former)
		}
	}
	if err := l.o.Links.check(at.folder); err != nil {
		return nil, fmt.Errorf("open world %s: %w", at.folder, err)
	}
	l.layout.added.put(w.Key, at)
	l.drafts.of = w.Key
	s, err := l.openWorld(&w, at)
	l.drafts.of = ""
	if err == nil {
		err = os.MkdirAll(at.folder, 0o755) // plugins put files of their own there at once
	}
	if err != nil {
		l.closeWorld(w.Key, at)
		return nil, fmt.Errorf("open world %s: %w", at.folder, err)
	}
	return s, nil
}

func (l *Level) openWorld(w *port.NewWorld, at place) (*port.StoredWorld, error) {
	if l.layout.old {
		if err := l.openRoot(w, at.root); err != nil {
			return nil, err
		}
	}
	dropUnfinishedWorld(at.root, at.folder)
	settings, err := l.saved(w.Key, genSettings)
	if err != nil {
		return nil, err
	}
	if settings == nil && (w.Key == nether || w.Key == end) {
		if settings, err = l.saved(overworld, genSettings); err != nil {
			return nil, err
		}
	}
	if settings == nil {
		if settings, err = l.settingsOf(w); err != nil {
			return nil, err
		}
		if err := l.putSaved(w.Key, genSettings, settings); err != nil {
			return nil, err
		}
	}
	dims, _ := settings.Compound("dimensions")
	entry, ok := dims.Compound(string(w.Kind))
	seed, seeded := settings.Int64("seed")
	if !ok || !seeded {
		return nil, errors.New("the seed or the terrain of the world is missing")
	}
	s := &port.StoredWorld{Seed: seed}
	structures, known := settings.Bool("generate_structures")
	s.Structures = structures || !known
	s.BonusChest, _ = settings.Bool("bonus_chest")
	s.Generator, _ = entry.Compound("generator")
	if s.Dimension, err = l.dimension(w.Key, entry); err != nil {
		return nil, err
	}
	if s.ID, err = l.worldID(w.Key); err != nil {
		return nil, err
	}
	s.State, err = l.stateOf(w, at)
	return s, err
}

// openRoot locks the folder of a world that has a level.dat of its own.
func (l *Level) openRoot(w *port.NewWorld, root string) error {
	if err := l.lock(root); err != nil {
		return err
	}
	if _, err := l.readLevel(root); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	data := l.levels[l.o.Dir].Clone()
	for _, name := range append(movedKeys(), "spawn", "initialized", "Player") {
		data.Delete(name)
	}
	settings, err := l.settingsOf(w)
	if err != nil {
		return err
	}
	intoLevel(data, genSettings, settings)
	sign(data)
	return l.writeLevel(root, data.Put("LevelName", w.Name))
}

// settingsOf puts the terrain in the place of the dimension that the world is like, which is where Paper looks for it. The other
// dimensions of the level are there too, because the game does not read settings without an overworld.
func (l *Level) settingsOf(w *port.NewWorld) (*nbt.Compound, error) {
	level, err := l.saved(overworld, genSettings)
	if err != nil {
		return nil, err
	}
	dims, _ := level.Compound("dimensions")
	dims = dims.Clone().Put(string(w.Kind), nbt.NewCompound().Put("type", string(w.Kind)).Put("generator", w.Generator))
	return nbt.NewCompound().Put("seed", w.Seed).PutBool("generate_structures", w.Structures).PutBool("bonus_chest", w.BonusChest).Put("dimensions", dims), nil
}

// own returns the settings that a world does not share with the level, nil when it has none yet.
func (l *Level) own(dim key.Key) (*nbt.Compound, error) {
	if l.layout.old {
		return l.levels[l.layout.root(dim)], nil
	}
	return l.savedOverrides(dim)
}

func (l *Level) stateOf(w *port.NewWorld, at place) (s port.WorldState, err error) {
	data, err := l.own(w.Key)
	if err != nil {
		return s, err
	}
	begun, known := data.Bool("initialized")
	s.Begun = begun || !known && filesys.Exists(filepath.Join(at.folder, "region"))
	s.Spawn, s.SpawnRot = spawnIn(data)
	if !known {
		if s.Difficulty, s.Hardcore = w.Difficulty, w.Hardcore; s.Hardcore {
			s.Difficulty = hard
		}
		return s, l.putState(w.Key, s)
	}
	s.Difficulty, s.Hardcore, s.Locked = l.difficultyIn(data)
	return s, nil
}

func spawnIn(data *nbt.Compound) (at geom.BlockPos, look geom.Rot) {
	spawn, ok := data.Compound("spawn")
	if !ok {
		return at, look
	}
	pos, _ := spawn.Get("pos")
	if p, _ := pos.([]int32); len(p) == 3 {
		at = geom.BlockPos{X: p[0], Y: p[1], Z: p[2]}
	}
	yaw, _ := spawn.Float64("yaw")
	pitch, _ := spawn.Float64("pitch")
	return at, geom.Rot{Yaw: float32(yaw), Pitch: float32(pitch)}
}

// difficultyIn is always hard in a hardcore world, whatever another program has written.
func (l *Level) difficultyIn(data *nbt.Compound) (difficulty uint8, hardcore, locked bool) {
	if l.layout.old {
		n, _ := data.Int32("Difficulty")
		difficulty = uint8(min(max(n, 0), int32(len(difficulties)-1)))
		hardcore, _ = data.Bool("hardcore")
		locked, _ = data.Bool("DifficultyLocked")
	} else {
		settings, _ := data.Compound("difficulty_settings")
		name, _ := settings.String("difficulty")
		difficulty = uint8(max(slices.Index(difficulties, name), 0))
		hardcore, _ = settings.Bool("hardcore")
		locked, _ = settings.Bool("locked")
	}
	if hardcore {
		difficulty = hard
	}
	return difficulty, hardcore, locked
}

func (l *Level) PutWorld(d *world.Dimension, s port.WorldState) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	_, added := l.layout.added.of(d.Key)
	if _, known := l.ids.id(d.Key); !l.open || !added && !(known && l.layout.paper) {
		return ErrClosed
	}
	if int(s.Difficulty) >= len(difficulties) {
		return fmt.Errorf("save world %s: unknown difficulty %d", d.Key, s.Difficulty)
	}
	err := l.settle(d.Key)
	if err == nil {
		err = l.putState(d.Key, s)
	}
	if err != nil {
		return fmt.Errorf("save world %s: %w", d.Key, err)
	}
	return nil
}

func (l *Level) putState(dim key.Key, s port.WorldState) error {
	data, err := l.own(dim)
	if err != nil {
		return err
	}
	if data = data.Clone(); data == nil {
		kind, _ := l.levels[l.o.Dir].Int32("GameType")
		data = nbt.NewCompound().Put("game_type", kind).Put("game_time", int64(0))
	}
	spawn, ok := data.Compound("spawn")
	if !ok {
		spawn = nbt.NewCompound()
		data.Put("spawn", spawn)
	}
	info := &port.LevelInfo{Spawn: s.Spawn, SpawnRot: s.SpawnRot, Difficulty: s.Difficulty, Hardcore: s.Hardcore, Locked: s.Locked}
	putSpawn(spawn, info)
	data.PutBool("initialized", s.Begun)
	if l.layout.old {
		spawn.Put("dimension", string(dim))
		return l.writeLevel(l.layout.root(dim), data.Put("Difficulty", int8(s.Difficulty)).PutBool("hardcore", s.Hardcore).PutBool("DifficultyLocked", s.Locked))
	}
	putDifficulty(data, info)
	return l.putSaved(dim, overrides, data)
}

func (l *Level) DropWorld(d *world.Dimension) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, ok := l.ids.id(d.Key); !ok || d.Key == overworld {
		return ErrClosed
	}
	err := l.settle(d.Key)
	l.closeWorld(d.Key, place{l.layout.root(d.Key), l.layout.folder(d.Key)})
	return err
}

// WorldFolder returns what plugins may delete to get rid of a world.
func (l *Level) WorldFolder(d *world.Dimension) string {
	if root := l.layout.root(d.Key); l.layout.old && (root != l.o.Dir || d.Key == overworld) {
		return root
	}
	return l.layout.folder(d.Key)
}

func (l *Level) closeWorld(dim key.Key, at place) {
	l.drafts.forget(func(d draft) bool { return d.dim == dim })
	l.layout.added.remove(dim)
	l.ids.remove(dim)
	if at.root == l.o.Dir {
		return
	}
	delete(l.levels, at.root)
	l.locks = slices.DeleteFunc(l.locks, func(f *lockedFile) bool {
		if filepath.Dir(f.Name()) != at.root {
			return false
		}
		_ = f.Close()
		return true
	})
}
