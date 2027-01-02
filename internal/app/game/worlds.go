package game

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/chunks"
	"github.com/sirin-interact/gopher/internal/app/plugapi"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/session"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const (
	easy         = 1 // the difficulty of the worlds that plugins make
	restBefore   = 2 // ticks that a closed world stays known, because others may still work with it
	byPlugin     = "plugin"
	flatTerrain  = "minecraft:flat"
	noiseTerrain = "minecraft:noise"

	emptyLand = `{"layers":[{"block":"air","height":1}],"biome":"the_void","features":true,"structure_overrides":[]}`
)

var (
	errNoStore = errors.New("this server keeps no other worlds")
	errBroken  = errors.New("it was given up, see the log")
)

// kinds are the dimensions of the game by their place in the Environment enum of the Bukkit API.
var kinds = [...]key.Key{overworld, theNether, theEnd}

// all leaves out the worlds that are closed.
func (g *Game) all() func(yield func(*land) bool) {
	return func(yield func(*land) bool) {
		for _, l := range g.lands {
			if l != nil && !l.closed && !yield(l) {
				return
			}
		}
	}
}

// realm is what plugins do with whole worlds.
type realm struct{ *Game }

func (r realm) About(l *tick.Level) plugapi.About {
	place := r.land(l)
	a := plugapi.About{Name: place.name, Kind: place.kind, ID: r.levels.info.WorldIDs[l.Dim.Key], Seed: place.seed, Folder: r.levels.info.Root, Type: typeOf(place.generator),
		Structures: place.structures, BonusChest: place.bonusChest, Begun: r.begun(place), Natural: !place.byPlugin}
	if a.Natural || place.named {
		a.BiomeProvider = place.settings.BiomeProvider
	}
	if s, ok := r.opt.Levels.(port.WorldStore); ok {
		a.Folder = s.WorldFolder(l.Dim)
	}
	if a.Type == "flat" && !slices.Contains(kinds[:], place.kind) { // as on Paper, for the land of datapacks
		a.Type = "normal"
	}
	return a
}

func (r realm) Spawn(l *tick.Level) (geom.BlockPos, geom.Rot) {
	place := r.land(l)
	if r.seekSpawn(place); place.search != nil {
		place.search.Finish()
	}
	return r.spawnIn(place)
}

func (r realm) Seeking(l *tick.Level) <-chan struct{} {
	place := r.land(l)
	if r.seekSpawn(place); place.search != nil {
		return place.search.Over()
	}
	return nil
}

func (r realm) Reach(l *tick.Level) (view, simulation int32) {
	view, _ = r.sessions.Reach(l)
	return view, int32(r.land(l).settings.Simulation)
}

func (r realm) SetReach(l *tick.Level, view, simulation int32) {
	r.land(l).settings.Simulation = int(simulation)
	r.sessions.SetReach(l, view, simulation)
}

func (r realm) AutoSave(l *tick.Level) bool        { return r.chunks.Saves(l) }
func (r realm) SetAutoSave(l *tick.Level, on bool) { r.chunks.SetSaves(l, on) }

func (r realm) Hardcore(l *tick.Level) bool { return r.hardcore(r.land(l)) }

func (r realm) SetHardcore(l *tick.Level, on bool) {
	all := rules{r.Game}
	if place := r.land(l); place.own != nil {
		place.own.Hardcore = on
	} else if r.levels.info.Hardcore, l = on, r.main().level; l == nil {
		return
	}
	all.SetDifficulty(l, all.Difficulty(l)) // it may be hard from now on, which clients have to know
}

func (r realm) Parts(l *tick.Level) port.Parts {
	usual, _ := r.levels.generator(l.Dim)
	return r.land(l).partsOf(usual)
}

func (r realm) SetParts(l *tick.Level, parts port.Parts) { r.land(l).parts.Store(&parts) }

