package client

import (
	"fmt"
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

const (
	noBlock = 0 // place and side of actions that are about no block
	chest   = 0.7
)

// face turns to an entity and returns it.
func (b *Bot) face(id int32) (entity, error) {
	e, ok := b.world.entities[id]
	if !ok {
		return e, fmt.Errorf("%w: entity %d is not here", ErrReach, id)
	}
	return e, b.lookAt(geom.Vec3{X: e.pos.X, Y: e.pos.Y + chest, Z: e.pos.Z})
}

// Attack hits an entity with what the bot holds. It does not wait for what comes of it.
func (b *Bot) Attack(id int32) error {
	return b.act(func() error {
		if _, err := b.face(id); err != nil {
			return err
		}
		if b.game.habits.hitsByInteracting {
			const hit = 1
			b.send("interact", func(w *wire.Writer) {
				w.VarInt(id)
				w.VarInt(hit)
				w.Bool(b.body.sneaking)
			})
		} else {
			b.send("attack", func(w *wire.Writer) { w.VarInt(id) })
		}
		b.swing()
		return nil
	})
}

// Meet uses what the bot holds on an entity, or gets into it.
func (b *Bot) Meet(id int32) error { return b.MeetAt(id, chest) }

// MeetAt is Meet with a click at a height above the feet of the entity.
func (b *Bot) MeetAt(id int32, height float64) error {
	return b.act(func() error {
		if _, err := b.face(id); err != nil {
			return err
		}
		if b.game.habits.hitsByInteracting {
			const click, clickAt = 0, 2
			b.send("interact", func(w *wire.Writer) {
				w.VarInt(id)
				w.VarInt(clickAt)
				w.F32(0)
				w.F32(float32(height))
				w.F32(0)
				w.VarInt(mainHand)
				w.Bool(b.body.sneaking)
			})
			b.send("interact", func(w *wire.Writer) {
				w.VarInt(id)
				w.VarInt(click)
				w.VarInt(mainHand)
				w.Bool(b.body.sneaking)
			})
			return nil
		}
		b.send("interact", func(w *wire.Writer) {
			w.VarInt(id)
			w.VarInt(mainHand)
			w.Velocity(0, height, 0)
			w.Bool(b.body.sneaking)
		})
		return nil
	})
}

// Aim turns to a point, however far away it is, and lifts the view by some degrees.
func (b *Bot) Aim(to geom.Vec3, lift float32) error {
	return b.act(func() error {
		a := &b.body
		d := geom.Vec3{X: to.X - a.pos.X, Y: to.Y - a.pos.Y - eyeHeight, Z: to.Z - a.pos.Z}
		a.rot = geom.Rot{Yaw: float32(math.Atan2(-d.X, d.Z) * 180 / math.Pi), Pitch: float32(-math.Atan2(d.Y, math.Hypot(d.X, d.Z))*180/math.Pi) - lift}
		b.reportTurn()
		return nil
	})
}

// Use begins to use the item in the main hand, such as food or a bow. Release ends that.
func (b *Bot) Use() error {
	return b.act(func() error {
		sequence := b.nextSequence()
		b.send("use_item", func(w *wire.Writer) {
			w.VarInt(mainHand)
			w.VarInt(sequence)
			w.F32(b.body.rot.Yaw)
			w.F32(b.body.rot.Pitch)
		})
		return nil
	})
}

func (b *Bot) Release() error {
	return b.act(func() error {
		b.sendDig(b.game.habits.releaseUse, geom.BlockPos{X: noBlock, Y: noBlock, Z: noBlock}, geom.Down, 0)
		return nil
	})
}

// GetOff leaves what the bot rides on.
func (b *Bot) GetOff() error {
	return b.act(func() error {
		b.send("player_input", func(w *wire.Writer) { w.U8(inputSneak) })
		b.send("player_input", func(w *wire.Writer) { w.U8(0) })
		b.body.sentInput = 0
		return nil
	})
}

// Row moves the boat that the bot sits in.
func (b *Bot) Row(to geom.Vec3) error {
	return b.act(func() error {
		if b.body.vehicle == 0 {
			return fmt.Errorf("%w: the bot rides on nothing", ErrRefused)
		}
		b.send("move_vehicle", func(w *wire.Writer) {
			w.F64(to.X)
			w.F64(to.Y)
			w.F64(to.Z)
			w.F32(b.body.rot.Yaw)
			w.F32(0)
			w.Bool(false)
		})
		return nil
	})
}

// Health returns the health of the player, 0 when it is dead.
func (b *Bot) Health() float32 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.health
}

// Riding returns the entity that the bot sits on, or 0.
func (b *Bot) Riding() int32 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.body.vehicle
}

// OpenVehicle opens what the vehicle carries that the bot rides on.
func (b *Bot) OpenVehicle() error { return b.order("OPEN_INVENTORY", 0) }

// Glide spreads the wings of a bot that falls.
func (b *Bot) Glide() error { return b.order("START_FALL_FLYING", 0) }

// Leap lets the horse jump that the bot rides on. charge is from 0 to 100.
func (b *Bot) Leap(charge int32) error { return b.order("START_RIDING_JUMP", charge) }

func (b *Bot) order(name string, data int32) error {
	return b.act(func() error {
		n := slices.Index(b.game.data.Enums["ServerboundPlayerCommandPacket$Action"], name)
		if n < 0 {
			return fmt.Errorf("%w: no order %s", errOrder, name)
		}
		b.send("player_command", func(w *wire.Writer) {
			w.VarInt(0) // the server knows who asks
			w.VarInt(int32(n))
			w.VarInt(data)
		})
		return nil
	})
}

// WakeUp leaves the bed.
func (b *Bot) WakeUp() error { return b.order("STOP_SLEEPING", 0) }

// Drop throws away one of the held items, or all of them.
func (b *Bot) Drop(all bool) error {
	return b.act(func() error {
		action := b.game.habits.releaseUse - 1
		if all {
			action--
		}
		b.sendDig(action, geom.BlockPos{X: noBlock, Y: noBlock, Z: noBlock}, geom.Down, 0)
		return nil
	})
}
