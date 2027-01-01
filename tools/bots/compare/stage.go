package main

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

const (
	tick     = 50 * time.Millisecond
	ground   = -60 // the first free layer of the flat world of the game
	patience = 60 * time.Second
	apart    = 512 // blocks between the fields of two players

	missing = -999 // stands for a number that a server did not show
)

// quiet are packets that come all the time or tell nothing about the game.
var quiet = []string{"level_chunk_with_light", "light_update", "chunk_batch_start", "chunk_batch_finished", "bundle_delimiter", "keep_alive",
	"set_time", "commands", "update_recipes", "update_advancements", "update_tags", "recipe_book_add", "chunks_biomes"}

// event is a packet of the server.
type event struct {
	at     time.Duration // since the last mark
	packet string
	words  []string
}

func (e event) String() string { return e.packet + " " + strings.Join(e.words, " ") }

func (e event) number(i int) float64 {
	v, err := strconv.ParseFloat(e.word(i), 64)
	if err != nil {
		return math.NaN()
	}
	return v
}

// word is a value, empty when the packet does not have it.
func (e event) word(i int) string {
	if i >= len(e.words) {
		return ""
	}
	return e.words[i]
}

func (e event) tick() float64 { return math.Round(float64(e.at) / float64(tick)) }

// note is one thing that a scene has seen.
type note struct {
	Name  string  `json:"name"`
	Text  string  `json:"text,omitempty"`
	Value float64 `json:"value"`
	Give  float64 `json:"give,omitempty"` // how far two servers may differ
}

// stage is where a scene plays: a flat field with one player, who may use every command.
type stage struct {
	*client.Bot
	lane    int
	address string
	ctx     context.Context
	data    *registry.Data
	game    *client.Game
	notes   []note

	mu     sync.Mutex
	start  time.Time
	events []event
	points float64 // of experience in all, at the last mark
}

func open(ctx context.Context, d *registry.Data, g *client.Game, address string, lane int) (*stage, error) {
	s := &stage{ctx: ctx, lane: lane, address: address, data: d, game: g, start: time.Now()}
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, patience)
	defer cancel()
	s.Bot, err = g.Join(ctx, conn, client.Options{Name: actor(lane), Host: address, View: 5, Lenient: true, Watch: s.watch})
	if err != nil {
		return nil, err
	}
	if err := s.Settle(ctx); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

func actor(lane int) string { return fmt.Sprintf("Actor%d", lane) }

func (s *stage) watch(packet string, values func() []string) {
	if slices.Contains(quiet, packet) {
		return
	}
	words := values()
	if packet == "system_chat" && strings.Contains(words[0], "chat.type.admin") {
		return // what other players do
	}
	for i, w := range words {
		words[i] = strings.ReplaceAll(w, actor(s.lane), "Actor")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, event{time.Since(s.start), packet, words})
}

// fault ends a scene.
type fault struct{ error }

func (s *stage) must(err error) {
	if err != nil {
		panic(fault{err})
	}
}

func (s *stage) limit() context.Context {
	ctx, cancel := context.WithTimeout(s.ctx, patience)
	context.AfterFunc(ctx, cancel)
	return ctx
}

// place is a point of the field in a command, such as $4,0,8.5 with the height above the ground.
var place = regexp.MustCompile(`\$(-?[\d.]+),(-?[\d.]+),(-?[\d.]+)`)

func (s *stage) places(line string) string {
	return place.ReplaceAllStringFunc(line, func(p string) string {
		var x, y, z float64
		fmt.Sscanf(p, "$%f,%f,%f", &x, &y, &z)
		return fmt.Sprint(x+float64(s.lane*apart), " ", y+ground, " ", z)
	})
}

// do runs commands and returns once the server has done so.
func (s *stage) do(lines ...string) {
	for _, line := range lines {
		s.must(s.Command(s.places(line)))
	}
	s.must(s.Command("list"))
	_, err := s.Hear(s.limit(), func(m client.Message) bool { return strings.HasPrefix(m.Text, "commands.list.players") })
	s.must(err)
}

func (s *stage) wait(ticks int) {
	select {
	case <-time.After(time.Duration(ticks) * tick):
	case <-s.Done():
		s.must(s.Err())
	case <-s.ctx.Done():
		s.must(s.ctx.Err())
	}
}

