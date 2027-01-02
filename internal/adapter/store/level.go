// Package store keeps everything of a server except its chunks: level.dat, saved data, players and the lists of players.
package store

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/filesys"
	"github.com/sirin-interact/gopher/internal/platform/log"
)

var ErrClosed = errors.New("the level is not open")

// VersionError means that the world belongs to another version.
type VersionError struct {
	Name       string // of the version that saved the world, may be empty
	Have, Want int32  // data versions
}

func (e *VersionError) Error() string {
	if e.Older() {
		return fmt.Sprintf("the world was saved by Minecraft %s (data version %d) and has to be upgraded to data version %d first", e.Name, e.Have, e.Want)
	}
	return fmt.Sprintf("the world was saved by Minecraft %s (data version %d), which is newer than data version %d of this server", e.Name, e.Have, e.Want)
}

// Older reports whether the world can be upgraded.
func (e *VersionError) Older() bool { return e.Have < e.Want }

const scarce = 64 << 20 // bytes

type Options struct {
	Dir  string // folder of the level
	Data *registry.Data
	// New is created when there is no world in Dir. Without it Open fails with fs.ErrNotExist.
	New *NewWorld
	// Difficulty is what the level gets each time it is opened, except for a hardcore one. Nil leaves it as it was saved.
	Difficulty *uint8
	// Dimensions are those of the datapacks, in the form of world_gen_settings. They count more than what the world says.
	Dimensions *nbt.Compound
	// Upgrader converts players of older versions, who cannot join otherwise.
	Upgrader port.Upgrader
	Links    Links
	Log      log.Logger
	// Scarce, when it is there, hears that a save found the disk almost full. Any goroutine.
	Scarce func()
	// Ending, when it is there, reports whether the server stops. Its last saves do not look at the disk.
	Ending func() bool
}

// Level implements port.LevelStore. Saved data has the names and form of 26.x also on 1.21.11, which keeps part of it in level.dat.
type Level struct {
	o       Options
	version int32

	// Whoever changes the level or its files holds saving from the beginning to the end. What is in memory belongs to mu, which is free while the
	// disk is at work: the tick reads saved data, and must not wait for a save beside it.
	saving sync.Mutex
	mu     sync.Mutex
	onWay  *draft // the file that is being written
	layout layout
	inUse  sync.RWMutex // held for reading while the file of a player is, so that Close waits
	open   bool         // changes with mu and inUse held, one of them is enough to read it
	locks  []*lockedFile
	levels map[string]*nbt.Compound // Data of level.dat by folder. Only 1.21.11 on Paper has more than one
	drafts drafts
	ids    worldIDs
	free   func(dir string) (bytes int64, err error)
	write  func(path, old string, content []byte) error // replaceFile
}

// worldIDs has a lock of its own, because players are saved while level.dat is.
type worldIDs struct {
	mu   sync.RWMutex
	byID map[[16]byte]key.Key
	ids  map[key.Key][16]byte
}

func (w *worldIDs) put(dim key.Key, id [16]byte) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.ids == nil {
		w.byID, w.ids = map[[16]byte]key.Key{}, map[key.Key][16]byte{}
	}
	w.byID[id], w.ids[dim] = dim, id
}

func (w *worldIDs) id(dim key.Key) ([16]byte, bool) {
	w.mu.RLock()
	defer w.mu.RUnlock()
	id, ok := w.ids[dim]
	return id, ok
}

func (w *worldIDs) dimension(id [16]byte) (key.Key, bool) {
	w.mu.RLock()
	defer w.mu.RUnlock()
	dim, ok := w.byID[id]
	return dim, ok
}

func (w *worldIDs) remove(dim key.Key) {
	w.mu.Lock()
	defer w.mu.Unlock()
	delete(w.byID, w.ids[dim])
	delete(w.ids, dim)
}

func (w *worldIDs) clear() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.byID, w.ids = nil, nil
}

