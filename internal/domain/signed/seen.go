package signed

import (
	"encoding/binary"
	"slices"
)

// Seen is how a client says which messages it has shown, in the order in which it got them.
type Seen struct {
	Passed int32  // how many messages came since it said this last
	Shown  uint32 // which of the last Width it has shown, the oldest first
	Sum    int8   // 0 when it does not say
}

// Window knows the last messages that a client got, as far as the client has not told that there were newer ones.
type Window struct {
	list []pane
	last *Signature
}

type pane struct {
	signature *Signature // nil for a message that the client has not shown
	shown     bool       // the client has said so
}

// Add notes a message that is on its way to the client.
func (w *Window) Add(s *Signature) {
	if w.last != nil && *w.last == *s {
		return // a client notes it only once
	}
	w.open()
	w.list, w.last = append(w.list, pane{signature: s}), s
}

func (w *Window) open() {
	if w.list == nil {
		w.list = make([]pane, Width, 2*Width)
	}
}

// Waiting returns how many messages the client has not told anything about.
func (w *Window) Waiting() int { return max(len(w.list)-Width, 0) }

// Pass moves the window on. It returns false when the client cannot have got as many messages.
func (w *Window) Pass(n int32) bool {
	if n < 0 || int(n) > w.Waiting() {
		return false
	}
	w.list = slices.Delete(w.list, 0, int(n))
	return true
}

// Take returns the messages that a client has seen, false when that is not possible.
func (w *Window) Take(s Seen) (list []*Signature, ok bool) {
	if !w.Pass(s.Passed) {
		return nil, false
	}
	w.open()
	for i := range w.list[:Width] {
		p := &w.list[i]
		if s.Shown>>i&1 == 0 {
			if p.shown {
				return nil, false
			}
			*p = pane{}
			continue
		}
		if p.signature == nil {
			return nil, false
		}
		p.shown = true
		list = append(list, p.signature)
	}
	return list, s.Sum == 0 || s.Sum == Sum(list)
}

// Sum is a checksum that is never 0.
func Sum(list []*Signature) int8 {
	sum := int32(1)
	for _, s := range list {
		own := int32(1)
		for _, b := range s {
			own = 31*own + int32(int8(b))
		}
		sum = 31*sum + own
	}
	if int8(sum) == 0 {
		return 1
	}
	return int8(sum)
}

const remembered = 128

// Cache is what both ends of a connection remember of the last signatures, so that a number stands for each of them.
type Cache struct {
	count int
	heads [remembered]uint64 // the first bytes of the signatures, because comparing all takes long
	list  [remembered]*Signature
}

func head(s *Signature) uint64 { return binary.LittleEndian.Uint64(s[:8]) }

// Find returns -1 for a signature that the other end does not remember.
func (c *Cache) Find(s *Signature) int {
	h := head(s)
	for i, other := range c.heads[:c.count] {
		if other == h && *c.list[i] == *s {
			return i
		}
	}
	return -1
}

// At returns nil for a number that stands for nothing.
func (c *Cache) At(i int) *Signature {
	if i < 0 || i >= c.count {
		return nil
	}
	return c.list[i]
}

// Push remembers a message and what its sender had seen, the newest first.
func (c *Cache) Push(m *Message) {
	var fresh [Width + 1]*Signature
	n := 0
	for _, s := range slices.Backward(append(slices.Clip(m.Seen), m.Signature)) {
		if n < len(fresh) {
			fresh[n] = s
			n++
		}
	}
	old, heads, count := c.list, c.heads, c.count
	for i, s := range fresh[:n] {
		c.list[i], c.heads[i] = s, head(s)
	}
	at := n
	for i := 0; i < count && at < remembered; i++ {
		if !contains(fresh[:n], c.heads[:n], old[i], heads[i]) {
			c.list[at], c.heads[at] = old[i], heads[i]
			at++
		}
	}
	c.count = at
}

func contains(list []*Signature, heads []uint64, s *Signature, h uint64) bool {
	for i := range list {
		if heads[i] == h && *list[i] == *s {
			return true
		}
	}
	return false
}
