package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
)

func TestVillagersWithoutDataWearTheClothesOfThePlains(t *testing.T) {
	b := newLab(t, nil)
	e := b.load(t, "villager", geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, "NoAI", int8(1))
	x := e.Logic.(*Mob).Nature.(*Villager)
	equal(t, "type", b.data.Reg[villagerTypes].Key(x.Type), "minecraft:plains")
	equal(t, "job", b.data.Reg[professions].Key(x.Job), "minecraft:none")
}
