package entities

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/entitytest"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// meddler changes hits as plugins do.
type meddler struct {
	Quiet
	rule func(h *Hit) bool
}

func (m *meddler) Hurting(_ *entity.Entity, h *Hit) bool { return m.rule == nil || m.rule(h) }

// layersAre compares what every layer adds to a hit.
func layersAre(t *testing.T, about string, got, want Layers) {
	t.Helper()
	for i := range want {
		near(t, fmt.Sprintf("%s, layer %d", about, i), got[i], want[i])
	}
}

// The numbers follow from the formulas on minecraft.wiki: 20 points of armor with 8 of toughness take 70 % of a hit of 10,
// Resistance II takes 40 % of the rest, Protection IV on one piece 16 % of that.
func TestLayersOfEveryVersion(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b, _ := newSpellLab(t, version)
			m := &meddler{}
			b.env.Listener = m
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			for slot, name := range map[uint8]string{Head: "diamond_helmet", Legs: "diamond_leggings", Feet: "diamond_boots"} {
				p.Inventory.Set(inventorySlots[slot], b.stack(name, 1))
			}
			p.Inventory.Set(inventorySlots[Chest], b.spelled("diamond_chestplate", "protection", 4))
			b.afflict(p.Entity, "resistance", 1, 1000)
			b.pass(1)
			var saw Layers
			var living bool
			m.rule = func(h *Hit) bool { saw, living = h.Layers(); return true }
			hit := func(e *entity.Entity, kind key.Key, amount float32) float64 {
				l := LivingOf(e)
				was := l.Health + l.Absorption
				l.pause, l.lastHurt = 0, 0
				b.Hurt(e, b.Damage(kind), amount)
				return float64(was - l.Health - l.Absorption)
			}
			p.Absorption = 1
			near(t, "a sword costs", hit(p.Entity, mobAttack, 10), 1.512)
			layersAre(t, "a sword", saw, Layers{LayerBase: 10, LayerArmor: -7, LayerResistance: -1.2, LayerMagic: -0.288, LayerAbsorption: -1})
			equal(t, "absorption afterwards", p.Absorption, 0)
			hit(p.Entity, "minecraft:falling_anvil", 10) // 7.5 against armor: 20 - 7.5/4 = 18.125 points
			layersAre(t, "an anvil", saw, Layers{LayerBase: 10, LayerHelmet: -2.5, LayerArmor: -7.5 * 18.125 / 25, LayerResistance: -7.5 * 6.875 / 25 * 0.4, LayerMagic: -7.5 * 6.875 / 25 * 0.6 * 0.16})
			hit(p.Entity, "minecraft:starve", 1)
			layersAre(t, "hunger", saw, Layers{LayerBase: 1})
			equal(t, "a player has layers", living, true)

			witch, _ := b.put("witch", 8.5, 64, 0.5)
			near(t, "magic costs a witch", hit(witch, "minecraft:magic", 10), 1.5)
			layersAre(t, "magic on a witch", saw, Layers{LayerBase: 10, LayerMagic: -8.5})
			blaze, _ := b.put("blaze", 10.5, 64, 0.5)
			near(t, "cold costs a blaze", hit(blaze, "minecraft:freeze", 2), 10)
			layersAre(t, "cold", saw, Layers{LayerBase: 2, LayerCold: 8})
			husk, _ := b.put("husk", 12.5, 64, 0.5)
			hit(husk, mobAttack, 5)
			LivingOf(husk).pause = 20
			b.Hurt(husk, b.Damage(mobAttack), 9)
			armor := saw[LayerArmor]
			layersAre(t, "a harder hit right afterwards", saw, Layers{LayerBase: 9, LayerPause: -5, LayerArmor: armor})
			equal(t, "a husk has some armor", armor < 0, true)
		})
	}
}

