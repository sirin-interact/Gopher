package game

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/server"
	"github.com/sirin-interact/gopher/internal/domain/block"
)

func TestTeamsBiomesAndCopiesOfEveryVersion(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, _ *host) {
		a, b, c := r.join("Alice"), r.join("Bob"), r.join("Carl")
		r.must("tp @a 8.5 4 8.5") // the first chunks around everybody have this place in them
		for _, x := range []*client{a, b, c} {
			x.confirm()
		}
		at := block.At(a.at())
		place := func(dx, dy, dz int32) string { return fmt.Sprintf("%d %d %d", at.X+dx, at.Y+dy, at.Z+dz) }
		says := func(line, want string) {
			t.Helper()
			if said := r.run(line); !strings.Contains(said, want) {
				t.Errorf("%s: %q", line, said)
			}
		}
		heard := func(x *client, what string) bool {
			return has(x, func(m *out.DisguisedChat) bool {
				return m.Text.Value == what && m.Target != nil && strings.Contains(plain(*m.Target), "Red")
			})
		}
		r.must("team add red Red")
		r.must("team join red Alice")
		r.must("team join red Bob")
		a.push(in.RunCommand{Line: "tm hello friends"})
		if a.settle(); !heard(a, "hello friends") || !heard(b, "hello friends") || heard(c, "hello friends") {
			t.Error("a message to the team goes astray")
		}

		says("stopwatch create test:run", "test:run")
		says("stopwatch create test:run", "already exists")
		says("stopwatch query test:run", "has run for ")
		says("execute if stopwatch test:run ..100", "passed")
		says("stopwatch query test:none", "does not exist")
		says("stopwatch restart test:run", "test:run")
		says("stopwatch remove test:run", "test:run")
		says("execute if stopwatch test:run ..100", "does not exist")

		says("fillbiome "+place(0, 0, 0)+" "+place(5, 5, 5)+" minecraft:desert", "biome entry/entries set")
		says("execute if biome "+place(1, 1, 1)+" minecraft:desert", "passed")
		says("fillbiome "+place(0, 0, 0)+" "+place(5, 5, 5)+" minecraft:plains replace minecraft:river", map[bool]string{true: "No biome entries", false: "0 biome entry"}[r.lang.Has("commands.fillbiome.no_changes")])

		r.must("setblock " + place(0, 0, 3) + " minecraft:gold_block")
		r.must("execute in minecraft:the_nether run forceload add 0 0")
		r.until("the nether", func() bool {
			return strings.Contains(r.run("execute in minecraft:the_nether if loaded 1 40 1"), "passed")
		})
		says("clone "+place(0, 0, 3)+" "+place(0, 0, 3)+" to minecraft:the_nether 1 40 1", "cloned 1")
		says("execute in minecraft:the_nether if block 1 40 1 minecraft:gold_block", "passed")
		says("clone from minecraft:the_nether 1 40 1 1 40 1 to minecraft:overworld "+place(0, 1, 3)+" strict replace move", "cloned 1")
		says("execute in minecraft:the_nether if block 1 40 1 minecraft:air", "passed")
		says("execute if block "+place(0, 1, 3)+" minecraft:gold_block", "passed")
		if r.data.Version.Protocol >= 777 {
			says("compute default float {type:\"constant\",value:2.5} 2", "returned value 2.5 (rounded to 5)")
		}
		if r.data.Version.Protocol >= 775 {
			says("swing Alice offhand", "Made Alice swing an arm")
			b.settle()
			if id := int32(a.person().body.ID); !has(b, func(m *out.Animation) bool { return m.ID == id && m.Code == out.SwingOff }) {
				t.Error("nobody sees the arm")
			}
			alice := a.person().body
			r.do(func() { alice.SetSinceSwing(1000) })
			says("swing Alice", "Made Alice swing an arm")
			r.do(func() {
				if reset := alice.SinceSwing() < 1000; reset != (r.data.Version.Protocol < 777) {
					t.Errorf("the swing took strength: %v", reset)
				}
			})
			if r.data.Version.Protocol >= 777 {
				says("swing Alice offhand stab 10", "Made Alice swing an arm")
				b.settle()
				if id := alice.ID; !has(b, func(m *out.ArmSwing) bool { return *m == out.ArmSwing{ID: int32(id), Off: true, Kind: 2, Ticks: 10} }) {
					t.Error("nobody sees the stab")
				}
			}
			says("swing @a", "Made 3 entities swing")
			r.must("summon minecraft:minecart " + place(0, 0, 0))
			says("swing @e[type=minecart]", "No living entities")
		}
	})
}

func TestStopwatchesRunOn(t *testing.T) {
	d := newDisk(testData())
	r := start(t, d, nil)
	r.must("stopwatch create test:run")
	r.stop(server.ExitOK)
	if saved, _ := d.saved("minecraft:stopwatches").Compound("stopwatches"); !saved.Has("test:run") {
		t.Fatalf("the file has %v", d.saved("minecraft:stopwatches"))
	}
	ran := func() int64 {
		saved, _ := d.saved("minecraft:stopwatches").Compound("stopwatches")
		n, _ := saved.Int64("test:run")
		return n
	}
	before := ran()
	start(t, d, nil).stop(server.ExitOK) // nobody asks for it meanwhile
	if after := ran(); after <= before {
		t.Errorf("the stopwatch stands at %d and then at %d", before, after)
	}
	r = start(t, d, nil)
	if said := r.run("stopwatch create test:run"); !strings.Contains(said, "already_exists") && !strings.Contains(said, "already exists") {
		t.Errorf("the stopwatch is gone: %s", said)
	}
}

func TestCommandsSeeTheVehicleOfAPlayer(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, _ *host) {
		r.join("Alice")
		if said := r.run("data get entity Alice RootVehicle"); !strings.Contains(said, "No elements") && !strings.Contains(said, "no elements") {
			t.Errorf("a player on foot: %s", said)
		}
		r.must("summon minecraft:horse 8 4 8 {Tags:[\"mount\"],Tame:1b}")
		r.must("ride Alice mount @e[tag=mount,limit=1]")
		if said := r.run("data get entity Alice RootVehicle.Entity.id"); !strings.Contains(said, "minecraft:horse") {
			t.Errorf("a rider: %s", said)
		}
		r.must("ride Alice dismount")
		if said := r.run("data get entity Alice RootVehicle"); strings.Contains(said, "minecraft:horse") {
			t.Errorf("after the ride: %s", said)
		}
	})
}
