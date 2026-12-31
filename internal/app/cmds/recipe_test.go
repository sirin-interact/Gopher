package cmds

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const recipeLines = `recipe give Alice stick; recipe give Alice stick; recipe give @a *; recipe give @a *; recipe take Alice torch; recipe take Alice torch; recipe take @a *; recipe take @a *
recipe give Alice nonsense; recipe take Nobody *; recipe give Alice; recipe give Alice STICK; recipe
`

func (l *ledger) Recipes() []key.Key {
	return []key.Key{"minecraft:stick", "minecraft:torch", "test:cake"}
}

func (l *ledger) HasRecipe(recipe key.Key) bool { return slices.Contains(l.Recipes(), recipe) }

func (l *ledger) Hidden(recipe key.Key) bool { return recipe == "test:cake" && l.hides }

func (l *ledger) Learn(e *entity.Entity, recipes []key.Key) int  { return l.teach(e, recipes, true) }
func (l *ledger) Forget(e *entity.Entity, recipes []key.Key) int { return l.teach(e, recipes, false) }

func (l *ledger) teach(e *entity.Entity, recipes []key.Key, to bool) (n int) {
	for _, r := range recipes {
		if l.set(e, string(r), to) {
			n++
		}
	}
	if n > 0 {
		l.changed()
	}
	return n
}

func (l *ledger) WriteBook(e *entity.Entity, saved *nbt.Compound) {
	names := nbt.NewList(nbt.String)
	for _, r := range l.Recipes() {
		if l.has[strconv.Itoa(int(e.ID))+" "+string(r)] {
			names.Append(string(r))
		}
	}
	saved.Put("recipeBook", nbt.NewCompound().Put("recipes", names))
}

// Commands find the recipes that somebody knows now, and not those of the last load.
func TestRecipeBookData(t *testing.T) {
	g := newGame()
	c := New(g.withLedger())
	alice := g.join("Alice", 0, 0, 0, 0)
	alice.body.Extra = compound(`{recipeBook:{recipes:["test:old"]}}`)
	g.spawn(0, 0, 1, 1, 1)
	g.says(t, c, "data get entity Alice recipeBook.recipes", "commands.data.entity.query(Alice, [])")
	c.Run(c.ConsoleSource(true), "recipe give Alice stick")
	g.says(t, c, "data get entity Alice recipeBook.recipes", `commands.data.entity.query(Alice, ["minecraft:stick"])`)
	g.says(t, c, `execute if entity @a[nbt={recipeBook:{recipes:["minecraft:stick"]}}]`, "commands.execute.conditional.pass_count(1)")
	g.says(t, c, `execute if entity @a[nbt={recipeBook:{recipes:["test:old"]}}]`, "commands.execute.conditional.fail")
	g.says(t, c, "execute if data entity @n[type=cow] recipeBook", "commands.execute.conditional.fail")
	equal(t, "before", alice.body.Extra.Has("recipeBook"), true)
}

func TestRecipeAnswers(t *testing.T) {
	steps(t, []step{
		{"recipe give Alice stick", 1, "recipe.give.success.single(1, Alice)", "", ""},
		{"recipe give Alice minecraft:stick", 0, "recipe.give.failed", "", ""},
		{"recipe give @a stick", 1, "recipe.give.success.multiple(1, 2)", "", "recipe.give.success.single(1, Bob)"},
		{"recipe give @a *", 4, "recipe.give.success.multiple(3, 2)", "", "recipe.give.success.multiple(4, 2)"},
		{"recipe give @a *", 0, "recipe.give.failed", "", ""},
		{"recipe take Bob test:cake", 1, "recipe.take.success.single(1, Bob)", "", ""},
		{"recipe take @a test:cake", 1, "recipe.take.success.multiple(1, 2)", "", "recipe.take.success.single(1, Alice)"},
		{"recipe take Alice *", 2, "recipe.take.success.single(3, Alice)", "", "recipe.take.success.single(2, Alice)"},
		{"recipe take Alice *", 0, "recipe.take.failed", "", ""},
		{"recipe take @a *", 2, "recipe.take.success.multiple(3, 2)", "", "recipe.take.success.single(2, Bob)"},
		{"recipe give Nobody *", 0, "argument.entity.notfound.player", "", ""},
		{"recipe give Alice", 0, "command.unknown.command\n...give Alicecommand.context.here", "", ""},
	})
}

func TestRecipesOfThoseWhoLeave(t *testing.T) {
	g := newGame()
	env, l := g.env(), newLedger(g)
	env.Recipes = l
	c := New(env)
	g.join("Alice", 0, 0, 0, 0)
	bob := g.join("Bob", 0, 0, 0, 0)
	l.changed = func() { bob.body.Removed = entity.Quit }
	g.says(t, c, "recipe give @a stick", "commands.recipe.give.success.single(1, Alice)")
}

func TestSuggestRecipes(t *testing.T) {
	c := New(newGame().withLedger())
	for line, want := range map[string]string{
		"recipe ": "give take", "recipe give @a ": "* minecraft:stick minecraft:torch test:cake", "recipe take @a to": "minecraft:torch", "recipe take @a test:": "test:cake",
	} {
		_, found := c.Suggest(c.ConsoleSource(true), line)
		var got []string
		for _, s := range found {
			got = append(got, s.Text)
		}
		equal(t, line, strings.Join(got, " "), want)
	}
}

func TestProgressNeedsGamemaster(t *testing.T) {
	g := newGame()
	c, without := New(g.withLedger()), New(g.env())
	for _, name := range []string{"minecraft:advancement", "minecraft:recipe"} {
		equal(t, name+" for moderators", slices.Contains(c.Names(anyone(command.Moderator)), name), false)
		equal(t, name+" for gamemasters", slices.Contains(c.Names(anyone(command.Gamemaster)), name), true)
		equal(t, name+" without its part", slices.Contains(without.Names(anyone(command.Owner)), name), false)
	}
	carl := g.join("Carl", 0, 0, 0, 0)
	perms, err := ParsePermissions(map[string]any{"minecraft.command.recipe": map[string]any{"default": true}})
	if err != nil {
		t.Fatal(err)
	}
	carl.perms = perms
	same(t, "permission of Paper", slices.DeleteFunc(c.Names(carl), func(n string) bool { return n != "minecraft:recipe" && n != "minecraft:advancement" }), "minecraft:recipe")
}
