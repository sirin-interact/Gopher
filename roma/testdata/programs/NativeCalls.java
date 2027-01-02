import java.lang.invoke.MethodHandle;
import java.lang.invoke.MethodHandles;
import java.lang.invoke.MethodType;
import java.util.ArrayList;
import java.util.List;
import java.util.function.BiPredicate;
import java.util.function.Function;
import java.util.function.Predicate;
import java.util.function.ToIntFunction;

/** Native methods of the library called through tables, method references and method handles, often enough to be compiled. */
public class NativeCalls {
    static class Plain {}

    static class Named {
        final int n;
        Named(int n) { this.n = n; }
        @Override public int hashCode() { return n; }
        @Override public boolean equals(Object o) { return o instanceof Named x && x.n == n; }
    }

    static class Copied implements Cloneable {
        int a = 3;
        int[] b = {1, 2};
        Copied copy() throws CloneNotSupportedException { return (Copied) clone(); }
    }

    static class NotCopied {
        Object copy() throws CloneNotSupportedException { return clone(); }
    }

    record Mixed(Object a, Named b, Class<?> c, int[] d) {}

    static int hash(Object o) { return o.hashCode(); }

    static int count(List<Object> l, Predicate<Object> p) {
        int n = 0;
        for (Object o : l) {
            if (p.test(o)) n++;
        }
        return n;
    }

    public static void main(String[] args) throws Throwable {
        List<Object> l = new ArrayList<>();
        for (int i = 0; i < 300; i++) {
            l.add(switch (i % 5) {
                case 0 -> new Plain();
                case 1 -> new Named(i);
                case 2 -> "s" + i;
                case 3 -> i;
                default -> new int[i];
            });
        }
        l.add(null);
        int same = 0;
        long sum = 0;
        for (int k = 0; k < 200; k++) {
            for (Object o : l) {
                if (o == null) continue;
                int h = hash(o);
                if (o.getClass() == Plain.class || o instanceof int[]) {
                    same += h == System.identityHashCode(o) ? 1 : 0;
                } else {
                    sum += h;
                }
            }
        }
        System.out.println(same + " " + sum);

        int n = 0;
        for (int k = 0; k < 200; k++) {
            n += count(l, String.class::isInstance) + 1000 * count(l, Object.class::isInstance) + count(l, int[].class::isInstance) + count(l, Comparable.class::isInstance);
        }
        System.out.println(n);

        Function<Object, Class<?>> type = Object::getClass;
        ToIntFunction<Object> identity = System::identityHashCode;
        BiPredicate<Class<?>, Class<?>> above = Class::isAssignableFrom;
        int classes = 0;
        int zero = 0;
        int fits = 0;
        for (int k = 0; k < 20000; k++) {
            Object o = l.get(k % 300);
            classes += type.apply(o).getName().length();
            zero += identity.applyAsInt(null);
            fits += above.test(Number.class, type.apply(o)) ? 1 : 0;
        }
        System.out.println(classes + " " + zero + " " + fits);
        try {
            type.apply(null);
        } catch (NullPointerException e) {
            System.out.println("null has no class");
        }
        try {
            above.test(Number.class, null);
        } catch (NullPointerException e) {
            System.out.println("null is no class");
        }

        MethodHandle h = MethodHandles.lookup().findVirtual(Object.class, "hashCode", MethodType.methodType(int.class));
        MethodHandle is = MethodHandles.lookup().findVirtual(Class.class, "isInstance", MethodType.methodType(boolean.class, Object.class));
        MethodHandle guard = MethodHandles.guardWithTest(is.bindTo(Named.class), h, MethodHandles.dropArguments(MethodHandles.constant(int.class, -1), 0, Object.class));
        long guarded = 0;
        for (int k = 0; k < 20000; k++) {
            guarded += (int) guard.invokeExact(l.get(k % 301));
        }
        System.out.println(guarded);
        try {
            int x = (int) h.invokeExact((Object) null);
        } catch (NullPointerException e) {
            System.out.println("null has no hash");
        }

        Plain p = new Plain();
        int[] d = {1};
        Mixed m = new Mixed(p, new Named(4), String.class, d);
        Mixed m2 = new Mixed(p, new Named(4), String.class, d);
        int equal = 0;
        for (int k = 0; k < 20000; k++) {
            equal += m.equals(m2) && m.hashCode() == m2.hashCode() ? 1 : 0;
        }
        System.out.println(equal);

        Copied c = new Copied();
        int copies = 0;
        for (int k = 0; k < 20000; k++) {
            Copied x = c.copy();
            copies += x != c && x.a == 3 && x.b == c.b && x.getClass() == Copied.class ? 1 : 0;
            Object[] array = {c, x};
            copies += array.clone()[1] == x ? 1 : 0;
        }
        System.out.println(copies);
        int refused = 0;
        for (int k = 0; k < 5000; k++) {
            try {
                new NotCopied().copy();
            } catch (CloneNotSupportedException e) {
                refused++;
                if (k == 4999) System.out.println(e.getMessage() + " " + e.getStackTrace()[0]);
            }
        }
        System.out.println(refused);
    }
}
