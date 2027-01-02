package launch

import (
	"fmt"
	"maps"
	"os"
	"runtime/pprof"
	"slices"
	"time"

	"github.com/sirin-interact/gopher/roma/vm"
)

// profile writes where Go spends its time for a minute to a file, and to a second one which methods were seen running most often. It begins
// after as many seconds as ROMA_PROFILE_AFTER says. With the name of a thread in ROMA_PROFILE_BURSTS it looks more often, and a third file has
// what this thread did when it was busy for the longest time.
func profile(m *vm.VM, file string) (stop func(), err error) {
	f, err := os.Create(file)
	if err != nil {
		return nil, err
	}
	after, _ := time.ParseDuration(os.Getenv("ROMA_PROFILE_AFTER") + "s")
	seen, all := map[string]int{}, 0
	slow := map[string]int{}                                         // samples in the interpreter by thread
	threads, within := map[string]int{}, map[string]map[string]int{} // samples of each thread, and of the methods that were on its stack
	busy, every := bursts{thread: os.Getenv("ROMA_PROFILE_BURSTS")}, 3*time.Millisecond
	if busy.thread != "" {
		every = 300 * time.Microsecond
	}
	end, done := make(chan struct{}), make(chan struct{})
	write := func() {
		out, err := os.Create(file + ".txt")
		if err != nil {
			return
		}
		defer out.Close()
		if busy.thread != "" {
			if b, err := os.Create(file + ".bursts"); err == nil {
				busy.write(b)
				b.Close()
			}
		}
		fmt.Fprintln(out, all, "samples")
		table := func(l map[string]int, all, most int) {
			for i, k := range slices.SortedFunc(maps.Keys(l), func(a, b string) int { return l[b] - l[a] }) {
				if i == most {
					break
				}
				fmt.Fprintf(out, "%5.1f%% %s\n", float64(l[k])*100/float64(all), k)
			}
		}
		table(seen, all, 100)
		if n := m.Counts(); len(n) > 0 {
			fmt.Fprintln(out, "\ncalls of Go by compiled code")
			for i, k := range slices.SortedFunc(maps.Keys(n), func(a, b string) int { return n[b] - n[a] }) {
				if i == 60 {
					break
				}
				fmt.Fprintf(out, "%9d %s\n", n[k], k)
			}
		}
		fmt.Fprintln(out, "\nby thread")
		table(threads, all, 30)
		fmt.Fprintln(out, "\ninterpreted by thread")
		table(slow, all, 10)
		for i, k := range slices.SortedFunc(maps.Keys(threads), func(a, b string) int { return threads[b] - threads[a] }) {
			if i == 3 {
				break
			}
			fmt.Fprintln(out, "\nwithin", k)
			table(within[k], threads[k], 120)
		}
	}
	go func() {
		defer close(done)
		select {
		case <-end:
			return
		case <-time.After(after):
		}
		if err := pprof.StartCPUProfile(f); err != nil {
			return
		}
		m.ResetCounts()
		begin, last := time.Now(), time.Now()
		for {
			select {
			case <-end:
				return
			case <-time.After(every):
			}
			m.Sample(func(thread string, stack []*vm.Method, compiled bool) {
				if thread == busy.thread {
					busy.sample(stack, compiled)
				}
				name := stack[0].String()
				if !compiled {
					name += " (interpreted)"
					slow[thread]++
				}
				seen[name]++
				all++
				if threads[thread]++; within[thread] == nil {
					within[thread] = map[string]int{}
				}
				for i, m := range stack {
					if !slices.Contains(stack[:i], m) {
						within[thread][m.String()]++
					}
				}
			})
			busy.idle()
			if time.Since(last) > 3*time.Second { // the program may be killed
				write()
				last = time.Now()
			}
			if time.Since(begin) > time.Minute { // enough
				pprof.StopCPUProfile()
				write()
				return
			}
		}
	}()
	return func() {
		close(end)
		<-done
		pprof.StopCPUProfile()
		f.Close()
		write()
	}, nil
}
