package native

import (
	"os"
	"os/user"
	"runtime"
	"strings"
	"time"

	"github.com/sirin-interact/gopher/roma/vm"
)

func registerBase(m *vm.VM) {
	zero := func(*vm.Thread, vm.Args) uint64 { return 0 }
	first := func(_ *vm.Thread, a vm.Args) uint64 { return a.Raw(0) }
	static := func(class, field, desc string) vm.Native {
		return func(t *vm.Thread, a vm.Args) uint64 {
			f := t.LoadClass(t.VM.Boot, class).FindField(field, desc)
			t.VM.SetRef(vm.Ref(f.Class.Statics), f.Offset, a.Ref(0))
			return 0
		}
	}
	for n, f := range map[string]vm.Native{
		"java/lang/System.setIn0(Ljava/io/InputStream;)V":  static("java/lang/System", "in", "Ljava/io/InputStream;"),
		"java/lang/System.setOut0(Ljava/io/PrintStream;)V": static("java/lang/System", "out", "Ljava/io/PrintStream;"),
		"java/lang/System.setErr0(Ljava/io/PrintStream;)V": static("java/lang/System", "err", "Ljava/io/PrintStream;"),
		"java/lang/System.mapLibraryName(Ljava/lang/String;)Ljava/lang/String;": func(t *vm.Thread, a vm.Args) uint64 {
			if a.Ref(0) == 0 {
				t.Throw("java/lang/NullPointerException", "")
				return 0
			}
			return uint64(t.NewString("lib" + t.VM.Text(a.Ref(0)) + ".so"))
		},

		"java/lang/Runtime.availableProcessors()I": func(*vm.Thread, vm.Args) uint64 { return uint64(runtime.GOMAXPROCS(0)) },
		"java/lang/Runtime.freeMemory()J": func(t *vm.Thread, _ vm.Args) uint64 {
			s := t.VM.Heap.Stats()
			return uint64(max(0, s.Committed-s.Used))
		},
		"java/lang/Runtime.totalMemory()J": func(t *vm.Thread, _ vm.Args) uint64 { return uint64(t.VM.Heap.Stats().Committed) },
		"java/lang/Runtime.maxMemory()J":   func(t *vm.Thread, _ vm.Args) uint64 { return uint64(t.VM.Heap.Stats().Max) },
		"java/lang/Runtime.gc()V":          func(t *vm.Thread, _ vm.Args) uint64 { t.VM.Collect(t, false); return 0 },
		"java/lang/Shutdown.beforeHalt()V": zero,
		"java/lang/Shutdown.halt0(I)V": func(t *vm.Thread, a vm.Args) uint64 {
			code := int(a.Int(0))
			if f := t.VM.Options.Exit; f != nil {
				f(code)
				t.Block(func() { select {} }) // nothing runs behind it
			}
			os.Exit(code)
			return 0
		},

		"java/lang/Float.floatToRawIntBits(F)I":       first,
		"java/lang/Float.intBitsToFloat(I)F":          first,
		"java/lang/Double.doubleToRawLongBits(D)J":    first,
		"java/lang/Double.longBitsToDouble(J)D":       first,
		"java/lang/String.intern()Ljava/lang/String;": func(t *vm.Thread, a vm.Args) uint64 { return uint64(t.InternRef(a.Ref(0))) },

		"jdk/internal/misc/VM.initialize()V": zero,
		"jdk/internal/misc/VM.getuid()J":     func(*vm.Thread, vm.Args) uint64 { return vm.Long(int64(os.Getuid())) },
		"jdk/internal/misc/VM.geteuid()J":    func(*vm.Thread, vm.Args) uint64 { return vm.Long(int64(os.Geteuid())) },
		"jdk/internal/misc/VM.getgid()J":     func(*vm.Thread, vm.Args) uint64 { return vm.Long(int64(os.Getgid())) },
		"jdk/internal/misc/VM.getegid()J":    func(*vm.Thread, vm.Args) uint64 { return vm.Long(int64(os.Getegid())) },
		"jdk/internal/misc/VM.getNanoTimeAdjustment(J)J": func(_ *vm.Thread, a vm.Args) uint64 {
			now := time.Now()
			d := now.Unix() - a.Long(0)
			if d > 1<<32 || d < -1<<32 {
				return vm.Long(-1)
			}
			return vm.Long(d*1e9 + int64(now.Nanosecond()))
		},
		"jdk/internal/misc/VM.getRuntimeArguments()[Ljava/lang/String;": func(t *vm.Thread, _ vm.Args) uint64 { return uint64(newStrings(t, t.VM.Options.Arguments)) },
		"jdk/internal/misc/VM.latestUserDefinedLoader0()Ljava/lang/ClassLoader;": func(t *vm.Thread, _ vm.Args) uint64 {
			r := vm.Ref(0)
			t.Frames(func(k *vm.Method, _ int32) bool {
				if o := k.Class.Loader.Object; o != 0 && !strings.HasPrefix(t.VM.ClassOf(o).Name, "jdk/internal/loader/ClassLoaders$Platform") {
					r = o
				}
				return r == 0
			})
			return uint64(r)
		},

		"jdk/internal/misc/CDS.getCDSConfigStatus()I":                                                  zero,
		"jdk/internal/misc/CDS.getRandomSeedForDumping()J":                                             zero,
		"jdk/internal/misc/CDS.initializeFromArchive(Ljava/lang/Class;)V":                              zero,
		"jdk/internal/misc/CDS.defineArchivedModules(Ljava/lang/ClassLoader;Ljava/lang/ClassLoader;)V": zero,
		"jdk/internal/misc/CDS.dumpClassList(Ljava/lang/String;)V":                                     zero,
		"jdk/internal/misc/CDS.dumpDynamicArchive(Ljava/lang/String;)V":                                zero,
		"jdk/internal/misc/CDS.logLambdaFormInvoker(Ljava/lang/String;)V":                              zero,
		"jdk/internal/misc/CDS.needsClassInitBarrier0(Ljava/lang/Class;)Z":                             zero,

		"jdk/internal/util/SystemProps$Raw.platformProperties()[Ljava/lang/String;": platformProperties,
		"jdk/internal/util/SystemProps$Raw.vmProperties()[Ljava/lang/String;":       vmProperties,

		"jdk/internal/misc/Signal.findSignal0(Ljava/lang/String;)I": func(t *vm.Thread, a vm.Args) uint64 {
			n, ok := signals[t.VM.Text(a.Ref(0))]
			if !ok {
				return vm.Int(-1)
			}
			return uint64(n)
		},
		"jdk/internal/misc/Signal.handle0(IJ)J": zero, // who starts us decides what happens to signals
		"jdk/internal/misc/Signal.raise0(I)V":   zero,
		"jdk/internal/misc/PreviewFeatures.isPreviewEnabled()Z": func(t *vm.Thread, _ vm.Args) uint64 {
			for _, p := range t.VM.Options.Properties {
				if p[0] == "jdk.internal.preview" {
					return 1
				}
			}
			return 0
		},
		"java/lang/ProcessEnvironment.environ()[[B":                                                   environ,
		"jdk/internal/jimage/NativeImageBuffer.getNativeMap(Ljava/lang/String;)Ljava/nio/ByteBuffer;": zero, // the library maps the file itself then
		"java/util/TimeZone.getSystemTimeZoneID(Ljava/lang/String;)Ljava/lang/String;": func(t *vm.Thread, _ vm.Args) uint64 {
			if z := zone(); z != "" {
				return uint64(t.NewString(z))
			}
			return 0
		},
		"java/util/TimeZone.getSystemGMTOffsetID()Ljava/lang/String;": func(t *vm.Thread, _ vm.Args) uint64 {
			return uint64(t.NewString("GMT" + time.Now().Format("-07:00")))
		},
		"java/lang/NullPointerException.getExtendedNPEMessage()Ljava/lang/String;": extendedNPEMessage,

		"java/lang/ref/Reference.get0()Ljava/lang/Object;":                                   func(t *vm.Thread, a vm.Args) uint64 { return uint64(t.VM.GetReferent(a.Ref(0))) },
		"java/lang/ref/Reference.clear0()V":                                                  clearReference,
		"java/lang/ref/PhantomReference.clear0()V":                                           clearReference,
		"java/lang/ref/Reference.refersTo0(Ljava/lang/Object;)Z":                             refersTo,
		"java/lang/ref/PhantomReference.refersTo0(Ljava/lang/Object;)Z":                      refersTo,
		"java/lang/ref/Reference.getAndClearReferencePendingList()Ljava/lang/ref/Reference;": func(t *vm.Thread, _ vm.Args) uint64 { return uint64(t.VM.TakePending()) },
		"java/lang/ref/Reference.hasReferencePendingList()Z":                                 func(t *vm.Thread, _ vm.Args) uint64 { return vm.Bool(t.VM.HasPending()) },
		"java/lang/ref/Reference.waitForReferencePendingList()V":                             func(t *vm.Thread, _ vm.Args) uint64 { t.WaitPending(); return 0 },
		"java/lang/ref/Finalizer.isFinalizationEnabled()Z":                                   func(*vm.Thread, vm.Args) uint64 { return 1 },
		"java/lang/ref/Finalizer.reportComplete(Ljava/lang/Object;)V":                        zero,

		"jdk/internal/vm/ContinuationSupport.isSupported0()Z":                                       zero, // each virtual thread gets a goroutine instead
		"jdk/internal/vm/Continuation.pin()V":                                                       zero,
		"jdk/internal/vm/Continuation.unpin()V":                                                     zero,
		"jdk/internal/vm/Continuation.isPinned0(Ljdk/internal/vm/ContinuationScope;)I":              zero,
		"jdk/internal/vm/Continuation.doYield()I":                                                   unsupported,
		"jdk/internal/vm/Continuation.enterSpecial(Ljdk/internal/vm/Continuation;ZZ)V":              unsupported,
		"jdk/internal/vm/ThreadSnapshot.create(Ljava/lang/Thread;)Ljdk/internal/vm/ThreadSnapshot;": zero,
		"java/lang/VirtualThread.notifyJvmtiDisableSuspend(Z)V":                                     zero,
		"java/lang/VirtualThread.notifyJvmtiEnd()V":                                                 zero,
		"java/lang/VirtualThread.notifyJvmtiMount(Z)V":                                              zero,
		"java/lang/VirtualThread.notifyJvmtiStart()V":                                               zero,
		"java/lang/VirtualThread.notifyJvmtiUnmount(Z)V":                                            zero,
		"java/lang/VirtualThread.postPinnedEvent(Ljava/lang/String;)V":                              zero,
		"java/lang/VirtualThread.takeVirtualThreadListToUnblock()Ljava/lang/VirtualThread;": func(t *vm.Thread, _ vm.Args) uint64 {
			t.Block(func() { select {} }) // nobody is ever in that list
			return 0
		},

		"jdk/internal/perf/Perf.highResCounter()J":                                             func(*vm.Thread, vm.Args) uint64 { return uint64(time.Since(start)) },
		"jdk/internal/perf/Perf.highResFrequency()J":                                           func(*vm.Thread, vm.Args) uint64 { return 1e9 },
		"jdk/internal/perf/Perf.attach0(I)Ljava/nio/ByteBuffer;":                               unsupported,
		"jdk/internal/perf/Perf.detach(Ljava/nio/ByteBuffer;)V":                                zero,
		"jdk/internal/perf/Perf.createLong(Ljava/lang/String;IIJ)Ljava/nio/ByteBuffer;":        perfLong,
		"jdk/internal/perf/Perf.createByteArray(Ljava/lang/String;II[BI)Ljava/nio/ByteBuffer;": unsupported,
	} {
		m.Register(n, f)
	}
}

