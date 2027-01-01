package scoreboard

import (
	"strconv"
	"testing"
)

func BenchmarkScoreOwners(b *testing.B) {
	board := New(nil)
	for i := range 32 {
		o := board.Add(Objective{Name: strconv.Itoa(i)})
		for j := range 1000 {
			board.SetScore(o, strconv.Itoa(j), Score{})
		}
	}
	b.ReportAllocs()
	for b.Loop() {
		if len(board.Owners()) != 1000 {
			b.Fatal("missing owners")
		}
	}
}

func BenchmarkResetOwner(b *testing.B) {
	board := New(nil)
	for i := range 1000 {
		board.Add(Objective{Name: strconv.Itoa(i)})
	}
	o := board.Objective("999")
	b.ReportAllocs()
	for b.Loop() {
		board.SetScore(o, "Steve", Score{})
		board.Reset(nil, "Steve")
	}
}
