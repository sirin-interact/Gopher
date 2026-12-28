package main

import (
	"fmt"
	"math"
)

// duel lets a second player strike the actor, who tells what it felt.
func duel(name, weapon string, prepare func(me, other *stage), strike func(me, other *stage)) scene {
	return scene{"duel " + name, func(s *stage) {
		o, err := openAs(s, s.lane+lanesApart)
		s.must(err)
		defer o.Close()
		foe := actor(o.lane)
		s.do("gamemode survival "+foe, "clear "+foe, "tp "+foe+" $8.5,0,10.5 180 0")
		if weapon != "" {
			s.do("give " + foe + " " + weapon)
		}
		if prepare != nil {
			prepare(s, o)
		}
		s.wait(35)
		s.mark()
		strike(s, o)
		s.wait(12)
		s.number("damage", 20-float64(s.last("set_health").number(0)), 0.01)
		for _, e := range s.seen("set_entity_motion", "add_entity_motion") {
			if e.words[0] == fmt.Sprint(s.Self()) {
				s.number("push", math.Hypot(e.number(1), e.number(3)), 0.02)
				s.number("lift", e.number(2), 0.02)
			}
		}
		s.text("told", s.told(s.Self()))
	}}
}

const lanesApart = 50 // between the numbers of an actor and its opponent

func blow(me, other *stage) { me.must(other.Attack(me.Self())) }

var duels = []scene{
	duel("with the hand", "", nil, blow),
	duel("with a sword", "diamond_sword", nil, blow),
	duel("with an axe on iron", "iron_axe", func(me, _ *stage) {
		for _, piece := range []string{"helmet", "chestplate", "leggings", "boots"} {
			me.wear("iron_" + piece)
		}
	}, blow),
	duel("with knockback", "wooden_sword[enchantments={knockback:2}]", nil, blow),
	duel("in the air", "diamond_sword", nil, func(me, other *stage) {
		me.do("tp @s $8.5,3,8.5")
		me.wait(7)
		blow(me, other)
	}),
	duel("in a jump", "diamond_sword", nil, func(me, other *stage) {
		me.Jump()
		me.wait(3)
		blow(me, other)
	}),
	duel("quickly", "diamond_sword", nil, func(me, other *stage) {
		blow(me, other)
		me.wait(3)
		blow(me, other)
		me.wait(3)
		blow(me, other)
	}),
	duel("against a shield", "diamond_axe", func(me, _ *stage) {
		me.do("clear @s", "give @s shield")
		me.wait(3)
		me.must(me.Use())
	}, blow),
	duel("with a snowball", "snowball 5", nil, func(me, other *stage) {
		other.must(other.Aim(me.Position(), 0))
		me.wait(1)
		me.must(other.Use())
	}),
	duel("with a bow", "bow", func(me, other *stage) { me.do("give " + actor(other.lane) + " arrow 5") }, func(me, other *stage) {
		at := me.Position()
		at.Y++
		other.must(other.Aim(at, 0))
		me.wait(1)
		me.must(other.Use())
		me.wait(8)
		me.must(other.Release())
	}),
}
