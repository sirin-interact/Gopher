package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// ominousPatterns are the layers of the banner of captains, from the lowest on.
var ominousPatterns = [...][2]string{
	{"cyan", "rhombus"}, {"light_gray", "stripe_bottom"}, {"gray", "stripe_center"}, {"light_gray", "border"},
	{"black", "stripe_middle"}, {"light_gray", "half_horizontal"}, {"light_gray", "circle"}, {"black", "border"},
}

// OminousBanner is what captains wear on their heads.
func (s *Entities) OminousBanner() item.Stack {
	layers := nbt.NewList(nbt.CompoundKind)
	for _, x := range ominousPatterns {
		layers.Append(nbt.NewCompound().Put("color", x[0]).Put("pattern", "minecraft:"+x[1]))
	}
	st := s.with(s.one("minecraft:white_banner"), "minecraft:banner_patterns", layers)
	st = s.with(st, "minecraft:item_name", nbt.NewCompound().Put("translate", "block.minecraft.ominous_banner"))
	st = s.with(st, "minecraft:rarity", "uncommon")
	return s.with(st, "minecraft:tooltip_display", nbt.NewCompound().Put("hidden_components", nbt.NewList(nbt.String, "minecraft:banner_patterns")))
}

// crown gives a captain its banner, which it always drops. It may still vanish.
func (s *Entities) crown(e *entity.Entity) {
	m, ok := e.Logic.(*Mob)
	if !ok {
		return
	}
	banner, stays := s.OminousBanner(), m.Stays
	if banner.Count > 0 && !item.Same(m.Gear[Head], banner) {
		s.equip(e, m, Head, banner)
		m.Stays = stays
	}
}

// raids reports whether a raider has a raid: its own until it dies, or any close by.
func (s *Entities) raids(e *entity.Entity, x *Raider) bool {
	return x.Raid != 0 && !LivingOf(e).Dead() || s.raided != nil && s.raided(e)
}

// WatchRaids takes who knows whether a raid goes on around a being.
func (s *Entities) WatchRaids(raided func(*entity.Entity) bool) { s.raided = raided }

const (
	bannerRun  = 1.15 // pace of pillagers and vindicators that have seen a banner
	bannerWalk = 1
)

// orphaned reports whether a raider may become the captain, because its wave has none.
func orphaned(t *thought) bool {
	x := RaiderOf(t.e)
	return x.Active && !x.Led
}

// fetchesBanner lets a raider run to the banner of a dead captain that lies in its sight.
func (x *illagerKit) fetchesBanner(rank int8, pace float64) goal {
	return farmRarely(10, goal{name: "raider_obtain_raid_leader_banner", rank: rank, uses: walks, begin: func(t *thought) bool {
		if !orphaned(t) || !t.mayLook() {
			return false
		}
		o := x.bannerNear(t, t.sight())
		return o != nil && t.leave(o.Body.Pos, pace)
	}, stay: func(t *thought) bool { return orphaned(t) && t.walking() }, end: halts})
}

// bannerNear returns the closest banner of a captain on the ground, or nil.
func (x *illagerKit) bannerNear(t *thought, reach float64) (best *entity.Entity) {
	most := reach * reach
	t.w.items(entity.Grow(t.b.Box(), reach, reach, reach), func(o *entity.Entity, it *Item) bool {
		if it.Stack.Count <= 0 || it.Stack.Item != x.banner.Item {
			return true
		}
		if far := between(o.Body.Pos, t.b.Pos); far <= most && item.Same(it.Stack, x.banner) {
			best, most = o, far
		}
		return true
	})
	return best
}

// takesBanners lets a raider pick such a banner up when it touches it.
func (x *illagerKit) takesBanners(act func(*thought)) func(*thought) {
	return func(t *thought) {
		act(t)
		if !orphaned(t) || (t.e.Age+int32(t.e.ID))%lookForItems != 0 {
			return
		}
		if o := x.bannerNear(t, itemReach+1); o != nil && entity.Overlap(entity.Grow(t.b.Box(), itemReach, 0, itemReach), o.Body.Box()) {
			t.plan(deed{do: takesOver, other: o.ID})
		}
	}
}

// takesOver makes a raider the captain of its wave.
func takesOver(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	o, x := s.roomOf(e).ents.ByID(d.other), RaiderOf(e)
	if !alive(o) || x.Led || m.Still {
		return
	}
	if it, ok := o.Logic.(*Item); ok && s.snatch(e, m, o, it, 1).Count > 0 {
		x.Leads, x.Patrols, x.Led = true, true, true
		s.crown(e)
	}
}
