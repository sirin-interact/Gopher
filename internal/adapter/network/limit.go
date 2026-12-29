package network

import (
	"container/list"
	"context"
	"encoding/binary"
	"maps"
	"net/netip"
	"sync"
	"time"
)

const (
	limiterSlots = 8
	packetWeight = 8 << 10 // larger packets count more than once
)

// limiter counts packets in a sliding window.
type limiter struct {
	slot   time.Duration
	most   int
	total  int
	at     int64
	counts [limiterSlots]int
}

func newLimiter(rate float64, interval time.Duration) *limiter {
	return &limiter{slot: interval / limiterSlots, most: int(rate * interval.Seconds())}
}

func (l *limiter) allow(now time.Duration, size int) bool {
	if l.most <= 0 || l.slot <= 0 {
		return true
	}
	at := int64(now / l.slot)
	for range min(at-l.at, limiterSlots) {
		l.at++
		l.total -= l.counts[l.at%limiterSlots]
		l.counts[l.at%limiterSlots] = 0
	}
	l.at = at
	weight := 1 + size/packetWeight
	l.counts[at%limiterSlots] += weight
	l.total += weight
	return l.total <= l.most
}

// kinds are the limits of single kinds of packets, by their number.
type kinds []kind

type kind struct {
	limit *limiter // nil without one
	drop  bool
}

func newKinds(rules map[int32]Rule) (list kinds) {
	for id, r := range rules {
		if id < 0 || id > mostKinds {
			continue
		}
		for len(list) <= int(id) {
			list = append(list, kind{})
		}
		list[id] = kind{newLimiter(r.Rate, r.Interval), r.Drop}
	}
	return list
}

const mostKinds = 1 << 10

// allow also reports whether a packet that is not allowed is only left out.
func (k kinds) allow(now time.Duration, packet []byte) (ok, drop bool) {
	id, n := binary.Uvarint(packet)
	if n <= 0 || id >= uint64(len(k)) || k[id].limit == nil {
		return true, false
	}
	return k[id].limit.allow(now, len(packet)), k[id].drop
}

// customer returns the addresses that belong to the same client.
func customer(addr netip.Addr) netip.Prefix {
	bits := 32
	if addr.Is6() {
		bits = 64
	}
	p, _ := addr.Prefix(bits)
	return p
}

// quota limits how many connections of one address may be logging in at the same time.
type quota struct {
	most int

	mu   sync.Mutex
	open map[netip.Prefix]int
}

func (q *quota) enter(addr netip.Addr) bool {
	if q.most <= 0 || addr.IsLoopback() {
		return true
	}
	who := customer(addr)
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.open[who] >= q.most {
		return false
	}
	if q.open == nil {
		q.open = map[netip.Prefix]int{}
	}
	q.open[who]++
	return true
}

// leave follows every enter that returned true.
func (q *quota) leave(addr netip.Addr) {
	if q.most <= 0 || addr.IsLoopback() {
		return
	}
	who := customer(addr)
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.open[who]--; q.open[who] == 0 {
		delete(q.open, who)
	}
}

// throttle remembers when an address tried to log in.
type throttle struct {
	wait time.Duration

	mu    sync.Mutex
	last  map[netip.Prefix]time.Duration
	swept time.Duration
}

func (t *throttle) allow(addr netip.Addr, now time.Duration) bool {
	if t.wait <= 0 || addr.IsLoopback() {
		return true
	}
	who := customer(addr)
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.last == nil {
		t.last = map[netip.Prefix]time.Duration{}
	}
	if now-t.swept > t.wait {
		maps.DeleteFunc(t.last, func(_ netip.Prefix, at time.Duration) bool { return now-at >= t.wait })
		t.swept = now
	}
	at, seen := t.last[who]
	t.last[who] = now
	return !seen || now-at >= t.wait
}

// strangers are the connections of which nobody knows yet who it is, the longest waiting first.
type strangers struct {
	mu      sync.Mutex
	waiting list.List // of *stranger
}

type stranger struct {
	of    *strangers
	place *list.Element
	leave context.CancelCauseFunc
}

func (s *strangers) enter(leave context.CancelCauseFunc) *stranger {
	s.mu.Lock()
	defer s.mu.Unlock()
	x := &stranger{of: s, leave: leave}
	x.place = s.waiting.PushBack(x)
	return x
}

// Known is called when a login has a name, or is over.
func (x *stranger) Known() {
	x.of.mu.Lock()
	defer x.of.mu.Unlock()
	x.of.waiting.Remove(x.place)
}

// makeRoom ends the connection that waits the longest, if there is one.
func (s *strangers) makeRoom() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	first := s.waiting.Front()
	if first == nil {
		return false
	}
	s.waiting.Remove(first).(*stranger).leave(errNoRoom)
	return true
}
