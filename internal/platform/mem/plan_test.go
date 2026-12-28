package mem

import (
	"fmt"
	"math"
	"runtime/debug"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/platform/offheap"
)

func largestAccepted(limit int64) int64 {
	largest := int64(0)
	for heap := int64(heapStep); heap <= limit; heap += heapStep {
		if WithPlugins(limit, []string{"-Xmx" + jvmSize(heap)}, false).Heap == heap && limit-reserve(limit)-heap-overhead(heap) >= smallestCore {
			largest = heap
		}
	}
	return largest
}

func TestPlanTable(t *testing.T) {
	for _, c := range []struct {
		limit                               float64
		heap, core, goHeap, largest, forced int64
	}{
		{1, 256, 393, 265, 0, 256},
		{2, 512, 1151, 1023, 512, 512},
		{4, 1024, 2608, 2480, 2432, 1920},
		{6, 1536, 4062, 3934, 4352, 3072},
		{8, 2048, 5516, 5388, 6272, 4160},
		{16, 4096, 11332, 11204, 13888, 11008},
	} {
		t.Run(fmt.Sprintf("%.0fG", c.limit), func(t *testing.T) {
			limit := int64(c.limit * gib)
			p := WithPlugins(limit, nil, false)
			got := [...]int64{p.Heap / mib, p.Core / mib, p.HeapLimit(0) / mib, largestAccepted(limit) / mib,
				WithPlugins(limit, []string{"-Xmx100G"}, false).Heap / mib}
			want := [...]int64{c.heap, c.core, c.goHeap, c.largest, c.forced}
			if got != want {
				t.Fatalf("got %v, want %v", got, want)
			}
		})
	}
}

func TestPercentageIsCutWithAnExplanation(t *testing.T) {
	flags := []string{"-Xms128M", "-XX:MaxRAMPercentage=95.0", "-Dterminal.jline=false"}
	p := WithPlugins(4506*mib, flags, false)
	if want := []string{"-Xms128M", "-Dterminal.jline=false", "-Xmx2176M"}; !slices.Equal(p.Flags, want) {
		t.Errorf("flags %q, want %q", p.Flags, want)
	}
	want := `-XX:MaxRAMPercentage=95.0 asks for a 4.2G plugin heap, but this server may only use 4.4G in total.
Worlds, players and network live outside that heap and need at least 1.1G. Using -Xmx2176M for plugins instead.
Plugins need far less heap here than on Paper. Put -Xmx1024M in the start line to remove this message.`
	if got := strings.Join(p.Warnings, "\n"); got != want {
		t.Errorf("warnings:\n%s", got)
	}
	advised := WithPlugins(4506*mib, []string{"-Xmx1024M"}, false)
	if len(advised.Warnings) != 0 || advised.Heap != gib {
		t.Errorf("the advice leads to %+v", advised)
	}
}

func TestHeapFlags(t *testing.T) {
	const limit = 8 * gib
	for _, c := range []struct {
		name  string
		flags []string
		heap  int64
		want  []string
	}{
		{"accepted", []string{"-Xms1G", "-Xmx4G", "-XX:+UseG1GC"}, 4 * gib, []string{"-Xms1G", "-XX:+UseG1GC", "-Xmx4096M"}},
		{"last one wins", []string{"-Xmx1G", "-XX:MaxHeapSize=2g"}, 2 * gib, []string{"-Xmx2048M"}},
		{"size beats percentage", []string{"-Xmx1G", "-XX:MaxRAMPercentage=50"}, gib, []string{"-Xmx1024M"}},
		{"percentage", []string{"-XX:MaxRAMPercentage=25", "-XX:InitialRAMPercentage=25"}, 2 * gib, []string{"-Xmx2048M"}},
		{"initial size is cut too", []string{"-Xms10G", "-Xmx10G"}, 4160 * mib, []string{"-Xms4160M", "-Xmx4160M"}},
		{"initial size alone", []string{"-Xms3G"}, 2 * gib, []string{"-Xms2048M", "-Xmx2048M"}},
		{"other sizes the JVM checks against the largest", []string{"-Xmx10G", "-XX:SoftMaxHeapSize=9G", "-XX:MinHeapSize=8g", "-XX:InitialHeapSize=9G"}, 4160 * mib,
			[]string{"-XX:SoftMaxHeapSize=4160M", "-XX:MinHeapSize=4160M", "-XX:InitialHeapSize=4160M", "-Xmx4160M"}},
		{"odd size", []string{"-Xmx1500001k"}, 1500001 << 10, []string{"-Xmx1500001k"}},
		{"unreadable size stays for the JVM to reject", []string{"-Xmx4GB"}, 2 * gib, []string{"-Xmx4GB", "-Xmx2048M"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			given := slices.Clone(c.flags)
			p := WithPlugins(limit, c.flags, false)
			if p.Heap != c.heap || !slices.Equal(p.Flags, c.want) {
				t.Errorf("heap %d flags %q, want %d %q", p.Heap, p.Flags, c.heap, c.want)
			}
			if !slices.Equal(given, c.flags) {
				t.Errorf("the input changed to %q", c.flags)
			}
		})
	}
}

