package native

import (
	"os"
	"runtime"
	"runtime/metrics"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sirin-interact/gopher/roma/vm"
)

// peaks keeps the largest use of the heap since somebody has asked to forget it.
type peaks struct {
	sync.Mutex
	used, committed int64
}

func registerManagement(m *vm.VM) {
	zero := func(*vm.Thread, vm.Args) uint64 { return 0 }
	minus := func(*vm.Thread, vm.Args) uint64 { return vm.Long(-1) }
	var peak peaks
	put := func(prefix string, l map[string]vm.Native) {
		for n, f := range l {
			m.Register(prefix+n, f)
		}
	}
	count := func(daemons bool) vm.Native {
		return func(t *vm.Thread, _ vm.Args) uint64 {
			n := 0
			t.VM.Threads(func(o *vm.Thread) {
				if o.Object != 0 && (!daemons || o.Daemon) {
					n++
				}
			})
			return uint64(n)
		}
	}
	put("sun/management/VMManagementImpl.", map[string]vm.Native{
		"getVersion0()Ljava/lang/String;": func(t *vm.Thread, _ vm.Args) uint64 { return uint64(t.NewString("4.0")) },
		"initOptionalSupportFields()V": func(t *vm.Thread, _ vm.Args) uint64 {
			c := t.LoadClass(t.VM.Boot, "sun/management/VMManagementImpl")
			if f := c.FindField("otherThreadCpuTimeSupport", "Z"); f != nil { // nobody knows how long the goroutine of another has run
				t.VM.SetByte(vm.Ref(c.Statics), f.Offset, 0)
			}
			for _, n := range []string{"currentThreadCpuTimeSupport", "objectMonitorUsageSupport", "synchronizerUsageSupport"} { // dumps have no locks, but come
				if f := c.FindField(n, "Z"); f != nil {
					t.VM.SetByte(vm.Ref(c.Statics), f.Offset, 1)
				}
			}
			return 0
		},
		"getVmArguments0()[Ljava/lang/String;": func(t *vm.Thread, _ vm.Args) uint64 { return uint64(newStrings(t, t.VM.Options.Arguments)) },
		"getAvailableProcessors()I":            func(t *vm.Thread, _ vm.Args) uint64 { return processors(t) },
		"getProcessId()I":                      func(*vm.Thread, vm.Args) uint64 { return uint64(os.Getpid()) },
		"getStartupTime()J":                    func(*vm.Thread, vm.Args) uint64 { return uint64(start.UnixMilli()) },
		"getUptime0()J":                        func(*vm.Thread, vm.Args) uint64 { return uint64(time.Since(start).Milliseconds()) },
		"getLiveThreadCount()I":                count(false),
		"getPeakThreadCount()I":                count(false),
		"getTotalThreadCount()J":               count(false),
		"getDaemonThreadCount()I":              count(true),
		"getTotalClassCount()J":                func(t *vm.Thread, _ vm.Args) uint64 { return uint64(t.VM.ClassCount()) },
		"getInitializedClassCount()J":          func(t *vm.Thread, _ vm.Args) uint64 { return uint64(t.VM.ClassCount()) },
		"getUnloadedClassCount()J":             zero, "getClassInitializationTime()J": zero, "getClassLoadingTime()J": zero, "getClassVerificationTime()J": zero,
		"getLoadedClassSize()J": zero, "getUnloadedClassSize()J": zero, "getMethodDataSize()J": zero, "getSafepointCount()J": zero, "getSafepointSyncTime()J": zero,
		"getTotalApplicationNonStoppedTime()J": zero, "getTotalCompileTime()J": zero, "getTotalSafepointTime()J": zero, "getVerboseClass()Z": zero, "getVerboseGC()Z": zero,
		"isThreadAllocatedMemoryEnabled()Z": zero, "isThreadContentionMonitoringEnabled()Z": zero, "isThreadCpuTimeEnabled()Z": func(*vm.Thread, vm.Args) uint64 { return 1 }, "endAOTRecording()Z": zero,
	})

	usage := func(t *vm.Thread, used, committed, limit int64) uint64 {
		c := t.LoadClass(t.VM.Boot, "java/lang/management/MemoryUsage")
		if c == nil {
			return 0
		}
		return uint64(t.Construct(c, "(JJJJ)V", vm.Long(initial(limit)), 0, uint64(used), 0, uint64(max(used, committed)), 0, vm.Long(limit), 0))
	}
	heap := func(t *vm.Thread) (used, committed, limit int64) {
		s := t.VM.Heap.Stats()
		peak.Lock()
		peak.used, peak.committed = max(peak.used, s.Used), max(peak.committed, s.Committed)
		peak.Unlock()
		return s.Used, s.Committed, s.Max
	}
	outside := func() int64 {
		s := []metrics.Sample{{Name: "/memory/classes/total:bytes"}, {Name: "/memory/classes/heap/released:bytes"}}
		metrics.Read(s)
		return int64(s[0].Value.Uint64() - s[1].Value.Uint64())
	}
	helper := func(t *vm.Thread, name, desc string, args ...uint64) vm.Ref {
		c := t.LoadClass(t.VM.Boot, "sun/management/ManagementFactoryHelper")
		if c == nil {
			return 0
		}
		return vm.Ref(t.Call(c, name, desc, args...))
	}
	// There is one pool and one collector. They are made once, as others compare them.
	var once struct {
		sync.Mutex
		pool, collector vm.Ref
	}
	beans := func(t *vm.Thread) (pool, collector vm.Ref) {
		once.Lock()
		pool, collector = once.pool, once.collector
		once.Unlock()
		if pool != 0 {
			return pool, collector
		}
		pool = helper(t, "createMemoryPool", "(Ljava/lang/String;ZJJ)Ljava/lang/management/MemoryPoolMXBean;", uint64(t.NewString("Roma Heap")), 1, 0, 0, 0, 0)
		if t.Exception() != 0 {
			return 0, 0
		}
		t.Hold(pool)
		collector = helper(t, "createGarbageCollector", "(Ljava/lang/String;Ljava/lang/String;)Ljava/lang/management/GarbageCollectorMXBean;", uint64(t.NewString("Roma")), 0)
		if t.Exception() != 0 {
			return 0, 0
		}
		once.Lock()
		defer once.Unlock()
		if once.pool == 0 {
			once.pool, once.collector = pool, collector
			t.VM.KeepForever(pool, collector)
		}
		return once.pool, once.collector
	}
	list := func(class string, which int) vm.Native {
		return func(t *vm.Thread, _ vm.Args) uint64 {
			p, g := beans(t)
			if p == 0 {
				return 0
			}
			r := t.NewArray(t.VM.ArrayOf(t.LoadClass(t.VM.Boot, class)), 1)
			if r != 0 {
				t.VM.SetElem(r, 0, []vm.Ref{p, g}[which])
			}
			return uint64(r)
		}
	}
	pools := list("java/lang/management/MemoryPoolMXBean", 0)
	managers := list("java/lang/management/MemoryManagerMXBean", 1)
	put("sun/management/", map[string]vm.Native{
		"MemoryImpl.getMemoryPools0()[Ljava/lang/management/MemoryPoolMXBean;":           pools,
		"MemoryImpl.getMemoryManagers0()[Ljava/lang/management/MemoryManagerMXBean;":     managers,
		"MemoryManagerImpl.getMemoryPools0()[Ljava/lang/management/MemoryPoolMXBean;":    pools,
		"MemoryPoolImpl.getMemoryManagers0()[Ljava/lang/management/MemoryManagerMXBean;": managers,
		"MemoryImpl.setVerboseGC(Z)V":          zero,
		"ClassLoadingImpl.setVerboseClass(Z)V": zero,
		"MemoryImpl.getMemoryUsage0(Z)Ljava/lang/management/MemoryUsage;": func(t *vm.Thread, a vm.Args) uint64 {
			if a.Bool(1) {
				u, c, l := heap(t)
				return usage(t, u, c, l)
			}
			n := outside()
			return usage(t, n, n, -1)
		},
		"MemoryPoolImpl.getUsage0()Ljava/lang/management/MemoryUsage;": func(t *vm.Thread, _ vm.Args) uint64 {
			u, c, l := heap(t)
			return usage(t, u, c, l)
		},
		"MemoryPoolImpl.getPeakUsage0()Ljava/lang/management/MemoryUsage;": func(t *vm.Thread, _ vm.Args) uint64 {
			_, _, l := heap(t)
			peak.Lock()
			u, c := peak.used, peak.committed
			peak.Unlock()
			return usage(t, u, c, l)
		},
		"MemoryPoolImpl.getCollectionUsage0()Ljava/lang/management/MemoryUsage;": func(t *vm.Thread, _ vm.Args) uint64 {
			s := t.VM.Heap.Stats()
			return usage(t, s.Live, s.Committed, s.Max)
		},
		"MemoryPoolImpl.resetPeakUsage0()V": func(*vm.Thread, vm.Args) uint64 {
			peak.Lock()
			peak.used, peak.committed = 0, 0
			peak.Unlock()
			return 0
		},
		"MemoryPoolImpl.setCollectionThreshold0(JJ)V":                      zero,
		"MemoryPoolImpl.setUsageThreshold0(JJ)V":                           zero,
		"MemoryPoolImpl.setPoolCollectionSensor(Lsun/management/Sensor;)V": zero,
		"MemoryPoolImpl.setPoolUsageSensor(Lsun/management/Sensor;)V":      zero,
		"GarbageCollectorImpl.getCollectionCount()J":                       func(t *vm.Thread, _ vm.Args) uint64 { return uint64(t.VM.Heap.Stats().Cycles) },
		"GarbageCollectorImpl.getCollectionTime()J":                        func(t *vm.Thread, _ vm.Args) uint64 { return uint64(t.VM.Pauses().Milliseconds()) },
		"HotspotThread.getInternalThreadCount()I":                          zero,
		"HotspotThread.getInternalThreadTimes0([Ljava/lang/String;[J)I":    zero,
	})

	put("sun/management/ThreadImpl.", map[string]vm.Native{
		"getThreads()[Ljava/lang/Thread;": func(t *vm.Thread, _ vm.Args) uint64 { return uint64(allThreads(t)) },
		"getThreadInfo1([JI[Ljava/lang/management/ThreadInfo;)V": func(t *vm.Thread, a vm.Args) uint64 {
			ids := append([]int64(nil), t.VM.Longs(a.Ref(0))...)
			for i, id := range ids {
				if o := threadByID(t, id); o != 0 {
					t.VM.SetElem(a.Ref(2), i, threadInfo(t, o, int(a.Int(1)), false))
				}
			}
			return 0
		},
		"dumpThreads0([JZZI)[Ljava/lang/management/ThreadInfo;": func(t *vm.Thread, a vm.Args) uint64 {
			var l []vm.Ref
			if a.Ref(0) != 0 {
				for _, id := range append([]int64(nil), t.VM.Longs(a.Ref(0))...) {
					l = append(l, threadByID(t, id))
				}
			} else {
				all := allThreads(t)
				if all == 0 {
					return 0
				}
				for i := range t.VM.Length(all) {
					l = append(l, t.VM.Elem(all, i))
				}
			}
			r := t.NewArray(t.VM.ArrayOf(t.LoadClass(t.VM.Boot, "java/lang/management/ThreadInfo")), len(l))
			for i, o := range l {
				if o != 0 && r != 0 {
					t.VM.SetElem(r, i, threadInfo(t, o, int(a.Int(3)), true))
				}
			}
			return uint64(r)
		},
		"findDeadlockedThreads0()[Ljava/lang/Thread;": zero, "findMonitorDeadlockedThreads0()[Ljava/lang/Thread;": zero,
		"getThreadAllocatedMemory0(J)J": minus, "getTotalThreadAllocatedMemory()J": minus, "getThreadTotalCpuTime0(J)J": cpuTime, "getThreadUserCpuTime0(J)J": cpuTime,
		"getThreadAllocatedMemory1([J[J)V": zero, "getThreadTotalCpuTime1([J[J)V": zero, "getThreadUserCpuTime1([J[J)V": zero,
		"resetContentionTimes0(J)V": zero, "resetPeakThreadCount0()V": zero, "setThreadAllocatedMemoryEnabled0(Z)V": zero, "setThreadContentionMonitoringEnabled0(Z)V": zero,
		"setThreadCpuTimeEnabled0(Z)V": zero,
	})

	float := func(f func() float64) vm.Native {
		return func(*vm.Thread, vm.Args) uint64 { return floatBits(f()) }
	}
	load := newLoad()
	put("com/sun/management/internal/", map[string]vm.Native{
		"OperatingSystemImpl.initialize0()V":                    zero,
		"OperatingSystemImpl.getCommittedVirtualMemorySize0()J": func(*vm.Thread, vm.Args) uint64 { return uint64(statusOf("VmSize")) },
		"OperatingSystemImpl.getTotalMemorySize0()J":            func(*vm.Thread, vm.Args) uint64 { return uint64(memInfo("MemTotal")) },
		"OperatingSystemImpl.getFreeMemorySize0()J":             func(*vm.Thread, vm.Args) uint64 { return uint64(memInfo("MemFree")) },
		"OperatingSystemImpl.getTotalSwapSpaceSize0()J":         func(*vm.Thread, vm.Args) uint64 { return uint64(memInfo("SwapTotal")) },
		"OperatingSystemImpl.getFreeSwapSpaceSize0()J":          func(*vm.Thread, vm.Args) uint64 { return uint64(memInfo("SwapFree")) },
		"OperatingSystemImpl.getHostConfiguredCpuCount0()I":     func(*vm.Thread, vm.Args) uint64 { return uint64(runtime.NumCPU()) },
		"OperatingSystemImpl.getHostOnlineCpuCount0()I":         func(*vm.Thread, vm.Args) uint64 { return uint64(runtime.NumCPU()) },
		"OperatingSystemImpl.getHostTotalCpuTicks0()J":          func(*vm.Thread, vm.Args) uint64 { _, all := hostTicks(); return uint64(all) },
		"OperatingSystemImpl.getMaxFileDescriptorCount0()J":     func(*vm.Thread, vm.Args) uint64 { return uint64(maxFiles()) },
		"OperatingSystemImpl.getOpenFileDescriptorCount0()J": func(*vm.Thread, vm.Args) uint64 {
			l, _ := os.ReadDir("/proc/self/fd")
			return uint64(len(l))
		},
		"OperatingSystemImpl.getProcessCpuTime0()J":                        func(*vm.Thread, vm.Args) uint64 { return uint64(processTime()) },
		"OperatingSystemImpl.getCpuLoad0()D":                               float(load.host),
		"OperatingSystemImpl.getProcessCpuLoad0()D":                        float(load.process),
		"OperatingSystemImpl.getSingleCpuLoad0(I)D":                        float(load.host),
		"DiagnosticCommandImpl.setNotificationEnabled(Z)V":                 zero,
		"DiagnosticCommandImpl.getDiagnosticCommands()[Ljava/lang/String;": func(t *vm.Thread, _ vm.Args) uint64 { return uint64(newStrings(t, nil)) },
		"DiagnosticCommandImpl.getDiagnosticCommandInfo([Ljava/lang/String;)[Lcom/sun/management/internal/DiagnosticCommandInfo;": func(t *vm.Thread, _ vm.Args) uint64 {
			return uint64(t.NewArray(t.VM.ArrayOf(t.LoadClass(t.VM.Boot, "com/sun/management/internal/DiagnosticCommandInfo")), 0))
		},
		"DiagnosticCommandImpl.executeDiagnosticCommand(Ljava/lang/String;)Ljava/lang/String;": unsupported,
		"Flag.initialize()V":                                                      zero,
		"Flag.getInternalFlagCount()I":                                            zero,
		"Flag.getAllFlagNames()[Ljava/lang/String;":                               func(t *vm.Thread, _ vm.Args) uint64 { return uint64(newStrings(t, nil)) },
		"Flag.getFlags([Ljava/lang/String;[Lcom/sun/management/internal/Flag;I)I": zero,
		"Flag.setBooleanValue(Ljava/lang/String;Z)V":                              zero, "Flag.setDoubleValue(Ljava/lang/String;D)V": zero, "Flag.setLongValue(Ljava/lang/String;J)V": zero,
		"Flag.setStringValue(Ljava/lang/String;Ljava/lang/String;)V":                                                                                                                                         zero,
		"GarbageCollectorExtImpl.setNotificationEnabled(Lcom/sun/management/GarbageCollectorMXBean;Z)V":                                                                                                      zero,
		"GcInfoBuilder.getNumGcExtAttributes(Ljava/lang/management/GarbageCollectorMXBean;)I":                                                                                                                zero,
		"GcInfoBuilder.fillGcAttributeInfo(Ljava/lang/management/GarbageCollectorMXBean;I[Ljava/lang/String;[C[Ljava/lang/String;)V":                                                                         zero,
		"GcInfoBuilder.getLastGcInfo0(Ljava/lang/management/GarbageCollectorMXBean;I[Ljava/lang/Object;[C[Ljava/lang/management/MemoryUsage;[Ljava/lang/management/MemoryUsage;)Lcom/sun/management/GcInfo;": zero,
		"HotSpotDiagnostic.dumpHeap0(Ljava/lang/String;Z)V":                                                                                                                                                  unsupported,
	})

	put("sun/instrument/InstrumentationImpl.", map[string]vm.Native{
		"getObjectSize0(JLjava/lang/Object;)J": func(t *vm.Thread, a vm.Args) uint64 {
			if a.Ref(3) == 0 {
				t.Throw("java/lang/NullPointerException", "")
				return 0
			}
			return uint64(t.VM.Heap.SizeOf(a.Ref(3))+7) &^ 7
		},
		"getAllLoadedClasses0(J)[Ljava/lang/Class;": func(t *vm.Thread, _ vm.Args) uint64 { return uint64(mirrors(t, t.VM.AllClasses())) },
		"getInitiatedClasses0(JLjava/lang/ClassLoader;)[Ljava/lang/Class;": func(t *vm.Thread, a vm.Args) uint64 {
			return uint64(mirrors(t, t.VM.LoaderOf(a.Ref(3)).Classes()))
		},
		"isModifiableClass0(JLjava/lang/Class;)Z": zero, "isRetransformClassesSupported0(J)Z": zero, "redefineClasses0(J[Ljava/lang/instrument/ClassDefinition;)V": unsupported,
		"retransformClasses0(J[Ljava/lang/Class;)V": unsupported, "setHasRetransformableTransformers(JZ)V": zero, "setHasTransformers(JZ)V": zero,
		"setNativeMethodPrefixes(J[Ljava/lang/String;Z)V": zero, "appendToClassLoaderSearch0(JLjava/lang/String;Z)V": unsupported, "jarFile(J)Ljava/lang/String;": zero,
		"loadAgent0(Ljava/lang/String;)V": unsupported,
	})
	m.Register("sun/rmi/transport/GC.maxObjectInspectionAge()J", zero)
	m.Register("java/util/prefs/FileSystemPreferences.chmod(Ljava/lang/String;I)I", func(t *vm.Thread, a vm.Args) uint64 {
		os.Chmod(t.VM.Text(a.Ref(0)), os.FileMode(a.Int(1)))
		return 0
	})
	m.Register("java/util/prefs/FileSystemPreferences.lockFile0(Ljava/lang/String;IZ)[I", func(t *vm.Thread, _ vm.Args) uint64 {
		r := t.NewArray(t.VM.Well.Arrays['I'], 2)
		if r != 0 {
			t.VM.Ints(r)[0] = 1 << 20 // a number that no file has
		}
		return uint64(r)
	})
	m.Register("java/util/prefs/FileSystemPreferences.unlockFile0(I)I", zero)
}

