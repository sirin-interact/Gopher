package client

import (
	"context"
	"fmt"
	"math"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// flight is how a bot flies to its goal.
type flight struct {
	y, speed float64 // blocks, and blocks per tick
}

const (
	ticksPerSecond = 20
	hoverAfter     = 1200 // ticks without getting closer, because land that nobody has seen takes its time
)

func (g *goal) patience() int {
	if g.flight != nil {
		return hoverAfter
	}
	return stuckAfter
}

// FlyTo flies straight to a place with so many blocks per second, as players in creative mode can. It waits for chunks that are not there yet.
func (b *Bot) FlyTo(ctx context.Context, to geom.Vec3, speed float64) error {
	if err := b.act(func() error {
		if !b.mayFly {
			return fmt.Errorf("%w: the bot cannot fly", ErrRefused)
		}
		b.body.flying = true
		b.send("player_abilities", func(w *wire.Writer) { w.U8(flagFlying) })
		return nil
	}); err != nil {
		return err
	}
	return b.goTo(ctx, &goal{x: to.X, z: to.Z, nearest: math.Inf(1), flight: &flight{y: to.Y, speed: speed / ticksPerSecond}})
}

// Hover rises and stays in the air like the client of a cheat, which nobody has allowed to fly.
func (b *Bot) Hover(ctx context.Context, height float64) error {
	at := b.Position()
	if err := b.act(func() error {
		b.body.flying = true
		return nil
	}); err != nil {
		return err
	}
	return b.goTo(ctx, &goal{x: at.X, z: at.Z, nearest: math.Inf(1), flight: &flight{y: at.Y + height, speed: hoverSpeed / ticksPerSecond}})
}

const hoverSpeed = 3 // blocks per second