func TestKeepHeap(t *testing.T) {
	p := WithPlugins(8*gib, []string{"-Xmx8G"}, true)
	if p.Heap != 8*gib || len(p.Warnings) != 1 || p.HeapLimit(0) != smallestGo || p.ArenaLimit() != smallestArena {
		t.Fatalf("%+v", p)
	}
}

func TestSmallServersAreWarned(t *testing.T) {
	p := WithPlugins(gib, []string{"-Xmx1G"}, false)
	if last := p.Warnings[len(p.Warnings)-1]; last != "1.0G is very little for a server with plugins. Give it at least 2.0G." {
		t.Fatal(last)
	}
	for _, w := range p.Warnings {
		if strings.Contains(w, "in the start line") {
			t.Fatalf("no heap fits, but the message says %q", w)
		}
	}
	if p := WithPlugins(4*gib, nil, false); len(p.Warnings) != 0 {
		t.Fatalf("%q", p.Warnings)
	}
}

func TestHeapIsNeverRaised(t *testing.T) {
	for limit := int64(256 * mib); limit <= 4*gib; limit += 64 * mib {
		for asked := int64(32 * mib); asked < limit; asked += 32 * mib {
			if p := WithPlugins(limit, []string{"-Xmx" + jvmSize(asked)}, false); p.Heap > asked {
				t.Fatalf("limit %d: asked for %d and got %d", limit, asked, p.Heap)
			}
		}
	}
	if p := WithPlugins(gib, []string{"-Xmx256M"}, false); len(p.Warnings) != 1 {
		t.Fatalf("nothing was cut: %q", p.Warnings)
	}
}

func TestParseSize(t *testing.T) {
	for text, want := range map[string]int64{
		"1024": 1024, "1k": 1 << 10, "2K": 2 << 10, "512m": 512 * mib, "10G": 10 * gib, "1T": 1 << 40,
		"": 0, "G": 0, "-1G": 0, "4GB": 0, "1.5G": 0, "0": 0, "99999999999999999999": 0, "9999999T": 0,
	} {
		if got, ok := parseSize(text); got != want || ok != (want != 0) {
			t.Errorf("parseSize(%q) = %d, %v, want %d", text, got, ok, want)
		}
	}
}

func TestSharesOfTheCore(t *testing.T) {
	for limit := int64(256 * mib); limit <= 256*gib; limit += 64 * mib {
		for _, p := range []Plan{WithoutPlugins(limit), WithPlugins(limit, nil, false)} {
			arena := p.ArenaLimit()
			if arena < smallestArena || p.HeapLimit(arena) < smallestGo {
				t.Fatalf("limit %d: arena %d, heap %d", limit, arena, p.HeapLimit(arena))
			}
			if p.Core >= smallestCore && (arena < 352*mib || arena+p.HeapLimit(arena)+goSpare > p.Core) {
				t.Fatalf("limit %d: core %d, arena %d, heap %d", limit, p.Core, arena, p.HeapLimit(arena))
			}
		}
	}
}

func TestArenaFitsItsReferences(t *testing.T) {
	for limit := int64(gib); limit <= 4<<40; limit *= 2 {
		if arena := WithoutPlugins(limit).ArenaLimit(); arena > offheap.MaxLimit {
			t.Fatalf("limit %d: an arena of %d bytes is refused", limit, arena)
		}
	}
}

func TestApply(t *testing.T) {
	percent, bytes := debug.SetGCPercent(100), debug.SetMemoryLimit(-1)
	defer debug.SetMemoryLimit(bytes)
	defer debug.SetGCPercent(percent)
	p := WithoutPlugins(8 * gib)
	p.Apply()
	if got := debug.SetMemoryLimit(-1); got != p.Core-goSpare {
		t.Errorf("limit %d", got)
	}
	p.ArenaResized(gib)
	if got := debug.SetMemoryLimit(-1); got != p.Core-goSpare-gib {
		t.Errorf("limit %d with 1G in the arena", got)
	}
	if got := debug.SetGCPercent(gcPercent); got != gcPercent {
		t.Errorf("percent %d", got)
	}
}

func TestDetect(t *testing.T) {
	limit, err := Detect()
	if err != nil {
		t.Fatal(err)
	}
	if limit.Bytes < 64*mib || limit.Bytes == math.MaxInt64 || limit.Source == "" {
		t.Fatalf("%+v", limit)
	}
	t.Log(limit)
}
