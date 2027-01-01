package game

import (
	"fmt"
	"regexp"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

var aboutSleep = regexp.MustCompile(`sleep\.[a-z_]+|"\d+"`)

// TestSleepersHearOfTheNight lets people go to bed and get up again, and reads what everybody is told above the hotbar.
func TestSleepersHearOfTheNight(t *testing.T) {
	inHaste(t, 20, func(t *testing.T, r *rig, _ *host) {
		a := r.join("Alice")
		p, who := a.at(), a.person()
		bed := geom.BlockPos{X: int32(p.X) + 1, Y: int32(p.Y), Z: int32(p.Z)}
		r.must(fmt.Sprintf("setblock %d %d %d minecraft:red_bed[part=foot,facing=east] strict", bed.X, bed.Y, bed.Z))
		r.must(fmt.Sprintf("setblock %d %d %d minecraft:red_bed[part=head,facing=east] strict", bed.X+1, bed.Y, bed.Z))
		r.must("gamerule minecraft:advance_time false")
		r.must("time set midnight")
		a.wait(2)
		told := func(c *client, from int) (all []string) {
			c.settle()
			for _, m := range c.read()[from:] {
				if m, ok := m.(*out.SystemChat); ok && m.ActionBar {
					all = append(all, aboutSleep.FindAllString(plain(m.Text), -1)...)
				}
			}
			return all
		}
		sleeps := func() {
			if !r.sleep(who.body, bed, false) {
				t.Error("Alice does not sleep")
			}
		}
		naps := func(what string, hearers map[*client][]string) {
			t.Helper()
			from := map[*client]int{}
			for c := range hearers {
				c.settle()
				from[c] = len(c.read())
			}
			r.do(func() {
				sleeps()
				r.entities.WakeUp(who.body)
				r.leaveBed(who)
			})
			for c, want := range hearers {
				if got := told(c, from[c]); !slices.Equal(got, want) {
					t.Errorf("%s: %s is told %q, want %q", what, c.name, got, want)
				}
			}
		}
		naps("alone", map[*client][]string{a: {"sleep.skipping_night", "sleep.players_sleeping", `"0"`, `"1"`}})
		b := r.join("Bob")
		count := []string{"sleep.players_sleeping", `"1"`, `"2"`, "sleep.players_sleeping", `"0"`, `"2"`}
		naps("with Bob", map[*client][]string{a: count, b: count})
		r.must("gamerule minecraft:players_sleeping_percentage 101")
		naps("in vain", map[*client][]string{a: {"sleep.not_possible"}, b: nil})

		r.must("gamerule minecraft:players_sleeping_percentage 50")
		b.settle()
		from := len(b.read())
		r.do(sleeps)
		r.until("the morning", func() (up bool) {
			r.do(func() {
				_, asleep := who.body.Asleep()
				up = !asleep && who.bed == nil
			})
			return up
		})
		if got := told(b, from); !slices.Equal(got, []string{"sleep.skipping_night"}) {
			t.Errorf("until the morning Bob is told %q", got)
		}
	})
}
