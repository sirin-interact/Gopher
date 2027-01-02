package launch

import (
	"fmt"
	"io"
	"maps"
	"slices"
	"time"

	"github.com/sirin-interact/gopher/roma/vm"
)

// bursts finds the times when one thread had much to do at once: the slow ticks of a server.
type bursts struct {
	thread  string
	now     *burst
	longest []*burst // the first is the longest
}

type burst struct {
	begin, last time.Time
	samples     int
	own, within map[string]int
}

const burstsKept = 30

func (b *bursts) sample(stack []*vm.Method, compiled bool) {
	t := time.Now()
	if b.now == nil {
		b.now = &burst{begin: t, own: map[string]int{}, within: map[string]int{}}
	}
	n := b.now
	n.last = t
	n.samples++
	name := stack[0].String()
	if !compiled {
		name += " (interpreted)"
	}
	n.own[name]++
	for i, m := range stack {
		if !slices.Contains(stack[:i], m) {
			n.within[m.String()]++
		}
	}
}

// idle is called when the thread was not seen running.
func (b *bursts) idle() {
	n := b.now
	if n == nil || time.Since(n.last) < time.Millisecond {
		return
	}
	b.now = nil
	b.longest = append(b.longest, n)
	slices.SortFunc(b.longest, func(x, y *burst) int { return int(y.last.Sub(y.begin) - x.last.Sub(x.begin)) })
	b.longest = b.longest[:min(len(b.longest), burstsKept)]
}

func (b *bursts) write(w io.Writer) {
	for _, n := range b.longest {
		fmt.Fprintf(w, "\n%s %v, %d samples\n", n.begin.Format("15:04:05.000"), n.last.Sub(n.begin).Round(10*time.Microsecond), n.samples)
		for i, l := range []map[string]int{n.own, n.within} {
			for k, m := range slices.SortedFunc(maps.Keys(l), func(x, y string) int { return l[y] - l[x] }) {
				if k == []int{8, 45}[i] || i == 1 && l[m] == n.samples && k > 45 {
					break
				}
				fmt.Fprintf(w, "%s%3d %s\n", []string{"  own ", "      "}[i], l[m], m)
			}
		}
	}
}
