package cmds

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Settings are the files of the owner, and what they decide about beings.
type Settings interface {
	// Reload reads the files in the background and calls done on the tick goroutine, unless it is nil. It returns false when nobody can.
	Reload(done func(error)) bool
	WorldName(*tick.Level) string
	// Limits tells how many beings of each category are in a level or, with a player, around him, and in how many chunks more may appear.
	Limits(l *tick.Level, around Player) (list []Limit, chunks int)
}

type Limit struct {
	Name       string
	Have, Most int64
}

// addPaper adds the commands with which owners of a Paper server look after it.
func (c *Commands) addPaper() {
	if c.env.Settings == nil {
		return
	}
	reload := c.do(c.reloadSettings)
	c.own(command.Word("spigot").Need(command.Owner, "bukkit.command.spigot").Then(command.Word("reload").Do(reload)))
	part := func(name string, run command.Run) *command.Node {
		return command.Word(name).Need(command.Owner, "bukkit.command.paper."+name).Do(run)
	}
	version, caps, own, beings := c.do(c.version), c.do(c.mobCaps), c.do(c.playerCaps), c.do(c.countBeings)
	c.own(command.Word("paper").Need(command.Owner, "bukkit.command.paper").Then(
		part("reload", reload), part("version", version),
		part("mobcaps", caps).Then(command.Arg("world", command.Rest()).Hint(c.worldNames).Do(caps)),
		part("playermobcaps", own).Then(command.Arg("player", command.Player(c.env.Data)).Do(own)),
		part("entity", beings).Then(command.Word("list").Do(beings).Then(command.Arg("type", command.Rest()).Hint(c.beingNames).Do(beings))),
		part("dumpitem", c.do(c.dumpItem)),
	))
}

func (c *Commands) reloadSettings(src *Source, _ *command.Context) (int, error) {
	if !c.env.Settings.Reload(func(err error) {
		if err != nil {
			src.Send(styled(text.Plain("The settings stay as they are: "+err.Error()), "red", false))
			return
		}
		src.Send(styled(text.Plain("The settings are read again. Addresses, proxies, seeds, aliases and what plugins have read change only with a restart."), "green", false))
	}) {
		return 0, nil
	}
	return 1, nil
}

func (c *Commands) worldNames(q *command.Completion) {
	q.Words("*")
	for _, l := range c.env.Levels() {
		q.Words(c.env.Settings.WorldName(l))
	}
}

func (c *Commands) beingNames(q *command.Completion) {
	for i := range c.env.Data.Entities {
		q.Words(string(c.env.Data.Entities[i].Key))
	}
}

func (c *Commands) mobCaps(src *Source, line *command.Context) (int, error) {
	wanted, chosen := command.Optional[string](line, "world")
	shown := 0
	for _, l := range c.env.Levels() {
		name := c.env.Settings.WorldName(l)
		if chosen && wanted != "*" && !strings.EqualFold(wanted, name) || !chosen && src.Level != nil && l != src.Level {
			continue
		}
		list, chunks := c.env.Settings.Limits(l, nil)
		src.Send(styled(text.Plain(fmt.Sprintf("Mob caps for world: %s (%d spawnable chunks)", name, chunks)), "gold", false))
		c.limits(src, list)
		shown++
	}
	if shown == 0 {
		src.Send(styled(text.Plain("There is no world named "+wanted), "red", false))
	}
	return shown, nil
}

func (c *Commands) limits(src *Source, list []Limit) {
	for _, x := range list {
		src.Send(command.Join(text.Plain("  "+x.Name+": "), graded(fmt.Sprint(x.Have), 2*x.Have < x.Most, x.Have < x.Most), text.Plain(fmt.Sprintf(" / %d", x.Most))))
	}
}

func (c *Commands) playerCaps(src *Source, line *command.Context) (int, error) {
	found, err := c.playersOrSelf(src, line, "player")
	if err != nil {
		return 0, err
	}
	who := found[0]
	list, _ := c.env.Settings.Limits(c.levelOf(who.Body()), who)
	src.Send(styled(text.Plain("Mob caps for player: "+who.Login()), "gold", false))
	c.limits(src, list)
	return len(list), nil
}

const mostPlaces = 10

// countBeings lists how many entities of each type there are, or where most of one type are.
func (c *Commands) countBeings(src *Source, line *command.Context) (int, error) {
	type place struct {
		level *tick.Level
		at    geom.ChunkPos
	}
	wanted, one := command.Optional[string](line, "type")
	if one && !strings.Contains(wanted, ":") {
		wanted = vanillaSpace + wanted
	}
	kinds, places, all := map[key.Key]int{}, map[place]int{}, 0
	for _, l := range c.env.Levels() {
		c.env.Entities.Each(l, func(e *entity.Entity) bool {
			if kind := c.env.Data.Entities[e.Type].Key; !one || string(kind) == wanted {
				kinds[kind]++
				places[place{l, geom.ChunkPos{X: int32(math.Floor(e.Body.Pos.X / 16)), Z: int32(math.Floor(e.Body.Pos.Z / 16))}}]++
				all++
			}
			return true
		})
	}
	if !one {
		src.Send(styled(text.Plain(fmt.Sprintf("Entities in all worlds: %d", all)), "gold", false))
		for _, kind := range slices.SortedFunc(maps.Keys(kinds), func(a, b key.Key) int { return cmp.Or(kinds[b]-kinds[a], strings.Compare(string(a), string(b))) }) {
			src.Send(text.Plain(fmt.Sprintf("  %d: %s", kinds[kind], kind)))
		}
		return all, nil
	}
	src.Send(styled(text.Plain(fmt.Sprintf("%d of %s, most of them in these chunks:", all, wanted)), "gold", false))
	most := slices.SortedFunc(maps.Keys(places), func(a, b place) int {
		return cmp.Or(places[b]-places[a], cmp.Compare(a.level.Index, b.level.Index), cmp.Compare(a.at.X, b.at.X), cmp.Compare(a.at.Z, b.at.Z))
	})
	for _, p := range most[:min(len(most), mostPlaces)] {
		src.Send(text.Plain(fmt.Sprintf("  %d: %d, %d (%s), blocks around %d %d", places[p], p.at.X, p.at.Z, c.env.Settings.WorldName(p.level), p.at.X<<4+8, p.at.Z<<4+8)))
	}
	return all, nil
}

func (c *Commands) dumpItem(src *Source, _ *command.Context) (int, error) {
	if src.Player == nil {
		return 0, command.Fail("permissions.requires.player")
	}
	held, ok := c.savedEntity(src.Player.Body()).Compound("SelectedItem")
	if !ok {
		src.Send(styled(text.Plain("There is nothing in your hand"), "red", false))
		return 0, nil
	}
	shown := nbt.Format(held)
	src.Send(text.Text{Value: nbt.NewCompound().Put("text", shown).Put("click_event", nbt.NewCompound().Put("action", "copy_to_clipboard").Put("value", shown))})
	return 1, nil
}
