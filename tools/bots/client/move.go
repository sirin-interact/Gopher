package client

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	playerWidth  = 0.6
	playerHeight = 1.8
	eyeHeight    = 1.62

	walkSpeed     = 0.2158 // blocks per tick, the speed that vanilla reaches on ordinary ground
	gravity       = 0.08
	airDrag       = 0.98
	jumpSpeed     = 0.42
	stepHeight    = 0.6
	swimSpeed     = 0.04
	waterDrag     = 0.8
	sinkSpeed     = 0.02
	noticeable    = 2e-4 // the smallest movement that is sent at once
	positionEvery = 20   // ticks after which an unchanged position is repeated

	arrived      = 0.3
	stuckAfter   = 60 // ticks without getting closer
	respawnAfter = 20 // ticks, about what a player needs to find the button

	inputForward = 1
	inputJump    = 16
	inputSneak   = 32
)

// ErrStuck means that something is in the way that the bot cannot walk or jump over.
var ErrStuck = errors.New("cannot get closer")

// body is the player in the world.
type body struct {
	pos, vel geom.Vec3
	rot      geom.Rot
	onGround bool
	blocked  bool // by something in front
	flying   bool
	vehicle  int32 // entity the player sits in, 0 for none

	goal *goal

	sentPos     geom.Vec3
	sentRot     geom.Rot
	sentGround  bool
	sentBlocked bool
	sentInput   uint8
	sneaking    bool
	jumps       bool // with the next tick
	sinceSent   int  // ticks since the last position
}

type goal struct {
	x, z    float64
	flight  *flight // nil on foot
	nearest float64
	since   int // ticks without getting closer
	err     error
	reached bool
}

func (a *body) write(w *wire.Writer) {
	writeVec(w, a.pos)
	w.F32(a.rot.Yaw)
	w.F32(a.rot.Pitch)
}

func writeVec(w *wire.Writer, v geom.Vec3) {
	w.F64(v.X)
	w.F64(v.Y)
	w.F64(v.Z)
}

func (a *body) box() geom.AABB {
	const half = playerWidth / 2
	return geom.AABB{Min: geom.Vec3{X: a.pos.X - half, Y: a.pos.Y, Z: a.pos.Z - half},
		Max: geom.Vec3{X: a.pos.X + half, Y: a.pos.Y + playerHeight, Z: a.pos.Z + half}}
}

// move is one tick of the player: spawning, physics and the packets that tell the server about it.
func (b *Bot) move() {
	if !b.spawned {
		if b.spawned = b.canSpawn(); b.spawned {
			b.stats.Spawns++
			b.send("player_loaded", nil)
		}
		return
	}
	if b.health <= 0 {
		b.dead()
		return
	}
	a := &b.body
	if _, ok := b.block(blockAt(a.pos)); !ok || a.vehicle != 0 {
		return
	}
	input := b.steer()
	if a.jumps && a.onGround {
		input |= inputJump
	}
	a.jumps = false
	b.fall(input&inputJump != 0)
	if a.sneaking {
		input |= inputSneak
	}
	if input != a.sentInput {
		a.sentInput = input
		b.send("player_input", func(w *wire.Writer) { w.U8(input) })
	}
	b.report()
}

// canSpawn follows the loading screen: it stays until the chunks around the player are there, or for 30 seconds.
func (b *Bot) canSpawn() bool {
	if !b.chunksFollow || !b.positioned {
		return false
	}
	at := blockAt(b.body.pos).Chunk()
	for x := at.X - 1; x <= at.X+1; x++ {
		for z := at.Z - 1; z <= at.Z+1; z++ {
			if b.world.columns[geom.ChunkPos{X: x, Z: z}] == nil {
				return time.Since(b.joinedAt) > loadedAtLatest
			}
		}
	}
	return true
}

func (b *Bot) dead() {
	b.deadTicks++
	if b.deadTicks < respawnAfter {
		return
	}
	b.deadTicks = 0
	b.send("client_command", func(w *wire.Writer) { w.VarInt(performRespawn) })
}

const performRespawn = 0

// steer turns towards the goal and returns the keys that are held down.
func (b *Bot) steer() (input uint8) {
	a := &b.body
	a.vel.X, a.vel.Z = 0, 0
	g := a.goal
	if g == nil {
		return 0
	}
	dx, dz := g.x-a.pos.X, g.z-a.pos.Z
	left := math.Hypot(dx, dz)
	if left < arrived {
		g.reached, a.goal = true, nil
		return 0
	}
	if left < g.nearest-noticeable {
		g.nearest, g.since = left, 0
	} else if g.since++; g.since > g.patience() {
		g.err = fmt.Errorf("%w than %.1f blocks", ErrStuck, left)
		a.goal = nil
		return 0
	}
	speed := min(walkSpeed, left)
	if g.flight != nil {
		speed = min(g.flight.speed, left)
		a.vel.Y = min(max(g.flight.y-a.pos.Y, -g.flight.speed), g.flight.speed)
	}
	a.vel.X, a.vel.Z = dx/left*speed, dz/left*speed
	a.rot = geom.Rot{Yaw: float32(math.Atan2(-dx, dz) * 180 / math.Pi)}
	if g.flight == nil && a.blocked && (a.onGround || b.swimming()) {
		return inputForward | inputJump
	}
	return inputForward
}

