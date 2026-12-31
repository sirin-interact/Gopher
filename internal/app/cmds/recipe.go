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
	// Learn and Forget return how many recipes that changed.
	Learn(e *entity.Entity, recipes []key.Key) int
	Forget(e *entity.Entity, recipes []key.Key) int
	// WriteBook puts the present book of a player into its saved form. Nobody changes that part of it afterwards.
	WriteBook(e *entity.Entity, saved *nbt.Compound)
}

// changedRecipes is the protocol since when the answers count the players that have changed instead of all that were selected.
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
			command.Arg("recipe", command.Key()).Hint(func(s *command.Completion) { s.Keys(c.env.Recipes.Recipes()) }).Do(run))))
	}
	c.add(root)
}

func (c *Commands) recipe(src *Source, line *command.Context) (int, error) {
	targets, err := c.players(src, line, "targets")
	if err != nil {
		return 0, err
	}
	list := c.env.Recipes.Recipes()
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
	if c.env.Data.Version.Protocol >= changedRecipes {
		targets = changed
	}
	key, who := c.about(src, answer+".success", bodies(targets))
	c.report(src, key, len(list), who)
	return total, nil
}
