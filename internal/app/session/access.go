package session

import (
	"net/netip"
	"time"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

func listed(l port.AccessList, id string) bool {
	if l == nil {
		return false
	}
	_, ok := l.Get(id)
	return ok
}

// active returns a ban that has not run out.
func active(l port.AccessList, id string) (port.Access, bool) {
	if l == nil {
		return port.Access{}, false
	}
	ban, ok := l.Get(id)
	return ban, ok && (ban.Expires.IsZero() || ban.Expires.After(time.Now()))
}

const banDate = "2006-01-02 at 15:04:05 MST"

// banned is what somebody reads who is turned away because of ban.
func banned(ban port.Access, key string) text.Text {
	why := text.Plain(ban.Reason)
	if ban.Reason == "" {
		why = translate("multiplayer.disconnect.banned.reason.default")
	}
	if ban.Expires.IsZero() {
		return translate(key+".reason", why)
	}
	until := translate(key+".expiration", text.Plain(ban.Expires.Format(banDate)))
	return joined(translate(key+".reason", why), until)
}

// refresh reads the operator level of a player from the list.
func (p *Player) refresh() {
	p.op = 0
	if ops := p.s.opt.Access.Ops; ops != nil {
		if a, ok := ops.Get(entity.UUID(p.profile.ID).String()); ok {
			p.op = a.Level
		}
	}
}

// Operator reports whether the player is on the list of operators, at whatever level.
func (p *Player) Operator() bool {
	return listed(p.s.opt.Access.Ops, entity.UUID(p.profile.ID).String())
}

// Promoted tells the client that its operator level, and with it the commands it may use, have changed.
func (p *Player) Promoted() {
	p.refresh()
	p.sendRights()
}

// May reports whether the player has a permission, which operators of the given level have by default.
func (p *Player) May(level int, permission string) bool {
	if may := p.s.opt.May; may != nil {
		return may(p, level, permission)
	}
	return p.op >= level
}

// nameFor is how the log names somebody with an address.
func (s *Service) nameFor(name string, remote netip.AddrPort) string {
	if s.Settings().HideAddrs {
		return name + "[IP hidden]"
	}
	return name + "[/" + remote.String() + "]"
}

// bypasses reports whether an operator gets in although the server is full.
func bypasses(ops port.AccessList, id string) bool {
	if ops == nil {
		return false
	}
	op, _ := ops.Get(id)
	return op.Bypasses
}
