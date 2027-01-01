package store

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/entity"
)

func player(i int) [16]byte { return [16]byte{byte(i), byte(i >> 8), byte(i >> 16), 7, 8: 0x80} }

// banned fills a list with as many players as a large network has thrown out.
func banned(b *testing.B, n int) *List {
	l, err := OpenList(filepath.Join(b.TempDir(), "banned-players.json"), BannedPlayers)
	must(b, err)
	entries := make([]listEntry, n)
	for i := range entries {
		entries[i].Access = port.Access{ID: entity.UUID(player(i)).String(), Name: fmt.Sprint("Player", i), Source: "Console", Reason: "Cheating <again>", Created: time.Unix(int64(i), 0)}
	}
	must(b, l.write(entries))
	must(b, l.Reload())
	return l
}

func BenchmarkBans(b *testing.B) {
	const n = 20000
	l := banned(b, n)
	stranger := entity.UUID(player(n + 1)).String()
	b.Run("Get", func(b *testing.B) {
		for b.Loop() {
			if _, ok := l.Get(stranger); ok {
				b.Fatal("a stranger is banned")
			}
		}
	})
	b.Run("Reload", func(b *testing.B) {
		for b.Loop() {
			must(b, l.Reload())
		}
	})
	b.Run("write", func(b *testing.B) {
		for b.Loop() {
			must(b, l.write(l.entries))
		}
	})
	b.Run("Put", func(b *testing.B) {
		l.WriteLater(func(func()) {}, func(error) {})
		for i := 0; b.Loop(); i++ {
			must(b, l.Put(port.Access{ID: entity.UUID(player(i % n)).String(), Name: "Somebody"}))
		}
	})
}

func BenchmarkNames(b *testing.B) {
	c, err := OpenNames(filepath.Join(b.TempDir(), "usercache.json"), 1000)
	must(b, err)
	c.WriteLater(func(func()) {}, func(error) {})
	for i := range 1000 {
		must(b, c.Add(player(i), fmt.Sprint("Player", i)))
	}
	b.Run("Find", func(b *testing.B) {
		for b.Loop() {
			c.Find("player0")
		}
	})
	b.Run("Name", func(b *testing.B) {
		for b.Loop() {
			c.Name(player(999))
		}
	})
	b.Run("join", func(b *testing.B) { // what one costs who joins, and the first question after that
		for i := 0; b.Loop(); i++ {
			c.Last(player(i % 1500))
			must(b, c.Add(player(i%1500), "Somebody"))
			c.Find("nobody")
		}
	})
}
