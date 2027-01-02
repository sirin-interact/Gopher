package entities

import "slices"

// restless reports whether something goes on with a being, of the kinds that only some species know, that must not stop.
func (t *thought) restless() bool {
	m := t.m
	if m.Air < fullAir || t.frost() > 0 {
		return true
	}
	if m.mind.mounts { // it looks for a chicken to ride on
		return true
	}
	if x := turningOf(m); x != nil && (x.Turns >= 0 || x.Sinks >= 0) {
		return true
	}
	if x, ok := m.Nature.(interface{ self() *Steed }); ok && x.self().poses != 0 {
		return true
	}
	switch x := m.Nature.(type) {
	case *Allay:
		_, _, called := t.allayHome(x)
		return called || t.w.s.allayDances(t.e)
	case *Armadillo:
		return x.State != armadilloIdle
	case *Axolotl:
		return m.Air < axolotlAir || x.playing > 0
	case *Bee:
		return x.Stung
	case *Breeze:
		return x.busy || x.flies
	case *Cat:
		return t.misses() || !x.owned() && !m.Stays && t.e.Age >= petStrayAge
	case *CopperGolem:
		return x.opened != 0
	case *Creaking:
		return x.crumbs > 0 || x.Home != nil
	case *deadVillager:
		return x.Left > 0
	case *Dolphin:
		return x.Moistness < dolphinMoist && !m.Still
	case *Fox:
		return x.stuck > 0
	case *Frog:
		return x.croaks > 0 || x.tongue > 0
	case *Goat:
		return x.phase != goatIdle
	case *Husk:
		return x.brings
	case *IronGolem:
		return x.offers > 0
	case *Llama:
		return x.ahead != 0
	case *Ocelot:
		return x.young > 0 || !x.Trusts && !m.Stays && t.e.Age >= petStrayAge
	case *Panda:
		return x.left > 0 || x.sneeze > 0 || x.shakes > 0
	case *Parrot:
		return t.misses()
	case *Pufferfish:
		return x.Puff > 0 || x.fear > 0
	case *Piglin:
		return x.admires > 0 || x.feasts > 0
	case *Ravager:
		return x.Bite > 0 || x.Stun > 0 || x.Roar > 0
	case *Shulker:
		return x.Peek != 0
	case *Silverfish:
		return x.wakes > 0
	case *Sniffer:
		return x.state != snifferIdles
	case *Squid:
		return x.Dark > 0
	case *Strider:
		return x.brings != nil
	case *SulfurCube:
		return x.Fuse >= 0
	case *Tadpole:
		return true // it grows
	case *TraderLlama:
		return x.ahead != 0 || !x.tame() && !m.Stays
	case *Turtle:
		return x.digs > 0
	case *Vex:
		return x.Life != Endless
	case *drownedLife:
		return x.rides
	case *ZombieHorse:
		return x.brings
	case *Warden:
		return !m.Stays || x.heard.on || x.coming.on || len(x.Grudges) > 0 || slices.Max(x.busy[:]) > 0
	case *Witch:
		return x.drinks > 0
	case *Wolf:
		return x.wet || t.misses()
	}
	return false
}

// misses reports whether a pet that nobody told to sit has its owner somewhere in the same level.
func (t *thought) misses() bool { return !t.m.Nature.(pet).pet().Sits && t.master() != nil }
