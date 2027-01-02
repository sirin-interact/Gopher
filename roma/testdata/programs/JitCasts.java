// instanceof and casts over a hierarchy that is twelve levels deep, over
// interfaces, over arrays of objects, of arrays and of primitive types, with
// null, with pattern matching and with casts that fail in the middle of a hot
// loop and are caught.
import java.util.Locale;

public class JitCasts {
    static final int CALLS = 5200;
    static final int DEPTHS = 13;

    interface Body {
        long run(int a);
    }

    interface JitCastIface1 {
        long f1(int k);
    }

    interface JitCastIface2 {
        long f2(int k);
    }

    static class JitCastL0 implements JitCastIface1 {
        final int tag;

        JitCastL0(int tag) {
            this.tag = tag;
        }

        @Override
        public long f1(int k) {
            return tag + k;
        }

        long own(int k) {
            return tag * 31 + k;
        }
    }

    static class JitCastL1 extends JitCastL0 {
        JitCastL1(int t) {
            super(t * 2 + 1);
        }
    }

    static class JitCastL2 extends JitCastL1 implements JitCastIface2 {
        JitCastL2(int t) {
            super(t * 2 + 1);
        }

        @Override
        public long f2(int k) {
            return tag * 3 + k;
        }
    }

    static class JitCastL3 extends JitCastL2 {
        JitCastL3(int t) {
            super(t * 2 + 1);
        }
    }

    static class JitCastL4 extends JitCastL3 {
        JitCastL4(int t) {
            super(t * 2 + 1);
        }
    }

    static class JitCastL5 extends JitCastL4 implements JitCastIface1 {
        JitCastL5(int t) {
            super(t * 2 + 1);
        }
    }

    static class JitCastL6 extends JitCastL5 {
        JitCastL6(int t) {
            super(t * 2 + 1);
        }
    }

    static class JitCastL7 extends JitCastL6 {
        JitCastL7(int t) {
            super(t * 2 + 1);
        }
    }

    static class JitCastL8 extends JitCastL7 {
        JitCastL8(int t) {
            super(t * 2 + 1);
        }
    }

    static class JitCastL9 extends JitCastL8 {
        JitCastL9(int t) {
            super(t * 2 + 1);
        }
    }

    static class JitCastL10 extends JitCastL9 {
        JitCastL10(int t) {
            super(t * 2 + 1);
        }
    }

    static class JitCastL11 extends JitCastL10 {
        JitCastL11(int t) {
            super(t * 2 + 1);
        }
    }

    static class JitCastL12 extends JitCastL11 {
        JitCastL12(int t) {
            super(t * 2 + 1);
        }
    }

    record JitCastRec(int a, long b) {
    }

    record JitCastRec2(JitCastRec inner, int b) {
    }

    record JitCastRec3(String name, JitCastRec2 pair) {
    }

    static JitCastL0 make(int depth, int seed) {
        int t = Math.abs(seed) % 40 + 1;
        return switch (Math.abs(depth) % DEPTHS) {
            case 0 -> new JitCastL0(t);
            case 1 -> new JitCastL1(t);
            case 2 -> new JitCastL2(t);
            case 3 -> new JitCastL3(t);
            case 4 -> new JitCastL4(t);
            case 5 -> new JitCastL5(t);
            case 6 -> new JitCastL6(t);
            case 7 -> new JitCastL7(t);
            case 8 -> new JitCastL8(t);
            case 9 -> new JitCastL9(t);
            case 10 -> new JitCastL10(t);
            case 11 -> new JitCastL11(t);
            default -> new JitCastL12(t);
        };
    }

    static void out(String label, long value) {
        System.out.println(label + ": " + value);
    }