func allThreads(t *vm.Thread) vm.Ref {
	var l []vm.Ref
	t.VM.Threads(func(o *vm.Thread) {
		if o.Object != 0 {
			l = append(l, o.Object)
		}
	})
	r := t.NewArray(t.VM.ArrayOf(t.VM.Well.Thread), len(l))
	for i, o := range l {
		if r != 0 {
			t.VM.SetElem(r, i, o)
		}
	}
	return r
}

func threadByID(t *vm.Thread, id int64) vm.Ref {
	f := t.VM.Well.Thread.FindField("tid", "J")
	r := vm.Ref(0)
	t.VM.Threads(func(o *vm.Thread) {
		if o.Object != 0 && t.VM.Long(o.Object, f.Offset) == id {
			r = o.Object
		}
	})
	return r
}

func threadInfo(t *vm.Thread, o vm.Ref, depth int, locks bool) vm.Ref {
	m := t.VM
	var trace []place
	if depth != 0 {
		trace = traceOf(t, o)
		if depth > 0 && len(trace) > depth {
			trace = trace[:depth]
		}
	}
	e := elements(t, trace)
	if e == 0 {
		e = t.NewArray(m.ArrayOf(m.Well.StackTraceElement), 0)
	}
	status := int32(0)
	if h := m.Ref(o, m.Well.ThreadHolder); h != 0 {
		status = m.Int(h, m.Well.HolderStatus)
	}
	c := t.LoadClass(m.Boot, "java/lang/management/ThreadInfo")
	if c == nil || e == 0 {
		return 0
	}
	blocker := m.Ref(o, m.Well.Thread.FindField("parkBlocker", "Ljava/lang/Object;").Offset)
	none := vm.Long(-1)
	args := []uint64{uint64(o), vm.Int(status), uint64(blocker), 0, 0, 0, none, 0, 0, 0, none, 0, uint64(e)}
	if !locks {
		return t.Construct(c, "(Ljava/lang/Thread;ILjava/lang/Object;Ljava/lang/Thread;JJJJ[Ljava/lang/StackTraceElement;)V", args...)
	}
	objects := m.ArrayOf(m.Well.Object)
	return t.Construct(c, "(Ljava/lang/Thread;ILjava/lang/Object;Ljava/lang/Thread;JJJJ[Ljava/lang/StackTraceElement;[Ljava/lang/Object;[I[Ljava/lang/Object;)V",
		append(args, uint64(t.NewArray(objects, 0)), uint64(t.NewArray(m.Well.Arrays['I'], 0)), uint64(t.NewArray(objects, 0)))...)
}

