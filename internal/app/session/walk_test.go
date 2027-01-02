package session

import (
	"fmt"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

func near(a, b geom.Vec3) bool { return a.Minus(b).Squared() < 1e-12 }

func TestTeleportIgnoresOlderMoves(t *testing.T) {
	r := newRig(t, nil)
	c := r.ready("Steve")
	c.moveTo(9, 64, 8)
	r.step()
	if c.pos().X != 9 {
		t.Fatalf("at %v", c.pos())
	}

	target := geom.Vec3{X: 40, Y: 70, Z: -20}
	c.Teleport(Place{Pos: target}, "COMMAND")
	c.moveTo(9.2, 64, 8)
	c.moveTo(9.4, 64, 8)
	r.step()
	sent := pick[*out.Position](c.read())
	if len(sent) != 1 || sent[0].Pos != target || sent[0].Relative != 0 {
		t.Fatalf("got %+v", sent)
	}
	c.push(in.TeleportDone{ID: sent[0].ID - 1, Pos: geom.Vec3{X: 9.4, Y: 64, Z: 8}})
	c.moveTo(9.6, 64, 8)
	r.step()
	if c.pos() != target {
		t.Fatalf("an old move or answer moved the player to %v", c.pos())
	}
	c.push(in.TeleportDone{ID: sent[0].ID, Pos: geom.Vec3{X: 40.1, Y: 70, Z: -20}})
	c.moveTo(40.3, 70, -20)
	r.step()
	if !near(c.pos(), geom.Vec3{X: 40.3, Y: 70, Z: -20}) {
		t.Errorf("at %v after the answer", c.pos())
	}
	if list := pick[*out.Position](c.read()); len(list) != 0 {
		t.Errorf("%d more teleports", len(list))
	}
}

func TestTeleportIsRepeatedUntilItIsConfirmed(t *testing.T) {
	r := newRig(t, nil)
	c := r.ready("Steve")
	target := geom.Vec3{X: 30, Y: 70, Z: 8}
	c.Teleport(Place{Pos: target}, "COMMAND")
	r.steps(resendAfter + 5)
	list := pick[*out.Position](c.read())
	if len(list) != 2 || list[1].Pos != target || list[1].ID != list[0].ID {
		t.Fatalf("got %d teleports", len(list))
	}
	c.moveTo(30.5, 70, 8)
	r.step()
	if c.pos() != target {
		t.Error("moved without an answer")
	}
	c.push(in.TeleportDone{ID: list[0].ID, Pos: target})
	c.moveTo(30.5, 70, 8)
	c.push(in.TeleportDone{ID: list[1].ID, Pos: target})
	r.step()
	if c.pos().X != 30.5 {
		t.Errorf("at %v", c.pos())
	}
}

// The answers of this client take longer than the server waits before it sends a teleport again.
func TestTeleportsWithALongDelay(t *testing.T) {
	const delay = resendAfter + 5
	r := newRig(t, nil)
	c := r.ready("Steve")
	target := geom.Vec3{X: 30, Y: 64, Z: 8}
	c.Teleport(Place{Pos: target}, "COMMAND")
	var answers [delay][]in.Message
	at := c.pos()
	for tick := range 4 * delay {
		c.push(answers[tick%delay]...)
		r.step()
		answers[tick%delay] = nil
		for _, m := range pick[*out.Position](c.read()) {
			at = m.Pos
			answers[tick%delay] = append(answers[tick%delay], in.TeleportDone{ID: m.ID, Pos: at})
		}
		at.X += 0.1
		answers[tick%delay] = append(answers[tick%delay], in.Move{Pos: at, HasPos: true, OnGround: true}, in.TickEnd{})
	}
	if c.pos().X < target.X+1 || c.Gone() {
		t.Errorf("stuck at %v, gone %v", c.pos(), c.Gone())
	}
}

func TestOldClientsDoNotSayWhereATeleportLeftThem(t *testing.T) {
	r := newRig(t, func(o *Options) { o.Data.Version.Protocol = 775 })
	c := r.ready("Steve")
	c.Teleport(Place{Pos: geom.Vec3{X: 30, Y: 70, Z: 8}}, "COMMAND")
	c.push(in.TeleportDone{ID: pick[*out.Position](c.read())[0].ID})
	c.moveTo(30.1, 70, 8)
	c.push(in.Move{Pos: geom.Vec3{X: 30.2, Y: 70, Z: 8}, HasPos: true}, in.Move{Pos: geom.Vec3{X: 30.3, Y: 70, Z: 8}, HasPos: true})
	r.step()
	if c.pos().X != 30.3 || c.Gone() {
		t.Errorf("at %v, gone %v", c.pos(), c.Gone())
	}
}

func TestRelativeTeleportSendsOffsets(t *testing.T) {
	r := newRig(t, nil)
	c := r.ready("Steve")
	c.Body().Body.Rot = geom.Rot{Yaw: 30, Pitch: 10}
	c.Teleport(Place{Pos: geom.Vec3{X: 10, Y: 70, Z: 8}, Rot: geom.Rot{Yaw: 40, Pitch: 5}, Relative: relativeX | relativeYaw | 32}, "COMMAND")
	m := pick[*out.Position](c.read())[0]
	if m.Pos != (geom.Vec3{X: 2, Y: 70, Z: 8}) || m.Rot != (geom.Rot{Yaw: 10, Pitch: 5}) || m.Relative != relativeX|relativeYaw|32 {
		t.Errorf("got %+v", m)
	}
	if b := c.Body(); b.Body.Pos.X != 10 || b.Next.Pos != b.Body.Pos || b.Body.Rot.Yaw != 40 {
		t.Errorf("the body is at %+v", b.Body)
	}
}

// TestClientsKeepTheirSpeedInPortals compares with what the official servers tell clients behind each kind of portal.
func TestClientsKeepTheirSpeedInPortals(t *testing.T) {
	for _, x := range []struct {
		cause, to string
		relative  int32
		rot       geom.Rot
	}{
		{"NETHER_PORTAL", "minecraft:the_nether", 504, geom.Rot{Yaw: 60}},
		{"END_GATEWAY", "minecraft:overworld", 504, geom.Rot{Yaw: 60}},
		{"END_PORTAL", "minecraft:the_end", 496, geom.Rot{Yaw: 90}},
		{"END_PORTAL", "minecraft:the_nether", 0, geom.Rot{Yaw: 90, Pitch: 10}},
		{"COMMAND", "minecraft:the_nether", 0, geom.Rot{Yaw: 90, Pitch: 10}},
	} {
		r := newRig(t, nil)
		c, to := r.ready("Steve"), r.game.level
		if x.to != "minecraft:overworld" {
			r.game.nether = r.addLevel(key.Key(x.to))
			to = r.game.nether
		}
		c.Body().Body.Rot = geom.Rot{Yaw: 30, Pitch: 10}
		c.Teleport(Place{Level: to, Pos: geom.Vec3{X: 1, Y: 70, Z: 2}, Rot: geom.Rot{Yaw: 90, Pitch: 10}}, x.cause)
		sent := pick[*out.Position](c.read())
		if len(sent) != 1 || sent[0].Pos != (geom.Vec3{X: 1, Y: 70, Z: 2}) || sent[0].Rot != x.rot || sent[0].Relative != x.relative {
			t.Errorf("%s to %s: %+v", x.cause, x.to, sent)
		}
		if b := c.Body(); b.Body.Pos.X != 1 || b.Body.Rot != (geom.Rot{Yaw: 90, Pitch: 10}) || c.Level() != to {
			t.Errorf("%s: the body is at %+v", x.cause, b.Body)
		}
	}
}

// TestPearlsKeepWhereOneLooks counts on what the official servers send when a pearl lands, in the same world and in another one.
func TestPearlsKeepWhereOneLooks(t *testing.T) {
	for protocol, want := range map[int32]int32{protocol26_3 - 1: 504, protocol26_3: 24} {
		r := newRig(t, func(o *Options) { o.Data.Version.Protocol = protocol })
		c := r.ready("Steve")
		r.game.nether = r.addLevel("minecraft:the_nether")
		for _, to := range []*tick.Level{r.game.level, r.game.nether} {
			c.Teleport(Place{Level: to, Pos: geom.Vec3{X: 1, Y: 70, Z: 2}, Rot: c.Body().Body.Rot}, "ENDER_PEARL")
			sent := pick[*out.Position](c.read())
			if len(sent) != 1 || sent[0].Pos != (geom.Vec3{X: 1, Y: 70, Z: 2}) || sent[0].Rot != (geom.Rot{}) || sent[0].Relative != want {
				t.Errorf("protocol %d: %+v, want %d", protocol, sent, want)
			}
		}
	}
}

// TestPlacesInOtherWorldsAreWhole lets a plugin send somebody by offsets, which mean nothing to a client in a new world.
func TestPlacesInOtherWorldsAreWhole(t *testing.T) {
	r := newRig(t, nil)
	c := r.ready("Steve")
	r.game.nether = r.addLevel("minecraft:the_nether")
	c.Teleport(Place{Level: r.game.nether, Pos: geom.Vec3{X: 1, Y: 70, Z: 2}, Relative: AllRelative}, "PLUGIN")
	sent := pick[*out.Position](c.read())
	if len(sent) != 1 || sent[0].Pos != (geom.Vec3{X: 1, Y: 70, Z: 2}) || sent[0].Relative != 504 {
		t.Errorf("sent %+v", sent)
	}
}

// TestAnswersToTeleportsLiftNobody sends what clients of 1.21.11 answer: their place, as if they were in the air.
func TestAnswersToTeleportsLiftNobody(t *testing.T) {
	for height, want := range map[float64]bool{floor: true, floor + 3: false} {
		r := newRig(t, nil)
		c := r.ready("Steve")
		at := geom.Vec3{X: 5.5, Y: height, Z: 8}
		c.Body().Body.OnGround = true
		c.Teleport(Place{Pos: at}, "COMMAND")
		c.push(in.TeleportDone{ID: c.walk.last, Pos: at})
		c.push(in.Move{Pos: at, HasPos: true, HasRot: true}, in.TickEnd{})
		r.step()
		if c.walk.pending != 0 || c.Body().Body.OnGround != want {
			t.Errorf("at %v: waits for %d, on the ground %v", height, c.walk.pending, c.Body().Body.OnGround)
		}
		c.push(in.Move{Pos: at, HasPos: true}, in.TickEnd{}) // any other time it means what it says
		r.step()
		if c.Body().Body.OnGround {
			t.Errorf("at %v: on the ground although the client is not", height)
		}
	}
}

func TestMovesTheServerRefuses(t *testing.T) {
	wall := func(_ *entity.Entity, by geom.Vec3) Step {
		return Step{Got: geom.Vec3{X: min(by.X, 0.5)}, Loaded: true}
	}
	for _, test := range []struct {
		name    string
		prepare func(*rig, *client)
		to      geom.Vec3
		allowed bool
	}{
		{"a step", nil, geom.Vec3{X: 9, Y: 64, Z: 8}, true},
		{"nine blocks", nil, geom.Vec3{X: 17, Y: 64, Z: 8}, true},
		{"eleven blocks", nil, geom.Vec3{X: 19, Y: 64, Z: 8}, false},
		{"eleven blocks at speed", func(_ *rig, c *client) { c.Body().Body.Vel.X = 6 }, geom.Vec3{X: 19, Y: 64, Z: 8}, true},
		{"eleven blocks gliding", func(_ *rig, c *client) { c.Body().Body.Pose = poseGliding }, geom.Vec3{X: 19, Y: 64, Z: 8}, true},
		{"a higher limit", func(r *rig, _ *client) { r.Change(func(s *Settings) { s.MovedTooQuickly = 20 }) }, geom.Vec3{X: 19, Y: 64, Z: 8}, true},
		{"through a wall", func(r *rig, _ *client) { r.game.step = wall }, geom.Vec3{X: 9, Y: 64, Z: 8}, false},
		{"along a wall", func(r *rig, _ *client) { r.game.step = wall }, geom.Vec3{X: 8.6, Y: 64, Z: 8.1}, true},
		{"through a wall in creative mode", func(r *rig, c *client) { r.game.step = wall; c.SetMode(creative) }, geom.Vec3{X: 9, Y: 64, Z: 8}, true},
		{"out of a block", func(r *rig, _ *client) {
			r.game.step = func(*entity.Entity, geom.Vec3) Step { return Step{Stuck: true, Loaded: true} }
		}, geom.Vec3{X: 9, Y: 64, Z: 8}, true},
		{"into a block", func(r *rig, _ *client) {
			r.game.step = func(_ *entity.Entity, by geom.Vec3) Step { return Step{Got: by, Blocked: true, Loaded: true} }
		}, geom.Vec3{X: 9, Y: 64, Z: 8}, false},
		{"into a block as a spectator", func(r *rig, c *client) {
			r.game.step = func(_ *entity.Entity, by geom.Vec3) Step { return Step{Got: by, Blocked: true, Loaded: true} }
			c.SetMode(spectator)
		}, geom.Vec3{X: 9, Y: 64, Z: 8}, true},
		{"next to a missing chunk", func(r *rig, _ *client) {
			r.game.step = func(*entity.Entity, geom.Vec3) Step { return Step{} }
		}, geom.Vec3{X: 9, Y: 64, Z: 8}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := newRig(t, nil)
			c := r.ready("Steve")
			if test.prepare != nil {
				test.prepare(r, c)
				c.read()
			}
			c.moveTo(test.to.X, test.to.Y, test.to.Z)
			r.step()
			back := pick[*out.Position](c.read())
			if test.allowed && (c.pos() != test.to || len(back) != 0) || !test.allowed && (c.pos() != geom.Vec3{X: 8, Y: 64, Z: 8} || len(back) != 1) {
				t.Errorf("at %v, %d corrections", c.pos(), len(back))
			}
		})
	}
}

