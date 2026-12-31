package cmds

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// The parts of a game behave like those of the server where a command could tell the difference.
func TestFakes(t *testing.T) {
	g := gameWith(map[string]string{"data/minecraft/loot_table/entities/cow.json": `{}`})
	env := g.env()
	cow, alice, nether := g.spawn(0, 0, 1, 2, 3), g.join("Alice", 0, 0, 0, 0), g.levels[1]
	table, ok := env.Remains(cow)
	equal(t, "what a cow leaves", table, "minecraft:entities/cow")
	equal(t, "it leaves something", ok, true)
	_, ok = env.Remains(alice.body)
	equal(t, "a player leaves something", ok, false)

	moved := env.Mover.Teleport(cow, Place{Level: nether, Pos: geom.Vec3{X: 5}})
	if moved == cow || moved.ID == cow.ID || cow.Removed != entity.ChangedWorld || nether.Ents.ByID(moved.ID) != moved || g.levels[0].Ents.ByID(cow.ID) != nil {
		t.Error("the cow is not a new one in the other world")
	}
	if env.Mover.Teleport(alice.body, Place{Level: nether}) != alice.body || nether.Ents.ByID(alice.body.ID) != alice.body || g.levels[0].Ents.ByID(alice.body.ID) != nil {
		t.Error("a player changes with the world")
	}
	alice.body.Vehicle = moved.ID
	equal(t, "what Alice rides", env.Subject(alice.body).Vehicle().Type(), 0)
	if env.Subject(moved).Vehicle() != nil {
		t.Error("the cow rides, too")
	}

	data := compound(`{Tags:["a"],Rotation:[5f,6f],Motion:[0d,1d,0d]}`)
	pig, err := env.Spawner.Summon(nether, 1, geom.Vec3{Y: 5}, geom.Rot{Yaw: 7}, data)
	if err != nil {
		t.Fatal(err)
	}
	data.Put("Age", int32(5))
	if got := env.Entities.Save(pig); !nbt.Equal(got, compound(`{id:"minecraft:pig",UUID:[I;0,0,0,4],Pos:[0d,5d,0d],Motion:[0d,1d,0d],Rotation:[5f,6f],OnGround:0b,Tags:["a"]}`)) {
		t.Errorf("the pig is %s", nbt.Format(got))
	}

	stone := item.Stack{Item: 1, Count: 1}
	if env.Drops.DropItem(nether, geom.Vec3{}, geom.Vec3{}, item.Stack{}, 0) != nil || env.Drops.DropItem(nether, geom.Vec3{X: 1}, geom.Vec3{Y: 2}, stone, 10) == nil {
		t.Error("an empty stack was dropped, or a stone was not")
	}
	equal(t, "drops", len(g.drops), 1)
	equal(t, "drop", g.drops[0], drop{stone, geom.Vec3{X: 1}, geom.Vec3{Y: 2}, 10})
	for range 40 {
		g.Give(alice, item.Stack{Item: 4, Count: 1})
	}
	equal(t, "swords that did not fit", len(g.drops)-1, 4)

	at := geom.ChunkPos{X: 1}
	equal(t, "active", env.Active(nether, at), true)
	g.asleep[at] = true
	equal(t, "asleep", env.Active(nether, at), false)
	equal(t, "not loaded", env.Active(nether, geom.ChunkPos{X: 5}), false)
	equal(t, "a bar", env.Bars.SetBar("test:bar", true, 5), true)
	equal(t, "no bar", env.Bars.SetBar("test:none", true, 5), false)
	equal(t, "its size", *g.bars["test:bar"], bar{most: 5})
	env.Blocks.Place(nether, geom.BlockPos{}, command.Block{Data: nbt.NewCompound()}, true)
	if env.Blocks.Place(nether, geom.BlockPos{}, command.Block{State: 6}, false); g.chest(1, geom.BlockPos{}).Len() != chestSize {
		t.Error("a chest without slots")
	}
	equal(t, "other chests", blockEntity(g.levels[0], geom.BlockPos{}) == nil, true)
}
