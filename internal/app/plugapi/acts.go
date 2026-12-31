package plugapi

import (
	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

func (b beings) worldOf(e *entity.Entity) int32 { return int32(b.game.Entities.Level(e).Index) }

func (b beings) Escaping(e *entity.Entity, from entities.Scare) bool {
	if !b.bus.Wants(event.KindEndermanEscapes) {
		return true
	}
	x := event.EndermanEscapes{ID: idOf(e), From: uint8(from)}
	b.bus.Fire(&x)
	return !x.Cancelled
}

func (b beings) Homebound(e *entity.Entity) bool {
	if !b.bus.Wants(event.KindTurtleGoes) {
		return true
	}
	x := event.TurtleGoes{ID: idOf(e)}
	b.bus.Fire(&x)
	return !x.Cancelled
}

func (b beings) Digging(e *entity.Entity, at geom.BlockPos) bool {
	if !b.bus.Wants(event.KindTurtleDigs) {
		return true
	}
	x := event.TurtleDigs{ID: idOf(e), W: b.worldOf(e), Block: at}
	b.bus.Fire(&x)
	return !x.Cancelled
}

func (b beings) Laying(e *entity.Entity, at geom.BlockPos, eggs *int) bool {
	if !b.bus.Wants(event.KindTurtleLays) {
		return true
	}
	x := event.TurtleLays{ID: idOf(e), W: b.worldOf(e), Block: at, Eggs: int32(*eggs)}
	b.bus.Fire(&x)
	*eggs = int(x.Eggs)
	return !x.Cancelled
}

func (b beings) Potioning(e, at *entity.Entity, how entities.Potioning, potion *item.Stack) bool {
	if !b.bus.Wants(event.KindWitchPotion) {
		return true
	}
	x := event.WitchPotion{ID: idOf(e), What: uint8(how), Target: idOf(at), It: *potion}
	b.bus.Fire(&x)
	*potion = x.It
	return !x.Cancelled
}

func (b beings) Puffing(e *entity.Entity, size int32) bool {
	if !b.bus.Wants(event.KindFishPuffs) {
		return true
	}
	x := event.FishPuffs{ID: idOf(e), Size: size}
	b.bus.Fire(&x)
	return !x.Cancelled
}

func (b beings) Spitting(dragon, ball *entity.Entity) bool {
	if !b.bus.Wants(event.KindDragonSpits) {
		return true
	}
	return b.introducing(ball, func() bool {
		x := event.DragonSpits{ID: idOf(dragon), Ball: idOf(ball)}
		b.bus.Fire(&x)
		return !x.Cancelled
	})
}

func (b beings) Splitting(ball, cloud *entity.Entity, near []*entity.Entity) bool {
	if !b.bus.Wants(event.KindDragonBallHits) {
		return true
	}
	return b.introducing(cloud, func() bool {
		x := event.DragonBallHits{ID: idOf(ball), Cloud: idOf(cloud), Near: idsOf(near)}
		b.bus.Fire(&x)
		return !x.Cancelled
	})
}

func (b beings) Flaming(dragon, cloud *entity.Entity) bool {
	if !b.bus.Wants(event.KindDragonBreathes) {
		return true
	}
	return b.introducing(cloud, func() bool {
		x := event.DragonBreathes{ID: idOf(dragon), Cloud: idOf(cloud)}
		b.bus.Fire(&x)
		return !x.Cancelled
	})
}

func (b beings) Cursing(e *entity.Entity, p *entities.Player) bool {
	if !b.bus.Wants(event.KindElderAppears) {
		return true
	}
	x := event.ElderAppears{ID: idOf(e), P: idOf(p.Entity)}
	b.bus.Fire(&x)
	return !x.Cancelled
}

func (b beings) Doubling(e, child *entity.Entity) bool {
	if !b.bus.Wants(event.KindShulkerSplits) {
		return true
	}
	return b.introducing(child, func() bool {
		x := event.ShulkerSplits{ID: idOf(child), Parent: idOf(e)}
		b.bus.Fire(&x)
		return !x.Cancelled
	})
}

func (b beings) Swallowing(e *entity.Entity, p *entities.Player, was item.Stack, st *item.Stack) bool {
	if !b.bus.Wants(event.KindCubeSwallows) {
		return true
	}
	x := event.CubeSwallows{ID: idOf(e), P: idOf(p.Entity), Was: was, It: *st}
	b.bus.Fire(&x)
	*st = x.It
	return !x.Cancelled
}

func (b beings) Fertilizing(mother, father, by *entity.Entity, meal item.Stack, points *int32) bool {
	if !b.bus.Wants(event.KindEggFertilized) {
		return true
	}
	x := event.EggFertilized{ID: idOf(mother), Father: idOf(father), By: idOf(by), Meal: meal, XP: *points}
	b.bus.Fire(&x)
	*points = x.XP
	return !x.Cancelled
}

func (b beings) Sitting(e *entity.Entity, down bool) bool {
	if !b.bus.Wants(event.KindSitsDown) {
		return true
	}
	x := event.SitsDown{ID: idOf(e), On: down}
	b.bus.Fire(&x)
	return !x.Cancelled
}

func (b beings) Mourning(e *entity.Entity, why *text.Text) bool {
	if !b.bus.Wants(event.KindPetMourned) {
		return true
	}
	x := event.PetMourned{ID: b.partedOf(e), Note: *why}
	b.bus.Fire(&x)
	*why = x.Note
	return !x.Cancelled
}

func (b beings) Bobbing(e *entity.Entity, now entities.HookState) {
	if b.bus.Wants(event.KindHookState) {
		b.bus.Fire(&event.HookState{ID: idOf(e), Now: uint8(now)})
	}
}

func (b beings) Constructing(e *entity.Entity, l *tick.Level, of []geom.BlockPos) bool {
	if !b.bus.Wants(event.KindBeingBuilt) {
		return true
	}
	return b.introducing(e, func() bool {
		x := event.BeingBuilt{ID: idOf(e), W: int32(l.Index), Of: of}
		b.bus.Fire(&x)
		return !x.Cancelled
	})
}

// Answers of the plugin API to a question.
const (
	denied = iota
	asUsual
	allowed
)

func (b beings) Sorting(e *entity.Entity, l *tick.Level, chest geom.BlockPos, st item.Stack, usual func() bool) bool {
	if !b.bus.Wants(event.KindGolemSorts) {
		return usual()
	}
	x := event.GolemSorts{ID: idOf(e), It: st, I: b.HolderOf(l, chest, true), Result: asUsual}
	b.bus.Fire(&x)
	return x.Result == allowed || x.Result == asUsual && usual()
}

func (b beings) Clashing(e, other *entity.Entity) bool {
	if !b.bus.Wants(event.KindClash) {
		return true
	}
	x := event.Clash{ID: idOf(e), Other: idOf(other)}
	b.bus.Fire(&x)
	return !x.Cancelled
}

func (b beings) Landing(e *entity.Entity, at geom.BlockPos, fallen *float64) bool {
	if !b.bus.Wants(event.KindLands) {
		return true
	}
	x := event.Lands{ID: idOf(e), W: b.worldOf(e), Block: at, Fallen: *fallen}
	b.bus.Fire(&x)
	*fallen = x.Fallen
	return !x.Cancelled
}

func (b beings) Aching(e *entity.Entity, effect registry.ID, level int32) bool {
	if !b.bus.Wants(event.KindEffectWorks) {
		return true
	}
	x := event.EffectWorks{ID: idOf(e), Effect: int32(effect), Level: level}
	b.bus.Fire(&x)
	return !x.Cancelled
}

func (b beings) Scuffing(e *entity.Entity, st item.Stack, points int32) int32 {
	if !b.bus.Wants(event.KindItemScuffs) {
		return points
	}
	x := event.ItemScuffs{ID: idOf(e), It: st, Points: points}
	if b.bus.Fire(&x); x.Cancelled {
		return 0
	}
	return x.Points
}

func (b beings) Drenching(bottle *entity.Entity, d *entities.Drench) bool {
	if !b.bus.Wants(event.KindWaterSplash) {
		return true
	}
	x := event.WaterSplash{ID: idOf(bottle), Hurts: idsOf(d.Hurts), Wets: idsOf(d.Wets), Quenches: idsOf(d.Quenches)}
	x.Struck, x.Block, x.Face = landing(bottle)
	b.bus.Fire(&x)
	d.Hurts, d.Wets, d.Quenches = b.beingsAmong(x.Hurts), b.beingsAmong(x.Wets), b.beingsAmong(x.Quenches)
	return !x.Cancelled
}

// beingsAmong returns the living beings among some entities that plugins have named.
func (a *API) beingsAmong(ids []int32) (list []*entity.Entity) {
	for _, id := range ids {
		if e, err := a.entity(id); err == nil && entities.LivingOf(e) != nil {
			list = append(list, e)
		}
	}
	return list
}