var _ port.LevelStore = (*Level)(nil)

func NewLevel(o Options) *Level {
	o.Dir = filepath.Clean(o.Dir)
	return &Level{o: o, version: o.Data.Version.Data, layout: findLayout(o.Dir, o.Data.Version.Data), free: filesys.Free, write: replaceFile}
}

// Folder returns the folder of a dimension, in which region, entities and poi are.
func (l *Level) Folder(dim key.Key) string { return l.layout.folder(dim) }

func levelFile(dir string) string { return filepath.Join(dir, "level.dat") }

// HasLevel reports whether dir has a level.dat, or that of the save before.
func HasLevel(dir string) bool {
	return filesys.Exists(levelFile(dir)) || filesys.Exists(levelFile(dir)+"_old")
}

// change is for everybody who writes, and returns what to call at the end.
func (l *Level) change() (done func()) {
	l.saving.Lock()
	l.mu.Lock()
	return func() {
		l.mu.Unlock()
		l.saving.Unlock()
	}
}

func (l *Level) setOpen(open bool) {
	l.inUse.Lock()
	defer l.inUse.Unlock()
	l.open = open
}

// Open locks and reads the world, or creates it.
func (l *Level) Open(ctx context.Context) (*port.LevelInfo, error) {
	defer l.change()()
	if l.open {
		return nil, errors.New("the level is open already")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	info, err := l.start()
	if err != nil {
		l.unlock()
		return nil, fmt.Errorf("open world %s: %w", l.o.Dir, err)
	}
	l.setOpen(true)
	return info, nil
}

func (l *Level) start() (*port.LevelInfo, error) {
	created := HasLevel(l.o.Dir)
	if !created && l.o.New == nil {
		return nil, fs.ErrNotExist
	}
	if err := l.lock(l.o.Dir); err != nil {
		return nil, err
	}
	l.layout = findLayout(l.o.Dir, l.version)
	dropUnfinished(l.o.Dir, l.layout.players("data"), l.layout.players("stats"), l.layout.players("advancements"))
	dropUnfinishedBelow(filepath.Join(l.o.Dir, "data"))
	l.levels = map[string]*nbt.Compound{}
	l.ids.clear()
	if !created {
		if err := l.create(); err != nil {
			return nil, err
		}
	}
	main, err := l.readLevel(l.o.Dir)
	if err != nil {
		return nil, err
	}
	dims, seed, err := l.dimensions()
	if err != nil {
		return nil, err
	}
	if l.layout.old && l.o.Dimensions.Len() > 0 {
		if err := l.noteDimensions(dims); err != nil {
			return nil, err
		}
		main = l.levels[l.o.Dir]
	}
	for _, d := range dims {
		root := l.layout.root(d.Key)
		if l.levels[root] != nil {
			continue
		}
		if err := l.lock(root); err != nil {
			return nil, err
		}
		if _, err := l.readLevel(root); errors.Is(err, fs.ErrNotExist) {
			if err := l.writeLevel(root, main.Clone()); err != nil {
				return nil, err
			}
		} else if err != nil {
			return nil, err
		}
	}
	for _, d := range dims {
		dropUnfinishedWorld(l.layout.root(d.Key), l.layout.folder(d.Key))
		if _, err := l.worldID(d.Key); err != nil {
			return nil, err
		}
		if err := l.noteSettings(d.Key); err != nil {
			return nil, err
		}
	}
	if err := l.settleValues(dims); err != nil {
		return nil, err
	}
	return l.info(l.levels[l.o.Dir], dims, seed)
}

// noteSettings gives a dimension that a datapack has brought later the file with the settings of its land, without which Paper takes the
// world for one that it has to move.
func (l *Level) noteSettings(dim key.Key) error {
	if l.layout.old || !l.layout.paper || filesys.Exists(l.layout.own(dim, genSettings)) {
		return nil
	}
	settings, err := l.settings()
	if err != nil {
		return err
	}
	return l.putSaved(dim, genSettings, settings)
}

// noteDimensions writes those of the datapacks into level.dat, as Paper does up to 1.21.11. A conversion looks there for their folders.
func (l *Level) noteDimensions(open []*world.Dimension) error {
	settings, err := l.saved(overworld, genSettings)
	if err != nil {
		return err
	}
	dims, _ := settings.Compound("dimensions")
	for _, d := range open {
		if entry, ok := l.o.Dimensions.Compound(string(d.Key)); ok {
			dims.Put(string(d.Key), entry.Clone())
		}
	}
	return l.putSaved(overworld, genSettings, settings)
}

func (l *Level) lock(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := l.o.Links.check(dir); err != nil {
		return err
	}
	f, err := lockFolder(dir)
	if err != nil {
		return err
	}
	l.locks = append(l.locks, f)
	return nil
}

func (l *Level) unlock() {
	for _, f := range l.locks {
		_ = f.Close()
	}
	l.locks = nil
}

func (l *Level) readLevel(dir string) (*nbt.Compound, error) {
	root, err := readOrRestore(levelFile(dir), "Data", l.o.Log)
	if err != nil {
		return nil, err
	}
	data, _ := root.Compound("Data")
	if v, _ := data.Int32("DataVersion"); v != l.version {
		saved, _ := data.Compound("Version")
		name, _ := saved.String("Name")
		return nil, &VersionError{Name: name, Have: v, Want: l.version}
	}
	l.levels[dir] = data
	return data, nil
}

func (l *Level) writeLevel(dir string, data *nbt.Compound) error {
	if fight := movedData["minecraft:ender_dragon_fight"].inside; l.layout.old && !data.Has(fight) {
		data.Put(fight, noFight.Clone())
	}
	name := levelFile(dir)
	if err := l.putNBT(name, name+"_old", nbt.NewCompound().Put("Data", data)); err != nil {
		return err
	}
	l.levels[dir] = data
	return nil
}

func (l *Level) dimensions() (dims []*world.Dimension, seed int64, err error) {
	settings, err := l.settings()
	if err != nil {
		return nil, 0, err
	}
	seed, ok := settings.Int64("seed")
	entries, _ := settings.Compound("dimensions")
	if !ok || entries == nil {
		return nil, 0, errors.New("the seed and the dimensions of the world are missing")
	}
	for name, v := range entries.All() {
		if !HasFolder(key.Key(name)) {
			l.o.Log.Errorf("The dimension %q stays closed, because its files would not be in a folder of their own", name)
			continue
		}
		entry, _ := v.(*nbt.Compound)
		d, err := l.dimension(key.Key(name), entry)
		if err != nil && key.Key(name) == overworld {
			return nil, 0, err
		}
		if err != nil {
			l.o.Log.Errorf("%s stays closed, and its files are as they were: %v", l.layout.folder(key.Key(name)), err)
			continue
		}
		dims = append(dims, d)
	}
	rank := func(d *world.Dimension) string {
		if i := slices.Index([]key.Key{overworld, nether, end}, d.Key); i >= 0 {
			return string(rune('0' + i))
		}
		return string(d.Key)
	}
	slices.SortFunc(dims, func(a, b *world.Dimension) int {
		if rank(a) < rank(b) {
			return -1
		}
		return 1
	})
	if len(dims) == 0 || dims[0].Key != overworld {
		return nil, 0, errors.New("the world has no overworld")
	}
	return dims, seed, nil
}

func (l *Level) dimension(name key.Key, entry *nbt.Compound) (*world.Dimension, error) {
	typeName, ok := entry.String("type")
	types := l.o.Data.Reg["minecraft:dimension_type"]
	id := types.ID(key.Key(typeName))
	if !ok || id == registry.None || int(id) >= len(types.Values) || types.Values[id] == nil {
		return nil, fmt.Errorf("dimension %s has the unknown type %q", name, typeName)
	}
	t := types.Values[id]
	minY, _ := t.Int32("min_y")
	height, _ := t.Int32("height")
	sky, _ := t.Bool("has_skylight")
	scale, _ := t.Float64("coordinate_scale")
	logical, _ := t.Int32("logical_height")
	if height < 16 || height%16 != 0 || minY%16 != 0 {
		return nil, fmt.Errorf("dimension type %s has %d blocks from height %d on", typeName, height, minY)
	}
	if height/16 > world.MaxSections {
		return nil, fmt.Errorf("dimension type %s is %d blocks high, and this server has at most %d", typeName, height, world.MaxSections*16)
	}
	return &world.Dimension{Key: name, Type: id, MinY: minY, Sections: height / 16, SkyLight: sky, Coord: scale, Logical: logical}, nil
}

var difficulties = []string{"peaceful", "easy", "normal", "hard"}

const hard = 3 // in difficulties

func (l *Level) info(main *nbt.Compound, dims []*world.Dimension, seed int64) (*port.LevelInfo, error) {
	i := &port.LevelInfo{Name: filepath.Base(l.o.Dir), Root: l.o.Dir, Seed: seed, Dimensions: dims, WorldIDs: map[key.Key][16]byte{}, Raw: main.Clone()}
	for _, d := range dims {
		i.WorldIDs[d.Key], _ = l.ids.id(d.Key)
	}
	source := main
	i.GameTime, _ = main.Int64("Time")
	if !l.layout.old && l.layout.paper {
		own, err := l.savedOverrides(overworld)
		if err != nil {
			return nil, err
		}
		if own != nil {
			source = own
			i.GameTime, _ = own.Int64("game_time")
		}
	}
	i.Spawn, i.SpawnRot = spawnIn(source)
	if i.Difficulty, i.Hardcore, i.Locked = l.difficultyIn(source); i.Hardcore {
		i.Difficulty = hard // whatever another program has written. A single world of a plugin has its own.
	}
	if now := l.o.Difficulty; now != nil && !i.Hardcore && *now != i.Difficulty {
		l.o.Log.Infof("The difficulty of the world is now %s, as the settings say, and no longer %s", difficulties[*now], difficulties[i.Difficulty])
		i.Difficulty = *now
	}
	return i, l.readApart(i)
}

// readApart reads what Paper keeps for each dimension of the level, too.
func (l *Level) readApart(i *port.LevelInfo) error {
	if !l.layout.paper {
		return nil
	}
	i.Apart = map[key.Key]port.WorldState{}
	for _, d := range i.Dimensions[1:] {
		data, err := l.own(d.Key)
		if err != nil {
			return err
		}
		difficulty, hardcore, locked := l.difficultyIn(data)
		s := port.WorldState{Difficulty: i.Difficulty, Hardcore: hardcore, Locked: i.Locked}
		s.Begun, _ = data.Bool("initialized")
		if s.Spawn, s.SpawnRot = spawnIn(data); s.Spawn == (geom.BlockPos{}) {
			s.Begun = false // the first versions of Gopher said so, and Paper then chooses none
		}
		if data.Has("Difficulty") || data.Has("difficulty_settings") {
			if s.Difficulty, s.Locked = difficulty, locked; l.o.Difficulty != nil {
				s.Difficulty = i.Difficulty
			}
		}
		i.Apart[d.Key] = s
	}
	return nil
}

// noteSpace warns since 26.1, as the game does whenever it saves and does not stop.
func (l *Level) noteSpace() {
	if l.version < NewFolders || l.o.Ending != nil && l.o.Ending() {
		return
	}
	if free, err := l.free(l.o.Dir); err == nil && free < scarce {
		l.o.Log.Warnf("Low disk space! Might not be able to save the world.")
		if l.o.Scarce != nil {
			l.o.Scarce()
		}
	}
}

// Save writes level.dat. The caller sets "initialized" in info.Raw once the spawn of a new world is chosen. Others get their turn between two
// files, and worlds that were dropped meanwhile are left out. One that cannot be written does not stop the others.
func (l *Level) Save(info *port.LevelInfo) error {
	if int(info.Difficulty) >= len(difficulties) {
		return fmt.Errorf("save world %s: unknown difficulty %d", l.o.Dir, info.Difficulty)
	}
	l.noteSpace()
	errs := []error{l.settleAll()}
	others, err := l.saveLevel(info)
	if errors.Is(err, ErrClosed) {
		return err
	}
	errs = append(errs, err)
	for _, dir := range others {
		errs = append(errs, l.saveRoot(dir, info))
	}
	if !l.layout.old && l.layout.paper {
		for _, d := range info.Dimensions {
			errs = append(errs, l.saveTime(d.Key, info))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("save world %s: %w", l.o.Dir, err)
	}
	return nil
}

// saveLevel writes the level.dat of the level and returns the folders of those that other worlds have.
func (l *Level) saveLevel(info *port.LevelInfo) (others []string, err error) {
	defer l.change()()
	if !l.open {
		return nil, ErrClosed
	}
	data := info.Raw.Clone()
	if data == nil {
		data = nbt.NewCompound()
	}
	if l.layout.old {
		current := l.levels[l.o.Dir]
		for _, name := range movedKeys() {
			data.Delete(name)
			if v, ok := current.Get(name); ok {
				data.Put(name, v)
			}
		}
	}
	l.describe(data, info)
	for dir := range l.levels {
		if dir != l.o.Dir {
			others = append(others, dir)
		}
	}
	return others, l.writeLevel(l.o.Dir, data)
}

// saveRoot writes the level.dat of another world of Paper, which has rules, weather and a spawn of its own.
func (l *Level) saveRoot(dir string, info *port.LevelInfo) error {
	defer l.change()()
	if !l.open {
		return ErrClosed
	}
	data := l.levels[dir].Clone()
	if data == nil {
		return nil
	}
	return l.writeLevel(dir, data.Put("Time", info.GameTime).Put("LastPlayed", time.Now().UnixMilli()))
}

// saveTime is saveOverrides for a world that may be gone.
func (l *Level) saveTime(dim key.Key, info *port.LevelInfo) error {
	defer l.change()()
	if !l.open {
		return ErrClosed
	}
	if _, ok := l.ids.id(dim); !ok {
		return nil
	}
	if err := l.settle(dim); err != nil {
		return err
	}
	return l.saveOverrides(dim, info)
}

func (l *Level) describe(data *nbt.Compound, info *port.LevelInfo) {
	v := l.o.Data.Version
	data.Put("DataVersion", v.Data)
	data.Put("Version", nbt.NewCompound().Put("Id", v.Data).Put("Name", v.Name).Put("Series", "main").PutBool("Snapshot", false))
	data.Put("Time", info.GameTime).Put("LastPlayed", time.Now().UnixMilli())
	spawn, _ := data.Compound("spawn")
	if spawn == nil {
		spawn = nbt.NewCompound().Put("dimension", string(overworld))
		data.Put("spawn", spawn)
	}
	putSpawn(spawn, info)
	if l.layout.old {
		data.Put("Difficulty", int8(info.Difficulty)).PutBool("hardcore", info.Hardcore).PutBool("DifficultyLocked", info.Locked)
		return
	}
	putDifficulty(data, info)
}

// under returns the compound with a name, which it makes if need be.
func under(c *nbt.Compound, name string) *nbt.Compound {
	inner, ok := c.Compound(name)
	if !ok {
		inner = nbt.NewCompound()
		c.Put(name, inner)
	}
	return inner
}

func putSpawn(spawn *nbt.Compound, info *port.LevelInfo) {
	spawn.Put("pos", []int32{info.Spawn.X, info.Spawn.Y, info.Spawn.Z})
	spawn.Put("yaw", info.SpawnRot.Yaw).Put("pitch", info.SpawnRot.Pitch)
}

func putDifficulty(data *nbt.Compound, info *port.LevelInfo) {
	settings, _ := data.Compound("difficulty_settings")
	if settings == nil {
		settings = nbt.NewCompound()
		data.Put("difficulty_settings", settings)
	}
	settings.Put("difficulty", difficulties[info.Difficulty]).PutBool("hardcore", info.Hardcore).PutBool("locked", info.Locked)
}

// savedOverrides returns nil for a damaged file, because level.dat has the same.
func (l *Level) savedOverrides(dim key.Key) (*nbt.Compound, error) {
	data, err := l.saved(dim, overrides)
	if errors.Is(err, ErrCorrupted) {
		l.o.Log.Warnf("Using level.dat instead of the settings of %s: %v", dim, err)
		return nil, nil
	}
	return data, err
}

// saveOverrides writes what Paper keeps for each world. Only the overworld follows the level in all of it.
func (l *Level) saveOverrides(dim key.Key, info *port.LevelInfo) error {
	data, err := l.savedOverrides(dim)
	if err != nil {
		return err
	}
	fresh := data == nil
	if fresh {
		kind, _ := info.Raw.Int32("GameType")
		data = nbt.NewCompound().Put("game_type", kind)
	}
	initialized, _ := info.Raw.Bool("initialized")
	data.Put("game_time", info.GameTime)
	if dim == overworld || fresh { // the others know it themselves
		data.PutBool("initialized", initialized && dim == overworld)
	}
	if fresh || dim == overworld {
		spawn, _ := data.Compound("spawn")
		if spawn == nil {
			spawn = nbt.NewCompound()
			data.Put("spawn", spawn)
		}
		putSpawn(spawn, info)
		putDifficulty(data, info)
	}
	return l.putSaved(dim, overrides, data)
}

func dimensionKey(d *world.Dimension) key.Key {
	if d == nil {
		return overworld
	}
	return d.Key
}

// Saved returns data such as minecraft:game_rules, nil when there is none. No dimension means the overworld.
func (l *Level) Saved(d *world.Dimension, name key.Key) (*nbt.Compound, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.open {
		return nil, ErrClosed
	}
	if name == genSettings && dimensionKey(d) == overworld {
		return l.settings()
	}
	data, err := l.saved(dimensionKey(d), name)
	if errors.Is(err, ErrCorrupted) && !vital(name) {
		l.o.Log.Errorf("The server goes on without this, and a copy of the file is next to it: %v", err)
		return nil, nil
	}
	return data, err
}

// vital data has to be repaired, because new land and maps would spoil the old ones without it.
func vital(name key.Key) bool {
	return name == genSettings || strings.HasPrefix(string(name), "minecraft:maps/") || strings.HasSuffix(string(name), ":command_storage")
}

// settings returns those of the level together with what the datapacks say about its dimensions.
func (l *Level) settings() (*nbt.Compound, error) {
	settings, err := l.saved(overworld, genSettings)
	dims, ok := settings.Compound("dimensions")
	if err != nil || !ok || l.o.Dimensions.Len() == 0 {
		return settings, err
	}
	dims = dims.Clone()
	for name, entry := range l.o.Dimensions.All() {
		dims.Put(name, nbt.Clone(entry))
	}
	return settings.Clone().Put("dimensions", dims), nil
}

func (l *Level) saved(dim, name key.Key) (*nbt.Compound, error) {
	if l.layout.old {
		if _, ok := movedData[name]; ok {
			return fromLevel(l.levelOf(dim, name), name), nil
		}
	}
	path, other := l.layout.file(dim, name)
	root, err := l.readNBT(path, "data")
	if errors.Is(err, fs.ErrNotExist) && other != "" {
		root, err = readNBT(other, "data")
	}
	if errors.Is(err, fs.ErrNotExist) {
		if l.layout.old && name == border {
			return l.oldBorder(dim), nil
		}
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("saved data %s: %w", name, err)
	}
	data, _ := root.Compound("data")
	return data, nil
}

// PutSaved stores data under a name and returns when it is on the device.
func (l *Level) PutSaved(d *world.Dimension, name key.Key, data *nbt.Compound) error {
	defer l.change()()
	if !l.open {
		return ErrClosed
	}
	if err := l.settle(dimensionKey(d)); err != nil {
		return err
	}
	return l.putSaved(dimensionKey(d), name, data)
}

func (l *Level) putSaved(dim, name key.Key, data *nbt.Compound) error {
	var err error
	if _, ok := movedData[name]; ok && l.layout.old {
		dir := l.layout.level(dim, name)
		level := l.levels[dir].Clone()
		if level == nil {
			return fmt.Errorf("saved data %s: dimension %s has no world", name, dim)
		}
		if l.sharesValues(dim, name) {
			intoLevel(under(under(level, valuesOfOthers), string(dim)), name, data)
		} else {
			intoLevel(level, name, data)
		}
		err = l.writeLevel(dir, level)
	} else {
		path, _ := l.layout.file(dim, name)
		err = l.putNBT(path, "", nbt.NewCompound().Put("DataVersion", l.version).Put("data", data))
		if err == nil && l.layout.old && name == border {
			err = l.dropOldBorder(dim)
		}
	}
	if err != nil {
		return fmt.Errorf("saved data %s: %w", name, err)
	}
	return nil
}

// IDOf returns the id of an open dimension.
func (l *Level) IDOf(dim key.Key) ([16]byte, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if id, ok := l.ids.id(dim); ok {
		return id, nil
	}
	return [16]byte{}, ErrClosed
}

// WorldID returns the id that plugins know a dimension by. A dimension that is new gets one.
func (l *Level) WorldID(dim key.Key) ([16]byte, error) {
	defer l.change()()
	if !l.open {
		return [16]byte{}, ErrClosed
	}
	return l.worldID(dim)
}

func (l *Level) worldID(dim key.Key) ([16]byte, error) {
	if id, ok := l.ids.id(dim); ok {
		return id, nil
	}
	id, stored, err := l.findID(dim)
	if other, taken := l.ids.dimension(id); taken && err == nil { // its folder is a copy
		l.o.Log.Infof("%s gets an id of its own, because it has that of %s", dim, other)
		id, stored = NewID(), false
	}
	switch {
	case err != nil || stored:
	case l.layout.old:
		err = l.put(l.layout.uid(dim), "", id[:])
	default:
		err = l.putSaved(dim, metadata, nbt.NewCompound().Put("uuid", entity.UUID(id).Ints()))
	}
	if err != nil {
		return id, fmt.Errorf("id of %s: %w", dim, err)
	}
	l.ids.put(dim, id)
	return id, nil
}

func (l *Level) findID(dim key.Key) (id [16]byte, stored bool, err error) {
	if !l.layout.old {
		data, err := l.saved(dim, metadata)
		if err != nil {
			return id, false, err
		}
		v, _ := data.Get("uuid")
		if words, _ := v.([]int32); len(words) == 4 {
			id, _ := entity.ReadUUID(words)
			return id, true, nil
		}
	}
	b, err := filesys.Read(l.layout.uid(dim))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return id, false, err
	}
	if len(b) == len(id) {
		return [16]byte(b), l.layout.old, nil
	}
	return NewID(), false, nil
}

// NewID makes an id for a world.
func NewID() (id [16]byte) {
	_, _ = rand.Read(id[:]) // never fails
	id[6], id[8] = id[6]&0x0F|0x40, id[8]&0x3F|0x80
	return id
}

// Close gives the world free for other processes. Players cannot be loaded or saved from then on.
func (l *Level) Close() error {
	err := l.settleAll()
	defer l.change()()
	l.setOpen(false)
	l.drafts.set(nil)
	l.unlock()
	return err
}
