package plugapi

import (
	"fmt"
	"time"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
)

// Names of the lists that decide who may join and command.
const (
	listOps       = "ops"
	listWhitelist = "whitelist"
	listPlayers   = "players"
	listAddresses = "addresses"
)

func (a *API) list(name string) (port.AccessList, error) {
	switch access := &a.game.Access; name {
	case listOps:
		return access.Ops, nil
	case listWhitelist:
		return access.Whitelist, nil
	case listPlayers:
		return access.Bans, nil
	case listAddresses:
		return access.AddressBans, nil
	}
	return nil, fmt.Errorf("%w: no list %q", ErrArgument, name)
}

func millis(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMilli()
}

func (o ops) ServerList(name string) ([]ListEntry, error) {
	l, err := o.api.list(name)
	if err != nil {
		return nil, err
	}
	all := l.All()
	list := make([]ListEntry, len(all))
	for i, x := range all {
		list[i] = ListEntry{Target: x.ID, Why: x.Reason, Since: millis(x.Created), Until: millis(x.Expires), Source: x.Source}
		if id, ok := command.ParseUUID(x.ID); ok {
			list[i].ID, list[i].Target = id, x.Name
		}
	}
	return list, nil
}

// ServerBan enters a player, by name or id, or an address into a list. Nobody is put out.
func (o ops) ServerBan(name, target, why string, until int64, source string) error {
	l, err := o.api.list(name)
	if err != nil {
		return err
	}
	x := port.Access{ID: target, Reason: why, Source: source, Created: time.Now()}
	if until > 0 {
		x.Expires = time.UnixMilli(until)
	}
	if name != listAddresses {
		p, ok := o.api.findProfile(target)
		if !ok {
			return fmt.Errorf("%w: nobody called %q was here", ErrArgument, target)
		}
		if name == listOps {
			return o.ServerOp(p.ID, true)
		}
		x.ID, x.Name = entity.UUID(p.ID).String(), p.Name
	}
	return l.Put(x)
}

func (o ops) ServerPardon(name, target string) error {
	l, err := o.api.list(name)
	if err != nil {
		return err
	}
	if name != listAddresses {
		p, ok := o.api.findProfile(target)
		if !ok {
			return nil
		}
		if name == listOps {
			return o.ServerOp(p.ID, false)
		}
		target = entity.UUID(p.ID).String()
	}
	return l.Remove(target)
}

func (a *API) findProfile(nameOrID string) (port.Profile, bool) {
	if p := a.game.Sessions.ByName(nameOrID); p != nil {
		return p.Profile(), true
	}
	if p, ok := a.game.Known(nameOrID); ok {
		return p, true
	}
	id, ok := command.ParseUUID(nameOrID)
	if p := a.game.Sessions.ByID(id); ok && p != nil {
		return p.Profile(), true
	}
	return port.Profile{ID: id}, ok
}

func (o ops) ServerOp(id [16]byte, on bool) error {
	who, list := entity.UUID(id).String(), o.api.game.Access.Ops
	var err error
	if !on {
		err = list.Remove(who)
	} else if old, ok := list.Get(who); !ok || old.Level != o.api.game.OpLevel {
		p, _ := o.api.findProfile(who)
		err = list.Put(port.Access{ID: who, Name: p.Name, Level: o.api.game.OpLevel})
	}
	if p := o.api.game.Sessions.ByID(id); err == nil && p != nil {
		p.Promoted()
		o.api.peers.outdate(int32(p.Body().ID))
	}
	return err
}

// Operators returns the list of operators in a form that tells the plugins about every change.
func (a *API) Operators(list port.AccessList) port.AccessList { return operators{list, a} }

type operators struct {
	port.AccessList
	api *API
}

func (o operators) Put(x port.Access) error {
	return o.changed(o.AccessList.Put(x), x.ID, true)
}

func (o operators) Remove(id string) error { return o.changed(o.AccessList.Remove(id), id, false) }

func (o operators) changed(err error, who string, on bool) error {
	if id, ok := command.ParseUUID(who); ok && err == nil {
		o.api.tellHost(func(h Host) error { return h.OpChanged(id, on) })
	}
	return err
}
