package plugapi

import (
	"errors"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/scoreboard"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

const (
	partTitle  = 1 << ObjectivePartTitle
	partFormat = 1 << ObjectivePartFormat
	partValue  = 1 << ScorePartValue
	partShown  = 1 << ScorePartShown
)

func TestSidebarOfAPlugin(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		core := r.api.Core()
		b, err := core.BoardCreate()
		if err != nil || b <= 0 {
			t.Fatal(b, err)
		}
		blank := nbt.NewCompound().Put("type", "blank")
		side := Objective{Name: "side", Criterion: "dummy", Title: text.Plain("Side"), Format: blank}
		if fresh, err := core.BoardAddObjective(b, side); !fresh || err != nil {
			t.Fatal(fresh, err)
		}
		if again, err := core.BoardAddObjective(b, side); again || err != nil {
			t.Errorf("a second objective: %v, %v", again, err)
		}
		for _, err := range []error{
			core.BoardSetScore(b, Score{Objective: "side", Owner: "§a", Value: 3}, partValue),
			core.BoardDisplay(b, uint8(scoreboard.Sidebar), "side"),
			core.PlayerBoard(c.id, b),
			core.BoardSetScore(b, Score{Objective: "side", Owner: "§a", Value: 9, Shown: &text.Text{Value: "Money"}}, partShown),
			core.BoardSetObjective(b, Objective{Name: "side", Title: text.Plain("Top")}, partTitle),
		} {
			if err != nil {
				t.Error(err)
			}
		}
		if m := last[*out.Score](c); m.Value != 3 || m.Shown == nil || m.Shown.Value != "Money" {
			t.Errorf("the client has the score %+v", m)
		}
		if m := last[*out.Objective](c); m.Op != 2 || m.Title.Value != "Top" || m.Format == nil {
			t.Errorf("the client has the objective %+v", m)
		}
		if shown, err := core.BoardDisplayed(b); err != nil || len(shown) != 19 || shown[scoreboard.Sidebar] != "side" || shown[scoreboard.List] != "" {
			t.Errorf("slots %v, %v", shown, err)
		}
		if s, err := core.BoardScore(b, "side", "§a"); err != nil || s == nil || s.Value != 3 || s.Open {
			t.Errorf("score %+v, %v", s, err)
		}
		if s, err := core.BoardScore(b, "side", "nobody"); err != nil || s != nil {
			t.Errorf("score %+v, %v", s, err)
		}
		if list, _ := core.BoardOwners(b); !slices.Equal(list, []string{"§a"}) {
			t.Errorf("owners %v", list)
		}
		if err := core.BoardResetScore(b, "", "§a"); err != nil || !last[*out.Score](c).Remove {
			t.Errorf("the client still has the score: %v", err)
		}
		if err := core.BoardFree(b); err != nil {
			t.Error(err)
		}
		_, err = core.BoardObjectives(b)
		r.wantErr("a board that was given up", err, ErrGone)
		if err := core.PlayerBoard(c.id, 0); err != nil || last[*out.Objective](c).Op != 1 {
			t.Errorf("the sidebar stays: %v", err)
		}
		if list, _ := core.BoardObjectives(0); len(list) != 0 {
			t.Errorf("the main board has %v", list)
		}
	})
}