// Whoever looks at the layers of a hit changes nothing, and neither does who sets them to what they are. Together they are the health it costs.
func TestAskingForLayersChangesNothing(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b, _ := newSpellLab(t, version)
			m := &meddler{}
			b.env.Listener = m
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			front, _ := b.put("zombie", 0.5, 64, 2)
			behind, _ := b.put("zombie", 0.5, 64, -1)
			b.LivingStill(front, behind)
			shield := b.stack("shield", 1)
			p.Inventory.Set(inventorySlots[OffHand], shield)
			b.UseItem(p, true)
			b.pass(6)
			kinds := []key.Key{mobAttack, "minecraft:falling_anvil", "minecraft:magic", "minecraft:out_of_world", "minecraft:freeze", inLava, Fall}
			rng := rand.New(rand.NewPCG(7, 10))
			var saw Layers
			ways := []func(h *Hit) bool{
				nil,
				func(h *Hit) bool { saw, _ = h.Layers(); return true },
				func(h *Hit) bool { x, _ := h.Layers(); h.SetLayers(x); return true },
				func(h *Hit) bool { x, _ := h.Layers(); h.SetBase(float32(x[LayerBase])); return true },
			}
			for range 400 {
				gear := map[uint8]item.Stack{}
				for slot, name := range map[uint8]string{Head: "helmet", Chest: "chestplate", Legs: "leggings", Feet: "boots"} {
					if material := []string{"", "iron", "diamond", "netherite"}[rng.IntN(4)]; material != "" {
						gear[slot] = b.spelled(material+"_"+name, "protection", 1+rng.Int32N(4))
					}
				}
				absorption, last, resistance := rng.Int32N(3)*4, float32(rng.IntN(2))*rng.Float32()*4, rng.Int32N(3)
				kind, by, amount := kinds[rng.IntN(len(kinds))], []*entity.Entity{nil, front, behind}[rng.IntN(3)], rng.Float32()*25
				about, want := "", ""
				for i, way := range ways {
					for _, slot := range []uint8{Head, Chest, Legs, Feet} {
						p.Inventory.Set(inventorySlots[slot], gear[slot])
					}
					p.Inventory.Set(inventorySlots[OffHand], shield)
					b.ClearEffects(p.Entity, ByUnknown)
					if resistance > 0 {
						b.afflict(p.Entity, "resistance", resistance-1, 1000)
					}
					if absorption > 0 {
						b.afflict(p.Entity, "absorption", absorption/4-1, 1000)
					}
					p.wear(b.Entities)
					p.Health, p.Absorption, p.lastHurt, p.pause, p.Fire = 20, float32(absorption), last, 0, 0
					if last > 0 {
						p.pause = p.MostPause()
					}
					m.rule = way
					saw = Layers{}
					hurts := b.Hurt(p.Entity, Source{Type: b.Damage(kind).Type, By: by}, amount)
					got := fmt.Sprint(hurts, p.Health, p.Absorption, p.lastHurt, p.pause)
					for _, slot := range []uint8{Head, Chest, Legs, Feet, OffHand} {
						got += fmt.Sprint(" ", b.env.Items.Damage(p.Inventory.Get(inventorySlots[slot])))
					}
					if i == 0 {
						about, want = fmt.Sprintf("%v of %s after %v with %v of absorption, resistance %d", amount, kind, last, absorption, resistance), got
					} else if got != want {
						t.Fatalf("%s: %s, and %s in way %d", about, want, got, i)
					}
					if i == 1 && p.Health > 0 && hurts {
						near(t, about, float64(20+float32(absorption)-p.Health-p.Absorption), float64(saw.Until(LayerMagic)))
						near(t, about+", from its health", float64(20-p.Health), float64(saw.Until(LayerAbsorption)))
					}
					if p.Health <= 0 {
						b.Respawn(p, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}})
						p.Inventory.Set(inventorySlots[OffHand], shield)
						b.UseItem(p, true)
						b.pass(6)
					}
				}
			}
		})
	}
}

