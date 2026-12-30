package cmds

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Saver writes the world.
type Saver interface {
	// Save writes everything that changed in the background and then calls done on the tick goroutine.
	// flush also waits until the operating system has written it.
	Save(flush bool, done func(error))
	AutoSave() bool
	SetAutoSave(bool)
}

func (c *Commands) addServer() {
	if c.env.Saver != nil {
		run := c.do(c.saveAll)
		c.add(
			builtin("save-all", command.Owner).Do(run).Then(command.Word("flush").Do(run)),
			builtin("save-off", command.Owner).Do(c.autoSave(false, "commands.save.disabled", "commands.save.alreadyOff")),
			builtin("save-on", command.Owner).Do(c.autoSave(true, "commands.save.enabled", "commands.save.alreadyOn")))
	}
	if c.env.Stop != nil {
		c.add(builtin("stop", command.Owner).Do(c.do(func(src *Source, _ *command.Context) (int, error) {
			c.report(src, "commands.stop.stopping")
			c.env.Stop()
			return 1, nil
		})))
	}
	if c.env.Restart != nil {
		c.own(command.Word("restart").Need(command.Owner, "bukkit.command.restart").Do(c.do(func(*Source, *command.Context) (int, error) {
			c.env.Restart()
			return 1, nil
		})))
	}
	c.add(builtin("version", command.Gamemaster).Do(c.do(c.vanillaVersion)))
	for _, name := range [...]string{"version", "ver", "about"} {
		c.own(command.Word(name).Need(command.Everyone, "bukkit.command.version").Do(c.do(c.version)))
	}
	if c.env.Rates != nil {
		c.own(command.Word("tps").Need(command.Gamemaster, "bukkit.command.tps").Do(c.do(c.tps)),
			command.Word("mspt").Need(command.Gamemaster, "bukkit.command.mspt").Do(c.do(c.mspt)))
	}
	c.addOwn()
	c.addPaper()
	c.own(command.Word("reload").Need(command.Owner, "bukkit.command.reload").Do(c.do(c.reload)))
	for _, name := range [...]string{"plugins", "pl"} {
		c.own(command.Word(name).Need(command.Everyone, "bukkit.command.plugins").Do(c.do(c.plugins)))
	}
}

// ownPermission is for those who run the server. The plugin host asks for it too.
const ownPermission = "gopher.command"

// Rates tells how the server keeps up.
type Rates struct {
	TPS  [3]float64       // over 1, 5 and 15 minutes
	MSPT [3]time.Duration // on average over 5, 10 and 60 seconds
	// Least and Most are the shortest and the longest of these ticks.
	Least, Most [3]time.Duration
}

// graded is a number in the colour of how good it is.
func graded(s string, good, fair bool) text.Text {
	color := "red"
	if good {
		color = "green"
	} else if fair {
		color = "yellow"
	}
	return styled(text.Plain(s), color, false)
}

func (c *Commands) tps(src *Source, _ *command.Context) (int, error) {
	parts := []text.Text{styled(text.Plain("TPS from last 1m, 5m, 15m: "), "gold", false)}
	for i, v := range c.env.Rates().TPS {
		if i > 0 {
			parts = append(parts, text.Plain(", "))
		}
		parts = append(parts, graded(strconv.FormatFloat(min(v, 20), 'f', 1, 64), v > 18, v > 16))
	}
	src.Send(command.Join(parts...))
	return 1, nil
}

func (c *Commands) mspt(src *Source, _ *command.Context) (int, error) {
	parts := []text.Text{styled(text.Plain("Server tick times (avg/min/max) from last 5s, 10s, 1m: "), "gold", false)}
	rates := c.env.Rates()
	for i := range rates.MSPT {
		if i > 0 {
			parts = append(parts, text.Plain(", "))
		}
		for j, v := range [...]time.Duration{rates.MSPT[i], rates.Least[i], rates.Most[i]} {
			if j > 0 {
				parts = append(parts, text.Plain("/"))
			}
			parts = append(parts, graded(strconv.FormatFloat(float64(v)/float64(time.Millisecond), 'f', 1, 64), v < 40*time.Millisecond, v < 50*time.Millisecond))
		}
	}
	src.Send(command.Join(parts...))
	return 1, nil
}