func TestObjectivesOfPlugins(t *testing.T) {
	r := newRig(t)
	r.do(func() {
		core := r.api.Core()
		for name, criterion := range map[string]string{"a": "health", "b": "my own", "c": "minecraft.mined:minecraft.stone"} {
			if fresh, err := core.BoardAddObjective(0, Objective{Name: name, Criterion: criterion, Hearts: name == "a"}); !fresh || err != nil {
				t.Errorf("%s: %v, %v", criterion, fresh, err)
			}
			if x, err := core.BoardObjective(0, name); err != nil || x == nil || x.Criterion != criterion || x.Title.Value != "" || x.Format != nil {
				t.Errorf("%s: %+v, %v", criterion, x, err)
			}
		}
		if x, err := core.BoardObjective(0, "none"); x != nil || err != nil {
			t.Errorf("%+v, %v", x, err)
		}
		r.wantErr("the health of somebody", core.BoardSetScore(0, Score{Objective: "a", Owner: "x", Value: 1}, partValue), ErrState)
		r.wantErr("a score of nothing", core.BoardSetScore(0, Score{Objective: "z"}, partValue), ErrGone)
		r.wantErr("a strange format", core.BoardSetObjective(0, Objective{Name: "b", Format: nbt.NewCompound()}, partFormat), nil)
		r.wantErr("a strange format", core.BoardSetObjective(0, Objective{Name: "b", Format: nbt.NewCompound().Put("type", "x")}, partFormat), ErrArgument)
		r.wantErr("a strange format", core.BoardSetObjective(0, Objective{Name: "b", Format: int32(4)}, partFormat), ErrArgument)
		r.wantErr("a slot", core.BoardDisplay(0, 19, "b"), ErrArgument)
		r.wantErr("a slot", core.BoardDisplay(0, 1, "z"), ErrGone)
		if err := core.BoardSetScore(0, Score{Objective: "b", Owner: "x", Open: true}, 1<<ScorePartOpen); err != nil {
			t.Error(err)
		}
		if s, _ := core.BoardScore(0, "b", "x"); s == nil || !s.Open || s.Value != 0 {
			t.Errorf("%+v", s)
		}
		if err := core.BoardRemoveObjective(0, "b"); err != nil {
			t.Error(err)
		}
		r.wantErr("the same again", core.BoardRemoveObjective(0, "b"), ErrGone)
	})
}

func TestTeamsOfPlugins(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		core := r.api.Core()
		if err := core.PlayerBoard(c.id, 0); err != nil {
			t.Fatal(err)
		}
		if fresh, err := core.BoardAddTeam(0, "red"); !fresh || err != nil {
			t.Fatal(fresh, err)
		}
		if again, _ := core.BoardAddTeam(0, "red"); again {
			t.Error("two teams of one name")
		}
		wish := Team{Name: "red", Prefix: text.Plain("[R]"), Color: 12, Options: 1 << TeamOptionSeeInvisible, Tags: uint8(ShownHideForOthers), Deaths: uint8(ShownNever),
			Collision: uint8(PushesOwn)}
		if err := core.BoardSetTeam(0, wish, 0xFF&^(1<<TeamPartTitle)); err != nil {
			t.Error(err)
		}
		if n, err := core.BoardMembers(0, "red", []string{"Steve", "Alex"}, []string{"Bob"}); n != 2 || err != nil {
			t.Errorf("%d members came: %v", n, err)
		}
		if name, err := core.BoardTeamOf(0, "Alex"); err != nil || name == nil || *name != "red" {
			t.Errorf("the team of Alex is %v, %v", name, err)
		}
		if name, err := core.BoardTeamOf(0, "Bob"); name != nil || err != nil {
			t.Errorf("the team of Bob is %v, %v", name, err)
		}
		if names, err := core.BoardTeams(0); err != nil || !slices.Equal(names, []string{"red"}) {
			t.Errorf("teams %v, %v", names, err)
		}
		if members, err := core.BoardEntries(0, "red"); err != nil || !slices.Equal(members, []string{"Steve", "Alex"}) {
			t.Errorf("members %v, %v", members, err)
		}
		if members, err := core.BoardEntries(0, "blue"); err != nil || len(members) != 0 {
			t.Errorf("members of no team %v, %v", members, err)
		}
		got, err := core.BoardTeam(0, "red")
		if err != nil || got == nil || got.Title.Value != "red" || got.Prefix.Value != "[R]" || got.Color != 12 || got.Options != wish.Options || got.Tags != wish.Tags ||
			got.Deaths != wish.Deaths || got.Collision != wish.Collision {
			t.Errorf("%+v, %v", got, err)
		}
		if m := last[*out.Team](c); m.Op != 3 || len(m.Members) != 2 {
			t.Errorf("the client heard %+v", m)
		}
		r.wantErr("a colour", core.BoardSetTeam(0, Team{Name: "red", Color: 16}, 0), ErrArgument)
		r.wantErr("a rule", core.BoardSetTeam(0, Team{Name: "red", Collision: 4}, 0), ErrArgument)
		if x, err := core.BoardTeam(0, "blue"); x != nil || err != nil {
			t.Errorf("%+v, %v", x, err)
		}
		if err := core.BoardRemoveTeam(0, "red"); err != nil {
			t.Error(err)
		}
		_, err = core.BoardMembers(0, "red", nil, nil)
		r.wantErr("a team that is gone", err, ErrGone)
	})
}