// A client whose connection was stuck for a while sends everything at once that it has done meanwhile.
func TestLateMoves(t *testing.T) {
	const speed, late = 2.1, 12
	for _, silent := range []bool{false, true} {
		r := newRig(t, nil)
		c := r.ready("Steve")
		for range 3 * late {
			if !silent {
				c.push(in.Move{Pos: c.pos(), HasPos: true}, in.TickEnd{})
			}
			r.time.Add(int64(50 * time.Millisecond))
			r.step()
		}
		from := c.pos()
		for i := range late {
			c.moveTo(from.X+speed*float64(i+1), from.Y, from.Z)
		}
		r.step()
		if got := near(c.pos(), geom.Vec3{X: from.X + speed*late, Y: from.Y, Z: from.Z}); got != silent {
			t.Errorf("silent %v: came to %v", silent, c.pos())
		}
	}
}

func TestMissingChunksCannotBeEntered(t *testing.T) {
	r := newRig(t, nil)
	c := r.ready("Steve")
	c.Teleport(Place{Pos: geom.Vec3{X: 127, Y: 64, Z: 8}}, "COMMAND")
	c.confirm()
	r.step()
	c.moveTo(128.5, 64, 8)
	r.step()
	if c.pos().X != 127 {
		t.Errorf("at %v", c.pos())
	}
}

