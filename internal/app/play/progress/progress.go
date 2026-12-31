// Package progress keeps the advancements and the recipe books of players. Everything here belongs to the tick goroutine.
package progress

import (
	"slices"
	"time"

	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/recipe"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Env is what the package needs from the rest of the server. The fields of the last block may be nil.
type Env struct {
	Items   *item.Catalog
	Recipes *recipe.Book
	Loot    *loot.Tables
	// Entities is not called before the first player is loaded.
	Entities func() *entities.Entities
	Rule     func(l *tick.Level, name key.Key) int32
	Rand     enchant.Rand
	Say      func(text.Text) // to everybody and the log
	Give     func(p *entities.Player, x item.Stack)
	Warn     func(error)

	Listener Listener
	Disabled []string // names of advancements that are left out, "minecraft:*" or "*"
	Strict   bool     // levels of plugins do not count as the dimension whose type they have
	Unsaved  bool     // advancements are forgotten when a player leaves
	Now      func() time.Time
	// About describes an entity to conditions. Without it they only see its type, equipment, fire and ground.
	About func(*entity.Entity) loot.Entity
	// Effect returns an effect of a player that has not run out.
	Effect func(p *entities.Player, id registry.ID) (Effect, bool)
	// Ailing reports whether a player has any effects. Without it all of them are looked for in every tick.
	Ailing func(p *entities.Player) bool
	// Run runs a function for a player.
	Run func(p *entities.Player, function key.Key)
	// Weather reports whether it rains and thunders in a level. Without it the sky is always clear.
	Weather func(l *tick.Level) (rain, thunder bool)
}

// Effect is how an effect works on a player.
type Effect struct {
	Amplifier, Ticks int32 // Ticks is -1 when it never ends
	Ambient          bool  // from a beacon or a conduit
	Visible          bool  // with particles
}

// Service is the state of the package.
type Service struct {
	env     Env
	tree    *tree
	recipes book
	players map[entity.ID]*state
	heard   heard
	keeps   int // removed advancements

	tick uint64 // the number of ticks so far, also while time is frozen
	late late
	gate func(tick uint64, function key.Key, first bool, run func()) (ran, over bool) // nil without commands
}

// state is what the package knows of one player.
type state struct {
	p      *entities.Player
	screen *container.Screen
	joined bool

	met     []int64                        // by criterion, when it was met in milliseconds since 1970
	done    []bool                         // by advancement
	lacks   []int                          // by advancement, the group that was the last one found without a met criterion
	open    []int                          // by trigger, the number of criteria that can still be met
	pending []int32                        // criteria that something has met, in order, each as often as that
	queued  map[int32]int                  // how many of those in pending still count
	settles bool                           // they are granted now, so whatever is left of them came after what is revoked meanwhile
	unknown map[*advancement]*nbt.Compound // criteria of the save that the data does not have

	gains   gains
	view    view
	watch   watch
	learned learned
}

func New(env Env) *Service {
	if env.Listener == nil {
		env.Listener = Quiet{}
	}
	if env.Now == nil {
		env.Now = time.Now
	}
	s := &Service{env: env, players: map[entity.ID]*state{}, keeps: mostRemoved}
	r := reader{items: env.Items, loot: env.Loot}
	t, err := r.tree(env.Disabled)
	if err != nil {
		env.Warn(err)
	}
	s.tree = t
	s.recipes.read(s)
	return s
}

// Load reads the progress of a player who is about to join, and takes it out of saved. saved is nil for somebody new.
func (s *Service) Load(p *entities.Player, saved *nbt.Compound) {
	st := s.stateOf(p, s.tree)
	s.players[p.ID] = st
	s.loadAdvancements(st, saved)
	s.loadRecipes(st, saved)
	s.loadLate(p, saved)
}

func (*Service) stateOf(p *entities.Player, t *tree) *state {
	return &state{p: p, met: make([]int64, len(t.criteria)), queued: map[int32]int{}, done: make([]bool, t.slots), lacks: make([]int, t.slots), open: slices.Clone(t.open)}
}

// Join tells the client everything. The player is in the world, and screen is its own for as long as it plays.
func (s *Service) Join(p *entities.Player, screen *container.Screen) {
	st := s.players[p.ID]
	if st == nil {
		return
	}
	st.screen, st.joined = screen, true
	screen.SetHooks(s.hooks(st))
	s.greetRecipes(st)
}

// Begin comes before the turns of a tick.
func (s *Service) Begin(now uint64) {
	s.tidy()
	s.heard.listen(now)
	s.tick++
	s.runLate()
}

// Turn runs once per tick for everybody in the world, before the windows are sent.
func (s *Service) Turn(p *entities.Player, now uint64) {
	st := s.players[p.ID]
	if st == nil || !st.joined {
		return
	}
	s.look(st, now)
	s.settle(st)
	if s.here(st) {
		s.showRecipes(st)
	}
	if s.here(st) {
		s.showAdvancements(st)
	}
	if st.gains.richer && s.here(st) {
		st.gains.richer = false
		s.env.Entities().Inform(st.p)
	}
}

// Write adds the progress of a player to what is saved.
func (s *Service) Write(p *entities.Player, c *nbt.Compound) {
	if st := s.players[p.ID]; st != nil {
		s.saveAdvancements(st, c)
		s.saveRecipes(st, c)
		s.saveLate(p, c)
	}
}

// Leave forgets a player, also one who never joined.
func (s *Service) Leave(p *entities.Player) { delete(s.players, p.ID) }

const mostMet = 100 // times in a tick, for one criterion

// meet remembers a criterion for settle. One that its reward takes back is granted again for every time.
func (st *state) meet(at int32) {
	if st.queued[at] < mostMet {
		st.queued[at]++
		st.pending = append(st.pending, at)
	}
}

// drop takes one time out of the queue and reports whether it still counted.
func (st *state) drop(at int32) bool {
	n := st.queued[at]
	if n > 1 {
		st.queued[at] = n - 1
	} else {
		delete(st.queued, at)
	}
	return n > 0
}

func (s *Service) of(e *entity.Entity) *state {
	if e == nil {
		return nil
	}
	return s.players[e.ID]
}
