package cmds

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
)

func TestPockets(t *testing.T) {
	g := newGame()
	c := New(g.env())
	src := c.ConsoleSource(false)
	at := geom.BlockPos{X: 1, Y: 2, Z: 3}
	_, err := c.blockPocket(src, at, "target")
	fails(t, "air", err, "commands.item.target.not_a_container")
	c.Run(src, "setblock 1 2 3 chest")
	chest, err := c.blockPocket(src, at, "source")
	if err != nil {
		t.Fatal(err)
	}
	alice := g.join("Alice", 0, 0, 0, 0)
	stone := item.Stack{Item: 1, Count: 5}
	for _, x := range []struct {
		name  string
		p     *pocket
		slots map[int]bool
	}{
		{"chest", chest, map[int]bool{-1: false, 0: true, 26: true, 27: false, command.SlotMainHand: false}},
		{"player", c.entityPocket(alice.body), map[int]bool{-1: false, 0: true, 35: true, 36: false, command.SlotOffHand: true, command.SlotHead: true, command.SlotBody: false, command.SlotEnder + 26: true, command.SlotHorse + 3: true, command.SlotHorse + 4: false}},
		{"cow", c.entityPocket(g.spawn(0, 0, 0, 0, 0)), map[int]bool{0: false, command.SlotMainHand: true, command.SlotFeet: true, command.SlotEnder: false}},
		{"lightning", c.entityPocket(g.spawn(5, 0, 0, 0, 0)), map[int]bool{0: false, command.SlotMainHand: false}},
	} {
		for n, want := range x.slots {
			equal(t, x.name+" takes it", x.p.set(n, stone), want)
			s, ok := x.p.get(n)
			equal(t, x.name+" has the slot", ok, want)
			equal(t, x.name+" has it", s == stone, want)
		}
	}
	equal(t, "in the hand", alice.bag.Get(0), stone)
	g.refuse = true
	equal(t, "refused", c.entityPocket(alice.body).set(0, item.Stack{}), false)
	equal(t, "still there", alice.bag.Get(0), stone)
}

func TestItemThatNobodyTakes(t *testing.T) {
	g := newGame()
	g.spawn(0, 0, 0, 0, 0)
	g.says(t, New(g.env()), "item replace entity @e hotbar.3 with stone", "commands.item.target.failed.known_item(chat.square_brackets(block.minecraft.stone))")
}