func (b *Bot) swimming() bool {
	s, _ := b.block(blockAt(b.body.pos))
	return b.game.data.Fluids[b.game.data.States[s].Fluid].Amount > 0
}

// fall moves the body by its velocity and lets gravity change it.
func (b *Bot) fall(jump bool) {
	a := &b.body
	wet := b.swimming()
	switch {
	case jump && wet:
		a.vel.Y += swimSpeed
	case jump:
		a.vel.Y = jumpSpeed
	}
	want := a.vel
	got, step := b.collide(a.box(), want), 0.0
	if hit := got.X != want.X || got.Z != want.Z; hit && a.onGround && !jump {
		got, step = b.climb(a.box(), want, got)
	}
	a.pos = geom.Vec3{X: a.pos.X + got.X, Y: a.pos.Y + got.Y + step, Z: a.pos.Z + got.Z}
	b.stats.Walked += math.Hypot(got.X, got.Z)
	a.blocked = got.X != want.X || got.Z != want.Z
	a.onGround = want.Y < 0 && got.Y != want.Y
	if got.Y != want.Y {
		a.vel.Y = 0
	}
	switch {
	case a.flying:
		a.vel.Y = 0
	case wet:
		a.vel.Y = a.vel.Y*waterDrag - sinkSpeed
	default:
		a.vel.Y = (a.vel.Y - gravity) * airDrag
	}
}

// climb tries the same movement from a step higher. It returns the movement and the height gained.
func (b *Bot) climb(box geom.AABB, want, level geom.Vec3) (geom.Vec3, float64) {
	up := b.collide(box, geom.Vec3{Y: stepHeight}).Y
	raised := b.collide(shift(box, geom.Vec3{Y: up}), geom.Vec3{X: want.X, Z: want.Z})
	if math.Hypot(raised.X, raised.Z) <= math.Hypot(level.X, level.Z) {
		return level, 0
	}
	down := b.collide(shift(box, geom.Vec3{X: raised.X, Y: up, Z: raised.Z}), geom.Vec3{Y: want.Y - up}).Y
	return geom.Vec3{X: raised.X, Y: level.Y, Z: raised.Z}, up + down - level.Y
}

func shift(box geom.AABB, by geom.Vec3) geom.AABB {
	return geom.AABB{Min: add(box.Min, by), Max: add(box.Max, by)}
}

func add(a, b geom.Vec3) geom.Vec3 { return geom.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z} }

// collide returns how far the box can really move, first up or down, then along x and z.
func (b *Bot) collide(box geom.AABB, by geom.Vec3) geom.Vec3 {
	around := box
	extend(&around.Min.X, &around.Max.X, by.X)
	extend(&around.Min.Y, &around.Max.Y, by.Y)
	extend(&around.Min.Z, &around.Max.Z, by.Z)
	solids := b.solids(around)
	for _, s := range solids {
		if overlap(box.Min.X, box.Max.X, s.Min.X, s.Max.X) && overlap(box.Min.Z, box.Max.Z, s.Min.Z, s.Max.Z) {
			by.Y = limit(by.Y, box.Min.Y, box.Max.Y, s.Min.Y, s.Max.Y)
		}
	}
	box = shift(box, geom.Vec3{Y: by.Y})
	for _, s := range solids {
		if overlap(box.Min.Y, box.Max.Y, s.Min.Y, s.Max.Y) && overlap(box.Min.Z, box.Max.Z, s.Min.Z, s.Max.Z) {
			by.X = limit(by.X, box.Min.X, box.Max.X, s.Min.X, s.Max.X)
		}
	}
	box = shift(box, geom.Vec3{X: by.X})
	for _, s := range solids {
		if overlap(box.Min.Y, box.Max.Y, s.Min.Y, s.Max.Y) && overlap(box.Min.X, box.Max.X, s.Min.X, s.Max.X) {
			by.Z = limit(by.Z, box.Min.Z, box.Max.Z, s.Min.Z, s.Max.Z)
		}
	}
	return by
}

func extend(low, high *float64, by float64) {
	*low += min(by, 0)
	*high += max(by, 0)
}

// touching keeps boxes apart that only share a face, in spite of rounding.
const touching = 1e-7

func overlap(aMin, aMax, bMin, bMax float64) bool {
	return aMin < bMax-touching && aMax > bMin+touching
}

func limit(by, min0, max0, wallMin, wallMax float64) float64 {
	if by > 0 && max0 <= wallMin+touching {
		return min(by, max(wallMin-max0, 0))
	}
	if by < 0 && min0 >= wallMax-touching {
		return max(by, min(wallMax-min0, 0))
	}
	return by
}

