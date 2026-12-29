package cmds

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/progress"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

const advancementLines = `advancement grant Alice only story/root; advancement grant Alice only story/root; advancement grant @a only story/root; advancement grant @a only story/root
advancement grant @a from story/stone; advancement grant @a from story/stone; advancement grant Alice through story/stone; advancement grant Alice until story/iron
advancement revoke Alice only story/root; advancement revoke Alice only story/root; advancement revoke @a only story/root; advancement revoke Alice only story/root; advancement revoke @a only story/root
advancement revoke @a everything; advancement revoke @a everything; advancement revoke Alice everything; advancement grant Alice everything; advancement revoke Alice everything
advancement grant Alice only story/stone get stone; advancement grant Alice only story/stone get stone; advancement grant @a only story/stone dig; advancement grant @a only story/stone dig
advancement revoke Alice only story/stone get stone; advancement revoke Alice only story/stone get stone; advancement revoke @a only story/stone dig; advancement revoke @a only story/stone dig
advancement grant Alice only nonsense; advancement grant Alice only story/stone nonsense; advancement grant Nobody everything; advancement; advancement grant Alice only story/ROOT
`

var (
	_ Advancements = (*progress.Service)(nil)
	_ Recipes      = (*progress.Service)(nil)
)

// ledger knows a few advancements and recipes, and what every player has of them.
type ledger struct {
	g       *game
	has     map[string]bool
	changed func() // runs after every change
}

func newLedger(g *game) *ledger { return &ledger{g, map[string]bool{}, func() {}} }

func (g *game) withLedger() Env {
	env := g.env()
	env.Advancements, env.Recipes = newLedger(g), newLedger(g)
	return env
}

// goals are the advancements with their parents and criteria.
var goals = []struct {
	name, parent key.Key
	criteria     []string
}{
	{"minecraft:story/root", "", []string{"table"}}, {"minecraft:story/stone", "minecraft:story/root", []string{"get stone", "dig"}},
	{"minecraft:story/iron", "minecraft:story/stone", []string{"iron"}}, {"minecraft:story/armor", "minecraft:story/stone", []string{"armor"}},
	{"test:end", "", []string{"end"}},
}

func (l *ledger) Advancements() (list []key.Key) {
	for _, a := range goals {
		list = append(list, a.name)
	}
	return list
}

func (l *ledger) Criteria(advancement key.Key) []string {
	for _, a := range goals {
		if a.name == advancement {
			return a.criteria
		}
	}
	return nil
}

func isAbove(a, b key.Key) bool {
	for _, x := range goals {
		if x.name == b {
			return x.parent == a || x.parent != "" && isAbove(a, x.parent)
		}
	}
	return false
}

func (l *ledger) Related(advancement key.Key, before, after bool) []key.Key {
	return slices.DeleteFunc(l.Advancements(), func(a key.Key) bool {
		return a != advancement && !(before && isAbove(a, advancement)) && !(after && isAbove(advancement, a))
	})
}

func (l *ledger) Title(advancement key.Key) (text.Text, bool) {
	return text.Plain("[" + short(advancement) + "]"), l.Criteria(advancement) != nil
}

func (l *ledger) set(e *entity.Entity, name string, to bool) bool {
	name = strconv.Itoa(int(e.ID)) + " " + name
	if l.has[name] == to {
		return false
	}
	l.has[name] = to
	return true
}

func (l *ledger) change(e *entity.Entity, advancement key.Key, criterion string, to bool) (changed bool) {
	for _, name := range l.Criteria(advancement) {
		if criterion == "" || criterion == name {
			changed = l.set(e, string(advancement)+" "+name, to) || changed
		}
	}
	if changed {
		l.changed()
	}
	return changed
}

func (l *ledger) Grant(e *entity.Entity, advancement key.Key, criterion string, toast bool) bool {
	l.g.note("%d %s %s %v", e.ID, short(advancement), criterion, toast)
	return l.change(e, advancement, criterion, true)
}

func (l *ledger) Revoke(e *entity.Entity, advancement key.Key, criterion string) bool {
	return l.change(e, advancement, criterion, false)
}

func (*ledger) Through(func(tick uint64, function key.Key, first bool, run func()) (ran, over bool)) {
}

// step is one line, its result and what it says after commands., in old versions and in new ones when that differs.
type step struct {
	line     string
	result   int
	old, new string
}

