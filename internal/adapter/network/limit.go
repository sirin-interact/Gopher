package network

import (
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
	bits := 32
	if addr.Is6() {
		bits = 64 // one customer has all addresses behind it
	}
	who, err := addr.Prefix(bits)
	if err != nil {
		return true
	}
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
