package plugapi

import (
	"fmt"
	"math"
	"time"

	"github.com/sirin-interact/gopher/internal/app/session"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// ServerSet changes what holds until the server stops. Its files stay as they are.
func (o ops) ServerSet(field string, v any) error {
	change := func(f func(*session.Settings)) error {
		o.api.game.Sessions.Change(f)
		return nil
	}
	if words, ok := v.(string); ok && field == "motd" {
		return change(func(s *session.Settings) { s.MOTD = text.Plain(words) })
	}
	n, ok := nbt.AsFloat64(v)
	if !ok || n < 0 || n > math.MaxInt32 {
		return fmt.Errorf("%w: %s cannot be %v", ErrArgument, field, v)
	}
	switch field {
	case "whitelist":
		return change(func(s *session.Settings) { s.Whitelist = n != 0 })
	case "maxPlayers":
		return change(func(s *session.Settings) { s.Max = int(n) })
	case "idleTimeout":
		return change(func(s *session.Settings) { s.IdleTimeout = time.Duration(n) * time.Minute })
	}
	return fmt.Errorf("%w: %s cannot be changed", ErrUnsupported, field)
}

// PlayerStat is 0 for everything, because the game does not count yet.
func (o ops) PlayerStat(id int32, _, _ string) (int32, error) {
	_, _, err := o.api.player(id)
	return 0, err
}
