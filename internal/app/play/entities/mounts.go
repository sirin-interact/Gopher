package entities

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// mounts are the beings that players ride: horses and their like, llamas, camels, pigs and striders.
func mounts() batch {
	wolves, foes, warm := new([]registry.ID), new([]registry.ID), new([]registry.State)
	return batch{
		kinds: map[string]*species{
			"Horse": horseKind("horse"), "Donkey": horseKind("donkey"), "Mule": muleKind(), "SkeletonHorse": skeletonHorseKind(), "ZombieHorse": zombieHorseKind(),
			"Llama": llamaKind(1.2, wolves), "TraderLlama": traderLlamaKind(wolves, foes), "Camel": camelKind(), "CamelHusk": camelHuskKind(), "Strider": striderKind(warm),
		},
		flights: map[string]*flight{"LlamaSpit": llamaSpit()},
		learns: func(s *Entities) {
			*wolves = s.typesOf(func(_ registry.ID, x *registry.EntityType) bool { return x.Is("Wolf") })
			*foes = s.typesOf(func(_ registry.ID, x *registry.EntityType) bool {
				return x.Is("AbstractIllager") || slices.Contains(llamaFoes[:], x.Class)
			})
			*warm = s.statesOf(func(_ *registry.Block, id registry.ID) bool { return s.data.Tagged(blocks, striderWarmth, id) })
		},
		alters: func(s *Entities, kinds map[string]*species) {
			undeadHorsesAlter(s, kinds)
			pigAlters(s, kinds["Pig"])
		},
	}
}

// mountPace returns the most blocks per tick for a mount that gets on by some blocks per second.
func mountPace(speed float64) float64 { return speed/perSecond*1.25 + 0.1 }

const mountCalls = 400

// mountable gives a species what all mounts have in common.
func mountable(k *species, r *riding) *species {
	if k.rides, k.wards, k.wounded = r, mountSpared, mountWounded; r != nil {
		k.calls, k.cries = mountCalls, steedFrets
	}
	k.wears = func(m *Mob, slot uint8) bool {
		return mountTame(m) && (!m.Baby() || slot == BodyArmor || r != nil && r.early)
	}
	return k
}

// mountPanics is panics for what no mob rides, because that would steer it.
func mountPanics(rank int8, pace float64) goal {
	g := mountFears(panics(rank, pace))
	g.name = "horse_mount_panic"
	return g
}

// mountFears keeps a mount from panicking under a mob.
func mountFears(g goal) goal {
	runs := g.begin
	g.begin = func(t *thought) bool {
		return (len(t.e.Riders) == 0 || t.player(t.e.Riders[0]) != nil) && runs(t)
	}
	return g
}

// mountSpared keeps riders from hitting what they ride.
func mountSpared(_ *Entities, e *entity.Entity, _ *Mob, h *Hit) bool {
	return h.By != nil && h.By.Vehicle == e.ID && (h.Direct == nil || h.Direct == h.By)
}

// mountWounded lets the riders feel a fall as well, each as if it had fallen itself.
func mountWounded(s *Entities, e *entity.Entity, m *Mob, h *Hit) {
	fall := s.Damage(Fall)
	if h.Type != fall.Type {
		return
	}
	deep := m.Fallen
	for _, id := range slices.Clone(e.Riders) {
		r := s.roomOf(e)
		if o := r.ents.ByID(id); alive(o) && LivingOf(o) != nil {
			l := LivingOf(o)
			l.Fallen = deep
			damage, points := s.impact(r.space, o, &e.Body, l, geom.Vec3{Y: -deep})
			if l.Fallen = 0; points > 0 {
				s.Hurt(o, s.Damage(damage), points)
			}
		}
	}
}

// mountSound names the sounds of a mount. young is the voice of its foals, "" where they have none of their own.
func mountSound(voice, young string, loud float32) func(m *Mob, sound string) (name key.Key, volume, pitch float32) {
	return func(m *Mob, sound string) (key.Key, float32, float32) {
		volume, who := loud, voice
		if m.Baby() && young != "" {
			who = young
		}
		if sound == "eat" {
			volume = 1
		}
		return key.Key("minecraft:entity." + who + "." + sound), volume, 1
	}
}