func TestWaitingForTheChunkAfterATeleport(t *testing.T) {
	r := newRig(t, nil)
	r.game.step = func(*entity.Entity, geom.Vec3) Step { return Step{} }
	c := r.ready("Steve")
	target := geom.Vec3{X: 5000, Y: 64, Z: 8}
	c.Teleport(Place{Pos: target}, "COMMAND")
	for range 10 {
		c.confirm()
		c.moveTo(target.X, target.Y, target.Z)
		r.step()
	}
	if n := len(pick[*out.Position](c.got)); n != 2 || c.pos() != target || c.walk.pending != 0 {
		t.Errorf("%d teleports, at %v, waiting for %d", n, c.pos(), c.walk.pending)
	}
	c.moveTo(target.X+0.2, target.Y, target.Z)
	r.step()
	if c.pos() != target {
		t.Error("walked in a chunk that is not there")
	}
}

func TestBadMovesEndTheSession(t *testing.T) {
	here := geom.Vec3{X: 8, Y: 64, Z: 8}
	for name, list := range map[string][]in.Message{
		"not a number":           {in.Move{Pos: geom.Vec3{X: math.NaN()}, HasPos: true}},
		"infinite pitch":         {in.Move{Rot: geom.Rot{Pitch: float32(math.Inf(1))}, HasRot: true}},
		"infinite answer":        {in.TeleportDone{ID: 9, Pos: geom.Vec3{Z: math.Inf(-1)}}},
		"two positions per tick": {in.Move{Pos: here, HasPos: true}, in.Move{HasRot: true}, in.Move{Pos: here, HasPos: true}},
	} {
		r := newRig(t, nil)
		c := r.ready("Steve")
		c.push(list...)
		r.step()
		if c.ended() != badMove {
			t.Errorf("%s: ended with %q", name, c.ended())
		}
	}
	r := newRig(t, nil)
	c := r.ready("Steve")
	for range 5 {
		c.push(in.Move{Pos: here, HasPos: true}, in.TickEnd{})
	}
	if r.step(); c.Gone() {
		t.Errorf("five client ticks at once end the session: %q", c.ended())
	}
}