// TestNothingNewIsNotSent has a plugin set the same as before, which many do in every tick.
func TestNothingNewIsNotSent(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		core := r.api.Core()
		team := Team{Name: "red", Prefix: text.Text{Value: nbt.NewCompound().Put("text", "[R]")}, Suffix: text.Plain("!"), Color: 12, Tags: uint8(ShownNever)}
		side := Objective{Name: "side", Criterion: "dummy", Title: text.Plain("Side"), Format: nbt.NewCompound().Put("type", "blank")}
		set := func() {
			for _, err := range []error{
				core.PlayerBoard(c.id, 0), core.BoardDisplay(0, uint8(scoreboard.Sidebar), "side"), core.BoardSetTeam(0, team, 0xFF),
				core.BoardSetObjective(0, side, 0xF), core.BoardSetScore(0, Score{Objective: "side", Owner: "x", Value: 4}, partValue),
			} {
				if err != nil {
					t.Fatal(err)
				}
			}
			_, _ = core.BoardMembers(0, "red", []string{"Steve"}, []string{"Alex"})
		}
		_, _ = core.BoardAddTeam(0, "red")
		_, _ = core.BoardAddObjective(0, side)
		set()
		team.Prefix, side.Format = text.Text{Value: nbt.NewCompound().Put("text", "[R]")}, nbt.NewCompound().Put("type", "blank")
		heard := func() int {
			return count[*out.Team](c) + count[*out.Objective](c) + count[*out.Score](c) + count[*out.ShowObjective](c)
		}
		before := heard()
		for range 3 {
			set()
		}
		if n := heard() - before; n > 0 {
			t.Errorf("%d messages say nothing new", n)
		}
		team.Suffix, side.Hearts = text.Plain("?"), true
		if set(); heard() != before+2 {
			t.Errorf("%d messages about two changes", heard()-before)
		}
	})
}

func TestBoardsGoWithTheirPlugins(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		core := r.api.Core()
		b, _ := core.BoardCreate()
		if err := core.PlayerBoard(c.id, b); err != nil {
			t.Fatal(err)
		}
		seen := func() any { return r.boards.Of(seat{r.sessions.Of(entity.ID(c.id))}) }
		if seen() == r.boards.Main() {
			t.Error("Steve sees the main board")
		}
		r.api.Reset()
		if seen() != r.boards.Main() {
			t.Error("Steve still sees the board of a plugin that is gone")
		}
		_, err := core.BoardTeams(b)
		r.wantErr("a board of the last host", err, ErrGone)
	})
}

func TestDialogs(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		core := r.api.Core()
		body := nbt.NewCompound().Put("type", "minecraft:notice").Put("title", "Hi")
		for _, x := range []struct {
			d    any
			want out.Dialog
		}{{body, out.Dialog{ID: registry.None, Body: body}}, {"minecraft:server_links", out.Dialog{ID: 0}}, {nbt.NewCompound(), out.Dialog{ID: registry.None}}} {
			if err := core.PlayerDialog(c.id, x.d); err != nil {
				t.Error(err)
			}
			if m := last[*out.Dialog](c); m.ID != x.want.ID || m.Body != x.want.Body {
				t.Errorf("the client got %+v, want %+v", m, x.want)
			}
		}
		r.wantErr("an unknown dialog", core.PlayerDialog(c.id, "a:b"), ErrArgument)
		r.wantErr("a number", core.PlayerDialog(c.id, int32(4)), ErrArgument)
	})
}

