package cmds

import (
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/play/boards"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/scoreboard"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// owner is somebody with scores or in a team, who need not be in the game.
type owner struct {
	name string
	body *entity.Entity // nil for a name alone
}

// ownerName is how boards call an entity.
func (c *Commands) ownerName(e *entity.Entity) string {
	if p, ok := c.env.Players.Of(e); ok {
		return p.Login()
	}
	return e.UUID.String()
}

func (c *Commands) ownerOf(e *entity.Entity) owner { return owner{c.ownerName(e), e} }

// shown is how messages to src call an owner.
func (c *Commands) shown(src *Source, who owner) text.Text {
	if who.body == nil {
		return text.Plain(who.name)
	}
	return labelFor(c, src, c.ownerShown, who.body)
}

// ownerShown is the name of an entity that shows under the mouse how boards call it.
func (c *Commands) ownerShown(e *entity.Entity) text.Text {
	return text.Text{Value: wrap(c.nameOf(e)).Put("hover_event", nbt.NewCompound().Put("action", "show_text").Put("value", c.ownerName(e)))}
}

// whom resolves the argument name to entities, or to the names of those who are not in the game. everybody is what a star stands for.
func (c *Commands) whom(src *Source, line *command.Context, name string, everybody func() []string) (found []*entity.Entity, names []string, err error) {
	wanted := command.Value[command.Owners](line, name)
	switch {
	case wanted.Who != nil:
		if found = c.search(src, wanted.Who).run(src); len(found) == 0 {
			return nil, nil, command.Fail("argument.entity.notfound.entity")
		}
	case wanted.All:
		if names = everybody(); len(names) == 0 {
			return nil, nil, command.Fail("argument.scoreHolder.empty")
		}
	default:
		if e := c.entityNamed(wanted.Name); e != nil {
			return []*entity.Entity{e}, nil, nil
		}
		names = []string{wanted.Name}
	}
	return found, names, nil
}

// entityNamed finds a player by the login or any entity by its UUID.
func (c *Commands) entityNamed(name string) *entity.Entity {
	for _, p := range c.env.Players.Online() {
		if strings.EqualFold(p.Login(), name) {
			return p.Body()
		}
	}
	if id, ok := command.ParseUUID(name); ok {
		for _, l := range c.env.Levels() {
			if e := l.Ents.ByUUID(id); e != nil {
				return e
			}
		}
	}
	return nil
}

func (c *Commands) owners(src *Source, line *command.Context, name string, everybody func() []string) ([]owner, error) {
	found, names, err := c.whom(src, line, name, everybody)
	list := make([]owner, 0, len(found)+len(names))
	for _, e := range found {
		list = append(list, c.ownerOf(e))
	}
	for _, name := range names {
		list = append(list, owner{name: name})
	}
	return list, err
}

// ownerNames is owners when only the board matters.
func (c *Commands) ownerNames(src *Source, line *command.Context, name string, everybody func() []string) ([]string, error) {
	found, names, err := c.whom(src, line, name, everybody)
	for _, e := range found {
		names = append(names, c.ownerName(e))
	}
	return names, err
}

func (c *Commands) board() *boards.Board { return c.env.Scoreboard.Main() }

func nobody() []string { return nil }

// everybody returns who has a score. That is work, because the board goes through all of them.
func (c *Commands) everybody() []string {
	names := c.board().Owners()
	if !c.work(len(names)) {
		return nil
	}
	return names
}

// targets are the owners in the argument of most commands, where a star means everybody with a score.
func (c *Commands) targets(src *Source, line *command.Context) ([]owner, error) {
	return c.owners(src, line, "targets", c.everybody)
}

// aboutOwners picks the message for one owner or for several of them, and what it says about them.
func (c *Commands) aboutOwners(src *Source, key string, list []owner) (string, any) {
	if len(list) == 1 {
		return key + ".single", c.shown(src, list[0])
	}
	return key + ".multiple", len(list)
}

func (c *Commands) objective(line *command.Context, name string) (*scoreboard.Objective, error) {
	wanted := command.Value[string](line, name)
	o := c.board().Objective(wanted)
	if o == nil {
		return nil, command.Fail("arguments.objective.notFound", wanted)
	}
	return o, nil
}

// writable is an objective whose scores commands may set.
func (c *Commands) writable(line *command.Context, name string) (*scoreboard.Objective, error) {
	o, err := c.objective(line, name)
	if err == nil && o.Criterion.Fixed() {
		return nil, command.Fail("arguments.objective.readonly", o.Name)
	}
	return o, err
}

// bracketed is a title in brackets that shows the name under the mouse.
func bracketed(title text.Text, name string) *nbt.Compound {
	hover := nbt.NewCompound().Put("action", "show_text").Put("value", name)
	return wrap(command.Translate("chat.square_brackets", text.Text{Value: wrap(title).Put("hover_event", hover)}))
}

func objectiveLabel(o *scoreboard.Objective) text.Text {
	return text.Text{Value: bracketed(o.Title, o.Name)}
}

// objectiveFor is objectiveLabel for what is told to src.
func (c *Commands) objectiveFor(src *Source, o *scoreboard.Objective) text.Text {
	return labelFor(c, src, objectiveLabel, o)
}

const listEffort = 2 // for each entry of a list, which is made also when nobody reads it

func listed[T any](c *Commands, list []T, show func(T) text.Text) text.Text {
	c.work(listEffort * len(list))
	names := make([]text.Text, len(list))
	for i, v := range list {
		names[i] = show(v)
	}
	return joined(names)
}

func (c *Commands) objectiveNames(fits func(*scoreboard.Objective) bool) (list []string) {
	for _, o := range c.board().Objectives() {
		if fits(o) {
			list = append(list, o.Name)
		}
	}
	return list
}

func (c *Commands) objectiveArg(name string) *command.Node {
	return command.Arg(name, command.Objective(func() []string { return c.objectiveNames(func(*scoreboard.Objective) bool { return true }) }))
}

func (c *Commands) addScoreboard() {
	if c.env.Scoreboard == nil {
		return
	}
	d, objective := c.env.Data, c.objectiveArg
	triggers := func(hints *command.Completion) {
		hints.Words(c.objectiveNames(func(o *scoreboard.Objective) bool { return o.Criterion.Name == scoreboard.Trigger })...)
	}
	targets := func(next *command.Node) *command.Node {
		return command.Arg("targets", command.ScoreHolders(d)).Then(next)
	}
	list, listOf := c.do(c.listOwners), c.do(c.listScores)
	reset := c.do(c.resetScores)
	set := func(change func(old, amount int32) int32, key string, least ...int32) *command.Node {
		return targets(objective("objective").Then(command.Arg("score", command.Int(least...)).Do(c.do(c.setScores(change, key)))))
	}
	// format takes the look of numbers behind a node.
	format := func(n *command.Node, run command.Run) *command.Node {
		return n.Do(run).Then(
			command.Word("blank").Do(run),
			command.Word("fixed").Then(command.Arg("contents", command.Component()).Do(run)),
			command.Word("styled").Then(command.Arg("style", command.Style()).Do(run)))
	}
	c.add(builtin("scoreboard", command.Gamemaster).Then(
		command.Word("objectives").Then(
			command.Word("list").Do(c.do(c.listObjectives)),
			command.Word("add").Then(command.Arg("objective", command.Name()).Then(
				command.Arg("criteria", command.Criterion(d)).Do(c.do(c.addObjective)).Then(
					command.Arg("displayName", command.Component()).Do(c.do(c.addObjective))))),
			command.Word("modify").Then(objective("objective").Then(
				command.Word("displayname").Then(command.Arg("displayName", command.Component()).Do(c.do(c.retitle))),
				command.Word("rendertype").Then(
					command.Word("integer").Do(c.do(c.setHearts(false))), command.Word("hearts").Do(c.do(c.setHearts(true)))),
				command.Word("displayautoupdate").Then(command.Arg("value", command.Bool()).Do(c.do(c.setUpdates))),
				format(command.Word("numberformat"), c.do(c.formatObjective)))),
			command.Word("remove").Then(objective("objective").Do(c.do(c.removeObjective))),
			command.Word("setdisplay").Then(command.Arg("slot", command.DisplaySlot()).Do(c.do(c.display)).Then(
				objective("objective").Do(c.do(c.display))))),
		command.Word("players").Then(
			command.Word("list").Do(list).Then(command.Arg("target", command.ScoreHolder(d)).Do(listOf)),
			command.Word("get").Then(command.Arg("target", command.ScoreHolder(d)).Then(objective("objective").Do(c.do(c.getScore)))),
			command.Word("set").Then(set(func(_, amount int32) int32 { return amount }, "")),
			command.Word("add").Then(set(func(old, amount int32) int32 { return old + amount }, "commands.scoreboard.players.add.success", 0)),
			command.Word("remove").Then(set(func(old, amount int32) int32 { return old - amount }, "commands.scoreboard.players.remove.success", 0)),
			command.Word("reset").Then(command.Arg("targets", command.ScoreHolders(d)).Do(reset).Then(objective("objective").Do(reset))),
			command.Word("enable").Then(targets(objective("objective").Hint(triggers).Do(c.do(c.enable)))),
			command.Word("display").Then(
				command.Word("name").Then(targets(objective("objective").Do(c.do(c.nameScores)).Then(
					command.Arg("name", command.Component()).Do(c.do(c.nameScores))))),
				command.Word("numberformat").Then(targets(format(objective("objective"), c.do(c.formatScores))))),
			command.Word("operation").Then(targets(objective("targetObjective").Then(
				command.Arg("operation", command.Operation()).Then(command.Arg("source", command.ScoreHolders(d)).Then(
					objective("sourceObjective").Do(c.do(c.calculate))))))))))

	trigger := c.do(c.trigger)
	c.add(builtin("trigger", command.Everyone).Then(objective("objective").Hint(triggers).Do(trigger).Then(
		command.Word("add").Then(command.Arg("value", command.Int()).Do(trigger)),
		command.Word("set").Then(command.Arg("value", command.Int()).Do(trigger)))))
}

func (c *Commands) listObjectives(src *Source, _ *command.Context) (int, error) {
	list := scattered(c.board().Objectives(), func(o *scoreboard.Objective) string { return o.Name })
	slices.Reverse(list)
	if len(list) == 0 {
		c.answer(src, "commands.scoreboard.objectives.list.empty")
		return 0, nil
	}
	c.answer(src, "commands.scoreboard.objectives.list.success", len(list), listed(c, list, objectiveLabel))
	return len(list), nil
}

func (c *Commands) addObjective(src *Source, line *command.Context) (int, error) {
	name, criterion := command.Value[string](line, "objective"), command.Value[scoreboard.Criterion](line, "criteria")
	title, ok := command.Optional[text.Text](line, "displayName")
	if !ok {
		title = text.Plain(name)
	}
	o := c.board().Add(scoreboard.Objective{Name: name, Criterion: criterion, Title: title, Hearts: criterion.Hearts()})
	if o == nil {
		return 0, command.Fail("commands.scoreboard.objectives.add.duplicate")
	}
	c.report(src, "commands.scoreboard.objectives.add.success", objectiveLabel(o))
	return len(c.board().Objectives()), nil
}

func (c *Commands) removeObjective(src *Source, line *command.Context) (int, error) {
	o, err := c.objective(line, "objective")
	if err != nil {
		return 0, err
	}
	c.board().Remove(o)
	c.report(src, "commands.scoreboard.objectives.remove.success", objectiveLabel(o))
	return len(c.board().Objectives()), nil
}

func (c *Commands) display(src *Source, line *command.Context) (int, error) {
	slot := scoreboard.Slot(command.Value[uint8](line, "slot"))
	if _, ok := command.Optional[string](line, "objective"); !ok {
		if c.board().In(slot) == nil {
			return 0, command.Fail("commands.scoreboard.objectives.display.alreadyEmpty")
		}
		c.board().Show(slot, nil)
		c.report(src, "commands.scoreboard.objectives.display.cleared", slot.String())
		return 0, nil
	}
	o, err := c.objective(line, "objective")
	if err != nil {
		return 0, err
	}
	if c.board().In(slot) == o {
		return 0, command.Fail("commands.scoreboard.objectives.display.alreadySet")
	}
	c.board().Show(slot, o)
	c.report(src, "commands.scoreboard.objectives.display.set", slot.String(), text.Text{Value: wrap(o.Title)})
	return 0, nil
}

func (c *Commands) retitle(src *Source, line *command.Context) (int, error) {
	o, err := c.objective(line, "objective")
	if err != nil {
		return 0, err
	}
	title := command.Value[text.Text](line, "displayName")
	if nbt.Equal(o.Title.Value, title.Value) {
		return 0, nil
	}
	o.Title = title
	c.board().Changed(o)
	c.report(src, "commands.scoreboard.objectives.modify.displayname", o.Name, objectiveLabel(o))
	return 0, nil
}

func (c *Commands) setHearts(on bool) func(*Source, *command.Context) (int, error) {
	return func(src *Source, line *command.Context) (int, error) {
		o, err := c.objective(line, "objective")
		if err != nil || o.Hearts == on {
			return 0, err
		}
		o.Hearts = on
		c.board().Changed(o)
		c.report(src, "commands.scoreboard.objectives.modify.rendertype", objectiveLabel(o))
		return 0, nil
	}
}

func (c *Commands) setUpdates(src *Source, line *command.Context) (int, error) {
	o, err := c.objective(line, "objective")
	on := command.Value[bool](line, "value")
	if err != nil || o.Updates == on {
		return 0, err
	}
	key := "commands.scoreboard.objectives.modify.displayAutoUpdate.disable"
	if o.Updates = on; on {
		key = "commands.scoreboard.objectives.modify.displayAutoUpdate.enable"
	}
	c.board().Changed(o)
	c.report(src, key, o.Name, objectiveLabel(o))
	return 0, nil
}

// formatIn is the look of numbers at the end of a line, nil for the usual one.
func formatIn(line *command.Context) *nbt.Compound {
	if contents, ok := command.Optional[text.Text](line, "contents"); ok {
		return nbt.NewCompound().Put("type", "minecraft:fixed").Put("value", contents.Value)
	}
	if look, ok := command.Optional[*nbt.Compound](line, "style"); ok {
		return look.Clone().Put("type", "minecraft:styled")
	}
	if line.Has("blank") {
		return nbt.NewCompound().Put("type", "minecraft:blank")
	}
	return nil
}

func (c *Commands) formatObjective(src *Source, line *command.Context) (int, error) {
	o, err := c.objective(line, "objective")
	if err != nil {
		return 0, err
	}
	key := "commands.scoreboard.objectives.modify.objectiveFormat.set"
	if o.Format = formatIn(line); o.Format == nil {
		key = "commands.scoreboard.objectives.modify.objectiveFormat.clear"
	}
	c.board().Changed(o)
	c.report(src, key, o.Name)
	return 0, nil
}

func (c *Commands) listOwners(src *Source, _ *command.Context) (int, error) {
	names := c.everybody()
	if len(names) == 0 {
		c.answer(src, "commands.scoreboard.players.list.empty")
		return 0, nil
	}
	c.answer(src, "commands.scoreboard.players.list.success", len(names), listed(c, scattered(names, func(name string) string { return name }), text.Plain))
	return len(names), nil
}

func (c *Commands) listScores(src *Source, line *command.Context) (int, error) {
	who, err := c.owners(src, line, "target", nobody)
	if err != nil {
		return 0, err
	}
	var having []*scoreboard.Objective
	for _, o := range c.board().Objectives() {
		if o.Score(who[0].name) != nil {
			having = append(having, o)
		}
	}
	if len(having) == 0 {
		c.answer(src, "commands.scoreboard.players.list.entity.empty", c.shown(src, who[0]))
		return 0, nil
	}
	c.work(listEffort * len(having))
	c.answer(src, "commands.scoreboard.players.list.entity.success", c.shown(src, who[0]), len(having))
	for _, o := range having {
		c.answer(src, "commands.scoreboard.players.list.entity.entry", c.objectiveFor(src, o), o.Score(who[0].name).Value)
	}
	return len(having), nil
}

func (c *Commands) getScore(src *Source, line *command.Context) (int, error) {
	who, err := c.owners(src, line, "target", nobody)
	if err != nil {
		return 0, err
	}
	o, err := c.objective(line, "objective")
	if err != nil {
		return 0, err
	}
	s := o.Score(who[0].name)
	if s == nil {
		return 0, command.Fail("commands.scoreboard.players.get.null", o.Name, c.shown(src, who[0]))
	}
	c.answer(src, "commands.scoreboard.players.get.success", c.shown(src, who[0]), s.Value, c.objectiveFor(src, o))
	return int(s.Value), nil
}

func valueOf(o *scoreboard.Objective, name string) int32 {
	if s := o.Score(name); s != nil {
		return s.Value
	}
	return 0
}

// setScores changes the scores of the targets. Without a key the message is that of new scores.
func (c *Commands) setScores(change func(old, amount int32) int32, key string) func(*Source, *command.Context) (int, error) {
	return func(src *Source, line *command.Context) (int, error) {
		list, err := c.targets(src, line)
		if err != nil {
			return 0, err
		}
		o, err := c.writable(line, "objective")
		if err != nil {
			return 0, err
		}
		amount, sum := command.Value[int32](line, "score"), 0
		for _, who := range list {
			now := change(valueOf(o, who.name), amount)
			c.board().Put(o, who.name, now)
			sum += int(now)
		}
		if key == "" {
			if amount == 0 && c.env.Data.Version.Protocol >= changedRecipes {
				list = nil // the game names nobody when the result is 0
			}
			set, who := c.aboutOwners(src, "commands.scoreboard.players.set.success", list)
			c.report(src, set, c.objectiveFor(src, o), who, amount)
			return sum, nil
		}
		changed, who := c.aboutOwners(src, key, list)
		args := []any{amount, c.objectiveFor(src, o), who}
		if len(list) == 1 {
			args = append(args, sum)
		}
		c.report(src, changed, args...)
		return sum, nil
	}
}

func (c *Commands) resetScores(src *Source, line *command.Context) (int, error) {
	list, err := c.targets(src, line)
	if err != nil {
		return 0, err
	}
	if _, ok := command.Optional[string](line, "objective"); !ok {
		for _, who := range list {
			c.board().Reset(nil, who.name)
		}
		key, who := c.aboutOwners(src, "commands.scoreboard.players.reset.all", list)
		c.report(src, key, who)
		return len(list), nil
	}
	o, err := c.objective(line, "objective")
	if err != nil {
		return 0, err
	}
	for _, who := range list {
		c.board().Reset(o, who.name)
	}
	key, who := c.aboutOwners(src, "commands.scoreboard.players.reset.specific", list)
	c.report(src, key, c.objectiveFor(src, o), who)
	return len(list), nil
}

// editScore replaces a score with a changed copy. A score that is not there begins at 0.
func (c *Commands) editScore(o *scoreboard.Objective, name string, how func(*scoreboard.Score)) {
	var s scoreboard.Score
	if old := o.Score(name); old != nil {
		s = *old
	}
	how(&s)
	c.board().SetScore(o, name, s)
}

func (c *Commands) enable(src *Source, line *command.Context) (int, error) {
	list, err := c.targets(src, line)
	if err != nil {
		return 0, err
	}
	o, err := c.objective(line, "objective")
	if err != nil {
		return 0, err
	}
	if o.Criterion.Name != scoreboard.Trigger {
		return 0, command.Fail("commands.scoreboard.players.enable.invalid")
	}
	var changed []owner
	for _, who := range list {
		if s := o.Score(who.name); s == nil || !s.Open {
			c.editScore(o, who.name, func(s *scoreboard.Score) { s.Open = true })
			changed = append(changed, who)
		}
	}
	if len(changed) == 0 {
		return 0, command.Fail("commands.scoreboard.players.enable.failed")
	}
	if c.env.Data.Version.Protocol >= changedRecipes {
		list = changed
	}
	key, who := c.aboutOwners(src, "commands.scoreboard.players.enable.success", list)
	c.report(src, key, c.objectiveFor(src, o), who)
	return len(changed), nil
}

func (c *Commands) nameScores(src *Source, line *command.Context) (int, error) {
	list, err := c.targets(src, line)
	if err != nil {
		return 0, err
	}
	o, err := c.objective(line, "objective")
	if err != nil {
		return 0, err
	}
	name, given := command.Optional[text.Text](line, "name")
	var shown *text.Text
	if given {
		shown = &name
	}
	for _, who := range list {
		c.editScore(o, who.name, func(s *scoreboard.Score) { s.Shown = shown })
	}
	if !given {
		key, who := c.aboutOwners(src, "commands.scoreboard.players.display.name.clear.success", list)
		c.report(src, key, who, c.objectiveFor(src, o))
		return len(list), nil
	}
	key, who := c.aboutOwners(src, "commands.scoreboard.players.display.name.set.success", list)
	c.report(src, key, name, who, c.objectiveFor(src, o))
	return len(list), nil
}

func (c *Commands) formatScores(src *Source, line *command.Context) (int, error) {
	list, err := c.targets(src, line)
	if err != nil {
		return 0, err
	}
	o, err := c.objective(line, "objective")
	if err != nil {
		return 0, err
	}
	look, key := formatIn(line), "commands.scoreboard.players.display.numberFormat.set.success"
	if look == nil {
		key = "commands.scoreboard.players.display.numberFormat.clear.success"
	}
	for _, who := range list {
		c.editScore(o, who.name, func(s *scoreboard.Score) { s.Format = look })
	}
	key, who := c.aboutOwners(src, key, list)
	c.report(src, key, who, c.objectiveFor(src, o))
	return len(list), nil
}

func (c *Commands) calculate(src *Source, line *command.Context) (int, error) {
	list, err := c.targets(src, line)
	if err != nil {
		return 0, err
	}
	o, err := c.writable(line, "targetObjective")
	if err != nil {
		return 0, err
	}
	sources, err := c.owners(src, line, "source", c.everybody)
	if err != nil {
		return 0, err
	}
	from, err := c.objective(line, "sourceObjective")
	if err != nil {
		return 0, err
	}
	if !c.work(len(list) * len(sources)) {
		return 0, errVoid
	}
	sign, sum := command.Value[string](line, "operation"), 0
	for _, who := range list {
		for _, other := range sources {
			if from.Score(other.name) == nil {
				c.board().Put(from, other.name, 0)
			}
			a, b := valueOf(o, who.name), valueOf(from, other.name)
			if sign == "><" {
				if from.Criterion.Fixed() {
					return 0, misread{command.Fail("command.failed")}
				}
				c.board().Put(from, other.name, a)
				c.board().Put(o, who.name, b)
				continue
			}
			result, ok := operate(sign, a, b)
			if !ok {
				return 0, command.Fail("arguments.operation.div0")
			}
			c.board().Put(o, who.name, result)
		}
		sum += int(valueOf(o, who.name))
	}
	if len(list) == 1 {
		c.report(src, "commands.scoreboard.players.operation.success.single", c.objectiveFor(src, o), c.shown(src, list[0]), sum)
	} else {
		c.report(src, "commands.scoreboard.players.operation.success.multiple", c.objectiveFor(src, o), len(list))
	}
	return sum, nil
}

// operate reports false for a division by zero, which rounds down otherwise.
func operate(sign string, a, b int32) (int32, bool) {
	switch sign {
	case "+=":
		return a + b, true
	case "-=":
		return a - b, true
	case "*=":
		return a * b, true
	case "<":
		return min(a, b), true
	case ">":
		return max(a, b), true
	case "/=", "%=":
		if b == 0 {
			return 0, false
		}
		quotient, rest := a/b, a%b
		if rest != 0 && (rest < 0) != (b < 0) {
			quotient, rest = quotient-1, rest+b
		}
		if sign == "/=" {
			return quotient, true
		}
		return rest, true
	}
	return b, true
}

// trigger lets players change their own score once it was enabled for them.
func (c *Commands) trigger(src *Source, line *command.Context) (int, error) {
	if src.Player == nil {
		return 0, command.Fail("permissions.requires.player")
	}
	o, err := c.objective(line, "objective")
	if err != nil {
		return 0, err
	}
	if o.Criterion.Name != scoreboard.Trigger {
		return 0, command.Fail("commands.trigger.failed.invalid")
	}
	name := src.Player.Login()
	s := o.Score(name)
	if s == nil || !s.Open {
		return 0, command.Fail("commands.trigger.failed.unprimed")
	}
	key, value, args := "commands.trigger.simple.success", s.Value+1, []any{c.objectiveFor(src, o)}
	if v, ok := command.Optional[int32](line, "value"); ok {
		key, value, args = "commands.trigger.set.success", v, append(args, v)
		if line.Has("add") {
			key, value = "commands.trigger.add.success", s.Value+v
		}
	}
	c.editScore(o, name, func(s *scoreboard.Score) { s.Value, s.Open = value, false })
	c.report(src, key, args...)
	return int(value), nil
}