// Create opens the folder of a world, or makes it, and chooses the spawn of a new one unless a plugin has done so.
func (r realm) Create(w plugapi.NewWorld) (*tick.Level, error) {
	store, ok := r.opt.Levels.(port.WorldStore)
	if !ok {
		return nil, errNoStore
	}
	if int(w.Env) >= len(kinds) {
		return nil, fmt.Errorf("there is no environment %d", w.Env)
	}
	kind, settings, _ := strings.Cut(w.Gen, ";")
	place := &land{name: w.Name, kind: kinds[w.Env]}
	if place.byPlugin = kind == byPlugin; place.byPlugin {
		place.layered = settings != ""
		kind, settings, _ = strings.Cut(settings, ";")
	}
	generator, err := terrain(w.Env, kind, settings)
	if err != nil {
		return nil, err
	}
	order := port.NewWorld{Key: key.Key(w.Key), Name: w.Name, Kind: kinds[w.Env], Seed: w.Seed, Generator: generator, ByPlugin: place.byPlugin, Structures: w.Structures, BonusChest: w.BonusChest,
		Difficulty: easy, Hardcore: w.Hardcore}
	ctx := context.Background()
	var made *port.StoredWorld
	if err := r.asideWith(waitUrgency, r.opt.Engine.WaitLong, func() (err error) { // an old world may have to be copied first
		if made, err = store.AddWorld(order); err != nil {
			return err
		}
		place.dim, place.generator, place.seed, place.own = made.Dimension, made.Generator, made.Seed, &made.State
		place.structures, place.bonusChest = made.Structures, made.BonusChest
		if err = place.load(r.levels, r.Game); err != nil {
			err = errors.Join(err, store.DropWorld(made.Dimension))
		}
		return err
	}); err != nil {
		return nil, err
	}
	chosen := w.Spawn != nil && !place.own.Begun
	if chosen { // before the plugins hear of the world, so nobody looks for a spawn and no chest stands there
		place.own.Spawn, place.own.SpawnRot = geom.Vec3{X: w.Spawn.X, Y: w.Spawn.Y, Z: w.Spawn.Z}.Block(), geom.Rot{Yaw: w.Spawn.Yaw, Pitch: w.Spawn.Pitch}
		place.own.Begun = true
	}
	place.settings = r.opt.World(made.Dimension.Key, w.Name)
	place.asked, place.refusal = true, r.levels.askForMaker(place) // the plugin may make another world before it answers
	l, err := r.enroll(ctx, place, made)
	if err != nil {
		return nil, errors.Join(err, store.DropWorld(made.Dimension))
	}
	r.recallHaven(place)
	if r.settle(place); place.closed {
		return nil, errors.New("a plugin has closed the world again")
	}
	if chosen {
		r.levels.saveLater(r.levels.complain)
	}
	r.opt.Background.Go(ctx, finishUrgency, func(context.Context, func()) { r.levels.complain(store.FinishWorld(made.Dimension)) })
	return l, nil
}

// enroll gives a world its number. The lists of all parts of the game have to go on being of the same length.
func (r realm) enroll(ctx context.Context, place *land, made *port.StoredWorld) (*tick.Level, error) {
	if r.chunks.Levels() != len(r.lands) {
		return nil, errors.New("another world is just being opened")
	}
	r.levels.list(made.Dimension, made.ID)
	r.lands = append(r.lands, place)
	l, err := r.chunks.Add(ctx, made.Dimension)
	if err != nil {
		if place.closed = true; place.level == nil {
			r.lands = r.lands[:len(r.lands)-1]
		}
		r.levels.unlist(made.Dimension)
	}
	return l, err
}

// settle chooses the spawn of a new world. Where the game's own code makes the land, its process may have to start first. Then the server goes
// on, and only those who ask for the spawn wait.
func (r realm) settle(place *land) {
	if place.own.Begun {
		return
	}
	x := r.chunks.SearchSpawn(place.level, place.own.Spawn, true, func(at geom.BlockPos, err error) { r.settled(place, at, err) })
	if r.slow(place) {
		place.search = x
		return
	}
	x.Finish()
}

// slow reports whether the game's own code makes the land alone. A plugin that changes it may ask for the spawn itself, and would wait for ever.
func (r realm) slow(place *land) bool {
	if place.byPlugin {
		return false
	}
	made, err := r.levels.generator(place.dim)
	_, layers := made.(*chunks.Flat)
	return err == nil && !layers
}

