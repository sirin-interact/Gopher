// Method references: static, bound, unbound, constructors, arrays,
// varargs and super references.
import java.util.function.IntBinaryOperator;
import java.util.function.IntFunction;
import java.util.function.IntSupplier;
import java.util.function.ToIntFunction;

public class MethodRefs {
    interface MethodRefsFn {
        int f(int x);
    }

    interface MethodRefsJoin {
        String join(String sep, String... parts);
    }

    interface MethodRefsCount {
        int count(String... parts);
    }

    interface MethodRefsMake {
        MethodRefsBox make();
    }

    interface MethodRefsAdd {
        int add(MethodRefsBox box, int d);
    }

    static int square(int x) {
        return x * x;
    }

    static <T> T identity(T t) {
        return t;
    }

    static String joinHelper(String sep, String... parts) {
        StringBuilder sb = new StringBuilder();
        for (int i = 0; i < parts.length; i++) {
            if (i > 0) {
                sb.append(sep);
            }
            sb.append(parts[i]);
        }
        return sb.toString();
    }

    static int countHelper(String... parts) {
        int n = 0;
        for (String p : parts) {
            if (p != null) {
                n++;
            }
        }
        return n;
    }

    static int conv(String s) {
        return s.length();
    }

    static int conv(Object o) {
        return -1;
    }

    static int conv(Integer i) {
        return i.intValue();
    }

    static class MethodRefsWord {
        final char letter;

        MethodRefsWord(int code) {
            this.letter = (char) code;
        }
    }

    static class MethodRefsBox {
        final int value;

        MethodRefsBox() {
            value = 0;
        }

        MethodRefsBox(int value) {
            this.value = value;
        }

        int get() {
            return value;
        }

        int add(int d) {
            return value + d;
        }

        static int staticAdd(int a, int b) {
            return a + b;
        }

        static int doubleIt(int a) {
            return a * 2;
        }
    }

    static class MethodRefsBase {
        int inc(int x) {
            return x + 1;
        }

        String tag() {
            return "base";
        }

        static int inherited() {
            return 42;
        }
    }

    static class MethodRefsChild extends MethodRefsBase {
        @Override
        int inc(int x) {
            return x + 100;
        }

        @Override
        String tag() {
            return super.tag() + "/child";
        }

        MethodRefsFn superInc() {
            return super::inc;
        }

        MethodRefsFn thisInc() {
            return this::inc;
        }

        MethodRefsFn boundInc() {
            return this::inc;
        }
    }

    static void p(String label, long value) {
        System.out.println(label + ": " + value);
    }

    static void ps(String label, String value) {
        System.out.println(label + ": " + value);
    }

