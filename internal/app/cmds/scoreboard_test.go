package cmds

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/scoreboard"
	"github.com/sirin-interact/gopher/internal/platform/buf"
)

// kills is how messages name the objective in these tests.
const kills = "chat.square_brackets(Kills)"

func TestScoreboardCommandBurst(t *testing.T) {
	g := newGame()
	c := New(g.env())
	src := c.ConsoleSource(true)
	for i := range 1000 {
		if result, ok := c.Run(src, fmt.Sprintf("scoreboard players add #p%d kills 1", i)); !ok || result != 1 {
			t.Fatalf("adding score %d returned %d, %t", i, result, ok)
		}
	}
	if sum, ok := c.Run(src, "scoreboard players add * kills 2"); !ok || sum != 3000 {
		t.Fatalf("adding to all scores returned %d, %t", sum, ok)
	}
	for i := range 1000 {
		if result, ok := c.Run(src, fmt.Sprintf("scoreboard players get #p%d kills", i)); !ok || result != 3 {
			t.Fatalf("reading score %d returned %d, %t", i, result, ok)
		}
	}
	if n, ok := c.Run(src, "scoreboard players reset *"); !ok || n != 1000 || len(g.boards.Main().Owners()) != 0 {
		t.Fatalf("resetting all scores returned %d, %t", n, ok)
	}
}

func TestScoreboardCommand(t *testing.T) {
	g := newGame()
	g.boards = newBoards() // without an objective
	c := New(g.env())
	g.join("Alice", 0, 0, 0, 4)
	cow := g.spawn(0, 0, 3, 0, 0)
	board := g.boards.Main()
	for _, x := range []struct{ line, says string }{
		{"scoreboard objectives list", "commands.scoreboard.objectives.list.empty"},
		{"scoreboard objectives add kills dummy Kills", "commands.scoreboard.objectives.add.success(" + kills + ")"},
		{"scoreboard objectives add hp health", "commands.scoreboard.objectives.add.success(chat.square_brackets(hp))"},
		{"scoreboard objectives list", "commands.scoreboard.objectives.list.success(2, " + kills + ", chat.square_brackets(hp))"},
		{"scoreboard objectives setdisplay sidebar kills", "commands.scoreboard.objectives.display.set(sidebar, Kills)"},
		{"scoreboard objectives modify kills numberformat blank", "commands.scoreboard.objectives.modify.objectiveFormat.set(kills)"},
		{"scoreboard objectives modify kills numberformat", "commands.scoreboard.objectives.modify.objectiveFormat.clear(kills)"},
		{"scoreboard objectives modify hp rendertype integer", "commands.scoreboard.objectives.modify.rendertype(chat.square_brackets(hp))"},
		{"scoreboard players list", "commands.scoreboard.players.list.empty"},
		{"scoreboard players set alice kills 5", "commands.scoreboard.players.set.success.single(" + kills + ", Alice, 5)"},
		{"scoreboard players add @a[name=Alice] kills 2", "commands.scoreboard.players.add.success.single(2, " + kills + ", Alice, 7)"},
		{"scoreboard players remove Alice kills 3", "commands.scoreboard.players.remove.success.single(3, " + kills + ", Alice, 4)"},
		{"scoreboard players set #fake kills -7", "commands.scoreboard.players.set.success.single(" + kills + ", #fake, -7)"},
		{"scoreboard players operation #fake kills %= Alice kills", "commands.scoreboard.players.operation.success.single(" + kills + ", #fake, 1)"},
		{"scoreboard players operation Alice kills >< #fake kills", "commands.scoreboard.players.operation.success.single(" + kills + ", Alice, 1)"},
		{"scoreboard players set * kills 9", "commands.scoreboard.players.set.success.multiple(" + kills + ", 2, 9)"},
		{"scoreboard players set @e[type=cow] kills 1", "commands.scoreboard.players.set.success.single(" + kills + ", entity.minecraft.cow, 1)"},
		{"scoreboard players get Alice kills", "commands.scoreboard.players.get.success(Alice, 9, " + kills + ")"},
		{"scoreboard players display name Alice kills Boss", "commands.scoreboard.players.display.name.set.success.single(Boss, Alice, " + kills + ")"},
		{"scoreboard players display numberformat Alice kills styled {bold:1b}", "commands.scoreboard.players.display.numberFormat.set.success.single(Alice, " + kills + ")"},
		{"scoreboard players reset #fake kills", "commands.scoreboard.players.reset.specific.single(" + kills + ", #fake)"},
	} {
		g.says(t, c, x.line, x.says)
	}
	g.says(t, c, "scoreboard players list Alice", "commands.scoreboard.players.list.entity.success(Alice, 1)", "commands.scoreboard.players.list.entity.entry("+kills+", 9)")
	o := board.Objective("kills")
	if s := o.Score("Alice"); s.Shown == nil || s.Shown.Value != "Boss" || s.Format == nil || s.Value != 9 {
		t.Errorf("the score of Alice is %+v", s)
	}
	if o.Score(cow.UUID.String()) == nil || o.Score("#fake") != nil || board.In(scoreboard.Sidebar) != o || board.Objective("hp").Hearts {
		t.Errorf("scores of %v", o.Owners())
	}
	for line, says := range map[string]string{
		"scoreboard objectives add kills dummy":                  "commands.scoreboard.objectives.add.duplicate",
		"scoreboard objectives remove none":                      "arguments.objective.notFound(none)",
		"scoreboard objectives setdisplay list":                  "commands.scoreboard.objectives.display.alreadyEmpty",
		"scoreboard objectives setdisplay sidebar kills":         "commands.scoreboard.objectives.display.alreadySet",
		"scoreboard players set Alice hp 5":                      "arguments.objective.readonly(hp)",
		"scoreboard players operation Alice kills /= Nobody hp":  "arguments.operation.div0",
		"scoreboard players get Nobody kills":                    "commands.scoreboard.players.get.null(kills, Nobody)",
		"scoreboard players get * kills":                         "argument.scoreHolder.empty",
		"scoreboard players set @e[type=pig] kills 1":            "argument.entity.notfound.entity",
		"scoreboard players enable Alice kills":                  "commands.scoreboard.players.enable.invalid",
		"trigger kills":                                          "permissions.requires.player",
		"scoreboard players operation Alice kills >< Alice hp":   "command.failed",
		"scoreboard players display numberformat Alice nothing":  "arguments.objective.notFound(nothing)",
		"scoreboard objectives modify nothing displayname \"x\"": "arguments.objective.notFound(nothing)",
	} {
		g.says(t, c, line, says)
	}
	if s := board.Objective("hp").Score("Nobody"); s == nil || s.Value != 0 {
		t.Error("a source without a score does not get one")
	}
	g.says(t, c, "scoreboard players reset *", "commands.scoreboard.players.reset.all.multiple(3)")
	g.says(t, c, "scoreboard objectives setdisplay sidebar", "commands.scoreboard.objectives.display.cleared(sidebar)")
	g.says(t, c, "scoreboard objectives remove kills", "commands.scoreboard.objectives.remove.success("+kills+")")
	if len(board.Owners()) != 0 || len(board.Objectives()) != 1 {
		t.Error("something is left")
	}
}

