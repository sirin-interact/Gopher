package main

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"net"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

const (
	joinTimeout   = time.Minute
	actionTimeout = 30 * time.Second
	pingEvery     = 2 * time.Second
	longestPause  = 2 * time.Second
	hotbar        = 36 // first slot of the hotbar in the inventory window
)

// swarm is a number of bots that play on the same server.
type swarm struct {
	address string
	prefix  string
	count   int
	rate    float64
	radius  float64
	view    int8
	length  time.Duration
	data    *registry.Data
	game    *client.Game
	actions []action
	account func(name string) *client.Account // nil in offline mode
	record  func(state string, clientbound bool, packet []byte)
}

type action struct {
	name string
	do   func(ctx context.Context, p *player) error
}

func allActions() []action {
	return []action{{"walk", walk}, {"chat", chat}, {"dig", dig}, {"place", place}, {"click", click}}
}

func actionNames() (names []string) {
	for _, a := range allActions() {
		names = append(names, a.name)
	}
	return names
}

func findActions(list string) (found []action, err error) {
	all := allActions()
	for name := range strings.SplitSeq(list, ",") {
		i := slices.IndexFunc(all, func(a action) bool { return a.name == name })
		if i < 0 {
			return nil, fmt.Errorf("the bots cannot %q, only %s", name, strings.Join(actionNames(), ", "))
		}
		found = append(found, all[i])
	}
	return found, nil
}

// player is a bot with a will of its own.
type player struct {
	*client.Bot
	swarm  *swarm
	home   geom.Vec3
	random *rand.Rand
}

// run joins all bots, lets them play and waits until the last one has left.
func (s *swarm) run(ctx context.Context) *report {
	r := newReport(s.count)
	joining, playing := sync.WaitGroup{}, sync.WaitGroup{}
	over, end := context.WithCancel(ctx)
	defer end()
	start := time.Now()
	for i := range s.count {
		due := start.Add(time.Duration(float64(i) / s.rate * float64(time.Second)))
		joining.Add(1)
		playing.Go(func() {
			joined := sync.OnceFunc(joining.Done)
			defer joined()
			if !sleep(ctx, time.Until(due)) {
				return
			}
			s.play(over, i, r, joined)
		})
	}
	joining.Wait()
	r.started()
	sleep(ctx, s.length)
	r.stopped()
	end()
	playing.Wait()
	return r
}

func (s *swarm) play(ctx context.Context, i int, r *report, joined func()) {
	o := client.Options{Name: fmt.Sprintf("%s%d", s.prefix, i+1), Host: s.address, View: s.view}
	if s.account != nil {
		o.Account = s.account(o.Name)
	}
	if i == 0 {
		o.Record = s.record
	}
	limited, cancel := context.WithTimeout(ctx, joinTimeout)
	defer cancel()
	start := time.Now()
	bot, err := s.join(limited, o)
	if err != nil {
		if ctx.Err() == nil {
			r.lost(fmt.Errorf("join: %w", err))
		}
		return
	}
	r.joinedAfter(time.Since(start))
	joined()
	defer bot.Close()
	p := &player{bot, s, bot.Position(), rand.New(rand.NewPCG(uint64(i), 1))}
	var pings sync.WaitGroup
	defer pings.Wait()
	pings.Go(func() { p.ping(ctx, r) })
	for bot.Err() == nil && sleep(ctx, time.Duration(p.random.Int64N(int64(longestPause)))) {
		a := s.actions[p.random.IntN(len(s.actions))]
		limited, cancel := context.WithTimeout(ctx, actionTimeout)
		if err := bot.Ready(limited); err == nil {
			if err = a.do(limited, p); ctx.Err() == nil && bot.Err() == nil {
				r.did(a.name, err)
			}
		}
		cancel()
	}
	r.add(bot.Stats())
	if err := bot.Err(); err != nil {
		r.lost(err)
	}
}

func (s *swarm) join(ctx context.Context, o client.Options) (*client.Bot, error) {
	conn, err := new(net.Dialer).DialContext(ctx, "tcp", s.address)
	if err != nil {
		return nil, err
	}
	return s.game.Join(ctx, conn, o)
}

func (p *player) ping(ctx context.Context, r *report) {
	for sleep(ctx, pingEvery) {
		took, err := p.Ping(ctx)
		if err != nil {
			if ctx.Err() == nil && p.Ready(ctx) == nil {
				continue
			}
			return
		}
		r.answeredAfter(took)
	}
}

func sleep(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

func walk(ctx context.Context, p *player) error {
	angle, far := p.random.Float64()*2*math.Pi, p.random.Float64()*p.swarm.radius
	err := p.WalkTo(ctx, p.home.X+math.Cos(angle)*far, p.home.Z+math.Sin(angle)*far)
	if errors.Is(err, client.ErrStuck) { // an obstacle is not a fault of the server
		return nil
	}
	return err
}

func chat(ctx context.Context, p *player) error {
	line := fmt.Sprintf("message %d", p.random.Uint32())
	if err := p.Chat(line); err != nil {
		return err
	}
	_, err := p.Hear(ctx, func(m client.Message) bool { return strings.Contains(m.Text, line) })
	return err
}

// ground finds a block near the player that has room above it and does nothing when somebody clicks on it.
func (p *player) ground() (at geom.BlockPos, state registry.State, ok bool) {
	sides := [...]geom.BlockPos{{X: 2}, {X: -2}, {Z: 2}, {Z: -2}}
	side, here, d := sides[p.random.IntN(len(sides))], p.Position(), p.swarm.data
	at = geom.BlockPos{X: int32(math.Floor(here.X)) + side.X, Y: int32(math.Floor(here.Y)) + 1, Z: int32(math.Floor(here.Z)) + side.Z}
	above, _ := p.Block(at)
	for range 4 {
		at.Y--
		state, _ = p.Block(at)
		if d.States[above].Flags&registry.Air != 0 && len(d.Shapes[d.States[state].Collision]) > 0 {
			return at, state, d.BlockOf(state).Entity == registry.None
		}
		above = state
	}
	return at, state, false
}

func dig(ctx context.Context, p *player) error {
	at, state, ok := p.ground()
	if hardness := p.swarm.data.States[state].Hardness; !ok || hardness < 0 || hardness > 5 && !p.Creative() {
		return nil
	}
	return p.Dig(ctx, at, geom.Up)
}

func place(ctx context.Context, p *player) error {
	at, _, ok := p.ground()
	if !ok {
		return nil
	}
	if p.Creative() {
		if err := p.Give(0, "minecraft:stone", 64); err != nil {
			return err
		}
	}
	if err := p.Hold(0); err != nil {
		return err
	}
	if held := p.Held(); held.Count == 0 || p.swarm.data.Items[held.Item].Block <= 0 {
		return nil
	}
	_, err := p.Place(ctx, at, geom.Up)
	return errors.Join(err, p.CloseWindow())
}

// click picks up what is in one slot of the hotbar and puts it into another one.
func click(ctx context.Context, p *player) error {
	from, to := hotbar+p.random.IntN(9), hotbar+p.random.IntN(9)
	for _, slot := range []int{from, to, from} {
		if err := p.Click(slot, 0, client.Pickup); err != nil {
			return err
		}
	}
	_, err := p.Ping(ctx)
	return err
}
