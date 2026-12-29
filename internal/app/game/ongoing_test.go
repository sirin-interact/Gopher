package game

import (
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/plugapi"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

func TestFrozenTimeOfEveryVersion(t *testing.T) {
	inHaste(t, 4, func(t *testing.T, r *rig, h *host) {
		a := r.join("Alice")
		p := a.at()
		r.must("time set 1000")
		r.must("summon minecraft:pig ~5 ~20 ~")
		pig := r.being("pig")
		state := func() (height float64, now int64) {
			r.do(func() { height, now = pig.Body.Pos.Y, r.levels.info.GameTime })
			return height, now
		}
		r.must("tick freeze")
		if a.settle(); !last[*out.TickRate](a).Frozen {
			t.Error("the client is not told")
		}
		height, now := state()
		a.walk(0.2, 0, 0)
		a.wait(20)
		if h2, n2 := state(); h2 != height || n2 != now {
			t.Errorf("time goes on: from %v at %d to %v at %d", height, now, h2, n2)
		}
		if a.at().X == p.X {
			t.Error("players stand still, too")
		}
		b := r.join("Bob")
		if !last[*out.TickRate](b).Frozen {
			t.Error("somebody new does not know that time is frozen")
		}
		pace, err := h.core.TickPace()
		if err != nil || !pace.Frozen {
			t.Errorf("plugins hear %+v, %v", pace, err)
		}
		r.must("tick step 5")
		a.wait(20)
		if h2, n2 := state(); h2 >= height || n2 != now+5 {
			t.Errorf("after 5 steps: from %v at %d to %v at %d", height, now, h2, n2)
		}
		if ok, err := h.core.TickChange(uint8(plugapi.PaceChangeFrozen), 0); !ok || err != nil {
			t.Errorf("plugins cannot end it: %v, %v", ok, err)
		}
		_, now = state()
		r.must("tick sprint 200")
		r.until("the end of the sprint", func() bool { return r.log.count("print completed") > 0 })
		if _, n2 := state(); n2 < now+200 {
			t.Errorf("the sprint led from %d to %d", now, n2)
		}
		if _, err := h.core.TickChange(uint8(plugapi.PaceChangeRate), 0.1); err == nil {
			t.Error("a rate below 1 is possible")
		}
	})
}

func TestForcedChunks(t *testing.T) {
	d := newDisk(testData())
	far := geom.ChunkPos{X: 40, Z: -40}
	if _, err := d.levels.Open(t.Context()); err != nil {
		t.Fatal(err)
	}
	d.put(ticketData, nbt.NewCompound().Put("tickets", nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("type", "test:own").Put("level", int32(5)).Put("chunk_pos", []int32{1, 1}))))
	if err := d.levels.Close(); err != nil {
		t.Fatal(err)
	}

	r := start(t, d, nil)
	r.do(func() {
		if !r.chunks.Force(r.main().level, far, true) || r.chunks.Force(r.main().level, far, true) {
			t.Error("the chunk is not forced once")
		}
	})
	r.until("the chunk", func() (there bool) { r.do(func() { there = r.main().level.Blocks.Column(far) != nil }); return there })
	r.stop(0)
	if got := nbt.Format(d.saved(ticketData)); !strings.Contains(got, "[I;40,-40]") || !strings.Contains(got, "minecraft:forced") || !strings.Contains(got, "test:own") {
		t.Errorf("the file is %s", got)
	}

	r = start(t, d, nil)
	r.do(func() {
		if list := r.chunks.Forced(r.main().level); !slices.Equal(list, []geom.ChunkPos{far}) {
			t.Errorf("after a restart %v are forced", list)
		}
		r.chunks.Force(r.main().level, far, false)
	})
	r.stop(0)
	if got := nbt.Format(d.saved(ticketData)); strings.Contains(got, "minecraft:forced") {
		t.Errorf("the file is still %s", got)
	}
}

func TestSpreadOfEveryVersion(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, _ *host) {
		a, b := r.join("Alice"), r.join("Bob")
		if said := r.run("spreadplayers 200 200 20 60 false @a"); !strings.Contains(said, "pread 2") {
			t.Fatalf("it says %s", said)
		}
		for _, c := range []*client{a, b} {
			who := c.person()
			r.do(func() {
				if at := who.body.Body.Pos; at.X < 139 || at.X > 261 || at.Y != 4 {
					t.Errorf("%s is at %v", c.name, at)
				}
			})
		}
	})
}
