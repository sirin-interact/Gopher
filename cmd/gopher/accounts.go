package main

import (
	"context"
	"net/netip"

	"github.com/sirin-interact/gopher/internal/adapter/auth"
	"github.com/sirin-interact/gopher/internal/adapter/store"
	"github.com/sirin-interact/gopher/internal/app/port"
)

// accounts remembers who has been here.
type accounts struct {
	names  *store.NameCache
	online bool
}

// known finds players by name or id. In offline mode everybody exists, because the id follows from the name.
func (a *accounts) known(nameOrID string) (port.Profile, bool) {
	if id, ok := store.ParseUUID(nameOrID); ok {
		name, ok := a.names.All()[id]
		return port.Profile{ID: id, Name: name}, ok
	}
	if id, name, ok := a.names.Find(nameOrID); ok {
		return port.Profile{ID: id, Name: name}, true
	}
	if a.online {
		return port.Profile{}, false
	}
	p, err := auth.Offline{}.Verify(context.Background(), nameOrID, "", netip.Addr{})
	return p, err == nil
}

func (a *accounts) joined(p port.Profile) { _ = a.names.Add(p.ID, p.Name) }