    static void pb(String label, boolean value) {
        System.out.println(label + ": " + value);
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    public static void main(String[] args) {
        staticRefs();
        boundRefs();
        unboundRefs();
        constructorRefs();
        arrayRefs();
        varargsRefs();
        superRefs();
        overloadResolution();
        equality();
    }

    static void staticRefs() {
        MethodRefsFn sq = MethodRefs::square;
        p("static.square.5", sq.f(5));
        p("static.square.neg7", sq.f(-7));
        p("static.square.0", sq.f(0));
        p("static.square.max", sq.f(46340));
        p("static.square.overflow", sq.f(46341)); // 46341^2 exceeds int range
        p("static.square.min", sq.f(Integer.MIN_VALUE)); // 2^62 wraps to zero in int
        IntBinaryOperator add = MethodRefsBox::staticAdd;
        p("static.add", add.applyAsInt(2, 3));
        p("static.add.neg", add.applyAsInt(-2, -3));
        MethodRefsFn dbl = MethodRefsBox::doubleIt;
        p("static.ref.other.class", dbl.f(21));
        ToIntFunction<String> len = String::length;
        p("static.string.length", len.applyAsInt("hello"));
        p("static.string.length.empty", len.applyAsInt(""));
        MethodRefsFn selfSquare = MethodRefs::square;
        p("static.two.refs.same", selfSquare.f(6) == sq.f(6) ? selfSquare.f(6) : -1);
    }

    static void boundRefs() {
        MethodRefsBox box = new MethodRefsBox(10);
        MethodRefsFn adder = box::add;
        p("bound.add", adder.f(5));
        p("bound.add.neg", adder.f(-5));
        IntSupplier getter = box::get;
        p("bound.getter", getter.getAsInt());
        MethodRefsBox zero = new MethodRefsBox();
        p("bound.getter.empty", zero.get());
        p("bound.add.chained", box.add(7));
        MethodRefsFn adder2 = box::add;
        p("bound.same.receiver", adder.f(1) == adder2.f(1) ? adder.f(1) : -1);
        MethodRefsBox other = new MethodRefsBox(100);
        p("bound.other.receiver", other.get());
        p("bound.other.add", other.add(1));
        java.util.function.Function<MethodRefsBase, String> tag = MethodRefsBase::tag;
        ps("bound.tag", tag.apply(new MethodRefsBase()));
    }

    static void unboundRefs() {
        MethodRefsAdd add = MethodRefsBox::add; // receiver becomes the first argument
        p("unbound.add", add.add(new MethodRefsBox(10), 3));
        p("unbound.add.zero", add.add(new MethodRefsBox(0), 3));
        p("unbound.add.neg", add.add(new MethodRefsBox(-10), 3));
        ToIntFunction<String> len = String::length;
        p("unbound.length", len.applyAsInt("abcd"));
        ToIntFunction<String> len2 = String::length;
        pb("unbound.equal", len == len2);
        IntFunction<MethodRefsBox> fromInt = MethodRefsBox::new;
        MethodRefsBox made = fromInt.apply(7);
        p("unbound.ctor.via.int", made.get());
        ToIntFunction<String> strLen = s -> s.length();
        p("unbound.lambda.compare", strLen.applyAsInt("xy"));
        MethodRefsFn wrapped = v -> MethodRefsBox.staticAdd(v, 1);
        p("unbound.via.lambda", wrapped.f(9));
    }

    static void constructorRefs() {
        MethodRefsMake make = MethodRefsBox::new;
        MethodRefsBox b = make.make();
        p("ctor.noarg", b.get());
        IntFunction<MethodRefsBox> withArg = MethodRefsBox::new;
        p("ctor.int", withArg.apply(5).get());
        p("ctor.int.neg", withArg.apply(-5).get());
        IntFunction<int[]> arrays = int[]::new;
        p("ctor.array.len", arrays.apply(4).length);
        p("ctor.array.len.zero", arrays.apply(0).length);
        int[] a = arrays.apply(3);
        a[2] = 8;
        p("ctor.array.elem", a[2]);
        IntFunction<Integer> boxes = Integer::valueOf;
        p("boxes.valueof", boxes.apply(3));
        IntFunction<MethodRefsWord> words = MethodRefsWord::new;
        p("ctor.char.ctor", words.apply(65).letter);
        IntFunction<char[]> charArrays = char[]::new;
        p("ctor.chararray", charArrays.apply(2).length);
        p("ctor.identity", identity(42));
        ps("ctor.identity.string", identity("s"));
    }

    static void arrayRefs() {
        IntFunction<int[]> maker = int[]::new;
        int[] row = maker.apply(3);
        p("array.row.len", row.length);
        row[0] = 5;
        p("array.row.elem", row[0]);
        int[][] grid = new int[3][];
        for (int i = 0; i < grid.length; i++) {
            grid[i] = maker.apply(i);
        }
        p("array.grid.rows", grid.length);
        p("array.grid.row1.len", grid[1].length);
        grid[1][0] = 9;
        p("array.grid.elem", grid[1][0]);
        IntFunction<MethodRefsBox[]> boxMaker = MethodRefsBox[]::new;
        MethodRefsBox[] boxArr = boxMaker.apply(2);
        boxArr[0] = new MethodRefsBox(1);
        p("array.boxes.elem", boxArr[0].get());
        p("array.boxes.null", boxArr[1] == null ? 0 : 1);
        IntFunction<Object[]> objMaker = Object[]::new;
        Object[] objs = objMaker.apply(2);
        objs[0] = "x";
        ps("array.objects", String.valueOf(objs[0]));
        IntFunction<String[]> strMaker = String[]::new;
        String[] strs = strMaker.apply(1);
        strs[0] = "s";
        ps("array.strings", strs[0]);
        p("array.negative", safeLen(maker, -1));
    }

    static int safeLen(IntFunction<int[]> maker, int n) {
        try {
            return maker.apply(n).length;
        } catch (Throwable t) {
            err("array.negative.ex", t);
            return -2;
        }
    }

    static void varargsRefs() {
        MethodRefsJoin join = MethodRefs::joinHelper;
        ps("varargs.two", join.join(",", "a", "b"));
        ps("varargs.one", join.join(",", "a"));
        ps("varargs.empty", join.join(",", new String[0]));
        ps("varargs.empty.sep", join.join("", "x", "y"));
        MethodRefsCount count = MethodRefs::countHelper;
        p("varargs.count", count.count("a", null, "c"));
        p("varargs.count.none", count.count(new String[0]));
        MethodRefsJoin nullArr = MethodRefs::joinHelper;
        try {
            ps("varargs.null", nullArr.join(",", (String[]) null));
        } catch (Throwable t) {
            err("varargs.null", t);
        }
        MethodRefsCount countArr = MethodRefs::countHelper;
        try {
            p("varargs.count.null", countArr.count((String[]) null));
        } catch (Throwable t) {
            err("varargs.count.null", t);
        }
        java.util.function.Function<String, String> viaVarargs = s -> joinHelper("-", s, s);
        ps("varargs.helper.direct", viaVarargs.apply("z"));
    }

    static void superRefs() {
        MethodRefsChild child = new MethodRefsChild();
        MethodRefsFn viaSuper = child.superInc();
        p("super.inc", viaSuper.f(1)); // uses the base implementation
        MethodRefsFn viaThis = child.thisInc();
        p("super.this.inc", viaThis.f(1));
        p("super.direct", child.inc(1));
        p("super.tag.override", child.tag().length());
        ps("super.tag", child.tag());
        p("super.inherited.static", MethodRefsChild.inherited());
        p("super.base.static", MethodRefsBase.inherited());
        p("super.bound.inc", child.boundInc().f(1));
        MethodRefsFn sup = new MethodRefsChild() {
            MethodRefsFn ref() {
                return super::inc;
            }
        }.ref();
        p("super.anonymous", sup.f(10));
    }

    static void overloadResolution() {
        ToIntFunction<String> byString = MethodRefs::conv;
        p("overload.string", byString.applyAsInt("abc"));
        ToIntFunction<Object> byObject = MethodRefs::conv;
        p("overload.object", byObject.applyAsInt("abc"));
        ToIntFunction<Integer> byInt = MethodRefs::conv;
        p("overload.integer", byInt.applyAsInt(5));
        MethodRefsFn wrapped = (MethodRefsFn) MethodRefsBox::doubleIt;
        p("overload.cast", wrapped.f(4));
        IntSupplier none = () -> 0;
        p("overload.supplier", none.getAsInt());
    }

    static void equality() {
        MethodRefsBox a = new MethodRefsBox(1);
        MethodRefsBox b = new MethodRefsBox(1);
        MethodRefsFn a1 = a::add;
        MethodRefsFn a2 = a::add;
        MethodRefsFn b1 = b::add;
        pb("equal.same", a1 == a2);
        pb("equal.diff.receiver", a1 == b1);
        MethodRefsFn s1 = MethodRefs::square;
        MethodRefsFn s2 = MethodRefs::square;
        pb("equal.static", s1 == s2);
        MethodRefsFn l1 = x -> x + 1;
        MethodRefsFn l2 = x -> x + 1;
        pb("equal.lambdas", l1 == l2);
        MethodRefsFn viaRef = MethodRefsBox::doubleIt;
        MethodRefsFn direct = MethodRefsBox::doubleIt;
        pb("equal.two.static", viaRef == direct);
        p("equal.use", a1.f(1) + a2.f(2) + b1.f(3));
        MethodRefsFn boundA = a::add;
        MethodRefsFn boundB = b::add;
        pb("equal.bound.different", boundA == boundB);
        p("equal.bound.values", boundA.f(0) + boundB.f(0));
    }
}