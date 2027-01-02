/** The first use of a field or a method is on null, before the class is linked. What follows at the same place has to be right. */
public class NullFirst {
    static class Base {
        int a = 7;
        long b = 8;
        String name() { return "base"; }
        int twice(int x) { return 2 * x; }
    }

    static class Late extends Base {
        int c = 9;
        Object d = "d";
        @Override String name() { return "late"; }
        int thrice(int x) { return 3 * x; }
    }

    static class Written {
        int pad = 1;
        int v;
        Object o;
    }

    static class Called {
        int f = 5;
        int get() { return f; }
    }

    static class CalledBelow extends Called {
        @Override int get() { return -f; }
    }

    static int field(Late l) { return l.c; }
    static Object ref(Late l) { return l.d; }
    static void write(Written w, int v) { w.v = v; w.o = w; }
    static int call(Called c) { return c.get(); }
    static int inherited(Late l) { return l.thrice(l.twice(l.a)); }
    static String name(Base b) { return b.name(); }

    static void nulls(Runnable r) {
        try {
            r.run();
            System.out.println("no exception");
        } catch (NullPointerException e) {
            System.out.println("null");
        }
    }

    public static void main(String[] args) {
        nulls(() -> field(null));
        nulls(() -> ref(null));
        nulls(() -> write(null, 1));
        nulls(() -> call(null));
        nulls(() -> inherited(null));
        nulls(() -> name(null));
        Late l = new Late();
        Written w = new Written();
        long sum = 0;
        for (int i = 0; i < 20000; i++) {
            write(w, i);
            sum += field(l) + w.v + call(new CalledBelow()) + call(new Called()) + inherited(l) + name(l).length() + ref(l).hashCode();
        }
        System.out.println(sum + " " + field(l) + " " + ref(l) + " " + w.pad + " " + w.v + " " + (w.o == w) + " " + name(l) + name(new Base()));
    }
}
