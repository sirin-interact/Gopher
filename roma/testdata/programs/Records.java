// Records: canonical and compact constructors, equals, hashCode and toString.
import java.lang.reflect.RecordComponent;
import java.util.List;
import java.util.Locale;

public class Records {

    record RecordsPoint(int x, int y) {
    }

    record RecordsLine(RecordsPoint from, RecordsPoint to) {
    }

    record RecordsAll(byte b, short s, int i, long l, char c, float f,
            double d, boolean z, String name, Object other) {
    }

    record RecordsBox<T>(T value) {
    }

    record RecordsBound<T extends Comparable<T>>(T min, T max) {
    }

    record RecordsAge(int years) {
        RecordsAge {
            if (years < 0) {
                throw new IllegalArgumentException("negative years: " + years);
            }
            if (years > 150) {
                years = 150;
            }
        }

        RecordsAge(String text) {
            this(Integer.parseInt(text));
        }
    }

    record RecordsTrim(String raw) {
        RecordsTrim {
            raw = raw == null ? "" : raw.trim();
        }
    }

    // Declared members win over the implicit record ones.
    record RecordsCustom(int v) {
        @Override
        public String toString() {
            return "Custom[" + v + "]";
        }

        @Override
        public boolean equals(Object o) {
            return o instanceof RecordsCustom other && other.v % 10 == v % 10;
        }

        @Override
        public int hashCode() {
            return Math.floorMod(v, 10);
        }
    }

    record RecordsA(int v) {
    }

    record RecordsB(int v) {
    }

    record RecordsWithArray(int[] items) {
    }

