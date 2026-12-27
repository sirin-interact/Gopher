package client

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/tools/bots/layout"
	"github.com/sirin-interact/gopher/tools/bots/mini"
)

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
