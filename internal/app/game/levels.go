package game

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/sirin-interact/gopher/internal/app/chunks"
	"github.com/sirin-interact/gopher/internal/app/play/cartography"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const (
	overworld = key.Key("minecraft:overworld")
	theNether = key.Key("minecraft:the_nether")
	theEnd    = key.Key("minecraft:the_end")

	genSettings  = key.Key("minecraft:world_gen_settings")
	rulesData    = key.Key("minecraft:game_rules")
	clocksData   = key.Key("minecraft:world_clocks")
	weatherData  = key.Key("minecraft:weather")
	borderData   = key.Key("minecraft:world_border")
	ticketData   = key.Key("minecraft:chunk_tickets")
	valuesData   = key.Key("paper:persistent_data_container")
	spawnView    = 1 // chunks around the spawn that stay loaded, so that nobody has to wait for them
	saveUrgency  = 1 // among background jobs
	flatSeaLevel = -63
)

// levels is the level store with the state of the worlds that no other part keeps: rules, clocks, weather and borders.
type levels struct {
	port.LevelStore
	game *Game
	info *port.LevelInfo
	seq  uint64
	off  bool // no saves between ticks

	structures bool // new chunks get villages and the like
	first      *world.Dimension

	mu      sync.Mutex // held while files are written
	written uint64
	stored  map[storedKey][]byte // what the files hold
	maps    map[key.Key]uint64   // editions in the files
	states  map[*world.Dimension]port.WorldState
	dropped map[*world.Dimension]uint64 // by the last snapshot that may still know them
	closed  bool
}

type storedKey struct{ dim, name key.Key }

// Open returns the level without the dimensions that stay closed.
func (s *levels) Open(ctx context.Context) (*port.LevelInfo, error) {
	info, err := s.LevelStore.Open(ctx)
	if err != nil {
		return nil, err
	}
	g := s.game
	info.Dimensions = slices.DeleteFunc(info.Dimensions, func(d *world.Dimension) bool {
		if store, ok := s.LevelStore.(port.WorldStore); ok && g.opt.Closed[d.Key] { // a plugin may open it as a world of its own
			err = errors.Join(err, store.DropWorld(d))
		}
		return g.opt.Closed[d.Key]
	})
	if err != nil {
		return nil, err
	}
	if len(info.Dimensions) == 0 || info.Dimensions[0].Key != overworld {
		return nil, errors.New("the level has no overworld")
	}
	main := info.Dimensions[0]
	s.first = main
	settings, err := s.Saved(main, genSettings)
	if err != nil {
		return nil, err
	}
	generators, _ := settings.Compound("dimensions")
	wanted, known := settings.Bool("generate_structures")
	s.structures = wanted || !known
	for _, d := range info.Dimensions {
		entry, _ := generators.Compound(string(d.Key))
		generator, _ := entry.Compound("generator")
		name := WorldName(info.Name, d.Key)
		l := &land{dim: d, name: name, kind: d.Key, settings: g.opt.World(d.Key, name), seed: info.Seed, generator: generator}
		if err := l.load(s, g); err != nil {
			return nil, err
		}
		g.lands = append(g.lands, l)
	}
	saved, err := s.Saved(main, boardData)
	if err != nil {
		return nil, err
	}
	g.loadBoard(saved)
	if saved, err = s.Saved(main, cartography.LastNumber); err != nil {
		return nil, err
	}
	g.atlas.Open(saved)
	g.templates.open()
	s.info = info
	if g.packs != nil {
		g.packs.begin()
	}
	return info, nil
}

func generatorOf(settings *nbt.Compound) (kind string, own any) {
	kind, _ = settings.String("type")
	own, _ = settings.Get("settings")
	return kind, own
}

