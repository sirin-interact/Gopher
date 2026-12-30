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

// places are those of connections that are logging in. Whoever is not known yet has to go when somebody else needs his.
type places struct {
	mu        sync.Mutex
	taken     int
	strangers list.List // of *place, the longest waiting first
}

type place struct {
	in       *places
	leave    context.CancelCauseFunc
	stranger *list.Element
	lost     bool
}

// take returns nil when players have all places. Otherwise leave gets called if somebody else needs this one.
func (p *places) take(most int, leave context.CancelCauseFunc) *place {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.taken < most {
		p.taken++
	} else {
		first := p.strangers.Front()
		if first == nil {
			return nil
		}
		x := p.strangers.Remove(first).(*place)
		x.lost = true
		x.leave(errNoRoom)
	}
	x := &place{in: p, leave: leave}
	x.stranger = p.strangers.PushBack(x)
	return x
}

func (p *places) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.taken
}

// Known is called when a login has a name.
func (x *place) Known() {
	x.in.mu.Lock()
	defer x.in.mu.Unlock()
	x.in.strangers.Remove(x.stranger)
}

// free is called once, when a login is over.
func (x *place) free() {
	x.leave(nil)
	x.in.mu.Lock()
	defer x.in.mu.Unlock()
	x.in.strangers.Remove(x.stranger)
	if !x.lost {
		x.in.taken--
	}
}
