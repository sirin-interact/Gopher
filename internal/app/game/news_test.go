package game

import (
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// TestWhoReadsOfADeath: the rule comes before the team, and a team never hides the message from the screen of the dead.
func TestWhoReadsOfADeath(t *testing.T) {
	inHaste(t, 20, func(t *testing.T, r *rig, _ *host) {
		victim, mate, other := r.join("Victim"), r.join("Mate"), r.join("Other")
		r.must("team add red")
		r.must("team join red Victim")
		r.must("team join red Mate")
		for _, c := range []struct {
			rule, to                    string
			victim, mate, other, screen bool
		}{
			{"true", "always", true, true, true, true}, {"true", "hideForOtherTeams", false, true, false, true}, {"true", "hideForOwnTeam", false, false, true, true}, {"true", "never", false, false, false, true},
			{"false", "always", false, false, false, false}, {"false", "hideForOtherTeams", false, false, false, false}, {"false", "hideForOwnTeam", false, false, false, false},
		} {
			r.must("gamerule show_death_messages " + c.rule)
			r.must("team modify red deathMessageVisibility " + c.to)
			before := map[*client]int{}
			for _, who := range []*client{victim, mate, other} {
				who.settle()
				before[who] = len(who.read())
			}
			told := func(who *client, is func(out.Message) (text.Text, bool)) bool {
				who.settle()
				return slices.ContainsFunc(who.read()[before[who]:], func(m out.Message) bool {
					what, ok := is(m)
					return ok && what.Value != nil && strings.Contains(plain(what), "death.")
				})
			}
			chat := func(m out.Message) (text.Text, bool) {
				if x, ok := m.(*out.SystemChat); ok {
					return x.Text, true
				}
				return text.Text{}, false
			}
			screen := func(m out.Message) (text.Text, bool) {
				if x, ok := m.(*out.Dying); ok {
					return x.Message, true
				}
				return text.Text{}, false
			}
			r.must("kill Victim")
			for _, w := range []struct {
				who  *client
				name string
				want bool
			}{{victim, "the dead", c.victim}, {mate, "its mate", c.mate}, {other, "somebody else", c.other}} {
				if got := told(w.who, chat); got != w.want {
					t.Errorf("rule %s, %s: %s reads of it in the chat: %v", c.rule, c.to, w.name, got)
				}
			}
			if got := told(victim, screen); got != c.screen {
				t.Errorf("rule %s, %s: the screen of the dead tells why: %v", c.rule, c.to, got)
			}
			victim.push(in.Respawn{})
			victim.settle()
		}
	})
}
