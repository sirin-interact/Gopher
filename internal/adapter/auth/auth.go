// Package auth finds out who a connecting player is.
package auth

import (
	"context"
	"errors"
	"fmt"
	"net/netip"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Denied is a failed login with the message for the player.
type Denied struct {
	Message text.Text
	Err     error
}

func (d *Denied) Error() string     { return "auth: " + d.Err.Error() }
func (d *Denied) Unwrap() error     { return d.Err }
func (d *Denied) Reason() text.Text { return d.Message }

func denied(message text.Text, format string, args ...any) error {
	return &Denied{message, fmt.Errorf(format, args...)}
}

func translate(key string) text.Text {
	return text.Text{Value: nbt.NewCompound().Put("translate", key)}
}

// Offline accepts every name and derives the id from it.
type Offline struct{}

var _ port.Auth = Offline{}

func (Offline) Verify(_ context.Context, name, _ string, _ netip.Addr) (port.Profile, error) {
	return port.Profile{ID: entity.NameUUID("OfflinePlayer:" + name), Name: name}, nil
}

var errID = errors.New("malformed player id")

func parseID(s string) ([16]byte, error) {
	id, ok := entity.ParseUUID(s)
	if !ok {
		return id, errID
	}
	return id, nil
}
