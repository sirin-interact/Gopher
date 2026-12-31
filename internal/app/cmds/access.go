package cmds

import (
	"math"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Access is who may join and who may command.
type Access struct {
	Ops, Whitelist, Bans, AddressBans port.AccessList

	Door     Door
	Profiles Profiles
	OpLevel  int // level of new operators
}

// Door lets players in and puts them out.
type Door interface {
	Kick(Player, text.Text)
	// Whitelisted reports whether the whitelist is on, and whether it also counts for players who are in already.
	Whitelisted() (on, enforced bool)
	SetWhitelist(on bool)
	SetIdleTimeout(minutes int)
	ReloadWhitelist() error
	// Changed tells the player's client that its level and therefore its commands are new.
	Changed(Player)
}

// Profiles finds players who may never have been here.
type Profiles interface {
	// Find calls done on the tick goroutine: at once when the answer is known, later when it has to be asked for.
	Find(nameOrID string, done func(p port.Profile, ok bool))
}

func (c *Commands) addAccess() {
	if c.env.Access == nil {
		return
	}
	profiles := func() *command.Node { return command.Arg("targets", command.Profiles(c.env.Data)) }
	reason := func(run command.Run) *command.Node {
		return command.Arg("reason", command.Messages(c.env.Data)).Do(run)
	}
	kick, ban, banIP := c.do(c.kick), c.do(c.ban), c.do(c.banIP)
	ops, whitelist, bans, addresses := c.env.Access.Ops, c.env.Access.Whitelist, c.env.Access.Bans, c.env.Access.AddressBans
	c.add(
		builtin("kick", command.Admin).Then(
			command.Arg("targets", command.Players(c.env.Data)).Do(kick).Then(reason(kick))),
		builtin("ban", command.Admin).Then(profiles().Do(ban).Then(reason(ban))),
		builtin("ban-ip", command.Admin).Then(command.Arg("target", command.Name()).Do(banIP).Then(reason(banIP))),
		builtin("banlist", command.Admin).Do(c.do(func(src *Source, _ *command.Context) (int, error) {
			return c.banlist(src, bansIn(bans, addresses))
		})).Then(
			command.Word("ips").Do(c.do(func(src *Source, _ *command.Context) (int, error) {
				return c.banlist(src, bansIn(addresses))
			})),
			command.Word("players").Do(c.do(func(src *Source, _ *command.Context) (int, error) { return c.banlist(src, bansIn(bans)) }))),
		builtin("pardon", command.Admin).Then(profiles().Hint(names(bans)).Do(c.do(c.pardon))),
		builtin("pardon-ip", command.Admin).Then(
			command.Arg("target", command.Name()).Hint(names(addresses)).Do(c.do(c.pardonIP))),
		builtin("op", command.Admin).Then(profiles().Hint(c.others(ops)).Do(c.do(c.op))),
		builtin("deop", command.Admin).Then(profiles().Hint(names(ops)).Do(c.do(c.deop))),
		builtin("whitelist", command.Admin).Then(
			command.Word("on").Do(c.do(func(src *Source, _ *command.Context) (int, error) { return c.switchWhitelist(src, true) })),
			command.Word("off").Do(c.do(func(src *Source, _ *command.Context) (int, error) { return c.switchWhitelist(src, false) })),
			command.Word("list").Do(c.do(c.listWhitelist)),
			command.Word("add").Then(profiles().Hint(c.others(whitelist)).Do(c.do(c.whitelistAdd))),
			command.Word("remove").Then(profiles().Hint(names(whitelist)).Do(c.do(c.whitelistRemove))),
			command.Word("reload").Do(c.do(c.reloadWhitelist))),
		builtin("setidletimeout", command.Admin).Then(command.Arg("minutes", command.Int(0)).Do(c.do(c.setIdleTimeout))))
}

const mostIdleMinutes = math.MaxInt32 / 60

func (c *Commands) setIdleTimeout(src *Source, line *command.Context) (int, error) {
	minutes := int(command.Value[int32](line, "minutes"))
	c.env.Access.Door.SetIdleTimeout(min(minutes, mostIdleMinutes))
	if minutes == 0 {
		c.report(src, "commands.setidletimeout.success.disabled")
	} else {
		c.report(src, "commands.setidletimeout.success", minutes)
	}
	return minutes, nil
}

// counts reports whether a ban has not expired yet.
func counts(a port.Access) bool { return a.Expires.IsZero() || time.Now().Before(a.Expires) }

func banned(list port.AccessList, id string) bool {
	a, ok := list.Get(id)
	return ok && counts(a)
}

func bansIn(lists ...port.AccessList) []port.Access {
	var bans []port.Access
	for _, l := range lists {
		for _, a := range l.All() {
			if counts(a) {
				bans = append(bans, a)
			}
		}
	}
	return bans
}

// names suggests the entries of a list.
func names(list port.AccessList) func(*command.Completion) {
	return func(q *command.Completion) {
		for _, a := range list.All() {
			if a.Name != "" {
				q.Words(a.Name)
			} else {
				q.Words(a.ID)
			}
		}
	}
}

// others suggests players who are online but not in the list.
func (c *Commands) others(list port.AccessList) func(*command.Completion) {
	return func(q *command.Completion) {
		src, ok := q.Source.(*Source)
		if !ok {
			return
		}
		for _, p := range c.visible(src) {
			if _, ok := list.Get(entity.UUID(p.Body().UUID).String()); !ok {
				q.Words(p.Login())
			}
		}
	}
}

func (c *Commands) kick(src *Source, line *command.Context) (int, error) {
	targets, err := c.players(src, line, "targets")
	if err != nil {
		return 0, err
	}
	reason := c.reason(src, line, command.Translate("multiplayer.disconnect.kicked"))
	for p := range playing(targets) {
		c.report(src, "commands.kick.success", c.nameOf(p.Body()), reason)
		c.env.Access.Door.Kick(p, reason)
	}
	return len(targets), nil
}

func (c *Commands) reason(src *Source, line *command.Context, otherwise text.Text) text.Text {
	content, shown := c.message(src, line, "reason")
	switch {
	case shown != nil:
		return *shown
	case content != "":
		return text.Plain(content)
	}
	return otherwise
}

// change applies one step to every profile the argument stands for. step reports false when there was nothing to do.
func (c *Commands) change(src *Source, line *command.Context, nothing string, step func(port.Profile) (bool, error)) (int, error) {
	who := command.Value[command.Profile](line, "targets")
	if who.Who == nil {
		for _, p := range c.env.Players.Online() {
			if strings.EqualFold(p.Login(), who.Name) {
				return c.changeAll([]port.Profile{profileOf(p)}, nothing, step)
			}
		}
		return c.changeLater(src, line, who.Name, nothing, step)
	}
	selected := c.selected(src, who.Who)
	if len(selected) == 0 {
		return 0, command.Fail("argument.entity.notfound.player")
	}
	profiles := make([]port.Profile, len(selected))
	for i, p := range selected {
		profiles[i] = profileOf(p)
	}
	return c.changeAll(profiles, nothing, step)
}

func profileOf(p Player) port.Profile { return port.Profile{ID: p.Body().UUID, Name: p.Login()} }

func (c *Commands) changeAll(profiles []port.Profile, nothing string, step func(port.Profile) (bool, error)) (int, error) {
	changed := 0
	for _, p := range profiles {
		done, err := step(p)
		if err != nil {
			return changed, err
		}
		if done {
			changed++
		}
	}
	if changed == 0 {
		return 0, command.Fail(nothing)
	}
	return changed, nil
}

// changeLater looks a name up. When the answer comes later, failures are shown then and the command counts as done.
func (c *Commands) changeLater(src *Source, line *command.Context, name, nothing string, step func(port.Profile) (bool, error)) (int, error) {
	var (
		result   = 1
		failure  error
		returned bool
	)
	c.env.Access.Profiles.Find(name, func(p port.Profile, ok bool) {
		if ok {
			result, failure = c.changeAll([]port.Profile{p}, nothing, step)
		} else {
			result, failure = 0, command.Fail("argument.player.unknown")
		}
		if returned && failure != nil {
			c.fail(src, line.Line, failure)
		}
	})
	returned = true
	return result, failure
}

func (c *Commands) ban(src *Source, line *command.Context) (int, error) {
	list := c.env.Access.Bans
	return c.change(src, line, "commands.ban.failed", func(p port.Profile) (bool, error) {
		id := entity.UUID(p.ID).String()
		if banned(list, id) {
			return false, nil
		}
		a := c.newBan(src, line)
		a.ID, a.Name = id, p.Name
		if err := list.Put(a); err != nil {
			return false, err
		}
		c.report(src, "commands.ban.success", p.Name, banReason(a))
		for _, online := range slices.Clone(c.env.Players.Online()) {
			if online.Body().UUID == p.ID {
				c.env.Access.Door.Kick(online, command.Translate("multiplayer.disconnect.banned"))
			}
		}
		return true, nil
	})
}

func (c *Commands) newBan(src *Source, line *command.Context) port.Access {
	plain := c.env.Lang.Plain
	return port.Access{Source: plain(src.Name()), Reason: plain(c.reason(src, line, text.Plain(""))), Created: time.Now()}
}

func banReason(a port.Access) text.Text {
	if a.Reason == "" {
		return command.Translate("multiplayer.disconnect.banned.reason.default")
	}
	return text.Plain(a.Reason)
}

func (c *Commands) banIP(src *Source, line *command.Context) (int, error) {
	target := command.Value[string](line, "target")
	addr, err := netip.ParseAddr(target)
	if err != nil {
		for _, p := range c.env.Players.Online() {
			if strings.EqualFold(p.Login(), target) {
				addr = p.Addr()
			}
		}
		if !addr.IsValid() {
			return 0, command.Fail("commands.banip.invalid")
		}
	}
	addr = addr.Unmap()
	list := c.env.Access.AddressBans
	if banned(list, addr.String()) {
		return 0, command.Fail("commands.banip.failed")
	}
	a := c.newBan(src, line)
	a.ID = addr.String()
	if err := list.Put(a); err != nil {
		return 0, err
	}
	c.report(src, "commands.banip.success", a.ID, banReason(a))
	var hit []Player
	var affected []text.Text
	for _, p := range c.env.Players.Online() {
		if p.Addr().Unmap() == addr {
			hit, affected = append(hit, p), append(affected, c.nameOf(p.Body()))
		}
	}
	if len(hit) > 0 {
		c.report(src, "commands.banip.info", len(hit), joined(affected))
	}
	for _, p := range hit {
		c.env.Access.Door.Kick(p, command.Translate("multiplayer.disconnect.ip_banned"))
	}
	return len(hit), nil
}

func (c *Commands) banlist(src *Source, bans []port.Access) (int, error) {
	if len(bans) == 0 {
		c.answer(src, "commands.banlist.none")
		return 0, nil
	}
	c.answer(src, "commands.banlist.list", len(bans))
	for _, a := range bans {
		name := a.Name
		if name == "" {
			name = a.ID
		}
		c.answer(src, "commands.banlist.entry", name, a.Source, banReason(a))
	}
	return len(bans), nil
}

func (c *Commands) pardon(src *Source, line *command.Context) (int, error) {
	return c.change(src, line, "commands.pardon.failed", func(p port.Profile) (bool, error) {
		return c.removeFrom(src, c.env.Access.Bans, p, "commands.pardon.success")
	})
}

// removeFrom takes p off a list and reports it. It returns false when p was not on it.
func (c *Commands) removeFrom(src *Source, list port.AccessList, p port.Profile, done string) (bool, error) {
	id := entity.UUID(p.ID).String()
	if _, ok := list.Get(id); !ok {
		return false, nil
	}
	if err := list.Remove(id); err != nil {
		return false, err
	}
	c.report(src, done, p.Name)
	return true, nil
}

func (c *Commands) pardonIP(src *Source, line *command.Context) (int, error) {
	addr, err := netip.ParseAddr(command.Value[string](line, "target"))
	if err != nil {
		return 0, command.Fail("commands.pardonip.invalid")
	}
	id := addr.Unmap().String()
	if _, listed := c.env.Access.AddressBans.Get(id); !listed {
		return 0, command.Fail("commands.pardonip.failed")
	}
	if err := c.env.Access.AddressBans.Remove(id); err != nil {
		return 0, err
	}
	c.report(src, "commands.pardonip.success", id)
	return 1, nil
}

func (c *Commands) op(src *Source, line *command.Context) (int, error) {
	list := c.env.Access.Ops
	return c.change(src, line, "commands.op.failed", func(p port.Profile) (bool, error) {
		id := entity.UUID(p.ID).String()
		if _, ok := list.Get(id); ok {
			return false, nil
		}
		if err := list.Put(port.Access{ID: id, Name: p.Name, Level: c.env.Access.OpLevel}); err != nil {
			return false, err
		}
		c.report(src, "commands.op.success", p.Name)
		c.levelChanged(p)
		return true, nil
	})
}

func (c *Commands) deop(src *Source, line *command.Context) (int, error) {
	n, err := c.change(src, line, "commands.deop.failed", func(p port.Profile) (bool, error) {
		done, err := c.removeFrom(src, c.env.Access.Ops, p, "commands.deop.success")
		if done {
			c.levelChanged(p)
		}
		return done, err
	})
	if err == nil {
		c.KickUnlisted()
	}
	return n, err
}

func (c *Commands) levelChanged(p port.Profile) {
	for _, online := range c.env.Players.Online() {
		if online.Body().UUID == p.ID {
			c.env.Access.Door.Changed(online)
		}
	}
}

func (c *Commands) switchWhitelist(src *Source, on bool) (int, error) {
	door := c.env.Access.Door
	switch was, _ := door.Whitelisted(); {
	case was && on:
		return 0, command.Fail("commands.whitelist.alreadyOn")
	case !was && !on:
		return 0, command.Fail("commands.whitelist.alreadyOff")
	}
	door.SetWhitelist(on)
	if on {
		c.report(src, "commands.whitelist.enabled")
		c.KickUnlisted()
	} else {
		c.report(src, "commands.whitelist.disabled")
	}
	return 1, nil
}

func (c *Commands) listWhitelist(src *Source, _ *command.Context) (int, error) {
	all := c.env.Access.Whitelist.All()
	if len(all) == 0 {
		c.answer(src, "commands.whitelist.none")
		return 0, nil
	}
	names := make([]text.Text, len(all))
	for i, a := range all {
		names[i] = text.Plain(a.Name)
	}
	c.answer(src, "commands.whitelist.list", len(all), joined(names))
	return len(all), nil
}

func (c *Commands) whitelistAdd(src *Source, line *command.Context) (int, error) {
	list := c.env.Access.Whitelist
	return c.change(src, line, "commands.whitelist.add.failed", func(p port.Profile) (bool, error) {
		id := entity.UUID(p.ID).String()
		if _, ok := list.Get(id); ok {
			return false, nil
		}
		if err := list.Put(port.Access{ID: id, Name: p.Name}); err != nil {
			return false, err
		}
		c.report(src, "commands.whitelist.add.success", p.Name)
		return true, nil
	})
}

func (c *Commands) whitelistRemove(src *Source, line *command.Context) (int, error) {
	n, err := c.change(src, line, "commands.whitelist.remove.failed", func(p port.Profile) (bool, error) {
		done, err := c.removeFrom(src, c.env.Access.Whitelist, p, "commands.whitelist.remove.success")
		if done {
			c.KickUnlisted()
		}
		return done, err
	})
	return n, err
}

func (c *Commands) reloadWhitelist(src *Source, _ *command.Context) (int, error) {
	if err := c.env.Access.Door.ReloadWhitelist(); err != nil {
		return 0, err
	}
	c.report(src, "commands.whitelist.reloaded")
	c.KickUnlisted()
	return 1, nil
}

// SetOpLevel changes the level of new operators.
func (c *Commands) SetOpLevel(level int) { c.env.Access.OpLevel = level }

// KickUnlisted removes players who are no longer on an enforced whitelist. Operators stay.
func (c *Commands) KickUnlisted() {
	a := c.env.Access
	if on, enforced := a.Door.Whitelisted(); !on || !enforced {
		return
	}
	for _, p := range slices.Clone(c.env.Players.Online()) {
		id := entity.UUID(p.Body().UUID).String()
		_, listed := a.Whitelist.Get(id)
		if _, op := a.Ops.Get(id); !op && !listed {
			a.Door.Kick(p, command.Translate("multiplayer.disconnect.not_whitelisted"))
		}
	}
}
