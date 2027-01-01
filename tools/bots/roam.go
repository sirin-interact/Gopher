package main

import (
	"context"
	"fmt"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/geom"
)

const (
	aloft  = 300.5 // above all mountains
	ashore = 1     // chunks around a player that let it move
	sight  = 8     // chunks around a player that fill the picture
)

// stand leaves everything to the server.
func stand(context.Context, *player) error { return nil }

// explore takes a bot, which has to be an operator in creative mode, to a line of its own and flies along it until the time is over.
func explore(ctx context.Context, p *player) error {
	z := float64(p.number)*p.swarm.far + 0.5
	if err := p.send(ctx, 0.5, z, ashore); err != nil {
		return err
	}
	return p.FlyTo(ctx, geom.Vec3{X: p.swarm.speed * p.swarm.length.Seconds() * 4, Y: aloft, Z: z}, p.swarm.speed)
}

// leap sends a bot, which has to be an operator, far away and measures how long it has to wait there.
func leap(ctx context.Context, p *player) error {
	p.leaps++
	x, z, start := float64(p.leaps)*p.swarm.far+0.5, float64(p.number)*p.swarm.far+0.5, time.Now()
	if err := p.send(ctx, x, z, ashore); err != nil {
		return err
	}
	ground := time.Since(start)
	if err := p.Arrive(ctx, x, z, sight); err != nil {
		return err
	}
	p.report.leapt(ground, time.Since(start))
	return nil
}

func (p *player) send(ctx context.Context, x, z float64, chunks int32) error {
	ctx, cancel := context.WithTimeout(ctx, p.swarm.limit)
	defer cancel()
	if err := p.Command(fmt.Sprintf("tp @s %.1f %.1f %.1f", x, aloft, z)); err != nil {
		return err
	}
	return p.Arrive(ctx, x, z, chunks)
}
