package encounters

import "github.com/sirin-interact/gopher/internal/domain/geom"

const (
	arenaActive = 7 // chunks to each side that run
	arenaLoaded = arenaActive + 1
)

// arena is land that is kept running around a fight. As long as it is not ready nobody can tell what is missing there.
type arena struct {
	at    geom.ChunkPos
	free  func()
	ready bool
}

// hold has to be called every now and then. It lets go of the land when nobody is near.
func (a *arena) hold(s *Service, l *land, near bool) {
	if !near {
		if a.ready = false; a.free != nil {
			a.free()
			a.free = nil
		}
		return
	}
	if a.free == nil && s.env.Hold != nil {
		a.free = s.env.Hold(l.Level, a.at, arenaLoaded, arenaActive)
	}
	a.look(s, l)
}

// look finds out whether all of the land runs, whoever keeps it.
func (a *arena) look(s *Service, l *land) {
	a.ready = true
	for x := -arenaActive; x <= arenaActive && a.ready; x++ {
		for z := -arenaActive; z <= arenaActive && a.ready; z++ {
			a.ready = s.runs(l, geom.ChunkPos{X: a.at.X + int32(x), Z: a.at.Z + int32(z)})
		}
	}
}

// move holds the land around another chunk. The fight goes on until the next look finds out whether that runs.
func (a *arena) move(s *Service, l *land, to geom.ChunkPos) {
	if a.at == to {
		return
	}
	old := a.free
	if a.at, a.free = to, nil; old != nil {
		a.free = s.env.Hold(l.Level, to, arenaLoaded, arenaActive)
		old()
	}
}
