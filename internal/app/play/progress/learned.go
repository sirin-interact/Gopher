package progress

import (
	"maps"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const savedBook = "recipeBook"

// savedStates are the keys for open and filtering, by book.
var savedStates = [...][2]string{
	{"isGuiOpen", "isFilteringCraftable"},
	{"isFurnaceGuiOpen", "isFurnaceFilteringCraftable"},
	{"isBlastingFurnaceGuiOpen", "isBlastingFurnaceFilteringCraftable"},
	{"isSmokerGuiOpen", "isSmokerFilteringCraftable"},
}

// learned is what one player knows. The client hears of what an advancement teaches at once, and of the rest at the end of the tick.
type learned struct {
	known  map[key.Key]bool // whether it stands out, also of recipes that do not exist now
	fresh  map[key.Key]bool // whether it pops up, of those the client does not have yet
	lost   []int32          // ids that the client still has
	used   []key.Key        // recipes to be learned because something was made with them
	asking []key.Key        // recipes that the listener is thinking about
	books  [len(savedStates)]out.BookState
	clicks int        // that were answered in this tick or at the end of the last one
	again  *in.Recipe // the last click since then, which waits for the end of the tick
	ghost  *out.GhostRecipe
	anew   bool // the client gets the whole book again, after a reload

	saved   *nbt.Compound // nil after a change, and never changed itself because others read it
	names   *nbt.List     // the known recipes in it, in order, or nil
	marked  *nbt.List     // those of them that stand out
	touched []key.Key     // recipes that these two lists may have wrong
}

// touch remembers that a recipe has to be saved anew.
func (l *learned) touch(name key.Key) { l.saved, l.touched = nil, append(l.touched, name) }

func (s *Service) loadRecipes(st *state, saved *nbt.Compound) {
	l := &st.learned
	l.fresh = map[key.Key]bool{}
	c, _ := saved.Compound(savedBook)
	names, sorted := savedNames(c, "recipes")
	l.known = make(map[key.Key]bool, len(names))
	for _, name := range names {
		l.known[name] = false
	}
	marked, marksSorted := savedNames(c, "toBeDisplayed")
	for _, name := range marked {
		if _, known := l.known[name]; known {
			l.known[name] = true
		} else {
			marksSorted = false
		}
	}
	if sorted && marksSorted {
		l.names, _ = c.List("recipes")
		l.marked, _ = c.List("toBeDisplayed")
	}
	for i, k := range savedStates {
		l.books[i].Open, _ = c.Bool(k[0])
		l.books[i].Filtering, _ = c.Bool(k[1])
	}
}

// savedNames also reports whether the list is one that saveRecipes could have made.
func savedNames(c *nbt.Compound, field string) (names []key.Key, sorted bool) {
	list, _ := c.List(field)
	names, sorted = make([]key.Key, 0, list.Len()), list.Len() > 0
	for i := range list.Len() {
		name, _ := list.Items[i].(string)
		if name == "" {
			sorted = false
			continue
		}
		full := key.Key(item.Canonical(name))
		sorted = sorted && string(full) == name && (i == 0 || names[i-1] < full)
		names = append(names, full)
	}
	return names, sorted
}

const manyChanges = 100 // from which on a list is better built anew

// patched returns a sorted list of names in which some of them are as has says now.
func patched(list *nbt.List, names []key.Key, has func(key.Key) bool) *nbt.List {
	items := slices.Clone(list.Items)
	for _, name := range names {
		at, found := slices.BinarySearchFunc(items, string(name), func(x any, name string) int { return strings.Compare(x.(string), name) })
		if has(name) && !found {
			items = slices.Insert(items, at, any(string(name)))
		} else if !has(name) && found {
			items = slices.Delete(items, at, at+1)
		}
	}
	return nbt.NewList(nbt.String, items...)
}

// WriteBook adds only the recipe book of a player. Nobody may change it there.
func (s *Service) WriteBook(e *entity.Entity, saved *nbt.Compound) {
	if st := s.of(e); st != nil {
		s.saveRecipes(st, saved)
	}
}

func (s *Service) saveRecipes(st *state, c *nbt.Compound) {
	l := &st.learned
	if l.saved == nil {
		if l.names == nil || len(l.touched) > manyChanges {
			l.names, l.marked = nbt.NewList(nbt.String), nbt.NewList(nbt.String)
			for _, name := range slices.Sorted(maps.Keys(l.known)) {
				if l.names.Append(string(name)); l.known[name] {
					l.marked.Append(string(name))
				}
			}
		} else if len(l.touched) > 0 {
			l.names = patched(l.names, l.touched, func(name key.Key) bool { _, known := l.known[name]; return known })
			l.marked = patched(l.marked, l.touched, func(name key.Key) bool { return l.known[name] })
		}
		l.touched = nil
		l.saved = nbt.NewCompound().Put("recipes", l.names).Put("toBeDisplayed", l.marked)
		for i, k := range savedStates {
			for j, on := range [...]bool{l.books[i].Open, l.books[i].Filtering} {
				if on {
					l.saved.PutBool(k[j], true)
				}
			}
		}
	}
	c.Put(savedBook, l.saved)
}

func (s *Service) greetRecipes(st *state) {
	b, l := s.current(), &st.learned
	l.lost, l.anew = nil, false
	clear(l.fresh) // nothing pops up
	m := &out.RecipeBook{Reset: true}
	for _, e := range b.all {
		if _, known := l.known[e.view.Name]; known && e.shown {
			m.Added = l.tell(m.Added, e)
		}
	}
	st.p.Client.Send(&out.RecipeSettings{Books: l.books})
	st.p.Client.Send(m)
}

func (l *learned) tell(to []out.BookRecipe, e *entry) []out.BookRecipe {
	name := e.view.Name
	to = append(to, out.BookRecipe{ID: e.id, Group: e.group, Recipe: e.view, Toast: l.fresh[name], New: l.known[name]})
	for _, m := range e.more {
		to = l.tell(to, m)
	}
	return to
}

// showRecipes runs once per tick. It teaches what the player has used and tells the client what is different.
func (s *Service) showRecipes(st *state) {
	l := &st.learned
	if l.anew {
		s.greetRecipes(st)
	}
	again := l.again
	l.clicks, l.again = 0, nil
	if again != nil && st.p.Health > 0 {
		l.clicks = 1
		if s.place(st, *again); !s.here(st) {
			return
		}
	}
	if s.study(st); !s.here(st) {
		return
	}
	s.sendChanges(st)
	if g := l.ghost; g != nil {
		if l.ghost = nil; st.screen.Window().ID() == g.Container {
			st.p.Client.Send(g)
		}
	}
}

// study teaches the recipes that the player has made something with.
func (s *Service) study(st *state) {
	used := st.learned.used
	st.learned.used = nil
	if s.learn(st, used); len(used) > 0 { // or an idle tick would pay a second time
		s.pay(st)
	}
}

func (s *Service) sendChanges(st *state) {
	b, l := s.current(), &st.learned
	if len(l.lost) > 0 {
		st.p.Client.Send(&out.RecipesLost{IDs: l.lost})
		l.lost = nil
	}
	if len(l.fresh) == 0 {
		return
	}
	m := &out.RecipeBook{}
	for _, name := range slices.Sorted(maps.Keys(l.fresh)) {
		if e := b.byName[name]; e != nil && e.shown {
			m.Added = l.tell(m.Added, e)
		}
	}
	if clear(l.fresh); len(m.Added) > 0 {
		st.p.Client.Send(m)
	}
}

// learnable returns the entry of a recipe that a player could learn now, or nil.
func (s *Service) learnable(st *state, name key.Key) *entry {
	if _, known := st.learned.known[name]; known {
		return nil
	}
	return s.current().byName[name]
}

// learn returns how many entries of the recipes are new to the player.
func (s *Service) learn(st *state, names []key.Key) (n int) {
	l := &st.learned
	for _, name := range names {
		e := s.learnable(st, name)
		if e == nil || slices.Contains(l.asking, name) {
			continue
		}
		toast := !e.view.Quiet
		l.asking = append(l.asking, name)
		allowed := s.env.Listener.Discovering(st.p, name, &toast)
		l.asking = l.asking[:len(l.asking)-1]
		if !s.here(st) {
			return n
		}
		if allowed && s.learnable(st, name) != nil {
			l.known[name], l.fresh[name] = true, toast
			l.touch(name)
			n += 1 + len(e.more)
			s.Happened(st.p, "minecraft:recipe_unlocked", Happening{Name: name})
		}
	}
	if n > 0 && st.screen != nil {
		st.screen.Relearn()
	}
	return n
}

// made remembers recipes that a player has used, until study teaches them.
func (st *state) made(recipes []key.Key) {
	l := &st.learned
	for _, name := range recipes {
		if _, known := l.known[name]; !known && !slices.Contains(l.used, name) {
			l.used = append(l.used, name)
		}
	}
}

// Learn and Forget return how many entries in the book of a player changed. One recipe may have several.
func (s *Service) Learn(e *entity.Entity, recipes []key.Key) int {
	st := s.of(e)
	if st == nil {
		return 0
	}
	n := s.learn(st, recipes)
	s.pay(st) // what the listener granted meanwhile
	return n
}

func (s *Service) Forget(e *entity.Entity, recipes []key.Key) (n int) {
	st := s.of(e)
	if st == nil {
		return 0
	}
	s.study(st) // and settle, or the end of the tick would bring them back
	s.settleRecipes(st)
	l := &st.learned
	for _, name := range recipes {
		if !s.Knows(e, name) {
			continue
		}
		r := s.recipes.byName[name]
		if _, unsent := l.fresh[name]; !unsent && r.shown {
			l.lost = append(l.lost, r.all()...)
		}
		delete(l.known, name)
		delete(l.fresh, name)
		l.touch(name)
		n += 1 + len(r.more)
	}
	if n > 0 && st.screen != nil {
		st.screen.Relearn()
	}
	return n
}

// settleRecipes grants what waits for the end of the tick and teaches recipes. One recipe may lead to another, so it takes all of them.
func (s *Service) settleRecipes(st *state) {
	for i := 0; i < len(st.pending) && s.here(st); i++ {
		at := st.pending[i]
		c := s.tree.criteria[at]
		if st.queued[at] == 0 || len(c.of.reward.recipes) == 0 {
			continue
		}
		if delete(st.queued, at); st.wants(c, at) {
			s.award(st, at, false)
		}
	}
}

// Learned returns the recipes that a player knows and that exist now, in order.
func (s *Service) Learned(e *entity.Entity) (names []key.Key) {
	if st := s.of(e); st != nil {
		b := s.current()
		for _, r := range b.all {
			if _, known := st.learned.known[r.view.Name]; known {
				names = append(names, r.view.Name)
			}
		}
	}
	return names
}

// Knows is false for a recipe that does not exist now.
func (s *Service) Knows(e *entity.Entity, recipe key.Key) bool {
	st := s.of(e)
	if st == nil || s.current().byName[recipe] == nil {
		return false
	}
	_, known := st.learned.known[recipe]
	return known
}

const mostClicks = 64 // of a player in one tick that are answered at once. Of the others the last one counts at its end.

// Place puts what a recipe needs into the open window.
func (s *Service) Place(p *entities.Player, m in.Recipe) {
	st := s.players[p.ID]
	if st == nil || !st.joined {
		return
	}
	if l := &st.learned; l.clicks >= mostClicks {
		l.again = &m
	} else {
		l.clicks++
		s.place(st, m)
	}
}

func (s *Service) place(st *state, m in.Recipe) {
	l := &st.learned
	l.ghost = nil // the client has removed it
	e := s.current().byID[m.Display]
	if e == nil || !e.shown || !s.Knows(st.p.Entity, e.view.Name) || st.screen.Window().ID() != m.Container {
		return
	}
	name, all := e.view.Name, m.All
	if !s.env.Listener.Choosing(st.p, &name, &all) || !s.here(st) {
		return
	}
	if name != e.view.Name {
		if e = s.current().byName[name]; e == nil {
			return
		}
	}
	if st.screen.Fill(m.Container, e.view, all) == container.Lacking && e.shown {
		l.ghost = &out.GhostRecipe{Container: m.Container, Recipe: e.view}
	}
}

func (s *Service) Settings(p *entities.Player, m in.RecipeBook) {
	st := s.players[p.ID]
	if st == nil || int(m.Book) >= len(st.learned.books) {
		return
	}
	st.learned.books[m.Book], st.learned.saved = out.BookState{Open: m.Open, Filtering: m.Filtering}, nil
	s.env.Listener.Configured(p, m.Book, m.Open, m.Filtering)
}

// Seen is called when the player has looked at a recipe that stood out.
func (s *Service) Seen(p *entities.Player, m in.RecipeSeen) {
	st, e := s.players[p.ID], s.current().byID[m.Display]
	if st != nil && e != nil && st.learned.known[e.view.Name] {
		st.learned.known[e.view.Name] = false
		st.learned.touch(e.view.Name)
	}
}
