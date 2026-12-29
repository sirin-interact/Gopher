package cmds

import (
	"math"
	"math/rand/v2"
	"strconv"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	spreadTries  = 10000
	spreadEffort = 64 // pairs of places that count as one step of work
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
	if c.env.Mover == nil || c.env.Reach == nil {
		return
	}
	run := c.inLevel(c.spread)
	rest := func() *command.Node {
		return command.Arg("respectTeams", command.Bool()).Then(command.Arg("targets", command.Entities(c.env.Data)).Do(run))
	}
	c.add(builtin("spreadplayers", command.Gamemaster).Then(command.Arg("center", command.Vec2()).Then(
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
	x, z := strconv.FormatFloat(middle.X, 'f', -1, 32), strconv.FormatFloat(middle.Z, 'f', -1, 32)
	least, ok, err := c.scatter(&f, spots)
	if err != nil {
		return 0, err
	}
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

// scatter looks for spots that are far enough from each other and safe. When it gives up it returns the smallest gap that was left.
func (c *Commands) scatter(f *field, spots []spot) (least float64, ok bool, err error) {
	for i := range spots {
		spots[i] = f.anywhere()
	}
	for range spreadTries {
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
		for i, at := range spots {
			safe, err := c.safe(f, at)
			if err != nil {
				return 0, false, err
			}
			if !safe {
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

func (c *Commands) safe(f *field, at spot) (bool, error) {
	v := geom.Vec3{X: at.x, Y: float64(f.level.Dim.MinY), Z: at.z}
	if !inBounds(v) {
		return false, nil
	}
	if f.level.Blocks.Column(command.BlockAt(v).Chunk()) == nil {
		if !c.reach(f.level, v) {
			return false, errVoid
		}
		if err := c.env.Reach(f.level, v); err != nil {
			return false, err
		}
	}
	y, below := c.standAt(f, at)
	if y > f.top || c.isAir(below) {
		return false, nil
	}
	info := &c.env.Data.States[below]
	if info.Fluid != 0 {
		return false, nil
	}
	if tags := c.env.Data.TagsOf("minecraft:block"); tags["minecraft:entities_can_teleport_to"] != nil {
		return c.env.Data.Tagged("minecraft:block", "minecraft:entities_can_teleport_to", info.Block), nil
	}
	return !c.env.Data.Tagged("minecraft:block", "minecraft:fire", info.Block), nil
}