// TestForgivenMovesToNoNumber: a plugin may let somebody stay who sends such a move, but nobody goes there.
func TestForgivenMovesToNoNumber(t *testing.T) {
	for _, follows := range []bool{false, true} {
		r := newRig(t, nil)
		c := r.ready("Steve")
		before, asked := c.Body().Body, 0
		r.plugin.kicking = func(_ *Player, why *text.Text) bool { asked++; return plainText(*why) != badMove }
		if follows {
			r.plugin.moving = func(_ *Player, to *Place) bool {
				if !finite(to.Pos.X, to.Pos.Y, to.Pos.Z, float64(to.Rot.Yaw), float64(to.Rot.Pitch)) {
					t.Errorf("plugins hear of a move to %+v", to)
				}
				return true
			}
		}
		for _, m := range []in.Move{
			{Pos: geom.Vec3{X: math.NaN(), Y: 64, Z: 8}, HasPos: true, OnGround: true},
			{Pos: geom.Vec3{X: 8, Y: math.Inf(1), Z: 8}, HasPos: true},
			{Rot: geom.Rot{Yaw: float32(math.NaN())}, HasRot: true, OnGround: true},
			{Pos: geom.Vec3{X: 8, Y: 64, Z: 8}, Rot: geom.Rot{Pitch: float32(math.Inf(-1))}, HasPos: true, HasRot: true, OnGround: true},
		} {
			if err := c.PushMove(m); err != nil {
				t.Fatal(err)
			}
			c.push(in.TickEnd{})
			r.step()
		}
		if now := c.Body().Body; c.Gone() || asked != 4 || now.Pos != before.Pos || now.Rot != before.Rot {
			t.Errorf("gone %v after %d questions, at %v with %v", c.Gone(), asked, now.Pos, now.Rot)
		}
		c.moveTo(9, 64, 8)
		if r.step(); c.pos() != (geom.Vec3{X: 9, Y: 64, Z: 8}) {
			t.Errorf("afterwards the player stays at %v", c.pos())
		}
	}
}

func TestMovesCountOnceTheWorldIsShown(t *testing.T) {
	r := newRig(t, nil)
	c := r.join("Steve")
	c.confirm()
	c.moveTo(9, 64, 8)
	c.push(in.UseOn{Seq: 1})
	r.step()
	if c.pos().X != 8 {
		t.Error("moved behind the loading screen")
	}
	r.steps(patience)
	c.moveTo(9, 64, 8)
	r.step()
	if c.pos().X != 9 {
		t.Error("the player has to wait for ever")
	}
	if n := len(pick[*out.BlockAck](c.read())); n != 0 {
		t.Errorf("%d confirmed clicks behind the loading screen", n)
	}
}

func TestFloatingEndsTheSession(t *testing.T) {
	float := func(r *rig, c *client, ticks int) {
		for i := 0; i < ticks && !c.Gone(); i++ {
			c.push(in.Move{Pos: geom.Vec3{X: 8, Y: 80, Z: 8 + float64(i%2)}, HasPos: true}, in.TickEnd{})
			r.step()
		}
	}
	start := func(change func(*rig)) (*rig, *client) {
		r := newRig(t, nil)
		change(r)
		c := r.ready("Steve")
		c.Teleport(Place{Pos: geom.Vec3{X: 8, Y: 80, Z: 8}}, "COMMAND")
		c.confirm()
		r.step()
		return r, c
	}
	r, c := start(func(*rig) {})
	if float(r, c, longestFloat-2); c.Gone() {
		t.Fatal("too early")
	}
	if float(r, c, 5); c.ended() != "multiplayer.disconnect.flying" {
		t.Errorf("ended with %q", c.ended())
	}
	r, c = start(func(*rig) {})
	for i := 0; i < longestFloat+5 && !c.Gone(); i++ {
		c.moveTo(8, 80, 8)
		r.step()
	}
	if c.ended() != "multiplayer.disconnect.flying" {
		t.Errorf("a client that lies about the ground: ended with %q", c.ended())
	}
	r, c = start(func(*rig) {})
	boat := &entity.Entity{ID: 100, Type: cowType, Body: entity.Body{Pos: geom.Vec3{X: 8, Y: 79.5, Z: 8}}}
	r.game.level.Ents.Add(boat)
	for range longestFloat + 5 {
		c.moveTo(8, 80, 8)
		r.step()
	}
	if c.Gone() {
		t.Error("kicked for standing on an entity")
	}
	c.push(in.Move{Pos: geom.Vec3{X: 8, Y: 81, Z: 8}, HasPos: true}, in.TickEnd{})
	r.step()
	r.game.deadly = true
	for i := 0; i < 2*longestFloat && !c.Gone(); i++ {
		c.push(in.Move{Pos: c.pos(), HasPos: true}, in.TickEnd{})
		r.step()
	}
	if c.Gone() {
		t.Errorf("somebody who died in the air is kicked: %q", c.ended())
	}
	r, c = start(func(*rig) {})
	float(r, c, longestFloat-2)
	c.Lands() // as plugins do
	if float(r, c, longestFloat-2); c.Gone() {
		t.Error("the time has not begun again")
	}
	r, c = start(func(r *rig) { r.game.floats = true })
	if float(r, c, 100); c.Gone() {
		t.Error("somebody who can fly was kicked")
	}
	r, c = start(func(r *rig) { r.Change(func(s *Settings) { s.AllowFlight = true }) })
	if float(r, c, 100); c.Gone() {
		t.Error("kicked although flying is allowed")
	}
}

