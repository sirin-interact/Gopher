package plugapi

import (
	"math"
	"sync"

	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// firstGuest and the numbers below it stand for those who send a command from outside, such as over RCON.
const firstGuest int32 = -3

// guests are known to the plugins by a number of their own for each command, because plugins may answer it later and from any thread.
// Any goroutine may use them.
type guests struct {
	mu   sync.Mutex
	last int32
	by   map[int32]cmds.Sender
}

func (g *guests) enter(who cmds.Sender) int32 {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.last--; g.last > firstGuest || g.last == math.MinInt32 {
		g.last = firstGuest
	}
	if g.by == nil {
		g.by = map[int32]cmds.Sender{}
	}
	g.by[g.last] = who
	return g.last
}

func (g *guests) leave(id int32) {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.by, id)
}

func (g *guests) find(id int32) cmds.Sender {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.by[id]
}

// tellGuest writes to the console what comes when a guest does not listen any more.
func (a *API) tellGuest(id int32, m text.Text) {
	who := a.guests.find(id)
	if who == nil {
		who = a.game.Commands.Console()
	}
	who.Send(m)
}

// RemoteRun runs a line for somebody outside, who also hears what plugins say later, from any goroutine, until leave is called.
func (a *API) RemoteRun(who cmds.Sender, line string) (leave func()) {
	id := a.guests.enter(who)
	a.run(id, line, who.Send)
	return func() { a.guests.leave(id) }
}

// enterAs is enter for somebody who has a number already.
func (g *guests) enterAs(id int32, who cmds.Sender) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.by == nil {
		g.by = map[int32]cmds.Sender{}
	}
	g.by[id] = who
}