// extendedNPEMessage is what NullPointerException asks the JVM for: the message of the instruction where the exception
// was thrown. It is null when the program made the exception itself, for then the first frame is the new of it.
func extendedNPEMessage(t *vm.Thread, a vm.Args) uint64 {
	b := t.VM.Ref(a.Ref(0), t.VM.Well.ThrowableBacktrace)
	if b == 0 {
		return 0
	}
	l := unpack(t.VM, b)
	if len(l) == 0 {
		return 0
	}
	msg := vm.NullMessage(l[0].m, l[0].m.Bytecode(l[0].pc))
	if msg == "" {
		return 0
	}
	return uint64(t.NewString(msg))
}

func unsupported(t *vm.Thread, _ vm.Args) uint64 {
	t.Throw("java/lang/UnsupportedOperationException", "")
	return 0
}

func clearReference(t *vm.Thread, a vm.Args) uint64 {
	// The collector need not know: whoever holds the referent besides has marked it, or nobody needs it.
	t.VM.SetInt(a.Ref(0), t.VM.Well.ReferenceReferent, 0)
	return 0
}

func refersTo(t *vm.Thread, a vm.Args) uint64 {
	return vm.Bool(t.VM.Ref(a.Ref(0), t.VM.Well.ReferenceReferent) == a.Ref(1))
}

