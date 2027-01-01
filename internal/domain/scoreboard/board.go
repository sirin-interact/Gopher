// Package scoreboard holds objectives with their scores, and teams.
package scoreboard

import (
	"maps"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Slot is a place where clients show an objective. The sidebars of the colours follow BelowName.
type Slot uint8

const (
	List Slot = iota
	Sidebar
	BelowName
	Slots = BelowName + 1 + Slot(len(Colors))
)

// Colorless is the colour of a team without one.
const Colorless int8 = -1

// Relation says for whom something about a team counts. Its meaning differs: name tags and deaths are hidden from the others or
// the own team, pushes happen only with them.
type Relation uint8

const (
	Always Relation = iota
	Never
	Others
	Own
)

// Objective is changed through its board, or followed by a call of Changed.
type Objective struct {
	Name      string
	Criterion Criterion
	Title     text.Text
	Hearts    bool
	Updates   bool          // names in the scores follow the names of their owners
	Format    *nbt.Compound // of the numbers as in files, nil for the usual one

	scores map[string]*Score
	shown  int // number of slots with it
	rest   *nbt.Compound
}

// Shown reports whether clients know the objective.
func (o *Objective) Shown() bool { return o.shown > 0 }

// Score returns nil when the owner has none.
func (o *Objective) Score(owner string) *Score { return o.scores[owner] }

// Owners returns the names of everybody with a score, sorted.
func (o *Objective) Owners() []string { return slices.Sorted(maps.Keys(o.scores)) }

// Score is replaced as a whole and never changed.
type Score struct {
	Value  int32
	Open   bool // its owner may change it with a trigger
	Shown  *text.Text
	Format *nbt.Compound
}

func (s *Score) equal(o *Score) bool {
	return s.Value == o.Value && s.Open == o.Open && sameText(s.Shown, o.Shown) && nbt.Equal(s.Format, o.Format)
}

// Alike reports whether clients see no difference between the fields of two objectives.
func (o *Objective) Alike(x *Objective) bool {
	return o.Hearts == x.Hearts && sameText(&o.Title, &x.Title) && nbt.Equal(o.Format, x.Format)
}

func sameText(a, b *text.Text) bool {
	if a == nil || b == nil {
		return a == b
	}
	return nbt.Equal(a.Value, b.Value)
}

// Team is changed through its board, or followed by a call of ChangedTeam.
type Team struct {
	Name                       string
	Title, Prefix, Suffix      text.Text
	Color                      int8
	FriendlyFire, SeeInvisible bool
	Tags, Deaths, Collision    Relation

	members []string // in the order they came
	rest    *nbt.Compound
}

// Alike reports whether clients see no difference between the fields of two teams.
func (t *Team) Alike(x *Team) bool {
	return t.Color == x.Color && t.FriendlyFire == x.FriendlyFire && t.SeeInvisible == x.SeeInvisible && t.Tags == x.Tags && t.Collision == x.Collision &&
		sameText(&t.Title, &x.Title) && sameText(&t.Prefix, &x.Prefix) && sameText(&t.Suffix, &x.Suffix)
}

// Collide reports whether members of two teams, nil for none, push each other. The word pushOtherTeams keeps a push inside of the team.
func Collide(a, b *Team) bool {
	for _, t := range [...]*Team{a, b} {
		if t != nil && (t.Collision == Never || t.Collision == Others && a != b || t.Collision == Own && a == b) {
			return false
		}
	}
	return true
}

// Members must not be changed.
func (t *Team) Members() []string { return t.members }

// Decorate returns how a name of a member is shown.
func (t *Team) Decorate(name text.Text) text.Text {
	parts := nbt.NewList(nbt.CompoundKind)
	for _, part := range [...]text.Text{t.Prefix, name, t.Suffix} {
		parts.Append(whole(part))
	}
	c := nbt.NewCompound().Put("text", "").Put("extra", parts)
	if t.Color != Colorless {
		c.Put("color", Colors[t.Color])
	}
	return text.Text{Value: c}
}

// whole returns t as a compound, because all elements of a list have the same type.
func whole(t text.Text) *nbt.Compound {
	if c, ok := t.Value.(*nbt.Compound); ok {
		return c
	}
	s, _ := t.Value.(string)
	return nbt.NewCompound().Put("text", s)
}

// Change says what has happened to an objective or a team.
type Change uint8

const (
	Added Change = iota
	Removed
	Altered
)

// Watcher hears of everything that clients have to know, right after it has happened.
type Watcher interface {
	// ObjectiveChanged is only about objectives that a slot shows. For one that has just got there its scores follow.
	ObjectiveChanged(o *Objective, c Change)
	// SlotChanged is told nil for a slot that is empty now.
	SlotChanged(s Slot, o *Objective)
	ScoreChanged(o *Objective, owner string, s *Score)
	// ScoreRemoved is told nil when all scores of the owner are gone.
	ScoreRemoved(o *Objective, owner string)
	TeamChanged(t *Team, c Change)
	MembersChanged(t *Team, names []string, joined bool)
}

// Board belongs to one goroutine.
type Board struct {
	watcher    Watcher
	objectives []*Objective // in the order they were added
	byName     map[string]*Objective
	slots      [Slots]*Objective
	teams      []*Team
	teamByName map[string]*Team
	membership map[string]*Team
	rest       *nbt.Compound
}

func New(w Watcher) *Board {
	return &Board{watcher: w, byName: map[string]*Objective{}, teamByName: map[string]*Team{}, membership: map[string]*Team{}}
}

// Objectives must not be changed.
func (b *Board) Objectives() []*Objective { return b.objectives }

// Objective returns nil when there is none of this name.
func (b *Board) Objective(name string) *Objective { return b.byName[name] }

// Add returns nil when there is an objective of this name.
func (b *Board) Add(o Objective) *Objective {
	if b.Objective(o.Name) != nil {
		return nil
	}
	o.scores, o.shown = map[string]*Score{}, 0
	b.objectives, b.byName[o.Name] = append(b.objectives, &o), &o
	return &o
}

// Changed tells about new values of the fields.
func (b *Board) Changed(o *Objective) {
	if o.Shown() {
		b.watcher.ObjectiveChanged(o, Altered)
	}
}

func (b *Board) Remove(o *Objective) {
	for s := range b.slots {
		if b.slots[s] == o {
			b.slots[s] = nil
		}
	}
	b.objectives = slices.DeleteFunc(b.objectives, func(x *Objective) bool { return x == o })
	if b.byName[o.Name] == o {
		delete(b.byName, o.Name)
	}
	if o.Shown() {
		o.shown = 0
		b.watcher.ObjectiveChanged(o, Removed)
	}
}

// In returns what a slot shows, or nil.
func (b *Board) In(s Slot) *Objective { return b.slots[s] }

// Show puts an objective into a slot, or nothing when it is nil.
func (b *Board) Show(s Slot, o *Objective) {
	old := b.slots[s]
	if old == o {
		return
	}
	b.slots[s] = o
	if old != nil {
		if old.shown--; !old.Shown() {
			b.watcher.ObjectiveChanged(old, Removed) // which also empties the slot
		} else if o == nil {
			b.watcher.SlotChanged(s, nil)
		}
	}
	if o == nil {
		return
	}
	if o.shown++; o.shown == 1 {
		b.watcher.ObjectiveChanged(o, Added)
		b.watcher.SlotChanged(s, o)
		for owner, score := range o.scores {
			b.watcher.ScoreChanged(o, owner, score)
		}
		return
	}
	b.watcher.SlotChanged(s, o)
}

// SetScore replaces the score of an owner.
func (b *Board) SetScore(o *Objective, owner string, s Score) {
	old := o.scores[owner]
	if old != nil && old.equal(&s) {
		return
	}
	fresh := s
	o.scores[owner] = &fresh
	if o.Shown() {
		b.watcher.ScoreChanged(o, owner, &fresh)
	}
}

// Reset takes the score of an owner away, or all of them when o is nil.
func (b *Board) Reset(o *Objective, owner string) {
	if o != nil {
		if _, ok := o.scores[owner]; ok {
			delete(o.scores, owner)
			if !o.Shown() {
				return
			}
			if !slices.ContainsFunc(b.objectives, func(x *Objective) bool { return x.scores[owner] != nil }) {
				o = nil
			}
			b.watcher.ScoreRemoved(o, owner)
		}
		return
	}
	shown := false
	for _, x := range b.objectives {
		if _, ok := x.scores[owner]; ok {
			delete(x.scores, owner)
			shown = shown || x.Shown()
		}
	}
	if shown {
		b.watcher.ScoreRemoved(nil, owner)
	}
}

// Owners returns the names of everybody with a score, sorted.
func (b *Board) Owners() []string {
	all := map[string]bool{}
	for _, o := range b.objectives {
		for owner := range o.scores {
			all[owner] = true
		}
	}
	return slices.Sorted(maps.Keys(all))
}

// Teams must not be changed.
func (b *Board) Teams() []*Team { return b.teams }

func (b *Board) Team(name string) *Team { return b.teamByName[name] }

// TeamOf returns nil for somebody without a team.
func (b *Board) TeamOf(member string) *Team { return b.membership[member] }

// AddTeam returns nil when there is a team of this name.
func (b *Board) AddTeam(name string) *Team {
	if b.Team(name) != nil {
		return nil
	}
	t := newTeam(name)
	b.enlist(t)
	b.watcher.TeamChanged(t, Added)
	return t
}

func (b *Board) enlist(t *Team) {
	b.teams = append(b.teams, t)
	b.teamByName[t.Name] = t
}

func newTeam(name string) *Team {
	return &Team{Name: name, Title: text.Plain(name), Prefix: text.Plain(""), Suffix: text.Plain(""), Color: Colorless,
		FriendlyFire: true, SeeInvisible: true}
}

// ChangedTeam tells about new values of the fields.
func (b *Board) ChangedTeam(t *Team) { b.watcher.TeamChanged(t, Altered) }

func (b *Board) RemoveTeam(t *Team) {
	b.teams = slices.DeleteFunc(b.teams, func(x *Team) bool { return x == t })
	delete(b.teamByName, t.Name)
	for _, name := range t.members {
		delete(b.membership, name)
	}
	b.watcher.TeamChanged(t, Removed)
}

// Join adds members, who leave the team they were in. It returns how many are new.
func (b *Board) Join(t *Team, names []string) int {
	var fresh []string
	for _, name := range names {
		old := b.membership[name]
		if old == t {
			continue
		}
		if old != nil {
			b.Leave(old, []string{name})
		}
		b.membership[name] = t
		t.members = append(t.members, name)
		fresh = append(fresh, name)
	}
	if len(fresh) > 0 {
		b.watcher.MembersChanged(t, fresh, true)
	}
	return len(fresh)
}

// Leave returns how many of the names were members.
func (b *Board) Leave(t *Team, names []string) int {
	var gone []string
	for _, name := range names {
		if b.membership[name] == t {
			delete(b.membership, name)
			gone = append(gone, name)
		}
	}
	if len(gone) > 0 {
		t.members = slices.DeleteFunc(t.members, func(name string) bool { return b.membership[name] != t })
		b.watcher.MembersChanged(t, gone, false)
	}
	return len(gone)
}

// Tell describes the whole board to a watcher that knows nothing of it.
func (b *Board) Tell(w Watcher) {
	for _, t := range b.teams {
		w.TeamChanged(t, Added)
	}
	for _, o := range b.objectives {
		if !o.Shown() {
			continue
		}
		w.ObjectiveChanged(o, Added)
		for s, x := range b.slots {
			if x == o {
				w.SlotChanged(Slot(s), o)
			}
		}
		for owner, score := range o.scores {
			w.ScoreChanged(o, owner, score)
		}
	}
}

// Withdraw makes a watcher forget what Tell has told it.
func (b *Board) Withdraw(w Watcher) {
	for _, o := range b.objectives {
		if o.Shown() {
			w.ObjectiveChanged(o, Removed)
		}
	}
	for _, t := range b.teams {
		w.TeamChanged(t, Removed)
	}
}
