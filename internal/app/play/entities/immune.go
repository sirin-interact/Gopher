package entities

import "github.com/sirin-interact/gopher/internal/domain/nbt"

const (
	immuneSince = 5023 // the version of data since which beings can be out of harm's way for a while
	savedImmune = "invulnerable_time"
)

// spare keeps a being from harm for some ticks after it has appeared. In older versions hits count as if another one had just come
// before them, which did nothing.
func (s *Entities) spare(m *Mob, ticks int32) {
	if s.data.Version.Data < immuneSince {
		m.pause = ticks
		return
	}
	m.immune = ticks
}

func (m *Mob) saveImmune(c *nbt.Compound, age int32) {
	if left := m.immune - age; left > 0 {
		c.Put(savedImmune, left)
	} else {
		c.Delete(savedImmune)
	}
}
