package boards

import (
	"fmt"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/scoreboard"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/platform/buf"
)

// seat writes down what a client gets.
type seat struct{ log []string }

func (s *seat) Send(m out.Message) {
	switch m := m.(type) {
	case *out.Objective:
		s.log = append(s.log, fmt.Sprintf("objective %s %d", m.Name, m.Op))
	case *out.ShowObjective:
		s.log = append(s.log, fmt.Sprintf("slot %d %s", m.Slot, m.Name))
	case *out.Score:
		if m.Remove {
			s.log = append(s.log, fmt.Sprintf("reset %s %s", m.Objective, m.Owner))
			return
		}
		var name string
		if m.Shown != nil {
			name = " as " + m.Shown.Value.(string)
		}
		s.log = append(s.log, fmt.Sprintf("score %s %s %d%s", m.Objective, m.Owner, m.Value, name))
	case *out.Team:
		s.log = append(s.log, fmt.Sprintf("team %s %d flags %d %v", m.Name, m.Op, m.Flags, m.Members))
	}
}

func (s *seat) Queue(f *buf.Frame) { s.log = append(s.log, string(f.B)) }

func (s *seat) got(t *testing.T, want ...string) {
	t.Helper()
	if !slices.Equal(s.log, want) {
		t.Errorf("got %q, want %q", s.log, want)
	}
	s.log = nil
}

func newBoards() *Boards {
	return New(Options{
		Frame: func(m out.Message) *buf.Frame {
			var s seat
			s.Send(m)
			f := buf.Get(64)
			f.B = append(f.B[:0], "all: "+s.log[0]...)
			return f
		},
		NameOf: func(owner string) (text.Text, bool) { return text.Plain("Sir " + owner), owner == "Steve" },
	})
}

var kills = scoreboard.Objective{Name: "kills", Criterion: scoreboard.Criterion{Name: scoreboard.TotalKills}}

func TestEverybodySeesHisBoard(t *testing.T) {
	b := newBoards()
	var steve, alex seat
	team := b.Main().AddTeam("red")
	b.Main().Join(team, []string{"Steve"})
	o := b.Main().Add(kills)
	b.Main().Show(scoreboard.Sidebar, o)
	b.Show(&steve, b.Main())
	steve.got(t, "team red 0 flags 3 [Steve]", "objective kills 0", "slot 1 kills")
	b.Main().Put(o, "Steve", 1)
	steve.got(t, "score kills Steve 1")
	b.Show(&alex, b.Main())
	alex.got(t, "team red 0 flags 3 [Steve]", "objective kills 0", "slot 1 kills", "score kills Steve 1")
	b.Main().Put(o, "Alex", 2)
	steve.got(t, "all: score kills Alex 2")
	alex.got(t, "all: score kills Alex 2")

	own := b.Create()
	b.Show(&steve, own)
	steve.got(t, "objective kills 1", "team red 1 flags 3 [Steve]")
	b.Main().Put(o, "Alex", 3)
	steve.got(t)
	alex.got(t, "score kills Alex 3")
	if b.Free(own); b.Of(&steve) != own || len(b.all) != 2 {
		t.Error("the board is gone although somebody sees it")
	}
	b.Show(&steve, b.Main())
	if len(b.all) != 1 {
		t.Error("the board is still there")
	}
	if b.Leave(&alex); b.Of(&alex) != nil || len(b.Main().seats) != 1 {
		t.Error("somebody who left still sees a board")
	}
}

func TestResetGivesTheMainBoardBack(t *testing.T) {
	b := newBoards()
	var steve seat
	own := b.Create()
	own.Add(kills)
	b.Show(&steve, own)
	b.Reset()
	if b.Of(&steve) != b.Main() || b.Counts(kills.Criterion) {
		t.Error("the board of the plugin is still in use")
	}
	b.Free(b.Main())
	b.Leave(&steve)
	if len(b.all) != 1 {
		t.Error("the main board is gone")
	}
}

func TestCountingReachesAllBoards(t *testing.T) {
	b := newBoards()
	if b.Counts(kills.Criterion) {
		t.Error("there is nothing to count")
	}
	edition := b.Edition()
	own := b.Create()
	first, second := b.Main().Add(kills), own.Add(kills)
	second.Updates = true
	if b.Edition() == edition || !b.Counts(kills.Criterion) {
		t.Error("nobody has noticed the objectives")
	}
	b.Count(kills.Criterion, "Steve", 2)
	b.Count(kills.Criterion, "Steve", 1)
	b.Count(scoreboard.Criterion{Name: scoreboard.Deaths}, "Steve", 1)
	if first.Score("Steve").Value != 3 || second.Score("Steve").Value != 3 {
		t.Errorf("scores %v and %v", first.Score("Steve"), second.Score("Steve"))
	}
	if first.Score("Steve").Shown != nil || second.Score("Steve").Shown.Value != "Sir Steve" {
		t.Error("the names in the scores are wrong")
	}
	b.Set(kills.Criterion, "Alex", 7)
	if own.Remove(second); first.Score("Alex").Value != 7 {
		t.Errorf("Alex has %v", first.Score("Alex"))
	}
	b.Count(kills.Criterion, "Alex", 1)
	if second.Score("Alex").Value != 7 {
		t.Error("an objective that is gone still counts")
	}
}

func TestCountingForNobodyDoesNotAllocate(t *testing.T) {
	b := newBoards()
	b.Main().Add(kills)
	b.Set(kills.Criterion, "Steve", 5)
	none := scoreboard.Criterion{Kind: "minecraft:custom", Name: "minecraft:jump"}
	if n := testing.AllocsPerRun(100, func() {
		b.Count(none, "Steve", 1)
		b.Set(kills.Criterion, "Steve", 5)
	}); n > 0 {
		t.Errorf("%v allocations", n)
	}
}

func BenchmarkSidebar(b *testing.B) {
	x := newBoards()
	own := x.Create()
	var steve seat
	o := own.Add(kills)
	own.Show(scoreboard.Sidebar, o)
	x.Show(&steve, own)
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		steve.log = steve.log[:0]
		own.Put(o, "line", int32(i))
	}
}
