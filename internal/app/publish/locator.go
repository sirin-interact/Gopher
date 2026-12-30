package publish

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// Signal is what the locator bars of others get from a player or another being.
type Signal struct {
	Sends, Hears float64 // how far, in blocks
	Color        int32   // RGB, below 0 for the usual one
	Style        key.Key // empty for the usual one
}

const (
	locatorPause  = 10            // ticks between two looks at the others
	locatorCrowd  = 200           // from which on the pauses are longer, so that the work grows only with the number of players
	mostWaypoints = 128           // for one client, which could not tell more of them apart
	roughFrom     = 332           // blocks from which on clients learn only the angle
	leastTurn     = math.Pi / 360 // that is worth an update
)

const (
	trackWaypoint uint8 = iota
	forgetWaypoint
	moveWaypoint
)

const (
	waypointBlock uint8 = iota + 1
	waypointChunk
	waypointAngle
)

// beacon is somebody who can be on locator bars.
type beacon struct {
	Signal
	id        entity.UUID
	pos       geom.Vec3
	spectator bool
}

// waypoint is what a client knows of a beacon.
type waypoint struct {
	round uint64 // the last one that found it
	color int32
	style key.Key
	kind  uint8
	place geom.BlockPos
	angle float32
}

// signal collects what the locator bars show. It returns after how many ticks a client is next.
func (p *Publisher) signal() {
	if p.signalOf == nil || p.now%locatorPause != 0 {
		return
	}
	p.locatorPause = locatorPause * max(uint64((len(p.viewers)+locatorCrowd-1)/locatorCrowd), 1)
	for _, l := range p.open {
		l.beacons = l.beacons[:0]
	}
	for _, v := range p.viewers {
		if v.level == nil {
			continue
		}
		s := p.signalOf(v.body)
		v.hears = s.Hears
		if s.Sends > 0 {
			v.level.beacons = append(v.level.beacons, beacon{s, v.body.UUID, v.body.Body.Pos, v.spectator})
		}
	}
	if p.beaconsOf == nil {
		return
	}
	for _, l := range p.open {
		if l.viewers == 0 {
			continue
		}
		for _, e := range p.beaconsOf(l.Level) {
			l.beacons = append(l.beacons, beacon{Signal: p.signalOf(e), id: e.UUID, pos: e.Body.Pos})
		}
	}
}

// locate brings the locator bar of a client up to date.
func (w *worker) locate(v *Viewer) {
	if w.p.locatorPause == 0 || (w.p.now+uint64(v.index)*locatorStride)%w.p.locatorPause != 0 {
		return
	}
	at, found := v.body.Body.Pos, 0
	everything := v.spectator && v.hears > 0 // however far away it is
	for i := range v.level.beacons {
		b := &v.level.beacons[i]
		reach := min(b.Sends, v.hears)
		dx, dy, dz := b.pos.X-at.X, b.pos.Y-at.Y, b.pos.Z-at.Z
		away := dx*dx + dy*dy + dz*dz
		if b.id == v.body.UUID || !everything && away >= reach*reach || b.spectator && !v.spectator || v.Hides(b.id) {
			continue
		}
		old, known := v.waypoints[b.id]
		if !known && len(v.waypoints) >= mostWaypoints {
			continue
		}
		next := waypoint{round: w.p.now, color: b.Color, style: b.Style}
		block := geom.BlockPos{X: int32(math.Floor(b.pos.X)), Y: int32(math.Floor(b.pos.Y)), Z: int32(math.Floor(b.pos.Z))}
		switch chunk := block.Chunk(); {
		case away >= roughFrom*roughFrom:
			next.kind, next.angle = waypointAngle, float32(math.Atan2(0-dx, dz))
			if turned := math.Abs(float64(next.angle - old.angle)); old.kind == waypointAngle && min(turned, 2*math.Pi-turned) < leastTurn {
				next.angle = old.angle
			}
		case v.Has(chunk):
			next.kind, next.place = waypointBlock, block
		default:
			next.kind, next.place = waypointChunk, geom.BlockPos{X: chunk.X, Z: chunk.Z}
		}
		found++
		op := trackWaypoint
		if known && old.kind == next.kind && old.color == next.color && old.style == next.style {
			op = moveWaypoint
		}
		if old.round = next.round; old != next {
			w.mark(b.id, op, next)
		}
		if v.waypoints == nil {
			v.waypoints = map[entity.UUID]waypoint{}
		}
		v.waypoints[b.id] = next
	}
	if found == len(v.waypoints) {
		return
	}
	for id, x := range v.waypoints {
		if x.round != w.p.now {
			delete(v.waypoints, id)
			w.mark(id, forgetWaypoint, waypoint{color: -1})
		}
	}
}

// locatorStride spreads the clients over the ticks.
const locatorStride = 7

func (w *worker) mark(id entity.UUID, op uint8, x waypoint) {
	w.waypoint = out.Waypoint{ID: id, Op: op, Kind: x.kind, Color: x.color, Style: x.style, Place: x.place, Angle: x.angle}
	w.out = w.append(w.out, &w.waypoint)
}
