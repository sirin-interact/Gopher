package cmds

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/scoreboard"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// teamNameOf returns nothing for an entity without a team.
func (c *Commands) teamNameOf(e *entity.Entity) string {
	if c.env.Scoreboard == nil {
		return ""
	}
	if t := c.board().TeamOf(c.ownerName(e)); t != nil {
		return t.Name
	}
	return ""
}

func (c *Commands) team(line *command.Context) (*scoreboard.Team, error) {
	name := command.Value[string](line, "team")
	t := c.board().Team(name)
	if t == nil {
		return nil, command.Fail("team.notFound", name)
	}
	return t, nil
}

func teamLabel(t *scoreboard.Team) text.Text {
	label := bracketed(t.Title, t.Name)
	if t.Color != scoreboard.Colorless {
		label.Put("color", scoreboard.Colors[t.Color])
	}
	return text.Text{Value: label}
}

func (c *Commands) addTeams() {
	if c.env.Scoreboard == nil {
		return
	}
	teams := func() *command.Node {
		return command.Arg("team", command.Team(func() (names []string) {
			for _, t := range c.board().Teams() {
				names = append(names, t.Name)
			}
			return names
		}))
	}
	members := func(run command.Run) *command.Node {
		return command.Arg("members", command.ScoreHolders(c.env.Data)).Do(run)
	}
	affix := func(word string, field func(*scoreboard.Team) *text.Text) *command.Node {
		return command.Word(word).Then(command.Arg(word, command.Component()).Do(c.do(func(src *Source, line *command.Context) (int, error) {
			t, err := c.team(line)
			if err != nil {
				return 0, err
			}
			v := command.Value[text.Text](line, word)
			*field(t) = v
			c.board().ChangedTeam(t)
			c.report(src, "commands.team.option."+word+".success", v)
			return 1, nil
		})))
	}
	add, join := c.do(c.addTeam), c.do(c.join)
	old := c.id("minecraft:command_argument_type", "minecraft:team_color") == registry.None
	color := command.Word("color").Then(command.Arg("value", command.TeamColor(old)).Do(c.onTeam(c.colorTeam)))
	if !old {
		color.Then(command.Word(command.NoColor).Do(c.onTeam(c.colorTeam)))
	}
	c.add(builtin("team", command.Gamemaster).Then(
		command.Word("list").Do(c.do(c.listTeams)).Then(teams().Do(c.do(c.listMembers))),
		command.Word("add").Then(command.Arg("team", command.Name()).Do(add).Then(command.Arg("displayName", command.Component()).Do(add))),
		command.Word("remove").Then(teams().Do(c.do(c.removeTeam))),
		command.Word("empty").Then(teams().Do(c.do(c.emptyTeam))),
		command.Word("join").Then(teams().Do(join).Then(members(join))),
		command.Word("leave").Then(members(c.do(c.leave))),
		command.Word("modify").Then(teams().Then(
			command.Word("displayName").Then(command.Arg("displayName", command.Component()).Do(c.onTeam(c.nameTeam))),
			color,
			c.teamSwitch("friendlyFire", "commands.team.option.friendlyfire", func(t *scoreboard.Team) *bool { return &t.FriendlyFire }),
			c.teamSwitch("seeFriendlyInvisibles", "commands.team.option.seeFriendlyInvisibles", func(t *scoreboard.Team) *bool { return &t.SeeInvisible }),
			c.teamRelation("nametagVisibility", "team.visibility.", scoreboard.Words(), func(t *scoreboard.Team) *scoreboard.Relation { return &t.Tags }),
			c.teamRelation("deathMessageVisibility", "team.visibility.", scoreboard.Words(), func(t *scoreboard.Team) *scoreboard.Relation { return &t.Deaths }),
			c.teamRelation("collisionRule", "team.collision.", scoreboard.CollisionWords(), func(t *scoreboard.Team) *scoreboard.Relation { return &t.Collision }),
			affix("prefix", func(t *scoreboard.Team) *text.Text { return &t.Prefix }),
			affix("suffix", func(t *scoreboard.Team) *text.Text { return &t.Suffix })))))
}

func (c *Commands) onTeam(run func(*Source, *command.Context, *scoreboard.Team) error) command.Run {
	return c.do(func(src *Source, line *command.Context) (int, error) {
		t, err := c.team(line)
		if err != nil {
			return 0, err
		}
		return 0, run(src, line, t)
	})
}

func (c *Commands) teamSwitch(word, key string, field func(*scoreboard.Team) *bool) *command.Node {
	return command.Word(word).Then(command.Arg("allowed", command.Bool()).Do(c.onTeam(func(src *Source, line *command.Context, t *scoreboard.Team) error {
		on, now := command.Value[bool](line, "allowed"), field(t)
		if on == *now {
			if on {
				return command.Fail(key + ".alreadyEnabled")
			}
			return command.Fail(key + ".alreadyDisabled")
		}
		*now = on
		c.board().ChangedTeam(t)
		if on {
			c.report(src, key+".enabled", teamLabel(t))
		} else {
			c.report(src, key+".disabled", teamLabel(t))
		}
		return nil
	})))
}

func (c *Commands) teamRelation(word, names string, values []string, field func(*scoreboard.Team) *scoreboard.Relation) *command.Node {
	n, key := command.Word(word), "commands.team.option."+word
	for i, value := range values {
		n.Then(command.Word(value).Do(c.onTeam(func(src *Source, _ *command.Context, t *scoreboard.Team) error {
			now := field(t)
			if *now == scoreboard.Relation(i) {
				return command.Fail(key + ".unchanged")
			}
			*now = scoreboard.Relation(i)
			c.board().ChangedTeam(t)
			c.report(src, key+".success", teamLabel(t), command.Translate(names+value))
			return nil
		})))
	}
	return n
}

