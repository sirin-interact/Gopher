package loot

import (
	"math/rand/v2"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

func TestRefills(t *testing.T) {
	const hour = 3600 * 1000
	alice, bob, nobody := [16]byte{1}, [16]byte{2}, [16]byte{}
	how, dice := &Refills{On: true, Most: 2, Least: hour, Latest: 2 * hour}, rand.New(rand.NewPCG(1, 1))
	due := func(r *Refill, how *Refills, who [16]byte, now int64) bool {
		return r.Due(how, now) && r.Allows(how, who, now)
	}
	var never *Refill
	if due(never, how, alice, 5*hour) {
		t.Error("a chest without loot gets some")
	}
	if never.Filled(&Refills{}, "test:loot", 5, alice, 1, dice) != nil {
		t.Error("a chest is filled again although nobody wants that")
	}
	r := never.Filled(how, "test:loot", 5, alice, hour, dice)
	saved := nbt.NewCompound()
	r.Save(saved)
	if r = ReadRefill(saved, "test:loot", 0); r == nil || r.Seed != 0 {
		t.Fatalf("read %+v from %s", r, nbt.Format(saved))
	}
	for _, x := range []struct {
		who  [16]byte
		at   int64
		want bool
	}{{bob, 3 * hour / 2, false}, {alice, 9 * hour, false}, {bob, 9 * hour, true}} {
		if got := due(r, how, x.who, x.at); got != x.want {
			t.Errorf("due for %v at %d: %v", x.who, x.at/hour, got)
		}
	}
	if !due(r, &Refills{On: true, Most: -1, Again: true}, alice, 9*hour) || !due(r, &Refills{On: true, Most: -1, AgainAfter: 5 * hour}, alice, 9*hour) || due(r, &Refills{Most: -1}, bob, 9*hour) {
		t.Error("the settings for the same player or for no refills do not count")
	}
	r = r.Filled(how, "", 0, bob, 9*hour, dice)
	r = r.Filled(how, "", 0, nobody, 19*hour, dice)
	if due(r, how, [16]byte{3}, 99*hour) {
		t.Error("there is no limit")
	}
	if ReadRefill(nbt.NewCompound(), "test:loot", 7) != nil {
		t.Error("a chest that nobody has opened counts as filled")
	}
}