// field of a file with lines such as "MemTotal:  12 kB", in bytes.
func procField(file, name string) int64 {
	b, err := os.ReadFile(file)
	if err != nil {
		return 0
	}
	for l := range strings.Lines(string(b)) {
		if k, v, ok := strings.Cut(l, ":"); ok && k == name {
			n, _ := strconv.ParseInt(strings.Fields(v)[0], 10, 64)
			return n << 10
		}
	}
	return 0
}

func memInfo(name string) int64  { return procField("/proc/meminfo", name) }
func statusOf(name string) int64 { return procField("/proc/self/status", name) }

// hostTicks is how long all processors have worked and how long they have been there.
func hostTicks() (busy, all int64) {
	b, _ := os.ReadFile("/proc/stat")
	l, _, _ := strings.Cut(string(b), "\n")
	for i, f := range strings.Fields(l) {
		n, err := strconv.ParseInt(f, 10, 64)
		if err != nil || i > 8 {
			continue
		}
		all += n
		if i != 4 && i != 5 { // idle, and waiting for a disk
			busy += n
		}
	}
	return busy, all
}

// loads compares with the last time that somebody has asked.
type loads struct {
	sync.Mutex
	busy, all int64
	used      time.Duration
	at        time.Time
	last      [2]float64
}

func newLoad() *loads {
	l := &loads{at: time.Now(), used: processTime()}
	l.busy, l.all = hostTicks()
	return l
}

