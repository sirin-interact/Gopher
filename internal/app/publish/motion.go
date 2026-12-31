package publish

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

const (
	unitsPerBlock = 4096
	leastMove     = 128  // squared units
	leastSpeed    = 1e-7 // squared change
	refreshEvery  = 60   // updates until a position is repeated
	syncEvery     = 400  // updates until a position is sent in full
)

// pose is where clients believe an entity to be, in the units they count in.
type pose struct {
	x, y, z          int64
	yaw, pitch, head int8
	ground           bool
}

func units(v float64) int64 { return int64(math.Floor(v*unitsPerBlock + 0.5)) }

func angle(degrees float32) int8 { return int8(int64(math.Floor(float64(degrees) * 256 / 360))) }

// degrees returns a number that angle turns into a again.
func degrees(a int8) float32 { return (float32(a) + 0.5) * 360 / 256 }

func poseOf(b *entity.Body) pose {
	if b.Hold != nil {
		at := b.Hold.Block
		return pose{int64(at.X) * unitsPerBlock, int64(at.Y) * unitsPerBlock, int64(at.Z) * unitsPerBlock, angle(b.Rot.Yaw), angle(b.Rot.Pitch), 0, false}
	}
	return ownPose(b)
}

func ownPose(b *entity.Body) pose {
	return pose{units(b.Pos.X), units(b.Pos.Y), units(b.Pos.Z), angle(b.Rot.Yaw), angle(b.Rot.Pitch), angle(b.HeadYaw), b.OnGround}
}

func (p *pose) position() geom.Vec3 {
	return geom.Vec3{X: float64(p.x) / unitsPerBlock, Y: float64(p.y) / unitsPerBlock, Z: float64(p.z) / unitsPerBlock}
}

func (p *pose) rotation() geom.Rot { return geom.Rot{Yaw: degrees(p.yaw), Pitch: degrees(p.pitch)} }

// motion is what was sent about the movement of an entity. Changes are always relative to that.
type motion struct {
	before, now pose // the last two states clients were told; new viewers start with the first and get the step as well
	velocity    geom.Vec3
	updates     int
	unsynced    int
	riding      bool
	living      bool // clients hear of its own place, also when it holds on to a block
	urgent      bool
	riders      []int32
	way         []out.CartStep // of a minecart in its experiment, not told yet
	last        out.CartStep   // where that ends
	quiet       int            // ticks since it was told something
}

func (m *motion) pose(b *entity.Body) pose {
	if m.living {
		return ownPose(b)
	}
	return poseOf(b)
}

func (m *motion) start(b *entity.Body) {
	m.now = m.pose(b)
	m.before, m.velocity, m.last = m.now, b.Vel, stepTo(b)
}

func fits(d int64) bool { return d == int64(int16(d)) }

// move appends the packets that bring clients up to date.
func (w *worker) move(dst []byte, t *tracked) []byte {
	m, e := &t.motion, t.entity
	m.before = m.now
	if g, ok := e.Logic.(glider); ok && w.p.glides {
		if way, ok := g.TakePath(); ok && e.Vehicle == 0 {
			return w.glide(dst, t, way)
		}
		m.way = m.way[:0]
	}
	if !m.urgent && e.MetaDirt == 0 && (w.p.now+uint64(t.id))%t.interval != 0 {
		return dst
	}
	next := m.pose(&e.Body)
	m.updates++
	m.unsynced++
	dx, dy, dz := next.x-m.now.x, next.y-m.now.y, next.z-m.now.z
	turned := next.yaw != m.now.yaw || next.pitch != m.now.pitch
	riding := e.Vehicle != 0
	switch {
	case riding:
		if turned || !m.riding {
			w.moving = out.EntityMove{ID: int32(t.id), Rot: next.rotation(), HasRot: true, OnGround: next.ground}
			dst = w.append(dst, &w.moving)
		}
	case m.riding || next.ground != m.now.ground || m.unsynced > syncEvery || !fits(dx) || !fits(dy) || !fits(dz):
		w.syncing = out.EntitySync{ID: int32(t.id), Pos: next.position(), Vel: e.Body.Vel, Rot: e.Body.Rot, HeadYaw: e.Body.HeadYaw, OnGround: next.ground}
		dst = w.append(dst, &w.syncing)
		m.unsynced = 0
	default:
		moved := dx*dx+dy*dy+dz*dz >= leastMove || m.updates%refreshEvery == 0
		if moved || turned {
			w.moving = out.EntityMove{ID: int32(t.id), Rot: next.rotation(), HasPos: moved, HasRot: turned, OnGround: next.ground}
			if moved {
				w.moving.DX, w.moving.DY, w.moving.DZ = int16(dx), int16(dy), int16(dz)
			}
			dst = w.append(dst, &w.moving)
		}
		if !moved {
			next.x, next.y, next.z = m.now.x, m.now.y, m.now.z
		}
	}
	m.riding = riding
	if next.head != m.now.head {
		w.turning = out.EntityHead{ID: int32(t.id), Yaw: degrees(next.head)}
		dst = w.append(dst, &w.turning)
	}
	m.now = next
	return w.speed(dst, t)
}

// speed appends the velocity when it changed. Players tell theirs themselves, and withers steer by themselves.
func (w *worker) speed(dst []byte, t *tracked) []byte {
	m, v := &t.motion, t.entity.Body.Vel
	if t.owner == nil && !t.steers || m.urgent {
		dx, dy, dz := v.X-m.velocity.X, v.Y-m.velocity.Y, v.Z-m.velocity.Z
		change := dx*dx + dy*dy + dz*dz
		if m.urgent || change > leastSpeed || change > 0 && v == (geom.Vec3{}) {
			w.pushing = out.EntityVelocity{ID: int32(t.id), Vel: v}
			dst = w.append(dst, &w.pushing)
			m.velocity = v
		}
	}
	m.urgent = false
	return dst
}

func ridersChanged(sent []int32, now []entity.ID) bool {
	if len(sent) != len(now) {
		return true
	}
	for i, id := range now {
		if sent[i] != int32(id) {
			return true
		}
	}
	return false
}

func (w *worker) ridersOf(e *entity.Entity) *out.Passengers {
	w.riders = w.riders[:0]
	for _, id := range e.Riders {
		w.riders = append(w.riders, int32(id))
	}
	w.carrying = out.Passengers{ID: int32(e.ID), Riders: w.riders}
	return &w.carrying
}
