package cage

import (
	"math/rand/v2"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

func being(kind string) *nbt.Compound {
	return nbt.NewCompound().Put("entity", nbt.NewCompound().Put("id", kind))
}

func TestCage(t *testing.T) {
	dice := rand.New(rand.NewPCG(1, 2))
	list := &nbt.List{}
	list.Append(nbt.NewCompound().Put("weight", int32(3)).Put("data", being("minecraft:cow")))
	list.Append(nbt.NewCompound().Put("weight", int32(1)).Put("data", being("minecraft:pig")))
	c := Read(nbt.NewCompound().Put("Delay", int16(2)).Put("MinSpawnDelay", int16(4)).Put("MaxSpawnDelay", int16(4)).Put("SpawnPotentials", list))
	kinds, rests := map[string]int{}, 0
	answer := Born
	run := func(ticks int) (asked int) {
		for range ticks {
			c.Run(1, dice, func(x Inmate) Birth {
				name, _ := x.Being.String("id")
				kinds[name]++
				asked++
				return answer
			}, func() { rests++ })
		}
		return asked
	}
	if n := run(2); n != 0 {
		t.Errorf("%d come out too early", n)
	}
	if n := run(1); n != 4 || rests != 1 {
		t.Errorf("%d come out, %d rests", n, rests)
	}
	if n := run(4); n != 0 {
		t.Errorf("%d come out while it rests", n)
	}
	run(4000)
	if cows, pigs := kinds["minecraft:cow"], kinds["minecraft:pig"]; cows < 2*pigs || pigs == 0 {
		t.Errorf("%d cows and %d pigs", cows, pigs)
	}
	for answer = range Gone + 1 {
		c.wait, rests = 0, 0
		asked := run(1)
		want := map[Birth][2]int{NoRoom: {4, 0}, Crowded: {1, 1}, Refused: {4, 1}, Born: {4, 1}, Gone: {1, 0}}[answer]
		if got := [2]int{asked, rests}; got != want {
			t.Errorf("answer %d: asked and rested %v, want %v", answer, got, want)
		}
	}

	// What it saves, it reads again.
	saved := nbt.NewCompound()
	c.Save(saved)
	again := nbt.NewCompound()
	Read(saved).Save(again)
	if nbt.Format(saved) != nbt.Format(again) {
		t.Errorf("saves %s, then %s", nbt.Format(saved), nbt.Format(again))
	}
	if far := Read(nbt.NewCompound().Put("RequiredPlayerRange", int16(-20))); far.Players != -20 {
		t.Errorf("players count up to %d blocks", far.Players)
	}
	c.Put("minecraft:bat")
	if clear(kinds); c.Empty() || c.choice != nil {
		t.Errorf("one kind: %+v", c)
	}
	if !New().Empty() || !Read(nil).Empty() {
		t.Error("a new cage lets something out")
	}
}