    static void s(String label, Object value) {
        System.out.println(label + ": " + value);
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    public static void main(String[] args) {
        recordBasics();
        allTypes();
        compactConstructors();
        nestedRecords();
        genericRecords();
        recordComponents();
        recordPatterns();
        specialEquality();
    }

    static void recordBasics() {
        RecordsPoint p1 = new RecordsPoint(3, 4);
        RecordsPoint p2 = new RecordsPoint(3, 4);
        RecordsPoint p3 = new RecordsPoint(4, 3);
        s("point.toString", p1.toString());
        s("point.toString.concat", "" + p2);
        s("point.equals", p1.equals(p2));
        s("point.equals.reversed", p2.equals(p1));
        s("point.equals.diff", p1.equals(p3));
        s("point.equals.self", p1.equals(p1));
        s("point.equals.null", p1.equals(null));
        s("point.equals.other", p1.equals("3,4"));
        s("point.equals.symmetric", p1.equals(p2) && p2.equals(p1));
        s("point.hashCode.equal", p1.hashCode() == p2.hashCode());
        s("point.hashCode.value", p1.hashCode());
        s("point.hashCode.diff", p1.hashCode() != p3.hashCode());
        // Same component values in another record class are not equal.
        s("point.vs.a", p1.equals(new RecordsA(3)));
        s("a.vs.b", new RecordsA(7).equals(new RecordsB(7)));
        s("a.toString", new RecordsA(7).toString());
        s("box.toString", new RecordsBox<>("x").toString());
        s("list.toString", List.of(p1, p2).toString());
        s("list.contains", List.of(p1).contains(p2));
    }

    static void allTypes() {
        RecordsAll a = new RecordsAll((byte) -128, (short) 32000, Integer.MIN_VALUE,
                Long.MAX_VALUE, 'x', Float.NaN, -0.0d, true, "name", 42L);
        RecordsAll b = new RecordsAll((byte) -128, (short) 32000, Integer.MIN_VALUE,
                Long.MAX_VALUE, 'x', Float.NaN, -0.0d, true, "name", 42L);
        s("all.b", a.b());
        s("all.s", a.s());
        s("all.i", a.i());
        s("all.l", a.l());
        s("all.c", a.c());
        s("all.f", a.f());
        s("all.d", a.d());
        s("all.z", a.z());
        s("all.name", a.name());
        s("all.other", a.other());
        s("all.toString", a.toString());
        s("all.equals", a.equals(b));
        s("all.hashCode.equal", a.hashCode() == b.hashCode());
        s("all.hashCode.value", a.hashCode());
        // NaN compares equal inside records.
        RecordsAll nan = new RecordsAll((byte) 0, (short) 0, 0, 0L, '0',
                Float.NaN, Double.NaN, false, "n", null);
        RecordsAll nan2 = new RecordsAll((byte) 0, (short) 0, 0, 0L, '0',
                Float.NaN, Double.NaN, false, "n", null);
        s("all.nan.equals", nan.equals(nan2));
        s("all.nan.toString", nan.toString());
        // Negative zero differs from zero.
        RecordsAll negz = new RecordsAll((byte) 0, (short) 0, 0, 0L, '0',
                -0.0f, -0.0d, false, "n", null);
        RecordsAll zero = new RecordsAll((byte) 0, (short) 0, 0, 0L, '0',
                0.0f, 0.0d, false, "n", null);
        s("all.negzero.equals", negz.equals(zero));
        s("all.negzero.hash.diff", negz.hashCode() != zero.hashCode());
        // Components widen when passed to the canonical constructor.
        RecordsAll coerced = new RecordsAll((byte) 1, (short) 2, 3, 4L, 'c', 5.5f, 6.25d, false, "c", "c");
        s("all.coerced.toString", coerced.toString());
        RecordsAll fromLongs = new RecordsAll((byte) ((int) 128 % 256 - 256), (short) 65535,
                0, 0L, '\0', 0.0f, 0.0d, false, null, null);
        s("all.nulls.toString", fromLongs.toString());
        s("all.nulls.equals", fromLongs.equals(new RecordsAll((byte) (128 % 128), (short) 65535,
                0, 0L, '\0', 0.0f, 0.0d, false, null, null)));
        s("all.min.doubles", new RecordsAll((byte) 0, (short) 0, 0, 0L, '0',
                Float.MIN_VALUE, Double.MIN_VALUE, false, "m", null).toString());
    }

    static void compactConstructors() {
        s("age.ok", new RecordsAge(30).years());
        s("age.zero", new RecordsAge(0).years());
        s("age.clamped", new RecordsAge(200).years());
        s("age.from.string", new RecordsAge("44").years());
        try {
            new RecordsAge(-1);
            s("age.negative", "no-error");
        } catch (IllegalArgumentException e) {
            err("age.negative", e);
        }
        try {
            new RecordsAge("bad");
            s("age.bad.string", "no-error");
        } catch (NumberFormatException e) {
            err("age.bad.string", e);
        }
        // The compact constructor normalises before the field is set.
        RecordsTrim t = new RecordsTrim("  padded  ");
        s("trim.stored", "[" + t.raw() + "]");
        s("trim.equals.normalized", new RecordsTrim("x").equals(new RecordsTrim(" x ")));
        s("trim.null", "[" + new RecordsTrim(null).raw() + "]");
        s("trim.empty", "[" + new RecordsTrim("").raw() + "]");
        // Declared members replace the generated ones.
        RecordsCustom c1 = new RecordsCustom(11);
        RecordsCustom c2 = new RecordsCustom(21);
        RecordsCustom c3 = new RecordsCustom(5);
        s("custom.toString", c1.toString());
        s("custom.equals.mod", c1.equals(c2));
        s("custom.equals.strange", c1.equals(c3));
        s("custom.hashCode.mod", c1.hashCode() == c2.hashCode());
        s("custom.hashCode.value", c1.hashCode());
    }

    static void nestedRecords() {
        RecordsLine line = new RecordsLine(new RecordsPoint(0, 0), new RecordsPoint(2, 5));
        RecordsLine same = new RecordsLine(new RecordsPoint(0, 0), new RecordsPoint(2, 5));
        s("line.toString", line.toString());
        s("line.equals", line.equals(same));
        s("line.hashCode.equal", line.hashCode() == same.hashCode());
        s("line.hashCode.value", line.hashCode());
        RecordsLine diff = new RecordsLine(new RecordsPoint(0, 0), new RecordsPoint(3, 5));
        s("line.equals.diff", line.equals(diff));
        // A generic record can wrap another record.
        RecordsLine lineValue = new RecordsLine(new RecordsPoint(0, 0), new RecordsPoint(1, 1));
        RecordsBox<RecordsLine> boxed = new RecordsBox<>(lineValue);
        s("line.boxed.toString", boxed.toString());
        s("line.boxed.inner", boxed.value().to().toString());
        s("line.boxed.equals", boxed.equals(new RecordsBox<>(
                new RecordsLine(new RecordsPoint(0, 0), new RecordsPoint(1, 1)))));
        RecordsLine list = new RecordsLine(new RecordsPoint(-1, -2), new RecordsPoint(1, 2));
        s("line.list", List.of(line, list).toString());
        s("line.list.contains", List.of(line).contains(same));
    }

    static void genericRecords() {
        RecordsBox<String> box = new RecordsBox<>("payload");
        RecordsBox<String> same = new RecordsBox<>("payload");
        RecordsBox<Integer> other = new RecordsBox<>(1);
        s("box.value", box.value());
        s("box.equals", box.equals(same));
        s("box.equals.other", box.equals(other));
        s("box.hashCode.equal", box.hashCode() == same.hashCode());
        s("box.hashCode.value", box.hashCode());
        s("box.toString", box.toString());
        s("box.null.equals", new RecordsBox<String>(null).equals(new RecordsBox<String>(null)));
        s("box.null.toString", new RecordsBox<String>(null).toString());
        RecordsBound<Integer> range = new RecordsBound<>(1, 100);
        s("bound.toString", range.toString());
        s("bound.min", range.min());
        s("bound.max", range.max());
        s("bound.equals", range.equals(new RecordsBound<>(1, 100)));
        RecordsBound<String> words = new RecordsBound<>("a", "z");
        s("bound.words.toString", words.toString());
        s("bound.generic.hashCode", new RecordsBox<>("x").hashCode() == new RecordsBox<>("x").hashCode());
        RecordsBox<RecordsBox<Integer>> deep = new RecordsBox<>(new RecordsBox<>(7));
        s("deep.toString", deep.toString());
        s("deep.value", deep.value().value());
        // Records inside generic bounds keep their type arguments in the
        // component accessor signature.
        RecordsBox<List<Integer>> listOfBoxes = new RecordsBox<>(List.of(1, 2, 3));
        s("boxed.list.toString", listOfBoxes.toString());
    }

    static void recordComponents() {
        s("point.isRecord", RecordsPoint.class.isRecord());
        RecordComponent[] pcs = RecordsPoint.class.getRecordComponents();
        s("point.components", pcs.length);
        for (RecordComponent rc : pcs) {
            s("point.component", rc.getName() + ":" + rc.getType().getName()
                    + " accessor=" + rc.getAccessor().getName());
        }
        try {
            RecordComponent rc = RecordsPoint.class.getRecordComponents()[0];
            Object value = rc.getAccessor().invoke(new RecordsPoint(9, 8));
            s("point.component.invoke", value);
        } catch (ReflectiveOperationException e) {
            err("point.component.invoke", e);
        }
        RecordComponent[] allComponents = RecordsAll.class.getRecordComponents();
        s("all.components.count", allComponents.length);
        for (RecordComponent rc : allComponents) {
            s("all.component.name", rc.getName());
        }
        // Generic records expose type variables in their components.
        RecordComponent[] boxComponents = RecordsBox.class.getRecordComponents();
        s("box.component.name", boxComponents[0].getName());
        s("box.component.type", boxComponents[0].getGenericType().getTypeName());
        s("box.component.generic", boxComponents[0].getType().getTypeName());
        RecordComponent[] boundComponents = RecordsBound.class.getRecordComponents();
        s("bound.component.type", boundComponents[0].getGenericType().getTypeName());
        s("nested.component.name", RecordsLine.class.getRecordComponents()[0].getName());
        s("nested.component.type", RecordsLine.class.getRecordComponents()[0].getType().getName());
        s("records.list", List.of(RecordsPoint.class, RecordsBox.class).size());
        s("records.upper", RecordsPoint.class.getSimpleName().toUpperCase(Locale.ROOT));
    }

    static void recordPatterns() {
        Object p = new RecordsPoint(3, 4);
        Object line = new RecordsLine(new RecordsPoint(0, 0), new RecordsPoint(1, 1));
        Object box = new RecordsBox<>("text");
        Object scalar = 42;
        if (p instanceof RecordsPoint(int x, int y)) {
            s("pattern.point", x * 10 + y);
        }
        if (p instanceof RecordsPoint(var x, int y)) {
            s("pattern.point.var", x + y);
        }
        if (line instanceof RecordsLine(RecordsPoint(var fx, var fy), RecordsPoint(var tx, var ty))) {
            s("pattern.nested", fx + "," + fy + "->" + tx + "," + ty);
        }
        if (box instanceof RecordsBox(var v)) {
            s("pattern.boxed", String.valueOf(v).length());
        }
        if (p instanceof RecordsBox(var ignored)) {
            s("pattern.boxed.wrong", "no");
        }
        if (scalar instanceof RecordsPoint) {
            s("pattern.scalar", "no");
        }
        String verdict = switch (p) {
            case RecordsPoint(int x, int y) when x == 0 && y == 0 -> "origin";
            case RecordsPoint(int x, int y) when x == y -> "diagonal";
            case RecordsPoint(int x, int y) -> "off-diagonal";
            default -> "other";
        };
        s("pattern.switch", verdict);
        int diag = switch (new RecordsPoint(5, 5)) {
            case RecordsPoint(int v, int w) when v == w -> v + w;
            case RecordsPoint(int v, int w) -> v - w;
        };
        s("pattern.switch.diag", diag);
    }

    static void specialEquality() {
        int[] shared = { 1, 2, 3 };
        RecordsWithArray r1 = new RecordsWithArray(shared);
        RecordsWithArray r2 = new RecordsWithArray(shared);
        RecordsWithArray r3 = new RecordsWithArray(new int[] { 1, 2, 3 });
        // Array components compare by identity, so equal content is not equal.
        s("array.same.instance", r1.equals(r2));
        s("array.copy.content", r1.equals(r3));
        s("array.length", shared.length);
        // Records with Object components use ordinary Object equality.
        Object value = new StringBuilder("sb");
        RecordsBox<Object> withRef = new RecordsBox<>(value);
        RecordsBox<Object> sameRef = new RecordsBox<>(value);
        s("object.equals.ref", withRef.equals(sameRef));
        s("object.equals.copy", withRef.equals(new RecordsBox<>(new StringBuilder("sb"))));
        s("object.equals.null", withRef.equals(new RecordsBox<>(null)));
        // Self equality and hash contract for records used as map keys.
        RecordsPoint key = new RecordsPoint(1, 2);
        java.util.HashMap<RecordsPoint, String> map = new java.util.HashMap<>();
        map.put(key, "found");
        s("map.get", map.get(new RecordsPoint(1, 2)));
        s("map.get.missing", map.get(new RecordsPoint(2, 1)));
        s("map.size", map.size());
        map.put(new RecordsPoint(1, 2), "replaced");
        s("map.size.after", map.size());
        s("map.value.after", map.get(key));
        // Local record declared inside a method body.
        record LocalPair(String a, String b) {
        }
        LocalPair lp = new LocalPair("x", "y");
        s("local.toString", lp.toString());
        s("local.equals", lp.equals(new LocalPair("x", "y")));
        s("local.hashCode", lp.hashCode() == new LocalPair("x", "y").hashCode());
    }
}