func (l *loads) look() [2]float64 {
	l.Lock()
	defer l.Unlock()
	if d := time.Since(l.at); d > 100*time.Millisecond {
		b, a := hostTicks()
		u := processTime()
		if a > l.all {
			l.last[0] = float64(b-l.busy) / float64(a-l.all)
		}
		l.last[1] = min(1, float64(u-l.used)/float64(d)/float64(runtime.NumCPU()))
		l.busy, l.all, l.used, l.at = b, a, u, time.Now()
	}
	return l.last
}

func (l *loads) host() float64    { return l.look()[0] }
func (l *loads) process() float64 { return l.look()[1] }

// initial is the size of the heap at the beginning. Memory outside of it has none that is known.
func initial(limit int64) int64 {
	if limit < 0 {
		return -1
	}
	return min(limit, 16<<20)
}

func processors(t *vm.Thread) uint64 {
	if n := t.VM.Options.Processors; n > 0 {
		return uint64(n)
	}
	return uint64(runtime.GOMAXPROCS(0))
}

// spent is the time for which each thread has run, as far as somebody has asked.
var spent = struct {
	sync.Mutex
	of map[*vm.Thread]*[3]int64 // the thread of the system at the last question, what that one had run, and the sum
}{of: map[*vm.Thread]*[3]int64{}}

// cpuTime is how long the current thread has run. A goroutine goes from one thread of the system to another, so only the time between two
// questions on the same one is known, which is what programs want to measure.
func cpuTime(t *vm.Thread, _ vm.Args) uint64 {
	id, now := threadTime()
	spent.Lock()
	defer spent.Unlock()
	s := spent.of[t]
	if s == nil {
		if len(spent.of) > 1000 {
			clear(spent.of)
		}
		s = &[3]int64{id, now, now}
		spent.of[t] = s
	} else if s[0] == id {
		s[2] += now - s[1]
	}
	s[0], s[1] = id, now
	return vm.Long(s[2])
}
