package client

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/tools/bots/layout"
	"github.com/sirin-interact/gopher/tools/bots/mini"
)

func TestBlockReachFromALedge(t *testing.T) {
	b := &Bot{}
	b.body.pos = geom.Vec3{Y: 0.25, Z: 0.5}
	below := geom.BlockPos{X: 2, Y: -3}
	if b.CanReach(below, geom.Up) || b.lookAt(center(below, geom.Up)) == nil {
		t.Fatal("the face is more than 4.5 blocks from the bot's eyes")
	}
	if !b.CanReach(geom.BlockPos{X: 2, Y: -2}, geom.Up) {
		t.Fatal("the closer face is within reach")
	}
	b.instantBuild = true
	if !b.CanReach(below, geom.Up) {
		t.Fatal("the same face is less than 5 blocks away in creative mode")
	}
}

// Servers disconnect players who send two positions between two ticks.
func TestLookingSendsNoPosition(t *testing.T) {
	d := mini.Data(mini.Newest)
	game, err := NewGame(d)
	if err != nil {
		t.Fatal(err)
	}
	var sent []string
	b := &Bot{game: game, state: layout.Play, threshold: -1, options: Options{Record: func(_ string, _ bool, packet []byte) {
		sent = append(sent, d.Packets["play.serverbound"][wire.NewReader(packet).VarInt()])
	}}}
	b.resetPlay()
	b.body.sinceSent = positionEvery
	for range 2 {
		if err := b.lookAt(geom.Vec3{X: 1, Z: 1}); err != nil {
			t.Fatal(err)
		}
	}
	b.report()
	if want := []string{"move_player_rot", "move_player_pos"}; !slices.Equal(sent, want) {
		t.Errorf("sent %q, want %q", sent, want)
	}
}
