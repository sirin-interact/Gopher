package scoreboard

import (
	"fmt"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// client knows of a board what it was told, and complains like a real one about what makes no sense.
type client struct {
	t          *testing.T
	log        []string
	objectives map[string]map[string]int32
	slots      map[Slot]string
	teams      map[string][]string
}

func newClient(t *testing.T) *client {
	return &client{t: t, objectives: map[string]map[string]int32{}, slots: map[Slot]string{}, teams: map[string][]string{}}
}

func (c *client) note(format string, args ...any) {
	c.log = append(c.log, fmt.Sprintf(format, args...))
}

func (c *client) ObjectiveChanged(o *Objective, what Change) {
	c.note("objective %s %d", o.Name, what)
	_, known := c.objectives[o.Name]
	if known == (what == Added) {
		c.t.Errorf("change %d of the objective %s, known: %v", what, o.Name, known)
	}
	switch what {
	case Added:
		c.objectives[o.Name] = map[string]int32{}
	case Removed:
		delete(c.objectives, o.Name)
		for s, name := range c.slots {
			if name == o.Name {
				delete(c.slots, s)
			}
		}
	}
}

func (c *client) SlotChanged(s Slot, o *Objective) {
	if o == nil {
		c.note("slot %s empty", s)
		delete(c.slots, s)
		return
	}
	c.note("slot %s %s", s, o.Name)
	if c.objectives[o.Name] == nil {
		c.t.Errorf("slot %s shows the unknown %s", s, o.Name)
	}
	c.slots[s] = o.Name
}

func (c *client) ScoreChanged(o *Objective, owner string, s *Score) {
	c.note("score %s %s %d", o.Name, owner, s.Value)
	if c.objectives[o.Name] == nil {
		c.t.Errorf("a score of the unknown %s", o.Name)
		return
	}
	c.objectives[o.Name][owner] = s.Value
}

func (c *client) ScoreRemoved(o *Objective, owner string) {
	if o != nil {
		c.note("reset %s %s", o.Name, owner)
		delete(c.objectives[o.Name], owner)
		return
	}
	c.note("reset %s", owner)
	for _, scores := range c.objectives {
		delete(scores, owner)
	}
}

func (c *client) TeamChanged(t *Team, what Change) {
	c.note("team %s %d", t.Name, what)
	_, known := c.teams[t.Name]
	if known == (what == Added) {
		c.t.Errorf("change %d of the team %s, known: %v", what, t.Name, known)
	}
	switch what {
	case Added:
		c.teams[t.Name] = slices.Clone(t.Members())
	case Removed:
		delete(c.teams, t.Name)
	}
}

func (c *client) MembersChanged(t *Team, names []string, joined bool) {
	c.note("members %s %v %v", t.Name, names, joined)
	for _, name := range names {
		if at := slices.Index(c.teams[t.Name], name); joined == (at >= 0) {
			c.t.Errorf("%s joins %v although its place in %s is %d", name, joined, t.Name, at)
		} else if joined {
			c.teams[t.Name] = append(c.teams[t.Name], name)
		} else {
			c.teams[t.Name] = slices.Delete(c.teams[t.Name], at, at+1)
		}
	}
}

func (c *client) told(want ...string) {
	c.t.Helper()
	if !slices.Equal(c.log, want) {
		c.t.Errorf("told\n%s\nwant\n%s", strings.Join(c.log, "\n"), strings.Join(want, "\n"))
	}
	c.log = nil
}

// agrees compares what the client believes with the board.
func (c *client) agrees(b *Board) {
	c.t.Helper()
	objectives, slots, teams := map[string]map[string]int32{}, map[Slot]string{}, map[string][]string{}
	for _, o := range b.Objectives() {
		if !o.Shown() {
			continue
		}
		objectives[o.Name] = map[string]int32{}
		for _, owner := range o.Owners() {
			objectives[o.Name][owner] = o.Score(owner).Value
		}
	}
	for s := range Slots {
		if o := b.In(s); o != nil {
			slots[s] = o.Name
		}
	}
	for _, t := range b.Teams() {
		teams[t.Name] = slices.Clone(t.Members())
		for _, name := range t.Members() {
			if b.TeamOf(name) != t {
				c.t.Errorf("%s is a member of %s but belongs to %v", name, t.Name, b.TeamOf(name))
			}
		}
	}
	if fmt.Sprint(objectives, slots, teams) != fmt.Sprint(c.objectives, c.slots, c.teams) {
		c.t.Errorf("the client believes\n%v %v %v\nand the board has\n%v %v %v", c.objectives, c.slots, c.teams, objectives, slots, teams)
	}
}

func TestClientsKnowOnlyWhatIsShown(t *testing.T) {
	c := newClient(t)
	b := New(c)
	kills := b.Add(Objective{Name: "kills", Criterion: Criterion{Name: PlayerKills}})
	b.SetScore(kills, "Steve", Score{Value: 3})
	b.Changed(kills)
	c.told()
	b.Show(Sidebar, kills)
	c.told("objective kills 0", "slot sidebar kills", "score kills Steve 3")
	b.Show(Sidebar, kills)
	b.SetScore(kills, "Steve", Score{Value: 3})
	c.told()
	b.Show(List, kills)
	b.SetScore(kills, "Steve", Score{Value: 4})
	b.Changed(kills)
	c.told("slot list kills", "score kills Steve 4", "objective kills 2")
	b.Show(List, nil)
	c.told("slot list empty")
	deaths := b.Add(Objective{Name: "deaths"})
	b.Show(Sidebar, deaths)
	c.told("objective kills 1", "objective deaths 0", "slot sidebar deaths")
	b.SetScore(deaths, "Alex", Score{Value: 1})
	b.Reset(deaths, "Steve")
	b.Reset(nil, "Steve")
	c.told("score deaths Alex 1")
	b.Reset(deaths, "Alex")
	b.Remove(deaths)
	c.told("reset Alex", "objective deaths 1")
	if b.In(Sidebar) != nil || b.Objective("deaths") != nil || b.Add(Objective{Name: "kills"}) != nil {
		t.Error("the objectives are wrong")
	}
	c.agrees(b)
}

func TestScoresByOwner(t *testing.T) {
	c := newClient(t)
	b := New(c)
	a := b.Add(Objective{Name: "a"})
	z := b.Add(Objective{Name: "z"})
	b.Show(List, a)
	b.SetScore(z, "Steve", Score{Value: 1})
	b.SetScore(a, "Steve", Score{Value: 2})
	b.SetScore(a, "Steve", Score{Value: 3})
	c.told("objective a 0", "slot list a", "score a Steve 2", "score a Steve 3")
	if !slices.Equal(b.ObjectivesOf("Steve"), []*Objective{a, z}) {
		t.Fatal("scores are not in objective order")
	}
	b.Owners()[0] = "changed"
	b.Reset(a, "Steve")
	c.told("reset a Steve") // the hidden score still exists
	if !slices.Equal(b.Owners(), []string{"Steve"}) {
		t.Fatal(b.Owners())
	}
	b.SetScore(a, "Steve", Score{})
	b.Reset(nil, "Steve")
	c.told("score a Steve 0", "reset Steve")
	if len(b.Owners()) != 0 || len(b.ObjectivesOf("Steve")) != 0 || z.Score("Steve") != nil {
		t.Fatal("scores survived reset")
	}
}

func TestLoadScoresByOwner(t *testing.T) {
	b, broken := Load(newClient(t), parse(t, `{Objectives:[{Name:"a"},{Name:"b"}],
		PlayerScores:[{Name:"P",Objective:"b"},{Name:"P",Objective:"a"},{Name:"P",Objective:"b",Score:2}]}`))
	a, z := b.Objective("a"), b.Objective("b")
	if len(broken) != 0 || !slices.Equal(b.ObjectivesOf("P"), []*Objective{a, z}) || z.Score("P").Value != 2 {
		t.Fatalf("loaded scores %v, %v", b.ObjectivesOf("P"), broken)
	}
	b.Remove(a)
	next := b.Add(Objective{Name: "a"})
	b.SetScore(next, "P", Score{})
	b.Reset(a, "P")
	b.Remove(a)
	b.SetScore(a, "Q", Score{})
	if !slices.Equal(b.ObjectivesOf("P"), []*Objective{z, next}) || !slices.Equal(b.Owners(), []string{"P"}) {
		t.Fatal("a detached objective affected its replacement")
	}
}

func TestNobodyIsInTwoTeams(t *testing.T) {
	c := newClient(t)
	b := New(c)
	red, blue := b.AddTeam("red"), b.AddTeam("blue")
	if b.AddTeam("red") != nil {
		t.Error("two teams of one name")
	}
	if n := b.Join(red, []string{"Steve", "Alex", "Steve"}); n != 2 {
		t.Errorf("%d joined", n)
	}
	if n := b.Join(blue, []string{"Steve"}); n != 1 || b.TeamOf("Steve") != blue {
		t.Errorf("%d joined, Steve is in %v", n, b.TeamOf("Steve"))
	}
	if n := b.Leave(red, []string{"Steve", "Nobody", "Alex"}); n != 1 {
		t.Errorf("%d left", n)
	}
	b.RemoveTeam(blue)
	if b.TeamOf("Steve") != nil || b.Team("blue") != nil {
		t.Error("the team is still there")
	}
	c.told("team red 0", "team blue 0", "members red [Steve Alex] true", "members red [Steve] false", "members blue [Steve] true",
		"members red [Alex] false", "team blue 1")
	c.agrees(b)
}

func TestWhomTeamsPush(t *testing.T) {
	team := func(r Relation) *Team { return &Team{Collision: r} }
	never, others, own, always := team(Never), team(Others), team(Own), team(Always)
	for _, c := range []struct {
		a, b *Team
		want bool
	}{
		{nil, nil, true}, {always, nil, true}, {always, always, true}, {always, team(Always), true},
		{never, nil, false}, {never, never, false}, {never, always, false},
		{others, others, true}, {others, nil, false}, {others, always, false}, {others, team(Others), false},
		{own, own, false}, {own, nil, true}, {own, always, true}, {own, others, false}, {own, never, false},
	} {
		if Collide(c.a, c.b) != c.want || Collide(c.b, c.a) != c.want {
			t.Errorf("%+v and %+v push each other: %v", c.a, c.b, !c.want)
		}
	}
}

func TestDecorate(t *testing.T) {
	team := newTeam("red")
	team.Prefix, team.Color = text.Plain("[R] "), 12
	want := nbt.NewCompound().Put("text", "").Put("color", "red").Put("extra", nbt.NewList(nbt.CompoundKind,
		nbt.NewCompound().Put("text", "[R] "), nbt.NewCompound().Put("text", "Steve"), nbt.NewCompound().Put("text", "")))
	if got := team.Decorate(text.Plain("Steve")); !nbt.Equal(got.Value, want) {
		t.Errorf("%v", got.Value)
	}
}

func TestCriteria(t *testing.T) {
	for _, s := range []string{"dummy", "health", "teamkill.dark_red", "killedByTeam.white", "minecraft.mined:minecraft.stone", "minecraft.custom:mod.a.b"} {
		c, ok := ParseCriterion(s)
		if !ok || c.String() != s {
			t.Errorf("%s became %q, %v", s, c, ok)
		}
	}
	if c, _ := ParseCriterion("mined:stone"); c != (Criterion{"minecraft:mined", "minecraft:stone"}) {
		t.Errorf("short names became %v", c)
	}
	for _, s := range []string{"", "nothing", "teamkill.pink", ":", "a:", ".x:y"} {
		if c, ok := ParseCriterion(s); ok {
			t.Errorf("%q became %q", s, c)
		}
	}
	health, _ := ParseCriterion("health")
	if !health.Fixed() || !health.Hearts() || (Criterion{Name: Dummy}).Fixed() || (Criterion{"minecraft:custom", "minecraft:health"}).Fixed() {
		t.Error("the kinds of criteria are wrong")
	}
	if KillOf(12).String() != "teamkill.red" || KilledBy(0).String() != "killedByTeam.black" {
		t.Error("the criteria of teams are wrong")
	}
}

func TestSlots(t *testing.T) {
	if Slots != 19 {
		t.Fatalf("%d slots", Slots)
	}
	for s := range Slots {
		if again, ok := ParseSlot(s.String()); !ok || again != s {
			t.Errorf("slot %d is %s and then %d", s, s, again)
		}
	}
	if _, ok := ParseSlot("belowName"); ok || Slot(15).String() != "sidebar.team.red" {
		t.Error("the names of slots are wrong")
	}
}

// saved is a file as the game writes it, with keys that nobody knows.
const saved = `{Objectives:[{Name:"kills",CriteriaName:"playerKillCount",DisplayName:{text:"Kills",color:"red"},RenderType:"integer",display_auto_update:1b,
	format:{type:"minecraft:styled",bold:1b},own:5},{Name:"hp",CriteriaName:"health",DisplayName:"HP",RenderType:"hearts",display_auto_update:0b}],
	PlayerScores:[{Name:"Alex",Objective:"kills",Score:7,Locked:1b,display:"A",format:{type:"minecraft:blank"}},{Name:"Steve",Objective:"kills",Score:-2,Locked:0b}],
	DisplaySlots:{sidebar:"kills",below_name:"hp","sidebar.team.red":"kills"},
	Teams:[{Name:"red",DisplayName:"Red",TeamColor:"dark_red",AllowFriendlyFire:0b,SeeFriendlyInvisibles:1b,MemberNamePrefix:"[R]",MemberNameSuffix:"",
	NameTagVisibility:"hideForOtherTeams",DeathMessageVisibility:"never",CollisionRule:"pushOwnTeam",Players:["Alex","Steve"],mark:"x"}],later:{a:1}}`

func parse(t *testing.T, s string) *nbt.Compound {
	v, err := nbt.Parse(strings.NewReplacer("\n", "", "\t", "").Replace(s))
	if err != nil {
		t.Fatal(err)
	}
	return v.(*nbt.Compound)
}

func TestFilesComeBackUnchanged(t *testing.T) {
	file := parse(t, saved)
	c := newClient(t)
	b, broken := Load(c, file)
	if len(broken) > 0 {
		t.Fatal(broken)
	}
	c.told()
	b.Tell(c)
	c.agrees(b)
	if got := b.Save(true); !nbt.Equal(got, file) {
		t.Errorf("saved\n%v\nwas\n%v", got, file)
	}
	red, kills := b.Team("red"), b.Objective("kills")
	if red.Color != 4 || red.FriendlyFire || red.Tags != Others || red.Deaths != Never || red.Collision != Own || !slices.Equal(red.Members(), []string{"Alex", "Steve"}) {
		t.Errorf("%+v", red)
	}
	if !kills.Score("Steve").Open || kills.Score("Alex").Open || kills.Score("Alex").Value != 7 || !kills.Updates || !b.Objective("hp").Hearts || b.In(15) != kills {
		t.Errorf("%+v", kills)
	}
	if b.Withdraw(c); len(c.objectives)+len(c.teams)+len(c.slots) > 0 {
		t.Errorf("still known: %v %v %v", c.objectives, c.teams, c.slots)
	}
	if !slices.Equal(b.Owners(), []string{"Alex", "Steve"}) {
		t.Errorf("owners %v", b.Owners())
	}
}

func TestBrokenEntriesAreLeftOut(t *testing.T) {
	b, broken := Load(newClient(t), parse(t, `{Objectives:[{Name:"a",CriteriaName:"nonsense",DisplayName:""},{Name:"b",DisplayName:""},{Name:"b",DisplayName:""}],
		PlayerScores:[{Name:"Alex",Objective:"a",Score:1}],DisplaySlots:{nowhere:"b",list:"a"},Teams:[{Name:"x",TeamColor:"reset"},{Name:"x"}]}`))
	if len(broken) != 3 || len(b.Objectives()) != 2 || len(b.Teams()) != 1 {
		t.Errorf("%d objectives, %d teams, %v", len(b.Objectives()), len(b.Teams()), broken)
	}
	if x := b.Team("x"); x.Color != Colorless || !x.FriendlyFire || !x.SeeInvisible || !reflect.DeepEqual(x.Title, text.Plain("x")) {
		t.Errorf("%+v", x)
	}
	if empty, broken := Load(newClient(t), nil); len(broken) > 0 || len(empty.Objectives()) > 0 {
		t.Error("nothing is not empty")
	}
}

func TestFormats(t *testing.T) {
	for s, ok := range map[string]bool{`{type:"blank"}`: true, `{type:"minecraft:styled",color:"red"}`: true, `{type:"fixed",value:"x"}`: true,
		`{type:"fixed"}`: false, `{type:"other"}`: false, `{}`: false} {
		if err := CheckFormat(parse(t, s)); (err == nil) != ok {
			t.Errorf("%s: %v", s, err)
		}
	}
}

// TestRandomBoards compares a client with the board after every change.
func TestRandomBoards(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	names := []string{"a", "b", "c", "d"}
	name := func() string { return names[r.IntN(len(names))] }
	c := newClient(t)
	b := New(c)
	for range 20000 {
		o, team := b.Objective(name()), b.Team(name())
		switch r.IntN(11) {
		case 0:
			b.Add(Objective{Name: name(), Criterion: Criterion{Name: Dummy}})
		case 1, 2:
			b.Show(Slot(r.IntN(4)), o)
		case 3, 4:
			if o != nil {
				b.SetScore(o, name(), Score{Value: r.Int32N(3)})
			}
		case 5:
			b.Reset(o, name())
		case 6:
			if o != nil && r.IntN(4) == 0 {
				b.Remove(o)
			}
		case 7:
			b.AddTeam(name())
		case 8:
			if team != nil {
				b.Join(team, []string{name(), name()})
			}
		case 9:
			if team != nil {
				b.Leave(team, []string{name(), name()})
			}
		case 10:
			if team != nil && r.IntN(4) == 0 {
				b.RemoveTeam(team)
			}
		}
		var owners []string
		for _, name := range append(names, "e") {
			i := slices.IndexFunc(b.objectives, func(o *Objective) bool { return o.Name == name })
			if o := b.Objective(name); (o != nil) != (i >= 0) || o != nil && o != b.objectives[i] {
				t.Fatalf("%s is %v, want number %d", name, o, i)
			}
			var want []*Objective
			for _, o := range b.Objectives() {
				if o.Score(name) != nil {
					want = append(want, o)
				}
			}
			if !slices.Equal(b.ObjectivesOf(name), want) {
				t.Fatalf("objectives of %s differ from a scan", name)
			}
			if len(want) != 0 {
				owners = append(owners, name)
			}
		}
		if got := b.Owners(); !slices.Equal(got, owners) {
			t.Fatalf("owners %v, want %v", got, owners)
		}
		if c.agrees(b); t.Failed() {
			t.Fatal(c.log[max(len(c.log)-20, 0):])
		}
	}
	again, broken := Load(newClient(t), b.Save(true))
	if len(broken) > 0 || !nbt.Equal(again.Save(true), b.Save(true)) {
		t.Error("a saved board differs")
	}
}

// TestRemovedTwice takes an objective away once more when there is another one of its name.
func TestRemovedTwice(t *testing.T) {
	b := New(newClient(t))
	old := b.Add(Objective{Name: "a"})
	b.Remove(old)
	o := b.Add(Objective{Name: "a"})
	if b.Remove(old); o == nil || b.Objective("a") != o || b.Add(Objective{Name: "a"}) != nil {
		t.Error("the wrong objective went")
	}
	first := b.AddTeam("a")
	b.Join(first, []string{"Steve"})
	b.RemoveTeam(first)
	next := b.AddTeam("a")
	b.Join(next, []string{"Steve"})
	if b.RemoveTeam(first); b.Team("a") != next || b.TeamOf("Steve") != next {
		t.Error("the wrong team went")
	}
}

// BenchmarkObjective looks for the last of some objectives, as a function of a datapack does in each of its lines.
func BenchmarkObjective(b *testing.B) {
	for _, n := range []int{1, 20, 300} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			board := New(nil)
			for i := range n {
				board.Add(Objective{Name: fmt.Sprintf("game.%03d", i)})
			}
			name := fmt.Sprintf("game.%03d", n-1)
			for b.Loop() {
				if board.Objective(name) == nil {
					b.Fatal("it is not there")
				}
			}
		})
	}
}

func TestSettingTheSameScoreDoesNotAllocate(t *testing.T) {
	b := New(newClient(t))
	o := b.Add(Objective{Name: "a"})
	b.SetScore(o, "Steve", Score{Value: 1})
	if n := testing.AllocsPerRun(100, func() { b.SetScore(o, "Steve", Score{Value: 1}) }); n > 0 {
		t.Errorf("%v allocations", n)
	}
}
