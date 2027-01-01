package mem

import (
	"fmt"
	"runtime/debug"
	"strconv"
	"strings"

	"github.com/sirin-interact/gopher/internal/platform/offheap"
)

const (
	gcPercent     = 400        // the Go heap is small next to the arena, so the default would collect all the time
	heapStep      = 64 * mib   // plugin heaps are multiples of this
	smallestHeap  = 256 * mib  // for plugins
	smallestCore  = 768 * mib  // room for about 10,000 loaded chunks
	coreWithLand  = 1088 * mib // room for the smallest helper and what the core has in use beside it
	goSpare       = 128 * mib  // memory of the Go process that is neither heap nor arena
	smallestGo    = 256 * mib
	smallestArena = 64 * mib
	comfortable   = 2 * gib
	largestSize   = 1 << 50
)

// Plan divides a limit between the plugin host and the core, which holds worlds, players and network.
type Plan struct {
	Heap     int64    // -Xmx of the plugin host, 0 without one
	Core     int64    // left for the core
	Flags    []string // JVM flags with the final heap settings
	Warnings []string
}

// WithoutPlugins gives everything to the core.
func WithoutPlugins(limit int64) Plan { return Plan{Core: limit - reserve(limit)} }

// WithPlugins honours the heap size in flags unless it starves the core; then it is cut, or only warned about with keepHeap.
func WithPlugins(limit int64, flags []string, keepHeap bool) Plan {
	asked, by := askedHeap(limit, flags)
	p := Plan{Heap: asked, Flags: flags}
	largest := largestHeap(limit, wantedCore(limit))
	switch {
	case asked == 0:
		p.Heap = defaultHeap(limit)
	case asked <= largest || p.left(limit) >= neededCore(limit):
	case keepHeap:
		p.warnf("%s leaves %s of the %s of this server for worlds, players and network, which need at least %s.",
			by, format(max(0, p.left(limit))), format(limit), format(neededCore(limit)))
	default:
		p.Heap = largest
		p.warnf("%s asks for a %s plugin heap, but this server may only use %s in total.", by, format(asked), format(limit))
		p.warnf("Worlds, players and network live outside that heap and need at least %s. Using -Xmx%s for plugins instead.",
			format(neededCore(limit)), jvmSize(p.Heap))
		if limit >= comfortable {
			p.warnf("Plugins need far less heap here than on Paper. Put -Xmx%s in the start line to remove this message.",
				jvmSize(defaultHeap(limit)/(512*mib)*512*mib))
		}
	}
	p.Core = p.left(limit)
	if limit < comfortable {
		p.warnf("%s is very little for a server with plugins. Give it at least %s.", format(limit), format(comfortable))
	}
	p.Flags = withHeap(flags, p.Heap)
	return p
}

func (p *Plan) warnf(text string, args ...any) {
	p.Warnings = append(p.Warnings, fmt.Sprintf(text, args...))
}

func (p *Plan) left(limit int64) int64 {
	return limit - reserve(limit) - p.Heap - overhead(p.Heap)
}

func reserve(limit int64) int64 { return max(64*mib, limit*3/100) }

// overhead is what a JVM needs besides its heap: class data, compiled code, stacks and tables of the collector.
func overhead(heap int64) int64 { return 300*mib + heap*4/100 }

// heapWithin is the heap of a JVM that takes so much as a whole.
func heapWithin(whole int64) int64 { return (whole - 300*mib) * 100 / 104 }

func wantedCore(limit int64) int64 { return min(max(limit*40/100, neededCore(limit)), 4*gib) }

// neededCore leaves plugins a little more where nothing fits anyway.
func neededCore(limit int64) int64 {
	if limit < comfortable {
		return smallestCore
	}
	return coreWithLand
}

func largestHeap(limit, core int64) int64 {
	heap := heapWithin(limit - reserve(limit) - core)
	return max(heap/heapStep*heapStep, smallestHeap)
}

