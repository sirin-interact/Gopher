package game

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/sirin-interact/gopher/internal/app/chunks"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const (
	overworld = key.Key("minecraft:overworld")
	theEnd    = key.Key("minecraft:the_end")

	genSettings  = key.Key("minecraft:world_gen_settings")
	rulesData    = key.Key("minecraft:game_rules")
	clocksData   = key.Key("minecraft:world_clocks")
	weatherData  = key.Key("minecraft:weather")
	borderData   = key.Key("minecraft:world_border")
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

	mu      sync.Mutex // held while files are written
	written uint64
	stored  map[storedKey][]byte // what the files hold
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
	info.Dimensions = slices.DeleteFunc(info.Dimensions, func(d *world.Dimension) bool { return g.opt.Closed[d.Key] })
	if len(info.Dimensions) == 0 || info.Dimensions[0].Key != overworld {
		return nil, errors.New("the level has no overworld")
	}
	main := info.Dimensions[0]
	settings, err := s.Saved(main, genSettings)
	if err != nil {
		return nil, err
	}
	generators, _ := settings.Compound("dimensions")
	for _, d := range info.Dimensions {
		entry, _ := generators.Compound(string(d.Key))
		generator, _ := entry.Compound("generator")
		l := &land{dim: d, generator: generator}
		if err := l.load(s, g); err != nil {
			return nil, err
		}
		g.lands = append(g.lands, l)
	}
	saved, err := s.Saved(main, clocksData)
	if err != nil {
		return nil, err
	}
	g.loadClocks(saved)
	if saved, err = s.Saved(main, boardData); err != nil {
		return nil, err
	}
	g.loadBoard(saved)
	info.Difficulty = g.opt.Difficulty
	s.info = info
	return info, nil
}

func generatorOf(settings *nbt.Compound) (kind string, own any) {
	kind, _ = settings.String("type")
	own, _ = settings.Get("settings")
	return kind, own
}

// generator returns what makes new chunks of a dimension.
func (s *levels) generator(d *world.Dimension) (port.Generator, error) {
	if err := s.game.opt.World(d.Key).Refusal; err != nil {
		return nil, err
	}
	kind, settings := generatorOf(s.game.landOf(d).generator)
	flat, ok := settings.(*nbt.Compound)
	if kind != "minecraft:flat" || !ok {
		return nil, fmt.Errorf("terrain of the type %q needs Minecraft's own generator, which Gopher cannot run yet", strings.TrimPrefix(kind, "minecraft:"))
	}
	f, err := chunks.ReadFlat(s.game.data, flat)
	if err != nil {
		return nil, err
	}
	if f.Structures() {
		s.game.log.Warnf("%s is made without the structures its settings ask for", d.Key)
	}
	return f, nil
}

// seaLevel is what clients of some versions draw the horizon with.
func (g *Game) seaLevel(l *land) int32 {
	kind, settings := generatorOf(l.generator)
	name, _ := settings.(string)
	if kind == "minecraft:flat" {
		return flatSeaLevel
	}
	space, path, _ := strings.Cut(name, ":")
	file, _ := g.data.Files("data/" + space + "/worldgen/noise_settings/" + path + ".json")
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
	seq  uint64
	info port.LevelInfo
	data []savedData
}

type savedData struct {
	dim  *world.Dimension
	name key.Key
	body *nbt.Compound
}

func (s *levels) take() *snapshot {
	s.seq++
	t := &snapshot{seq: s.seq, info: *s.info}
	t.info.Raw = s.info.Raw.Clone()
	clocks := s.game.saveClocks()
	t.data = append(t.data, savedData{s.game.main().dim, boardData, s.game.boards.Main().Save()})
	// Vanilla has one file for all dimensions where Paper has several. The overworld comes last, so that it counts there.
	for _, l := range slices.Backward(s.game.lands) {
		t.data = append(t.data, savedData{l.dim, rulesData, l.saveRules(s.game.data)}, savedData{l.dim, clocksData, clocks}, savedData{l.dim, borderData, l.saveBorder()})
		if l.sky.open {
			t.data = append(t.data, savedData{l.dim, weatherData, l.sky.save()})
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
	if s.closed || t.seq <= s.written {
		return nil
	}
	var errs []error
	for _, d := range s.changed(t.data) {
		at := storedKey{d.dim.Key, d.name}
		delete(s.stored, at)
		if err := s.PutSaved(d.dim, d.name, d.body); err != nil {
			errs = append(errs, err)
			continue
		}
		s.stored[at] = nbt.Encode(nil, "", d.body)
	}
	if err := errors.Join(append(errs, s.LevelStore.Save(&t.info))...); err != nil {
		return err
	}
	s.written = t.seq
	return nil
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

// worlds is the chunk service that also keeps the spawn loaded.
type worlds struct {
	*chunks.Service
	game *Game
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
