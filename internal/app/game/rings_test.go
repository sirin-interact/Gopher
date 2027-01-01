package game

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// TestBlocksRunInTheRingAroundThePlayers: machines run one chunk farther than beings, and both as far as the server sees, whatever a player
// wants to see itself.
func TestBlocksRunInTheRingAroundThePlayers(t *testing.T) {
	inHaste(t, 20, func(t *testing.T, r *rig, _ *host) {
		a := r.join("Alice")
		r.must("tp Alice 8 4 8")
		r.must("gamemode creative Alice")
		r.must("scoreboard objectives add n dummy")
		for _, c := range []struct{ view, simulation, sees, runs int }{{3, 3, 3, 3}, {3, 2, 3, 2}, {2, 3, 3, 2}, {3, 3, 2, 3}} {
			r.do(func() { realm{r.Game}.SetReach(r.main().level, int32(c.view), int32(c.simulation)) })
			a.push(in.Settings{ViewDistance: int8(c.sees)})
			a.settle()
			r.until("the chunks", func() (run bool) {
				r.do(func() { run = r.chunks.Works(r.main().level, geom.ChunkPos{X: int32(c.runs) + 1}) })
				return run
			})
			for d := range c.runs + 2 {
				r.must(fmt.Sprintf("setblock %d 4 11 repeating_command_block{auto:1b,Command:\"scoreboard players add #%d n 1\"}", d*16+8, d))
				r.must(fmt.Sprintf("summon armor_stand %d.5 20 5.5 {Tags:[d%d]}", d*16+8, d))
			}
			a.wait(30)
			for d := range c.runs + 2 {
				counted := r.score("n", fmt.Sprintf("#%d", d))
				fell := !strings.Contains(r.run(fmt.Sprintf("execute positioned %d.5 20 5.5 if entity @e[tag=d%d,distance=..1]", d*16+8, d)), "passed")
				if (counted > 10) != (d <= c.runs+1) || fell != (d <= c.runs) {
					t.Errorf("%+v, %d chunks away: a command block ran %d times, a stand fell: %v", c, d, counted, fell)
				}
				r.must(fmt.Sprintf("setblock %d 4 11 air", d*16+8))
			}
			r.must("kill @e[type=armor_stand]")
			r.must("scoreboard players reset * n")
		}
	})
}

// TestSimulationDistanceOfNewSettings reads the settings again while nobody moves.
func TestSimulationDistanceOfNewSettings(t *testing.T) {
	r := start(t, newDisk(testData()), nil)
	r.join("Alice")
	for _, runs := range []int{1, 3} {
		r.do(func() {
			before, next := r.opt, r.opt
			next.World = func(key.Key, string) World {
				w := usualWorld()
				w.Simulation = runs
				return w
			}
			r.Reconfigure(&before, &next, false)
		})
		r.until(fmt.Sprintf("%d chunks to run", runs), func() (right bool) {
			r.do(func() {
				l, at := r.main().level, r.people[0].body.Body.Pos.Chunk()
				at.X += int32(runs)
				right = r.chunks.Active(l, at) && !r.chunks.Active(l, geom.ChunkPos{X: at.X + 1, Z: at.Z})
			})
			return right
		})
	}
}