func TestOnlyOthersHoldAPlayerInACrowd(t *testing.T) {
	r := newRig(t, nil)
	x := entity.NewIndex("minecraft:overworld")
	r.game.level.Ents = x
	c := r.ready("Steve")
	c.body.Body.Pos = geom.Vec3{X: 8, Y: 80, Z: 8}
	x.Moved(c.body)
	for i := range 200 { // enough for the store to cut the chunk into tiles
		x.Add(&entity.Entity{ID: entity.ID(1000 + i), Type: cowType, Body: entity.Body{Pos: geom.Vec3{X: 1 + float64(i%5), Y: 60, Z: 1}, Size: entity.Size{Width: 0.9, Height: 1.4}}})
	}
	if c.stands() {
		t.Error("nothing is below, but the player stands")
	}
	boat := x.ByID(1003)
	boat.Body.Pos = geom.Vec3{X: 8.5, Y: 78.3, Z: 8}
	x.Moved(boat)
	if !c.stands() {
		t.Error("the player does not stand on what has just come")
	}
	boat.Body.Pos.Y = 77
	x.Stir()
	if c.stands() {
		t.Error("the player stands on what has just sunk")
	}
}

func TestMovementInboxStillWalksAhead(t *testing.T) {
	r := newRig(t, nil)
	c := r.ready("Steve")
	c.body.Body.OnGround = true
	to := c.pos()
	to.X++
	if err := c.PushMove(in.Move{Pos: to, HasPos: true, OnGround: true}); err != nil {
		t.Fatal(err)
	}
	c.push(in.TickEnd{}, in.Swing{})
	if x := c.stroll(0); !x.crossed || x.done || c.pos() != to {
		t.Fatalf("stroll %+v, at %v, want %v", x, c.pos(), to)
	}
	if len(c.rest) != 1 {
		t.Fatalf("unhandled messages: %v", c.rest)
	}
	if _, ok := c.rest[0].(in.Swing); !ok {
		t.Error("the swing should wait for the player's turn")
	}
}

func TestWorkersStopAtTheFirstMoveThatNeedsAListener(t *testing.T) {
	r := newRig(t, nil)
	a, b := r.ready("Alex"), r.ready("Steve")
	a.body.Body.OnGround, b.body.Body.OnGround = true, true
	r.strict = true
	start := a.pos()
	near, far := start, start
	near.X += 1.0 / 16 // exactly the distance below which moves accumulate
	far.X += 1.0 / 8
	var heard []Place
	r.plugin.moving = func(p *Player, to *Place) bool {
		if p != a.Player || p.body.Body.Pos != near {
			t.Errorf("the listener sees %s at %v", p.Login(), p.body.Body.Pos)
		}
		heard = append(heard, *to)
		return false
	}
	a.moveTo(near.X, near.Y, near.Z)
	if err := a.PushMove(in.Move{Pos: far, HasPos: true, OnGround: true}); err != nil {
		t.Fatal(err)
	}
	a.push(in.TickEnd{}, in.Swing{})
	b.push(in.Move{HasRot: true, Rot: geom.Rot{Yaw: 10}, OnGround: true}, in.TickEnd{})
	for i := range r.Items(&r.tick) {
		r.Ahead(&r.tick, 0, i)
	}
	if len(heard) != 0 || a.pos() != near || a.walk.told != start || len(a.rest) != 3 || a.walk.steps != 0 {
		t.Fatalf("before the turn: heard %v, at %v, told %v, rest %v, steps %d", heard, a.pos(), a.walk.told, a.rest, a.walk.steps)
	}
	if b.Body().Body.Rot.Yaw != 10 || b.begun || b.walk.toldAngle.Yaw != 0 {
		t.Fatalf("the other player did not finish on the worker: %+v", b.walk)
	}
	r.Run(&r.tick)
	if len(heard) != 1 || heard[0].Pos != far || a.pos() != near || a.walk.told != near || a.walk.pending == 0 || a.Gone() {
		t.Fatalf("after cancellation: heard %v, at %v, walk %+v", heard, a.pos(), a.walk)
	}
	// A further turn crosses the threshold even though it is small by itself.
	r.plugin.moving = func(p *Player, to *Place) bool {
		heard = append(heard, *to)
		return true
	}
	b.push(in.Move{HasRot: true, Rot: geom.Rot{Yaw: 11}, OnGround: true}, in.TickEnd{})
	r.step()
	if len(heard) != 2 || heard[1].Rot.Yaw != 11 || b.walk.toldAngle.Yaw != 11 {
		t.Fatalf("after turning: heard %v, walk %+v", heard, b.walk)
	}
}

func TestWorkersLeaveTickEndHandlersInOrder(t *testing.T) {
	r := newRig(t, nil)
	c := r.ready("Steve")
	c.body.Body.OnGround = true
	var at []float64
	Handle(r.Service, func(p *Player, _ in.TickEnd) {
		at = append(at, p.Body().Body.Pos.X)
	})
	c.moveTo(9, 64, 8)
	c.moveTo(10, 64, 8)
	for i := range r.Items(&r.tick) {
		r.Ahead(&r.tick, 0, i)
	}
	if len(at) != 0 || c.pos().X != 9 || len(c.rest) != 3 {
		t.Fatalf("before the turn: heard %v, at %v, rest %v", at, c.pos(), c.rest)
	}
	r.Run(&r.tick)
	if !slices.Equal(at, []float64{9, 10}) || c.walk.steps != 0 {
		t.Fatalf("after the turn: heard %v, steps %d", at, c.walk.steps)
	}
}