// steps runs lines one after the other for players 1 Alice and 2 Bob, once per protocol. Those from since on are new.
func steps(t *testing.T, since int32, list []step) {
	t.Helper()
	for _, protocol := range []int32{774, 775, 776, 777, 779} {
		g := newGame()
		g.data.Version.Protocol = protocol
		c := New(g.withLedger())
		g.join("Alice", 0, 0, 0, 0)
		g.join("Bob", 0, 0, 0, 0)
		for _, s := range list {
			g.console = nil
			result, ok := c.Run(c.ConsoleSource(false), s.line)
			want := s.old
			if protocol >= since && s.new != "" {
				want = s.new
			}
			if got := strings.TrimPrefix(strings.Join(g.console, "\n"), "commands."); got != want || result != s.result || ok != (result > 0) {
				t.Errorf("%d: %s: %d %v %q, want %d %q", protocol, s.line, result, ok, got, s.result, want)
			}
		}
	}
}

func TestAdvancementAnswers(t *testing.T) {
	steps(t, 776, []step{
		{"advancement grant Alice only story/root", 1, "advancement.grant.one.to.one.success([story/root], Alice)", ""},
		{"advancement grant Alice only minecraft:story/root", 0, "advancement.grant.one.to.one.failure([story/root], Alice)", ""},
		{"advancement grant @a only story/root", 1, "advancement.grant.one.to.many.success([story/root], 2)", "advancement.grant.one.to.one.success([story/root], Bob)"},
		{"advancement grant @a only story/root", 0, "advancement.grant.one.to.many.failure([story/root], 2)", ""},
		{"advancement grant @a only story/iron", 2, "advancement.grant.one.to.many.success([story/iron], 2)", ""},
		{"advancement grant Alice from story/stone", 2, "advancement.grant.many.to.one.success(3, Alice)", "advancement.grant.many.to.one.success(2, Alice)"},
		{"advancement grant Alice through story/stone", 0, "advancement.grant.many.to.one.failure(4, Alice)", ""},
		{"advancement revoke Alice until story/stone", 2, "advancement.revoke.many.to.one.success(2, Alice)", ""},
		{"advancement revoke @a until story/stone", 1, "advancement.revoke.many.to.many.success(2, 2)", "advancement.revoke.one.to.one.success([story/root], Bob)"},
		{"advancement grant @a everything", 7, "advancement.grant.many.to.many.success(5, 2)", "advancement.grant.many.to.many.success(4, 2)"},
		{"advancement grant @a everything", 0, "advancement.grant.many.to.many.failure(5, 2)", ""},
		{"advancement revoke Alice from test:end", 1, "advancement.revoke.one.to.one.success([test:end], Alice)", ""},
		{"advancement revoke @a everything", 9, "advancement.revoke.many.to.many.success(5, 2)", ""},
		{"advancement revoke @a only test:end", 0, "advancement.revoke.one.to.many.failure([test:end], 2)", ""},

		{"advancement grant Alice only story/stone get stone", 1, "advancement.grant.criterion.to.one.success(get stone, [story/stone], Alice)", ""},
		{"advancement grant Alice only story/stone get stone", 0, "advancement.grant.criterion.to.one.failure(get stone, [story/stone], Alice)", ""},
		{"advancement grant @a only story/stone get stone", 1, "advancement.grant.criterion.to.many.success(get stone, [story/stone], 2)",
			"advancement.grant.criterion.to.one.success(get stone, [story/stone], Bob)"},
		{"advancement grant @a only story/stone get stone", 0, "advancement.grant.criterion.to.many.failure(get stone, [story/stone], 2)", ""},
		{"advancement grant Bob only story/stone", 1, "advancement.grant.one.to.one.success([story/stone], Bob)", ""},
		{"advancement revoke @a only story/stone get stone", 2, "advancement.revoke.criterion.to.many.success(get stone, [story/stone], 2)", ""},
		{"advancement revoke Bob only story/stone get stone", 0, "advancement.revoke.criterion.to.one.failure(get stone, [story/stone], Bob)", ""},
		{"advancement revoke Bob only story/stone dig", 1, "advancement.revoke.criterion.to.one.success(dig, [story/stone], Bob)", ""},

		{"advancement grant Alice only nonsense", 0, "argument.resource.not_found(minecraft:nonsense, minecraft:advancement)", ""},
		{"advancement grant Alice until test:nonsense", 0, "argument.resource.not_found(test:nonsense, minecraft:advancement)", ""},
		{"advancement revoke Alice only story/stone get", 0, "advancement.criterionNotFound([story/stone], get)", ""},
		{"advancement grant Alice from story/stone dig", 0, "command.unknown.argument\n...ory/stone digcommand.context.here", ""},
		{"advancement grant Nobody only nonsense", 0, "argument.entity.notfound.player", ""},
		{"advancement grant Alice only", 0, "command.unknown.command\n...Alice onlycommand.context.here", ""},
	})
}

