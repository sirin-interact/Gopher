package client

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/platform/clock"
	"github.com/sirin-interact/gopher/tools/bots/layout"
)

const (
	reach         = 4.5 // blocks, from the eyes
	creativeReach = 5

	startDig = 0
	mainHand = 0

	handSpeed       = 1.0 // of a hand without a tool
	harvestDivisor  = 30
	hopelessDivisor = 100 // for blocks that need a tool
	groundlessPart  = 0.2 // of the speed is left in the air
)

var (
	ErrReach   = errors.New("too far away")
	ErrRefused = errors.New("the server did not accept it")
	// ErrInterrupted means that the player died, went to another world or was told to do something else.
	ErrInterrupted = errors.New("interrupted")
)

// digging is a block that the bot is breaking.
type digging struct {
	pos      geom.BlockPos
	face     geom.Face
	progress float64
	sequence int32 // of the last packet, which the server acknowledges
	stopped  bool
}

// act runs f with the state locked, if the bot stands in the world, and sends what f queued.
func (b *Bot) act(f func() error) error {
	b.mu.Lock()
	err := b.err
	if err == nil && !b.spawned {
		err = fmt.Errorf("%w: not in the world", ErrInterrupted)
	}
	if err == nil {
		err = f()
	}
	b.mu.Unlock()
	if err != nil {
		return err
	}
	if err := b.flush(); err != nil {
		b.fail(fmt.Errorf("write: %w", err))
		return b.Err()
	}
	return nil
}

// lives tells whether the bot is still in the world into which it came with the given spawn.
func (b *Bot) lives(spawn int64) bool { return b.spawned && b.stats.Spawns == spawn }

func center(p geom.BlockPos, face geom.Face) geom.Vec3 {
	n := normal(face)
	return geom.Vec3{X: float64(p.X) + 0.5 + n.X/2, Y: float64(p.Y) + 0.5 + n.Y/2, Z: float64(p.Z) + 0.5 + n.Z/2}
}

func normal(face geom.Face) geom.Vec3 {
	return [...]geom.Vec3{{Y: -1}, {Y: 1}, {Z: -1}, {Z: 1}, {X: -1}, {X: 1}}[face]
}

// CanReach checks the same point as digging and placing without turning or sending a packet.
func (b *Bot) CanReach(p geom.BlockPos, face geom.Face) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	_, _, away, limit := b.sight(center(p, face))
	return away <= limit
}

func (b *Bot) sight(to geom.Vec3) (direction geom.Vec3, horizontal, distance, limit float64) {
	a := &b.body
	from := geom.Vec3{X: a.pos.X, Y: a.pos.Y + eyeHeight, Z: a.pos.Z}
	d := geom.Vec3{X: to.X - from.X, Y: to.Y - from.Y, Z: to.Z - from.Z}
	flat := math.Hypot(d.X, d.Z)
	limit = reach
	if b.instantBuild {
		limit = creativeReach
	}
	return d, flat, math.Hypot(flat, d.Y), limit
}

// lookAt turns to a point and tells the server at once, because the next action depends on it.
func (b *Bot) lookAt(to geom.Vec3) error {
	d, flat, away, limit := b.sight(to)
	if away > limit {
		return fmt.Errorf("%w: %.1f blocks", ErrReach, away)
	}
	b.body.rot = geom.Rot{Yaw: float32(math.Atan2(-d.X, d.Z) * 180 / math.Pi), Pitch: float32(-math.Atan2(d.Y, flat) * 180 / math.Pi)}
	b.reportTurn()
	return nil
}

func (b *Bot) nextSequence() int32 {
	b.sequence++
	return b.sequence
}

func (b *Bot) sendDig(action int32, p geom.BlockPos, face geom.Face, sequence int32) {
	b.send("player_action", func(w *wire.Writer) {
		w.VarInt(action)
		w.BlockPos(p.X, p.Y, p.Z)
		w.U8(uint8(face))
		w.VarInt(sequence)
	})
}