func TestWalkingDoesNotAllocate(t *testing.T) {
	if raceEnabled {
		t.Skip("the race detector allocates")
	}
	r := newRig(t, nil)
	c := r.ready("Steve")
	var there, back in.Message = in.Move{Pos: geom.Vec3{X: 9, Y: 64, Z: 8}, HasPos: true, OnGround: true}, in.Move{Pos: geom.Vec3{X: 8, Y: 64, Z: 8}, HasPos: true, OnGround: true}
	var end in.Message = in.TickEnd{}
	walk := func() {
		for _, m := range [...]in.Message{there, end, back, end} {
			c.Push(m)
		}
		r.run(r.Service)
	}
	walk()
	walk()
	if n := testing.AllocsPerRun(100, walk); n != 0 || c.Gone() || c.pos().X != 8 {
		t.Errorf("%v allocations, gone %v, at %v", n, c.Gone(), c.pos())
	}
}

// One in eight players moves far enough to fire an event. The rest take small steps.
func BenchmarkPlayerMoveListener(b *testing.B) {
	const players = 2 * playersPerItem
	r := newRig(b, func(o *Options) { o.Settings.Max = players })
	var clients [players]*client
	for i := range clients {
		clients[i] = r.ready(fmt.Sprintf("P%d", i))
		clients[i].Body().Body.OnGround = true
	}
	heard, turns := 0, 0
	r.plugin.moving = func(*Player, *Place) bool { heard++; return true }
	move := func(x float64) in.Message {
		return in.Move{Pos: geom.Vec3{X: x, Y: 64, Z: 8}, HasPos: true, OnGround: true}
	}
	back, near, far := move(8), move(8+1.0/32), move(8+1.0/8)
	var end in.Message = in.TickEnd{}
	b.ReportAllocs()
	b.ResetTimer()
	for n := range b.N {
		for i, c := range clients {
			m := back
			if n%2 == 0 {
				m = near
				if i%8 == 0 {
					m = far
				}
			}
			if c.Push(m) != nil || c.Push(end) != nil {
				b.Fatal("input rejected")
			}
		}
		r.run(r.Service)
		for _, s := range r.strolls {
			if !s.done {
				turns++
			}
		}
	}
	b.ReportMetric(float64(turns)/float64(b.N), "turns/op")
	b.ReportMetric(float64(heard)/float64(b.N), "events/op")
}

func TestDeadlyStep(t *testing.T) {
	r := newRig(t, nil)
	c := r.ready("Steve")
	r.game.deadly = true
	for range 2 * longestFloat {
		c.push(in.Move{Pos: c.pos(), HasPos: true}, in.TickEnd{})
		r.step()
	}
	if n := len(pick[*out.Position](c.read())); n != 0 || c.Gone() {
		t.Errorf("%d corrections for the dead, gone %v", n, c.Gone())
	}
}

func TestRidersOnlyTurn(t *testing.T) {
	r := newRig(t, nil)
	c := r.ready("Steve")
	cow := &entity.Entity{ID: 100, Type: cowType, Riders: []entity.ID{c.Body().ID}}
	cow.Body.Pos = c.pos()
	r.game.level.Ents.Add(cow)
	c.Body().Vehicle = cow.ID
	c.push(in.Move{Pos: geom.Vec3{X: 9, Y: 64, Z: 8}, Rot: geom.Rot{Yaw: 270, Pitch: 120}, HasPos: true, HasRot: true}, in.TickEnd{})
	r.step()
	if b := c.Body().Body; b.Pos.X != 8 || b.Rot.Yaw != -90 || b.Rot.Pitch != 90 || b.HeadYaw != -90 {
		t.Errorf("got %+v", b)
	}
	c.Teleport(Place{Pos: geom.Vec3{X: 20, Y: 64, Z: 8}}, "COMMAND")
	if c.Body().Vehicle != 0 || len(cow.Riders) != 0 {
		t.Error("still riding after a teleport")
	}
}

// Clients ignore where they are put while they ride.
func TestRidersGetOffBeforeATeleport(t *testing.T) {
	for _, off := range []string{"teleport", "put"} {
		r := newRig(t, nil)
		c := r.ready("Steve")
		cow := &entity.Entity{ID: 100, Type: cowType, Riders: []entity.ID{c.Body().ID, 7}}
		cow.Body.Pos = c.pos()
		r.game.level.Ents.Add(cow)
		c.Body().Vehicle = cow.ID
		c.push(in.TickEnd{})
		r.step()
		c.read()
		if off == "teleport" {
			c.Teleport(Place{Pos: geom.Vec3{X: 20, Y: 64, Z: 8}}, "COMMAND")
		} else {
			c.Body().Vehicle, cow.Riders = 0, []entity.ID{7}
			c.Put()
		}
		sent := c.read()
		free := slices.IndexFunc(sent, func(m out.Message) bool {
			p, ok := m.(*out.Passengers)
			return ok && p.ID == 100 && slices.Equal(p.Riders, []int32{7})
		})
		put := slices.IndexFunc(sent, func(m out.Message) bool { _, ok := m.(*out.Position); return ok })
		if free < 0 || put < free {
			t.Errorf("%s: the client gets off with message %d and is put somewhere with %d", off, free, put)
		}
		c.Teleport(Place{Pos: geom.Vec3{X: 30, Y: 64, Z: 8}}, "COMMAND")
		if n := len(pick[*out.Passengers](c.read())); n != 0 {
			t.Errorf("%s: gets off %d times more", off, n)
		}
	}
}

func TestSleepersStayInBed(t *testing.T) {
	r := newRig(t, nil)
	c := r.ready("Steve")
	c.Body().Body.Pose = poseSleeping
	c.moveTo(8.5, 64, 8)
	r.step()
	if c.pos().X != 8 || len(pick[*out.Position](c.read())) != 0 {
		t.Error("a small move matters")
	}
	c.moveTo(10, 64, 8)
	r.step()
	if c.pos().X != 8 || len(pick[*out.Position](c.read())) != 1 {
		t.Error("a sleeper walked away")
	}
}

