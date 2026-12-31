package blocks

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/item"
)

func TestFarmersFillComposters(t *testing.T) {
	s := newScene(t).floor()
	at, seeds := p3(0, 1, 2), slices.Repeat([]item.Stack{s.item("wheat_seeds", 1)}, 20)
	s.put(at, "composter")
	fills := func() int {
		s.news.happens, s.news.shown = nil, nil
		n := s.b.Compost(s.l.Level, at, seeds, nil)
		if len(s.news.happens) != 1 {
			t.Errorf("%d events for %d seeds", len(s.news.happens), n)
		}
		return n
	}
	if ready, ok := s.b.Composter(s.l.Level, at); ready || !ok {
		t.Errorf("an empty composter: ready %v, there %v", ready, ok)
	}
	used := fills()
	if used != 20 && s.text(at) != "composter[level=7]" || s.text(at) == "composter[level=0]" {
		t.Errorf("%d seeds in %s", used, s.text(at))
	}
	for range 20 {
		fills()
	}
	s.expect(at, "composter[level=7]")
	if n := fills(); n != 0 {
		t.Errorf("%d seeds go into a full composter", n)
	}
	if s.b.EmptyComposter(s.l.Level, at) {
		t.Error("it gives bone meal too early")
	}
	s.run(20)
	if ready, _ := s.b.Composter(s.l.Level, at); !ready {
		t.Error("it is never ready")
	}
	if n := s.b.Compost(s.l.Level, at, seeds, nil); n != 0 {
		t.Errorf("%d seeds go into one with bone meal", n)
	}
	if !s.b.EmptyComposter(s.l.Level, at) {
		t.Error("it keeps its bone meal")
	}
	s.expect(at, "composter[level=0]")
	s.put(at, "stone")
	if _, ok := s.b.Composter(s.l.Level, at); ok || s.b.Compost(s.l.Level, at, seeds, nil) != 0 || s.b.EmptyComposter(s.l.Level, at) {
		t.Error("a stone is a composter")
	}
}

type compostRefuses struct {
	Quiet
	after int // items that go in
}

func (x *compostRefuses) Composting(_ Place, _ item.Stack, _ *entity.Entity, layers *int32) bool {
	*layers = 1
	x.after--
	return x.after >= 0
}

func TestOthersRefuseWhatFarmersCompost(t *testing.T) {
	s := newScene(t).floor()
	at := p3(0, 1, 2)
	s.put(at, "composter")
	s.b.env.Listener = &compostRefuses{after: 3}
	if n := s.b.Compost(s.l.Level, at, slices.Repeat([]item.Stack{s.item("wheat_seeds", 1)}, 20), nil); n != 3 {
		t.Errorf("%d seeds are used up", n)
	}
	s.expect(at, "composter[level=3]")
}
