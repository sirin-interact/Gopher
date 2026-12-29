package plugapi

import (
	"fmt"
	"sync"

	"github.com/sirin-interact/gopher/internal/domain/key"
)

// Structures are blocks and entities that can be put down anywhere.
type Structures interface {
	// File returns the file of a structure that is not in the world folder, or nil.
	File(name key.Key) []byte
	// Register keeps a structure in memory. Without a file it forgets what it knows about the one in the world folder.
	Register(name key.Key, file []byte) error
	// Renew brings a file up to date, or returns nothing when it is good as it is. Any goroutine but that of the ticks.
	Renew(file []byte) ([]byte, error)
}

// StructureGet returns the file of a structure that datapacks or the game have, or that is only in memory.
func (o ops) StructureGet(name string) (*[]byte, error) {
	if o.api.game.Structures == nil {
		return nil, ErrUnsupported
	}
	if file := o.api.game.Structures.File(key.Key(name)); file != nil {
		return &file, nil
	}
	return nil, nil
}

func (o ops) StructurePut(name string, file *[]byte) error {
	if o.api.game.Structures == nil {
		return ErrUnsupported
	}
	var content []byte
	if file != nil {
		content = *file
	}
	if err := o.api.game.Structures.Register(key.Key(name), content); err != nil {
		return fmt.Errorf("%w: %w", ErrArgument, err)
	}
	return nil
}

// chores are things that plugins wait for by asking again and again, so that the server can answer their other questions meanwhile.
type chores struct {
	mu   sync.Mutex
	last int64
	open map[int64]*chore
}

type chore struct {
	done   chan struct{}
	result []byte
	err    error
}

// begin runs work on a goroutine of its own.
func (c *chores) begin(work func() ([]byte, error)) int64 {
	x := &chore{done: make(chan struct{})}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.open == nil {
		c.open = map[int64]*chore{}
	}
	c.last++
	c.open[c.last] = x
	go func() {
		defer close(x.done)
		x.result, x.err = work()
	}()
	return c.last
}

// ask returns the result once.
func (c *chores) ask(ticket int64) (result []byte, done bool, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	x := c.open[ticket]
	if x == nil {
		return nil, false, fmt.Errorf("%w: nobody works on %d", ErrArgument, ticket)
	}
	select {
	case <-x.done:
		delete(c.open, ticket)
		return x.result, true, x.err
	default:
		return nil, false, nil
	}
}

func (o ops) StructureRenew(ticket int64, file []byte) (r Renewal, err error) {
	s := o.api.game.Structures
	if s == nil {
		return r, ErrUnsupported
	}
	if ticket == 0 {
		content := append([]byte{}, file...)
		return Renewal{Ticket: o.api.chores.begin(func() ([]byte, error) { return s.Renew(content) })}, nil
	}
	r.Ticket = ticket
	r.File, r.Done, err = o.api.chores.ask(ticket)
	return r, err
}
