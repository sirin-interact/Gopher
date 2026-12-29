package main

import (
	"bytes"
	"context"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestDifferences(t *testing.T) {
	model := []note{{Name: "ticks", Value: 40, Give: 2}, {Name: "block", Text: "stone"}, {Name: "gone", Value: missing}, {Name: "health", Value: 19}}
	for _, x := range []struct {
		other []note
		want  []string
	}{
		{model, nil},
		{[]note{{Name: "health", Value: 19}, {Name: "gone", Value: missing}, {Name: "ticks", Value: 42}, {Name: "block", Text: "stone"}}, nil},
		{[]note{{Name: "ticks", Value: 43}, {Name: "block", Text: "dirt"}, {Name: "gone", Value: 3}, {Name: "more", Text: "x"}}, []string{
			"ticks: 40, on the other 43", `block: "stone", on the other "dirt"`, "gone: -999, on the other 3", "health: 19, missing on the other", "more: x, only on the other"}},
	} {
		if got := differences(model, x.other); !slices.Equal(got, x.want) {
			t.Errorf("got %q, want %q", got, x.want)
		}
	}
}

func TestPlaces(t *testing.T) {
	s := &stage{lane: 2}
	if got, want := s.places("fill $8,-1,8 $9.5,0,-3 stone"), "fill 1032 -61 8 1033.5 -60 -3 stone"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestNotesWithTheSameName(t *testing.T) {
	s := &stage{}
	for range 3 {
		s.text("told", "x")
	}
	if s.notes[1].Name != "told #2" || s.notes[2].Name != "told #3" {
		t.Errorf("got %v", s.notes)
	}
}

func TestSeen(t *testing.T) {
	s := &stage{start: time.Now()}
	s.watch("keep_alive", func() []string { t.Error("asked for the values of a quiet packet"); return nil })
	s.watch("set_health", func() []string { return []string{"19.5", "20", "5"} })
	s.watch("set_health", func() []string { return []string{"18", "20", "5"} })
	s.watch("sound", func() []string { return []string{"entity.player.hurt"} })
	if got := s.health(); got != "19.50 18.00" {
		t.Errorf("health %q", got)
	}
	if got := s.told(0); got != "entity.player.hurt" {
		t.Errorf("told %q", got)
	}
	if s.mark(); len(s.seen()) != 0 {
		t.Error("a mark forgets what was before")
	}
}

func TestSceneNamesDiffer(t *testing.T) {
	names := map[string]bool{}
	for _, c := range scenes {
		if names[c.name] || strings.TrimSpace(c.name) == "" {
			t.Errorf("%q is there twice", c.name)
		}
		names[c.name] = true
	}
}

func TestWithoutServers(t *testing.T) {
	var said bytes.Buffer
	if err := run(context.Background(), []string{"-pack", "x.gvp"}, &said); err == nil || !strings.Contains(said.String(), "usage:") {
		t.Errorf("%v, %s", err, said.String())
	}
}