// swing moves the main arm.
func (b *Bot) swing() {
	if b.game.habits.countsSwings {
		b.send("swing", func(w *wire.Writer) { w.VarInt(mainHand) })
	} else {
		b.send("punch", nil)
	}
}

// Dig breaks a block with the bare hand and returns once the server has confirmed that it is gone.
func (b *Bot) Dig(ctx context.Context, p geom.BlockPos, face geom.Face) error {
	var before registry.State
	var spawn int64
	d := &digging{pos: p, face: face}
	err := b.act(func() error {
		spawn = b.stats.Spawns
		var ok bool
		if before, ok = b.block(p); !ok {
			return fmt.Errorf("the chunk of %v is not loaded", p)
		}
		if info := b.game.data.States[before]; info.Flags&registry.Air != 0 || info.Hardness < 0 && !b.instantBuild {
			return fmt.Errorf("%s at %v cannot be broken", b.game.data.BlockOf(before).Key, p)
		}
		if err := b.lookAt(center(p, face)); err != nil {
			return err
		}
		d.sequence = b.nextSequence()
		b.sendDig(startDig, p, face, d.sequence)
		b.swing()
		if d.stopped = b.instantBuild || b.digSpeed(before) >= 1; !d.stopped {
			b.digging = d
		}
		return nil
	})
	if err != nil {
		return err
	}
	err = b.await(ctx, func() (bool, error) {
		after, _ := b.block(p)
		switch {
		case !b.lives(spawn):
			return false, fmt.Errorf("break %v: %w", p, ErrInterrupted)
		case b.digging == d, d.stopped && b.acknowledged < d.sequence:
			return false, nil
		case after != before:
			return true, nil
		case !d.stopped:
			return false, fmt.Errorf("break %v: %w", p, ErrInterrupted)
		}
		return false, fmt.Errorf("break %s at %v: %w", b.game.data.BlockOf(before).Key, p, ErrRefused)
	})
	if ctx.Err() != nil {
		b.abortDigging(d)
	}
	return err
}

func (b *Bot) abortDigging(d *digging) {
	_ = b.act(func() error {
		if b.digging == d {
			b.digging = nil
			b.aborted++
			b.sendDig(b.game.habits.abortDig, d.pos, d.face, 0)
		}
		return nil
	})
}

// digSpeed is the part of a block that one tick of work with the hand breaks.
func (b *Bot) digSpeed(s registry.State) float64 {
	info := b.game.data.States[s]
	if info.Hardness <= 0 {
		return 1
	}
	speed := handSpeed / float64(info.Hardness) / harvestDivisor
	if info.Flags&registry.NeedsTool != 0 {
		speed = handSpeed / float64(info.Hardness) / hopelessDivisor
	}
	if !b.body.onGround {
		speed *= groundlessPart
	}
	return speed
}

// dig is one tick of work on a block.
func (b *Bot) dig() {
	d := b.digging
	if d == nil {
		return
	}
	s, ok := b.block(d.pos)
	if !ok || b.game.data.States[s].Flags&registry.Air != 0 {
		b.digging = nil
		return
	}
	b.swing()
	if d.progress += b.digSpeed(s); d.progress < 1 {
		return
	}
	d.sequence, d.stopped, b.digging = b.nextSequence(), true, nil
	b.sendDig(b.game.habits.endDig, d.pos, d.face, d.sequence)
}

// use clicks on the middle of a side of a block with the main hand, which moves it, and returns once the server has dealt with it.
func (b *Bot) use(ctx context.Context, p geom.BlockPos, face geom.Face) error {
	return b.PressAt(ctx, p, face, center(p, face))
}