func (r realm) settled(place *land, at geom.BlockPos, err error) {
	switch place.search = nil; {
	case errors.Is(err, chunks.ErrClosed), place.own.Begun: // by a plugin
	case err != nil:
		place.own.Spawn.Y = place.dim.MinY + place.dim.Height()/2
		r.log.Warnf("The spawn of %s is in the air until its chunks can be made: %v", place.name, err)
	default:
		place.own.Spawn, place.own.Begun = at, true
		r.publisher.Everywhere(place.level, r.spawnMessage(place))
		if place.bonusChest && !slices.Contains(kinds[:], place.dim.Key) { // those may have the settings of the level, whose chest is in the first world
			r.putBonusChest(place.level, at)
		}
		r.levels.saveLater(r.levels.complain)
		r.holdHaven()
	}
}

// seekSpawn looks for the spawn of a dimension where players do not begin when somebody asks for it. As on Paper, it is not that of the level.
func (g *Game) seekSpawn(l *land) {
	chosen := func() bool { return l.begins != nil || l.apart != nil && l.apart.Begun }
	if l.own != nil || l.level == nil || l == g.spawnLand() || l.search != nil || l.closed || l.nowhere || chosen() || !g.chunks.Ready() {
		return
	}
	l.search = g.chunks.SearchSpawn(l.level, geom.BlockPos{}, false, func(at geom.BlockPos, err error) {
		switch l.search = nil; {
		case errors.Is(err, chunks.ErrClosed), chosen():
			return
		case err != nil:
			l.nowhere = true
			g.log.Warnf("%s has the spawn of %s until its chunks can be made: %v", l.name, g.spawnLand().name, err)
		case l.apart != nil:
			l.apart.Spawn, l.apart.SpawnRot, l.apart.Begun = at, geom.Rot{}, true
			g.levels.saveLater(g.levels.complain)
		default:
			l.begins = &beginning{at: at}
			g.levels.saveLater(g.levels.complain)
		}
		g.holdHaven()
	})
}

// Unload takes a world without players out of the game. The first one stays, and so does one that cannot be saved.
func (r realm) Unload(l *tick.Level, save bool) error {
	place := r.land(l)
	store, ok := r.opt.Levels.(port.WorldStore)
	switch {
	case !ok:
		return errNoStore
	case place == r.main() || place.closed:
		return errors.New("the world has to stay")
	case place.closing:
		return errors.New("somebody else is just closing it")
	}
	place.closing = true
	defer func() { place.closing = false }()
	if err := r.chunks.CloseLevel(context.Background(), l, save); err != nil {
		return err
	}
	var all, own *snapshot
	switch {
	case !save:
	case place.own == nil: // a dimension of the level may share its files with the others
		all = r.levels.take()
	default:
		own = &snapshot{states: map[*world.Dimension]port.WorldState{}}
		r.levels.takeWorld(own, place, r.clockNames())
	}
	if place.closed, place.gone = true, r.now+restBefore; place == r.haven.land {
		r.leaveHaven()
	}
	r.entities.Empty(l) // or those outside of its chunks would go on
	r.sessions.SetReach(l, 0, 0)
	r.sessions.SetSends(l, 0)
	r.levels.unlist(l.Dim)
	newest := r.levels.seq
	var err error
	if all != nil {
		err = r.aside(saveUrgency, func() error { return r.levels.write(all) })
	}
	if err := errors.Join(err, r.aside(waitUrgency, func() error { return r.levels.leave(store, l.Dim, own, newest) })); err != nil {
		r.log.Errorf("%s is closed, but its settings may not be saved: %v", place.name, err)
	}
	return nil
}

func (r realm) Save(l *tick.Level, flush bool) error {
	r.api.Lands().WorldSaving(l)
	last := r.levels.take()
	err := r.aside(saveUrgency, func() error { return r.levels.write(last) })
	if flush {
		return errors.Join(err, r.chunks.SaveLevel(context.Background(), l))
	}
	r.chunks.SaveAll(false, func(err error) {
		if err != nil {
			r.log.Errorf("The chunks that a plugin wanted to save are not on the disk: %v", err)
		}
	})
	return err
}

