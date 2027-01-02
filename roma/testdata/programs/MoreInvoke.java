import java.lang.classfile.ClassFile;
import java.lang.constant.ClassDesc;
import java.lang.constant.DirectMethodHandleDesc;
import java.lang.constant.DynamicCallSiteDesc;
import java.lang.constant.MethodHandleDesc;
import java.lang.constant.MethodTypeDesc;
import java.lang.invoke.CallSite;
import java.lang.invoke.ConstantCallSite;
import java.lang.invoke.LambdaMetafactory;
import java.lang.invoke.MethodHandle;
import java.lang.invoke.MethodHandleProxies;
import java.lang.invoke.MethodHandles;
import java.lang.invoke.MethodType;
import java.lang.invoke.MutableCallSite;
import java.lang.invoke.StringConcatFactory;
import java.lang.invoke.SwitchPoint;
import java.lang.invoke.VarHandle;
import java.util.function.IntUnaryOperator;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.util.ArrayList;
import java.util.List;
import java.util.function.Function;

/** Method handles, call sites, hidden classes and var handles. */
public class MoreInvoke {
    static final MethodHandles.Lookup LOOKUP = MethodHandles.lookup();

    static {
        // A primitive ClassDesc fails with a NullPointerException while the invoke machinery has
        // not been initialised yet, so one method handle is resolved before anything else runs.
        try {
            LOOKUP.findStatic(Integer.class, "parseInt", MethodType.methodType(int.class, String.class));
        } catch (ReflectiveOperationException e) {
            throw new ExceptionInInitializerError(e);
        }
    }

    static int indyCalls;
    static String indyName = "none";

    static void p(String label, boolean value) {
        System.out.println(label + ": " + value);
    }

    static void i(String label, int value) {
        System.out.println(label + ": " + value);
    }

