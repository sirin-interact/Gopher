// Package boards shows scoreboards to players and counts what their objectives ask for.
//
// Everything here belongs to the tick goroutine.
package boards

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/scoreboard"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/platform/buf"
)

// Seat is somebody who looks at a board.
type Seat interface {
	Send(out.Message)
	Queue(*buf.Frame)
}

type Options struct {
	// Frame encodes a message for several seats. It may return nil.
	Frame func(out.Message) *buf.Frame
	// NameOf returns how messages call the owner of a score. It reports false for a name that belongs to nobody in the game.
	NameOf func(owner string) (text.Text, bool)
}

// Boards are the board of the server, which everybody sees at first, and those that plugins have made.
type Boards struct {
	opt     Options
	main    *Board
	all     []*Board // that somebody sees or holds, the main one included
	seats   map[Seat]*Board
	counted map[scoreboard.Criterion][]place // nil after an objective has come or gone
	edition int
}

// place is an objective on its board.
type place struct {
	board     *Board
	objective *scoreboard.Objective
}

// Board tells everybody who looks at it what happens to it.
type Board struct {
	*scoreboard.Board
	boards *Boards
	seats  []Seat
	held   bool // somebody besides the seats may use it
}

func New(o Options) *Boards {
	b := &Boards{opt: o, seats: map[Seat]*Board{}}
	b.main = b.Create()
	return b
}

// Main is the board of the server.
func (b *Boards) Main() *Board { return b.main }

// Create returns an empty board that stays until Free is called and nobody sees it.
func (b *Boards) Create() *Board {
	x := &Board{boards: b, held: true}
	x.Board = scoreboard.New(teller{x.tell})
	b.all = append(b.all, x)
	return x
}

// Restore replaces what is on a board before anybody has seen it.
func (b *Board) Restore(load func(scoreboard.Watcher) *scoreboard.Board) {
	b.Board = load(teller{b.tell})
	b.boards.changed()
}

// Free gives a board up. Whoever sees it keeps it.
func (b *Boards) Free(x *Board) {
	if x == b.main {
		return
	}
	x.held = false
	b.dropUnused(x)
}

func (b *Boards) dropUnused(x *Board) {
	if x.held || len(x.seats) > 0 {
		return
	}
	b.all = slices.DeleteFunc(b.all, func(o *Board) bool { return o == x })
	b.changed()
}

// Reset gives the main board back to everybody and forgets all others.
func (b *Boards) Reset() {
	for seat, x := range b.seats {
		if x != b.main {
			b.Show(seat, b.main)
		}
	}
	b.all = []*Board{b.main}
	b.changed()
}

// Of returns the board that somebody sees.
func (b *Boards) Of(s Seat) *Board { return b.seats[s] }

// Show gives somebody another board, or the first one after joining.
func (b *Boards) Show(s Seat, x *Board) {
	old := b.seats[s]
	if old == x {
		return
	}
	if old != nil {
		old.Withdraw(teller{s.Send})
	}
	b.leave(s, old)
	b.seats[s] = x
	x.seats = append(x.seats, s)
	x.Tell(teller{s.Send})
}

// Leave forgets somebody who is gone.
func (b *Boards) Leave(s Seat) { b.leave(s, b.seats[s]) }

func (b *Boards) leave(s Seat, x *Board) {
	if x == nil {
		return
	}
	delete(b.seats, s)
	x.seats = slices.DeleteFunc(x.seats, func(o Seat) bool { return o == s })
	b.dropUnused(x)
}

func (b *Board) tell(m out.Message) {
	switch len(b.seats) {
	case 0:
	case 1:
		b.seats[0].Send(m)
	default:
		f := b.boards.opt.Frame(m)
		if f == nil {
			return
		}
		defer f.Release()
		for _, s := range b.seats {
			s.Queue(f)
		}
	}
}

// Add puts a new objective on the board, or returns nil when there is one of this name.
func (b *Board) Add(o scoreboard.Objective) *scoreboard.Objective {
	defer b.boards.changed()
	return b.Board.Add(o)
}

