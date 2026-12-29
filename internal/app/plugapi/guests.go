package plugapi

import (
	"math"
	"sync"

	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// firstGuest and the numbers below it stand for those who send a command from outside, such as over RCON.
const firstGuest int32 = -3

// Command blocks have the numbers from firstBlock down. Each keeps its own for as long as it is one of the last mostBlocks that
// ran a command, because plugins may answer it later, or go on with what it wants.
const (
	firstBlock int32 = math.MinInt32 / 2
	mostBlocks       = 1 << 10
)

// guests are known to the plugins by a number of their own for each command, because plugins may answer it later and from any thread.
// Any goroutine may use them.
type guests struct {
	mu   sync.Mutex
	last int32
	by   map[int32]cmds.Sender

	blocks map[blockGuest]int32
	recent [mostBlocks]blockGuest // a ring
	next   int
	made   int32

	answered []*machinist // that somebody on another goroutine has said something to
}

type blockGuest struct {
	w  int32
	at geom.BlockPos
}

func (g *guests) enter(who cmds.Sender) int32 {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.last--; g.last > firstGuest || g.last <= firstBlock {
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
func (a *API) tellGuest(id int32, m text.Text, distant bool) {
	who := a.guests.find(id)
	if who == nil {
		if id <= firstBlock {
			return
		}
		who = a.game.Commands.Console()
	}
	if block, ok := who.(*machinist); ok && distant {
		a.guests.answer(block, m)
		return
	}
	who.Send(m)
}

// RemoteRun runs a line for somebody outside, who also hears what plugins say later, from any goroutine, until leave is called.
func (a *API) RemoteRun(who cmds.Sender, line string) (leave func()) {
	id := a.guests.enter(who)
	a.run(id, line, who.Send)
	return func() { a.guests.leave(id) }
}

// enterBlock is enter for a command block, which stays.
func (g *guests) enterBlock(who *machinist) int32 {
	at := who.Place()
	k := blockGuest{int32(at.Level.Index), at.Block}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.by == nil {
		g.by = map[int32]cmds.Sender{}
	}
	if g.blocks == nil {
		g.blocks = map[blockGuest]int32{}
	}
	id, known := g.blocks[k]
	if !known {
		old := &g.recent[g.next]
		if gone, ok := g.blocks[*old]; ok {
			delete(g.by, gone)
			delete(g.blocks, *old)
		}
		*old, g.next = k, (g.next+1)%mostBlocks
		id = firstBlock - g.made
		g.made = (g.made + 1) % -(firstBlock + 1)
		g.blocks[k] = id
	}
	g.by[id] = who
	return id
}

// forgetWorld lets the blocks of a world go.
func (g *guests) forgetWorld(w int32) {
	g.mu.Lock()
	defer g.mu.Unlock()
	for k, id := range g.blocks {
		if k.w == w {
			delete(g.by, id)
			delete(g.blocks, k)
		}
	}
}

// answer keeps what a plugin says to a command block on a goroutine of its own.
func (g *guests) answer(to *machinist, m text.Text) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if to.late == nil {
		g.answered = append(g.answered, to)
	}
	to.late = &m
}

// deliver hands the blocks what answer has kept.
func (g *guests) deliver() {
	g.mu.Lock()
	defer g.mu.Unlock()
	for i, m := range g.answered {
		m.Send(*m.late)
		m.late, g.answered[i] = nil, nil
	}
	g.answered = g.answered[:0]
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
