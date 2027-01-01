package plugapi

import (
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

func TestWhatWorldsAreLike(t *testing.T) {
	r := newRig(t)
	features := nbt.NewList(nbt.String, "minecraft:vanilla", "minecraft:trade_rebalance")
	r.do(func() {
		for w, want := range []map[string]any{{
			"scale": 1.0, "logical": int32(64), "sky": int8(1), "ceiling": int8(0), "still": int8(0), "infiniburn": "", "anchors": int8(0), "raids": int8(1),
			"zombifies": int8(1), "hot": int8(0), "structures": int8(1), "bonusChest": int8(0), "features": features,
		}, {
			"scale": 1.0, "logical": int32(64), "sky": int8(0), "ceiling": int8(1), "still": int8(1), "infiniburn": "minecraft:infiniburn_nether", "anchors": int8(1),
			"raids": int8(0), "zombifies": int8(0), "hot": int8(1), "structures": int8(0), "bonusChest": int8(1), "features": features,
		}} {
			v, err := r.api.Core().WorldGet(int32(w), "dimension")
			if err != nil {
				t.Fatal(err)
			}
			about := v.(*nbt.Compound)
			if about.Len() != len(want) {
				t.Errorf("world %d is %s", w, nbt.Format(about))
			}
			for name, one := range want {
				if got, _ := about.Get(name); !nbt.Equal(got, one) {
					t.Errorf("%s of world %d is %v, want %v", name, w, got, one)
				}
			}
		}
	})
}

func TestClocksOfWorlds(t *testing.T) {
	r := newRig(t)
	r.do(func() {
		core := r.api.Core()
		if name, err := core.WorldGet(0, "defaultClock"); err != nil || name != "minecraft:overworld" {
			t.Errorf("the clock is %v, %v", name, err)
		}
		if none, err := core.WorldGet(1, "defaultClock"); err != nil || !nbt.Equal(none, nbt.NewCompound()) {
			t.Errorf("the nether has the clock %v, %v", none, err)
		}
		const field = "clock:minecraft:the_end"
		for _, x := range []struct {
			name string
			v    any
			want cmds.Clock
		}{
			{"ticks", int64(700), cmds.Clock{Ticks: 700}}, {"rate", float32(2.5), cmds.Clock{Ticks: 700, Rate: 2.5}},
			{"paused", int8(1), cmds.Clock{Ticks: 700, Rate: 2.5, Paused: true}}, {"ticks", int64(0), cmds.Clock{Rate: 2.5, Paused: true}},
		} {
			if err := core.WorldSet(0, field, nbt.NewCompound().Put(x.name, x.v)); err != nil {
				t.Error(err)
			}
			want := nbt.NewCompound().Put("ticks", x.want.Ticks).Put("rate", x.want.Rate).PutBool("paused", x.want.Paused)
			if got, err := core.WorldGet(0, field); err != nil || !nbt.Equal(got, want) {
				t.Errorf("after the change of %s: %v, %v, want %v", x.name, got, err, want)
			}
		}
		if c := r.ether.clocks[0]; c.Ticks != 500 {
			t.Errorf("the other clock is %+v", c)
		}
		for what, v := range map[string]any{
			"a time before the first day": nbt.NewCompound().Put("ticks", int64(-1)), "no rate": nbt.NewCompound().Put("rate", float32(0)),
			"an endless rate": nbt.NewCompound().Put("rate", math.Inf(1)), "a rate that is no number": nbt.NewCompound().Put("rate", math.NaN()), "a number alone": int64(5),
		} {
			r.wantErr(what, core.WorldSet(0, field, v), ErrArgument)
		}
		if none, err := core.WorldGet(0, "clock:my:own"); err != nil || !nbt.Equal(none, nbt.NewCompound()) {
			t.Errorf("an unknown clock is %v, %v", none, err)
		}
		r.wantErr("an unknown clock", core.WorldSet(0, "clock:my:own", nbt.NewCompound()), ErrUnsupported)
	})
}