// A UUID stands for an entity in any world, and for a player it is another way to write the login.
func TestOwnersByUUID(t *testing.T) {
	g := newGame()
	c := New(g.env())
	alice, cow := g.join("Alice", 0, 0, 0, 4), g.spawn(0, 1, 0, 0, 0)
	for who, name := range map[string]string{"alice": "Alice", alice.body.UUID.String(): "Alice", cow.UUID.String(): "entity.minecraft.cow"} {
		g.says(t, c, "scoreboard players set "+strings.ToUpper(who)+" kills 1", "commands.scoreboard.players.set.success.single(chat.square_brackets(kills), "+name+", 1)")
	}
	same(t, "owners", g.boards.Main().Owners(), cow.UUID.String(), "Alice")
}

func TestTrigger(t *testing.T) {
	g := newGame()
	c := New(g.env())
	bob := g.join("Bob", 0, 0, 0, 0)
	src := PlayerSource(bob, g.levels[0])
	c.Run(c.ConsoleSource(true), "scoreboard objectives add vote trigger")
	c.Run(src, "trigger vote")
	same(t, "too early", bob.said(), "commands.trigger.failed.unprimed")
	g.says(t, c, "scoreboard players enable Bob vote", "commands.scoreboard.players.enable.success.single(chat.square_brackets(vote), Bob)")
	g.says(t, c, "scoreboard players enable Bob vote", "commands.scoreboard.players.enable.failed")
	c.Run(src, "trigger vote set 5")
	same(t, "set", bob.said(), "commands.trigger.set.success(chat.square_brackets(vote), 5)")
	c.Run(src, "trigger vote")
	bob.said()
	o := g.boards.Main().Objective("vote")
	if s := o.Score("Bob"); s.Value != 5 || s.Open {
		t.Errorf("Bob has %+v", s)
	}
	c.Run(c.ConsoleSource(true), "scoreboard players enable Bob vote")
	c.Run(src, "trigger vote add -2")
	if s := o.Score("Bob"); s.Value != 3 {
		t.Errorf("Bob has %+v", s)
	}
}

