package cmds

import (
	"crypto/rand"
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
	progress   *float32 // of a plugin, which knows no numbers
	hidden     bool
	viewers    audience
	flags      uint8
	rest       *nbt.Compound // as it was saved
}

// audience is who sees a bar. There may be thousands, and plugins let them come one by one.
type audience struct {
	list []entity.UUID // in the order in which it is saved
	has  map[entity.UUID]bool
}

func audienceOf(ids []entity.UUID) audience {
	a := audience{ids, make(map[entity.UUID]bool, len(ids))}
	for _, id := range ids {
		a.has[id] = true
	}
	return a
}

var (
	barColors = []string{"pink", "blue", "red", "green", "yellow", "purple", "white"}
	barTints  = []string{"red", "blue", "dark_red", "green", "yellow", "dark_blue", "white"} // of their names in messages
	barStyles = []string{"progress", "notched_6", "notched_10", "notched_12", "notched_20"}
)

const (
	barAdd = iota
	barRemove
	barProgress
	barTitle
	barStyle
	barLight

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
		b := newBossBar(key.Key(name))
		b.rest = saved
		b.read(saved)
		b.viewers = audienceOf(uuidsIn(saved, "Players"))
		d.list = append(d.list, b)
	}
	return d
}

func newBossBar(name key.Key) *bossBar {
	b := &bossBar{name: name, color: plainBar, max: fullBar}
	_, _ = rand.Read(b.id[:])
	return b
}

// read takes over what the saved form of a bar has.
func (b *bossBar) read(saved *nbt.Compound) {
	if title, ok := saved.Get("Name"); ok {
		b.title.Value = title
	}
	if n, ok := saved.Int32("Max"); ok {
		b.max = n
	}
	if n, ok := saved.Int32("Value"); ok {
		b.value = n
	}
	if visible, ok := saved.Bool("Visible"); ok {
		b.hidden = !visible
	}
	color, _ := saved.String("Color")
	if i := slices.Index(barColors, color); i >= 0 {
		b.color = i
	}
	style, _ := saved.String("Overlay")
	if i := slices.Index(barStyles, style); i >= 0 {
		b.style = i
	}
	for _, flag := range barFlags {
		if on, ok := saved.Bool(flag.name); ok {
			if b.flags &^= flag.bit; on {
				b.flags |= flag.bit
			}
		}
	}
}

func uuidsIn(saved *nbt.Compound, name string) (ids []entity.UUID) {
	list, _ := saved.List(name)
	for i := range list.Len() {
		if id, ok := entity.ReadUUID(nbt.Unwrap(list.Items[i])); ok {
			ids = append(ids, id)
		}
	}
	return ids
}

// barFlags are what bars that no command has made can do besides.
var barFlags = [...]struct {
	name string
	bit  uint8
}{{"DarkenScreen", 1}, {"PlayBossMusic", 2}, {"CreateWorldFog", 4}}

func (d *barShelf) save() *nbt.Compound {
	file := nbt.NewCompound()
	for _, b := range d.list {
		file.Put(string(b.name), b.save())
	}
	return file
}

func (b *bossBar) save() *nbt.Compound {
	saved := nbt.NewCompound()
	if b.rest != nil {
		saved = b.rest.Clone()
	}
	players := nbt.NewList(nbt.IntArray)
	for _, id := range b.viewers.list {
		players.Append(entity.UUID(id).Ints())
	}
	saved.Put("Name", b.title.Value).PutBool("Visible", !b.hidden).Put("Value", b.value).Put("Max", b.max).
		Put("Color", barColors[b.color]).Put("Overlay", barStyles[b.style]).Put("Players", players)
	for _, flag := range barFlags {
		if on := b.flags&flag.bit != 0; on || saved.Has(flag.name) {
			saved.PutBool(flag.name, on)
		}
	}
	return saved
}

func (c *Commands) barNamed(name key.Key) *bossBar {
	if i := slices.IndexFunc(c.bossBars().list, func(b *bossBar) bool { return b.name == name }); i >= 0 {
		return c.bossBars().list[i]
	}
	return nil
}

// Bars lists the names of the boss bars that have one.
func (c *Commands) Bars() []key.Key { return barsOf{c}.Names() }

// Bar is what plugins learn about a bar: its saved form and how full it is. It is nil when there is none.
func (c *Commands) Bar(name key.Key) *nbt.Compound {
	b := c.barNamed(name)
	if b == nil {
		return nil
	}
	return b.save().Put(barFilled, b.filled())
}

// What changes of a plugin have besides the saved form.
const (
	barFilled = "Progress"
	barFresh  = "Fresh" // in place of any that has the name
	barCome   = "Come"  // more players
	barGo     = "Go"    // fewer players
)

