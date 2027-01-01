package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/geom"
)

const (
	gazeReach  = 6.0 // blocks to a player
	gazePauses = 30  // ticks, and at most as many again
	gazeLasts  = 45  // ticks, and at most as many again

	gazeBlinks     = 5 // the same for those who do so only for some ticks
	gazeBlinksMore = 32
)

// gaze is where a being of a kind looks after a pause. All shares are estimates.
type gaze struct {
	player float32 // share of the pauses after which it looks at a player close by
	brief  bool    // but only for some ticks
	aside  float32 // share of the others after which it looks aside
	most   float32 // degrees that it turns its head for that
	rooted bool    // it looks aside only where it stands
}

// gazes lets a being look at a player or aside after each pause, also while it walks.
func gazes(rank int8, x gaze) goal {
	always := func(*thought) bool { return true }
	return goal{name: "look_at_player", rank: rank, uses: looks, each: true, begin: always, stay: always, run: func(t *thought) {
		m := &t.m.mind
		if m.brain.blinks > 0 {
			m.brain.blinks--
			return
		}
		if x.rooted && m.watch == 0 && t.walking() {
			m.watching = 0
		}
		if m.watching <= 0 && !x.finds(t) {
			m.brain.blinks = gazePauses + m.dice.below(gazePauses+1)
			return
		}
		at := plus(t.b.Pos, m.glance)
		at.Y += float64(t.m.eyes)
		if m.watch != 0 {
			p := t.player(m.watch)
			if p == nil || between(p.Body.Pos, t.b.Pos) > gazeReach*gazeReach {
				m.watching = 0
				return
			}
			at = p.Body.Pos
			at.Y += float64(t.w.s.eye(p.Entity))
		}
		t.lookAt(at, headTurn)
		if m.watching--; m.watching == 0 {
			m.brain.blinks = gazePauses + m.dice.below(gazePauses+1)
		}
	}}
}

// finds chooses where a being looks next, and for how long. It returns false when it takes another pause.
func (x *gaze) finds(t *thought) bool {
	m := &t.m.mind
	m.watch, m.watching = 0, gazeLasts+m.dice.below(gazeLasts+1)
	p, far := t.nearest()
	if p != nil && far <= gazeReach*gazeReach && float32(m.dice.share()) < x.player && t.sees(p.Entity) {
		if m.watch = p.ID; x.brief {
			m.watching = gazeBlinks + m.dice.below(gazeBlinksMore)
		}
		return true
	}
	if float32(m.dice.share()) >= x.aside || x.rooted && t.walking() {
		m.watching = 0
		return false
	}
	m.watching += m.dice.below(gazeLasts)
	sin, cos := math.Sincos((float64(t.b.Rot.Yaw) + (2*m.dice.share()-1)*float64(x.most)) * math.Pi / 180)
	m.glance = geom.Vec3{X: -sin, Z: cos}
	return true
}
