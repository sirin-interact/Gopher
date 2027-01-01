package entities

import "github.com/sirin-interact/gopher/internal/domain/entity"

// ranged is how the classes of mobs shoot that hit from afar.
var ranged = map[string]func(*Entities, *entity.Entity, *Mob, *deed){
	"AbstractSkeleton": shootsArrow, "Illusioner": shootsArrow, "Witch": witchHurls, "SnowGolem": snowGolemShoots, "Drowned": drownedHurls, "Llama": llamaShoots,
}

// Fires lets a mob shoot at somebody at once. force is how far a bow is drawn, up to 1. It returns false for one that cannot.
func (s *Entities) Fires(e, at *entity.Entity, force float32) bool {
	m, ok := e.Logic.(*Mob)
	if !ok || !alive(e) || m.Dead() || !alive(at) || s.roomOf(at) != s.roomOf(e) {
		return false
	}
	for class, shoots := range ranged {
		if !s.Types.Info(e.Type).Is(class) {
			continue
		}
		d := deed{other: at.ID}
		if class == "AbstractSkeleton" || class == "Illusioner" {
			d.n = min(max(force, 0), 1)
		}
		shoots(s, e, m, &d)
		return true
	}
	return false
}

// Rams sends a goat into somebody. It returns false for other mobs.
func (s *Entities) Rams(e, into *entity.Entity) bool {
	m, ok := e.Logic.(*Mob)
	if !ok || !alive(into) {
		return false
	}
	x, ok := m.Nature.(*Goat)
	if ok {
		x.sent = into.ID
	}
	return ok
}

// AimBullet sends the bullet of a shulker after somebody, or lets it fall when to is nil. It returns false for everything else.
func (s *Entities) AimBullet(e, to *entity.Entity) bool {
	x, ok := e.Logic.(*Projectile)
	if !ok || !s.Types.Info(e.Type).Is("ShulkerBullet") {
		return false
	}
	if to != nil {
		shulkerBulletAims(e, x, to.ID, to.UUID)
	} else if x.prey = 0; e.Extra != nil {
		e.Extra.Delete(savedAim)
	}
	return true
}

// BulletTarget returns whom the bullet of a shulker follows, or nil.
func (s *Entities) BulletTarget(e *entity.Entity) *entity.Entity {
	x, ok := e.Logic.(*Projectile)
	if r := s.roomOf(e); ok && r != nil {
		return r.ents.ByID(x.prey)
	}
	return nil
}
