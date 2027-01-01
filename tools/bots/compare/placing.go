package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// spot is a click with a block in the hand: where the player stands, what is clicked and what was there before.
type spot struct {
	name    string
	from    string
	at      [3]int32
	face    geom.Face
	within  [3]float64 // of the clicked block
	prepare []string   // # stands for the block
}

var (
	top   = [3]float64{0.5, 1, 0.5}
	spots = []spot{
		{"from the north", "$8.5,0,8.5", [3]int32{8, -1, 11}, geom.Up, top, nil},
		{"from the south", "$8.5,0,13.5", [3]int32{8, -1, 11}, geom.Up, top, nil},
		{"from the west", "$5.5,0,11.5", [3]int32{8, -1, 11}, geom.Up, top, nil},
		{"from the east", "$11.5,0,11.5", [3]int32{8, -1, 11}, geom.Up, top, nil},
		{"from a corner, at an edge", "$6,0,9", [3]int32{8, -1, 11}, geom.Up, [3]float64{0.2, 1, 0.7}, nil},
		{"low at a wall", "$8.5,0,8.5", [3]int32{8, 0, 12}, geom.North, [3]float64{0.5, 0.25, 0}, []string{"setblock $8,0,12 stone"}},
		{"high at a wall", "$11.5,0,11.5", [3]int32{7, 0, 11}, geom.East, [3]float64{1, 0.75, 0.5}, []string{"setblock $7,0,11 stone"}},
		{"under a ceiling", "$8.5,0,8.5", [3]int32{8, 2, 11}, geom.Down, [3]float64{0.5, 0, 0.5}, []string{"setblock $8,2,11 stone"}},
		{"from above", "$8.5,3,9.5", [3]int32{8, -1, 11}, geom.Up, top, []string{"setblock $8,2,9 stone"}},
		{"from below", "$8.5,0,10.6", [3]int32{8, 4, 11}, geom.Down, [3]float64{0.5, 0, 0.5}, []string{"setblock $8,4,11 stone"}},
		{"in water", "$8.5,0,8.5", [3]int32{8, -2, 11}, geom.Up, top, []string{"setblock $8,-1,11 water"}},
		{"between two others", "$8.5,0,8.5", [3]int32{8, -1, 11}, geom.Up, top, []string{"setblock $7,0,11 #", "setblock $9,0,11 stone"}},
		{"on itself", "$8.5,0,8.5", [3]int32{8, 0, 11}, geom.Up, top, []string{"setblock $8,0,11 #"}},
	}
)

const shares = 16 // scenes that the blocks are divided among

// placing puts one block of every kind down in many ways, and tells what became of it and of its neighbours.
var placing = func() (list []scene) {
	for n := range shares {
		list = append(list, scene{fmt.Sprint("place blocks, part ", n+1), func(s *stage) {
			s.do("gamemode creative @s")
			for i, block := range kindsOfBlocks(s.data) {
				if i%shares != n {
					continue
				}
				for _, p := range spots {
					s.text(block+" "+p.name, s.putDown(block, p))
				}
			}
		}})
	}
	return list
}()

// kindsOfBlocks lists one block for each behaviour and set of properties that players can hold.
func kindsOfBlocks(d *registry.Data) (list []string) {
	seen := map[string]bool{}
	for i := range d.Items {
		it := &d.Items[i]
		if it.Block <= 0 {
			continue
		}
		b := &d.Blocks[it.Block]
		kind := fmt.Sprint(b.Class, b.Props)
		if !seen[kind] {
			seen[kind] = true
			list = append(list, strings.TrimPrefix(string(it.Key), "minecraft:"))
		}
	}
	return list
}

func (s *stage) putDown(name string, p spot) string {
	block := string(s.data.Blocks[s.data.Items[s.data.ID("minecraft:item", key.MC(name))].Block].Key)
	lines := []string{"fill $4,0,7 $13,6,16 air", "fill $4,-1,7 $13,-1,16 grass_block", "fill $4,-2,7 $13,-2,16 dirt", "kill @e[type=!player,distance=..20]"}
	for _, line := range p.prepare {
		lines = append(lines, strings.ReplaceAll(line, "#", block))
	}
	s.do(append(lines, "item replace entity @s weapon.mainhand with "+name, "tp @s "+p.from)...)
	s.must(s.Settle(s.limit()))
	s.within(func() bool { return s.Held().Item == int32(s.data.ID("minecraft:item", key.MC(name))) }, "no "+name+" in the hand")
	s.wait(2)
	before := s.neighbours()
	at := s.at(p.at[0], p.at[1], p.at[2])
	s.must(s.PressAt(s.limit(), at, p.face, geom.Vec3{X: float64(at.X) + p.within[0], Y: float64(at.Y) + p.within[1], Z: float64(at.Z) + p.within[2]}))
	var changed []string
	for wait := 2; wait <= 8 && len(changed) == 0; wait *= 2 { // a busy server takes longer
		s.wait(wait)
		for i, now := range s.neighbours() {
			if now != before[i] {
				changed = append(changed, now)
			}
		}
	}
	s.must(s.CloseWindow())
	return strings.Join(changed, " ")
}

// neighbours describes everything around the place where the blocks go.
func (s *stage) neighbours() (list []string) {
	for x := int32(6); x <= 10; x++ {
		for y := int32(-2); y <= 5; y++ {
			for z := int32(9); z <= 13; z++ {
				list = append(list, fmt.Sprintf("%d,%d,%d:%s", x-8, y, z-11, s.block(s.at(x, y, z))))
			}
		}
	}
	return slices.Clip(list)
}
