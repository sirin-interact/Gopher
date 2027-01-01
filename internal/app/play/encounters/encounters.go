// Package encounters runs raids, the wither and the ender dragon.
//
// The entities behind them live, get hurt and are saved like all others; this package moves and leads them from outside. What
// has to survive a restart is in entity.Entity.Extra or in the saved files of a level. Everything else is found again after
// any tick. A listener may change the world during a call, so callers look again afterwards.
package encounters

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/ambience"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// Env is what the package needs from the rest of the server.
type Env struct {
	Data     *registry.Data
	Items    *item.Catalog
	Entities func() *entities.Entities // not called before the first level
	Blocks   func() *blocks.Blocks
	Rules    entities.Rules
	Audience entities.Audience
	Settings func(*tick.Level) Settings            // nil stands for those of the game
	Active   func(*tick.Level, geom.ChunkPos) bool // nil stands for all loaded chunks
	// Hold keeps the chunks up to radius away loaded, and those up to active away running. It may be nil.
	Hold func(l *tick.Level, at geom.ChunkPos, radius, active int) (release func())
	// Watchers calls f with all players whose clients know an entity. Nil stands for those who are near enough for that.
	Watchers func(e *entity.Entity, f func(entity.ID))
	Eggs     func(*tick.Level) bool                      // whether every dragon leaves one, not only the first; may be nil
	Count    func(p *entities.Player, statistic key.Key) // of minecraft:custom_stat; may be nil
	Feats    feat.Hear                                   // for advancements, afterwards; may be nil
	Raids    Herald                                      // may be nil
	Warn     func(format string, args ...any)
	Seed     uint64
}

// Service runs all raids, withers and dragons. Only Read may be called from any goroutine.
type Service struct {
	env      Env
	data     *registry.Data
	known    known
	smith    *loot.Smith
	table    *block.Table // nil before the first level
	shapes   *entity.Shapes
	terrain  *path.Terrain
	rand     *rand.Rand
	ears     entities.Listener // who else hears of beings, asked about our own acts
	floor    blocks.Listener   // the same for blocks
	herald   Herald
	lands    []*land // by level index
	now      uint64  // number of the tick
	aim      aim
	mayBegin *ambience.Attribute // whether raids can begin somewhere
	seen     map[entity.ID]bool  // who sees the wither whose bar is shown right now
}

// land is a level with everything that goes on in it.
type land struct {
	*tick.Level
	ents    *entity.Index
	space   *entity.Space
	players []*entities.Player // who was here at the start of the tick, also spectators and the dead
	end     bool               // a dragon guards it

	withers  flock[witherMind]
	dragons  flock[dragonMind]
	crystals flock[crystalMind]
	skulls   flock[struct{}]
	balls    flock[flight]

	bells []bell // that have been rung

	raids      raids
	noRaids    bool               // their file is broken and stays as it is
	fight      *fight             // nil outside of the End, and when its file is broken
	paths      *path.Finder       // of those who fly, once one has looked for a way
	placed     []geom.BlockPos    // skulls that were put down since the last run
	raised     []*entity.Entity   // crystals that players were about to put up since then
	starDue    bool               // a wither has died since the last run
	witherBars map[entity.ID]*bar // they outlast their withers
}

// New fails with everything that the loaded version lacks.
func New(env Env) (*Service, error) {
	k, missing, err := findKnown(env.Data)
	if err != nil {
		return nil, fmt.Errorf("raids and bosses of version %s: %w", env.Data.Version.Name, err)
	}
	spells, err := enchant.Load(env.Items)
	if err != nil {
		return nil, err
	}
	smith, problem := loot.NewSmith(env.Items, spells, slices.Concat(raidAxes[:], raidBows[:])...)
	if env.Count == nil {
		env.Count = func(*entities.Player, key.Key) {}
	}
	if env.Raids == nil {
		env.Raids = silent{}
	}
	s := &Service{
		env: env, herald: env.Raids, data: env.Data, known: k, smith: smith, shapes: entity.NewShapes(env.Data), terrain: path.NewTerrain(env.Data), rand: rand.New(rand.NewPCG(env.Seed, 3)),
		ears: entities.Quiet{}, floor: blocks.Quiet{}, seen: map[entity.ID]bool{},
		mayBegin: ambience.New(env.Data).Attribute("minecraft:gameplay/can_start_raid"),
	}
	if env.Watchers == nil {
		s.env.Watchers = s.watchers
	}
	s.miss(missing)
	if problem != nil {
		s.env.Warn("Some raiders bring their weapons without enchantments: %v", problem)
	}
	return s, nil
}

