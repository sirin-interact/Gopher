package main

import (
	"encoding/binary"
	"fmt"
	"regexp"
	"slices"
	"sync"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

// pistonPackets collects what a bot hears of moving blocks.
type pistonPackets struct {
	names  []string // of the packets
	mu     sync.Mutex
	events int
	data   []string // what moves in the packets for one block
	chunk  []string // and in the chunks that came
}

var movingBlock = regexp.MustCompile(`(?s)blockState.*?minecraft:(\w+)`)

func (p *pistonPackets) record(state string, clientbound bool, packet []byte) {
	if state != "play" || !clientbound {
		return
	}
	id, _ := binary.Uvarint(packet)
	p.mu.Lock()
	defer p.mu.Unlock()
	found := func(to *[]string) {
		for _, m := range movingBlock.FindAllSubmatch(packet, -1) {
			*to = append(*to, string(m[1]))
		}
	}
	switch p.names[id] {
	case "block_event":
		p.events++
	case "block_entity_data":
		found(&p.data)
	case "level_chunk_with_light":
		found(&p.chunk)
	}
}

func (p *pistonPackets) seen() (events int, data, chunk []string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.events, slices.Clone(p.data), slices.Sorted(slices.Values(p.chunk))
}

// TestClientsSeePistons holds what clients get of moving blocks against recordings of Paper 26.4.1 and 1.21.11, where the same was built. Who has seen a piston begin gets
// its event and never the data of what it moves. Who comes while time stands still in the middle finds the data of every moving block in the chunk.
func TestClientsSeePistons(t *testing.T) { oldestAndNewest(t, testClientsSeePistons) }

func testClientsSeePistons(t *testing.T, k *kit) {
	r := k.start(t, k.folder(t, "view-distance=4\n"))
	r.command("forceload add -16 -16 31 31")
	r.says("to be force loaded")
	pistons := [][3]int{{0, -60, 3}, {0, -56, 6}, {0, -60, 19}}
	for _, line := range []string{
		"0 -60 3 sticky_piston[facing=east]", "1 -60 3 oak_planks", "2 -60 3 glass",
		"0 -56 6 sticky_piston[facing=east]", "1 -56 6 slime_block", "2 -56 6 stone", "1 -55 6 dirt", "1 -56 7 oak_stairs[facing=north]", "1 -57 6 slime_block",
		"0 -60 19 sticky_piston[facing=east]", "1 -60 19 piston[facing=up]", // one that is moved itself
	} {
		r.command("setblock " + line)
		r.says("Changed the block at ")
	}
	names := k.data.Packets["play.clientbound"]
	first := pistonPackets{names: names}
	alice := r.join(client.Options{Name: "Alice", View: 4, Record: first.record})
	alice.settles()
	r.command("tick freeze")
	r.says("The game is frozen")

	power := func(block string) {
		for _, p := range pistons {
			r.command(fmt.Sprintf("setblock %d %d %d %s", p[0]-1, p[1], p[2], block))
			r.says("Changed the block at ")
		}
	}
	step := func(ticks int) {
		r.command(fmt.Sprintf("tick step %d", ticks))
		r.says("Stepping ")
	}
	comes := func(name string, want ...string) {
		t.Helper()
		late := pistonPackets{names: names}
		b := r.join(client.Options{Name: name, View: 4, Record: late.record})
		b.settles()
		if _, _, chunk := late.seen(); !slices.Equal(chunk, want) {
			t.Errorf("%s finds these blocks on their way: %v, want %v", name, chunk, want)
		}
		b.Close()
		r.says(name + " left the game")
	}
	events := 0
	moved := func(what string) {
		t.Helper()
		events += len(pistons)
		alice.until("the pistons "+what, func() bool { n, _, _ := first.seen(); return n >= events })
	}

	power("redstone_block")
	step(1)
	moved("out")
	comes("Bob", "dirt", "glass", "oak_planks", "oak_stairs", "piston", "piston_head", "piston_head", "piston_head", "slime_block", "slime_block", "stone")
	arrived := func(x int32) { // of the two farthest blocks
		t.Helper()
		step(5)
		alice.seesBlock(geom.BlockPos{X: x, Y: -60, Z: 3}, "minecraft:oak_planks")
		alice.seesBlock(geom.BlockPos{X: x + 1, Y: -56, Z: 6}, "minecraft:stone")
		alice.seesBlock(geom.BlockPos{X: x, Y: -60, Z: 19}, "minecraft:piston")
	}
	arrived(2)
	power("air")
	step(1)
	moved("in")
	comes("Carol", "dirt", "oak_planks", "oak_stairs", "piston", "slime_block", "slime_block", "sticky_piston", "sticky_piston", "sticky_piston", "stone")
	arrived(1)
	comes("Dave")
	if n, data, _ := first.seen(); n != events || len(data) != 0 {
		t.Errorf("who saw it all got %d events, want %d, and these data, want none: %q", n, events, data)
	}
	r.stop()
	r.clean()
}
