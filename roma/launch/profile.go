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

// profile writes where Go spends its time to a file, and to a second one which methods were seen running
// most often.
func profile(m *vm.VM, file string) (stop func(), err error) {
	f, err := os.Create(file)
	if err != nil {
		return nil, err
	}
	if err := pprof.StartCPUProfile(f); err != nil {
		f.Close()
		return nil, err
	}
	seen, all := map[string]int{}, 0
	end, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-end:
				return
			case <-time.After(time.Millisecond):
				m.Sample(func(name string) { seen[name]++; all++ })
			}
		}
	}()
	return func() {
		close(end)
		<-done
		pprof.StopCPUProfile()
		f.Close()
		out, err := os.Create(file + ".txt")
		if err != nil {
			return
		}
		defer out.Close()
		for i, k := range slices.SortedFunc(maps.Keys(seen), func(a, b string) int { return seen[b] - seen[a] }) {
			if i == 80 {
				break
			}
			fmt.Fprintf(out, "%5.1f%% %s\n", float64(seen[k])*100/float64(all), k)
		}
	}, nil
}