func (c *Commands) reload(src *Source, line *command.Context) (int, error) {
	if c.env.Packs != nil {
		if c.env.Settings != nil && c.env.Settings.Reload(nil) {
			src.Send(text.Plain("The datapacks and the settings are read again. Plugins change only with a restart."))
		} else {
			src.Send(text.Plain("The datapacks are read again. Plugins and settings change only with a restart."))
		}
		return c.reloadData(src, line)
	}
	src.Send(styled(text.Plain("Gopher does not reload plugins or data while it runs. Restart the server instead."), "red", false))
	return 0, nil
}

func (c *Commands) saveAll(src *Source, line *command.Context) (int, error) {
	c.answer(src, "commands.save.saving")
	c.env.Saver.Save(line.Has("flush"), func(err error) {
		if err != nil {
			c.env.Print("The world could not be saved: " + err.Error())
			c.fail(src, line.Line, command.Fail("commands.save.failed"))
			return
		}
		c.report(src, "commands.save.success")
	})
	return 1, nil
}

func (c *Commands) autoSave(on bool, done, already string) command.Run {
	return c.do(func(src *Source, _ *command.Context) (int, error) {
		if c.env.Saver.AutoSave() == on {
			return 0, command.Fail(already)
		}
		c.env.Saver.SetAutoSave(on)
		c.report(src, done)
		return 1, nil
	})
}

func (c *Commands) vanillaVersion(src *Source, _ *command.Context) (int, error) {
	v := c.env.Data.Version
	about, known := c.release()
	c.answer(src, "commands.version.header")
	c.answer(src, "commands.version.id", v.Name)
	c.answer(src, "commands.version.name", v.Name)
	c.answer(src, "commands.version.data", v.Data)
	if known {
		c.answer(src, "commands.version.series", about.Series)
	}
	c.answer(src, "commands.version.protocol", v.Protocol, fmt.Sprintf("0x%x", v.Protocol))
	if known {
		c.answer(src, "commands.version.build_time", dateOf(about.Built.Local()))
		c.answer(src, "commands.version.pack.resource", fmt.Sprintf("%d.%d", about.Packs.Resource, about.Packs.ResourceMinor))
		c.answer(src, "commands.version.pack.data", fmt.Sprintf("%d.%d", about.Packs.Data, about.Packs.DataMinor))
		stable := "commands.version.stable.no"
		if about.Stable {
			stable = "commands.version.stable.yes"
		}
		c.answer(src, stable)
	}
	return 1, nil
}

// dateOf writes a time like Java, where zones without a name of their own are called after what they are ahead of Greenwich.
func dateOf(t time.Time) string {
	zone, _ := t.Zone()
	if strings.HasPrefix(zone, "+") || strings.HasPrefix(zone, "-") {
		zone = t.Format("GMT-07:00")
	}
	return t.Format("Mon Jan 02 15:04:05 ") + zone + t.Format(" 2006")
}

// release is what the game says about its version.
type release struct {
	Series string    `json:"series_id"`
	Built  time.Time `json:"build_time"`
	Stable bool      `json:"stable"`
	Packs  struct {
		Resource      int `json:"resource_major"`
		ResourceMinor int `json:"resource_minor"`
		Data          int `json:"data_major"`
		DataMinor     int `json:"data_minor"`
	} `json:"pack_version"`
}

// release is false when the version pack does not have it.
func (c *Commands) release() (about release, ok bool) {
	if c.env.Data.Files == nil {
		return about, false
	}
	doc, ok := c.env.Data.Files("version.json")
	return about, ok && json.Unmarshal(doc, &about) == nil
}

func (c *Commands) version(src *Source, _ *command.Context) (int, error) {
	src.Send(text.Plain(fmt.Sprintf("This server is running Gopher version %s (Implementing API version %s)", c.env.Version, c.env.Data.Version.Name)))
	if c.env.Newer != nil && src.May(command.Admin, ownPermission) {
		if news := c.env.Newer(); news != "" {
			src.Send(styled(text.Plain(news), "yellow", false))
		}
	}
	return 1, nil
}

// plugins answers when there are none. Otherwise the plugin host has a command of this name.
func (c *Commands) plugins(src *Source, _ *command.Context) (int, error) {
	src.Send(text.Plain("Server Plugins (0):"))
	return 0, nil
}
