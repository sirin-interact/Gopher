package game

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/plugapi"
	"github.com/sirin-interact/gopher/internal/domain/item"
)

// TestFishingOfEveryVersion has somebody fish until a fish is caught, while a plugin listens.
func TestFishingOfEveryVersion(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		a := r.join("Alice")
		who, refuse := a.person(), true
		heard := map[plugapi.Fishing]int{}
		hear(h, func(x *event.PlayerFish) {
			state := plugapi.Fishing(x.State)
			heard[state]++
			x.XP = 5
			x.Cancelled = refuse || state == plugapi.FishingFailedAttempt
		})
		r.must("tp Alice 3.5 4 1.5")
		a.confirm()
		r.must("fill -4 3 3 11 3 14 minecraft:water")
		r.must(`give Alice minecraft:fishing_rod[minecraft:enchantments={"minecraft:lure":5}]`)
		a.look(0, 20)
		a.push(in.Use{})
		a.settle()
		if n := len(r.of("minecraft:fishing_bobber")); n != 0 {
			t.Fatalf("%d bobbers although a plugin refuses", n)
		}
		r.do(func() { refuse = false })
		for all, fish := 0, 0; fish == 0; {
			a.wait(1)
			a.push(in.Use{})
			a.settle()
			if n := len(r.of("minecraft:fishing_bobber")); n != 1 {
				t.Fatalf("%d bobbers", n)
			}
			all++
			r.until("a bite", func() (bites bool) {
				r.do(func() { bites = heard[plugapi.FishingBite] >= all })
				return bites
			})
			a.push(in.Use{})
			r.until("the catch", func() (got bool) {
				r.do(func() {
					st := who.screen.Inv.Get(1)
					if got = !st.Empty() && who.body.XP.Total == int32(5*all); !got {
						return
					}
					who.screen.Inv.Set(1, item.Stack{})
					if r.data.Tagged("minecraft:item", "minecraft:fishes", st.Item) {
						fish++
					}
				})
				return got
			})
			r.do(func() {
				if n := r.statistic(who.body, custom, "minecraft:fish_caught"); n != int32(fish) || heard[plugapi.FishingCaughtFish] != all {
					t.Errorf("%d of %d are fishes, the statistic says %d, the plugins heard %v", fish, all, n, heard)
				}
				if st := who.screen.Inv.Get(0); r.items.Damage(st) != int32(all) {
					t.Errorf("the rod has %d damage after %d catches", r.items.Damage(st), all)
				}
			})
		}
	})
}
