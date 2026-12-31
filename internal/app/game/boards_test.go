package game

import (
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/server"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/scoreboard"
)

func (r *rig) score(objective, owner string) (value int32) {
	r.do(func() {
		if o := r.boards.Main().Objective(objective); o != nil && o.Score(owner) != nil {
			value = o.Score(owner).Value
		}
	})
	return value
}

func TestScoreboardSurvivesARestart(t *testing.T) {
	d := newDisk(testData())
	r := start(t, d, nil)
	a := r.join("Alice")
	r.run("scoreboard objectives add kills playerKillCount Kills")
	r.run("scoreboard objectives setdisplay sidebar kills")
	r.run("scoreboard players set Alice kills 7")
	r.run("team add red")
	r.run("team modify red prefix \"[R] \"")
	r.run("team join red Alice")
	r.until("the score", func() bool {
		return has(a, func(m *out.Score) bool { return m.Owner == "Alice" && m.Objective == "kills" && m.Value == 7 })
	})
	r.stop(server.ExitOK)
	if saved := d.saved(boardData); saved.Len() == 0 {
		t.Fatal("the scoreboard is not saved")
	}

	r = start(t, d, nil)
	b := r.join("Bob")
	if m := last[*out.Objective](b); m.Name != "kills" || m.Title.Value != "Kills" {
		t.Errorf("Bob got %+v", m)
	}
	if m := last[*out.Team](b); !slices.Equal(m.Members, []string{"Alice"}) || m.Prefix.Value != "[R] " {
		t.Errorf("Bob got %+v", m)
	}
	if !has(b, func(m *out.Score) bool { return m.Value == 7 }) || !has(b, func(m *out.ShowObjective) bool { return m.Slot == int32(scoreboard.Sidebar) }) {
		t.Error("Bob does not see the scores")
	}
	alice := r.join("Alice")
	r.until("the greeting", func() bool { return r.log.count("[R] Alice joined the game") > 0 })
	alice.push(in.Chat{Text: "hello"})
	r.until("the chat", func() bool { return r.log.count("[Not Secure] <Alice> hello") == 1 })
	r.Execute("execute as Alice run say hi")
	r.until("the command", func() bool { return r.log.count("[Not Secure] [[R] Alice] hi") == 1 })
	if got := r.run("list"); !strings.Contains(got, "[R] Alice") {
		t.Errorf("the list says %s", got)
	}
}

func TestEmptyTeamsAreNotSaved(t *testing.T) {
	for _, all := range []bool{true, false} {
		d := newDisk(testData())
		r := start(t, d, func(o *Options) { o.NoEmptyTeams = !all })
		r.run("team add red")
		r.run("team add blue")
		r.run("team join red Alice")
		r.stop(server.ExitOK)
		if teams, _ := d.saved(boardData).List("Teams"); teams.Len() != map[bool]int{true: 2, false: 1}[all] {
			t.Errorf("all %v: %d teams are saved", all, teams.Len())
		}
	}
}

func TestTeamsOfPlayersOnly(t *testing.T) {
	r := start(t, newDisk(testData()), nil)
	r.run("team add red")
	r.run("summon cow 1 5 1 {Tags:[x]}")
	r.run("team join red @e[tag=x]")
	r.do(func() {
		for _, only := range []bool{false, true} {
			r.main().settings.OnlyPlayerTeams = only
			for _, e := range r.main().level.Ents.InChunk(geom.ChunkPos{}) {
				if in := r.teamOf(e) != nil; in == only {
					t.Errorf("only players %v: the cow has a team: %v", only, in)
				}
			}
		}
	})
}

