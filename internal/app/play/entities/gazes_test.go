package entities

import (
	"math"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// headsOf returns for how many of some ticks a being that stays where it is looks at a player, and for how many its head is aside without that.
func (b *lab) headsOf(m *Mob, e *entity.Entity, ticks int) (gazes, aside int) {
	from, since := e.Body.Pos, 2
	for range ticks {
		b.pass(1)
		if since++; m.mind.looking > 0 {
			since = 0
		}
		if since < 2 && m.mind.watch != 0 { // most think of it in every second tick
			gazes++
		} else if since < 2 {
			aside++
		}
		if between(e.Body.Pos, from) > 0.01 {
			edit(e, func(b *entity.Body) { b.Pos = from })
			m.mind.way, m.mind.at = nil, 0
		}
	}
	return gazes, aside
}

// TestWhoGlancesAround has what the official servers show of those who are alone.
func TestWhoGlancesAround(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		for kind, glances := range map[string]bool{
			"rabbit": false, "turtle": false, "villager": false, "evoker": false, "pillager": false, "vindicator": false, "ravager": false, "silverfish": false,
			"goat": false, "sniffer": false, "cow": true, "creeper": true, "wolf": true, "camel": true, "armadillo": true, "frog": true,
		} {
			e, m := b.put(kind, 0.5, 64, 0.5)
			_, aside := b.headsOf(m, e, 3000)
			equal(t, kind+" looks aside", aside > 100, glances)
			b.exit(e, entity.Discarded)
		}
	})
}

// TestWhoLooksAtPlayers has the distances up to which beings look at players on the official servers, and for how many of 1000 ticks.
func TestWhoLooksAtPlayers(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 0.5)
		for _, x := range []struct {
			kind        string
			away        float64
			least, most int
		}{
			{"rabbit", 9.5, 150, 500}, {"rabbit", 10.5, 0, 0}, {"turtle", 7.5, 150, 500}, {"turtle", 8.5, 0, 0}, {"ravager", 7.5, 60, 250}, {"wandering_trader", 2.8, 60, 250},
			{"villager", 7.5, 60, 250}, {"villager", 8.5, 0, 0}, {"goat", 5.5, 450, 700}, {"goat", 6.5, 0, 0},
			{"camel", 5.5, 250, 500}, {"armadillo", 5.5, 250, 500}, {"sniffer", 5.5, 200, 500}, {"frog", 5.5, 200, 450}, {"frog", 6.5, 0, 0}, {"silverfish", 5, 0, 0},
			{"evoker", 2.9, 900, 1000}, {"evoker", 3.5, 0, 0}, {"vindicator", 3.5, 0, 0}, {"pillager", 14.5, 900, 1000}, {"pillager", 15.5, 0, 0},
		} {
			e, m := b.put(x.kind, 0.5+x.away, 64, 0.5)
			m.kind = gazers(m.kind)
			n, _ := b.headsOf(m, e, 10000)
			if n = int(math.Round(float64(n) / 10)); n < x.least || n > x.most {
				t.Errorf("a %s %v blocks away looks at the player in %d of 1000 ticks, want %d to %d", x.kind, x.away, n, x.least, x.most)
			}
			b.exit(e, entity.Discarded)
		}
	})
}

// gazers returns a kind that does nothing but look.
func gazers(k *species) *species {
	c := *k
	c.hunts, c.dreads = nil, ""
	c.goals = slices.DeleteFunc(slices.Clone(c.goals), func(g goal) bool { return g.uses != looks })
	return &c
}

// TestHeadsOfEndermites: after a look around it holds its head straight again, while the body of a zombie follows the head.
func TestHeadsOfEndermites(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		for kind, straight := range map[string]bool{"endermite": true, "zombie": false} {
			e, m := b.put(kind, 0.5, 64, 0.5)
			m.kind = gazers(m.kind)
			m.kind.goals = nil
			for range 15 {
				m.mind.look, m.mind.looking, m.mind.turn = geom.Vec3{X: -3, Y: 64, Z: 0.5}, lookFor, headTurn
				b.pass(1)
			}
			equal(t, kind+" looks aside", math.Round(float64(between180(e.Body.HeadYaw-e.Body.Rot.Yaw))), 90)
			b.pass(bodyWaits + bodyTurns + 20)
			equal(t, kind+" holds its head straight again", math.Abs(float64(between180(e.Body.HeadYaw-e.Body.Rot.Yaw))) < 1, straight)
			b.exit(e, entity.Discarded)
		}
	})
}

// TestFirmBodies: the body of somebody who stands comes to where the head looks, that of firm ones only as far as the neck demands.
func TestFirmBodies(t *testing.T) {
	for _, x := range []struct{ firm, head, want float32 }{{0, 25, 25}, {30, 25, 0}, {30, 50, 20}, {30, -50, -20}} {
		b := &entity.Body{}
		var p posture
		p.ahead(b, 0, x.firm)
		b.HeadYaw = x.head
		got := float32(0)
		for range 2 * (bodyWaits + bodyTurns) {
			got = p.ahead(b, 0, x.firm)
		}
		if got != x.want {
			t.Errorf("neck %v, head at %v: the body turns to %v, want %v", x.firm, x.head, got, x.want)
		}
	}
}
