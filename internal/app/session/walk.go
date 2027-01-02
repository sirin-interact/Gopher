package session

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

const (
	patience     = 60   // ticks until a client counts as loaded without saying so
	resendAfter  = 20   // ticks without the answer to a teleport
	longestFloat = 80   // ticks in the air without a reason
	mostMoves    = 5    // positions in one tick that count for the allowed distance
	mostLate     = 100  // and that a client may bring later than it made them
	reachDown    = 0.55 // blocks below the feet of somebody who does not float

	farthest = 3e7
	highest  = 2e7

	walkLimit  = 100.0 // squared blocks per position message
	glideLimit = 300.0
	usualSpeed = 10.0 // multiplier of the settings that means the limits above

	usualTolerance = 0.0625

	// Changes since the last event below which plugins are not asked again.
	eventMove = 1.0 / 256
	eventTurn = 10.0

	poseGliding  = 1
	poseSleeping = 2
)

// walk is the state of the movement of a player.
type walk struct {
	loaded  bool // the client shows the world
	since   uint64
	pending int32 // number of the teleport the client has not confirmed, 0 for none
	held    bool  // stays where it is until it is put somewhere
	answers bool  // has confirmed a teleport and not moved since
	last    int32
	sentAt  uint64

	start     geom.Vec3 // where the player was at the start of the tick
	moves     int       // positions in this tick
	late      int       // positions that the client has had time for and not sent yet
	steps     int       // positions since the client's tick ended
	floating  bool      // did not sink with the last position
	airborne  int
	scolded   uint64    // tick of the last warning in the log
	told      geom.Vec3 // what plugins heard last
	toldAngle geom.Rot
	asked     Place
	saddle    entity.ID // what the client believes to ride on
}

func (w *walk) reset(p *Player) {
	*w = walk{last: w.last, scolded: w.scolded, since: p.s.now, told: p.body.Body.Pos, toldAngle: p.body.Body.Rot}
}

func finite(v ...float64) bool {
	for _, f := range v {
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return false
		}
	}
	return true
}

func clamp(v, limit float64) float64 { return min(max(v, -limit), limit) }

func wrap(degrees float32) float32 {
	d := math.Mod(float64(degrees), 360)
	if d >= 180 {
		d -= 360
	}
	if d < -180 {
		d += 360
	}
	return float32(d)
}

const badMove = "multiplayer.disconnect.invalid_player_movement"

func (p *Player) move(m in.Move) {
	if m.HasRot && m.Rot != p.body.Body.Rot || m.HasPos && m.Pos != p.body.Body.Pos {
		p.active = p.s.now
	}
	w := &p.walk
	if !finite(m.Pos.X, m.Pos.Y, m.Pos.Z, float64(m.Rot.Yaw), float64(m.Rot.Pitch)) {
		p.fault(badMove)
		return
	}
	if m.HasPos {
		if w.steps++; p.s.strict && w.steps > 1 {
			p.fault(badMove)
			return
		}
	}
	if w.loaded && w.pending == 0 && !w.held {
		p.step(m)
	}
}

// confirm ends the wait for a teleport. The client may have moved a little until then.
func (p *Player) confirm(m in.TeleportDone) {
	w := &p.walk
	if !finite(m.Pos.X, m.Pos.Y, m.Pos.Z, float64(m.Rot.Yaw), float64(m.Rot.Pitch)) {
		p.fault(badMove)
		return
	}
	if w.pending == 0 || m.ID != w.pending {
		return
	}
	w.pending = 0
	if p.s.settled && !w.held {
		p.step(in.Move{Pos: m.Pos, Rot: m.Rot, HasPos: true, HasRot: true, OnGround: p.body.Body.OnGround})
		w.floating = false
	}
	w.answers = w.pending == 0
}

const firstFall = 0.0784 // blocks that somebody falls in the first tick