// Plugins decide over every layer, and what they leave alone follows from how hard the hit is now.
func TestPluginsDecideOverLayers(t *testing.T) {
	m := &meddler{}
	b := newMeadow(t, func(e *Env) { e.Listener, e.Spells = m, testSpells{} })
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	front, _ := b.put("zombie", 0.5, 64, 2)
	b.LivingStill(front)
	p.Inventory.Set(inventorySlots[Chest], b.enchanted("iron_chestplate"))
	p.Inventory.Set(inventorySlots[OffHand], b.stack("shield", 1))
	b.pass(1)
	change := func(layer Layer, to float64) func(h *Hit) bool {
		return func(h *Hit) bool {
			x, _ := h.Layers()
			x[layer] = to
			h.SetLayers(x)
			return true
		}
	}
	for _, c := range []struct {
		about      string
		shield     bool
		rule, same func(h *Hit) bool // two ways to say it, or one and what it costs
		amount     float32
		as         float32 // how hard a hit does the same when nobody meddles, 0: look at costs
		costs      float32
		absorption float32 // what is left of 4
	}{
		{about: "without a shield", rule: change(LayerShield, -3), amount: 0, costs: 0, absorption: 4},
		{about: "twice as hard", rule: func(h *Hit) bool { h.SetBase(h.Amount * 2); return true }, amount: 5, as: 10},
		{about: "twice as hard, in the old way", rule: func(h *Hit) bool { h.Amount *= 2; return true }, amount: 5, as: 10},
		{about: "only absorption", rule: func(h *Hit) bool { h.SetLayers(Layers{LayerBase: 9, LayerAbsorption: -3}); return true }, amount: 5, costs: 6, absorption: 1},
		{about: "no absorption", rule: func(h *Hit) bool { h.SetLayers(Layers{LayerBase: 9}); return true }, amount: 5, costs: 9, absorption: 4},
		{about: "more than all of it", rule: func(h *Hit) bool { h.SetLayers(Layers{LayerBase: 9, LayerArmor: -20}); return true }, amount: 5, costs: 0, absorption: 4},
		{about: "a shield that does nothing", shield: true, rule: func(h *Hit) bool { h.SetLayers(Layers{LayerBase: 9}); return true }, amount: 5, costs: 9, absorption: 4},
		{about: "a shield that takes a part", shield: true, rule: func(h *Hit) bool { h.SetLayers(Layers{LayerBase: 9, LayerShield: -4}); return true }, amount: 5, costs: 5, absorption: 4},
		{about: "a shield", shield: true, rule: func(h *Hit) bool { h.Layers(); return true }, amount: 5, costs: 0, absorption: 4},
	} {
		hit := func(rule func(*Hit) bool, amount float32) (float32, float32) {
			b.StopUsing(p)
			if c.shield {
				b.UseItem(p, true)
				b.pass(6)
			}
			m.rule = rule
			b.ClearEffects(p.Entity, ByUnknown)
			b.afflict(p.Entity, "absorption", 0, 1000)
			p.Health, p.Absorption, p.pause, p.lastHurt = 20, 4, 0, 0
			b.used()
			b.Hurt(p.Entity, Source{Type: b.Damage(mobAttack).Type, By: front}, amount)
			return 20 - p.Health, p.Absorption
		}
		costs, left := c.costs, c.absorption
		if c.as > 0 {
			costs, left = hit(nil, c.as)
		}
		got, absorption := hit(c.rule, c.amount)
		near(t, c.about, float64(got), float64(costs))
		near(t, c.about+", absorption", float64(absorption), float64(left))
	}
}

// During the pause after a hit only what is harder than the changed hit counts, and all of it together costs what the hardest one does.
func TestChangedHitsInARow(t *testing.T) {
	times := func(f float32) func(h *Hit) bool {
		return func(h *Hit) bool {
			x, _ := h.Layers()
			h.SetBase(float32(x[LayerBase]) * f)
			return true
		}
	}
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b, _ := newSpellLab(t, version)
			m := &meddler{}
			b.env.Listener = m
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			front, _ := b.put("zombie", 0.5, 64, 2)
			b.LivingStill(front)
			p.Inventory.Set(inventorySlots[OffHand], b.stack("shield", 1))
			b.pass(1)
			var saw Layers
			row := func(about string, rule func(h *Hit) bool, amounts []float32, costs []float64) {
				t.Helper()
				p.pause, p.lastHurt = 0, 0
				m.rule = func(h *Hit) bool { ok := rule(h); saw, _ = h.Layers(); return ok }
				for i, amount := range amounts {
					p.Health = 20
					b.Hurt(p.Entity, Source{Type: b.Damage(mobAttack).Type, By: front}, amount)
					near(t, fmt.Sprintf("%s, hit %d of %v costs", about, i, amount), float64(20-p.Health), costs[i])
				}
			}
			row("doubled", times(2), []float32{3, 5, 8, 9}, []float64{6, 0, 10, 0})
			layersAre(t, "doubled", saw, Layers{LayerBase: 16, LayerPause: -6})
			row("halved", times(0.5), []float32{10, 14, 6}, []float64{5, 2, 0})
			layersAre(t, "halved", saw, Layers{LayerBase: 7, LayerPause: -5})
			row("halved below the earlier one", times(0.5), []float32{10, 8, 12}, []float64{5, 0, 1})
			row("halved after the victim has halved it", func(h *Hit) bool { h.Amount /= 2; return times(0.5)(h) }, []float32{8, 12, 10}, []float64{2, 1, 0})
			row("left alone", times(1), []float32{3, 5}, []float64{3, 2})
			row("made to nothing", times(0), []float32{4}, []float64{0})
			equal(t, "it does not look like one that a shield has caught", p.lastHurt > 0, true)

			b.UseItem(p, true)
			b.pass(6)
			equal(t, "the shield is up", p.Blocking(), true)
			row("a shield that takes a part", func(h *Hit) bool { h.SetLayers(Layers{LayerBase: 20, LayerShield: -10}); return true }, []float32{5}, []float64{10})
			equal(t, "what the hit was", p.lastHurt, 10)
			b.StopUsing(p)
			m.rule, p.Health = nil, 20
			b.Hurt(p.Entity, b.Damage(mobAttack), 3)
			equal(t, "health after a weaker one", p.Health, 20)
			b.Hurt(p.Entity, b.Damage(mobAttack), 12)
			equal(t, "health after a harder one", p.Health, 18)
		})
	}
}

