package main

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

// dig says at once that a block is broken, so that the server breaks it as soon as it thinks that this can be.
func (s *stage) dig(x, y, z int32) {
	s.must(s.Strike(s.at(x, y, z), geom.North))
	s.wait(1)
	s.must(s.Finish(s.at(x, y, z), geom.North))
}

func digging(tool, block string, prepare ...string) scene {
	name := fmt.Sprintf("dig %s with %s", block, tool)
	for _, line := range prepare {
		name += " after " + line
	}
	return scene{name, func(s *stage) {
		if tool != "nothing" {
			s.hold(tool)
		}
		s.do(prepare...)
		s.do("setblock $8,0,10 " + block)
		s.wait(3)
		s.mark()
		s.dig(8, 0, 10)
		s.number("ticks", s.turns(s.at(8, 0, 10), 260, "air"), 2)
	}}
}

var (
	luck   = regexp.MustCompile("melon|glowstone|sea_lantern|wheat|nether_wart|leaves|gravel")
	digits = regexp.MustCompile(`\b\d+`)
)

// drops breaks blocks at once with a tool and lists what falls out of them.
func drops(name, tool string, blocks ...string) scene {
	return scene{name, func(s *stage) {
		if tool != "" {
			s.hold(tool)
		}
		s.do("effect give @s haste 1000 255")
		for _, block := range blocks {
			s.do("tp @s $8.5,0,8.5", "kill @e[type=item,distance=..50]", "kill @e[type=experience_orb,distance=..50]", "setblock $8,0,11 "+block)
			s.wait(2)
			s.mark()
			s.dig(8, 0, 11)
			s.turns(s.at(8, 0, 11), 60, "air")
			s.wait(4)
			if items := s.items(); luck.MatchString(block) {
				s.text(block, digits.ReplaceAllString(items, "some"))
			} else {
				s.text(block, items)
			}
		}
	}}
}

// items lists the items that appeared since the mark, however many entities they are split into.
func (s *stage) items() string {
	kinds := map[string]string{}
	for _, e := range s.seen("add_entity") {
		kinds[e.words[0]] = e.words[2]
	}
	count := map[string]int{}
	for _, e := range s.seen("set_entity_data") {
		if kinds[e.words[0]] != "item" {
			if kind := kinds[e.words[0]]; kind == "experience_orb" {
				count["experience"]++
			}
			continue
		}
		for _, w := range e.words {
			if v, ok := strings.CutPrefix(w, "8:7:"); ok {
				n, what, _ := strings.Cut(v, ":")
				var c int
				fmt.Sscan(n, &c)
				kinds[e.words[0]] = ""
				count[what] += c
			}
		}
	}
	var list []string
	for what, n := range count {
		if what == "experience" {
			n = 1
		}
		list = append(list, fmt.Sprint(n, " ", what))
	}
	slices.Sort(list)
	return strings.Join(list, ", ")
}

func eat(food string, hunger bool) scene {
	return scene{"eat " + food, func(s *stage) {
		if hunger {
			s.do("effect give @s hunger 60 255")
			s.wait(120)
			s.do("effect clear @s")
		}
		s.hold(food + " 3")
		s.wait(5)
		before := s.food()
		s.mark()
		s.must(s.Use())
		done, ok := s.until(60, "set_health", func(e event) bool { return e.number(1) > before })
		s.number("ticks", when(done, ok), 3)
		s.number("gain", done.number(1)-before, 0)
		s.wait(4)
		s.text("effects", s.effects())
		s.number("left", float64(s.Held().Count), 0)
	}}
}

func (s *stage) food() float64 {
	food := 20.0
	for _, e := range s.seen("set_health") {
		food = e.number(1)
	}
	return food
}

func (s *stage) effects() string {
	var list []string
	for _, e := range s.seen("update_mob_effect") {
		list = append(list, strings.Join(e.words[1:4], " "))
	}
	slices.Sort(list)
	return strings.Join(slices.Compact(list), ", ")
}

// turns tells when a block became something else.
func (s *stage) turns(p geom.BlockPos, ticks int, to string) float64 {
	start := time.Now()
	for range ticks * 2 {
		if strings.HasPrefix(s.block(p), to) {
			return math.Round(float64(time.Since(start)) / float64(tick))
		}
		select {
		case <-time.After(tick / 4):
		case <-s.Done():
			s.must(s.Err())
		}
		if time.Since(start) > time.Duration(ticks)*tick {
			break
		}
	}
	return math.NaN()
}

// press clicks on a block with whatever the player holds.
func (s *stage) press(x, y, z int32, face geom.Face) { s.must(s.Press(s.limit(), s.at(x, y, z), face)) }

func (s *stage) slots() string {
	var list []string
	for i, x := range s.Slots() {
		if x.Count > 0 {
			list = append(list, fmt.Sprint(i, ":", x.Count, " ", strings.TrimPrefix(string(s.data.Reg["minecraft:item"].Keys[x.Item]), "minecraft:")))
		}
	}
	return strings.Join(list, ", ")
}

func (s *stage) open(x, y, z int32) { s.must(s.Open(s.limit(), s.at(x, y, z), geom.North)) }

// follow runs a command and notes when blocks change after it, for some time.
func (s *stage) follow(trigger string, ticks int, places ...[3]int32) {
	last := make([]string, len(places))
	times := map[string]int{}
	for i, p := range places {
		last[i] = s.block(s.at(p[0], p[1], p[2]))
	}
	s.mark()
	s.must(s.Command(s.places(trigger)))
	for ; time.Since(s.start) < time.Duration(ticks)*tick; time.Sleep(tick / 5) {
		for i, p := range places {
			if now := s.block(s.at(p[0], p[1], p[2])); now != last[i] {
				last[i] = now
				name := fmt.Sprintf("%d,%d,%d %s", p[0], p[1], p[2], now)
				if times[name]++; times[name] > 1 {
					name += fmt.Sprint(" again ", times[name])
				}
				s.number(name, math.Round(float64(time.Since(s.start))/float64(tick)), 2)
			}
		}
		s.must(s.Err())
	}
}

func clicks(s *stage, list ...[3]int) {
	for _, c := range list {
		s.must(s.Click(c[0], int8(c[1]), client.Mode(c[2])))
		s.wait(2)
	}
}
