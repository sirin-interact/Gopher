package network

import (
	"net/netip"
	"testing"
	"time"
)

func TestLimiter(t *testing.T) {
	const rate, interval = 500, 7 * time.Second
	survives := func(perSecond, size int) time.Duration {
		l := newLimiter(rate, interval)
		start := time.Hour + 123*time.Millisecond
		for at := time.Duration(0); at < time.Minute; at += time.Second / time.Duration(perSecond) {
			if !l.allow(start+at, size) {
				return at
			}
		}
		return time.Minute
	}
	if got := survives(rate-1, 100); got != time.Minute {
		t.Errorf("a client below the limit was stopped after %v", got)
	}
	if got := survives(rate*5/4, 100); got > interval {
		t.Errorf("a client above the limit was stopped after %v", got)
	}
	if got := survives(100, 100_000); got > interval {
		t.Errorf("large packets were stopped after %v", got)
	}
	l := newLimiter(rate, interval)
	for i := range int(rate * interval.Seconds()) {
		if !l.allow(time.Second, 0) {
			t.Fatalf("a burst ended after %d packets", i)
		}
	}
	if l.allow(2*time.Second, 0) {
		t.Error("a burst above the limit was accepted")
	}
	if !l.allow(time.Hour, 0) {
		t.Error("the limiter does not forget")
	}
	for _, off := range []*limiter{newLimiter(0, interval), newLimiter(rate, 0), newLimiter(-1, interval)} {
		for range 10_000 {
			if !off.allow(0, 1<<20) {
				t.Fatal("a limiter without a limit refused")
			}
		}
	}
}

func TestLimiterStopsClient(t *testing.T) {
	o := options(t, false)
	o.PacketRate, o.PacketInterval = 10, time.Second
	n, d := newNetwork(t, o), newDoor()
	start(t, n, d)
	c, player := connect(t, n, d, false)
	for range 30 {
		c.add(sentIgnored, nil)
	}
	c.flush()
	c.wantDisconnect(t, "disconnect.exceeded_packet_rate")
	wantReason(t, receive(t, player.closed, "end"), errRate)
}

func TestLimiterDropsPackets(t *testing.T) {
	o := options(t, false)
	o.PacketRate, o.PacketInterval, o.DropPackets = 10, time.Second, true
	n, d := newNetwork(t, o), newDoor()
	start(t, n, d)
	c, player := connect(t, n, d, false)
	for range 30 {
		c.add(sentIgnored, nil)
	}
	c.flush()
	select {
	case <-player.closed:
		t.Error("the connection ended")
	case <-time.After(300 * time.Millisecond):
	}
}

func TestQuota(t *testing.T) {
	q := quota{most: 2}
	for _, step := range []struct {
		addr string
		want bool
	}{
		{"192.0.2.1", true}, {"192.0.2.1", true}, {"192.0.2.1", false}, {"192.0.2.2", true}, {"2001:db8::1", true}, {"2001:db8::2", true},
		{"2001:db8::3", false}, {"2001:db8:0:1::1", true}, {"127.0.0.1", true}, {"127.0.0.1", true}, {"127.0.0.1", true}, {"::1", true},
	} {
		if got := q.enter(netip.MustParseAddr(step.addr)); got != step.want {
			t.Errorf("%s: %v", step.addr, got)
		}
	}
	for _, addr := range []string{"192.0.2.1", "192.0.2.1", "192.0.2.2", "2001:db8::4", "2001:db8::1", "2001:db8:0:1::1", "127.0.0.1"} {
		q.leave(netip.MustParseAddr(addr))
	}
	if len(q.open) != 0 {
		t.Errorf("%v is left", q.open)
	}
	off := quota{most: -1}
	for range 100 {
		if !off.enter(netip.MustParseAddr("192.0.2.1")) {
			t.Fatal("refused without a limit")
		}
	}
}

func TestThrottle(t *testing.T) {
	x := throttle{wait: 4 * time.Second}
	for _, step := range []struct {
		addr string
		at   time.Duration
		want bool
	}{
		{"192.0.2.1", 0, true}, {"192.0.2.2", time.Second, true}, {"192.0.2.1", 3 * time.Second, false}, {"192.0.2.1", 6 * time.Second, false},
		{"192.0.2.1", 10 * time.Second, true}, {"127.0.0.1", 10 * time.Second, true}, {"127.0.0.1", 10 * time.Second, true},
		{"2001:db8::1", 10 * time.Second, true}, {"2001:db8::2", 10 * time.Second, false}, {"2001:db8:0:1::1", 10 * time.Second, true},
	} {
		if got := x.allow(netip.MustParseAddr(step.addr), step.at); got != step.want {
			t.Errorf("%s at %v: %v", step.addr, step.at, got)
		}
	}
	x.allow(netip.MustParseAddr("192.0.2.3"), time.Hour)
	if len(x.last) != 1 {
		t.Errorf("%d addresses kept", len(x.last))
	}
	off := throttle{}
	if !off.allow(netip.MustParseAddr("192.0.2.1"), 0) || !off.allow(netip.MustParseAddr("192.0.2.1"), 0) {
		t.Error("throttled although it is off")
	}
}

func TestLimitsOfKinds(t *testing.T) {
	k := newKinds(map[int32]Rule{3: {Rate: 5, Interval: 4 * time.Second, Drop: true}, 200: {Rate: 1, Interval: time.Second}, 5: {}, -1: {Rate: 1}, 1 << 20: {Rate: 1}})
	drops := func(packet ...byte) (n int, drop bool) {
		for range 30 {
			ok, dropped := k.allow(time.Second, packet)
			if !ok {
				n, drop = n+1, dropped
			}
		}
		return n, drop
	}
	if n, drop := drops(3, 9); n != 10 || !drop {
		t.Errorf("%d packets of 30 are refused, dropped: %v", n, drop)
	}
	if n, drop := drops(200, 1); n != 29 || drop {
		t.Errorf("%d packets of 30 are refused, dropped: %v", n, drop)
	}
	for _, packet := range [][]byte{{5}, {4}, {201, 1}, {}, {255, 255, 255, 255, 255, 255, 255, 255, 255, 255, 255}} {
		if n, _ := drops(packet...); n != 0 {
			t.Errorf("%v: %d packets are refused", packet, n)
		}
	}
}