// TestRefusedMovesLeadBack: a plugin that refuses a move may say where the player goes back to. That is no teleport of its own.
func TestRefusedMovesLeadBack(t *testing.T) {
	r := newRig(t, nil)
	c := r.ready("Steve")
	r.plugin.teleporting = func(_ *Player, to *Place, why string) bool {
		t.Errorf("plugins hear of a teleport by %s to %+v", why, to)
		return true
	}
	start, aside := c.pos(), geom.Vec3{X: 6, Y: 64, Z: 7}
	for _, back := range []geom.Vec3{start, aside} {
		r.plugin.moving = func(_ *Player, to *Place) bool {
			if back != start {
				to.Pos = back
			}
			return false
		}
		c.moveTo(9, 64, 8)
		r.step()
		sent := pick[*out.Position](c.read())
		if len(sent) != 1 || sent[0].Pos != back || c.pos() != back || c.walk.told != back {
			t.Fatalf("the player goes back to %v and hears %+v, want %v", c.pos(), sent, back)
		}
		c.push(in.TeleportDone{ID: sent[0].ID, Pos: back, Rot: sent[0].Rot})
		r.step()
	}
}

func TestPluginsHearOfMoves(t *testing.T) {
	r := newRig(t, nil)
	c := r.ready("Steve")
	calls := 0
	answer := func(*Place) bool { return true }
	r.plugin.moving = func(p *Player, to *Place) bool {
		if calls++; p.Body().Body.Pos == to.Pos && p.Body().Body.Rot == to.Rot {
			t.Error("the event comes after the move")
		}
		return answer(to)
	}
	c.moveTo(8.05, 64, 8)
	r.step()
	if calls != 0 {
		t.Error("asked about a tiny move")
	}
	c.moveTo(8.1, 64, 8)
	r.step()
	if calls != 1 {
		t.Errorf("asked %d times about two tiny moves", calls)
	}
	c.push(in.Move{Rot: geom.Rot{Yaw: 45}, HasRot: true})
	r.step()
	if calls != 2 || c.Body().Body.Rot.Yaw != 45 {
		t.Errorf("asked %d times, yaw %v", calls, c.Body().Body.Rot.Yaw)
	}

	c.read()
	answer = func(*Place) bool { return false }
	c.moveTo(9, 64, 8)
	r.step()
	if list := pick[*out.Position](c.read()); c.pos().X != 8.1 || len(list) != 1 {
		t.Errorf("refused: at %v, %d corrections", c.pos(), len(list))
	}
	c.confirm()

	answer = func(to *Place) bool { to.Pos.Z = 30; return true }
	c.moveTo(9, 64, 8)
	r.step()
	if list := pick[*out.Position](c.read()); c.pos() != (geom.Vec3{X: 9, Y: 64, Z: 30}) || len(list) != 1 {
		t.Errorf("changed: at %v, %d teleports", c.pos(), len(list))
	}
	c.confirm()

	answer = func(*Place) bool { c.Teleport(Place{Pos: geom.Vec3{X: 50, Y: 64, Z: 50}}, "PLUGIN"); return true }
	c.moveTo(10, 64, 30)
	r.step()
	if list := pick[*out.Position](c.read()); c.pos().X != 50 || len(list) != 1 {
		t.Errorf("teleported inside the event: at %v, %d teleports", c.pos(), len(list))
	}
	if r.game.moved.Load() == 0 {
		t.Error("the game does not hear of moves")
	}
}

func TestTeleportEvent(t *testing.T) {
	r := newRig(t, nil)
	c := r.ready("Steve")
	r.plugin.teleporting = func(_ *Player, to *Place, cause string) bool {
		if cause == "NO" {
			return false
		}
		to.Pos.Y++
		return true
	}
	if c.Teleport(Place{Pos: geom.Vec3{X: 20, Y: 64, Z: 8}}, "NO") || c.pos().X != 8 {
		t.Error("a refused teleport happened")
	}
	if !c.Teleport(Place{Pos: geom.Vec3{X: 20, Y: 64, Z: 8}}, "COMMAND") || c.pos().Y != 65 {
		t.Error("the plugin could not change the target")
	}
}

// A plugin called by Move can transfer the same player again.
type redirectedMove struct {
	*game
	after func()
}

func (g *redirectedMove) Move(e *entity.Entity, to Place) *tick.Level {
	g.game.Move(e, to)
	if f := g.after; f != nil {
		g.after = nil
		f()
	}
	return g.levelOf(e)
}

func TestSessionWorldFollowsNestedTransfer(t *testing.T) {
	r := newRig(t, nil)
	nether := r.addLevel("minecraft:the_nether")
	r.game.nether = nether
	a := r.ready("A")
	var current int32
	report := func(id, world int32) { current = world }
	r.ReportPlayers(port.PlayerReports{World: report})
	r.opt.Game = &redirectedMove{r.game, func() {
		if current != -1 {
			t.Errorf("still reporting world %d during transfer", current)
		}
		if !slices.Equal(r.PlayersIn(nether), []*Player{a.Player}) || len(r.PlayersIn(r.game.level)) != 0 {
			t.Error("player missing from the destination while moving")
		}
		r.ReportPlayers(port.PlayerReports{World: report})
		if current != -1 {
			t.Errorf("republished world %d while moving", current)
		}
		a.Respawn(Place{Level: r.game.level, Pos: a.pos()}, 0)
	}}
	a.Respawn(Place{Level: nether, Pos: a.pos()}, 0)
	if a.Level() != r.game.level || current != int32(r.game.level.Index) {
		t.Errorf("world after redirection: %d", current)
	}
	if !slices.Equal(r.PlayersIn(r.game.level), []*Player{a.Player}) || len(r.PlayersIn(nether)) != 0 {
		t.Error("redirection left the player in the wrong list")
	}
	r.ReportPlayers(port.PlayerReports{})
}