// generator returns what makes new chunks of a dimension. Only layers are made here, everything else needs the code of the game.
func (s *levels) generator(d *world.Dimension) (port.Generator, error) {
	kind, settings := generatorOf(s.game.landOf(d).generator)
	if layers, ok := settings.(*nbt.Compound); ok && kind == "minecraft:flat" {
		if f, err := chunks.ReadFlat(s.game.data, layers); err == nil && !(s.structures && f.Structures()) {
			return f, nil
		}
	}
	if s.game.opt.Terrain == nil {
		return nil, fmt.Errorf("terrain of the type %q needs Minecraft's own generator", strings.TrimPrefix(kind, "minecraft:"))
	}
	return s.game.opt.Terrain, nil
}

// seaLevel is what clients of some versions draw the horizon with.
func (g *Game) seaLevel(l *land) int32 {
	kind, settings := generatorOf(l.generator)
	name, _ := settings.(string)
	if kind == "minecraft:flat" {
		return flatSeaLevel
	}
	space, path, _ := strings.Cut(name, ":")
	file, _ := g.data.File("data/" + space + "/worldgen/noise_settings/" + path + ".json")
	var noise struct {
		Level int32 `json:"sea_level"`
	}
	if json.Unmarshal(file, &noise) != nil {
		return 0
	}
	return noise.Level
}

// snapshot is everything that Save writes, taken at one moment.
type snapshot struct {
	seq    uint64
	info   port.LevelInfo
	data   []savedData
	maps   []cartography.Unsaved
	states map[*world.Dimension]port.WorldState
}

type savedData struct {
	dim  *world.Dimension
	name key.Key
	body *nbt.Compound
}

func (s *levels) take() *snapshot {
	s.seq++
	t := &snapshot{seq: s.seq, info: *s.info, states: map[*world.Dimension]port.WorldState{}}
	t.info.Raw = s.info.Raw.Clone()
	t.maps = s.game.atlas.Unsaved()
	clocks := s.game.clockNames()
	t.data = append(t.data, savedData{s.game.main().dim, boardData, s.game.boards.Main().Save()})
	for name, body := range s.game.commands.Files() {
		t.data = append(t.data, savedData{s.game.main().dim, name, body})
	}
	// Vanilla has one file for all dimensions where Paper has several. The overworld comes last, so that it counts there.
	for _, l := range slices.Backward(slices.Collect(s.game.all())) {
		t.data = append(t.data, savedData{l.dim, rulesData, l.saveRules(s.game.data)}, savedData{l.dim, clocksData, l.saveClocks(clocks)}, savedData{l.dim, borderData, l.saveBorder()})
		if l.sky.open {
			t.data = append(t.data, savedData{l.dim, weatherData, l.sky.save()})
		}
		if l.level != nil {
			if tickets := s.game.chunks.SaveForced(l.level); tickets != nil {
				t.data = append(t.data, savedData{l.dim, ticketData, tickets})
			}
		}
		if l.own != nil {
			t.states[l.dim] = *l.own
		}
		if l.values != nil {
			t.data = append(t.data, savedData{l.dim, valuesData, l.values.Clone()})
		}
	}
	return t
}

// changed leaves out what the files hold already. Dimensions may share a file, so all of them are written when one has changed.
func (s *levels) changed(data []savedData) (list []savedData) {
	if s.stored == nil {
		s.stored = map[storedKey][]byte{}
	}
	fresh := map[key.Key]bool{}
	for _, d := range data {
		if !bytes.Equal(s.stored[storedKey{d.dim.Key, d.name}], nbt.Encode(nil, "", d.body)) {
			fresh[d.name] = true
		}
	}
	for _, d := range data {
		if fresh[d.name] {
			list = append(list, d)
		}
	}
	return list
}

