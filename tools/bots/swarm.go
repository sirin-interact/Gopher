package main

import (
	"context"
	"errors"
	"fmt"
	"io"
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
	joinTimeout  = time.Minute
	pingEvery    = 2 * time.Second
	longestPause = 2 * time.Second
	hotbar       = 36 // first slot of the hotbar in the inventory window
)

// swarm is a number of bots that play on the same server.
type swarm struct {
	address string
	prefix  string
	count   int
	rate    float64
	radius  float64
	far     float64 // blocks between places that nobody has seen, and between the bots that go there
	speed   float64 // blocks per second in the air
	view    int8
	lenient bool
	length  time.Duration
	limit   time.Duration // for each action
	data    *registry.Data
	game    *client.Game
	actions []action
	account func(name string) *client.Account // nil in offline mode
	record  func(state string, clientbound bool, packet []byte)
	samples io.Writer // nil for none
	bots    sync.Map  // *client.Bot by name
}

type action struct {
	name    string
	do      func(ctx context.Context, p *player) error
	lasting bool // goes on until the time is over
}

func usualActions() []action {
	return []action{{name: "walk", do: walk}, {name: "watch", do: watch}, {name: "chat", do: chat}, {name: "dig", do: dig}, {name: "place", do: place}, {name: "click", do: click},
		{name: "fight", do: fight}}
}

// rareActions only happen on request.
func rareActions() []action {
	return []action{{name: "stand", do: stand}, {name: "explore", do: explore, lasting: true}, {name: "leap", do: leap}}
}

func namesOf(actions []action) (names []string) {
	for _, a := range actions {
		names = append(names, a.name)
	}
	return names
}

func findActions(list string) (found []action, err error) {
	all := slices.Concat(usualActions(), rareActions())
	for name := range strings.SplitSeq(list, ",") {
		i := slices.IndexFunc(all, func(a action) bool { return a.name == name })
		if i < 0 {
			return nil, fmt.Errorf("the bots cannot %q, only %s", name, strings.Join(namesOf(all), ", "))
		}
		found = append(found, all[i])
	}
	return found, nil
}

// errIdle means that there was nothing to do for an action.
var errIdle = errors.New("no opportunity")

// player is a bot with a will of its own.
type player struct {
	*client.Bot
	swarm  *swarm
	report *report
	number int
	leaps  int
	home   geom.Vec3
	random *rand.Rand
}

// run joins all bots, lets them play, and waits until every action has come to its end and the last bot has left.
func (s *swarm) run(ctx context.Context) *report {
	r := newReport(s.count)
	joining, playing := sync.WaitGroup{}, sync.WaitGroup{}
	over, end := context.WithCancel(ctx)
	defer end()
	sampled := make(chan error, 1)
	sampling, enough := context.WithCancel(context.Background())
	if s.samples != nil {
		go func() { sampled <- s.sampleEvery(sampling, time.Second, r) }()
	} else {
		sampled <- nil
	}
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
			s.play(ctx, over, i, r, joined)
		})
	}
	joining.Wait()
	r.started()
	sleep(ctx, s.length)
	r.stopped()
	end()
	playing.Wait()
	enough()
	if err := <-sampled; err != nil {
		r.did("sample", err)
	}
	return r
}

func (s *swarm) play(ctx, over context.Context, i int, r *report, joined func()) {
	o := client.Options{Name: fmt.Sprintf("%s%d", s.prefix, i+1), Host: s.address, View: s.view, Lenient: s.lenient}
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
	s.bots.Store(o.Name, bot)
	defer s.bots.Delete(o.Name)
	p := &player{Bot: bot, swarm: s, report: r, number: i + 1, home: bot.Position(), random: rand.New(rand.NewPCG(uint64(i), 1))}
	var pings sync.WaitGroup
	pings.Go(func() { p.ping(ctx, over, r) })
	for turn := i; bot.Err() == nil && sleep(over, time.Duration(p.random.Int64N(int64(longestPause)))); turn++ {
		if a := s.actions[turn%len(s.actions)]; a.lasting {
			p.last(over, a, r)
		} else {
			p.act(ctx, a, r)
		}
	}
	pings.Wait()
	limited, cancelSettle := context.WithTimeout(ctx, s.limit)
	defer cancelSettle()
	stats, err := bot.FinalStats(limited)
	s.bots.Delete(o.Name)
	r.add(stats, time.Since(start))
	if lost := bot.Err(); lost != nil {
		r.lost(lost)
	} else if ctx.Err() == nil {
		r.did("settle", err)
	}
}

