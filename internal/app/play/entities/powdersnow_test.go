package entities

import "testing"

func TestMobsWalkIntoPowderSnow(t *testing.T) {
	crossings(t, func(b *lab) { b.blocks.Fill(3, 62, -1, 5, 63, 1, "powder_snow") }, map[string]bool{
		"zombie": true, "cow": true, "villager": true, "iron_golem": true, "goat": false, "wolf": false, "sniffer": false,
	})
	crossings(t, func(b *lab) { b.blocks.Fill(3, 62, -1, 5, 63, 0, "powder_snow") }, map[string]bool{"goat": true, "wolf": true})
	crossings(t, func(b *lab) { b.blocks.Fill(3, 64, -1, 5, 64, 1, "powder_snow") }, map[string]bool{"zombie": false, "cow": false})
}