// write may run on any goroutine. A snapshot never replaces a newer one.
func (s *levels) write(t *snapshot) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	lost := s.writeMaps(t.maps)
	if t.seq <= s.written {
		return lost
	}
	t.data = slices.DeleteFunc(t.data, func(d savedData) bool { return s.isDropped(d.dim) })
	t.info.Dimensions = slices.DeleteFunc(slices.Clone(t.info.Dimensions), func(d *world.Dimension) bool { return s.isDropped(d) })
	errs := s.writeStates(t.states)
	for _, d := range s.changed(t.data) {
		at := storedKey{d.dim.Key, d.name}
		delete(s.stored, at)
		if err := s.PutSaved(d.dim, d.name, d.body); err != nil {
			errs = append(errs, err)
			continue
		}
		s.stored[at] = nbt.Encode(nil, "", d.body)
	}
	if err := errors.Join(append(errs, s.LevelStore.Save(&t.info), lost)...); err != nil {
		return err
	}
	s.written = t.seq
	maps.DeleteFunc(s.dropped, func(_ *world.Dimension, last uint64) bool { return last <= t.seq })
	return nil
}

// writeMaps also writes those of an old snapshot, because a newer one leaves out what is on its way.
func (s *levels) writeMaps(list []cartography.Unsaved) error {
	var errs []error
	for _, m := range list {
		if m.Edition > s.maps[m.Name] {
			if err := s.PutSaved(s.first, m.Name, m.Body); err != nil {
				errs = append(errs, err)
				continue
			}
			if s.maps == nil {
				s.maps = map[key.Key]uint64{}
			}
			s.maps[m.Name] = m.Edition
		}
		s.game.opt.Engine.Post(m.Written)
	}
	return errors.Join(errs...)
}

func (s *levels) isDropped(d *world.Dimension) bool {
	_, ok := s.dropped[d]
	return ok
}

func (s *levels) writeStates(states map[*world.Dimension]port.WorldState) (errs []error) {
	store, ok := s.LevelStore.(port.WorldStore)
	if !ok {
		return nil
	}
	for d, state := range states {
		if s.isDropped(d) || s.states[d] == state {
			continue
		}
		if err := store.PutWorld(d, state); err != nil {
			errs = append(errs, err)
			continue
		}
		if s.states == nil {
			s.states = map[*world.Dimension]port.WorldState{}
		}
		s.states[d] = state
	}
	return errs
}

// Save is called while the tick goroutine waits, or by it.
func (s *levels) Save(*port.LevelInfo) error { return s.write(s.take()) }

func (s *levels) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	return s.LevelStore.Close()
}

// saveLater writes the present state in the background and calls done from there.
func (s *levels) saveLater(done func(error)) {
	t := s.take()
	s.game.opt.Background.Go(context.Background(), saveUrgency, func(context.Context, func()) { done(s.write(t)) })
}

func (s *levels) autosave(t *tick.Tick) {
	if s.off || s.game.opt.SaveEvery == 0 || t.Number%s.game.opt.SaveEvery != 0 {
		return
	}
	s.game.announceSave()
	s.saveLater(s.complain)
}

func (s *levels) complain(err error) {
	if err != nil {
		s.game.log.Errorf("The level data could not be saved: %v", err)
	}
}

// worlds is the chunk service that also keeps the spawn loaded and knows which worlds plugins make.
type worlds struct {
	*chunks.Service
	game *Game
}

// Announce also asks the new plugins for the generators that the settings name.
func (w worlds) Announce() {
	for l := range w.game.all() {
		if !l.named {
			continue
		}
		if err := w.game.levels.askForMaker(l); err != nil {
			w.game.log.Warnf("%s gets no new chunks: %v", l.name, err)
		}
	}
	w.Service.Announce()
}

func (w worlds) Open(ctx context.Context, info *port.LevelInfo) error {
	begun, known := info.Raw.Bool("initialized")
	if err := w.Service.Open(ctx, info); err != nil {
		return err
	}
	g := w.game
	g.spawn = g.chunks.Ticket(g.main().level, info.Spawn.Chunk(), spawnView, -1)
	if known && !begun {
		g.levels.saveLater(g.levels.complain)
	}
	return nil
}