func (b *Board) Remove(o *scoreboard.Objective) {
	defer b.boards.changed()
	b.Board.Remove(o)
}

// Put changes the number of a score and keeps everything else about it.
func (b *Board) Put(o *scoreboard.Objective, owner string, value int32) {
	var s scoreboard.Score
	if old := o.Score(owner); old != nil {
		s = *old
	}
	s.Value = value
	if o.Updates {
		if name, ok := b.boards.opt.NameOf(owner); ok {
			s.Shown = &name
		}
	}
	b.SetScore(o, owner, s)
}

func (b *Boards) changed() {
	b.counted = nil
	b.edition++
}

// Edition is another number whenever there are other objectives to count for.
func (b *Boards) Edition() int { return b.edition }

func (b *Boards) counting(c scoreboard.Criterion) []place {
	if b.counted == nil {
		b.counted = map[scoreboard.Criterion][]place{}
		for _, x := range b.all {
			for _, o := range x.Objectives() {
				b.counted[o.Criterion] = append(b.counted[o.Criterion], place{x, o})
			}
		}
	}
	return b.counted[c]
}

// Counts reports whether any objective is about a criterion.
func (b *Boards) Counts(c scoreboard.Criterion) bool { return len(b.counting(c)) > 0 }

// Count adds to the scores of somebody in all objectives with a criterion.
func (b *Boards) Count(c scoreboard.Criterion, owner string, n int32) {
	for _, p := range b.counting(c) {
		value := n
		if s := p.objective.Score(owner); s != nil {
			value += s.Value
		}
		p.board.Put(p.objective, owner, value)
	}
}

// Set replaces the scores of somebody in all objectives with a criterion.
func (b *Boards) Set(c scoreboard.Criterion, owner string, value int32) {
	for _, p := range b.counting(c) {
		if s := p.objective.Score(owner); s == nil || s.Value != value {
			p.board.Put(p.objective, owner, value)
		}
	}
}

// teller turns what happens to a board into messages.
type teller struct{ send func(out.Message) }

// Operations of out.Objective and out.Team.
var operations = [...]uint8{scoreboard.Added: 0, scoreboard.Removed: 1, scoreboard.Altered: 2}

const (
	membersJoin  = 3
	membersLeave = 4

	friendlyFire = 1 // bits of out.Team.Flags
	seeInvisible = 2
)

func (t teller) ObjectiveChanged(o *scoreboard.Objective, c scoreboard.Change) {
	t.send(&out.Objective{Name: o.Name, Op: operations[c], Title: o.Title, Hearts: o.Hearts, Format: o.Format})
}

func (t teller) SlotChanged(s scoreboard.Slot, o *scoreboard.Objective) {
	m := out.ShowObjective{Slot: int32(s)}
	if o != nil {
		m.Name = o.Name
	}
	t.send(&m)
}

func (t teller) ScoreChanged(o *scoreboard.Objective, owner string, s *scoreboard.Score) {
	t.send(&out.Score{Owner: owner, Objective: o.Name, Value: s.Value, Shown: s.Shown, Format: s.Format})
}

func (t teller) ScoreRemoved(o *scoreboard.Objective, owner string) {
	m := out.Score{Owner: owner, Remove: true}
	if o != nil {
		m.Objective = o.Name
	}
	t.send(&m)
}

func (t teller) TeamChanged(x *scoreboard.Team, c scoreboard.Change) {
	m := out.Team{Name: x.Name, Op: operations[c], Title: x.Title, Prefix: x.Prefix, Suffix: x.Suffix, Tags: uint8(x.Tags),
		Collision: uint8(x.Collision), Color: x.Color, Members: x.Members()}
	if x.FriendlyFire {
		m.Flags |= friendlyFire
	}
	if x.SeeInvisible {
		m.Flags |= seeInvisible
	}
	t.send(&m)
}

func (t teller) MembersChanged(x *scoreboard.Team, names []string, joined bool) {
	m := out.Team{Name: x.Name, Op: membersLeave, Members: names}
	if joined {
		m.Op = membersJoin
	}
	t.send(&m)
}