func (s *Service) miss(tags []string) {
	if len(tags) > 0 {
		s.env.Warn("No datapack has the tags %s, so nothing has them for raids and bosses", strings.Join(tags, ", "))
	}
}

// Renew follows the tags as they are now. No worker may be at work.
func (s *Service) Renew() {
	s.shapes.Renew()
	s.terrain.Renew()
	k, missing, err := findKnown(s.data)
	if err != nil {
		s.env.Warn("Raids and bosses keep the old tags: %v", err)
		return
	}
	s.known = k
	s.miss(missing)
}

// Install has to come directly after that of the entities.
func (s *Service) Install(e interface {
	AddCommit(tick.Stage, tick.Serial)
}) {
	e.AddCommit(tick.Entities, s)
}

func (s *Service) Name() string { return "encounters" }

func (s *Service) Run(t *tick.Tick) {
	s.now, s.aim = t.Number, aim{}
	s.gather()
	for _, l := range s.lands {
		switch {
		case l == nil:
		case t.Still: // the effects of players go on
			s.runOmens(l)
		default:
			s.run(l)
		}
	}
}

func (s *Service) run(l *land) {
	l.starDue = false
	l.withers.refresh(l.ents)
	l.dragons.refresh(l.ents)
	s.loseCrystals(l)
	l.skulls.refresh(l.ents)
	l.balls.refresh(l.ents)
	s.guardCrystals(l)
	s.meetCrystals(l)
	s.frames(l)
	l.placed = l.placed[:0]
	s.runBells(l)
	if !l.noRaids {
		s.runRaids(l)
	}
	s.runOmens(l) // after the raids, which begin once the omen is over
	s.runWithers(l)
	s.runSkulls(l)
	if l.fight != nil {
		s.runFight(l)
	}
	s.runDragons(l)
	s.runBalls(l)
}

// gather finds out who is in which land.
func (s *Service) gather() {
	for _, l := range s.lands {
		if l != nil {
			clear(l.players)
			l.players = l.players[:0]
		}
	}
	ents := s.env.Entities()
	for _, p := range ents.Players() {
		if l := s.landOf(ents.Level(p.Entity)); l != nil {
			l.players = append(l.players, p)
		}
	}
}

func (s *Service) landOf(l *tick.Level) *land {
	if l == nil || int(l.Index) >= len(s.lands) {
		return nil
	}
	if x := s.lands[l.Index]; x != nil && x.Level == l {
		return x
	}
	return nil
}

// landWith returns the land that an entity is in, or nil.
func (s *Service) landWith(e *entity.Entity) *land { return s.landOf(s.env.Entities().Level(e)) }

const (
	raidsFile key.Key = "minecraft:raids"
	fightFile key.Key = "minecraft:ender_dragon_fight"
)

// Files is what the saved files of a level say about raids and the dragon.
type Files struct {
	raids, fight     *nbt.Compound // nil without a file
	noRaids, noFight bool          // the file cannot be read
}

// File is one of them to be written.
type File struct {
	Name key.Key
	Body *nbt.Compound
}

// Read asks saved for the files that a dimension can have. It never fails: a broken file switches its part off.
func (s *Service) Read(dim *world.Dimension, saved func(name key.Key) (*nbt.Compound, error)) Files {
	read := func(name key.Key) (c *nbt.Compound, broken bool) {
		c, err := saved(name)
		if err != nil {
			s.env.Warn("%s of %s cannot be read, so it stays as it is and nothing of it runs: %v", name, dim.Key, err)
			return nil, true
		}
		return c, false
	}
	var f Files
	f.raids, f.noRaids = read(raidsFile)
	if s.guarded(dim.Type) { // some versions keep the fight in a file that all dimensions share
		f.fight, f.noFight = read(fightFile)
	}
	return f
}