func TestTeamCommand(t *testing.T) {
	g := newGame()
	c := New(g.env())
	alice := g.join("Alice", 0, 0, 0, 4)
	const red = "chat.square_brackets(Red)"
	for _, x := range []struct{ line, says string }{
		{"team list", "commands.team.list.teams.empty"},
		{"team add red Red", "commands.team.add.success(" + red + ")"},
		{"team add red", "commands.team.add.duplicate"},
		{"team list red", "commands.team.list.members.empty(" + red + ")"},
		{"team join red Alice", "commands.team.join.success.single(Alice, " + red + ")"},
		{"team join red #a", "commands.team.join.success.single(#a, " + red + ")"},
		{"team list red", "commands.team.list.members.success(" + red + ", 2, #a, Alice)"},
		{"team list", "commands.team.list.teams.success(1, " + red + ")"},
		{"team join blue Alice", "team.notFound(blue)"},
		{"team join red", "permissions.requires.entity"},
		{"team modify red color red", "commands.team.option.color.success(" + red + ", red)"},
		{"team modify red color red", "commands.team.option.color.unchanged"},
		{"team modify red color reset", "commands.team.option.color.clear.success(" + red + ")"},
		{"team modify red friendlyFire true", "commands.team.option.friendlyfire.alreadyEnabled"},
		{"team modify red friendlyFire false", "commands.team.option.friendlyfire.disabled(" + red + ")"},
		{"team modify red seeFriendlyInvisibles false", "commands.team.option.seeFriendlyInvisibles.disabled(" + red + ")"},
		{"team modify red nametagVisibility hideForOtherTeams", "commands.team.option.nametagVisibility.success(" + red + ", team.visibility.hideForOtherTeams)"},
		{"team modify red deathMessageVisibility always", "commands.team.option.deathMessageVisibility.unchanged"},
		{"team modify red collisionRule pushOwnTeam", "commands.team.option.collisionRule.success(" + red + ", team.collision.pushOwnTeam)"},
		{"team modify red displayName Red", "commands.team.option.name.unchanged"},
		{"team modify red prefix \"[R] \"", "commands.team.option.prefix.success([R] )"},
		{"team modify red suffix {text:x}", "commands.team.option.suffix.success(x)"},
		{"team leave #a", "commands.team.leave.success.single(#a)"},
		{"team empty red", "commands.team.empty.success(1, " + red + ")"},
		{"team empty red", "commands.team.empty.unchanged"},
	} {
		g.says(t, c, x.line, x.says)
	}
	r := g.boards.Main().Team("red")
	if r.FriendlyFire || r.SeeInvisible || r.Tags != scoreboard.Others || r.Collision != scoreboard.Own || r.Prefix.Value != "[R] " || r.Color != scoreboard.Colorless {
		t.Errorf("%+v", r)
	}
	c.Run(PlayerSource(alice, g.levels[0]), "team join red")
	if !slices.Equal(r.Members(), []string{"Alice"}) {
		t.Errorf("members %v", r.Members())
	}
	g.says(t, c, "team remove red", "commands.team.remove.success("+red+")")
}

type fan struct{ told []string }

func (f *fan) Queue(*buf.Frame) {}

func (f *fan) Send(m out.Message) {
	if m, ok := m.(*out.Team); ok && m.Op > 2 {
		f.told = append(f.told, fmt.Sprintf("%s %d %v", m.Name, m.Op, m.Members))
	}
}

// Whoever joins his own team leaves it first, as the official server tells.
func TestJoiningTheSameTeam(t *testing.T) {
	g := newGame()
	c := New(g.env())
	var f fan
	g.boards.Show(&f, g.boards.Main())
	g.says(t, c, "team add red", "commands.team.add.success(chat.square_brackets(red))")
	for _, want := range [][]string{{"red 3 [x]"}, {"red 4 [x]", "red 3 [x]"}} {
		f.told = nil
		if g.says(t, c, "team join red x", "commands.team.join.success.single(x, chat.square_brackets(red))"); !slices.Equal(f.told, want) {
			t.Errorf("told %q, want %q", f.told, want)
		}
	}
}

// Since 26.3 the answer is about those whose trigger was not enabled yet.
func TestEnableForSome(t *testing.T) {
	g := newGame()
	g.join("Alice", 0, 0, 0, 4)
	g.join("Bob", 0, 0, 0, 0)
	const vote = "chat.square_brackets(vote)"
	for protocol, want := range map[int32]string{changedRecipes - 1: "multiple(" + vote + ", 2)", changedRecipes: "single(" + vote + ", Bob)"} {
		g.data.Version.Protocol = protocol
		g.boards = newBoards()
		c := New(g.env())
		c.Run(c.ConsoleSource(true), "scoreboard objectives add vote trigger")
		c.Run(c.ConsoleSource(true), "scoreboard players enable Alice vote")
		g.console = nil
		n, _ := c.Run(c.ConsoleSource(false), "scoreboard players enable @a vote")
		same(t, fmt.Sprint(protocol), g.console, "commands.scoreboard.players.enable.success."+want)
		equal(t, "the result", n, 1)
	}
}

func TestOperate(t *testing.T) {
	for _, x := range []struct {
		sign       string
		a, b, want int32
	}{{"=", 1, 2, 2}, {"+=", 1, 2, 3}, {"-=", 1, 2, -1}, {"*=", 3, 4, 12}, {"/=", 7, 2, 3}, {"/=", -7, 2, -4}, {"%=", -7, 2, 1}, {"%=", 7, -2, -1}, {"<", 1, 2, 1}, {">", 1, 2, 2}} {
		if got, ok := operate(x.sign, x.a, x.b); !ok || got != x.want {
			t.Errorf("%d %s %d is %d", x.a, x.sign, x.b, got)
		}
	}
}