// mark forgets what has happened and lets the time begin.
func (s *stage) mark() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, e := range s.events {
		if e.packet == "set_experience" {
			s.points = e.number(2)
		}
	}
	s.start, s.events = time.Now(), nil
}

// seen lists the packets since the mark, of all kinds or the given ones.
func (s *stage) seen(packets ...string) []event {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.DeleteFunc(slices.Clone(s.events), func(e event) bool { return len(packets) > 0 && !slices.Contains(packets, e.packet) })
}

// until waits for the first packet that fits.
func (s *stage) until(ticks int, packet string, fits func(event) bool) (event, bool) {
	for end := time.Now().Add(time.Duration(ticks) * tick); ; s.wait(1) {
		for _, e := range s.seen(packet) {
			if fits == nil || fits(e) {
				return e, true
			}
		}
		if time.Now().After(end) {
			return event{}, false
		}
	}
}

func (s *stage) number(name string, value, give float64) {
	if math.IsNaN(value) {
		value = missing
	}
	s.note(note{Name: name, Value: value, Give: give})
}

func (s *stage) text(name, text string) { s.note(note{Name: name, Text: text}) }

func (s *stage) note(n note) {
	name := n.Name
	for i := 2; slices.ContainsFunc(s.notes, func(other note) bool { return other.Name == n.Name }); i++ {
		n.Name = fmt.Sprint(name, " #", i)
	}
	s.notes = append(s.notes, n)
}

// clean prepares the field for the next scene: grass, air, and a healthy player with empty hands in the middle.
func (s *stage) clean() {
	s.revive()
	s.do("gamemode survival @s", "tp @s $8.5,0,8.5 0 0")
	s.must(s.Settle(s.limit()))
	const others = "kill @e[type=!player,distance=..99]"
	s.do("setblock $8,0,8 water")
	s.wait(2) // puts out the player
	s.do(others, "clear @s", "effect clear @s", "xp set @s 0 levels", "xp set @s 0 points",
		"fill $-8,0,-8 $24,29,24 air", "fill $-8,-1,-8 $24,-1,24 grass_block", "fill $-8,-3,-8 $24,-2,24 dirt",
		others, "effect give @s instant_health 1 9", "effect give @s saturation 1 200")
	s.wait(4)
	s.do("effect clear @s")
	s.must(s.CloseWindow())
	s.must(s.Hold(0))
	s.wait(4)
	s.mark()
}

// revive waits until a dead player is back in the world.
func (s *stage) revive() {
	for end := time.Now().Add(patience); s.Health() <= 0 && time.Now().Before(end); {
		s.wait(1)
	}
	s.must(s.Ready(s.limit()))
}

// play runs a scene on a clean field.
func (s *stage) play(run func(*stage)) (notes []note, err error) {
	defer func() {
		if r := recover(); r != nil {
			f, ok := r.(fault)
			if !ok {
				panic(r)
			}
			notes, err = s.notes, f.error
		}
	}()
	s.notes = nil
	s.clean()
	run(s)
	return s.notes, s.Err()
}

func (s *stage) at(x, y, z int32) geom.BlockPos {
	return geom.BlockPos{X: int32(s.lane*apart) + x, Y: ground + y, Z: z}
}

// block names what is at a place.
func (s *stage) block(p geom.BlockPos) string {
	state, ok := s.Block(p)
	if !ok {
		return "nothing"
	}
	return strings.TrimPrefix(string(s.data.AppendState(nil, state)), "minecraft:")
}

// near returns the entity of a kind that is next to the player.
func (s *stage) near(kind string) client.Entity {
	var found client.Entity
	s.within(func() bool {
		best := math.Inf(1)
		me := s.Position()
		for _, e := range s.Entities() {
			if away := math.Hypot(e.Pos.X-me.X, e.Pos.Z-me.Z); string(e.Type) == "minecraft:"+kind && away < best {
				best, found = away, e
			}
		}
		return found.ID != 0
	}, "no "+kind)
	return found
}

func (s *stage) within(ok func() bool, problem string) {
	for range 40 {
		if ok() {
			return
		}
		s.wait(1)
	}
	s.must(errors.New(problem))
}

// x is a coordinate as it would be on the first field.
func (s *stage) x(v float64) float64 { return v - float64(s.lane*apart) }

// about keeps the packets whose first value is an entity.
func about(id int32, events []event) []event {
	return slices.DeleteFunc(events, func(e event) bool { return len(e.words) == 0 || e.words[0] != fmt.Sprint(id) })
}