// solids lists the collision boxes of the blocks that touch the area. Fences reach into the block above them.
func (b *Bot) solids(area geom.AABB) (boxes []geom.AABB) {
	for y := floor(area.Min.Y) - 1; y <= floor(area.Max.Y); y++ {
		for x := floor(area.Min.X); x <= floor(area.Max.X); x++ {
			for z := floor(area.Min.Z); z <= floor(area.Max.Z); z++ {
				s, ok := b.block(geom.BlockPos{X: x, Y: y, Z: z})
				if !ok {
					boxes = append(boxes, unloadedBlock(x, y, z))
					continue
				}
				for _, box := range b.game.data.Shapes[b.game.data.States[s].Collision] {
					boxes = append(boxes, shift(box, geom.Vec3{X: float64(x), Y: float64(y), Z: float64(z)}))
				}
			}
		}
	}
	return boxes
}

// unloadedBlock keeps the bot out of chunks that have not arrived yet.
func unloadedBlock(x, y, z int32) geom.AABB {
	low := geom.Vec3{X: float64(x), Y: float64(y), Z: float64(z)}
	return geom.AABB{Min: low, Max: add(low, geom.Vec3{X: 1, Y: 1, Z: 1})}
}

func blockAt(p geom.Vec3) geom.BlockPos {
	return geom.BlockPos{X: floor(p.X), Y: floor(p.Y), Z: floor(p.Z)}
}

func (a *body) flags() (flags uint8) {
	const ground, bumped = 1, 2
	if a.onGround {
		flags |= ground
	}
	if a.blocked {
		flags |= bumped
	}
	return flags
}

// reportTurn sends the rotation at once. The position has to wait, because servers allow only one per tick.
func (b *Bot) reportTurn() {
	a := &b.body
	if a.rot == a.sentRot {
		return
	}
	b.send("move_player_rot", func(w *wire.Writer) {
		w.F32(a.rot.Yaw)
		w.F32(a.rot.Pitch)
		w.U8(a.flags())
	})
	a.sentRot, a.sentGround, a.sentBlocked = a.rot, a.onGround, a.blocked
}

// report ends a tick with what changed, in the smallest of the four movement packets.
func (b *Bot) report() {
	a := &b.body
	a.sinceSent++
	d := geom.Vec3{X: a.pos.X - a.sentPos.X, Y: a.pos.Y - a.sentPos.Y, Z: a.pos.Z - a.sentPos.Z}
	moved := d.X*d.X+d.Y*d.Y+d.Z*d.Z > noticeable*noticeable || a.sinceSent >= positionEvery
	turned, flags := a.rot != a.sentRot, a.flags()
	switch {
	case moved && turned:
		b.send("move_player_pos_rot", func(w *wire.Writer) {
			a.write(w)
			w.U8(flags)
		})
	case moved:
		b.send("move_player_pos", func(w *wire.Writer) {
			writeVec(w, a.pos)
			w.U8(flags)
		})
	case turned:
		b.reportTurn()
	case a.onGround != a.sentGround || a.blocked != a.sentBlocked:
		b.send("move_player_status_only", func(w *wire.Writer) { w.U8(flags) })
	}
	if moved {
		a.sentPos, a.sinceSent = a.pos, 0
	}
	if turned {
		a.sentRot = a.rot
	}
	a.sentGround, a.sentBlocked = a.onGround, a.blocked
}

// Position is where the bot stands, by its feet.
func (b *Bot) Position() geom.Vec3 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.body.pos
}

// World is the name of the dimension where the bot is.
func (b *Bot) World() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.world.name
}

// Block returns what the bot knows about a block, false when its chunk is not loaded.
func (b *Bot) Block(p geom.BlockPos) (registry.State, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.block(p)
}

// Sneak holds the key for sneaking down, or lets it go. The server hears of it with the next tick of the bot.
func (b *Bot) Sneak(on bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.body.sneaking = on
}

// WalkTo goes straight to a place and jumps over single blocks on the way. A later call replaces the goal of an earlier one.
func (b *Bot) WalkTo(ctx context.Context, x, z float64) error {
	return b.goTo(ctx, &goal{x: x, z: z, nearest: math.Inf(1)})
}

func (b *Bot) goTo(ctx context.Context, g *goal) error {
	if err := b.act(func() error { b.body.goal = g; return nil }); err != nil {
		return err
	}
	err := b.await(ctx, func() (bool, error) {
		if !g.reached && g.err == nil && b.body.goal != g {
			return false, fmt.Errorf("walk: %w", ErrInterrupted)
		}
		return g.reached, g.err
	})
	if err != nil {
		b.mu.Lock()
		defer b.mu.Unlock()
		if b.body.goal == g {
			b.body.goal = nil
		}
	}
	return err
}

// Jump lets the bot jump once, with the next tick.
func (b *Bot) Jump() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.body.jumps = true
}

// Self is the number of the bot's own entity.
func (b *Bot) Self() int32 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.self
}