// PressAt is Press with the point that is clicked, which has to be on the face.
func (b *Bot) PressAt(ctx context.Context, p geom.BlockPos, face geom.Face, at geom.Vec3) error {
	var sequence int32
	var spawn int64
	err := b.act(func() error {
		spawn = b.stats.Spawns
		if _, ok := b.block(p); !ok {
			return fmt.Errorf("the chunk of %v is not loaded", p)
		}
		if err := b.lookAt(at); err != nil {
			return err
		}
		sequence = b.nextSequence()
		b.send("use_item_on", func(w *wire.Writer) {
			w.VarInt(mainHand)
			w.BlockPos(p.X, p.Y, p.Z)
			w.VarInt(int32(face))
			w.F32(float32(at.X - float64(p.X)))
			w.F32(float32(at.Y - float64(p.Y)))
			w.F32(float32(at.Z - float64(p.Z)))
			w.Bool(false)
			w.Bool(false)
			w.VarInt(sequence)
		})
		if b.game.habits.countsSwings {
			b.swing()
		}
		return nil
	})
	if err != nil {
		return err
	}
	return b.await(ctx, func() (bool, error) {
		if !b.lives(spawn) {
			return false, fmt.Errorf("click on %v: %w", p, ErrInterrupted)
		}
		return b.acknowledged >= sequence, nil
	})
}

// Place puts the block in the main hand against a face of another one and returns what is there afterwards.
func (b *Bot) Place(ctx context.Context, against geom.BlockPos, face geom.Face) (registry.State, error) {
	n := normal(face)
	p := geom.BlockPos{X: against.X + int32(n.X), Y: against.Y + int32(n.Y), Z: against.Z + int32(n.Z)}
	before, _ := b.Block(p)
	if err := b.use(ctx, against, face); err != nil {
		return before, err
	}
	after, _ := b.Block(p)
	if after == before {
		return before, fmt.Errorf("place a block at %v: %w", p, ErrRefused)
	}
	return after, nil
}

// Press uses a block with the main hand and returns once the server has dealt with it.
func (b *Bot) Press(ctx context.Context, p geom.BlockPos, face geom.Face) error {
	return b.use(ctx, p, face)
}

// Write puts text on the front of a sign, which the server only allows right after the bot has placed it.
func (b *Bot) Write(p geom.BlockPos, lines [4]string) error {
	return b.act(func() error {
		b.send("sign_update", func(w *wire.Writer) {
			w.BlockPos(p.X, p.Y, p.Z)
			if b.game.habits.sideFirst {
				w.Bool(true)
			}
			for _, line := range lines {
				w.String(line)
			}
			if !b.game.habits.sideFirst {
				w.VarInt(1)
			}
		})
		return nil
	})
}

// Sign fills the book in a slot of the hotbar and gives it a title, after which nobody can change it.
func (b *Bot) Sign(slot int32, title string, pages ...string) error {
	return b.act(func() error {
		b.send("edit_book", func(w *wire.Writer) {
			w.VarInt(slot)
			w.VarInt(int32(len(pages)))
			for _, page := range pages {
				w.String(page)
			}
			w.Bool(true)
			w.String(title)
		})
		return nil
	})
}

// Program gives a command block a command, as its editor does. Mode counts chain, repeating and impulse blocks from 0.
func (b *Bot) Program(p geom.BlockPos, command string, mode int32, tracks, conditional, always bool) error {
	return b.act(func() error {
		flags := byte(0)
		for i, on := range [...]bool{tracks, conditional, always} {
			if on {
				flags |= 1 << i
			}
		}
		b.send("set_command_block", func(w *wire.Writer) {
			w.BlockPos(p.X, p.Y, p.Z)
			w.String(command)
			w.VarInt(mode)
			w.U8(flags)
		})
		return nil
	})
}

// ProgramCart is Program for a minecart.
func (b *Bot) ProgramCart(entity int32, command string, tracks bool) error {
	return b.act(func() error {
		b.send("set_command_minecart", func(w *wire.Writer) {
			w.VarInt(entity)
			w.String(command)
			w.Bool(tracks)
		})
		return nil
	})
}

// Open uses a block and waits for the window that it opens and its content.
func (b *Bot) Open(ctx context.Context, p geom.BlockPos, face geom.Face) error {
	if err := b.use(ctx, p, face); err != nil {
		return err
	}
	return b.await(ctx, func() (bool, error) { return b.windows.filled, nil })
}