// perfLong gives a counter that nobody outside sees.
func perfLong(t *vm.Thread, a vm.Args) uint64 {
	c := t.LoadClass(t.VM.Boot, "java/nio/ByteBuffer")
	if c == nil {
		return 0
	}
	return t.Call(c, "allocateDirect", "(I)Ljava/nio/ByteBuffer;", 8)
}

var signals = map[string]int{"HUP": 1, "INT": 2, "QUIT": 3, "ABRT": 6, "KILL": 9, "ALRM": 14, "TERM": 15, "USR1": 10, "USR2": 12, "CHLD": 17, "CONT": 18, "PIPE": 13}

// newStrings makes a String[].
func newStrings(t *vm.Thread, l []string) vm.Ref {
	r := t.NewArray(t.VM.ArrayOf(t.VM.Well.String), len(l))
	if r == 0 {
		return 0
	}
	for i, s := range l {
		e := t.NewString(s)
		if e == 0 {
			return 0
		}
		t.VM.SetElem(r, i, e)
	}
	return r
}

// Places in the array of platformProperties, from the constants of SystemProps.Raw.
const (
	propDisplayLanguage = 1
	propFileSeparator   = 4
	propFormatLanguage  = 6
	propTmpdir          = 17
	propLineSeparator   = 18
	propNativeEncoding  = 19
	propArch            = 20
	propOS              = 21
	propOSVersion       = 22
	propPathSeparator   = 23
	propDataModel       = 31
	propEndian          = 32
	propUnicode         = 34
	propJnuEncoding     = 35
	propUserDir         = 37
	propUserHome        = 38
	propUserName        = 39
	propCount           = 40
)