// ChangeBar does what a plugin wants of a bar. It is false when there is none.
func (c *Commands) ChangeBar(name key.Key, change *nbt.Compound) bool {
	b := c.barNamed(name)
	if fresh, _ := change.Bool(barFresh); fresh {
		if b != nil {
			c.RemoveBar(name)
		}
		b = newBossBar(name)
		c.bars.list = append(c.bars.list, b)
	} else if b == nil {
		return false
	}
	c.bars.changed = true
	was := b.hidden
	b.read(change)
	if full, ok := change.Float64(barFilled); ok {
		progress := float32(min(max(full, 0), 1))
		b.progress, b.value = &progress, int32(full*float64(b.max))
	}
	switch {
	case b.hidden && !was:
		b.hidden = false
		c.tellViewers(b, barRemove)
		b.hidden = true
	case was && !b.hidden:
		c.tellViewers(b, barAdd)
	default:
		for op, names := range map[uint8][]string{
			barTitle: {"Name"}, barProgress: {barFilled}, barStyle: {"Color", "Overlay"}, barLight: {barFlags[0].name, barFlags[1].name, barFlags[2].name},
		} {
			if slices.ContainsFunc(names, change.Has) {
				c.tellViewers(b, op)
			}
		}
	}
	if slices.ContainsFunc([]string{"Players", barCome, barGo}, change.Has) {
		c.setViewers(b, b.viewers.after(change))
	}
	return true
}

// after is who sees a bar once a plugin has changed that.
func (a audience) after(change *nbt.Compound) audience {
	ids := a.list
	if change.Has("Players") {
		ids = uuidsIn(change, "Players")
	}
	left := audienceOf(uuidsIn(change, barGo))
	next := audienceOf(slices.DeleteFunc(slices.Clone(ids), func(id entity.UUID) bool { return left.has[id] }))
	for _, id := range uuidsIn(change, barCome) {
		if !next.has[id] {
			next.list, next.has[id] = append(next.list, id), true
		}
	}
	return next
}

// setViewers changes who sees a bar and tells them. It reports whether anybody comes or goes who is online.
func (c *Commands) setViewers(b *bossBar, next audience) (changed bool) {
	var come, gone []Player
	for _, p := range c.env.Players.Online() {
		id := p.Body().UUID
		switch was, is := b.viewers.has[id], next.has[id]; {
		case is && !was:
			come = append(come, p)
		case was && !is:
			gone = append(gone, p)
		}
	}
	b.viewers = next
	if !b.hidden {
		c.tellBar(come, b, barAdd)
		c.tellBar(gone, b, barRemove)
	}
	return len(come)+len(gone) > 0
}

func (c *Commands) tellBar(to []Player, b *bossBar, op uint8) {
	if len(to) > 0 {
		c.env.Display.ShowAll(to, b.message(op))
	}
}

// RemoveBar takes a bar away from everybody. It is false when there is none.
func (c *Commands) RemoveBar(name key.Key) bool {
	b := c.barNamed(name)
	if b == nil {
		return false
	}
	if !b.hidden {
		c.tellViewers(b, barRemove)
	}
	c.bars.list, c.bars.changed = slices.DeleteFunc(c.bars.list, func(o *bossBar) bool { return o == b }), true
	return true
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
	b := c.barNamed(name)
	if b == nil {
		return false
	}
	if most {
		c.fillBar(b, &b.max, value)
	} else {
		c.fillBar(b, &b.value, value)
	}
	return true
}

