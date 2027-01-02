package game

import (
	"net/netip"

	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

const stopLevel = 3 // of operators who hear about the disk

// Office is what programs that manage the server see of it. Its methods belong to the tick goroutine.
type Office struct{ g *Game }

func (g *Game) Office() Office { return Office{g} }

// savings count how often everything began to be saved, and was.
type savings struct{ begun, done uint64 }

func (o Office) Online() (list []port.Profile) {
	for _, p := range o.g.sessions.Players() {
		list = append(list, p.Profile())
	}
	return list
}

func (o Office) AddrOf(player [16]byte) netip.Addr {
	if p := o.g.sessions.ByID(player); p != nil {
		return p.Addr()
	}
	return netip.Addr{}
}

// Find calls done on the tick goroutine, at once or later.
func (o Office) Find(nameOrID string, done func(port.Profile, bool)) {
	profiles{o.g}.Find(nameOrID, done)
}

func (o Office) Kick(id [16]byte, why text.Text) {
	if p := o.g.sessions.ByID(id); p != nil {
		if who := o.g.byBody[p.Body().ID]; who != nil {
			keeper{o.g}.Kick(player{who}, why)
		}
	}
}

// Say writes something to these players, or to everybody without any.
func (o Office) Say(what text.Text, bar bool, to [][16]byte) {
	m := &out.SystemChat{Text: what, ActionBar: bar}
	if len(to) == 0 {
		o.g.publisher.Everyone(m)
	}
	for _, id := range to {
		if p := o.g.sessions.ByID(id); p != nil {
			p.Viewer().Send(m)
		}
	}
}

// NearlyFull tells operators that a save found the disk almost full.
func (o Office) NearlyFull() {
	for _, p := range o.g.sessions.Players() {
		if p.Op() >= stopLevel {
			p.Viewer().Send(&out.LowDisk{})
		}
	}
}

func (o Office) Ops() port.AccessList             { return o.g.opt.Lists.Ops }
func (o Office) Allowed() port.AccessList         { return o.g.opt.Lists.Whitelist }
func (o Office) Bans() port.AccessList            { return o.g.opt.Lists.Bans }
func (o Office) BannedAddresses() port.AccessList { return o.g.opt.Lists.AddressBans }

// Promoted tells the client of a player that its level is another one.
func (o Office) Promoted(id [16]byte) {
	if p := o.g.sessions.ByID(id); p != nil {
		p.Promoted()
	}
}

func (o Office) KickUnlisted() { o.g.commands.KickUnlisted() }

// Allowlist reports whether the whitelist is on, and whether those have to go who are taken from it.
func (o Office) Allowlist() (on, enforced bool) { return keeper{o.g}.Whitelisted() }

func (o Office) SetAllowlist(on, enforced bool) {
	was, before := o.Allowlist()
	if enforced != before {
		o.g.enforce(enforced)
	}
	if on != was {
		keeper{o.g}.SetWhitelist(on)
	}
	o.KickUnlisted()
}

func (o Office) IdleMinutes() int           { return int(o.g.sessions.Settings().IdleTimeout.Minutes()) }
func (o Office) SetIdleTimeout(minutes int) { keeper{o.g}.SetIdleTimeout(minutes) }
func (o Office) Autosave() bool             { return saver{o.g}.AutoSave() }
func (o Office) SetAutosave(on bool)        { saver{o.g}.SetAutoSave(on) }
func (o Office) Difficulty() uint8          { return rules{o.g}.Difficulty(o.g.main().level) }

func (o Office) SetDifficulty(d uint8) {
	rules{o.g}.SetDifficulty(o.g.main().level, d)
	for l := range o.g.all() {
		if l.state() != nil && l.level != nil {
			rules{o.g}.SetDifficulty(l.level, d)
		}
	}
}

// Rules are those of the main world with their values.
func (o Office) Rules() (list []cmds.Rule, values []int32) {
	list = rules{o.g}.Rules()
	for _, r := range list {
		values = append(values, rules{o.g}.Rule(o.g.main().level, r.Name))
	}
	return list, values
}

// SetRule changes a game rule in all worlds.
func (o Office) SetRule(name key.Key, value int32) {
	for l := range o.g.all() {
		if l.level != nil {
			rules{o.g}.SetRule(l.level, name, value)
		}
	}
}

// Save calls done on the tick goroutine.
func (o Office) Save(flush bool, done func(error)) { saver{o.g}.Save(flush, done) }
func (o Office) Saves() (begun, done uint64)       { return o.g.saves.begun, o.g.saves.done }
func (o Office) Stop()                             { o.g.opt.Stop() }