func platformProperties(t *vm.Thread, _ vm.Args) uint64 {
	dir, _ := os.Getwd()
	home, name := "?", "?"
	if u, err := user.Current(); err == nil {
		home, name = u.HomeDir, u.Username
	} else if h, err := os.UserHomeDir(); err == nil {
		home = h
	}
	version := ""
	if b, err := os.ReadFile("/proc/sys/kernel/osrelease"); err == nil {
		version = strings.TrimSpace(string(b))
	}
	arch := map[string]string{"arm64": "aarch64"}[runtime.GOARCH]
	if arch == "" {
		arch = runtime.GOARCH
	}
	lang, country := "en", ""
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(k); v != "" {
			v, _, _ = strings.Cut(v, ".")
			if l, c, ok := strings.Cut(v, "_"); ok && len(l) == 2 && len(c) >= 2 {
				lang, country = l, c[:2]
			}
			break
		}
	}
	l := map[int]string{propDisplayLanguage: lang, propFormatLanguage: lang, propFileSeparator: "/", propTmpdir: "/tmp", propLineSeparator: "\n",
		propNativeEncoding: "UTF-8", propArch: arch, propOS: "Linux", propOSVersion: version, propPathSeparator: ":", propDataModel: "64", propEndian: "little",
		propUnicode: "UnicodeLittle", propJnuEncoding: "UTF-8", propUserDir: dir, propUserHome: home, propUserName: name}
	if country != "" {
		l[0], l[5] = country, country
	}
	r := t.NewArray(t.VM.ArrayOf(t.VM.Well.String), propCount)
	if r == 0 {
		return 0
	}
	for i, s := range l {
		e := t.NewString(s)
		if e == 0 {
			return 0
		}
		t.VM.SetElem(r, i, e)
	}
	return uint64(r)
}

