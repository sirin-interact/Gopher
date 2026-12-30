package cmds

import (
	"errors"
	"math"
	"math/rand/v2"
	"slices"
	"strconv"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	spreadTries  = 10000
	spreadEffort = 64 // pairs of places that count as one step of work

	// How many chunks are loaded in the background until there seems to be no safe land.
	usualLoads   = 256
	loadsPerSpot = 16
)

// spot is a place that a group of entities goes to, on the ground.
type spot struct{ x, z float64 }

func (a spot) from(b spot) float64 { return math.Hypot(a.x-b.x, a.z-b.z) }

// field is where entities are spread.
type field struct {
	level     *tick.Level
	low, high spot
	top       int32 // nobody stands above it
	apart     float64
}

func (c *Commands) addSpread() {
	if c.env.Mover == nil || c.env.Reach == nil || c.env.Fetch == nil {
		return
	}
	run := c.inLevel(c.spread)
	rest := func() *command.Node {
		return command.Arg("respectTeams", command.Bool()).Then(command.Arg("targets", command.Entities(c.env.Data)).Do(run))
	}
	c.add(builtin("spreadplayers", command.Gamemaster).Then(command.Arg("center", command.Vec2(c.env.Data)).Then(
		command.Arg("spreadDistance", command.Float(0)).Then(command.Arg("maxRange", command.Float(1)).Then(
			rest(), command.Word("under").Then(command.Arg("maxHeight", command.Int()).Then(rest())))))))
}

func (c *Commands) spread(src *Source, line *command.Context) (int, error) {
	targets, err := c.entities(src, line, "targets")
	if err != nil {
		return 0, err
	}
	l, middle := src.Level, command.Value[command.Position](line, "center").Resolve(src.origin())
	apart, reach := command.Value[float32](line, "spreadDistance"), float64(command.Value[float32](line, "maxRange"))
	f := field{level: l, low: spot{middle.X - reach, middle.Z - reach}, high: spot{middle.X + reach, middle.Z + reach}, top: l.Dim.MinY + l.Dim.Height(), apart: float64(apart)}
	if v, ok := command.Optional[int32](line, "maxHeight"); ok {
		if f.top = min(v, f.top); v < l.Dim.MinY {
			return 0, command.Fail("commands.spreadplayers.failed.invalid.height", v, l.Dim.MinY)
		}
	}
	groups, kind := make(map[string]int), "entities"
	place := make([]int, len(targets))
	if command.Value[bool](line, "respectTeams") {
		kind = "teams"
		for i, e := range targets {
			team := c.teamNameOf(e)
			if _, ok := groups[team]; !ok {
				groups[team] = len(groups)
			}
			place[i] = groups[team]
		}
	} else {
		for i := range targets {
			place[i] = i
		}
	}
	spots := make([]spot, len(targets))
	if kind == "teams" {
		spots = spots[:len(groups)]
	}
	x, z := nbt.Decimal(middle.X, 32), nbt.Decimal(middle.Z, 32)
	finish := func(src *Source, least float64, ok bool) (int, error) {
		if !ok {
			return 0, command.Fail("commands.spreadplayers.failed."+kind, len(spots), x, z, twoDigits(least))
		}
		if _, err := c.moveAll(targets, func(e *entity.Entity) Place {
			at := spots[place[indexOf(targets, e)]]
			y, _ := c.standAt(&f, at)
			return Place{Level: l, Pos: geom.Vec3{X: math.Floor(at.x) + 0.5, Y: float64(y), Z: math.Floor(at.z) + 0.5}, Rot: e.Body.Rot}
		}); err != nil {
			return 0, err
		}
		c.report(src, "commands.spreadplayers.success."+kind, len(spots), x, z, twoDigits(usualGap(spots)))
		return len(spots), nil
	}
	for i := range spots {
		spots[i] = f.anywhere()
	}
	s := &scattering{field: &f, spots: spots}
	if src.Machine || c.depth > 0 { // what comes after the line counts on everybody being there
		defer s.release()
		least, ok, err := c.scatter(s, func(missing []geom.ChunkPos) error { return c.stand(s, missing) })
		if err != nil {
			return 0, err
		}
		return finish(src, least, ok)
	}
	s.loads = usualLoads + loadsPerSpot*len(spots)
	return c.awaits(src, line.Line, func(done func(ending)) {
		c.scatterSlowly(s, func(least float64, ok bool, err error) {
			done(func(src *Source) (int, error) {
				defer s.release()
				if err != nil {
					return 0, err
				}
				return finish(src, least, ok)
			})
		})
	})
}