// A shield wears off only when it has stopped something, and a helmet not from what a plugin refuses.
func TestRefusedHitsWearNothing(t *testing.T) {
	d, m := entitytest.New(), &meddler{}
	d.Tags[damageTypes]["minecraft:damages_helmet"] = []registry.ID{d.ID(damageTypes, "minecraft:cactus")}
	b := newLabWith(t, d, func(e *Env) { e.Listener = m })
	b.blocks.Fill(-8, 63, -8, 8, 63, 8, "grass_block")
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	front, _ := b.put("zombie", 0.5, 64, 2)
	b.LivingStill(front)
	p.Inventory.Set(inventorySlots[Head], b.stack("iron_chestplate", 1))
	b.pass(1)
	for _, c := range []struct {
		about string
		rule  func(h *Hit) bool
		wears bool
	}{
		{"nobody minds", nil, true},
		{"refused", func(*Hit) bool { return false }, false},
	} {
		m.rule, p.pause, p.Health = c.rule, 0, 20
		b.used()
		b.Hurt(p.Entity, b.Damage("minecraft:cactus"), 8)
		equal(t, "a helmet wears off, "+c.about, b.used() > 0, c.wears)
	}
	p.Inventory.Set(inventorySlots[Head], item.Stack{})
	p.Inventory.Set(inventorySlots[OffHand], b.stack("shield", 1))
	for _, blocks := range []bool{true, false} {
		b.UseItem(p, true)
		b.pass(6)
		equal(t, "the shield is up", p.Blocking(), true)
		m.rule = func(h *Hit) bool {
			x, _ := h.Layers()
			if !blocks {
				x[LayerShield] = 0
			}
			h.SetLayers(x)
			return true
		}
		p.pause, p.Health = 0, 20
		b.used()
		hurts := b.Hurt(p.Entity, Source{Type: b.Damage(mobAttack).Type, By: front}, 4)
		equal(t, fmt.Sprint("the hit does something, blocks ", blocks), hurts, !blocks)
		equal(t, fmt.Sprint("the shield wears off, blocks ", blocks), b.used() > 0, blocks)
	}
}

// Things and armor stands have no layers.
func TestThingsHaveNoLayers(t *testing.T) {
	m := &meddler{}
	b := newMeadow(t, func(e *Env) { e.Listener = m })
	e := b.DropItem(b.level, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, geom.Vec3{}, b.stack("stone", 1), 0)
	asked := 0
	m.rule = func(h *Hit) bool {
		x, living := h.Layers()
		asked++
		equal(t, "layers of an item", living, false)
		equal(t, "the hit is all there is", x, Layers{LayerBase: 3})
		if h.SetBase(1); h.Amount != 1 {
			t.Errorf("set to %v", h.Amount)
		}
		h.SetLayers(Layers{LayerBase: 3, LayerArmor: -3})
		return true
	}
	b.Hurt(e, b.Damage("minecraft:cactus"), 3)
	equal(t, "asked", asked, 1)
	equal(t, "still there", e.Removed, entity.Alive)
}
