package publish

import "github.com/sirin-interact/gopher/internal/domain/entity"

// Sight is an entity that a client would see from now on, or that it sees no more.
type Sight struct {
	Entity *entity.Entity
	On     bool
}

// wait is an entity that a client does not see although it is close enough.
type wait struct {
	t    *tracked
	over bool // somebody has allowed it
}

// Sights returns what has happened since the last call while Publisher.Asks was set. Whatever comes into sight waits for Admit.
func (v *Viewer) Sights() []Sight {
	list := v.sights
	v.sights = nil
	return list
}

// Admit shows an entity that waits. Without it, the client does not see the entity until it comes closer the next time.
func (v *Viewer) Admit(id entity.UUID) {
	if x, ok := v.waits[id]; ok {
		x.over = true
		v.waits[id], v.turned = x, true
	}
}

// AdmitAll shows everything that waits.
func (v *Viewer) AdmitAll() {
	if v.sights = nil; len(v.waits) > 0 {
		v.waits, v.turned = nil, true
	}
}

// Ignores reports whether the client must have nothing to do with an entity, because it is hidden or was not admitted.
func (v *Viewer) Ignores(id entity.UUID) bool { return v.Hides(id) || v.waiting(id) }

func (v *Viewer) waiting(id entity.UUID) bool {
	x, waits := v.waits[id]
	return waits && !x.over
}

// asks makes an entity wait, unless it has been admitted.
func (v *Viewer) asks(t *tracked) bool {
	id := t.entity.UUID
	if _, waits := v.waits[id]; waits {
		delete(v.waits, id)
		return false
	}
	if v.waits == nil {
		v.waits = map[entity.UUID]wait{}
	}
	v.waits[id] = wait{t: t}
	v.sights = append(v.sights, Sight{t.entity, true})
	return true
}

// lose forgets who waits and is too far away by now.
func (v *Viewer) lose() {
	for id, x := range v.waits {
		if !v.near(x.t) {
			delete(v.waits, id)
		}
	}
}
