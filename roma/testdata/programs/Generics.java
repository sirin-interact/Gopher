// Generic types, type variable bounds, bridge methods and unchecked casts.
import java.lang.reflect.Method;
import java.lang.reflect.TypeVariable;
import java.lang.reflect.WildcardType;
import java.lang.reflect.ParameterizedType;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;
import java.util.Locale;

public class Generics {

    interface GenericsPair<T> {
        T first();

        T second();
    }

    // Implements a generic interface, so javac must add bridge methods.
    static final class GenericsStringPair implements GenericsPair<String> {
        public String first() {
            return "one";
        }

        public String second() {
            return "two";
        }
    }

    static final class GenericsWord implements Comparable<GenericsWord> {
        final String text;

        GenericsWord(String text) {
            this.text = text;
        }

        public int compareTo(GenericsWord other) {
            return text.compareTo(other.text);
        }

        public String toString() {
            return text;
        }
    }

    // Generic box with a recursive lower-bounded wildcard in the bound.
    static final class GenericsBox<T extends Comparable<? super T>> {
        final T value;

        GenericsBox(T value) {
            this.value = value;
        }

        boolean greater(T other) {
            return value.compareTo(other) > 0;
        }

        T get() {
            return value;
        }
    }

    interface GenericsNamed {
        String name();
    }

    // Multiple bounds on a type parameter.
    static final class GenericsTagged<T extends Comparable<T> & GenericsNamed> {
        final T item;

        GenericsTagged(T item) {
            this.item = item;
        }

        T get() {
            return item;
        }
    }