    static void text(String label, String value) {
        System.out.println(label + ": " + value);
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    static void drive(String label, Body body) {
        long sum = 0;
        long first = 0;
        long middle = 0;
        long last = 0;
        for (int i = 0; i < CALLS; i++) {
            long r = body.run(i * 5 - 11);
            sum = sum * 31 + r;
            if (i == 0) {
                first = r;
            }
            if (i == CALLS / 2) {
                middle = r;
            }
            last = r;
        }
        out(label + ".first", first);
        out(label + ".middle", middle);
        out(label + ".last", last);
        out(label, sum);
    }

    public static void main(String[] args) {
        drive("cast.depth", JitCasts::depthTests);
        drive("cast.upDown", JitCasts::upDown);
        drive("cast.failed", JitCasts::failedCast);
        drive("cast.arrays", JitCasts::arrayTests);
        drive("cast.patterns", JitCasts::patternTests);
        drive("cast.records", JitCasts::recordTests);
        drive("cast.nulls", JitCasts::nullTests);
        drive("cast.iface", JitCasts::ifaceTests);
        spotChecks();
        System.out.println("jitcasts.done: 1");
    }

    // instanceof against every level of the hierarchy, where the object is made
    // at one of the levels and the tests run over all of them.
    static long depthTests(int a) {
        int depth = ((a % DEPTHS) + DEPTHS) % DEPTHS;
        Object o = make(depth, a);
        long hits = 0;
        long misses = 0;
        for (int level = 0; level < DEPTHS; level++) {
            Class<?> c = classAt(level);
            if (c.isInstance(o)) {
                hits++;
            } else {
                misses++;
            }
            if (o instanceof JitCastL0) {
                hits += 2;
            }
            if (o instanceof JitCastL12 l12 && l12.tag > 0) {
                hits += l12.tag;
            }
        }
        if (o instanceof JitCastIface1 i1) {
            hits += i1.f1(depth);
        }
        return hits * 31 + misses + depth;
    }

    static Class<?> classAt(int level) {
        return switch (level) {
            case 0 -> JitCastL0.class;
            case 1 -> JitCastL1.class;
            case 2 -> JitCastL2.class;
            case 3 -> JitCastL3.class;
            case 4 -> JitCastL4.class;
            case 5 -> JitCastL5.class;
            case 6 -> JitCastL6.class;
            case 7 -> JitCastL7.class;
            case 8 -> JitCastL8.class;
            case 9 -> JitCastL9.class;
            case 10 -> JitCastL10.class;
            case 11 -> JitCastL11.class;
            default -> JitCastL12.class;
        };
    }

    // Casts up the hierarchy and back down again, and the ones that need a
    // checkcast at run time.
    static long upDown(int a) {
        JitCastL0 base = make(Math.abs(a % DEPTHS), a);
        long acc = 0;
        Object asObject = base;
        JitCastIface1 asIface = base;
        acc = acc * 31 + ((JitCastL0) asObject).own(1);
        acc = acc * 31 + asIface.f1(2);
        if (base instanceof JitCastL2 l2) {
            acc = acc * 31 + l2.f2(3);
        } else {
            acc = acc * 31 + l2Level(base);
        }
        if (base instanceof JitCastL5 l5 && l5 instanceof JitCastL9 l9 && l9 instanceof JitCastL11 l11) {
            acc = acc * 31 + l11.tag;
        }
        if (base instanceof JitCastL9 l9 && l9 instanceof JitCastL11 deeper) {
            acc = acc * 31 + deeper.own(4);
        }
        JitCastL0 up = base;
        while (up instanceof JitCastL1 lower) {
            acc = acc * 31 + lower.tag;
            up = (JitCastL0) ((Object) lower);
            break;
        }
        return acc;
    }

    static long l2Level(JitCastL0 o) {
        return o instanceof JitCastL1 ? o.tag * 5 : o.tag * 7;
    }

    // A cast that fails in the middle of a loop and is caught there.
    static long failedCast(int a) {
        long acc = 0;
        int fails = 0;
        for (int i = 0; i < 6; i++) {
            Object o = (i == 3 || (i == 5 && a % 2 == 0)) ? "text" + i : make(i % DEPTHS, a + i);
            try {
                JitCastL2 l2 = (JitCastL2) o;
                acc = acc * 31 + l2.tag;
            } catch (ClassCastException e) {
                fails++;
                acc = acc * 31 + 7;
            }
        }
        return acc * 31 + fails;
    }

    // Arrays of objects, of arrays and of primitive types, checked and cast at
    // run time.
    static long arrayTests(int a) {
        Object[] mixed = {make(Math.abs(a % DEPTHS), a), "word", new int[]{1, 2, 3}, null,
                new String[2][], new long[3]};
        long acc = 0;
        int objects = 0;
        for (int i = 0; i < mixed.length; i++) {
            Object o = mixed[i];
            if (o instanceof JitCastL0 l0) {
                acc = acc * 31 + l0.own(i);
                objects++;
            } else if (o instanceof String s) {
                acc = acc * 31 + s.length();
            } else if (o instanceof int[] ints) {
                acc = acc * 31 + ints.length + ints[0];
            } else if (o instanceof String[][] strs) {
                acc = acc * 31 + strs.length;
            } else if (o instanceof long[] longs) {
                acc = acc * 31 + longs.length;
            } else if (o == null) {
                acc = acc * 31 + 5;
            }
        }
        acc = acc * 31 + objects;
        Object primitive = new byte[4];
        Object boxedPrimitive = primitive;
        acc = acc * 31 + (boxedPrimitive instanceof Object obj && obj == primitive ? 1 : 0);
        acc = acc * 31 + (primitive instanceof byte[] bytes ? bytes.length : 0);
        int[][] grid = {{1, 2}, {3}};
        Object asRows = grid;
        acc = acc * 31 + (asRows instanceof Object[] rows ? rows.length : 0);
        acc = acc * 31 + (grid[0] instanceof int[] ? grid[0].length : 0);
        acc = acc * 31 + (((Object) grid) instanceof Object[] rows ? rows.length : 0);
        JitCastIface1[] ifaces = {make(2, a), make(5, a)};
        acc = acc * 31 + ((JitCastL2) ifaces[0]).f2(1);
        acc = acc * 31 + (ifaces[1] instanceof JitCastL5 ? 1 : 0);
        try {
            Object[] strings = new String[2];
            strings[0] = a;
            acc = acc * 31 + strings.length;
        } catch (ArrayStoreException e) {
            acc = acc * 31 + 3;
        }
        try {
            Object[] deep = new JitCastL3[1];
            deep[0] = "no";
            acc = acc * 31 + deep.length;
        } catch (ArrayStoreException e) {
            acc = acc * 31 + 4;
        }
        return acc;
    }

    // instanceof patterns joined with && and a switch over types with guards.
    static long patternTests(int a) {
        Object o = pick(a);
        long acc = 0;
        if (o instanceof JitCastL0 first && first.tag > 5 && first instanceof JitCastL2) {
            acc = acc * 31 + first.tag;
        } else if (o instanceof String s && s.length() > 3 && !s.isEmpty()) {
            acc = acc * 31 + s.length();
        } else if (o instanceof int[] arr && arr.length > 1 && arr[0] < arr[arr.length - 1]) {
            acc = acc * 31 + arr.length;
        } else {
            acc = acc * 31 + describe(o);
        }
        acc = acc * 31 + switchOn(o);
        acc = acc * 31 + guarded(o);
        return acc;
    }

    static Object pick(int a) {
        int kind = ((a % 7) + 7) % 7;
        return switch (kind) {
            case 0 -> make(Math.abs(a), a);
            case 1 -> "longer word";
            case 2 -> new int[]{1, 5, 9};
            case 3 -> null;
            case 4 -> new JitCastRec(3, 4L);
            case 5 -> new JitCastRec2(new JitCastRec(5, 6L), 7);
            default -> 4711;
        };
    }

    static long describe(Object o) {
        return o == null ? -1 : o instanceof JitCastL0 l ? l.tag : o.toString().length();
    }

    static long switchOn(Object o) {
        return switch (o) {
            case null -> -100;
            case JitCastL5 l when l.tag > 20 -> l.tag * 2;
            case JitCastL3 l -> l.tag * 3;
            case JitCastL0 l -> l.tag * 4;
            case JitCastRec(int val, long big) -> val + (int) big;
            case JitCastRec2(JitCastRec inner, int b) -> inner.a() * 31 + b;
            case JitCastRec r -> r.a();
            case String s when s.startsWith("l") -> s.length() * 5;
            case String s -> s.length() * 6;
            case int[] arr -> arr.length * 7;
            case Integer i -> i.intValue() * 8;
            default -> -77;
        };
    }

    static long guarded(Object o) {
        if (o instanceof JitCastL0 l0 && l0 instanceof JitCastL4 l4 && l4.tag % 2 == 0) {
            return l4.tag;
        }
        if (o instanceof JitCastIface1 i1 && o instanceof JitCastIface2) {
            return i1.f1(1) + 1;
        }
        if (o instanceof String s && (s.equals("longer word") || s.length() == 0)) {
            return s.length() + 2;
        }
        return 0;
    }

    // Records inside of records, with record patterns.
    static long recordTests(int a) {
        JitCastRec inner = new JitCastRec(a, a * 2L);
        JitCastRec2 pair = new JitCastRec2(inner, a + 1);
        JitCastRec3 outer = new JitCastRec3("rec" + a, pair);
        Object o = ((a % 3) + 3) % 3 == 0 ? outer : ((a % 3) + 3) % 3 == 1 ? pair : inner;
        long acc = 0;
        if (o instanceof JitCastRec3(String name, JitCastRec2(JitCastRec rec, int b))) {
            acc = acc * 31 + rec.a() + b + name.length();
        } else if (o instanceof JitCastRec2(JitCastRec rec, int b)) {
            acc = acc * 31 + rec.a() * 31 + b;
        } else if (o instanceof JitCastRec rec) {
            acc = acc * 31 + rec.a() + (int) rec.b();
        }
        acc = acc * 31 + switchOn(o);
        acc = acc * 31 + (outer.equals(new JitCastRec3("rec" + a, pair)) ? 1 : 0);
        acc = acc * 31 + outer.hashCode() - pair.hashCode();
        return acc;
    }

    // instanceof and casts against null.
    static long nullTests(int a) {
        JitCastL0 base = a % 2 == 0 ? null : make(Math.abs(a % DEPTHS), a);
        long acc = 0;
        acc = acc * 31 + (base instanceof JitCastL0 ? 1 : 0);
        acc = acc * 31 + (base instanceof JitCastL12 ? 1 : 0);
        Object asObject = base;
        acc = acc * 31 + (asObject == null ? 1 : 0);
        if (base == null) {
            JitCastL0 copy = null;
            acc = acc * 31 + (copy instanceof JitCastL0 ? 1 : 0);
            acc = acc * 31 + switchOn(null);
        } else {
            JitCastL0 down = (JitCastL0) base;
            acc = acc * 31 + down.own(1);
        }
        try {
            JitCastL2 l2 = (JitCastL2) base;
            // A cast of null succeeds, so the value has to be tested as well.
            acc = acc * 31 + (l2 == null ? 0 : l2.tag);
        } catch (ClassCastException e) {
            acc = acc * 31 + 9;
        }
        return acc;
    }

    // The same objects seen through their interfaces, where the implementation
    // sits at a different level for every argument.
    static long ifaceTests(int a) {
        JitCastL0 base = make(Math.abs(a % DEPTHS), a);
        long acc = 0;
        JitCastIface1 first = base;
        acc = acc * 31 + first.f1(a);
        acc = acc * 31 + (base instanceof JitCastIface1 ? 1 : 0);
        acc = acc * 31 + (base instanceof JitCastIface2 ? 2 : 0);
        if (base instanceof JitCastIface2 second) {
            acc = acc * 31 + second.f2(a);
        }
        acc = acc * 31 + (base instanceof JitCastIface1 && base instanceof JitCastIface2 ? 3 : 0);
        acc = acc * 31 + ((JitCastIface1) base).f1(2);
        if (base instanceof JitCastL5 l5) {
            acc = acc * 31 + castDeep(base).own(3);
        } else {
            acc = acc * 31 + 0;
        }
        return acc;
    }

    static JitCastL5 castDeep(JitCastL0 o) {
        return (JitCastL5) o;
    }

    static long elementKind(Object o) {
        if (o instanceof int[] ints) {
            return 1 + ints.length;
        }
        if (o instanceof long[] longs) {
            return 2 + longs.length;
        }
        if (o instanceof String s) {
            return 3 + s.length();
        }
        if (o instanceof String[][] rows) {
            return 4 + rows.length;
        }
        return o == null ? 9 : 8;
    }

    static long matches(JitCastL0 o) {
        long hits = 0;
        for (int level = 0; level < DEPTHS; level++) {
            if (classAt(level).isInstance(o)) {
                hits++;
            }
        }
        return hits;
    }

    // Single results and the messages of the exceptions that are the subject of
    // this program.
    static void spotChecks() {
        for (int depth = 0; depth < DEPTHS; depth++) {
            JitCastL0 o = make(depth, 7);
            out("cast.spot.depth" + depth, matches(o));
            out("cast.spot.depth" + depth + ".switch", switchOn(o));
        }
        for (int kind = 0; kind < 7; kind++) {
            Object o = pick(kind * 3 + 1);
            out("cast.spot.pick" + kind, switchOn(o));
            out("cast.spot.pick" + kind + ".guarded", guarded(o));
        }
        try {
            Object o = "not a level";
            JitCastL4 l4 = (JitCastL4) o;
            out("cast.spot.castOk", l4.tag);
        } catch (Throwable t) {
            err("cast.spot.cast", t);
        }
        try {
            JitCastL0 up = new JitCastL1(3);
            JitCastL12 deep = (JitCastL12) up;
            out("cast.spot.castUp", deep.tag);
        } catch (Throwable t) {
            err("cast.spot.castUp", t);
        }
        try {
            Object[] strings = new String[1];
            strings[0] = 5;
            out("cast.spot.storeOk", strings.length);
        } catch (Throwable t) {
            err("cast.spot.store", t);
        }
        try {
            Object o = new int[3];
            long[] longs = (long[]) o;
            out("cast.spot.arrayCast", longs.length);
        } catch (Throwable t) {
            err("cast.spot.arrayCast", t);
        }
        Object[] objects = {new int[2], new long[2], "s", new String[1][], null};
        for (int i = 0; i < objects.length; i++) {
            out("cast.spot.element" + i, elementKind(objects[i]));
        }
        Object[] primitiveArrays = {new byte[1], new char[2], new short[3], new boolean[0],
                new double[1], new float[1]};
        for (int i = 0; i < primitiveArrays.length; i++) {
            out("cast.spot.primitive" + i, primitiveArrays[i] instanceof Object boxed ? 1 : 0);
        }
        Object rec = new JitCastRec3("r", new JitCastRec2(new JitCastRec(1, 2L), 3));
        out("cast.spot.record", switchOn(rec));
        out("cast.spot.recordGuarded", guarded(rec));
        out("cast.spot.recordNull", switchOn(null));
        text("cast.spot.nullInstanceof", String.valueOf(null instanceof JitCastL0));
        text("cast.spot.names", JitCastL0.class.getName() + "/" + JitCastL12.class.getName()
                + "/" + JitCastRec2.class.getName());
        text("cast.spot.format", String.format(Locale.ROOT, "%d/%d", CALLS, DEPTHS));
    }
}