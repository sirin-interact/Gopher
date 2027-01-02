package game

import (
	"bytes"
	"cmp"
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
	"github.com/sirin-interact/gopher/internal/domain/registry"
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
	traderData   = key.Key("minecraft:wandering_trader")
	borderData   = key.Key("minecraft:world_border")
	ticketData   = key.Key("minecraft:chunk_tickets")
	valuesData   = key.Key("paper:persistent_data_container")
	spawnData    = key.Key("gopher:world_spawn")
	spawnView    = 1 // chunks around the spawn that stay loaded, so that nobody has to wait for them
	flatSeaLevel = -63

	// among background jobs, where loading chunks has 10
	saveUrgency   = 1
	finishUrgency = 15
	waitUrgency   = 20 // the tick goroutine waits for it
)

// levels is the level store with the state of the worlds that no other part keeps: rules, clocks, weather and borders.
type levels struct {
	port.LevelStore
	game *Game
	info *port.LevelInfo
	seq  uint64
	off  bool // no saves between ticks

	first *world.Dimension

	saving  sync.Mutex // held while a snapshot is written, which may take long. It comes before mu
	written uint64
	maps    map[key.Key]uint64 // editions in the files

	mu      sync.Mutex           // held while a file is written that belongs to one world
	stored  map[storedKey][]byte // what the files hold
	compare []byte               // scratch under mu, never shared with stored or a pending write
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
	structures := wanted || !known
	bonus, _ := settings.Bool("bonus_chest")
	for _, d := range info.Dimensions {
		entry, _ := generators.Compound(string(d.Key))
		generator, _ := entry.Compound("generator")
		name := WorldName(info.Name, d.Key)
		l := &land{dim: d, name: name, kind: d.Key, settings: g.opt.World(d.Key, name), seed: info.Seed, generator: generator, structures: structures, bonusChest: bonus}
		if state, ok := info.Apart[d.Key]; ok {
			l.apart = &state
		}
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
	for _, l := range g.lands {
		if l.dim.Key == s.spawnDimension() {
			l.begins = nil // what the level says counts
		}
	}
	g.beginDebug()
	if g.packs != nil {
		g.packs.begin()
	}
	return info, nil
}

// spawnDimension is where the level says that players begin, also when that dimension is closed.
func (s *levels) spawnDimension() key.Key { return cmp.Or(chunks.SpawnDimension(s.info), overworld) }

func generatorOf(settings *nbt.Compound) (kind string, own any) {
	kind, _ = settings.String("type")
	own, _ = settings.Get("settings")
	return kind, own
}

// generator returns what makes new chunks of a dimension. Only layers are made here, everything else needs the code of the game.
func (s *levels) generator(d *world.Dimension) (port.Generator, error) {
	l := s.game.landOf(d)
	kind, settings := generatorOf(l.generator)
	if layers, ok := settings.(*nbt.Compound); ok && kind == "minecraft:flat" {
		if f, err := chunks.ReadFlat(s.game.data, layers); err == nil && !(l.structures && f.Structures()) {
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
	if kind == debugLand { // it has none, and clients are told that of usual land
		name = map[key.Key]string{overworld: "minecraft:overworld", theNether: "minecraft:nether", theEnd: "minecraft:end"}[l.dim.Key]
	}
	return g.seas.of(name, g.readSea)
}

// seas are the levels of the sea by the name of the noise settings, whose files are long. Any goroutine may ask.
type seas struct {
	mu    sync.Mutex
	known map[string]int32
}

func (s *seas) of(name string, read func(string) int32) int32 {
	s.mu.Lock()
	defer s.mu.Unlock()
	level, ok := s.known[name]
	if !ok {
		level = read(name)
		if s.known == nil {
			s.known = map[string]int32{}
		}
		s.known[name] = level
	}
	return level
}

func (s *seas) forget() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.known = nil
}

func (g *Game) readSea(name string) int32 {
	file, _ := g.data.File(registry.PathOf("worldgen/noise_settings", key.Key(name), ".json"))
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
	dim     *world.Dimension
	name    key.Key
	body    *nbt.Compound
	encoded []byte // from changed, kept only after PutSaved succeeds
}

func (d savedData) key() storedKey { return storedKey{d.dim.Key, d.name} }

func (t *snapshot) add(d *world.Dimension, name key.Key, body *nbt.Compound) {
	t.data = append(t.data, savedData{dim: d, name: name, body: body})
}

func (s *levels) take() *snapshot {
	s.seq++
	t := &snapshot{seq: s.seq, info: *s.info, states: map[*world.Dimension]port.WorldState{}}
	t.info.Raw = s.info.Raw.Clone()
	t.maps = s.game.atlas.Unsaved()
	clocks := s.game.clockNames()
	t.add(s.game.main().dim, boardData, s.game.boards.Main().Save(!s.game.opt.NoEmptyTeams))
	for name, body := range s.game.commands.Files() {
		t.add(s.game.main().dim, name, body)
	}
	// Vanilla has one file for all dimensions where Paper has several. The overworld comes last, so that it counts there.
	for _, l := range slices.Backward(slices.Collect(s.game.all())) {
		s.takeWorld(t, l, clocks)
	}
	return t
}

func (s *levels) takeWorld(t *snapshot, l *land, clocks []key.Key) {
	t.add(l.dim, rulesData, l.saveRules(s.game.data))
	t.add(l.dim, clocksData, l.saveClocks(clocks))
	t.add(l.dim, borderData, l.saveBorder())
	if l.sky.open {
		t.add(l.dim, weatherData, l.sky.save())
	}
	if l.level != nil {
		if tickets := s.game.chunks.SaveForced(l.level); tickets != nil {
			t.add(l.dim, ticketData, tickets)
		}
		if next := s.game.entities.SaveTrader(l.level); next != nil {
			t.add(l.dim, traderData, next)
		}
	}
	if state := l.state(); state != nil {
		t.states[l.dim] = *state
	}
	if l.values != nil {
		t.add(l.dim, valuesData, l.values.Clone())
	}
	if b := l.begins; b != nil {
		t.add(l.dim, spawnData, b.save())
	}
	for _, f := range s.game.encounters.Files(l.level) {
		t.add(l.dim, f.Name, f.Body)
	}
}

// changed leaves out what the files hold already. Dimensions may share a file, so all of them are written when one has changed.
func (s *levels) changed(data []savedData) (list []savedData) {
	const keep = 64 << 10 // do not keep an unusually large file as scratch
	fresh := map[key.Key]bool{}
	for i, d := range data {
		old := s.stored[d.key()]
		raw := nbt.Encode(s.compare[:0], "", d.body)
		if cap(raw) <= keep {
			s.compare = raw[:0]
		}
		if bytes.Equal(old, raw) {
			data[i].encoded = old // another dimension may make this one write too
			continue
		}
		fresh[d.name] = true
		if cap(raw) <= keep {
			raw = bytes.Clone(raw) // the next comparison reuses the buffer
		}
		data[i].encoded = raw
	}
	for i, d := range data {
		if fresh[d.name] {
			list = append(list, d)
		}
		data[i].encoded = nil
	}
	return list
}

// write may run on any goroutine. A snapshot never replaces a newer one.
func (s *levels) write(t *snapshot) error { return s.writeBeside(t, func() {}) }

// writeBeside calls pause between two files, so that more urgent jobs can go first. None of those may write a snapshot.
func (s *levels) writeBeside(t *snapshot, pause func()) error {
	s.saving.Lock()
	defer s.saving.Unlock()
	if s.closed {
		return nil
	}
	lost := s.writeMaps(t.maps, pause)
	if t.seq <= s.written {
		return lost
	}
	var errs []error
	for d, state := range t.states {
		pause()
		errs = append(errs, s.alone(d, func() error { return s.putState(d, state) }))
	}
	for _, d := range s.unsaved(t) {
		pause()
		errs = append(errs, s.alone(d.dim, func() error { return s.putData(d) }))
	}
	pause()
	t.info.Dimensions = s.present(t.info.Dimensions)
	if err := errors.Join(append(errs, s.LevelStore.Save(&t.info), lost)...); err != nil {
		return err
	}
	s.written = t.seq
	s.forgetDropped(t.seq)
	return nil
}

func (s *levels) unsaved(t *snapshot) []savedData {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.changed(slices.DeleteFunc(t.data, func(d savedData) bool { return s.isDropped(d.dim) }))
}

func (s *levels) present(dims []*world.Dimension) []*world.Dimension {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.DeleteFunc(slices.Clone(dims), s.isDropped)
}

func (s *levels) forgetDropped(seq uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	maps.DeleteFunc(s.dropped, func(_ *world.Dimension, last uint64) bool { return last <= seq })
}

// alone writes a file of a world that is still there. The world cannot go meanwhile.
func (s *levels) alone(d *world.Dimension, put func() error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.isDropped(d) {
		return nil
	}
	return put()
}

func (s *levels) putData(d savedData) error {
	delete(s.stored, d.key())
	if err := s.PutSaved(d.dim, d.name, d.body); err != nil {
		return err
	}
	if s.stored == nil {
		s.stored = map[storedKey][]byte{}
	}
	s.stored[d.key()] = d.encoded
	return nil
}

// writeMaps also writes those of an old snapshot, because a newer one leaves out what is on its way.
func (s *levels) writeMaps(list []cartography.Unsaved, pause func()) error {
	var errs []error
	for _, m := range list {
		if m.Edition > s.maps[m.Name] {
			pause()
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

func (s *levels) putState(d *world.Dimension, state port.WorldState) error {
	store, ok := s.LevelStore.(port.WorldStore)
	if known, written := s.states[d]; !ok || written && known == state {
		return nil
	}
	if err := store.PutWorld(d, state); err != nil {
		return err
	}
	if s.states == nil {
		s.states = map[*world.Dimension]port.WorldState{}
	}
	s.states[d] = state
	return nil
}

// Save is called while the tick goroutine waits, or by it.
func (s *levels) Save(*port.LevelInfo) error { return s.write(s.take()) }

func (s *levels) Close() error {
	s.saving.Lock()
	defer s.saving.Unlock()
	s.closed = true
	return s.LevelStore.Close()
}

// saveLater writes the present state in the background and calls done from there.
func (s *levels) saveLater(done func(error)) {
	t := s.take()
	s.game.opt.Background.Go(context.Background(), saveUrgency, func(_ context.Context, pause func()) { done(s.writeBeside(t, pause)) })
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

// Save comes when the server stops, before and after the plugins do.
func (w worlds) Save(done func(error)) {
	w.game.entities.Part()
	w.Service.Save(done)
}

func (w worlds) Open(ctx context.Context, info *port.LevelInfo) error {
	begun, known := info.Raw.Bool("initialized")
	if err := w.Service.Open(ctx, info); err != nil {
		return err
	}
	g := w.game
	place := g.spawnLand()
	at, _ := g.spawnIn(place)
	g.spawn = g.chunks.Ticket(place.level, at.Chunk(), spawnView, -1)
	for l := range g.all() {
		g.recallHaven(l)
	}
	if known && !begun {
		if g.opt.BonusChest {
			g.putBonusChest(g.main().level, info.Spawn)
		}
		g.levels.saveLater(g.levels.complain)
	}
	g.freezeDebug()
	return nil
}