func (s *Service) AddLevel(l *tick.Level, f Files) {
	if s.table == nil {
		s.table = s.env.Blocks().Table()
	}
	k := &s.known
	x := &land{
		Level: l, ents: l.Ents.(*entity.Index), space: s.shapes.Space(l.Blocks), end: s.guarded(l.Dim.Type), noRaids: f.noRaids,
		witherBars: map[entity.ID]*bar{},
		withers:    flock[witherMind]{kind: k.wither}, dragons: flock[dragonMind]{kind: k.dragon}, crystals: flock[crystalMind]{kind: k.crystal},
		skulls: flock[struct{}]{kind: k.skull}, balls: flock[flight]{kind: k.fireball},
	}
	x.space.Beings = x.ents
	x.space.Border = s.env.Entities().Border(l)
	s.env.Entities().WatchRaids(s.raided)
	for len(s.lands) <= int(l.Index) {
		s.lands = append(s.lands, nil)
	}
	s.lands[l.Index] = x
	if !f.noRaids {
		s.loadRaids(x, f.raids)
	}
	if x.end && !f.noFight {
		s.loadFight(x, f.fight)
	}
}

// RemoveLevel takes the bars of a level away and lets go of its land.
func (s *Service) RemoveLevel(l *tick.Level) {
	x := s.landOf(l)
	if x == nil {
		return
	}
	s.closeRaids(x)
	s.closeWithers(x)
	if x.fight != nil {
		s.closeFight(x)
	}
	s.lands[l.Index] = nil
}

// Files returns what has to be saved now. It judges nothing, and leaves out what could not be read.
func (s *Service) Files(l *tick.Level) (list []File) {
	x := s.landOf(l)
	if x == nil {
		return nil
	}
	if !x.noRaids {
		list = append(list, File{raidsFile, s.saveRaids(x)})
	}
	if x.fight != nil {
		if c := s.saveFight(x); c != nil {
			list = append(list, File{fightFile, c})
		}
	}
	return list
}

// Village reports whether a village is up to reach sections away from a place. Only on the tick goroutine.
func (s *Service) Village(l *tick.Level, at geom.BlockPos, reach int32) bool {
	x := s.landOf(l)
	return x != nil && s.inVillage(x, at, reach)
}

const dimensionTypes key.Key = "minecraft:dimension_type"

// guarded reports whether a type of dimension has a dragon fight.
func (s *Service) guarded(kind registry.ID) bool {
	r := s.data.Reg[dimensionTypes]
	name := r.Key(kind)
	if name != "" && int(kind) < len(r.Values) {
		if has, ok := r.Values[kind].Bool("has_ender_dragon_fight"); ok {
			return has
		}
	}
	return name == "minecraft:the_end"
}

// flock lists all entities of one type, with what is known of them only while they are loaded.
type flock[T any] struct {
	kind  registry.ID
	list  []*entity.Entity // by rising id
	minds map[entity.ID]*T
}

// refresh finds who came and who left. The list may be ranged over while others come.
func (f *flock[T]) refresh(x *entity.Index) {
	f.list = slices.DeleteFunc(f.list, func(e *entity.Entity) bool { return x.ByID(e.ID) != e })
	maps.DeleteFunc(f.minds, func(id entity.ID, _ *T) bool { return x.ByID(id) == nil })
	if x.Count(f.kind) == len(f.list) {
		return
	}
	f.list = f.list[:0]
	for e := range x.All() {
		if e.Type == f.kind {
			f.list = append(f.list, e)
		}
	}
	slices.SortFunc(f.list, func(a, b *entity.Entity) int { return int(a.ID - b.ID) })
}

// mind returns what is known of a member. It is made when it is missing.
func (f *flock[T]) mind(e *entity.Entity) *T {
	m := f.minds[e.ID]
	if m == nil {
		if m = new(T); f.minds == nil {
			f.minds = map[entity.ID]*T{}
		}
		f.minds[e.ID] = m
	}
	return m
}

// add takes in an entity that has just entered the level, so that nobody has to look for it.
func (f *flock[T]) add(e *entity.Entity) { f.list = append(f.list, e) }
