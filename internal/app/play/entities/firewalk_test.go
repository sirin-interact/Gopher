package entities

import "testing"

func TestAnimalsAndFolkStayOutOfFire(t *testing.T) {
	kinds := map[string]bool{
		"cow": false, "pig": false, "chicken": false, "wolf": false, "hoglin": false, "goat": false, "villager": false, "wandering_trader": false, "piglin": false,
		"piglin_brute": false, "breeze": false, "zombie": true, "spider": true, "wither_skeleton": true,
	}
	for _, belt := range []string{"magma_block", "campfire[lit=true]"} {
		crossings(t, func(b *lab) { b.blocks.Fill(3, 63, -1, 5, 63, 1, belt) }, kinds)
	}
	crossings(t, func(b *lab) {
		b.blocks.Fill(3, 63, -1, 5, 63, 1, "netherrack")
		b.blocks.Fill(3, 64, -1, 5, 64, 1, "fire")
	}, kinds)
	crossings(t, func(b *lab) { b.blocks.Fill(3, 63, -1, 5, 63, 0, "magma_block") }, map[string]bool{"cow": true, "villager": true, "piglin": true})
}

// TestUndeadWadeThroughLava lets those who do not burn cross a belt of lava and get out of it again.
func TestUndeadWadeThroughLava(t *testing.T) {
	lava := func(b *lab) { b.blocks.Fill(3, 63, -1, 5, 63, 1, "lava") }
	crossings(t, lava, map[string]bool{"zombified_piglin": true, "wither_skeleton": true, "zombie": false, "piglin": false})
	for _, name := range []string{"zombified_piglin", "wither_skeleton"} {
		inLane(t, lava, func(t *testing.T, b *lab, _ func(string) bool) {
			p, _ := b.join("Anna", 8.5, 64, 0.5)
			e, m := b.put(name, 0.5, 64, 0.5)
			lowest := 64.
			b.until(name+" is on the other side", 400, func() bool {
				b.aimAt(m, p.Entity)
				b.SetHealth(p.Entity, 20)
				lowest = min(lowest, e.Body.Pos.Y)
				return e.Body.Pos.X > 6.3 && e.Body.OnGround
			})
			near(t, "its lowest place", lowest, 63)
		})
	}
}

// TestParrotsKeepAwayFromFire: below a low roof they do not even fly along beside it.
func TestParrotsKeepAwayFromFire(t *testing.T) {
	for belt, want := range map[string]bool{"magma_block": false, "stone": true} {
		crossings(t, func(b *lab) {
			b.blocks.Fill(-3, 65, -1, 10, 68, 1, "stone")
			b.blocks.Fill(3, 63, -1, 5, 63, 0, belt)
		}, map[string]bool{"parrot": want})
	}
}
