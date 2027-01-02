package plugapi

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
)

var bolts = [...]Bolt{BoltCommand, BoltCustom, BoltTrident, BoltTrap, BoltWeather, BoltEnchantment}

var boltCauses = [...]entities.Thunder{entities.BoltByCommand, entities.BoltByPlugin, entities.ByTrident, entities.ByTrap, entities.ByWeather, entities.BoltBySpell}

func (b beings) Flashing(bolt *entity.Entity, why entities.Thunder) bool {
	return b.flashing(bolt, why)
}

func (a *API) flashing(bolt *entity.Entity, why entities.Thunder) bool {
	if !a.bus.Wants(event.KindLightningStrike) {
		return true
	}
	cause := BoltUnknown
	if i := slices.Index(boltCauses[:], why); i >= 0 {
		cause = bolts[i]
	}
	return a.introducing(bolt, func() bool {
		x := event.LightningStrike{ID: idOf(bolt), At: a.locOf(bolt), Cause: uint8(cause)}
		a.bus.Fire(&x)
		return !x.Cancelled
	})
}

func (b beings) Refilling(e *entity.Entity, by *entities.Player, allowed bool) bool {
	if !b.bus.Wants(event.KindLootRefill) {
		return allowed
	}
	x := event.LootRefill{P: idOf(by.Entity), ID: idOf(e), W: -1, Allowed: allowed}
	b.bus.Fire(&x)
	return x.Allowed
}

func (b beings) Zapping(e, bolt, into *entity.Entity) bool {
	ok := true
	if b.bus.Wants(event.KindEntityZap) {
		ok = b.introducing(into, func() bool {
			x := event.EntityZap{ID: idOf(e), Bolt: b.partedOf(bolt), Into: idOf(into)}
			b.bus.Fire(&x)
			return !x.Cancelled
		})
	}
	return ok && e.Removed == entity.Alive && b.Transforming(e, []*entity.Entity{into}, string(entities.StruckByLightning))
}

func (b beings) Charging(e, bolt *entity.Entity) bool {
	if !b.bus.Wants(event.KindEntityZap) {
		return true
	}
	x := event.EntityZap{ID: idOf(e), Bolt: b.partedOf(bolt), Into: nobody}
	b.bus.Fire(&x)
	return !x.Cancelled
}