// step checks a move of the client and carries it out.
func (p *Player) step(m in.Move) {
	w, from := &p.walk, p.body.Body
	to, answers := from, w.answers
	w.answers = false
	// clients answer a teleport as if they were in the air
	to.OnGround = m.OnGround || answers && m.HasPos && m.Pos == from.Pos && p.s.opt.Game.Stands(p.level, p.body, firstFall)
	if m.HasRot {
		to.Rot = geom.Rot{Yaw: wrap(m.Rot.Yaw), Pitch: float32(clamp(float64(m.Rot.Pitch), 90))}
	}
	if p.body.Vehicle == 0 && m.HasPos {
		to.Pos = geom.Vec3{X: clamp(m.Pos.X, farthest), Y: clamp(m.Pos.Y, highest), Z: clamp(m.Pos.Z, farthest)}
		if from.Pose == poseSleeping {
			if to.Pos.Minus(from.Pos).Squared() > 1 {
				p.place(from.Pos, from.Rot, 0)
			}
			return
		}
		if before := w.last; !p.allowed(&from, to.Pos) {
			if !p.gone && w.last == before { // else a plugin has sent the player elsewhere
				p.place(from.Pos, from.Rot, 0)
			}
			return
		}
	}
	if from.OnGround && !to.OnGround && to.Pos.Y > from.Pos.Y && !p.jump(&to) || !p.announce(&to) {
		return
	}
	if to.Rot != from.Rot {
		p.s.opt.Game.Look(p.body, to.Rot)
	}
	if p.body.Vehicle != 0 {
		return
	}
	if !p.s.opt.Game.Walk(p.body, to.Pos, to.OnGround) {
		w.floating = false
		return
	}
	if m.HasPos {
		w.floating = to.Pos.Y-from.Pos.Y >= -0.03125
	}
}

// stands reports whether something is right below the player, whatever its client says.
func (p *Player) stands() bool {
	if p.s.opt.Game.Stands(p.level, p.body, reachDown) {
		return true
	}
	at, found := p.body.Body.Pos, false
	other := func(e *entity.Entity) bool {
		found = e != p.body
		return !found
	}
	below := geom.AABB{Min: geom.Vec3{X: at.X - 0.3, Y: at.Y - reachDown, Z: at.Z - 0.3}, Max: geom.Vec3{X: at.X + 0.3, Y: at.Y, Z: at.Z + 0.3}}
	if x, ok := p.level.Ents.(*entity.Index); ok {
		x.Within(below, other) // no worker reads the store during a turn
	} else {
		p.level.Ents.InBox(below, other)
	}
	return found
}

// allowed reports whether a player can have come from one place to the other.
func (p *Player) allowed(from *entity.Body, to geom.Vec3) bool {
	w := &p.walk
	w.moves++
	if to == from.Pos {
		return true
	}
	if p.hurries(from, to, w.moves) {
		ok, warns := p.fails(to, TooQuickly, true)
		if whole := to.Minus(w.start); warns {
			p.scold("%s moved too quickly! %v,%v,%v", p.profile.Name, whole.X, whole.Y, whole.Z)
		}
		if !ok {
			return false
		}
	}
	if p.level.Blocks.Column(to.Chunk()) == nil {
		ok, _ := p.fails(to, IntoTheUnknown, false)
		return ok
	}
	if p.mode == spectator {
		return true
	}
	by := to.Minus(from.Pos)
	s := p.s.opt.Game.Step(p.level, p.body, by)
	if !s.Loaded {
		return false
	}
	rest := by.Minus(s.Got)
	if math.Abs(rest.Y) < 0.5 {
		rest.Y = 0
	}
	if wrong := p.mode != creative && rest.Squared() > p.s.Settings().MovedWrongly; wrong && !s.Stuck {
		ok, warns := p.fails(to, Wrongly, true)
		if warns {
			p.scold("%s moved wrongly!", p.profile.Name)
		}
		if !ok {
			return false
		}
	}
	if s.Blocked {
		ok, _ := p.fails(to, IntoBlock, false)
		return ok
	}
	return true
}

// fails asks whether a player may go somewhere although it cannot, and whether that is worth a warning.
func (p *Player) fails(to geom.Vec3, why uint8, warns bool) (ok, warn bool) {
	x := Mistake{why, warns}
	before := p.walk.last
	ok = p.s.events.Failing(p, to, &x)
	return ok && !p.gone && p.walk.last == before, x.Warns
}

// hurries reports whether a player gets too far in a tick with so many moves.
func (p *Player) hurries(from *entity.Body, to geom.Vec3, moves int) bool {
	limit := walkLimit
	if from.Pose == poseGliding {
		limit = glideLimit
	}
	if moves > max(mostMoves, p.walk.late) {
		moves = 1
	}
	scale := p.s.Settings().MovedTooQuickly / usualSpeed
	return to.Minus(p.walk.start).Squared()-from.Vel.Squared() > limit*scale*scale*float64(moves) && p.s.opt.Game.Hurries(p.level, p.body)
}

