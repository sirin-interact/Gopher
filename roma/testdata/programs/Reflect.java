// Reflection: Class methods, fields, methods, invoke, constructors,
// reflective arrays, generic signatures, nest mates, records and sealed
// types.
import java.lang.reflect.Array;
import java.lang.reflect.Constructor;
import java.lang.reflect.Field;
import java.lang.reflect.Method;
import java.lang.reflect.Modifier;
import java.lang.reflect.ParameterizedType;
import java.lang.reflect.Type;
import java.lang.reflect.TypeVariable;
import java.util.Arrays;
import java.util.function.Function;

public class Reflect {
    public static final int CONST = 123;
    private String secret = "hidden";
    public int pub = 7;

    public Reflect() {
    }

    private Reflect(int v) {
        secret = "ctor" + v;
    }

    private int addPriv(int a, int b) {
        return a + b;
    }

    public static int staticMul(int a, int b) {
        return a * b;
    }

    public static long takeLong(long v) {
        return v;
    }

    public static double takeDouble(double v) {
        return v;
    }

    public static boolean takeBool(boolean v) {
        return v;
    }

    public static char takeChar(char v) {
        return v;
    }

    public String greet(String name) {
        return "hi " + name;
    }

    public int failing(String s) {
        throw new IllegalStateException("boom: " + s);
    }

    public <T> T echo(T t) {
        return t;
    }

    record ReflectPoint(int x, int y) {
    }

    sealed interface ReflectShape permits ReflectSquare, ReflectDot {
    }

    record ReflectSquare(double side) implements ReflectShape {
    }

    enum ReflectDot implements ReflectShape {
        DOT
    }

    static class ReflectHolder implements Function<String, Integer> {
        @Override
        public Integer apply(String s) {
            return s.length();
        }
    }