// act does something and reports how it went, unless the bot is lost or the user has stopped the program.
func (p *player) act(ctx context.Context, a action, r *report) {
	limited, cancel := context.WithTimeout(ctx, p.swarm.limit)
	defer cancel()
	err := p.Ready(limited)
	if err == nil {
		err = a.do(limited, p)
	}
	if ctx.Err() == nil && p.Err() == nil {
		r.did(a.name, err)
	}
}

// last does something until the time is over, which is no failure.
func (p *player) last(over context.Context, a action, r *report) {
	err := a.do(over, p)
	if over.Err() != nil {
		err = nil
	}
	if p.Err() == nil {
		r.did(a.name, err)
	}
}

func (s *swarm) join(ctx context.Context, o client.Options) (*client.Bot, error) {
	conn, err := new(net.Dialer).DialContext(ctx, "tcp", s.address)
	if err != nil {
		return nil, err
	}
	return s.game.Join(ctx, conn, o)
}

func (p *player) ping(ctx, over context.Context, r *report) {
	for p.Err() == nil && sleep(over, pingEvery) {
		p.act(ctx, action{name: "ping", do: func(ctx context.Context, p *player) error {
			took, err := p.Ping(ctx)
			if err == nil {
				r.answeredAfter(took)
			}
			return err
		}}, r)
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
	// Somebody who was sent far away stays there.
	if here := p.Position(); math.Hypot(here.X-p.home.X, here.Z-p.home.Z) > 2*p.swarm.radius {
		p.home = here
	}
	angle, far := p.random.Float64()*2*math.Pi, p.random.Float64()*p.swarm.radius
	return p.WalkTo(ctx, p.home.X+math.Cos(angle)*far, p.home.Z+math.Sin(angle)*far)
}

const (
	lookEvery = 50 * time.Millisecond
	nearby    = 0.01 // blocks between the place where a player stands and the one where others see it
)

// watch compares where the bot sees another one with where that one is. All of them pause often enough to be caught up with.
func watch(ctx context.Context, p *player) error {
	type sight struct {
		client.Entity
		bot *client.Bot
	}
	var seen []sight
	for _, e := range p.Entities() {
		if other, ok := p.swarm.bots.Load(e.Name); ok {
			seen = append(seen, sight{e, other.(*client.Bot)})
		}
	}
	if len(seen) == 0 {
		return errIdle
	}
	e, here := seen[p.random.IntN(len(seen))], true
	for here {
		at := e.bot.Position()
		if math.Hypot(math.Hypot(e.Pos.X-at.X, e.Pos.Y-at.Y), e.Pos.Z-at.Z) < nearby {
			return nil
		}
		if !sleep(ctx, lookEvery) {
			return fmt.Errorf("%s is seen at %v and stands at %v: %w", e.Name, e.Pos, at, ctx.Err())
		}
		e.Entity, here = p.Entity(e.ID)
	}
	return errIdle
}

func chat(ctx context.Context, p *player) error {
	line := fmt.Sprintf("message %d", p.random.Uint32())
	if err := p.Chat(line); err != nil {
		return err
	}
	_, err := p.Hear(ctx, func(m client.Message) bool {
		return strings.Contains(m.Text, line) && (m.From == "" || m.From == p.Name())
	})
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
		return errIdle
	}
	return p.Dig(ctx, at, geom.Up)
}

func place(ctx context.Context, p *player) error {
	at, _, ok := p.ground()
	if !ok {
		return errIdle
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
		return errIdle
	}
	_, err := p.Place(ctx, at, geom.Up)
	return errors.Join(err, p.CloseWindow())
}

const armLength = 3 // blocks

// fight hits what lives next to the bot.
func fight(ctx context.Context, p *player) error {
	here := p.Position()
	for _, e := range p.Entities() {
		id := p.swarm.data.ID("minecraft:entity_type", e.Type)
		if math.Hypot(math.Hypot(e.Pos.X-here.X, e.Pos.Y-here.Y), e.Pos.Z-here.Z) > armLength || p.swarm.data.Entities[id].Is("Projectile") ||
			e.Type == "minecraft:item" || e.Type == "minecraft:experience_orb" {
			continue
		}
		if err := p.Attack(e.ID); err != nil && !errors.Is(err, client.ErrReach) {
			return err
		}
		_, err := p.Ping(ctx)
		return err
	}
	return errIdle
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