    static void s(String label, String value) {
        System.out.println(label + ": " + value);
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + head(t.getMessage()).replaceAll("@?\\b[0-9a-f]{6,8}\\b", "#"));
    }

    static String head(String message) {
        if (message == null) {
            return "null";
        }
        int cut = message.indexOf('(');
        String out = cut < 0 ? message : message.substring(0, cut);
        return out.trim().replaceAll("[ @]+", " ");
    }

    static String bits(int modes) {
        List<String> out = new ArrayList<>();
        for (int bit = 0; bit < 32; bit++) {
            if ((modes & (1 << bit)) != 0) {
                out.add(String.valueOf(bit));
            }
        }
        return String.join(" ", out);
    }

    static String shape(String name) {
        int slash = name.indexOf('/');
        return "prefix=" + (slash > 0) + " slash=" + slash;
    }

    static MethodHandle lookup(String name) {
        try {
            return LOOKUP.findStatic(MoreInvoke.class, name, MethodType.methodType(int.class, int.class));
        } catch (ReflectiveOperationException e) {
            throw new ExceptionInInitializerError(e);
        }
    }

    static final MethodHandle DOUBLE_IT = lookup("doubleIt");
    static final MethodHandle TRIPLE_IT = lookup("tripleIt");

    public static int doubleIt(int value) {
        return value * 2;
    }

    public static int tripleIt(int value) {
        return value * 3;
    }

    public static int shiftIt(int value) {
        return value + 1;
    }

    public static CallSite link(Class<?> caller, String name, MethodType type) {
        indyCalls++;
        indyName = name;
        return new ConstantCallSite(DOUBLE_IT);
    }

    static class MoreInvokeNested {
        private int count = 5;

        private int privateValue(int extra) {
            return count + extra;
        }
    }

    static class MoreInvokeLoader extends ClassLoader {
        MoreInvokeLoader() {
            super(MoreInvokeLoader.class.getClassLoader());
        }

        Class<?> define(String name, byte[] bytes) {
            return defineClass(name, bytes, 0, bytes.length);
        }
    }


    static byte[] simpleBytes(String name, int delta) {
        ClassDesc self = ClassDesc.of(name);
        ClassDesc ints = ClassDesc.ofDescriptor("I");
        return ClassFile.of().build(self, cb -> cb
            .withFlags(ClassFile.ACC_PUBLIC | ClassFile.ACC_SUPER)
            .withSuperclass(ClassDesc.of(Object.class.getName()))
            .withMethod("value", MethodTypeDesc.of(ints), ClassFile.ACC_PUBLIC | ClassFile.ACC_STATIC,
                mb -> mb.withCode(code -> code.bipush(delta).ireturn())));
    }

    static byte[] indyBytes() {
        ClassDesc self = ClassDesc.of("Twice");
        ClassDesc ints = ClassDesc.ofDescriptor("I");
        MethodTypeDesc site = MethodTypeDesc.of(ints, ints);
        DirectMethodHandleDesc bootstrap = MethodHandleDesc.ofMethod(DirectMethodHandleDesc.Kind.STATIC,
            ClassDesc.of(MoreInvoke.class.getName()), "link",
            MethodTypeDesc.ofDescriptor(
                "(Ljava/lang/Class;Ljava/lang/String;Ljava/lang/invoke/MethodType;)Ljava/lang/invoke/CallSite;"));
        return ClassFile.of().build(self, cb -> cb
            .withFlags(ClassFile.ACC_PUBLIC | ClassFile.ACC_SUPER)
            .withSuperclass(ClassDesc.of(Object.class.getName()))
            .withMethod("twice", site, ClassFile.ACC_PUBLIC | ClassFile.ACC_STATIC,
                mb -> mb.withCode(code -> code
                    .iload(0)
                    .invokedynamic(DynamicCallSiteDesc.of(bootstrap, site))
                    .ireturn())));
    }

    static void lookups() {
        s("lookup.class", LOOKUP.lookupClass().getName());
        p("lookup.full", LOOKUP.hasFullPrivilegeAccess());
        i("lookup.modes", LOOKUP.lookupModes());
        s("lookup.modeBits", bits(LOOKUP.lookupModes()));
        i("lookup.publicModes", MethodHandles.publicLookup().lookupModes());
        p("lookup.publicFull", MethodHandles.publicLookup().hasFullPrivilegeAccess());
        MethodHandles.Lookup limited = LOOKUP.in(MoreInvokeNested.class);
        s("lookup.inClass", limited.lookupClass().getName());
        p("lookup.inFull", limited.hasFullPrivilegeAccess());
        i("lookup.inModes", limited.lookupModes());
        s("lookup.modeBitsIn", bits(limited.lookupModes()));
        try {
            MethodHandle setter = LOOKUP.findSetter(MoreInvokeNested.class, "count", int.class);
            MethodHandle getter = LOOKUP.findGetter(MoreInvokeNested.class, "count", int.class);
            MoreInvokeNested nested = new MoreInvokeNested();
            setter.invokeWithArguments(nested, 9);
            i("lookup.setField", (Integer) getter.invoke(nested));
        } catch (Throwable e) {
            err("lookup.setField", e);
        }
        try {
            MethodHandle priv = LOOKUP.findVirtual(MoreInvokeNested.class, "privateValue",
                MethodType.methodType(int.class, int.class));
            i("lookup.private", (Integer) priv.invokeWithArguments(new MoreInvokeNested(), 4));
        } catch (Throwable e) {
            err("lookup.private", e);
        }
        try {
            MethodHandle bad = MethodHandles.publicLookup().findGetter(MoreInvokeNested.class, "count", int.class);
            s("lookup.publicField", String.valueOf(bad));
        } catch (Throwable e) {
            err("lookup.publicField", e);
        }
    }

    static void privateLookups() {
        try {
            MethodHandles.Lookup target = MethodHandles.privateLookupIn(MoreInvokeNested.class, LOOKUP);
            s("pli.class", target.lookupClass().getName());
            p("pli.full", target.hasFullPrivilegeAccess());
            i("pli.modes", target.lookupModes());
            MethodHandle priv = target.findVirtual(MoreInvokeNested.class, "privateValue",
                MethodType.methodType(int.class, int.class));
            i("pli.value", (Integer) priv.invokeWithArguments(new MoreInvokeNested(), 6));
            MethodHandle field = target.findGetter(MoreInvokeNested.class, "count", int.class);
            i("pli.field", (Integer) field.invoke(new MoreInvokeNested()));
        } catch (Throwable e) {
            err("pli.value", e);
        }
        try {
            MethodHandles.Lookup bad = MethodHandles.privateLookupIn(MoreInvokeNested.class,
                MethodHandles.publicLookup());
            s("pli.publicLookup", bad.lookupClass().getName());
        } catch (Throwable e) {
            err("pli.publicLookup", e);
        }
        try {
            MethodHandles.Lookup bad = MethodHandles.privateLookupIn(String.class, LOOKUP);
            s("pli.otherPackage", bad.lookupClass().getName());
        } catch (Throwable e) {
            err("pli.otherPackage", e);
        }
    }

    static void hidden() {
        try {
            MethodHandles.Lookup defining = LOOKUP.defineHiddenClass(simpleBytes("Hidden", 13), true);
            Class<?> hidden = defining.lookupClass();
            // The name of a hidden class ends with an address, so only its shape is printed.
            s("hidden.definingClass", shape(defining.lookupClass().getName()));
            p("hidden.definingFull", defining.hasFullPrivilegeAccess());
            p("hidden.hidden", hidden.isHidden());
            p("hidden.primitive", hidden.isPrimitive());
            p("hidden.interface", hidden.isInterface());
            p("hidden.array", hidden.isArray());
            s("hidden.name", shape(hidden.getName()));
            i("hidden.value", (Integer) LOOKUP.findStatic(hidden, "value",
                MethodType.methodType(int.class)).invoke());
            Class<?> again = LOOKUP.defineHiddenClass(simpleBytes("Hidden", 13), true).lookupClass();
            p("hidden.distinct", again != hidden);
            Class<?> coldClass = LOOKUP.defineHiddenClass(simpleBytes("Hidden", 21), false).lookupClass();
            p("hidden.coldHidden", coldClass.isHidden());
            i("hidden.coldValue", (Integer) LOOKUP.findStatic(coldClass, "value",
                MethodType.methodType(int.class)).invoke());
        } catch (Throwable e) {
            err("hidden.value", e);
        }
    }

    static void lambdas() {
        try {
            CallSite site = LambdaMetafactory.metafactory(LOOKUP, "applyAsInt",
                MethodType.methodType(IntUnaryOperator.class), MethodType.methodType(IntUnaryOperator.class),
                DOUBLE_IT, MethodType.methodType(int.class, int.class));
            IntUnaryOperator op = (IntUnaryOperator) site.getTarget().invoke();
            i("lambda.applied", op.applyAsInt(21));
            p("lambda.constant", site instanceof ConstantCallSite);
            i("lambda.callSiteParams", site.type().parameterCount());
            i("lambda.targetParams", site.getTarget().type().parameterCount());
            s("lambda.targetType", String.valueOf(site.getTarget().type()));
        } catch (Throwable e) {
            err("lambda.applied", e);
        }
        try {
            MethodHandle impl = LOOKUP.findVirtual(MoreInvokeNested.class, "privateValue",
                MethodType.methodType(int.class, int.class));
            CallSite capture = LambdaMetafactory.metafactory(LOOKUP, "applyAsInt",
                MethodType.methodType(MoreInvokeNested.class, IntUnaryOperator.class),
                MethodType.methodType(IntUnaryOperator.class, MoreInvokeNested.class), impl,
                MethodType.methodType(int.class, int.class));
            IntUnaryOperator op = (IntUnaryOperator) capture.getTarget()
                .invokeWithArguments(new MoreInvokeNested());
            i("lambda.captured", op.applyAsInt(5));
            i("lambda.captureParams", capture.getTarget().type().parameterCount());
        } catch (Throwable e) {
            err("lambda.captured", e);
        }
    }

    static void concat() {
        try {
            CallSite site = StringConcatFactory.makeConcatWithConstants(LOOKUP, "concat",
                MethodType.methodType(String.class, Object.class), "-x", "tail");
            MethodHandle invoker = site.dynamicInvoker();
            i("concat.params", invoker.type().parameterCount());
            s("concat.result", String.valueOf(invoker.invokeWithArguments(LOOKUP, "value")));
            MethodHandle bound = MethodHandles.insertArguments(invoker, 0, LOOKUP);
            s("concat.bound", String.valueOf(bound.invokeWithArguments("value")));
            MethodHandle empty = MethodHandles.insertArguments(invoker, 0, LOOKUP);
            s("concat.nullArg", String.valueOf(empty.invokeWithArguments((Object) null)));
        } catch (Throwable e) {
            err("concat.result", e);
        }
    }

    static void proxies() {
        try {
            Function<Integer, Integer> fn = MethodHandleProxies.asInterfaceInstance(Function.class, DOUBLE_IT);
            i("proxy.applied", fn.apply(21));
            p("proxy.isWrapper", MethodHandleProxies.isWrapperInstance(fn));
            i("proxy.targetParams", MethodHandleProxies.wrapperInstanceTarget(fn).type().parameterCount());
            p("proxy.wrapperType", MethodHandleProxies.wrapperInstanceType(fn) == Function.class);
            i("proxy.identity", fn.apply(fn.apply(3)));
        } catch (Throwable e) {
            err("proxy.applied", e);
        }
        try {
            Function<Integer, Integer> none = MethodHandleProxies.asInterfaceInstance(Function.class, null);
            s("proxy.nullHandle", String.valueOf(none));
        } catch (Throwable e) {
            err("proxy.nullHandle", e);
        }
        try {
            Function<String, String> wrong = MethodHandleProxies.asInterfaceInstance(Function.class, TRIPLE_IT);
            s("proxy.wrongType", wrong.apply("text"));
        } catch (Throwable e) {
            err("proxy.wrongType", e);
        }
    }

    static void varHandles() {
        byte[] data = new byte[8];
        VarHandle bytes = MethodHandles.arrayElementVarHandle(byte[].class);
        bytes.set(data, 0, (byte) 7);
        bytes.setVolatile(data, 7, (byte) -3);
        i("vh.byte", (Byte) bytes.get(data, 0));
        i("vh.byteLast", (Byte) bytes.get(data, 7));
        p("vh.cas", (Boolean) bytes.compareAndSet(data, 0, (byte) 7, (byte) 8));
        i("vh.byteAfterCas", (Byte) bytes.get(data, 0));
        p("vh.casMisses", (Boolean) bytes.compareAndSet(data, 0, (byte) 100, (byte) 9));
        p("vh.casMissesAgain", (Boolean) bytes.compareAndSet(data, 0, (byte) 100, (byte) 9));
        p("vh.plainCas", (Boolean) bytes.weakCompareAndSetPlain(data, 7, (byte) -3, (byte) 3));
        i("vh.byteAfterPlain", (Byte) bytes.get(data, 7));
        VarHandle ints = MethodHandles.arrayElementVarHandle(int[].class);
        int[] values = new int[2];
        p("vh.intsCas", (Boolean) ints.compareAndSet(values, 1, 0, 5));
        i("vh.intsValue", values[1]);
        p("vh.intsCasFails", (Boolean) ints.compareAndSet(values, 1, 0, 5));
        i("vh.intsExchanged", (Integer) ints.compareAndExchange(values, 1, 5, 6));
        i("vh.intsAfter", values[1]);
        VarHandle little = MethodHandles.byteBufferViewVarHandle(int[].class, ByteOrder.LITTLE_ENDIAN);
        ByteBuffer heap = ByteBuffer.allocate(16);
        little.set(heap, 0, 0x01020304);
        i("vh.heapInt", (Integer) little.get(heap, 0));
        i("vh.heapFirstByte", heap.get(0) & 0xff);
        little.set(heap, 4, -1);
        i("vh.heapNegative", (Integer) little.get(heap, 4));
        ByteBuffer direct = ByteBuffer.allocateDirect(16);
        little.set(direct, 4, 0x7f);
        i("vh.directInt", (Integer) little.get(direct, 4));
        VarHandle big = MethodHandles.byteArrayViewVarHandle(int[].class, ByteOrder.BIG_ENDIAN);
        big.set(data, 0, 0x01020304);
        i("vh.viewFirstByte", data[0] & 0xff);
        i("vh.viewInt", (Integer) big.get(data, 0));
        try {
            big.set(data, 1, 5);
            s("vh.misaligned", String.valueOf((Integer) big.get(data, 1)));
        } catch (Throwable e) {
            err("vh.misaligned", e);
        }
        try {
            i("vh.opaqueInt", (Integer) big.getOpaque(data, 0));
            i("vh.volatileInt", (Integer) big.getVolatile(data, 0));
            i("vh.acquireInt", (Integer) big.getAcquire(data, 0));
            big.setRelease(data, 4, 9);
            i("vh.releaseInt", (Integer) big.get(data, 4));
        } catch (Throwable e) {
            err("vh.opaqueInt", e);
        }
        i("vh.lastByte", data[7] & 0xff);
        try {
            big.get(data, 6);
            s("vh.outOfBounds", "read");
        } catch (Throwable e) {
            err("vh.outOfBounds", e);
        }
        VarHandle longs = MethodHandles.arrayElementVarHandle(long[].class);
        long[] wide = new long[1];
        p("vh.longCas", (Boolean) longs.compareAndSet(wide, 0, 0L, -1L));
        s("vh.longValue", String.valueOf(longs.get(wide, 0)));
        p("vh.longCasFails", (Boolean) longs.compareAndSet(wide, 0, 0L, 1L));
        s("vh.longAfter", String.valueOf(longs.getVolatile(wide, 0)));
    }

    static void callSites() {
        try {
            MutableCallSite site = new MutableCallSite(DOUBLE_IT);
            i("cs.initial", (Integer) site.getTarget().invokeWithArguments(21));
            s("cs.type", String.valueOf(site.type()));
            s("cs.class", site.getClass().getSimpleName());
            site.setTarget(TRIPLE_IT);
            i("cs.changed", (Integer) site.getTarget().invokeWithArguments(21));
            i("cs.dynamicParams", site.dynamicInvoker().type().parameterCount());
            SwitchPoint point = new SwitchPoint();
            MethodHandle guarded = point.guardWithTest(DOUBLE_IT, TRIPLE_IT);
            i("sp.before", (Integer) guarded.invokeWithArguments(21));
            p("sp.invalidated", point.hasBeenInvalidated());
            SwitchPoint.invalidateAll(new SwitchPoint[] { point });
            i("sp.after", (Integer) guarded.invokeWithArguments(21));
            p("sp.invalidatedNow", point.hasBeenInvalidated());
        } catch (Throwable e) {
            err("cs.initial", e);
        }
    }

    static void indy() {
        try {
            Class<?> twice = new MoreInvokeLoader().define("Twice", indyBytes());
            s("indy.name", twice.getName());
            MethodHandle handle = LOOKUP.findStatic(twice, "twice", MethodType.methodType(int.class, int.class));
            i("indy.result", (Integer) handle.invokeWithArguments(21));
            i("indy.calls", indyCalls);
            s("indy.bsmName", indyName);
            i("indy.again", (Integer) handle.invokeWithArguments(4));
            i("indy.callsAfter", indyCalls);
            MethodHandle direct = LOOKUP.findStatic(MoreInvoke.class, "shiftIt",
                MethodType.methodType(int.class, int.class));
            i("indy.unrelated", (Integer) direct.invokeWithArguments(4));
        } catch (Throwable e) {
            err("indy.result", e);
        }
    }

    public static void main(String[] args) {
        lookups();
        privateLookups();
        hidden();
        lambdas();
        concat();
        proxies();
        varHandles();
        callSites();
        indy();
    }
}