    static void p(String label, Object value) {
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

    public static void main(String[] args) throws Exception {
        classNames();
        modifiersAndFlags();
        fieldsReflect();
        methodsReflect();
        invokeAllTypes();
        invokeFailures();
        constructorsReflect();
        arrayReflect();
        genericSignatures();
        nestAndSealed();
        recordReflect();
    }

    static void classNames() throws Exception {
        pb("name.forName", Class.forName("java.lang.String") == String.class);
        ps("name.simple", Reflect.class.getSimpleName());
        ps("name.canonical", Reflect.class.getCanonicalName());
        p("name.package.len", Reflect.class.getPackageName().length());
        ps("name.pkg.string", String.class.getPackageName());
        ps("name.int", int.class.getName());
        ps("name.void", void.class.getName());
        ps("name.arr", String[].class.getName());
        ps("name.arr2", int[][].class.getName());
        ps("name.component", int[][].class.getComponentType().getName());
        ps("name.component2", int[][].class.getComponentType().getComponentType().getName());
        pb("name.isPrimitive", int.class.isPrimitive());
        pb("name.isArray", int[].class.isArray());
        pb("name.isInterface", ReflectShape.class.isInterface());
        pb("name.isEnum", ReflectDot.class.isEnum());
        pb("name.isAnnotation", Runnable.class.isAnnotation());
        pb("name.isRecord", ReflectPoint.class.isRecord());
        pb("name.isMemberClass", Reflect.class.isMemberClass());
        pb("name.isInstance", String.class.isInstance("x"));
        pb("name.isInstance.null", String.class.isInstance(null));
        pb("name.isInstance.other", String.class.isInstance(5));
        pb("name.assignable", Object.class.isAssignableFrom(String.class));
        pb("name.assignable2", Number.class.isAssignableFrom(Integer.class));
        pb("name.assignable.self", String.class.isAssignableFrom(String.class));
        pb("name.equal", Reflect.class == Reflect.class);
        ps("name.type", ReflectHolder.class.getTypeName());
    }

    static void modifiersAndFlags() {
        ps("mod.class", Modifier.toString(Reflect.class.getModifiers()));
        ps("mod.field.public", fieldMods("pub"));
        ps("mod.const", fieldMods("CONST"));
        ps("mod.secret", fieldMods("secret"));
        ps("mod.method", methodMods("staticMul"));
        ps("mod.method.priv", methodMods("addPriv"));
        ps("mod.int", Modifier.toString(int.class.getModifiers()) == "" ? "empty" : "mod");
        ps("mod.interface", Modifier.toString(ReflectShape.class.getModifiers()));
        ps("mod.enum", Modifier.toString(ReflectDot.class.getModifiers()));
        ps("mod.record", Modifier.toString(ReflectPoint.class.getModifiers()));
        ps("mod.nested", Modifier.toString(ReflectHolder.class.getModifiers()));
    }

    static String fieldMods(String name) {
        try {
            Field f = Reflect.class.getDeclaredField(name);
            return Modifier.toString(f.getModifiers());
        } catch (NoSuchFieldException e) {
            err("mod.field", e);
            return "missing";
        }
    }

    static String methodMods(String name) {
        try {
            Method m = Reflect.class.getDeclaredMethod(name, int.class, int.class);
            return Modifier.toString(m.getModifiers());
        } catch (NoSuchMethodException e) {
            err("mod.method", e);
            return "missing";
        }
    }

    static void fieldsReflect() throws Exception {
        Field[] declared = Reflect.class.getDeclaredFields();
        String[] names = new String[declared.length];
        for (int i = 0; i < declared.length; i++) {
            names[i] = declared[i].getName();
        }
        Arrays.sort(names);
        for (String n : names) {
            Field f = Reflect.class.getDeclaredField(n);
            ps("field.sorted." + n, f.getType().getName() + " " + Modifier.toString(f.getModifiers()));
        }
        Field[] pub = Reflect.class.getFields();
        p("field.public.count", pub.length);
        Field c = Reflect.class.getField("CONST");
        p("field.static.get", c.get(null));
        p("field.static.const", c.getInt(null));
        Reflect obj = new Reflect();
        p("field.pub", c.getType() == int.class ? obj.pub : -1);
        Field secret = Reflect.class.getDeclaredField("secret");
        p("field.secret.before", secret.get(obj));
        secret.setAccessible(true);
        secret.set(obj, "set!");
        ps("field.secret.after", (String) secret.get(obj));
        pb("field.secret.canAccess", secret.canAccess(obj));
        secret.setAccessible(false);
        try {
            Reflect.class.getDeclaredField("missing");
        } catch (NoSuchFieldException e) {
            err("field.missing", e);
        }
        Field pubField = Reflect.class.getField("pub");
        Reflect second = new Reflect();
        pubField.setInt(second, 42);
        p("field.set.other", second.pub);
        p("field.const.value", CONST);
    }

    static void methodsReflect() throws Exception {
        Method[] declared = Reflect.class.getDeclaredMethods();
        String[] names = new String[declared.length];
        for (int i = 0; i < declared.length; i++) {
            names[i] = declared[i].getName();
        }
        Arrays.sort(names);
        for (String n : names) {
            int count = 0;
            for (Method m : declared) {
                if (m.getName().equals(n)) {
                    count++;
                }
            }
            p("method.count." + n, count);
        }
        Method greet = Reflect.class.getMethod("greet", String.class);
        ps("method.name", greet.getName());
        ps("method.return", greet.getReturnType().getName());
        p("method.param.count", greet.getParameterCount());
        ps("method.param0", greet.getParameterTypes()[0].getName());
        Method priv = Reflect.class.getDeclaredMethod("addPriv", int.class, int.class);
        p("method.priv.direct", priv.invoke(new Reflect(), 2, 3));
        pb("method.isSynthetic", greet.isSynthetic());
        Method echo = Reflect.class.getDeclaredMethod("echo", Object.class);
        ps("method.echo.generic", echo.getGenericParameterTypes()[0].getTypeName());
    }

    static void invokeAllTypes() throws Exception {
        p("invoke.static", Reflect.class.getMethod("staticMul", int.class, int.class)
                .invoke(null, 6, 7));
        p("invoke.static.neg", Reflect.class.getMethod("staticMul", int.class, int.class)
                .invoke(null, -6, 7));
        Object o = new Reflect();
        ps("invoke.string", (String) Reflect.class.getMethod("greet", String.class)
                .invoke(o, "bob"));
        Method takeLong = Reflect.class.getMethod("takeLong", long.class);
        p("invoke.widen.int.long", takeLong.invoke(null, 5));
        p("invoke.widen.byte", takeLong.invoke(null, (short) 2));
        Method takeDouble = Reflect.class.getMethod("takeDouble", double.class);
        ps("invoke.double", String.valueOf(takeDouble.invoke(null, 2.5)));
        ps("invoke.double.nan", String.valueOf(takeDouble.invoke(null, Double.NaN)));
        ps("invoke.double.negzero", String.valueOf(takeDouble.invoke(null, -0.0)));
        ps("invoke.float.widen", String.valueOf(takeDouble.invoke(null, 1.5f)));
        Method takeBool = Reflect.class.getMethod("takeBool", boolean.class);
        pb("invoke.bool.true", (Boolean) takeBool.invoke(null, true));
        pb("invoke.bool.false", (Boolean) takeBool.invoke(null, false));
        Method takeChar = Reflect.class.getMethod("takeChar", char.class);
        p("invoke.char", (Character) takeChar.invoke(null, 'x'));
        p("invoke.char.code", (Character) takeChar.invoke(null, (char) 65));
        try {
            takeChar.invoke(null, 65); // Integer is not widened to char
        } catch (Throwable t) {
            err("invoke.char.int", t);
        }
        Method echo = Reflect.class.getMethod("echo", Object.class);
        p("invoke.echo.int", echo.invoke(o, 41));
        ps("invoke.echo.string", String.valueOf(echo.invoke(o, "s")));
        try {
            ps("invoke.echo.null", String.valueOf(echo.invoke(o, (Object[]) null)));
        } catch (Throwable t) {
            err("invoke.echo.null", t);
        }
        ps("invoke.echo.null2", String.valueOf(echo.invoke(o, new Object[] {null})));
        Object boxed = echo.invoke(o, (byte) 3);
        p("invoke.return.boxed", boxed);
        Method priv = Reflect.class.getDeclaredMethod("addPriv", int.class, int.class);
        p("invoke.private", priv.invoke(o, 20, 22));
    }

    static void invokeFailures() throws Exception {
        Object o = new Reflect();
        Method greet = Reflect.class.getMethod("greet", String.class);
        try {
            greet.invoke(null, "x");
        } catch (Throwable t) {
            err("invokefail.nullreceiver", t);
        }
        try {
            greet.invoke(o, 5);
        } catch (Throwable t) {
            err("invokefail.wrongtype", t);
        }
        try {
            greet.invoke(o, new Object[0]);
        } catch (Throwable t) {
            err("invokefail.args", t);
        }
        try {
            Reflect.class.getMethod("takeLong", long.class).invoke(null, 1.5);
        } catch (Throwable t) {
            err("invokefail.narrowing", t);
        }
        try {
            Reflect.class.getMethod("failing", String.class).invoke(o, "x");
        } catch (Throwable t) {
            ps("invokefail.ite", t.getClass().getName());
            err("invokefail.ite.cause", (Throwable) t.getCause());
        }
        Method hidden = Class.forName("java.lang.ProcessHandleImpl").getDeclaredMethod("pid");
        try {
            hidden.invoke(ProcessHandle.current());
        } catch (Throwable t) {
            err("invokefail.inaccessible", t);
        }
        Method priv = Reflect.class.getDeclaredMethod("addPriv", int.class, int.class);
        p("invokefail.priv.ok", priv.invoke(o, 1, 1));
    }

    static void constructorsReflect() throws Exception {
        Reflect plain = Reflect.class.getConstructor().newInstance();
        p("ctor.public", plain.pub);
        Constructor<Reflect> priv = Reflect.class.getDeclaredConstructor(int.class);
        pb("ctor.private.flag", priv.isAccessible());
        priv.setAccessible(true);
        Reflect made = priv.newInstance(9);
        Field secret = Reflect.class.getDeclaredField("secret");
        secret.setAccessible(true);
        ps("ctor.private.used", (String) secret.get(made));
        Constructor<String> strCtor = String.class.getConstructor(String.class);
        Constructor<String> ignored = strCtor;
        p("ctor.string.value", Integer.parseInt(ignored.newInstance("42")));
        Constructor<Integer> intCtor = Integer.class.getConstructor(int.class);
        p("ctor.int.value", intCtor.newInstance(7));
        try {
            Reflect.class.getConstructor(int.class);
        } catch (Throwable t) {
            err("ctor.missing", t);
        }
        try {
            priv.newInstance("x");
        } catch (Throwable t) {
            err("ctor.badargs", t);
        }
        p("ctor.count", Reflect.class.getConstructors().length);
        p("ctor.declared.count", Reflect.class.getDeclaredConstructors().length);
    }

    static void arrayReflect() {
        int[] a = (int[]) Array.newInstance(int.class, 3);
        p("array.len", Array.getLength(a));
        Array.setInt(a, 1, 5);
        p("array.get", Array.get(a, 1));
        p("array.default", Array.get(a, 0));
        Array.set(a, 2, -3);
        p("array.setDefault", Array.getInt(a, 2));
        boolean[] bools = (boolean[]) Array.newInstance(boolean.class, 1);
        pb("array.bool.default", (Boolean) Array.get(bools, 0));
        double[] doubles = (double[]) Array.newInstance(double.class, 1);
        ps("array.double.default", String.valueOf(Array.get(doubles, 0)));
        char[] chars = (char[]) Array.newInstance(char.class, "ab".length());
        Array.setChar(chars, 0, 'z');
        p("array.char", (Character) Array.get(chars, 0));
        long[] longs = (long[]) Array.newInstance(long.class, 1);
        Array.setLong(longs, 0, Long.MAX_VALUE);
        p("array.long", Array.getLong(longs, 0));
        float[] floats = (float[]) Array.newInstance(float.class, 1);
        Array.setFloat(floats, 0, Float.NaN);
        ps("array.float.nan", String.valueOf(Array.getFloat(floats, 0)));
        String[] strs = (String[]) Array.newInstance(String.class, 2);
        Array.set(strs, 0, "x");
        p("array.strings.null", Array.get(strs, 1) == null ? 0 : 1);
        Object[] objs = (Object[]) Array.newInstance(Object.class, 2);
        Array.set(objs, 0, Integer.valueOf(4));
        p("array.objects", Array.get(objs, 0));
        int[][] grid = (int[][]) Array.newInstance(int.class, new int[] {2, 3});
        p("array.grid.dims", Array.getLength(grid));
        p("array.grid.inner", Array.getLength(Array.get(grid, 0)));
        Array.set(grid, 1, Array.newInstance(int.class, 1));
        Array.setInt((int[]) Array.get(grid, 1), 0, 9);
        p("array.grid.elem", Array.getInt((int[]) Array.get(grid, 1), 0));
        try {
            Array.get(a, 5);
        } catch (Throwable t) {
            err("array.oob", t);
        }
        try {
            Array.get(a, -1);
        } catch (Throwable t) {
            err("array.negindex", t);
        }
        try {
            Array.newInstance(int.class, -1);
        } catch (Throwable t) {
            err("array.negsize", t);
        }
        ReflectPoint[] points = (ReflectPoint[]) Array.newInstance(ReflectPoint.class, 1);
        Array.set(points, 0, new ReflectPoint(1, 2));
        p("array.records", ((ReflectPoint) Array.get(points, 0)).x());
        p("array.component", a.getClass().getComponentType().getName());
        p("array.isarray", Object.class.isArray() ? 1 : 0);
        p("array.multianew", Array.newInstance(int[].class, 2) instanceof int[][] ? 1 : 0);
    }

    static void genericSignatures() throws Exception {
        Type[] gi = ReflectHolder.class.getGenericInterfaces();
        ParameterizedType pt = (ParameterizedType) gi[0];
        ps("generic.raw", pt.getRawType().getTypeName());
        p("generic.argcount", pt.getActualTypeArguments().length);
        ps("generic.arg0", pt.getActualTypeArguments()[0].getTypeName());
        ps("generic.arg1", pt.getActualTypeArguments()[1].getTypeName());
        ps("generic.super", ReflectHolder.class.getGenericSuperclass().getTypeName());
        Method echo = Reflect.class.getMethod("echo", Object.class);
        Type[] params = echo.getGenericParameterTypes();
        TypeVariable<?> tv = (TypeVariable<?>) params[0];
        ps("generic.typevar", tv.getTypeName());
        p("generic.bounds", tv.getBounds().length);
        ps("generic.bound0", tv.getBounds()[0].getTypeName());
        ps("generic.declared", ReflectHolder.class.getTypeParameters().length == 0 ? "none" : "params");
        Function<String, Integer> instance = new ReflectHolder();
        p("generic.runtime", instance.apply("abcd"));
    }

    static void nestAndSealed() {
        pb("nest.host", ReflectPoint.class.getNestHost() == Reflect.class);
        pb("nest.host.itself", String.class.getNestHost() == String.class);
        pb("nest.nestmate", ReflectPoint.class.isNestmateOf(Reflect.class));
        Class<?>[] members = Reflect.class.getNestMembers();
        String[] names = new String[members.length];
        for (int i = 0; i < members.length; i++) {
            names[i] = members[i].getSimpleName();
        }
        Arrays.sort(names);
        p("nest.count", names.length);
        for (String n : names) {
            ps("nest.member." + n, "true");
        }
        pb("nest.square.host", ReflectSquare.class.getNestHost() == Reflect.class);
        pb("sealed.isSealed", ReflectShape.class.isSealed());
        pb("sealed.square.isSealed", ReflectSquare.class.isSealed());
        Class<?>[] permitted = ReflectShape.class.getPermittedSubclasses();
        String[] pnames = new String[permitted.length];
        for (int i = 0; i < permitted.length; i++) {
            pnames[i] = permitted[i].getSimpleName();
        }
        Arrays.sort(pnames);
        p("sealed.permitted.count", pnames.length);
        for (String n : pnames) {
            ps("sealed.permitted." + n, "true");
        }
        pb("sealed.permitted.check", Arrays.asList(permitted).contains(ReflectSquare.class));
        pb("sealed.permitted.check2", Arrays.asList(permitted).contains(ReflectPoint.class));
        ps("sealed.square.permits", Modifier.toString(ReflectSquare.class.getModifiers()));
        ps("sealed.dot.permits", Modifier.toString(ReflectDot.class.getModifiers()));
    }

    static void recordReflect() throws Exception {
        pb("record.isRecord", ReflectPoint.class.isRecord());
        pb("record.notrecord", Reflect.class.isRecord());
        p("record.components.null", Reflect.class.getRecordComponents() == null ? 0 : 1);
        java.lang.reflect.RecordComponent[] comps = ReflectPoint.class.getRecordComponents();
        p("record.components", comps.length);
        for (int i = 0; i < comps.length; i++) {
            ps("record.component." + comps[i].getName(), comps[i].getType().getName());
        }
        ReflectPoint rp = new ReflectPoint(3, 4);
        Method acc = comps[0].getAccessor();
        p("record.accessor", acc.invoke(rp));
        Method acc1 = comps[1].getAccessor();
        p("record.accessor1", acc1.invoke(rp));
        Constructor<?> ctor = ReflectPoint.class.getDeclaredConstructors()[0];
        ReflectPoint made = (ReflectPoint) ctor.newInstance(5, 6);
        p("record.ctor.x", made.x());
        p("record.ctor.y", made.y());
        Method[] methods = ReflectPoint.class.getDeclaredMethods();
        String[] mn = new String[methods.length];
        for (int i = 0; i < methods.length; i++) {
            mn[i] = methods[i].getName();
        }
        Arrays.sort(mn);
        p("record.methods.count", mn.length);
        for (String n : mn) {
            ps("record.methods." + n, "true");
        }
        p("record.equals", rp.equals(new ReflectPoint(3, 4)) ? 1 : 0);
        p("record.hashcode.stable", rp.hashCode() == new ReflectPoint(3, 4).hashCode() ? 1 : 0);
        ps("record.tostring", rp.toString());
    }
}