func TestAdvancementSelections(t *testing.T) {
	g := newGame()
	c := New(g.withLedger())
	g.join("Alice", 0, 0, 0, 0)
	for line, want := range map[string]string{
		"everything": "root stone iron armor test:end false", "only story/stone": "stone true", "from story/stone": "stone iron armor true",
		"through story/stone": "root stone iron armor true", "until story/iron": "root stone iron true", "from test:end": "test:end true",
	} {
		c.Run(c.ConsoleSource(true), "advancement grant Alice "+line)
		var got []string
		toast := ""
		for _, l := range g.done {
			fields := strings.Fields(l)
			got, toast = append(got, strings.TrimPrefix(fields[1], "story/")), fields[2]
		}
		equal(t, line, strings.Join(append(got, toast), " "), want)
		g.done = nil
	}
	c.Run(c.ConsoleSource(true), "advancement grant Alice only story/stone get stone")
	g.did(t, "1 story/stone get stone true")
}

// A grant can run plugins, which may throw players out or send them to another world.
func TestAdvancementsOfThoseWhoLeave(t *testing.T) {
	g := newGame()
	env, l := g.env(), newLedger(g)
	env.Advancements = l
	c := New(env)
	alice, bob := g.join("Alice", 0, 0, 0, 0), g.join("Bob", 0, 0, 0, 0)
	l.changed = func() {
		bob.body.Removed = entity.Quit
		if alice.body.ID == 1 {
			body := g.spawn(alice.body.Type, 1, 0, 0, 0)
			alice.body.Removed, body.Logic, alice.body = entity.ChangedWorld, alice, body
		}
	}
	g.says(t, c, "advancement grant @a until story/stone", "commands.advancement.grant.many.to.one.success(2, Alice)")
	g.did(t, "1 story/root  true", "3 story/stone  true")
}

func TestSuggestAdvancements(t *testing.T) {
	c := New(newGame().withLedger())
	for line, want := range map[string]string{
		"advancement ":                               "grant revoke",
		"advancement grant @a ":                      "everything from only through until",
		"advancement grant @a only ":                 "minecraft:story/armor minecraft:story/iron minecraft:story/root minecraft:story/stone test:end",
		"advancement revoke @a until iron":           "minecraft:story/iron",
		"advancement grant @a from test:":            "test:end",
		"advancement grant @a only story/stone ":     "dig get stone",
		"advancement grant @a only story/stone get ": "get stone",
		"advancement grant @a only nonsense ":        "",
		"advancement grant @a from story/stone ":     "",
	} {
		_, found := c.Suggest(c.ConsoleSource(true), line)
		var got []string
		for _, s := range found {
			got = append(got, s.Text)
		}
		equal(t, line, strings.Join(got, " "), want)
	}
}

// Versions before 26.4 have messages of their own for unknown names.
func TestUnknownNames(t *testing.T) {
	g := newGame()
	env := g.withLedger()
	var err error
	if env.Lang, err = command.ParseLang([]byte(`{"advancement.advancementNotFound":"no advancement %s","recipe.notFound":"no recipe %s"}`), nil); err != nil {
		t.Fatal(err)
	}
	c := New(env)
	g.join("Alice", 0, 0, 0, 0)
	g.says(t, c, "advancement grant Alice only x", "no advancement minecraft:x")
	g.says(t, c, "recipe give Alice x", "no recipe minecraft:x")
}

func TestProgressMessagesOfEveryVersion(t *testing.T) {
	eachVersion(t, func(t *testing.T, g *game, c *Commands) {
		g.join("Alice", 0, 0, 0, 0)
		g.join("Bob", 0, 0, 0, 0)
		advancements, recipes, players := "Unknown advancement: minecraft:x", "Unknown recipe: minecraft:x", "2 players"
		if g.data.Version.Protocol >= 777 {
			players = "Bob"
		}
		if g.data.Version.Protocol >= 779 {
			advancements, recipes = "Can't find element 'minecraft:x' of type 'minecraft:advancement'", "Can't find element 'minecraft:x' of type 'minecraft:recipe'"
		}
		for _, l := range [][2]string{
			{"advancement grant Alice only story/root", "Granted the advancement [story/root] to Alice"},
			{"advancement grant @a from story/root", "Granted 4 advancements to 2 players"},
			{"advancement revoke @a only story/stone get stone", "Revoked criterion 'get stone' of advancement [story/stone] from 2 players"},
			{"advancement grant @a only story/root x", "The advancement [story/root] does not contain the criterion 'x'"},
			{"advancement grant @a only x", advancements},
			{"recipe give Alice stick", "Unlocked 1 recipe(s) for Alice"},
			{"recipe give @a stick", "Unlocked 1 recipe(s) for " + players},
			{"recipe give @a stick", "No new recipes were learned"},
			{"recipe give @a x", recipes},
		} {
			g.says(t, c, l[0], l[1])
		}
	})
}
