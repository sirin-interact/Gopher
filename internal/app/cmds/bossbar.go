package cmds

import (
	"crypto/rand"
	"encoding/binary"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// bossBar is a boss bar that a command has made.
type bossBar struct {
	name       key.Key
	id         [16]byte
	title      text.Text
	color      int
	style      int
	value, max int32
	hidden     bool
	viewers    []entity.UUID
	flags      uint8
	rest       *nbt.Compound // as it was saved
}

var (
	barColors = []string{"pink", "blue", "red", "green", "yellow", "purple", "white"}
	barStyles = []string{"progress", "notched_6", "notched_10", "notched_12", "notched_20"}
)

const (
	barAdd = iota
	barRemove
	barProgress
	barTitle
	barStyle

	plainBar = 6 // white
	fullBar  = 100
)

// barShelf keeps the bars of the server.
type barShelf struct {
	list          []*bossBar
	read, changed bool
}

const barsFile key.Key = "minecraft:custom_boss_events"

// bossBars reads the file when somebody needs it for the first time.
func (c *Commands) bossBars() *barShelf {
	d := &c.bars
	if d.read || c.env.Saved == nil {
		return d
	}
	d.read = true
	file, err := c.env.Saved(barsFile)
	if err != nil {
		c.env.Print("Boss bars are lost: " + err.Error())
		return d
	}
	for name, v := range file.All() {
		saved, ok := v.(*nbt.Compound)
		if !ok {
			continue
		}
		b := &bossBar{name: key.Key(name), color: plainBar, max: fullBar, rest: saved}
		_, _ = rand.Read(b.id[:])
		if title, ok := saved.Get("Name"); ok {
			b.title.Value = title
		}
		if n, ok := saved.Int32("Max"); ok {
			b.max = max(n, 1)
		}
		b.value, _ = saved.Int32("Value")
		visible, known := saved.Bool("Visible")
		b.hidden = known && !visible
		color, _ := saved.String("Color")
		style, _ := saved.String("Overlay")
		if i := slices.Index(barColors, color); i >= 0 {
			b.color = i
		}
		b.style = max(slices.Index(barStyles, style), 0)
		for _, flag := range barFlags {
			if on, _ := saved.Bool(flag.name); on {
				b.flags |= flag.bit
			}
		}
		players, _ := saved.List("Players")
		for i := range players.Len() {
			if id, ok := uuidOf(nbt.Unwrap(players.Items[i])); ok {
				b.viewers = append(b.viewers, id)
			}
		}
		d.list = append(d.list, b)
	}
	return d
}

// barFlags are what bars that no command has made can do besides.
var barFlags = [...]struct {
	name string
	bit  uint8
}{{"DarkenScreen", 1}, {"PlayBossMusic", 2}, {"CreateWorldFog", 4}}

func (d *barShelf) save() *nbt.Compound {
	file := nbt.NewCompound()
	for _, b := range d.list {
		saved := nbt.NewCompound()
		if b.rest != nil {
			saved = b.rest.Clone()
		}
		players := nbt.NewList(nbt.IntArray)
		for _, id := range b.viewers {
			players.Append(uuidTag(id))
		}
		file.Put(string(b.name), saved.Put("Name", b.title.Value).PutBool("Visible", !b.hidden).Put("Value", b.value).Put("Max", b.max).
			Put("Color", barColors[b.color]).Put("Overlay", barStyles[b.style]).Put("Players", players))
	}
	return file
}

func uuidOf(v any) (id entity.UUID, ok bool) {
	ints, ok := v.([]int32)
	if !ok || len(ints) != 4 {
		return id, false
	}
	for i, n := range ints {
		binary.BigEndian.PutUint32(id[4*i:], uint32(n))
	}
	return id, true
}

// barsOf lets execute store numbers in the bars.
type barsOf struct{ *Commands }

func (c barsOf) Names() []key.Key {
	names := make([]key.Key, len(c.bossBars().list))
	for i, b := range c.bossBars().list {
		names[i] = b.name
	}
	return names
}

func (c barsOf) SetBar(name key.Key, most bool, value int32) bool {
	i := slices.IndexFunc(c.bossBars().list, func(b *bossBar) bool { return b.name == name })
	if i < 0 {
		return false
	}
	if b := c.bossBars().list[i]; most {
		b.max = max(value, 1)
	} else {
		b.value = max(value, 0)
	}
	c.bossBars().changed = true
	c.tellViewers(c.bossBars().list[i], barProgress)
	return true
}

func (c *Commands) addBars() {
	if c.env.Display == nil {
		return
	}
	id := func() *command.Node {
		return command.Arg("id", command.Key()).Hint(func(q *command.Completion) {
			for _, b := range c.bossBars().list {
				q.Words(string(b.name))
			}
		})
	}
	set := func(name string, arguments ...*command.Node) *command.Node {
		return command.Word(name).Then(arguments...)
	}
	numbers := func(names []string, change func(*bossBar) *int, what string) []*command.Node {
		var nodes []*command.Node
		for i, name := range names {
			nodes = append(nodes, command.Word(name).Do(c.changeBar("set."+what, func(b *bossBar, _ *command.Context) (bool, []any) {
				v := change(b)
				same := *v == i
				*v = i
				return !same, nil
			})))
		}
		return nodes
	}
	color := func(b *bossBar) *int { return &b.color }
	style := func(b *bossBar) *int { return &b.style }
	amount := func(what string, field func(*bossBar) *int32, least int32) *command.Node {
		return set(what, command.Arg(what, command.Int(least)).Do(c.changeBar("set."+what, func(b *bossBar, line *command.Context) (bool, []any) {
			v, n := field(b), command.Value[int32](line, what)
			same := *v == n
			*v = n
			return !same, []any{n}
		})))
	}
	value := func(b *bossBar) *int32 { return &b.value }
	most := func(b *bossBar) *int32 { return &b.max }
	get := func(what string, answer func(*bossBar) (string, []any)) *command.Node {
		return command.Word(what).Do(c.do(func(src *Source, line *command.Context) (int, error) {
			b, err := c.barOf(line)
			if err != nil {
				return 0, err
			}
			key, args := answer(b)
			c.answer(src, "commands.bossbar.get."+key, append([]any{b.label()}, args...)...)
			return 1, nil
		}))
	}
	players := c.do(c.showBar)
	c.add(builtin("bossbar", command.Gamemaster).Then(
		command.Word("add").Then(command.Arg("id", command.Key()).Then(command.Arg("name", command.Component()).Do(c.do(c.newBar)))),
		command.Word("remove").Then(id().Do(c.do(c.dropBar))), command.Word("list").Do(c.do(c.listBars)),
		command.Word("set").Then(id().Then(
			set("name", command.Arg("name", command.Component()).Do(c.changeBar("set.name", func(b *bossBar, line *command.Context) (bool, []any) {
				b.title = command.Value[text.Text](line, "name")
				return true, nil
			}))),
			set("color", numbers(barColors, color, "color")...), set("style", numbers(barStyles, style, "style")...),
			amount("value", value, 0), amount("max", most, 1),
			set("visible", command.Arg("visible", command.Bool()).Do(c.do(c.hideBar))),
			command.Word("players").Do(players).Then(command.Arg("targets", command.Players(c.env.Data)).Do(players)))),
		command.Word("get").Then(id().Then(
			get("value", func(b *bossBar) (string, []any) { return "value", []any{b.value} }), get("max", func(b *bossBar) (string, []any) { return "max", []any{b.max} }),
			get("visible", func(b *bossBar) (string, []any) {
				if b.hidden {
					return "visible.hidden", nil
				}
				return "visible.visible", nil
			}),
			get("players", func(b *bossBar) (string, []any) {
				if seen := c.viewersOf(b); len(seen) > 0 {
					return "players.some", []any{len(seen), c.namesOf(seen)}
				}
				return "players.none", nil
			})))))
}

func (b *bossBar) label() text.Text { return command.Translate("chat.square_brackets", b.title) }

func (b *bossBar) message(op uint8) *out.BossBar {
	return &out.BossBar{ID: b.id, Op: op, Title: b.title, Value: min(float32(b.value)/float32(max(b.max, 1)), 1), Color: uint8(b.color), Style: uint8(b.style), Flags: b.flags}
}

func (c *Commands) barOf(line *command.Context) (*bossBar, error) {
	name := command.Value[key.Key](line, "id")
	if i := slices.IndexFunc(c.bossBars().list, func(b *bossBar) bool { return b.name == name }); i >= 0 {
		return c.bossBars().list[i], nil
	}
	return nil, command.Fail("commands.bossbar.unknown", name)
}

func (c *Commands) viewersOf(b *bossBar) (seen []Player) {
	for _, p := range c.env.Players.Online() {
		if slices.Contains(b.viewers, p.Body().UUID) {
			seen = append(seen, p)
		}
	}
	return seen
}

func (c *Commands) namesOf(players []Player) text.Text {
	names := make([]text.Text, len(players))
	for i, p := range players {
		names[i] = c.nameOf(p.Body())
	}
	return joined(names)
}

func (c *Commands) tellViewers(b *bossBar, op uint8) {
	if b.hidden && op != barRemove {
		return
	}
	for _, p := range c.viewersOf(b) {
		c.env.Display.Show(p, b.message(op))
	}
}

// Welcome shows a player who comes back the boss bars that it saw.
func (c *Commands) Welcome(p Player) {
	for _, b := range c.bossBars().list {
		if !b.hidden && slices.Contains(b.viewers, p.Body().UUID) {
			c.env.Display.Show(p, b.message(barAdd))
		}
	}
}

func (c *Commands) newBar(src *Source, line *command.Context) (int, error) {
	name := command.Value[key.Key](line, "id")
	if _, err := c.barOf(line); err == nil {
		return 0, command.Fail("commands.bossbar.create.failed", name)
	}
	b := &bossBar{name: name, title: c.resolved(src, command.Value[text.Text](line, "name")), color: plainBar, max: fullBar}
	_, _ = rand.Read(b.id[:])
	bars := c.bossBars()
	bars.list, bars.changed = append(bars.list, b), true
	c.report(src, "commands.bossbar.create.success", b.label())
	return len(bars.list), nil
}

func (c *Commands) dropBar(src *Source, line *command.Context) (int, error) {
	b, err := c.barOf(line)
	if err != nil {
		return 0, err
	}
	if !b.hidden {
		c.tellViewers(b, barRemove)
	}
	bars := c.bossBars()
	bars.list, bars.changed = slices.DeleteFunc(bars.list, func(o *bossBar) bool { return o == b }), true
	c.report(src, "commands.bossbar.remove.success", b.label())
	return len(bars.list), nil
}

func (c *Commands) listBars(src *Source, _ *command.Context) (int, error) {
	if len(c.bossBars().list) == 0 {
		c.answer(src, "commands.bossbar.list.bars.none")
		return 0, nil
	}
	names := make([]text.Text, len(c.bossBars().list))
	for i, b := range c.bossBars().list {
		names[i] = b.label()
	}
	c.answer(src, "commands.bossbar.list.bars.some", len(names), joined(names))
	return len(names), nil
}

// changeBar runs a change and tells everybody who sees the bar.
func (c *Commands) changeBar(about string, change func(*bossBar, *command.Context) (changed bool, told []any)) command.Run {
	op := map[string]uint8{"set.name": barTitle, "set.value": barProgress, "set.max": barProgress}
	return c.do(func(src *Source, line *command.Context) (int, error) {
		b, err := c.barOf(line)
		if err != nil {
			return 0, err
		}
		changed, told := change(b, line)
		if !changed {
			return 0, command.Fail("commands.bossbar." + about + ".unchanged")
		}
		c.bossBars().changed = true
		how, ok := op[about]
		if !ok {
			how = barStyle
		}
		c.tellViewers(b, how)
		c.report(src, "commands.bossbar."+about+".success", append([]any{b.label()}, told...)...)
		return 1, nil
	})
}

func (c *Commands) hideBar(src *Source, line *command.Context) (int, error) {
	b, err := c.barOf(line)
	if err != nil {
		return 0, err
	}
	hidden := !command.Value[bool](line, "visible")
	word := "visible"
	if hidden {
		word = "hidden"
	}
	if hidden == b.hidden {
		return 0, command.Fail("commands.bossbar.set.visibility.unchanged." + word)
	}
	c.bossBars().changed = true
	if b.hidden = hidden; hidden {
		c.tellViewers(b, barRemove)
	} else {
		c.tellViewers(b, barAdd)
	}
	c.report(src, "commands.bossbar.set.visible.success."+word, b.label())
	return 0, nil
}

func (c *Commands) showBar(src *Source, line *command.Context) (int, error) {
	b, err := c.barOf(line)
	if err != nil {
		return 0, err
	}
	var targets []Player
	if who, ok := command.Optional[*command.Selector](line, "targets"); ok {
		targets = c.selected(src, who)
	}
	var next []entity.UUID
	for _, p := range targets {
		next = append(next, p.Body().UUID)
	}
	before, changed := c.viewersOf(b), false
	for _, p := range before {
		if !slices.Contains(next, p.Body().UUID) {
			if changed = true; !b.hidden {
				c.env.Display.Show(p, b.message(barRemove))
			}
		}
	}
	for _, p := range targets {
		if !slices.Contains(b.viewers, p.Body().UUID) {
			if changed = true; !b.hidden {
				c.env.Display.Show(p, b.message(barAdd))
			}
		}
	}
	if !changed {
		return 0, command.Fail("commands.bossbar.set.players.unchanged")
	}
	c.bossBars().changed = true
	if b.viewers = next; len(targets) == 0 {
		c.report(src, "commands.bossbar.set.players.success.none", b.label())
		return 0, nil
	}
	c.report(src, "commands.bossbar.set.players.success.some", b.label(), len(targets), c.namesOf(targets))
	return len(targets), nil
}
