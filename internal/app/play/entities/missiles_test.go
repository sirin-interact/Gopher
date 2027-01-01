package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// TestWhomShotsCanHit asks an arrow and a hook about those around them.
func TestWhomShotsCanHit(t *testing.T) {
	b, _, p, _ := pond(t, "")
	q, _ := b.join("Bert", 20.5, 64, 0.5)
	cow, _ := b.put("cow", 20.5, 64, -5.5)
	pig, _ := b.put("pig", 20.5, 64, -10.5)
	drop := b.DropItem(b.level, geom.Vec3{X: 20.5, Y: 64, Z: -15.5}, geom.Vec3{}, b.stack("stone", 1), 10)
	up := Shot{Kind: b.known.arrow, By: p.Entity, At: geom.Vec3{X: 0.5, Y: 65.5, Z: 0.5}, Way: geom.Vec3{Y: 1}, Force: 2, Pierce: 2}
	arrow := b.Shoot(b.level, up)
	can := func(what string, o *entity.Entity, want bool) {
		t.Helper()
		equal(t, what, b.CanHit(arrow, o), want)
	}
	can("a cow before it has left its shooter", cow, false)
	b.pass(4)
	can("a cow", cow, true)
	can("its shooter", p.Entity, true)
	can("another player", q.Entity, true)
	can("an item", drop, false)
	can("itself", arrow, false)
	b.SetMode(q, Spectator)
	can("a spectator", q.Entity, false)
	x := arrow.Logic.(*Projectile)
	x.struck = append(x.struck, pig.ID)
	can("one that it has gone through", pig, false)
	b.Kill(cow)
	can("a dead one", cow, false)
	equal(t, "a pig hits", b.CanHit(pig, p.Entity), false)
	up.By = nil
	equal(t, "one that nobody has shot", b.CanHit(b.Shoot(b.level, up), pig), true)

	b.UseItem(p, false)
	hook, _ := b.bobber(p)
	equal(t, "a hook gets a pig", b.CanHit(hook, pig), true)
	equal(t, "a hook gets an item", b.CanHit(hook, drop), true)
	equal(t, "a hook gets its owner", b.CanHit(hook, p.Entity), false)
}