    static void s(String label, Object value) {
        System.out.println(label + ": " + value);
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    static <T extends Number & Comparable<T>> String pickMax(T a, T b) {
        return a.compareTo(b) >= 0 ? "a=" + a : "b=" + b;
    }

    static <T extends Comparable<? super T>> T maxOf(T a, T b) {
        return a.compareTo(b) >= 0 ? a : b;
    }

    static <T> T sneaky(Object o) {
        return (T) o;
    }

    static <T> List<T> listOf(T... items) {
        s("varargs.array.class", items.getClass().getName());
        return Arrays.asList(items);
    }

    static int sumOf(List<? extends Number> xs) {
        long total = 0;
        for (Number n : xs) {
            total += n.longValue();
        }
        return (int) total;
    }

    static void pushInto(List<? super Integer> out, int v) {
        out.add(v);
    }

    static <T> T head(List<? extends T> xs) {
        return xs.isEmpty() ? null : xs.get(0);
    }

    static <T> T captureOf(List<? extends T> xs) {
        return head(xs);
    }

    static String describe(List<?> xs) {
        return "size=" + xs.size();
    }

    public static void main(String[] args) {
        boundedTypes();
        boxComparisons();
        multiBounds();
        bridgeMethods();
        rawTypes();
        deferredCasts();
        wildcards();
        varargsAndErasure();
        typeParameterMetadata();
        superTypeBindings();
    }

    static void boundedTypes() {
        s("bounded.max.integers", pickMax(3, 7));
        s("bounded.max.reversed", pickMax(7, 3));
        s("bounded.max.equal", pickMax(-5, -5));
        s("bounded.max.doubles", pickMax(2.5, -0.5));
        s("bounded.max.longs", pickMax(Long.MIN_VALUE, Long.MAX_VALUE));
        s("bounded.maxof.strings", maxOf("apple", "banana"));
        s("bounded.maxof.empty", maxOf("", "x"));
        s("bounded.maxof.equal.strings", maxOf("same", "same"));
        s("bounded.maxof.ints", maxOf(7, 3));
        s("bounded.maxof.longs", maxOf(5L, -5L));
        s("bounded.maxof.doubles", maxOf(1.25, -3.5));
        s("bounded.pickmax.float", pickMax(1.5f, 0.5f));
        s("bounded.pickmax.chars", Integer.toString('a' < 'b' ? 1 : 0));
        GenericsWord wa = new GenericsWord("pear");
        GenericsWord wb = new GenericsWord("plum");
        s("bounded.maxof.words", maxOf(wa, wb).toString());
    }

    static void boxComparisons() {
        GenericsBox<String> a = new GenericsBox<>("m");
        GenericsBox<String> b = new GenericsBox<>("z");
        s("box.greater.false", a.greater(b.get()));
        s("box.greater.true", b.greater(a.get()));
        s("box.greater.self", b.greater(b.get()));
        GenericsBox<Integer> n = new GenericsBox<>(Integer.MIN_VALUE);
        s("box.greater.int", n.greater(Integer.MAX_VALUE));
        s("box.get", n.get());
        try {
            GenericsBox<Integer> bad = (GenericsBox<Integer>) (GenericsBox<?>) new GenericsBox<>("s");
            Integer v = bad.get();
            s("box.bad", v);
        } catch (ClassCastException e) {
            err("box.bad.cast", e);
        }
    }

    // Both bounds of GenericsTagged satisfied by one nested helper type.
    static final class GenericsLabel implements Comparable<GenericsLabel>, GenericsNamed {
        final String text;

        GenericsLabel(String text) {
            this.text = text;
        }

        public int compareTo(GenericsLabel other) {
            return text.compareTo(other.text);
        }

        public String name() {
            return text;
        }
    }

    static void multiBounds() {
        GenericsTagged<GenericsLabel> t = new GenericsTagged<>(new GenericsLabel("tag"));
        s("tag.get", t.get());
        s("tag.name", t.get().name());
        s("tag.compareTo", t.get().compareTo(new GenericsLabel("tab")));
        GenericsTagged<GenericsLabel> a = new GenericsTagged<>(new GenericsLabel("aa"));
        GenericsTagged<GenericsLabel> b = new GenericsTagged<>(new GenericsLabel("ab"));
        s("tag.pair", a.get().name() + ">" + b.get().name() + " " + (a.get().compareTo(b.get()) > 0));
    }

    static void printMethods(String label, Class<?> cls) {
        Method[] ms = cls.getDeclaredMethods();
        String[] lines = new String[ms.length];
        for (int k = 0; k < ms.length; k++) {
            Method m = ms[k];
            lines[k] = m.getName() + Arrays.toString(m.getParameterTypes())
                    + "->" + m.getReturnType().getName()
                    + " bridge=" + m.isBridge()
                    + " synthetic=" + m.isSynthetic();
        }
        Arrays.sort(lines);
        s(label + ".count", lines.length);
        for (String line : lines) {
            s(label + ".method", line);
        }
    }

    static void bridgeMethods() {
        printMethods("bridge.pair", GenericsStringPair.class);
        printMethods("bridge.word", GenericsWord.class);
        Method bridge = null;
        for (Method m : GenericsStringPair.class.getDeclaredMethods()) {
            if (m.isBridge() && m.getName().equals("first")) {
                bridge = m;
            }
        }
        try {
            s("bridge.first.return", bridge.getReturnType().getName());
            s("bridge.first.invoke", bridge.invoke(new GenericsStringPair()));
        } catch (ReflectiveOperationException e) {
            err("bridge.invoke", e);
        }
        // Calling the erased method through a Comparable reference dispatches
        // into the bridge and then fails on the argument type.
        Comparable raw = new GenericsWord("b");
        try {
            raw.compareTo("a");
            s("bridge.word.raw", "no-cast");
        } catch (ClassCastException e) {
            err("bridge.word.raw", e);
        }
        s("bridge.word.direct", Integer.toString(new GenericsWord("b").compareTo(new GenericsWord("a"))));
    }

    static void rawTypes() {
        List raw = new ArrayList();
        raw.add("a");
        raw.add(2);
        s("raw.size", raw.size());
        s("raw.get.0.class", raw.get(0).getClass().getName());
        s("raw.get.1.class", raw.get(1).getClass().getName());
        try {
            Integer bad = (Integer) raw.get(0);
            s("raw.bad", bad);
        } catch (ClassCastException e) {
            err("raw.bad", e);
        }
        List<Integer> typed = (List<Integer>) raw;
        try {
            Integer x = typed.get(0);
            s("raw.typed", x);
        } catch (ClassCastException e) {
            err("raw.typed", e);
        }
        // Raw type erases the element type, so a String slips into a
        // List<Number> and only blows up when read as a Number.
        List<Number> numbers = (List<Number>) (List<?>) raw;
        try {
            Number n = numbers.get(1);
            s("raw.numbers", n);
        } catch (ClassCastException e) {
            err("raw.numbers", e);
        }
        java.util.Map rawMap = new java.util.HashMap();
        rawMap.put("k", 1);
        s("rawmap.size", rawMap.size());
        java.util.Map<Integer, String> typedMap = (java.util.Map<Integer, String>) rawMap;
        try {
            String v = typedMap.get(1);
            s("rawmap.value", v);
        } catch (ClassCastException e) {
            err("rawmap.value", e);
        }
        try {
            for (Object entry : rawMap.entrySet()) {
                java.util.Map.Entry<Integer, String> casted = (java.util.Map.Entry<Integer, String>) entry;
                Integer key = casted.getKey();
                s("rawmap.entry", key);
            }
        } catch (ClassCastException e) {
            err("rawmap.entry", e);
        }
        List rawOuter = new ArrayList();
        rawOuter.add(raw);
        List<List<Integer>> rawInner = (List<List<Integer>>) rawOuter;
        try {
            List<Integer> inner = rawInner.get(0);
            Integer x = inner.get(1);
            s("raw.nested", x);
        } catch (ClassCastException e) {
            err("raw.nested", e);
        }
    }

    static void deferredCasts() {
        // The cast inside sneaky is unchecked, so it happens where the
        // result is used, not where the method returns.
        try {
            String text = sneaky(42);
            s("sneaky.length", text.length());
        } catch (ClassCastException e) {
            err("sneaky.length", e);
        }
        try {
            CharSequence cs = sneaky(7.5);
            s("sneaky.charAt", cs.charAt(0));
        } catch (ClassCastException e) {
            err("sneaky.charAt", e);
        }
        s("sneaky.null", sneaky(null) == null);
        List<String> strings = sneaky(rawStrings());
        try {
            String first = strings.get(0);
            s("sneaky.list", first);
        } catch (ClassCastException e) {
            err("sneaky.list", e);
        }
    }

    static List<String> rawStrings() {
        List raw = new ArrayList();
        raw.add(99);
        return raw;
    }

    // A generic superclass binding its type argument at the subclass.
    static abstract class GenericsBase<T> {
        final T payload;

        GenericsBase(T payload) {
            this.payload = payload;
        }
    }

    static final class GenericsStringBox extends GenericsBase<String> {
        GenericsStringBox() {
            super("bound");
        }
    }

    static void superTypeBindings() {
        java.lang.reflect.Type gs = GenericsStringBox.class.getGenericSuperclass();
        s("super.generic.class", gs.getClass().getSimpleName());
        s("super.typeName", gs.getTypeName());
        ParameterizedType pt = (ParameterizedType) gs;
        s("super.argument", pt.getActualTypeArguments()[0].getTypeName());
        s("super.argument.class", ((Class<?>) pt.getActualTypeArguments()[0]).getName());
        s("super.raw.class", pt.getRawType().getTypeName());
        s("super.payload", new GenericsStringBox().payload);
        s("super.erased.super", GenericsStringBox.class.getSuperclass().getName());
        TypeVariable<?> btv = GenericsBase.class.getTypeParameters()[0];
        s("super.base.tv", btv.getName());
        s("super.base.bounds", btv.getBounds().length);
        s("super.base.bound", btv.getBounds()[0].getTypeName());
        GenericsBox<GenericsWord> boxed = new GenericsBox<>(new GenericsWord("deep"));
        s("super.boxed.word", boxed.get().text);
        s("super.boxed.word.name", boxed.get().getClass().getName());
    }

    static void wildcards() {
        List<Integer> ints = Arrays.asList(1, 2, 3, 4);
        s("wildcard.sum", sumOf(ints));
        s("wildcard.sum.empty", sumOf(List.<Integer>of()));
        s("wildcard.sum.doubles", sumOf(Arrays.asList(1.5, 2.25)));
        List<Integer> sink = new ArrayList<>();
        pushInto(sink, 7);
        pushInto(sink, -3);
        s("wildcard.super", sink);
        s("wildcard.head.int", head(ints));
        s("wildcard.head.empty", head(List.of()));
        s("wildcard.capture", captureOf(Arrays.asList("c", "d")));
        s("wildcard.describe", describe(ints));
        s("wildcard.describe.raw", describe(rawStrings()));
        // Wildcard type inspection through reflection.
        try {
            Method m = Generics.class.getMethod("sumOf", List.class);
            ParameterizedType pt = (ParameterizedType) m.getGenericParameterTypes()[0];
            WildcardType wt = (WildcardType) pt.getActualTypeArguments()[0];
            s("wildcard.reflect.lower", wt.getLowerBounds().length);
            s("wildcard.reflect.upper", wt.getUpperBounds()[0].getTypeName());
        } catch (NoSuchMethodException e) {
            err("wildcard.reflect", e);
        }
    }

    static void varargsAndErasure() {
        // Generic varargs create an Object[], not a typed array.
        List<Integer> li = listOf(1, 2, 3);
        s("varargs.int.size", li.size());
        s("varargs.int.first", li.get(0));
        List<String> ls = listOf("a");
        s("varargs.string.size", ls.size());
        List<Integer> empty = listOf();
        s("varargs.empty.size", empty.size());
        s("varargs.list.class", li.getClass().getName());
        s("varargs.mixed.size", listOf(1, "a").size());
        s("varargs.mixed.class", listOf(1, "a").getClass().getName());
        // At runtime the parameterized types are gone.
        s("erasure.box.class", new GenericsBox<>("x").getClass().getName());
        s("erasure.pair.class", new GenericsStringPair().getClass().getName());
        s("erasure.pair.interfaces", Arrays.toString(new GenericsStringPair().getClass().getInterfaces()));
        try {
            Method m = Generics.class.getMethod("head", List.class);
            s("erasure.head.generic", m.getGenericParameterTypes()[0].getTypeName());
        } catch (NoSuchMethodException e) {
            err("erasure.head", e);
        }
    }

    static void typeParameterMetadata() {
        s("class.box.typeparams", GenericsBox.class.getTypeParameters().length);
        TypeVariable<?> boxTv = GenericsBox.class.getTypeParameters()[0];
        s("class.box.tv.name", boxTv.getName());
        s("class.box.tv.bounds", boxTv.getBounds()[0].getTypeName());
        TypeVariable<?> tagTv = GenericsTagged.class.getTypeParameters()[0];
        s("class.tag.tv.name", tagTv.getName());
        s("class.tag.tv.bounds.count", tagTv.getBounds().length);
        for (int k = 0; k < tagTv.getBounds().length; k++) {
            s("class.tag.tv.bounds." + k, tagTv.getBounds()[k].getTypeName());
        }
        try {
            Method m = Generics.class.getMethod("pickMax", Number.class, Comparable.class);
            TypeVariable<?>[] tvs = m.getTypeParameters();
            s("method.pickMax.typeparams", tvs.length);
            s("method.pickMax.tv.name", tvs[0].getName());
            s("method.pickMax.tv.bounds.count", tvs[0].getBounds().length);
            for (int k = 0; k < tvs[0].getBounds().length; k++) {
                s("method.pickMax.tv.bounds." + k, tvs[0].getBounds()[k].getTypeName());
            }
            s("method.pickMax.generic", m.getGenericParameterTypes()[0].getTypeName());
            Method maxOf = Generics.class.getMethod("maxOf", Comparable.class, Comparable.class);
            s("method.maxOf.bounds.count", maxOf.getTypeParameters()[0].getBounds().length);
            s("method.maxOf.bounds.0", maxOf.getTypeParameters()[0].getBounds()[0].getTypeName());
            Method sneakyM = Generics.class.getMethod("sneaky", Object.class);
            s("method.sneaky.typeparams", sneakyM.getTypeParameters().length);
            s("method.sneaky.return", sneakyM.getGenericReturnType().getTypeName());
            Method listOfM = Generics.class.getMethod("listOf", Object[].class);
            s("method.listOf.generic.return", listOfM.getGenericReturnType().getTypeName());
            s("method.listOf.varargs", listOfM.isVarArgs());
            Method pushM = Generics.class.getMethod("pushInto", List.class, int.class);
            ParameterizedType pLower = (ParameterizedType) pushM.getGenericParameterTypes()[0];
            WildcardType wLower = (WildcardType) pLower.getActualTypeArguments()[0];
            s("method.push.lower", wLower.getLowerBounds()[0].getTypeName());
            s("method.push.upper", wLower.getUpperBounds()[0].getTypeName());
            Method sumM = Generics.class.getMethod("sumOf", List.class);
            ParameterizedType pSum = (ParameterizedType) sumM.getGenericParameterTypes()[0];
            WildcardType wSum = (WildcardType) pSum.getActualTypeArguments()[0];
            s("method.sum.upper", wSum.getUpperBounds()[0].getTypeName());
            s("method.sum.lower.count", wSum.getLowerBounds().length);
        } catch (NoSuchMethodException e) {
            err("method.reflect", e);
        }
        s("class.upper", GenericsBox.class.getName().toUpperCase(Locale.ROOT));
    }
}