const scoldEvery = 20 // ticks

// scold writes a warning into the log, but not as often as a client can cause it.
func (p *Player) scold(format string, args ...any) {
	if w := &p.walk; w.scolded == 0 || p.s.now-w.scolded >= scoldEvery {
		w.scolded = p.s.now
		p.s.log.Warnf(format, args...)
	}
}

func (p *Player) jump(to *entity.Body) bool {
	before := p.walk.last
	p.walk.asked = Place{Level: p.level, Pos: to.Pos, Rot: to.Rot}
	back, ok := p.s.events.Jumping(p, &p.walk.asked)
	if p.gone || p.walk.last != before {
		return false // a plugin has teleported the player meanwhile
	}
	if !ok {
		p.Teleport(back, "PLUGIN")
	}
	return ok
}

// far reports whether plugins should hear of a move. Only an accepted step or announce advances the reference point.
func (w *walk) far(to geom.Vec3, rot geom.Rot) bool {
	turned := math.Abs(float64(w.toldAngle.Yaw-rot.Yaw)) + math.Abs(float64(w.toldAngle.Pitch-rot.Pitch))
	return to.Minus(w.told).Squared() > eventMove || turned > eventTurn
}

// announce asks plugins about a move that is long enough. They may stop it or send the player elsewhere.
func (p *Player) announce(to *entity.Body) bool {
	w, from := &p.walk, p.body.Body
	if !w.far(to.Pos, to.Rot) {
		return true
	}
	w.told, w.toldAngle = to.Pos, to.Rot
	wanted, before := Place{Level: p.level, Pos: to.Pos, Rot: to.Rot}, w.last
	w.asked = wanted
	accepted := p.s.events.Moving(p, &w.asked)
	switch at := w.asked; {
	case p.gone || w.last != before:
		return false // a plugin has teleported the player meanwhile
	case !accepted:
		back := Place{Level: p.level, Pos: from.Pos, Rot: from.Rot}
		if at != wanted && at.Level == p.level {
			back = at
		}
		w.told, w.toldAngle = back.Pos, back.Rot
		p.place(back.Pos, back.Rot, 0)
		return false
	case at != wanted:
		p.Teleport(at, "PLUGIN")
		return false
	}
	return true
}

// Teleport moves the player at once. It reports false when a plugin refused.
func (p *Player) Teleport(to Place, cause string) bool {
	if to.Level == nil {
		to.Level = p.level
	}
	if p.gone || !p.s.events.Teleporting(p, &to, cause) || p.gone {
		return false
	}
	to.Relative |= p.carried(cause, to.Level)
	if to.Level != p.level {
		to.Relative &^= relativeX | relativeY | relativeZ // the client has no place over there yet
		p.Respawn(to, KeepAttributes|KeepMetadata)
		return true
	}
	if p.s.opt.Game.Departs(p.body) && !p.gone {
		p.place(to.Pos, to.Rot, to.Relative)
	}
	return true
}

// carried is what the client keeps behind a portal or a pearl: its speed and how it looks. Everybody looks to the west at first in the End.
func (p *Player) carried(cause string, to *tick.Level) int32 {
	switch cause {
	case "ENDER_PEARL":
		if p.s.settled { // since 26.3 it stands still then
			return relativeYaw | relativePitch
		}
		return relativeSpeed | relativeYaw | relativePitch
	case "NETHER_PORTAL", "END_GATEWAY":
		return relativeSpeed | relativeYaw | relativePitch
	case "END_PORTAL":
		if to.Dim.Key == "minecraft:the_end" { // who comes home from there stands still
			return relativeSpeed | relativePitch
		}
	}
	return 0
}

// Hold ignores what the client says about its place until the player is put somewhere, because the place it goes to is not ready yet.
func (p *Player) Hold() { p.walk.held, p.walk.floating = true, false }

// Held reports whether nobody has put the player anywhere since Hold.
func (p *Player) Held() bool { return !p.gone && p.walk.held }

// Put makes the client follow to where its player is already, such as beside a vehicle that it left.
func (p *Player) Put() { p.place(p.body.Body.Pos, p.body.Body.Rot, 0) }