func (c *Commands) nameTeam(src *Source, line *command.Context, t *scoreboard.Team) error {
	title := command.Value[text.Text](line, "displayName")
	if sameText(t.Title, title) {
		return command.Fail("commands.team.option.name.unchanged")
	}
	t.Title = title
	c.board().ChangedTeam(t)
	c.report(src, "commands.team.option.name.success", teamLabel(t))
	return nil
}

func (c *Commands) colorTeam(src *Source, line *command.Context, t *scoreboard.Team) error {
	color := scoreboard.Colorless
	if v, ok := command.Optional[uint8](line, "value"); ok && int(v) < len(scoreboard.Colors) {
		color = int8(v)
	}
	if t.Color == color {
		return command.Fail("commands.team.option.color.unchanged")
	}
	t.Color = color
	c.board().ChangedTeam(t)
	switch {
	case color != scoreboard.Colorless:
		c.report(src, "commands.team.option.color.success", teamLabel(t), scoreboard.Colors[color])
	case c.env.Lang.Has("commands.team.option.color.clear.success"):
		c.report(src, "commands.team.option.color.clear.success", teamLabel(t))
	default:
		c.report(src, "commands.team.option.color.success", teamLabel(t), command.NoColor)
	}
	return nil
}

func (c *Commands) listTeams(src *Source, _ *command.Context) (int, error) {
	list := scattered(c.board().Teams(), func(t *scoreboard.Team) string { return t.Name })
	slices.Reverse(list)
	if len(list) == 0 {
		c.answer(src, "commands.team.list.teams.empty")
		return 0, nil
	}
	c.answer(src, "commands.team.list.teams.success", len(list), listed(c, list, teamLabel))
	return len(list), nil
}

func (c *Commands) listMembers(src *Source, line *command.Context) (int, error) {
	t, err := c.team(line)
	if err != nil {
		return 0, err
	}
	names := slices.Sorted(slices.Values(t.Members()))
	if len(names) == 0 {
		c.answer(src, "commands.team.list.members.empty", teamLabel(t))
		return 0, nil
	}
	c.answer(src, "commands.team.list.members.success", teamLabel(t), len(names), listed(c, names, func(name string) text.Text { return styled(text.Plain(name), "green", false) }))
	return len(names), nil
}

func (c *Commands) addTeam(src *Source, line *command.Context) (int, error) {
	t := c.board().AddTeam(command.Value[string](line, "team"))
	if t == nil {
		return 0, command.Fail("commands.team.add.duplicate")
	}
	if title, ok := command.Optional[text.Text](line, "displayName"); ok {
		t.Title = title
		c.board().ChangedTeam(t)
	}
	c.report(src, "commands.team.add.success", teamLabel(t))
	return len(c.board().Teams()), nil
}

func (c *Commands) removeTeam(src *Source, line *command.Context) (int, error) {
	t, err := c.team(line)
	if err != nil {
		return 0, err
	}
	c.board().RemoveTeam(t)
	c.report(src, "commands.team.remove.success", teamLabel(t))
	return len(c.board().Teams()), nil
}

func (c *Commands) emptyTeam(src *Source, line *command.Context) (int, error) {
	t, err := c.team(line)
	if err != nil {
		return 0, err
	}
	n := c.board().Leave(t, append([]string(nil), t.Members()...))
	if n == 0 {
		return 0, command.Fail("commands.team.empty.unchanged")
	}
	c.report(src, "commands.team.empty.success", n, teamLabel(t))
	return n, nil
}

// members are the owners in the argument, or the source itself.
func (c *Commands) members(src *Source, line *command.Context) ([]owner, error) {
	if _, ok := command.Optional[command.Owners](line, "members"); ok {
		return c.owners(src, line, "members", c.everybody)
	}
	if src.Body == nil {
		return nil, command.Fail("permissions.requires.entity")
	}
	return []owner{c.ownerOf(src.Body)}, nil
}

func namesOf(list []owner) []string {
	names := make([]string, len(list))
	for i, who := range list {
		names[i] = who.name
	}
	return names
}

// aboutMembers is aboutOwners after a change of their teams, which are part of their names.
func (c *Commands) aboutMembers(key string, list []owner) (string, any) {
	if len(list) == 1 && list[0].body != nil {
		list[0].shown = c.ownerShown(list[0].body)
	}
	return aboutOwners(key, list)
}

func (c *Commands) join(src *Source, line *command.Context) (int, error) {
	t, err := c.team(line)
	if err != nil {
		return 0, err
	}
	list, err := c.members(src, line)
	if err != nil {
		return 0, err
	}
	c.board().Join(t, namesOf(list))
	key, who := c.aboutMembers("commands.team.join.success", list)
	c.report(src, key, who, teamLabel(t))
	return len(list), nil
}

func (c *Commands) leave(src *Source, line *command.Context) (int, error) {
	list, err := c.members(src, line)
	if err != nil {
		return 0, err
	}
	var gone []owner
	for _, who := range list {
		if t := c.board().TeamOf(who.name); t != nil {
			c.board().Leave(t, []string{who.name})
			gone = append(gone, who)
		}
	}
	if c.env.Data.Version.Protocol >= changedRecipes {
		list = gone
	}
	key, who := c.aboutMembers("commands.team.leave.success", list)
	c.report(src, key, who)
	return len(list), nil
}