func TestSessionWorldFollowsPortalsAndHostChanges(t *testing.T) {
	r := newRig(t, nil)
	nether := r.addLevel("minecraft:the_nether")
	r.game.nether = nether
	first := map[int32]int32{}
	r.ReportPlayers(port.PlayerReports{World: func(id, world int32) { first[id] = world }})
	a := r.ready("A")
	id := int32(a.Body().ID)
	if world, ok := first[id]; !ok || world != int32(r.game.level.Index) {
		t.Fatalf("join: %v", first)
	}
	r.plugin.changed = func(p *Player, from *tick.Level) {
		if first[id] != int32(nether.Index) {
			t.Errorf("new world not visible during world change: %v", first)
		}
	}
	a.Teleport(Place{Level: nether, Pos: geom.Vec3{X: 1, Y: 50, Z: 1}}, "PORTAL")
	if first[id] != int32(nether.Index) {
		t.Fatalf("after teleport: %v", first)
	}
	r.ReportPlayers(port.PlayerReports{})
	next := map[int32]int32{}
	r.ReportPlayers(port.PlayerReports{World: func(id, world int32) { next[id] = world }})
	if next[id] != int32(nether.Index) {
		t.Fatalf("after restart: %v", next)
	}
	a.Closed(nil)
	r.steps(2)
	if first[id] != int32(nether.Index) || next[id] != -1 {
		t.Fatalf("after disconnect: %v, %v", first, next)
	}
	if len(r.PlayersIn(nether)) != 0 {
		t.Error("a disconnected player remains in the level")
	}
	r.ReportPlayers(port.PlayerReports{})
}

func TestChangeOfTheLevel(t *testing.T) {
	r := newRig(t, nil)
	nether := r.addLevel("minecraft:the_nether")
	r.game.nether = nether
	a, b := r.ready("A"), r.ready("B")
	r.steps(5)
	a.read()
	b.read()
	var from *tick.Level
	r.plugin.changed = func(p *Player, l *tick.Level) { from = l }
	a.Teleport(Place{Level: nether, Pos: geom.Vec3{X: 1, Y: 50, Z: 1}}, "PORTAL")
	if from != r.game.level || a.Level() != nether || nether.Ents.ByID(a.Body().ID) != a.Body() || r.game.level.Ents.ByID(a.Body().ID) != nil {
		t.Error("the body is not where it belongs")
	}
	r.step()
	if list := kinds(a.read()); list[:len("RemoveEntities Respawn")] != "RemoveEntities Respawn" {
		t.Errorf("got %s", list)
	}
	respawn := pick[*out.Respawn](a.got)[0]
	if respawn.Spawn.World != "minecraft:the_nether" || respawn.Keep != KeepAttributes|KeepMetadata {
		t.Errorf("got %+v", respawn)
	}
	if n := len(pick[*out.RemoveEntities](b.read())); n != 1 || b.Viewer().Sees(a.Body()) {
		t.Errorf("%d removals for the other player", n)
	}
	a.confirm()
	a.push(in.Loaded{})
	a.moveTo(2, 50, 1)
	r.step()
	if a.pos().X != 2 {
		t.Errorf("at %v", a.pos())
	}
	a.Teleport(Place{Level: r.game.level, Pos: geom.Vec3{X: 8, Y: 64, Z: 8}}, "PORTAL")
	r.steps(3)
	if !b.Viewer().Sees(a.Body()) || !a.Viewer().Sees(b.Body()) {
		t.Error("they do not see each other after the return")
	}
	a.Closed(nil)
	b.Closed(nil)
	r.steps(2)
	r.checkEmpty()
}

func TestHeldPlayersStay(t *testing.T) {
	r := newRig(t, nil)
	c := r.ready("Steve")
	from := c.pos()
	c.Hold()
	for i := range 2 * longestFloat {
		c.moveTo(from.X, from.Y-min(float64(i)/4, 9), from.Z)
		r.step()
	}
	if c.pos() != from || !c.Held() || len(pick[*out.Position](c.read())) != 0 || c.ended() != "" {
		t.Fatalf("at %v, held: %t, ended: %q", c.pos(), c.Held(), c.ended())
	}
	c.Put()
	sent := pick[*out.Position](c.read())
	if c.Held() || len(sent) != 1 || sent[0].Pos != from {
		t.Fatalf("held: %t, %+v", c.Held(), sent)
	}
	c.push(in.TeleportDone{ID: sent[0].ID, Pos: from})
	c.moveTo(from.X+0.2, from.Y, from.Z)
	if r.step(); !near(c.pos(), geom.Vec3{X: from.X + 0.2, Y: from.Y, Z: from.Z}) {
		t.Errorf("at %v", c.pos())
	}
}

func TestRefusedMovesDoNotFloodTheLog(t *testing.T) {
	r := newRig(t, nil)
	c := r.ready("Steve")
	for i := range 3 * scoldEvery {
		for range 50 {
			c.push(in.Move{Pos: geom.Vec3{X: 100, Y: 64, Z: 8}, HasPos: true}, in.TickEnd{}, in.TeleportDone{ID: c.walk.last, Pos: geom.Vec3{X: 8, Y: 64, Z: 8}})
			r.step()
		}
		if n := r.log.count("Steve moved too quickly!"); n == 0 && i > 0 {
			t.Fatal("nobody hears of it")
		}
	}
	if n := r.log.count("Steve moved too quickly!"); n > 3*50+1 {
		t.Errorf("%d warnings in %d ticks", n, 3*scoldEvery*50)
	}
}
