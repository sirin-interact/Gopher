package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
)

// Clients complain about attributes that a kind of being does not have, such as the attack speed of a zombie with a sword.
func TestGearDoesNotAddAttributes(t *testing.T) {
	b := newLab(t, nil)
	cow, _ := b.put("cow", 0.5, 64, 0.5)
	p, _ := b.join("Anna", 3.5, 64, 0.5)
	speed := b.data.ID(attributes, "minecraft:attack_speed")
	for _, c := range []struct {
		name string
		l    *Living
		want bool
	}{{"cow", LivingOf(cow), false}, {"player", LivingOf(p.Entity), true}} {
		c.l.modify(modifier{Modifier: out.Modifier{Key: "minecraft:base_attack_speed", Amount: -2.4}, id: speed, worn: 1})
		told := false
		for _, x := range c.l.news(true) {
			told = told || x.ID == speed
		}
		equal(t, c.name+" has it", c.l.Has(speed), c.want)
		equal(t, "clients hear of that of a "+c.name, told, c.want)
	}
}