// aside runs f in the background while plugin threads are still served. What writes a snapshot must have saveUrgency.
func (g *Game) aside(urgency int, f func() error) error {
	return g.asideWith(urgency, g.opt.Engine.Wait, f)
}

func (g *Game) asideWith(urgency int, wait func(context.Context, <-chan struct{}) error, f func() error) error {
	done, result := make(chan struct{}), errBroken
	g.opt.Background.Go(context.Background(), urgency, func(context.Context, func()) {
		defer close(done)
		result = f()
	})
	if err := wait(context.Background(), done); err != nil {
		return err
	}
	return result
}

func (r realm) Values(l *tick.Level) *nbt.Compound { return r.land(l).values }

func (r realm) SetValues(l *tick.Level, to *nbt.Compound) { r.land(l).values = to }

// clearWorlds forgets worlds that were closed before.
func (g *Game) clearWorlds(t *tick.Tick) {
	for i, place := range g.lands {
		if place == nil || !place.closed || t.Number < place.gone {
			continue
		}
		if place.level != nil {
			g.rescue(place.level)
		}
		if g.lands[i] = nil; place.level == nil {
			continue
		}
		delete(g.portals.known, place.level.Index)
		g.opt.Engine.RemoveLevel(place.level)
		g.publisher.RemoveLevel(place.level)
		g.blocks.RemoveLevel(place.level)
		g.encounters.RemoveLevel(place.level)
		g.entities.RemoveLevel(place.level)
		g.chunks.Forget(place.level)
	}
}

// rescue takes players out of a closed world who were on their way there when a plugin closed it.
func (g *Game) rescue(l *tick.Level) {
	for _, p := range slices.Clone(g.people) {
		if p.session == nil || p.session.Gone() || p.session.Level() != l {
			continue
		}
		at := g.start()
		to := session.Place{Level: at.Level, Pos: at.Pos, Rot: at.Rot}
		if !p.session.Teleport(to, "PLUGIN") && !p.session.Gone() {
			p.session.Respawn(to, session.KeepAttributes|session.KeepMetadata)
		}
	}
}

// list changes a copy, because a snapshot of the old one may be on its way to the disk.
func (s *levels) list(d *world.Dimension, id [16]byte) {
	s.info.Dimensions = append(slices.Clone(s.info.Dimensions), d)
	ids := map[key.Key][16]byte{d.Key: id}
	maps.Copy(ids, s.info.WorldIDs)
	s.info.WorldIDs = ids
}

func (s *levels) unlist(d *world.Dimension) {
	s.info.Dimensions = slices.DeleteFunc(slices.Clone(s.info.Dimensions), func(o *world.Dimension) bool { return o == d })
	s.info.WorldIDs = maps.Clone(s.info.WorldIDs)
	delete(s.info.WorldIDs, d.Key)
}

// leave writes what a world keeps for itself, unless own is nil, and gives its files free. No snapshot writes to them from then on, of which
// last is the newest. It does not wait for a snapshot that is being written, only for one of its files.
func (s *levels) leave(store port.WorldStore, d *world.Dimension, own *snapshot, last uint64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var errs []error
	if own != nil {
		errs = append(errs, s.putState(d, own.states[d]))
		for _, x := range s.changed(own.data) {
			errs = append(errs, s.putData(x))
		}
	}
	if s.dropped == nil {
		s.dropped = map[*world.Dimension]uint64{}
	}
	s.dropped[d] = last
	delete(s.states, d)
	maps.DeleteFunc(s.stored, func(k storedKey, _ []byte) bool { return k.dim == d.Key })
	return errors.Join(append(errs, store.DropWorld(d))...)
}