// stand loads chunks while everything stands still.
func (c *Commands) stand(s *scattering, missing []geom.ChunkPos) error {
	if !c.work(len(missing) * loadEffort) {
		return errVoid
	}
	c.fetch(s, func(error) {})
	for _, p := range missing {
		if err := c.env.Reach(s.level, geom.Vec3{X: float64(p.X) * 16, Z: float64(p.Z) * 16}); err != nil {
			return err
		}
	}
	return nil
}

// fetch loads the chunks of all spots at once, and lets go of those from before.
func (c *Commands) fetch(s *scattering, done func(error)) {
	before := s.held
	s.held = c.env.Fetch(s.level, s.chunks(s.spots), done)
	if before != nil {
		before()
	}
}

// scatterSlowly goes on with everything else while the land comes.
func (c *Commands) scatterSlowly(s *scattering, done func(least float64, ok bool, err error)) {
	least, ok, err := c.scatter(s, func(missing []geom.ChunkPos) error {
		if s.loads -= len(missing); s.loads < 0 {
			return errNowhere
		}
		return errWaits
	})
	if !errors.Is(err, errWaits) {
		if errors.Is(err, errNowhere) {
			err = nil
		}
		done(least, ok, err)
		return
	}
	left := c.budget
	c.fetch(s, func(err error) {
		if err != nil {
			done(0, false, err)
			return
		}
		now := c.budget
		c.budget = left
		c.scatterSlowly(s, done)
		c.budget = now
	})
}

func twoDigits(v float64) string { return strconv.FormatFloat(v, 'f', 2, 64) }

func indexOf(list []*entity.Entity, e *entity.Entity) int {
	for i, o := range list {
		if o == e || o.UUID == e.UUID { // a player may have a new body
			return i
		}
	}
	return 0
}

// usualGap is the average distance from each spot to its closest neighbour.
func usualGap(spots []spot) float64 {
	if len(spots) < 2 {
		return 0
	}
	sum := 0.0
	for i, a := range spots {
		least := math.MaxFloat64
		for j, b := range spots {
			if i != j {
				least = min(least, a.from(b))
			}
		}
		sum += least
	}
	return sum / float64(len(spots))
}

func (f *field) anywhere() spot {
	return spot{f.low.x + rand.Float64()*(f.high.x-f.low.x), f.low.z + rand.Float64()*(f.high.z-f.low.z)}
}

// scattering is a search for spots, which can go on where it had to wait for land.
type scattering struct {
	*field
	spots []spot
	tries int
	loads int    // of chunks in the background that may still come
	held  func() // lets go of the chunks around the spots, may be nil
}

func (s *scattering) release() {
	if s.held != nil {
		s.held()
	}
}

// These interrupt a scattering, until its land is there or for good.
var (
	errWaits   = errors.New("the land is not there yet")
	errNowhere = errors.New("there is no safe land")
)

