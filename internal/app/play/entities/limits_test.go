package entities

import (
	"fmt"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// runTen lets ten chunks around every player run, as with the usual settings.
func (b *lab) runTen() { b.env.Runs = func(*Player) (all, spawn int32) { return 10, 10 } }

// TestPlayersShareTheMonstersAroundThem follows Paper 1.21.11 and 26.4.1, where players stood still on a plain at midnight.
func TestPlayersShareTheMonstersAroundThem(t *testing.T) {
	crowd := []geom.Vec3{{X: 5, Z: 30}, {X: 22, Z: 20}, {X: -40, Z: 46}, {X: 50, Z: 5}, {X: -30, Z: -10}, {X: 10, Z: -40}, {X: 31, Z: -25}, {X: -12, Z: 12}, {X: 44, Z: 40}, {X: -44, Z: -38}}
	for name, at := range map[string][]geom.Vec3{"one": crowd[:1], "ten in one chunk": make([]geom.Vec3, 10), "ten within 48 blocks": crowd, "3 chunks apart": {{X: -24}, {X: 24}}} {
		b := newNight(t, &decoy{})
		b.runTen()
		for i, at := range at {
			b.join(fmt.Sprint("Bot", i), at.X+0.5, 64, at.Z+0.5)
		}
		b.appearFor(1600)
		if near, all := b.monstersAround(geom.Vec3{}, 12); all < 70 || all > 75 || near != all {
			t.Errorf("%s: %d monsters, want 70 or a few more", name, all)
		}
	}
}

// TestWhoHasEnoughKeepsMonstersAway has a player with far more than enough monsters beside one who has none.
func TestWhoHasEnoughKeepsMonstersAway(t *testing.T) {
	b := newNight(t, &decoy{})
	b.runTen()
	p, _ := b.join("Anna", -159.5, 64, 0.5)
	b.join("Bela", 0.5, 64, 0.5)
	for i := range 200 {
		b.Spawn(b.level, b.Types.ID("minecraft:spider"), geom.Vec3{X: -185 + float64(i%5), Y: 64, Z: 2*float64(i/5) - 40}, Naturally)
	}
	b.appearFor(1600)
	home, near, far := entity.ChunkAt(p.Body.Pos), 0, 0
	for _, e := range append(b.of("zombie"), b.of("spider")...) {
		switch {
		case e.Body.Pos.X < -180:
		case entity.ChunkAt(e.Body.Pos).X < home.X+10:
			near++
		default:
			far++
		}
	}
	if near > 0 || far != 70 {
		t.Errorf("%d monsters appeared around the player who has enough, and %d around the other one", near, far)
	}
}

// TestShortSimulationKeepsTheLimit has as many monsters as usual in less land.
func TestShortSimulationKeepsTheLimit(t *testing.T) {
	b := newNight(t, &decoy{})
	b.env.Runs = func(*Player) (all, spawn int32) { return 5, 5 }
	b.env.Active = func(_ *tick.Level, p geom.ChunkPos) bool { return max(abs(p.X), abs(p.Z)) <= 5 }
	b.join("Anna", 0.5, 64, 0.5)
	b.appearFor(1600)
	if near, all := b.monstersAround(geom.Vec3{}, 5); near != 70 || all != 70 {
		t.Errorf("%d monsters where the land runs, %d in all", near, all)
	}
}

// TestShortSimulationUsesAllThatRuns: official servers with a simulation distance of 4 have 27 of 66 newcomers in the outermost ring of chunks, also at its corners.
func TestShortSimulationUsesAllThatRuns(t *testing.T) {
	b := newNight(t, &decoy{})
	b.env.Runs = func(*Player) (all, spawn int32) { return 4, 4 }
	b.env.Active = func(_ *tick.Level, p geom.ChunkPos) bool { return max(abs(p.X), abs(p.Z)) <= 4 }
	b.join("Anna", 8.5, 64, 8.5)
	outermost, corners := 0, 0
	for i := range 40 {
		b.appearFrom(i*40, 40)
		for _, e := range append(b.of("zombie"), b.of("spider")...) {
			p := entity.ChunkAt(e.Body.Pos)
			if max(abs(p.X), abs(p.Z)) == 4 {
				outermost++
			}
			if abs(p.X) == 4 && abs(p.Z) == 4 {
				corners++
			}
			b.exit(e, entity.Discarded)
		}
	}
	if outermost < 400 || corners < 40 {
		t.Errorf("%d appeared in the outermost chunks, %d of them in the corners", outermost, corners)
	}
}

// TestNobodyBeginsInTheOutermostRing follows Paper 1.21.11 and 26.4.1 with a view that is not longer than the simulation distance.
func TestNobodyBeginsInTheOutermostRing(t *testing.T) {
	b := newNight(t, &decoy{})
	b.env.Runs = func(*Player) (all, spawn int32) { return 4, 3 }
	b.env.Active = func(_ *tick.Level, p geom.ChunkPos) bool { return max(abs(p.X), abs(p.Z)) <= 4 }
	b.join("Anna", 8.5, 64, 8.5)
	for p, want := range map[geom.ChunkPos]bool{{X: 4}: false, {X: -4, Z: 2}: false, {X: 3}: true, {X: -3, Z: 3}: true} {
		came := 0
		for now := range uint64(2000) {
			came += len(b.comersOf(now, p))
		}
		equal(t, fmt.Sprint("groups that begin in ", p), came > 0, want)
	}
}

// TestStrollsBringNoMoreMonsters has a player who goes into another chunk in every other tick.
func TestStrollsBringNoMoreMonsters(t *testing.T) {
	for _, shared := range []bool{false, true} {
		b := newNight(t, &decoy{})
		b.runTen()
		b.rooms[0].set.Shared = shared
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for i := range 800 {
			b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: float64(i%4)*16 - 24, Y: 64, Z: 0.5}})
			b.appearFrom(i*2, 2)
		}
		if _, all := b.monstersAround(geom.Vec3{}, 12); all < 70 || all > 75 {
			t.Errorf("shared limits %v: %d monsters", shared, all)
		}
	}
}

// TestFarmsGiveAsMuchAsInGame removes every monster some ticks after it has come. On such a plain, Paper 1.21.11 and 26.4.1 fill the
// limit again in the tick after.
func TestFarmsGiveAsMuchAsInGame(t *testing.T) {
	for _, life := range []int{1, 5, 20} {
		b := newWild(t, oldBiome, &testSky{darkness: night})
		b.place(-192, -62, -192, 191, -62, 191, "stone")
		b.light(-64)
		b.runTen()
		b.join("Anna", 8.5, -61, 8.5)
		const ticks = 400
		came, due := 0, map[int][]*entity.Entity{}
		seen := map[entity.ID]bool{}
		for now := range ticks {
			for _, e := range due[now] {
				b.exit(e, entity.Discarded)
			}
			b.appearFrom(now, 1)
			for _, e := range append(b.of("zombie"), b.of("spider")...) {
				if !seen[e.ID] {
					seen[e.ID] = true
					came++
					due[now+life] = append(due[now+life], e)
				}
			}
		}
		if want := 70 * ticks / life; came < want*9/10 || came > want*11/10 {
			t.Errorf("%d monsters in %d ticks when each lives for %d, want about %d", came, ticks, life, want)
		}
	}
}
