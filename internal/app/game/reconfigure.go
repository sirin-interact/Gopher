package game

import (
	"reflect"

	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/session"
	"github.com/sirin-interact/gopher/internal/app/tick"
)

// adopt copies the fields that are not the same before and now, so that what commands and plugins have changed meanwhile stays.
// Without names it looks at all fields.
func adopt[T any](to, before, now *T, names ...string) {
	target, old, fresh := reflect.ValueOf(to).Elem(), reflect.ValueOf(before).Elem(), reflect.ValueOf(now).Elem()
	if len(names) == 0 {
		for i := range target.NumField() {
			names = append(names, target.Type().Field(i).Name)
		}
	}
	for _, name := range names {
		if a, b := old.FieldByName(name), fresh.FieldByName(name); !reflect.DeepEqual(a.Interface(), b.Interface()) {
			target.FieldByName(name).Set(b)
		}
	}
}

// Reconfigure takes over what the owner has changed in the files between before and now, as far as that is possible while the
// server runs. Commands and plugins change some settings in the files, too. With noted the files have all of that, so that they decide.
// Tick goroutine only.
func (g *Game) Reconfigure(before, now *Options, noted bool) {
	adopt(&g.opt, before, now, "SaveEvery", "Mode", "ForceMode", "SpawnProtection", "NoCollisions", "Unknown", "QuietConsole", "QuietRemote",
		"Enforced", "VanillaOrders", "SilentOrders", "Books", "Obituaries", "DoublingPortals", "Hidden", "SharedTime", "Ways", "OpLevel", "VisitAll")
	g.hide()
	g.opt.Permissions, g.opt.World = now.Permissions, now.World
	if before.PauseAfter != now.PauseAfter {
		g.rest.after = now.PauseAfter
	}
	if before.SendRate != now.SendRate {
		g.publisher.SetSendRate(now.SendRate)
	}
	if before.MakeRate != now.MakeRate {
		g.chunks.SetMakeRate(float64(now.MakeRate))
	}
	was, is := before.Sessions, now.Sessions
	is.Online = was.Online // logins work as before
	g.sessions.Change(func(s *session.Settings) {
		if adopt(s, &was, &is); noted {
			s.Whitelist, s.IdleTimeout = is.Whitelist, is.IdleTimeout
		}
	})
	if noted {
		g.opt.Enforced = now.Enforced
	}

	for l := range g.all() {
		l.settings = g.opt.World(l.dim.Key, l.name)
	}
	g.entities.Reconfigure()
	g.blocks.Reconfigure()
	g.commands.Reconfigure(g.opt.QuietConsole, g.opt.Unknown, g.opt.Ways)
	g.commands.SetOpLevel(g.opt.OpLevel)
	if g.api != nil {
		g.api.Reconfigure(g.opt.QuietRemote, g.opt.Unknown, g.opt.OpLevel)
	}
	for _, p := range g.people {
		p.session.Viewer().Revive() // the land may have another simulation distance
		p.session.Promoted()        // permissions decide about its commands
	}
}

// census tells commands what the settings are and what they do to beings.
type census struct{ *Game }

func (c census) Reload(done func(error)) bool {
	if c.opt.Reload == nil {
		return false
	}
	if done == nil {
		done = func(err error) {
			if err != nil {
				c.log.Warnf("The settings stay as they are: %v", err)
			}
		}
	}
	c.opt.Reload(done)
	return true
}

func (c census) WorldName(l *tick.Level) string { return c.land(l).name }

func (c census) Limits(l *tick.Level, around cmds.Player) (list []cmds.Limit, chunks int) {
	var shares []entities.Share
	if around != nil {
		shares = c.entities.SharesOf(personIn(around).body)
	} else {
		shares, chunks = c.entities.Shares(l)
	}
	for _, x := range shares {
		list = append(list, cmds.Limit{Name: x.Name, Have: x.Have, Most: x.Limit})
	}
	return list, chunks
}