// scatter looks for spots that are far enough from each other and safe. When it gives up it returns the smallest gap that was left.
// It asks load for the chunks that it has to look at.
func (c *Commands) scatter(s *scattering, load func([]geom.ChunkPos) error) (least float64, ok bool, err error) {
	f, spots := s.field, s.spots
	for ; s.tries < spreadTries; s.tries++ {
		if !c.work(1 + len(spots)*len(spots)/spreadEffort) {
			return 0, false, errVoid
		}
		moved := false
		least = math.MaxFloat32
		for i := range spots {
			moved = f.shove(spots, i, &least) || moved
		}
		if len(spots) == 1 {
			least = 0 // it has no neighbour
		}
		if moved {
			continue
		}
		if missing := slices.DeleteFunc(f.chunks(spots), func(p geom.ChunkPos) bool { return f.level.Blocks.Column(p) != nil }); len(missing) > 0 {
			if err := load(missing); err != nil {
				return least, false, err
			}
		}
		for i, at := range spots {
			if !c.safe(f, at) {
				spots[i], moved = f.anywhere(), true
			}
		}
		if !moved {
			return least, true, nil
		}
	}
	return least, false, nil
}

// shove moves a spot away from those that are too close, and back into the field.
func (f *field) shove(spots []spot, i int, least *float64) (moved bool) {
	at, close := spots[i], 0
	var sum spot
	for j, o := range spots {
		if i == j {
			continue
		}
		gap := at.from(o)
		if *least = min(*least, gap); gap < f.apart {
			close++
			sum.x, sum.z = sum.x+o.x-at.x, sum.z+o.z-at.z
		}
	}
	if close > 0 {
		moved = true
		if n := math.Hypot(sum.x, sum.z); n > 0 {
			at.x, at.z = at.x-sum.x/n, at.z-sum.z/n
		} else {
			at = f.anywhere()
		}
	}
	inside := spot{min(max(at.x, f.low.x), f.high.x), min(max(at.z, f.low.z), f.high.z)}
	moved = moved || inside != at
	spots[i] = inside
	return moved
}

// standAt returns where one stands at a spot: above the highest block with two blocks of air on it.
func (c *Commands) standAt(f *field, at spot) (y int32, below registry.State) {
	p := command.BlockAt(geom.Vec3{X: at.x, Z: at.z})
	col := f.level.Blocks.Column(p.Chunk())
	if col == nil {
		return f.top + 1, block.Air
	}
	low, high := f.level.Dim.MinY, f.level.Dim.MinY+f.level.Dim.Height()
	air := func(y int32) (registry.State, bool) {
		if y >= high || y < low {
			return block.Air, true
		}
		s := col.Get(p.X, y, p.Z)
		return s, c.isAir(s)
	}
	_, two := air(f.top + 1)
	y = f.top
	_, one := air(y)
	for y > low {
		y--
		s, here := air(y)
		if !here && one && two {
			return y + 1, s
		}
		one, two = here, one
	}
	return f.top + 1, block.Air
}

// chunk is where a spot lies, or false when that is outside of the world.
func (f *field) chunk(at spot) (geom.ChunkPos, bool) {
	v := geom.Vec3{X: at.x, Y: float64(f.level.Dim.MinY), Z: at.z}
	return command.BlockAt(v).Chunk(), inBounds(v)
}

func (f *field) chunks(spots []spot) (list []geom.ChunkPos) {
	for _, at := range spots {
		if p, ok := f.chunk(at); ok && !slices.Contains(list, p) {
			list = append(list, p)
		}
	}
	return list
}

func (c *Commands) safe(f *field, at spot) bool {
	if _, ok := f.chunk(at); !ok {
		return false
	}
	y, below := c.standAt(f, at)
	if y > f.top || c.isAir(below) {
		return false
	}
	info := &c.env.Data.States[below]
	if info.Fluid != 0 {
		return false
	}
	if tags := c.env.Data.TagsOf("minecraft:block"); tags["minecraft:entities_can_teleport_to"] != nil {
		return c.env.Data.Tagged("minecraft:block", "minecraft:entities_can_teleport_to", info.Block)
	}
	return !c.env.Data.Tagged("minecraft:block", "minecraft:fire", info.Block)
}
