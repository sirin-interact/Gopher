package cmds

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// Recipes changes which recipes players have in their book.
type Recipes interface {
	Recipes() []key.Key
	// HasRecipe may be asked on several goroutines at once, but the first call after recipes have changed has to be alone.
	HasRecipe(recipe key.Key) bool
	// Hidden reports whether nobody can learn a recipe.
	Hidden(recipe key.Key) bool
	// Learn and Forget return how many entries of the book that changed. One recipe may have several.
	Learn(e *entity.Entity, recipes []key.Key) int
	Forget(e *entity.Entity, recipes []key.Key) int
	// WriteBook puts the present book of a player into its saved form. Nobody changes that part of it afterwards.
	WriteBook(e *entity.Entity, saved *nbt.Compound)
}

// changedRecipes is the protocol since when the answers count what has changed instead of what was selected, and know no hidden recipes.
const changedRecipes = 777

func (c *Commands) addRecipes() {
	if c.env.Recipes == nil {
		return
	}
	run := c.do(c.recipe)
	root := builtin("recipe", command.Gamemaster)
	for _, action := range [...]string{"give", "take"} {
		root.Then(command.Word(action).Then(command.Arg("targets", command.Players(c.env.Data)).Then(
			command.Word("*").Do(run),
			command.Arg("recipe", c.keyOf("recipe", c.env.Recipes.HasRecipe)).Hint(func(s *command.Completion) { s.Keys(c.recipes()) }).Do(run))))
	}
	c.add(root)
}

func (c *Commands) recipes() []key.Key {
	list := c.env.Recipes.Recipes()
	if c.env.Data.Version.Protocol >= changedRecipes {
		list = slices.DeleteFunc(slices.Clone(list), c.env.Recipes.Hidden)
	}
	return list
}

func (c *Commands) recipe(src *Source, line *command.Context) (int, error) {
	targets, err := c.players(src, line, "targets")
	if err != nil {
		return 0, err
	}
	list := c.recipes()
	if name, ok := command.Optional[key.Key](line, "recipe"); ok {
		if !slices.Contains(list, name) {
			return 0, c.unknown("recipe.notFound", "minecraft:recipe", name)
		}
		list = []key.Key{name}
	}
	answer, change := "commands.recipe.take", c.env.Recipes.Forget
	if line.Has("give") {
		answer, change = "commands.recipe.give", c.env.Recipes.Learn
	}
	total := 0
	var changed []Player
	for p := range playing(targets) {
		if n := change(p.Body(), list); n > 0 {
			total += n
			changed = append(changed, p)
		}
	}
	c.work(changeEffort * len(list) * len(targets))
	if total == 0 {
		return 0, command.Fail(answer + ".failed")
	}
	told := len(list)
	if c.env.Data.Version.Protocol >= changedRecipes {
		targets, told = changed, total
	}
	key, who := c.about(src, answer+".success", bodies(targets))
	c.report(src, key, told, who)
	return total, nil
}
