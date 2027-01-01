import java.util.Arrays;
import java.util.Locale;

/** Fields, defaults, inheritance, hiding, overriding and array typing. */
public class Classes {
    static void p(String label, boolean value) {
        System.out.println(label + ": " + value);
    }

    static void i(String label, int value) {
        System.out.println(label + ": " + value);
    }

    static void l(String label, long value) {
        System.out.println(label + ": " + value);
    }

    static void s(String label, String value) {
        System.out.println(label + ": " + value);
    }

    static void o(String label, Object value) {
        if (value == null) {
            System.out.println(label + ": null");
        } else {
            System.out.println(label + ": " + value.getClass().getName() + " " + value);
        }
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    public static void main(String[] args) {
        defaults();
        fieldHiding();
        methodOverriding();
        constructorCallsOverridden();
        narrowingThrows();
        packagePrivate();
        abstracts();
        arrayTypes();
    }

    // Class with one field of every primitive and reference type, all unset.
    static class ClassesFields {
        boolean bool;
        byte b;
        short sh;
        char ch;
        int in;
        long lo;
        float fl;
        double dbl;
        String str;
        int[] arr;
        Object obj;
        ClassesFields self;
        static int statInt;
        final int constant = 7;
        int finalUnset;
    }

    static void defaults() {
        ClassesFields f = new ClassesFields();
        p("default.bool", f.bool);
        i("default.byte", f.b);
        i("default.short", f.sh);
        i("default.char", (int) f.ch);
        i("default.int", f.in);
        l("default.long", f.lo);
        s("default.float", String.format(Locale.ROOT, "%f", f.fl));
        s("default.double", String.format(Locale.ROOT, "%f", f.dbl));
        p("default.string", f.str == null);
        p("default.array", f.arr == null);
        p("default.object", f.obj == null);
        p("default.self", f.self == null);
        i("default.static", ClassesFields.statInt);
        i("default.final", f.finalUnset);
        i("default.constant", f.constant);
        s("default.floatBits", Integer.toHexString(Float.floatToIntBits(f.fl)));
        s("default.doubleBits", Long.toHexString(Double.doubleToLongBits(f.dbl)));
        i("default.charPrint", (int) new ClassesFields().ch);
    }

    static class ClassesBase {
        static int shared = 1;
        int inst = 10;
        int counter = 0;

        ClassesBase() {
            this.counter++;
        }

        String who() {
            return "ClassesBase";
        }

        int instField() {
            return inst;
        }

        static String statField() {
            return "base static " + shared;
        }
    }

    static class ClassesSub extends ClassesBase {
        static int shared = 2;
        int inst = 20;

        ClassesSub() {
            super();
            this.inst = 200;
        }

        @Override
        String who() {
            return "ClassesSub";
        }

        @Override
        int instField() {
            return super.instField() + 1;
        }

        static String statField() {
            return "sub static " + shared;
        }
    }

    static void fieldHiding() {
        ClassesSub sub = new ClassesSub();
        ClassesBase base = sub;
        i("hide.instDirect", sub.inst);
        i("hide.instBase", base.inst);
        i("hide.instSuper", sub.instField());
        i("hide.sharedDirect", ClassesSub.shared);
        i("hide.sharedBase", ClassesBase.shared);
        i("hide.sharedThroughBaseRef", base.shared);
        s("hide.methodDirect", sub.who());
        s("hide.methodBaseRef", base.who());
        i("hide.counter", sub.counter);
        s("hide.staticViaSub", ClassesSub.statField());
        s("hide.staticViaBase", ClassesBase.statField());
        s("hide.staticViaRef", base.statField());
        s("hide.staticViaVar", ((ClassesBase) sub).statField());
        p("hide.instanceOfBase", base instanceof ClassesBase);
        p("hide.instanceOfSub", base instanceof ClassesSub);
        p("hide.instanceOfFields", ((Object) sub) instanceof ClassesFields);
    }

    // Constructor of the base class calls a method that the subclass overrides.
    static class ClassesCtorBase {
        String trace = "field initialiser";

        ClassesCtorBase() {
            this.trace = "ctor body before hook";
            this.trace = hook() + " " + trace;
        }

        {
            trace = "init block";
        }

        String hook() {
            return "base hook";
        }
    }

    static class ClassesCtorSub extends ClassesCtorBase {
        final String tag;

        ClassesCtorSub() {
            this.tag = "sub field";
        }

        @Override
        String hook() {
            return tag == null ? "sub hook null" : "sub hook " + tag;
        }
    }

    static void constructorCallsOverridden() {
        ClassesCtorBase plain = new ClassesCtorBase();
        s("ctor.baseTrace", plain.trace);
        ClassesCtorSub sub = new ClassesCtorSub();
        s("ctor.subTrace", sub.trace);
        s("ctor.subTag", sub.tag);
    }

    static class ClassesOverBase {
        Object shape() {
            return "base object";
        }

        String label() {
            return "base";
        }

        int value(int k) {
            return k;
        }

        String pick(Object o) {
            return "any";
        }

        String pick(String o) {
            return "string " + o;
        }
    }

    static class ClassesOverSub extends ClassesOverBase {
        @Override
        String shape() {
            return "sub string";
        }

        @Override
        String label() {
            return super.label() + "/sub";
        }

        @Override
        int value(int k) {
            return super.value(k) + 100;
        }

        void extra() {
        }
    }

    static void methodOverriding() {
        ClassesOverSub sub = new ClassesOverSub();
        ClassesOverBase base = sub;
        s("over.covariant", ((ClassesOverSub) base).shape());
        o("over.throughBase", base.shape());
        s("over.label", base.label());
        i("over.value", base.value(3));
        i("over.valueMax", base.value(Integer.MAX_VALUE));
        i("over.valueWrapped", base.value(Integer.MIN_VALUE));
        s("over.pickObject", base.pick(new Object()));
        s("over.pickString", base.pick("lit"));
        Object dynamic = "text";
        s("over.pickDynamic", base.pick(dynamic));
        s("over.pickNull", base.pick((String) null));
        p("over.instanceOfSub", base instanceof ClassesOverSub);
        try {
            ClassesOverSub narrow = (ClassesOverSub) base;
            narrow.extra();
            s("over.narrowed", narrow.label());
        } catch (ClassCastException e) {
            err("over.narrowed", e);
        }
    }

    static class ClassesThrowBase {
        String run(boolean fail) throws Exception {
            if (fail) {
                throw new Exception("base " + Integer.MAX_VALUE);
            }
            return "base ran";
        }
    }

    static class ClassesThrowSub extends ClassesThrowBase {
        @Override
        String run(boolean fail) throws IndexOutOfBoundsException {
            if (fail) {
                throw new IndexOutOfBoundsException("sub index -1");
            }
            return "sub ran";
        }
    }

    static void narrowingThrows() {
        ClassesThrowBase base = new ClassesThrowSub();
        try {
            s("throws.ok", base.run(false));
        } catch (Exception e) {
            err("throws.ok", e);
        }
        try {
            s("throws.fail", base.run(true));
        } catch (IndexOutOfBoundsException e) {
            err("throws.fail", e);
        } catch (Exception e) {
            err("throws.fail.other", e);
        }
        int[] counts = { 0, 1, 2 };
        for (int k : counts) {
            i("throws.loop" + k, k * k);
        }
    }

    interface ClassesPkgIface {
        String describe();
    }

    static class ClassesPkgImpl implements ClassesPkgIface {
        @Override
        public String describe() {
            return "impl";
        }

        int pkgLevel() {
            return 42;
        }
    }

    static class ClassesPkgSub extends ClassesPkgImpl {
        @Override
        public String describe() {
            return "sub of impl";
        }

        int pkgLevel() {
            return super.pkgLevel() * 2;
        }
    }

    static void packagePrivate() {
        ClassesPkgIface impl = new ClassesPkgImpl();
        ClassesPkgIface sub = new ClassesPkgSub();
        s("pkg.ifaceImpl", impl.describe());
        s("pkg.ifaceSub", sub.describe());
        ClassesPkgImpl asImpl = (ClassesPkgImpl) sub;
        s("pkg.narrowed", asImpl.describe());
        i("pkg.narrowedMethod", asImpl.pkgLevel());
        p("pkg.instanceOf", sub instanceof ClassesPkgImpl);
        try {
            ClassesPkgIface cast = (ClassesPkgImpl) new Object();
            s("pkg.badCast", cast.describe());
        } catch (ClassCastException e) {
            err("pkg.badCast", e);
        }
    }

    static abstract class ClassesShape {
        final String name;

        ClassesShape(String name) {
            this.name = name;
        }

        abstract double area();

        final double scaled() {
            return area() * 3.0;
        }

        String describe() {
            return name + " " + String.format(Locale.ROOT, "%.4f", scaled());
        }
    }

    static class ClassesSquare extends ClassesShape {
        final double side;

        ClassesSquare(double side) {
            super("square");
            this.side = side;
        }

        @Override
        double area() {
            return side * side;
        }
    }

    static class ClassesCircle extends ClassesShape {
        final double radius;

        ClassesCircle(double radius) {
            super("circle");
            this.radius = radius;
        }

        @Override
        double area() {
            return Math.PI * radius * radius;
        }
    }

    static void abstracts() {
        ClassesShape[] shapes = new ClassesShape[] {
                new ClassesSquare(2.5), new ClassesCircle(1.0), new ClassesSquare(0.0)
        };
        for (int k = 0; k < shapes.length; k++) {
            s("abstract.describe" + k, shapes[k].describe());
        }
        s("abstract.total", String.format(Locale.ROOT, "%.4f",
                shapes[0].scaled() + shapes[1].scaled() + shapes[2].scaled()));
        s("abstract.nullElement", String.valueOf(((ClassesShape[]) null) == null));
        p("abstract.squareIsShape", shapes[0] instanceof ClassesSquare);
        try {
            ClassesCircle wrong = (ClassesCircle) shapes[0];
            s("abstract.wrongCast", wrong.describe());
        } catch (ClassCastException e) {
            err("abstract.wrongCast", e);
        }
    }

    static void arrayTypes() {
        Object[] objects = new Object[3];
        objects[0] = "text";
        objects[1] = Integer.valueOf(4);
        objects[2] = new int[] { 1, 2 };
        s("array.objects", Arrays.toString(objects));
        Number[] numbers = new Long[2];
        numbers[0] = Long.valueOf(5L);
        s("array.numbers", Arrays.toString(numbers));
        p("array.longIsNumber", numbers[0] instanceof Number);
        p("array.longIsLong", numbers[0] instanceof Long);
        p("array.numbersIsObject", numbers instanceof Object[]);
        p("array.intIsObject", ((Object) new int[1]) instanceof Object[]);
        p("array.stringIsCloneable", new String[1] instanceof Cloneable);
        p("array.numbersIsString", ((Object) numbers) instanceof String[]);
        p("array.objectsIsNumber", ((Object) objects) instanceof Number[]);
        try {
            numbers[1] = Integer.valueOf(6);
            s("array.storeWrong", String.valueOf(numbers[1]));
        } catch (ArrayStoreException e) {
            err("array.storeWrong", e);
        }
        Object[] widened = numbers;
        widened[1] = Long.valueOf(15L);
        p("array.widenedIsLong", widened instanceof Long[]);
        s("array.widened", Arrays.toString(widened));
        i("array.length", widened.length);
        i("array.length0", new int[0].length);
        s("array.tooShort", Arrays.toString(new int[] { 1, 2, 3 }).replace("[I", "int"));
        int[][] matrix = new int[2][3];
        matrix[1][2] = 9;
        s("array.matrix", Arrays.deepToString(matrix));
        try {
            Object bad = new int[2];
            String[] asStrings = (String[]) bad;
            s("array.badCast", asStrings[0]);
        } catch (ClassCastException e) {
            err("array.badCast", e);
        }
        Cloneable[] clone = new Cloneable[1];
        clone[0] = new int[4];
        p("array.cloneable", clone[0] instanceof int[]);
        p("array.cloneableNull", clone[0] == null);
        int[] copy = ((int[]) clone[0]).clone();
        copy[0] = 8;
        s("array.copy", Arrays.toString(copy));
        s("array.nullArray", String.valueOf(((Object[]) null) != null));
    }
}