func TestObjectivesCount(t *testing.T) {
	d := newDisk(testData())
	r := start(t, d, nil)
	a := r.join("Alice")
	for name, criterion := range map[string]string{
		"hp": "health", "food": "food", "level": "level", "deaths": "deathCount", "all": "totalKillCount", "players": "playerKillCount",
		"red": "teamkill.red", "by": "killedByTeam.blue",
	} {
		r.run("scoreboard objectives add " + name + " " + criterion)
	}
	b := r.join("Bob") // Alice has no score until something changes
	r.until("the health", func() bool { return r.score("hp", "Bob") == 20 && r.score("food", "Bob") == 20 })
	r.do(func() {
		if owners := r.boards.Main().Objective("hp").Owners(); !slices.Equal(owners, []string{"Bob"}) {
			t.Errorf("%v have a score at once", owners)
		}
	})
	alice, bob := a.person(), b.person()
	r.do(func() {
		alice.body.XP.Level = 4
		r.entities.Hurt(alice.body.Entity, r.entities.Damage("minecraft:magic"), 3)
	})
	r.until("the wound", func() bool { return r.score("hp", "Alice") == 17 && r.score("level", "Alice") == 4 })

	for _, line := range []string{"team add red", "team add blue", "team modify red color red", "team modify blue color blue", "team join red Alice", "team join blue Bob"} {
		r.run(line)
	}
	hit := func(amount float32) {
		r.do(func() {
			by := r.entities.Damage("minecraft:magic")
			by.By = bob.body.Entity
			r.entities.Hurt(alice.body.Entity, by, amount)
		})
	}
	hit(100)
	r.until("the death", func() bool { return r.score("deaths", "Alice") == 1 })
	for objective, owner := range map[string]string{"all": "Bob", "players": "Bob", "red": "Bob", "by": "Alice"} {
		if n := r.score(objective, owner); n != 1 {
			t.Errorf("%s of %s is %d", objective, owner, n)
		}
	}
	a.push(in.Respawn{})
	r.until("the new life", func() bool { return r.score("hp", "Alice") == 20 })

	r.run("team join red Bob")
	r.run("team modify red friendlyFire false")
	hit(5)
	if n := r.score("hp", "Alice"); n != 20 {
		t.Errorf("a friend has hurt Alice, who has %d left", n)
	}
	r.run("team modify red friendlyFire true")
	r.run("team modify red deathMessageVisibility hideForOtherTeams")
	c := r.join("Carl")
	r.do(func() { alice.body.Living.SetPause(0) })
	hit(100)
	r.until("the message for the team", func() bool {
		return has(b, func(m *out.SystemChat) bool { return strings.Contains(plain(m.Text), "death.") })
	})
	c.settle()
	if has(c, func(m *out.SystemChat) bool { return strings.Contains(plain(m.Text), "death.") }) {
		t.Error("Carl hears of a death that is not for him")
	}
}

func TestWaysCount(t *testing.T) {
	d := newDisk(testData())
	r := start(t, d, func(o *Options) { o.Statistics = true })
	a := r.join("Alice")
	r.run("scoreboard objectives add way minecraft.custom:minecraft.walk_one_cm")
	r.run("scoreboard objectives add time minecraft.custom:minecraft.play_time")
	a.walk(1, 0, 0)
	a.walk(0, 0, 1)
	r.until("the way", func() bool { return r.score("way", "Alice") >= 200 })
	who := a.person()
	var walked int32
	r.do(func() { walked = r.statistic(who.body, custom, "minecraft:walk_one_cm") })
	if walked != r.score("way", "Alice") {
		t.Errorf("walked %d", walked)
	}
	before := r.score("time", "Alice")
	r.until("the time", func() bool { return r.score("time", "Alice") > before && before > 0 })
}

// Datapacks notice who sneaks by a score that they set back to zero, so it has to count from there and stand still in between.
func TestTimesCountOn(t *testing.T) {
	r := start(t, newDisk(testData()), func(o *Options) { o.Statistics = true })
	a := r.join("Alice")
	a.push(in.Input{Flags: keyboardDown})
	a.wait(20)
	r.run("scoreboard objectives add sneaks minecraft.custom:minecraft.sneak_time")
	r.run("scoreboard objectives add life minecraft.custom:minecraft.time_since_death")
	r.run("scoreboard players set Alice life 1000")
	a.wait(5)
	if n := r.score("sneaks", "Alice"); n < 3 || n > 15 {
		t.Errorf("a new objective counts %d ticks of sneaking", n)
	}
	if n := r.score("life", "Alice"); n < 1003 || n > 1015 {
		t.Errorf("a score that was set goes on with %d", n)
	}
	a.push(in.Input{})
	a.settle()
	r.run("scoreboard players set Alice sneaks 0")
	a.wait(5)
	if n := r.score("sneaks", "Alice"); n != 0 {
		t.Errorf("sneaking for %d ticks without the key", n)
	}
	r.run("damage Alice 1000 minecraft:generic_kill")
	a.settle()
	if n := r.score("life", "Alice"); n > 10 {
		t.Errorf("%d ticks since a death just now", n)
	}
}

func TestTeamsAreSeenAtOnce(t *testing.T) {
	newestVersion(t, func(t *testing.T, r *rig) {
		r.join("Alice")
		r.must("team add red")
		r.must(`team modify red prefix "[R] "`)
		if said := r.run("team join red Alice"); !strings.Contains(said, "[R] Alice") {
			t.Errorf("it says %q", said)
		}
		if said := r.run("team leave Alice"); !strings.Contains(said, "Alice") || strings.Contains(said, "[R]") {
			t.Errorf("it says %q", said)
		}
	})
}
