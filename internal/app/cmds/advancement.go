package cmds

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Advancements changes the advancements of players.
type Advancements interface {
	Advancements() []key.Key
	Criteria(advancement key.Key) []string
	// Related returns an advancement with all before it, all after it, or both.
	Related(advancement key.Key, before, after bool) []key.Key
	// Title is how messages show an advancement. ok is false when there is none of this name.
	Title(advancement key.Key) (title text.Text, ok bool)
	// Grant and Revoke change one criterion, or all of them for "". They report whether anything changed.
	Grant(e *entity.Entity, advancement key.Key, criterion string, toast bool) bool
	Revoke(e *entity.Entity, advancement key.Key, criterion string) bool
	// Through sets what runs the functions of rewards. first is false when another one led to it. One that has not run waits, and over ends all it led to.
	Through(gate func(tick uint64, function key.Key, first bool, run func()) (ran, over bool))
}

const changeEffort = 4 // for an advancement or a recipe of a player, little enough that hundreds of players can get all of them

// Before changedAdvancements the answers count what was selected, and since namedAdvancements they tell a single one that has changed by
// its name, but revoke counts the selected ones again.
const (
	changedAdvancements = 776
	namedAdvancements   = 777
)

func (c *Commands) addAdvancements() {
	if c.env.Advancements == nil {
		return
	}
	c.env.Advancements.Through(c.reward)
	run := c.do(c.advance)
	name := func() *command.Node {
		return command.Arg("advancement", c.keyOf("advancement", func(name key.Key) bool { _, ok := c.env.Advancements.Title(name); return ok })).Hint(func(s *command.Completion) { s.Keys(c.env.Advancements.Advancements()) }).Do(run)
	}
	root := builtin("advancement", command.Gamemaster)
	for _, action := range [...]string{"grant", "revoke"} {
		root.Then(command.Word(action).Then(command.Arg("targets", command.Players(c.env.Data)).Then(
			command.Word("everything").Do(run),
			command.Word("only").Then(name().Then(
				command.Arg("criterion", command.Rest()).Hint(c.suggestCriteria).Do(run))),
			command.Word("from").Then(name()),
			command.Word("through").Then(name()),
			command.Word("until").Then(name()))))
	}
	c.add(root)
}

// keyOf is an argument for the name of something. Since 26.4 a line about what does not exist cannot be read.
func (c *Commands) keyOf(kind string, has func(key.Key) bool) command.Type {
	if c.env.Data.Version.Protocol < protocol26_4 {
		return command.Key()
	}
	return command.Known(key.MC(kind), has)
}

// unknown is the failure for a name that does not exist. Since 26.4 all kinds of things share one message.
func (c *Commands) unknown(message string, kind, name key.Key) error {
	if c.env.Lang.Has(message) {
		return command.Fail(message, name)
	}
	return command.Fail("argument.resource.not_found", name, kind)
}

func (c *Commands) suggestCriteria(s *command.Completion) {
	name, _ := command.Parsed[key.Key](s, "advancement")
	s.Words(c.env.Advancements.Criteria(name)...)
}

// chosen returns the advancements a line is about, and the criterion if it is only about one.
func (c *Commands) chosen(line *command.Context) (list []key.Key, criterion string, err error) {
	name, ok := command.Optional[key.Key](line, "advancement")
	if !ok {
		return c.env.Advancements.Advancements(), "", nil
	}
	title, ok := c.env.Advancements.Title(name)
	if !ok {
		return nil, "", c.unknown("advancement.advancementNotFound", "minecraft:advancement", name)
	}
	criterion, ok = command.Optional[string](line, "criterion")
	if ok && !slices.Contains(c.env.Advancements.Criteria(name), criterion) {
		return nil, "", command.Fail("commands.advancement.criterionNotFound", title, criterion)
	}
	both := line.Has("through")
	return c.env.Advancements.Related(name, both || line.Has("until"), both || line.Has("from")), criterion, nil
}

func (c *Commands) advance(src *Source, line *command.Context) (int, error) {
	targets, err := c.players(src, line, "targets")
	if err != nil {
		return 0, err
	}
	list, criterion, err := c.chosen(line)
	if err != nil {
		return 0, err
	}
	action, change := "revoke", c.env.Advancements.Revoke
	if line.Has("grant") {
		toast := !line.Has("everything")
		action, change = "grant", func(e *entity.Entity, advancement key.Key, criterion string) bool {
			return c.env.Advancements.Grant(e, advancement, criterion, toast)
		}
	}
	total, moved, selected, protocol := 0, map[key.Key]bool{}, len(targets), c.env.Data.Version.Protocol
	var changed []Player
	for p := range playing(targets) {
		before := total
		for _, a := range list {
			if change(p.Body(), a, criterion) {
				total++
				moved[a] = true
			}
		}
		if total > before {
			changed = append(changed, p)
		}
	}
	c.work(changeEffort * len(list) * len(targets)) // which ends the line after this command when it was too much
	if total > 0 && protocol >= namedAdvancements {
		targets, selected = changed, len(changed)
		if action == "grant" {
			list = slices.DeleteFunc(slices.Clone(list), func(a key.Key) bool { return !moved[a] })
		}
	}
	answer, args := c.aboutAdvancements(src, "commands.advancement."+action, list, criterion, targets)
	if total > 0 && protocol == changedAdvancements {
		if len(list) > 1 {
			args[0] = total
		}
		if selected > 1 {
			args[len(args)-1] = len(changed)
		}
	}
	if total == 0 {
		return 0, command.Fail(answer+".failure", args...)
	}
	c.report(src, answer+".success", args...)
	return total, nil
}

// aboutAdvancements completes a message key and returns what to fill in: a name, or a number where there is more than one.
func (c *Commands) aboutAdvancements(src *Source, answer string, list []key.Key, criterion string, targets []Player) (string, []any) {
	subject, args := ".many", []any{len(list)}
	if len(list) == 1 {
		title, _ := c.env.Advancements.Title(list[0])
		subject, args = ".one", []any{title}
	}
	if criterion != "" {
		subject, args = ".criterion", slices.Insert(args, 0, any(criterion))
	}
	if len(targets) == 1 {
		return answer + subject + ".to.one", append(args, c.nameFor(src, targets[0].Body()))
	}
	return answer + subject + ".to.many", append(args, len(targets))
}