// askForMaker finds out whether a plugin makes the chunks of a world because the settings of the server say so.
func (s *levels) askForMaker(l *land) error {
	wanted := l.settings.Generator
	if p := l.settings.BiomeProvider; p != "" && s.game.api == nil {
		s.game.log.Warnf("%s keeps its usual biomes, because its biome provider %s is a plugin", l.name, p)
	}
	if wanted == "" || l.byPlugin && !l.named {
		return nil
	}
	if s.game.api == nil {
		return fmt.Errorf("its generator %s is a plugin", wanted)
	}
	under, err := s.game.api.Generator(string(l.dim.Key), l.name, wanted)
	if err != nil {
		return err
	}
	l.byPlugin, l.named, l.layered = true, true, under != ""
	return nil
}

// maker returns what makes new chunks of a dimension, plugins included.
func (s *levels) maker(d *world.Dimension) (port.Generator, error) {
	l := s.game.landOf(d)
	if !l.asked {
		l.asked, l.refusal = true, s.askForMaker(l)
	}
	if l.refusal != nil {
		return nil, l.refusal
	}
	w := int32(slices.Index(s.game.lands, l))
	if !l.byPlugin {
		made, err := s.ground(d)
		if err != nil || s.game.api == nil {
			return made, err
		}
		return s.game.api.Sown(w, made), nil
	}
	under, err := s.ground(d)
	if err != nil {
		if err = fmt.Errorf("a plugin wants to change land that is missing: %w", err); l.layered {
			return nil, err
		}
	}
	usual, _ := s.generator(d) // asked here, because the chunks are made on other goroutines and may outlive their world
	return s.game.api.Maker(w, func(shape port.Shaper) (port.Generator, error) {
		parts := l.partsOf(usual)
		if parts == 0 {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		if trimmer, ok := usual.(port.Trimmer); ok { // layers have only one part
			if err := trimmer.Trim(d.Key, port.AllParts&^parts); err != nil {
				return nil, err
			}
		}
		if parts&port.Noise == 0 {
			return shaped{usual.(port.Grower), shape}, nil
		}
		return under, nil
	}), nil
}

// partsOf are those of its land that the game makes for a plugin, when usual makes what there is without one. Any goroutine may ask.
func (l *land) partsOf(usual port.Generator) (parts port.Parts) {
	if said := l.parts.Load(); said != nil {
		parts = *said
	} else if l.layered {
		parts = port.AllParts
	}
	if parts&port.Noise != 0 {
		return parts
	}
	if grower, ok := usual.(port.Grower); ok {
		return parts & grower.Grows()
	}
	return 0
}

// shaped is land that a plugin shapes and the game goes on with.
type shaped struct {
	port.Grower
	shape port.Shaper
}

func (g shaped) Generate(ctx context.Context, d *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, error) {
	return g.Grow(ctx, d, p, g.shape)
}

// ground is generator with the bedrock and the snow that the owner wants.
func (s *levels) ground(d *world.Dimension) (port.Generator, error) {
	made, err := s.generator(d)
	f := s.finish(d)
	if err != nil || f.bedrock == f.other && f.snow == nil {
		return made, err
	}
	if far, ok := made.(farGenerator); ok {
		return distant{finished{made, f}, far}, nil
	}
	return finished{made, f}, nil
}

// finish changes new land as the owner wants it: the rough bedrock turns into a single layer, and snow lies on trees that a chunk
// beside it has let grow. It leaves worlds made of layers alone.
type finish struct {
	bedrock, other registry.State // both 0 for the bedrock of the game
	snow           func(*world.Column) error
}

func (s *levels) finish(d *world.Dimension) (f finish) {
	l := s.game.landOf(d)
	state := func(name key.Key) registry.State {
		return s.game.data.Blocks[s.game.data.ID("minecraft:block", name)].Default
	}
	if kind, _ := generatorOf(l.generator); kind == "minecraft:flat" {
		return f
	}
	if l.settings.TreeSnow {
		f.snow = s.game.blocks.TreeSnow()
	}
	switch {
	case !l.settings.FlatBedrock:
	case l.kind == theNether:
		f.bedrock, f.other = state("minecraft:bedrock"), state("minecraft:netherrack")
	default:
		f.bedrock, f.other = state("minecraft:bedrock"), state("minecraft:deepslate")
	}
	return f
}

func (f finish) work(c *world.Column, err error) (*world.Column, error) {
	if err != nil || c == nil {
		return c, err
	}
	if f.bedrock != f.other {
		err = c.LevelBedrock(f.bedrock, f.other)
	}
	if err == nil && f.snow != nil {
		err = f.snow(c)
	}
	if err != nil {
		c.Release()
		return nil, err
	}
	return c, nil
}

type finished struct {
	port.Generator
	finish
}

// farGenerator is what the chunk service asks the code of the game for besides land.
type farGenerator interface {
	chunks.Remote
	chunks.Seeker
}

type distant struct {
	finished
	farGenerator
}

func (g finished) Generate(ctx context.Context, d *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, error) {
	c, entities, err := g.Generator.Generate(ctx, d, p)
	if c, err = g.work(c, err); err != nil {
		return nil, nil, err
	}
	return c, entities, nil
}

func noise(settings, source, preset string) *nbt.Compound {
	biomes := nbt.NewCompound().Put("type", source)
	if preset != "" {
		biomes.Put("preset", preset)
	}
	return nbt.NewCompound().Put("type", noiseTerrain).Put("settings", settings).Put("biome_source", biomes)
}

// terrain returns the generator that a type of world has, as in world_gen_settings. Only overworlds have different ones.
func terrain(env uint8, kind, settings string) (*nbt.Compound, error) {
	switch kinds[env] {
	case theNether:
		return noise("minecraft:nether", "minecraft:multi_noise", "minecraft:nether"), nil
	case theEnd:
		return noise("minecraft:end", "minecraft:the_end", ""), nil
	}
	if kind == "void" {
		kind, settings = "flat", emptyLand
	}
	switch kind {
	case "", "normal":
		return noise("minecraft:overworld", "minecraft:multi_noise", "minecraft:overworld"), nil
	case "large_biomes", "amplified":
		return noise("minecraft:"+kind, "minecraft:multi_noise", "minecraft:overworld"), nil
	case "flat":
		layers, err := chunks.FlatSettings(settings)
		if err != nil {
			return nil, err
		}
		return nbt.NewCompound().Put("type", flatTerrain).Put("settings", layers), nil
	}
	return nil, fmt.Errorf("there is no type of world %q", kind)
}

// typeOf is the opposite of terrain.
func typeOf(generator *nbt.Compound) string {
	kind, settings := generatorOf(generator)
	if kind == flatTerrain {
		return "flat"
	}
	for _, name := range []string{"large_biomes", "amplified"} {
		if settings == "minecraft:"+name {
			return name
		}
	}
	return "normal"
}

// spawnLand is the dimension of the level where players begin: the first one while that with the spawn is closed.
func (g *Game) spawnLand() *land {
	dim := g.levels.spawnDimension()
	for l := range g.all() {
		if l.own == nil && l.level != nil && l.dim.Key == dim {
			return l
		}
	}
	return g.main()
}

func (g *Game) spawnIn(l *land) (geom.BlockPos, geom.Rot) {
	if state := l.state(); state != nil && (l.own != nil || state.Spawn != geom.BlockPos{}) {
		return state.Spawn, state.SpawnRot
	}
	if l.begins != nil {
		return l.begins.at, l.begins.look
	}
	return g.levels.info.Spawn, g.levels.info.SpawnRot
}

// begun reports whether the spawn of a world has been chosen.
func (g *Game) begun(l *land) bool {
	if state := l.state(); state != nil {
		return state.Begun
	}
	if l.begins != nil {
		return true
	}
	begun, known := g.levels.info.Raw.Bool("initialized")
	return begun || !known
}

// WorldName is what the Bukkit API calls the world of a dimension that belongs to the level.
func WorldName(level string, dim key.Key) string {
	switch dim {
	case overworld:
		return level
	case theNether:
		return level + "_nether"
	case theEnd:
		return level + "_the_end"
	}
	return level + "_" + strings.Replace(string(dim), ":", "_", 1)
}