// fillBar changes one of the numbers of a bar. Those who see it hear of it only when it looks different then.
func (c *Commands) fillBar(b *bossBar, number *int32, value int32) {
	was := b.filled()
	*number, b.progress = value, nil
	c.bossBars().changed = true
	if b.filled() != was {
		c.tellViewers(b, barProgress)
	}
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
			nodes = append(nodes, command.Word(name).Do(c.changeBar("set."+what, barStyle, func(b *bossBar, _ *command.Context) bool {
				v := change(b)
				same := *v == i
				*v = i
				return !same
			})))
		}
		return nodes
	}
	color := func(b *bossBar) *int { return &b.color }
	style := func(b *bossBar) *int { return &b.style }
	amount := func(what string, field func(*bossBar) *int32, least int32) *command.Node {
		return set(what, command.Arg(what, command.Int(least)).Do(c.do(func(src *Source, line *command.Context) (int, error) {
			b, err := c.barOf(line)
			if err != nil {
				return 0, err
			}
			v, n := field(b), command.Value[int32](line, what)
			if *v == n {
				return 0, command.Fail("commands.bossbar.set." + what + ".unchanged")
			}
			c.fillBar(b, v, n)
			c.report(src, "commands.bossbar.set."+what+".success", labelFor(c, src, (*bossBar).label, b), n)
			return int(n), nil
		})))
	}
	value := func(b *bossBar) *int32 { return &b.value }
	most := func(b *bossBar) *int32 { return &b.max }
	get := func(what string, answer func(*bossBar) (result int, key string, args []any)) *command.Node {
		return command.Word(what).Do(c.do(func(src *Source, line *command.Context) (int, error) {
			b, err := c.barOf(line)
			if err != nil {
				return 0, err
			}
			result, key, args := answer(b)
			c.answer(src, "commands.bossbar.get."+key, append([]any{b.label()}, args...)...)
			return result, nil
		}))
	}
	players := c.do(c.showBar)
	c.add(builtin("bossbar", command.Gamemaster).Then(
		command.Word("add").Then(command.Arg("id", command.Key()).Then(command.Arg("name", command.Component()).Do(c.do(c.newBar)))),
		command.Word("remove").Then(id().Do(c.do(c.dropBar))), command.Word("list").Do(c.do(c.listBars)),
		command.Word("set").Then(id().Then(
			set("name", command.Arg("name", command.Component()).Do(c.changeBar("set.name", barTitle, func(b *bossBar, line *command.Context) bool {
				was := b.title
				b.title = command.Value[text.Text](line, "name")
				return !sameText(was, b.title)
			}))),
			set("color", numbers(barColors, color, "color")...), set("style", numbers(barStyles, style, "style")...),
			amount("value", value, 0), amount("max", most, 1),
			set("visible", command.Arg("visible", command.Bool()).Do(c.do(c.hideBar))),
			command.Word("players").Do(players).Then(command.Arg("targets", command.Players(c.env.Data)).Do(players)))),
		command.Word("get").Then(id().Then(
			get("value", func(b *bossBar) (int, string, []any) { return int(b.value), "value", []any{b.value} }),
			get("max", func(b *bossBar) (int, string, []any) { return int(b.max), "max", []any{b.max} }),
			get("visible", func(b *bossBar) (int, string, []any) {
				if b.hidden {
					return 0, "visible.hidden", nil
				}
				return 1, "visible.visible", nil
			}),
			get("players", func(b *bossBar) (int, string, []any) {
				if seen := c.viewersOf(b); len(seen) > 0 {
					return len(seen), "players.some", []any{len(seen), c.namesOf(seen)}
				}
				return 0, "players.none", nil
			})))))
}

func (b *bossBar) label() text.Text {
	hover := nbt.NewCompound().Put("action", "show_text").Put("value", string(b.name))
	label := wrap(command.Translate("chat.square_brackets", b.title)).Put("color", barTints[b.color])
	return text.Text{Value: label.Put("hover_event", hover).Put("insertion", string(b.name))}
}

func (b *bossBar) filled() float32 {
	if b.progress != nil {
		return *b.progress
	}
	full := float32(b.value) / float32(b.max)
	if b.value == 0 && b.max == 0 { // the game sends what is no number
		return 0
	}
	return min(max(full, 0), 1)
}

func (b *bossBar) message(op uint8) *out.BossBar {
	return &out.BossBar{ID: b.id, Op: op, Title: b.title, Value: b.filled(), Color: uint8(b.color), Style: uint8(b.style), Flags: b.flags}
}

func (c *Commands) barOf(line *command.Context) (*bossBar, error) {
	name := command.Value[key.Key](line, "id")
	if b := c.barNamed(name); b != nil {
		return b, nil
	}
	return nil, command.Fail("commands.bossbar.unknown", name)
}

func (c *Commands) viewersOf(b *bossBar) (seen []Player) {
	for _, p := range c.env.Players.Online() {
		if b.viewers.has[p.Body().UUID] {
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
	c.tellBar(c.viewersOf(b), b, op)
}

// Welcome shows a player who comes back the boss bars that it saw.
func (c *Commands) Welcome(p Player) {
	for _, b := range c.bossBars().list {
		if !b.hidden && b.viewers.has[p.Body().UUID] {
			c.env.Display.Show(p, b.message(barAdd))
		}
	}
}

func (c *Commands) newBar(src *Source, line *command.Context) (int, error) {
	name := command.Value[key.Key](line, "id")
	if _, err := c.barOf(line); err == nil {
		return 0, command.Fail("commands.bossbar.create.failed", name)
	}
	b := newBossBar(name)
	b.title = c.resolved(src, command.Value[text.Text](line, "name"))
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
	c.RemoveBar(b.name)
	c.report(src, "commands.bossbar.remove.success", b.label())
	return len(c.bars.list), nil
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
func (c *Commands) changeBar(about string, op uint8, change func(*bossBar, *command.Context) (changed bool)) command.Run {
	return c.do(func(src *Source, line *command.Context) (int, error) {
		b, err := c.barOf(line)
		if err != nil {
			return 0, err
		}
		if !change(b, line) {
			return 0, command.Fail("commands.bossbar." + about + ".unchanged")
		}
		c.bossBars().changed = true
		c.tellViewers(b, op)
		c.report(src, "commands.bossbar."+about+".success", b.label())
		return 0, nil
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
	if !c.setViewers(b, audienceOf(next)) {
		return 0, command.Fail("commands.bossbar.set.players.unchanged")
	}
	if c.bossBars().changed = true; len(targets) == 0 {
		c.report(src, "commands.bossbar.set.players.success.none", b.label())
		return 0, nil
	}
	c.report(src, "commands.bossbar.set.players.success.some", b.label(), len(targets), c.namesOf(targets))
	return len(targets), nil
}