func defaultHeap(limit int64) int64 {
	heap := min(max(limit/4, 512*mib), 4*gib)
	return min(largestHeap(limit, wantedCore(limit)), heap/heapStep*heapStep)
}

// ArenaLimit is how much the arena may take, so that the Go heap keeps enough for everything that is not a block.
func (p Plan) ArenaLimit() int64 {
	return min(max(p.Core-goSpare-max(smallestGo, p.Core/4), smallestArena), offheap.MaxLimit)
}

// HeapLimit is the limit for the Go heap while the arena holds the given number of bytes.
func (p Plan) HeapLimit(arena int64) int64 {
	return max(p.Core-arena-goSpare, smallestGo)
}

// Apply sets the garbage collector for an empty arena.
func (p Plan) Apply() {
	debug.SetGCPercent(gcPercent)
	p.ArenaResized(0)
}

// ArenaResized adjusts the garbage collector, which cannot see the arena.
func (p Plan) ArenaResized(arena int64) { debug.SetMemoryLimit(p.HeapLimit(arena)) }

const (
	maxPercentage     = "-XX:MaxRAMPercentage="
	initialPercentage = "-XX:InitialRAMPercentage="
	minPercentage     = "-XX:MinRAMPercentage="
)

var (
	maxHeapFlags = []string{"-Xmx", "-XX:MaxHeapSize="}
	// The JVM refuses to start when one of these is above the largest heap.
	lowerHeapFlags = []string{"-Xms", "-XX:InitialHeapSize=", "-XX:MinHeapSize=", "-XX:SoftMaxHeapSize="}
)

// askedHeap returns the heap size that flags ask for, or 0, and the flag that decides it. The last one wins, sizes beat percentages.
func askedHeap(limit int64, flags []string) (heap int64, by string) {
	for _, flag := range flags {
		if _, size, ok := sizeOf(flag, maxHeapFlags); ok {
			heap, by = size, flag
		}
	}
	if heap > 0 {
		return heap, by
	}
	for _, flag := range flags {
		text, ok := strings.CutPrefix(flag, maxPercentage)
		if !ok {
			continue
		}
		if percent, err := strconv.ParseFloat(text, 64); err == nil && percent > 0 && percent <= 100 {
			heap, by = int64(float64(limit)*percent/100), flag
		}
	}
	return heap, by
}

func sizeOf(flag string, names []string) (name string, size int64, ok bool) {
	for _, name := range names {
		if text, ok := strings.CutPrefix(flag, name); ok {
			size, ok := parseSize(text)
			return name, size, ok
		}
	}
	return "", 0, false
}

// parseSize reads sizes as the JVM does: a number with an optional k, m, g or t.
func parseSize(text string) (int64, bool) {
	shift := 0
	if text != "" {
		if i := strings.IndexByte("kmgt", text[len(text)-1]|0x20); i >= 0 {
			shift = 10 * (i + 1)
			text = text[:len(text)-1]
		}
	}
	n, err := strconv.ParseUint(text, 10, 63)
	if err != nil || n == 0 || n > largestSize>>shift {
		return 0, false
	}
	return int64(n) << shift, true
}

// withHeap replaces everything in flags that decides the heap size.
func withHeap(flags []string, heap int64) []string {
	var out []string
	for _, flag := range flags {
		_, _, isMax := sizeOf(flag, maxHeapFlags)
		if isMax || strings.HasPrefix(flag, maxPercentage) || strings.HasPrefix(flag, initialPercentage) || strings.HasPrefix(flag, minPercentage) {
			continue
		}
		if name, size, ok := sizeOf(flag, lowerHeapFlags); ok && size > heap {
			flag = name + jvmSize(heap)
		}
		out = append(out, flag)
	}
	return append(out, "-Xmx"+jvmSize(heap))
}

func jvmSize(bytes int64) string {
	if bytes%mib != 0 {
		return strconv.FormatInt(bytes>>10, 10) + "k"
	}
	return strconv.FormatInt(bytes/mib, 10) + "M"
}
