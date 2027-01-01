package being

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// Both streams of the generator can dress a mob.
var _, _ Numbers = (*random.Place)(nil), random.Source(nil)

type row struct {
	floats  []float32
	doubles []float64
}

func (r *row) Float() float32 { v := r.floats[0]; r.floats = r.floats[1:]; return v }
func (r *row) Double() float64 {
	v := r.doubles[0]
	r.doubles = r.doubles[1:]
	return v
}
func (*row) IntN(int32) int32 { return 0 }
func (*row) Bool() bool       { return false }

func TestSight(t *testing.T) {
	// The first two numbers of a cow of the game in the chunk 0 1 of the seed 1234 gave this bonus (lab a1 of the oracle).
	const want = 0.04248985020089125
	p := random.Hidden{High: 0x801bc97bf768dab0, Low: 0x48c569aa46fb5065, Code: 1838972122}.Place(1234, false, 0, 0, 16)
	p.IntN(1) // its coat
	p.IntN(2) // and its voice
	b := New("minecraft:cow", 11, 70, 28, 218.24242).Sight(&p, 16)
	a, _ := b.Tag().List("attributes")
	if a.Len() != 1 {
		t.Fatalf("%d attributes", a.Len())
	}
	sight := a.Items[0].(*nbt.Compound)
	id, _ := sight.String("id")
	base, _ := sight.Float64("base")
	l, _ := sight.List("modifiers")
	if id != "minecraft:follow_range" || base != 16 || l.Len() != 1 {
		t.Fatalf("%s %v with %d modifiers", id, base, l.Len())
	}
	if got, _ := l.Items[0].(*nbt.Compound).Float64("amount"); got != want {
		t.Errorf("the bonus is %v, want %v", got, want)
	}
	if left, _ := b.Tag().Bool("LeftHanded"); left {
		t.Error("the cow is left handed")
	}
	for f, want := range map[float32]bool{0: true, 0.0499: true, 0.05: false, 0.9: false} {
		b := New("minecraft:cow", 0, 0, 0, 0).Sight(&row{floats: []float32{f}, doubles: []float64{0.5, 0.25}}, 16)
		if got, _ := b.Tag().Bool("LeftHanded"); got != want {
			t.Errorf("%v: left handed %v", f, got)
		}
	}
}

func TestBeing(t *testing.T) {
	rider := New("minecraft:drowned", 1, 2, 3, 0)
	b := New("minecraft:zombie_nautilus", 1, 2, 3, 90).Base("minecraft:max_health", 30).Base("minecraft:max_health", 20).
		Modify("minecraft:knockback_resistance", "minecraft:random_spawn_bonus", 0.02, "add_value").PutBool("PersistenceRequired", true).Put("Health", float32(20)).Ride(rider)
	rider.Put("Health", float32(7)) // also after it sat down
	got, err := nbt.Parse(nbt.Format(b.Tag()))
	if err != nil {
		t.Fatal(err)
	}
	c := got.(*nbt.Compound)
	if kept, _ := c.Bool("PersistenceRequired"); !kept {
		t.Error("Put does not change what New gave")
	}
	if c.Has("UUID") {
		t.Error("a UUID that no seed rules")
	}
	l, _ := c.List("attributes")
	if l.Len() != 2 {
		t.Fatalf("attributes: %s", nbt.Format(l))
	}
	for i, want := range []float64{20, 0} {
		if base, _ := l.Items[i].(*nbt.Compound).Float64("base"); base != want {
			t.Errorf("the base of the attribute %d is %v, want %v", i, base, want)
		}
	}
	on, _ := c.List("Passengers")
	if on.Len() != 1 {
		t.Fatalf("%d riders", on.Len())
	}
	if health, _ := on.Items[0].(*nbt.Compound).Float64("Health"); health != 7 {
		t.Errorf("the rider has %v health", health)
	}
}