// CloseWindow closes the open window, if there is one.
func (b *Bot) CloseWindow() error {
	return b.act(func() error {
		id := b.windows.id
		if id == 0 {
			return nil
		}
		b.windows.close()
		b.send("container_close", func(w *wire.Writer) { w.VarInt(id) })
		return nil
	})
}

// Window returns the number of the open window, 0 without one.
func (b *Bot) Window() int32 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.windows.id
}

// Slots returns the content of the open window or, without one, of the inventory.
func (b *Bot) Slots() []layout.Stack {
	b.mu.Lock()
	defer b.mu.Unlock()
	w := &b.windows
	list := make([]layout.Stack, w.size())
	for i := range list {
		list[i] = *w.slot(w.id, i)
	}
	return list
}

// Cursor returns the items at the mouse pointer.
func (b *Bot) Cursor() layout.Stack {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.windows.cursor
}

// Held returns what the main hand holds.
func (b *Bot) Held() layout.Stack {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.windows.inventory[firstHotbar+b.windows.held]
}

// Creative tells whether the bot has every item and breaks blocks at once.
func (b *Bot) Creative() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.instantBuild
}

// Hold selects a slot of the hotbar, counted from 0.
func (b *Bot) Hold(slot int) error {
	if slot < 0 || slot >= hotbarSize {
		return fmt.Errorf("the hotbar has no slot %d", slot)
	}
	return b.act(func() error {
		b.windows.held = int32(slot)
		b.send("set_carried_item", func(w *wire.Writer) { w.I16(int16(slot)) })
		return nil
	})
}

// Give takes items from the creative inventory and puts them into a slot of the hotbar.
func (b *Bot) Give(slot int, item key.Key, count int32) error {
	id := b.id("minecraft:item", item)
	if slot < 0 || slot >= hotbarSize || id <= 0 || count <= 0 || count > b.game.limits[id] {
		return fmt.Errorf("cannot put %d of %s into slot %d of the hotbar", count, item, slot)
	}
	return b.act(func() error {
		if !b.instantBuild {
			return errors.New("not in creative mode")
		}
		b.windows.inventory[firstHotbar+slot] = layout.Stack{Item: int32(id), Count: count}
		b.send("set_creative_mode_slot", func(w *wire.Writer) {
			w.I16(int16(firstHotbar + slot))
			w.VarInt(count)
			w.VarInt(int32(id))
			w.VarInt(0)
			w.VarInt(0)
		})
		return nil
	})
}

// Ping asks the server for an answer and returns how long that took.
func (b *Bot) Ping(ctx context.Context) (time.Duration, error) {
	p := &ping{sent: clock.Now()}
	var id int64
	err := b.act(func() error {
		b.lastPing++
		id = b.lastPing
		b.pings[id] = p
		b.send("ping_request", func(w *wire.Writer) { w.I64(id) })
		return nil
	})
	if err != nil {
		return 0, err
	}
	err = b.await(ctx, func() (bool, error) {
		if !p.answered && b.pings[id] != p {
			return false, fmt.Errorf("ping: %w", ErrInterrupted)
		}
		return p.answered, nil
	})
	return p.took, err
}

// Strike begins to dig a block, and Finish says that it is broken, without waiting for what the server thinks.
func (b *Bot) Strike(p geom.BlockPos, face geom.Face) error { return b.touch(startDig, p, face) }

func (b *Bot) Finish(p geom.BlockPos, face geom.Face) error {
	return b.touch(b.game.habits.endDig, p, face)
}

// Stop tells that the bot does not dig a block any more.
func (b *Bot) Stop(p geom.BlockPos, face geom.Face) error {
	return b.touch(b.game.habits.abortDig, p, face)
}

func (b *Bot) touch(action int32, p geom.BlockPos, face geom.Face) error {
	return b.act(func() error {
		if err := b.lookAt(center(p, face)); err != nil {
			return err
		}
		b.sendDig(action, p, face, b.nextSequence())
		b.swing()
		return nil
	})
}
