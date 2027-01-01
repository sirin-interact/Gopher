package plugapi

import (
	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
)

// What items in the hand do.

func (b beings) Bucketing(p *entities.Player, e *entity.Entity, bucket item.Stack, into *item.Stack, off bool) bool {
	if !b.bus.Wants(event.KindBucketEntity) {
		return true
	}
	x := event.BucketEntity{P: idOf(p.Entity), ID: idOf(e), It: bucket, Made: *into, Hand: handOf(off)}
	b.bus.Fire(&x)
	return !x.Cancelled
}

// Milking is the event of a bucket that is filled at the feet of the animal.
func (b beings) Milking(p *entities.Player, e *entity.Entity, bucket item.Stack, full *item.Stack, off bool) bool {
	if !b.bus.Wants(event.KindPlayerBucket) {
		return true
	}
	at := blockAt(e.Body.Pos)
	x := event.PlayerBucket{P: idOf(p.Entity), Block: at, Clicked: at, Face: noFace, Fill: true, Bucket: bucket, Hand: handOf(off), Result: *full}
	b.bus.Fire(&x)
	*full = x.Result
	return !x.Cancelled
}

func (b beings) Smashing(e, target *entity.Entity, weapon item.Stack, usual bool) bool {
	if !b.bus.Wants(event.KindSmashAttack) {
		return usual
	}
	x := event.SmashAttack{ID: idOf(e), Target: idOf(target), It: weapon, Usual: usual, Result: uint8(ResultDefault)}
	b.bus.Fire(&x)
	switch Result(x.Result) {
	case ResultAllow:
		return true
	case ResultDeny:
		return false
	}
	return usual
}

func (b beings) Spinning(e, target *entity.Entity) bool {
	if !b.bus.Wants(event.KindSpinAttack) {
		return true
	}
	x := event.SpinAttack{ID: idOf(e), Target: idOf(target)}
	b.bus.Fire(&x)
	return !x.Cancelled
}

func (b beings) Whirling(p *entities.Player, st item.Stack, v geom.Vec3) bool {
	if !b.bus.Wants(event.KindRiptide) {
		return true
	}
	x := event.Riptide{P: idOf(p.Entity), It: st, V: v}
	b.bus.Fire(&x)
	return !x.Cancelled
}
