package entities

import "github.com/sirin-interact/gopher/internal/domain/entity"

// goesOn gives e its new state in the place of the old one, which others may be busy with. resumes takes over what no file has.
func goesOn[T any](e, fresh *entity.Entity, resumes func(now, was *T)) {
	was, old := e.Logic.(*T)
	if now, same := fresh.Logic.(*T); old && same {
		if resumes != nil {
			resumes(now, was)
		}
		fresh.Logic = renewed(was, now)
	}
}

// renewed puts new content into what others hold.
func renewed[T any](was, now *T) *T {
	if was == nil || now == nil {
		return now
	}
	*was = *now
	return was
}

// follows changes what a move that is on its way leaves behind, as far as somebody has written something else.
func (d *drift) follows(now, was *drift) {
	if now.fire != was.fire {
		d.fire = now.fire
	}
	if now.age != was.age {
		d.age = now.age
	}
}

func (it *Item) resumes(was *Item) {
	it.grip, it.fallen, it.life, it.next, it.merge = was.grip, was.fallen, was.life, was.next, was.merge
	it.next.follows(&it.drift, &was.drift)
	if it.next.calm = false; it.Delay != was.Delay {
		it.next.delay = it.Delay
	}
}

func (o *Orb) resumes(was *Orb) {
	o.grip, o.fallen, o.ripe, o.target, o.given, o.next, o.merge = was.grip, was.fallen, was.ripe, was.target, was.given, was.next, was.merge
	o.next.follows(&o.drift, &was.drift)
}

func (x *Projectile) resumes(was *Projectile) {
	if x.carried, x.was = was.carried, was.was; x.Owner == was.Owner {
		x.shooter = was.shooter
	}
	x.sent, x.start, x.spot, x.wet, x.landed, x.returning, x.rested = was.sent, was.start, was.spot, was.wet, was.landed, was.returning, was.rested
	x.struck, x.killed, x.deeds, x.landing, x.flew, x.dice = was.struck, was.killed, was.deeds, was.landing, was.flew, was.dice
	x.work, x.passes = was.work, was.passes
	if was.stuck {
		x.in, x.held = was.in, was.held
	}
	if !x.flight.kept {
		x.dealt = was.dealt
	}
	if x.rocket != nil && was.rocket != nil {
		x.rocket.blocked, x.rocket.grip, x.rocket.pulls = was.rocket.blocked, was.rocket.grip, was.rocket.pulls
		x.rocket = renewed(was.rocket, x.rocket)
	}
}

func (h *Hull) resumes(was *Hull) {
	h.Damage, h.rocking, h.side, h.grip, h.age = was.Damage, was.rocking, was.side, was.grip, was.age
	h.was, h.stood, h.acted, h.owed, h.paid, h.alone = was.was, was.stood, was.acted, was.owed, was.paid, was.alone
	h.takes, h.meets, h.others, h.shoved, h.ahead, h.lets = was.takes, was.meets, was.others, was.shoved, was.ahead, was.lets
	h.noticed, h.treads, h.bumps, h.tread, h.work = was.noticed, was.treads, was.bumps, was.tread, was.work
	h.cargo = renewed(was.cargo, h.cargo)
}

func (x *Cart) resumes(was *Cart) {
	x.Hull.resumes(&was.Hull)
	x.force, x.aimed, x.ran, x.pulse, x.pace, x.railed, x.wet = was.force, was.aimed, was.ran, was.pulse, was.pace, was.railed, was.wet
	x.bumped, x.landed, x.jolt, x.glide = was.bumped, was.landed, was.jolt, was.glide
	x.order, x.bomb, x.cage = renewed(was.order, x.order), renewed(was.bomb, x.bomb), renewed(was.cage, x.cage)
}

func (x *Boat) resumes(was *Boat) {
	x.Hull.resumes(&was.Hull)
	x.reins, x.place, x.storm, x.sunken, x.alight = was.reins, was.place, was.storm, was.sunken, was.alight
	x.shifted, x.left = was.shifted, was.left
}

func (h *Hanging) resumes(was *Hanging) { h.wait, h.fall = was.wait, was.fall }

func (x *Cushion) resumes(was *Cushion) { x.wait, x.fire, x.fall = was.wait, was.fire, was.fall }

func (k *Knot) resumes(was *Knot) { k.wait = was.wait }

func (x *Crystal) resumes(was *Crystal) { *x = *was }

func (x *Eye) resumes(was *Eye) { x.ends = was.ends }

func (c *Cloud) resumes(was *Cloud) {
	if c.touched, c.work = was.touched, was.work; c.Owner == was.Owner {
		c.shooter = was.shooter
	}
}

func (x *Fangs) resumes(was *Fangs) {
	if x.bites, x.work = was.bites, was.work; x.Owner == was.Owner {
		x.owner = was.owner
	}
}

func (x *Bolt) resumes(was *Bolt) {
	x.turned, x.struck, x.fires, x.work = was.turned, was.struck, was.fires, was.work
}