// vmProperties are names and values in turns.
func vmProperties(t *vm.Thread, _ vm.Args) uint64 {
	o := &t.VM.Options
	l := []string{
		"java.home", o.JavaHome, "java.class.path", o.ClassPath, "java.vm.specification.name", "Java Virtual Machine Specification",
		"java.vm.specification.vendor", "Oracle Corporation", "java.vm.specification.version", "25", "java.vm.name", "Roma", "java.vm.vendor", "Gopher",
		"java.vm.version", "1", "java.vm.info", "mixed mode", "java.library.path", "/usr/lib", "jdk.debug", "release",
		"sun.nio.MaxDirectMemorySize", "-1", "sun.boot.library.path", o.JavaHome + "/lib", "java.vm.compressedOopsMode", "32-bit",
	}
	given := map[string]bool{}
	for _, p := range o.Properties {
		given[p[0]] = true
	}
	r := make([]string, 0, len(l)+2*len(o.Properties))
	for i := 0; i < len(l); i += 2 {
		if !given[l[i]] {
			r = append(r, l[i], l[i+1])
		}
	}
	for _, p := range o.Properties {
		r = append(r, p[0], p[1])
	}
	a := t.NewArray(t.VM.ArrayOf(t.VM.Well.String), len(r)+2) // null ends it
	if a == 0 {
		return 0
	}
	for i, s := range r {
		e := t.NewString(s)
		if e == 0 {
			return 0
		}
		t.VM.SetElem(a, i, e)
	}
	return uint64(a)
}

func environ(t *vm.Thread, _ vm.Args) uint64 {
	var l []string
	for _, e := range os.Environ() {
		if k, v, ok := strings.Cut(e, "="); ok && k != "" {
			l = append(l, k, v)
		}
	}
	c := t.VM.Well.Arrays['B']
	r := t.NewArray(t.VM.ArrayOf(c), len(l))
	if r == 0 {
		return 0
	}
	for i, s := range l {
		b := t.NewArray(c, len(s))
		if b == 0 {
			return 0
		}
		copy(t.VM.Bytes(b), s)
		t.VM.SetElem(r, i, b)
	}
	return uint64(r)
}

// zone is the name of the time zone of the system, such as Europe/Berlin.
func zone() string {
	if z := strings.TrimPrefix(os.Getenv("TZ"), ":"); z != "" {
		return z
	}
	if b, err := os.ReadFile("/etc/timezone"); err == nil {
		if z := strings.TrimSpace(string(b)); z != "" {
			return z
		}
	}
	if p, err := os.Readlink("/etc/localtime"); err == nil {
		if _, z, ok := strings.Cut(p, "zoneinfo/"); ok {
			return z
		}
	}
	return ""
}