// PutFreely is Put for a client that goes on looking and moving as it does.
func (p *Player) PutFreely() {
	p.place(p.body.Body.Pos, p.body.Body.Rot, relativeSpeed|relativeYaw|relativePitch)
}

const (
	relativeX = 1 << iota
	relativeY
	relativeZ
	relativeYaw
	relativePitch

	relativeSpeed = 1<<9 - 1<<5 // along each axis, and it turns with the player

	// AllRelative is a teleport that a client adds to where it is, how it looks and how fast it goes.
	AllRelative = 1<<9 - 1
)

// place puts the player somewhere in its level and makes the client follow. Until it has, its own moves do not count.
func (p *Player) place(pos geom.Vec3, rot geom.Rot, relative int32) {
	p.placeFrom(p.body.Body, pos, rot, relative)
}

// placeFrom is place for a player whose client still believes in an old place.
func (p *Player) placeFrom(old entity.Body, pos geom.Vec3, rot geom.Rot, relative int32) {
	w := &p.walk
	pos = geom.Vec3{X: clamp(pos.X, farthest), Y: clamp(pos.Y, highest), Z: clamp(pos.Z, farthest)}
	p.s.opt.Game.Move(p.body, Place{Level: p.level, Pos: pos, Rot: rot})
	w.last, w.held = max(1, w.last+1), false
	w.pending, w.sentAt = w.last, p.s.now
	w.start, w.moves, w.floating, w.airborne = pos, 0, false, 0
	w.told, w.toldAngle = pos, rot
	m := out.Position{ID: w.pending, Pos: pos, Rot: rot, Relative: relative}
	for _, axis := range [...]struct {
		flag     int32
		now, was *float64
	}{{relativeX, &m.Pos.X, &old.Pos.X}, {relativeY, &m.Pos.Y, &old.Pos.Y}, {relativeZ, &m.Pos.Z, &old.Pos.Z}} {
		if relative&axis.flag != 0 {
			*axis.now -= *axis.was
		}
	}
	if relative&relativeYaw != 0 {
		m.Rot.Yaw -= old.Rot.Yaw
	}
	if relative&relativePitch != 0 {
		m.Rot.Pitch -= old.Rot.Pitch
	}
	p.getOff()
	p.viewer.Send(&m)
}

// getOff tells the client that it rides no more, because it does not go where it is put while it believes that it does.
func (p *Player) getOff() {
	was := p.walk.saddle
	if was == 0 || was == p.body.Vehicle {
		return
	}
	p.walk.saddle = 0
	m := out.Passengers{ID: int32(was)}
	if v := p.level.Ents.ByID(was); v != nil {
		for _, id := range v.Riders {
			m.Riders = append(m.Riders, int32(id))
		}
	}
	p.viewer.Send(&m)
}

// begin starts the checks of a new tick.
func (w *walk) begin(p *Player) {
	w.late = min(max(w.late+p.s.elapsed-w.moves, 0), mostLate)
	w.start, w.moves, w.saddle = p.body.Body.Pos, 0, p.body.Vehicle
}

// end looks after what a client should have done by now.
func (w *walk) end(p *Player) {
	now := p.s.now
	if !w.loaded && now-w.since >= patience {
		w.loaded = true
		if p.s.events.Shown(p, true); p.gone {
			return
		}
	}
	if w.pending != 0 && now-w.sentAt > resendAfter {
		// with a new number, the answers of a client with a long delay would always come too late
		w.sentAt = now
		p.viewer.Send(&out.Position{ID: w.pending, Pos: p.body.Body.Pos, Rot: p.body.Body.Rot})
	}
	riding := p.body.Vehicle != 0
	if p.mode == spectator || p.s.Settings().AllowFlight || !riding && (!w.floating || p.stands()) || p.s.opt.Game.Floats(p.level, p.body) {
		w.airborne = 0
		return
	}
	if w.airborne++; w.airborne > longestFloat {
		w.airborne = 0
		why, what := p.s.Settings().Flying, ""
		if riding {
			why, what = p.s.Settings().FlyingVehicle, " a vehicle"
		}
		p.s.log.Warnf("%s was kicked for floating%s too long!", p.profile.Name, what)
		p.Kick(or(why, "multiplayer.disconnect.flying"))
	}
}
