package game

import "github.com/sirin-interact/gopher/internal/app/tick"

const peoplePerItem = 32

// shareOut begins a system in which the workers first look for the people to whom nothing happens. It returns the number of items.
func (g *Game) shareOut() int {
	g.turn = append(g.turn[:0], g.people...)
	g.quiet = append(g.quiet[:0], make([]bool, len(g.turn))...)
	return (len(g.turn) + peoplePerItem - 1) / peoplePerItem
}

func (g *Game) each(item int, quiet func(*person) bool) {
	for i := item * peoplePerItem; i < min((item+1)*peoplePerItem, len(g.turn)); i++ {
		g.quiet[i] = quiet(g.turn[i])
	}
}

// evenings is the system at the end of the simulation, so that clients hear of everything that changed in this tick. The workers
// find out for whom there is nothing to do.
type evenings struct{ *Game }

func (evenings) Name() string { return "windows" }

func (g evenings) Items(*tick.Tick) int {
	g.settleCredits()
	return g.shareOut()
}

func (g evenings) Ahead(_ *tick.Tick, _, item int) { g.each(item, g.idles) }

func (g evenings) Run(*tick.Tick) {
	if len(g.turn) > 0 {
		g.progress.Begin(g.now)
	}
	for i, p := range g.turn { // a plugin may kick somebody
		if !g.quiet[i] {
			g.endTurn(p)
		}
	}
	clear(g.turn)
}

// idles reports whether endTurn has nothing to do for somebody, and changes nothing else than how long that goes on.
func (g *Game) idles(p *person) bool {
	return p.session != nil && !p.session.Gone() && p.camera.of == 0 && p.body.Vehicle == 0 && p.mount == 0 && !p.body.Strays() &&
		(!p.alive() || g.burns(p) == 0) && p.screen.Idle() && g.progress.Idles(p.body, g.now)
}

func (g *Game) endTurn(p *person) {
	if p.alive() {
		g.burnBeyond(p)
	}
	if p.body.Vehicle != 0 || p.mount != 0 {
		p.rode()
	}
	if p.session != nil && !p.session.Gone() {
		g.turnCamera(p)
	}
	if free := p.body.LooksFreely(); p.body.Placed() && p.alive() && p.session != nil && !p.session.Gone() {
		if free {
			p.session.PutFreely()
		} else {
			p.session.Put()
		}
	}
	if g.progress.Turn(p.body, g.now); !p.session.Gone() {
		every := uint64(max(g.land(p.session.Level()).settings.WindowPause, 1))
		if g.now%every == 0 {
			p.screen.Sync()
		} else {
			p.screen.Rest()
		}
	}
}