func TestPersonalSettings(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		core := r.api.Core()
		if err := core.EntitySetNumber(c.id, uint16(NumViewDistance), 2); err != nil {
			t.Fatal(err)
		}
		if v, _ := core.EntityGetNumber(c.id, uint16(NumViewDistance)); v != 2 || last[*out.ViewDistance](c).Chunks != 2 {
			t.Errorf("Steve sees %v chunks", v)
		}
		sent := func() any {
			v, err := core.EntityMeta(c.id, "sendViewDistance")
			if err != nil {
				t.Error(err)
			}
			return v
		}
		if err := errors.Join(core.EntitySetNumber(c.id, uint16(NumViewDistance), 3), core.EntitySetMeta(c.id, "sendViewDistance", int32(2))); err != nil {
			t.Fatal(err)
		}
		if v, _ := core.EntityGetNumber(c.id, uint16(NumViewDistance)); v != 3 || sent() != any(int32(2)) || last[*out.ViewDistance](c).Chunks != 2 {
			t.Errorf("Steve sees %v chunks and gets %v", v, sent())
		}
		for _, n := range []int32{-2, 0, 1, 33} {
			r.wantErr("a distance that nobody can have", core.EntitySetMeta(c.id, "sendViewDistance", n), ErrArgument)
			r.wantErr("a distance that no world can have", core.WorldSet(0, "sendViewDistance", n), ErrArgument)
		}
		if err := core.EntitySetMeta(c.id, "sendViewDistance", int32(-1)); err != nil || sent() != any(int32(3)) || last[*out.ViewDistance](c).Chunks != 3 {
			t.Errorf("Steve gets %v chunks: %v", sent(), err)
		}
		if err := core.EntitySetNumber(c.id, uint16(NumSimulationDistance), 5); err != nil {
			t.Fatal(err)
		}
		if v, _ := core.EntityGetNumber(c.id, uint16(NumSimulationDistance)); v != 5 || last[*out.SimulationDistance](c).Chunks != 5 {
			t.Errorf("%v chunks around Steve run", v)
		}
		r.wantErr("too few chunks", core.EntitySetNumber(c.id, uint16(NumSimulationDistance), 1), ErrArgument)
		if err := core.EntitySetMeta(c.id, "healthScale", float64(40)); err != nil {
			t.Error(err)
		}
		if err := core.PlayerSetStat(c.id, "minecraft:custom", "minecraft:jump", 5); err != nil || len(r.stats) != 1 {
			t.Errorf("%v, %v", r.stats, err)
		}
		r.wantErr("an unknown statistic", core.PlayerSetStat(c.id, "a:b", "c:d", 5), ErrArgument)
		r.wantErr("less than nothing", core.PlayerSetStat(c.id, "minecraft:custom", "minecraft:jump", -1), ErrArgument)
	})
	r.until("the hearts", func() bool { return last[*out.Health](c).Health == 40 })
	r.do(func() {
		if err := r.api.Core().EntitySetMeta(c.id, "healthScale", float64(0)); err != nil {
			t.Error(err)
		}
	})
	r.until("the truth", func() bool { return last[*out.Health](c).Health == 20 })
}

func TestScoresAreCheap(t *testing.T) {
	r := newRig(t)
	r.do(func() {
		core := r.api.Core()
		b, _ := core.BoardCreate()
		if _, err := core.BoardAddObjective(b, Objective{Name: "side"}); err != nil {
			t.Fatal(err)
		}
		if err := core.BoardSetScore(b, Score{Objective: "side", Owner: "a", Value: 1}, partValue); err != nil {
			t.Fatal(err)
		}
		value := int32(1)
		if n := testing.AllocsPerRun(100, func() {
			value ^= 1
			_ = core.BoardSetScore(b, Score{Objective: "side", Owner: "a", Value: value}, partValue)
		}); n > 1 {
			t.Errorf("%v allocations for a score", n)
		}
	})
}
