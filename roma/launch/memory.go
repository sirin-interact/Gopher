package launch

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/sirin-interact/gopher/roma/vm"
)

// memory says how much of each area is in memory, where the system tells that.
func memory(m *vm.VM) string {
	f, err := os.Open("/proc/self/smaps")
	if err != nil {
		return ""
	}
	defer f.Close()
	sums := map[string]int{}
	var order []string
	add := func(name string, kib int) {
		if _, ok := sums[name]; !ok {
			order = append(order, name)
		}
		sums[name] += kib
	}
	areas, now := m.Areas(), ""
	for _, a := range areas {
		add(a.Name, 0)
	}
	s := bufio.NewScanner(f)
	for s.Scan() {
		l := strings.Fields(s.Text())
		var from, to uintptr
		if n, _ := fmt.Sscanf(l[0], "%x-%x", &from, &to); n == 2 {
			switch {
			case len(l) > 5 && strings.HasPrefix(l[5], "/"):
				now = "files"
			case strings.Contains(l[1], "x"):
				now = "code"
			case len(l) > 5 && strings.HasPrefix(l[5], "[anon: Go: heap"):
				now = "Go heap"
			case len(l) > 5 && strings.HasPrefix(l[5], "[anon: Go"):
				now = "Go other"
			case from>>32 == 0xc0:
				now = "Go heap"
			default:
				now = "other"
			}
			for _, a := range areas {
				if a.From <= from && from < a.To {
					now = a.Name
				}
			}
			continue
		}
		var kib int
		if l[0] == "Rss:" {
			fmt.Sscan(l[1], &kib)
			add(now, kib)
		}
	}
	var b strings.Builder
	b.WriteString("in memory:")
	for _, n := range order {
		fmt.Fprintf(&b, " %s %d MiB,", n, sums[n]>>10)
	}
	return strings.TrimSuffix(b.String(), ",") + "\n"
}
