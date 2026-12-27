import java.lang.annotation.ElementType;
import java.lang.annotation.Retention;
import java.lang.annotation.RetentionPolicy;
import java.lang.annotation.Target;
import java.util.List;
import java.util.Map;

@Retention(RetentionPolicy.RUNTIME)
@Target({ElementType.TYPE, ElementType.TYPE_USE, ElementType.PARAMETER, ElementType.FIELD})
@interface a {
    b a();

    Class<?> b() default c.class;

    b[] c() default {};
}

enum b {
    a, b
}

interface c<T> {
    T a(T a);

    default int a() {
        return 7;
    }
}

record d(int a, String b) {
}

class e<T extends Comparable<T>> {
    protected int a = 1;
    static String j = "static";

    int a(int x) {
        return a + x;
    }

    String a(String x) {
        return x + j;
    }

    class h<U> {
        T a;
        U b;

        @Override
        public String toString() {
            return a + "/" + b;
        }
    }
}

@a(a = b.b, b = f.class, c = {b.a, b.b})
class f extends e<String> implements c<String> {
    @a(a = b.a) Map<String, List<e<Integer>.h<d>>> c = Map.of();
    d[][] d = {{new d(3, "three")}};

    @Override
    public String a(String x) {
        c<String> twice = y -> y + y;
        return twice.a(super.a(x));
    }

    Object b(@a(a = b.a) d x, long y) {
        class g {
            @a(a = b.a, c = b.b) List<@a(a = b.a) d> a = List.of(x);
        }
        Object z = new g().a.get(0);
        return z instanceof d w && y > 0 ? w.b() + w.a() : z;
    }

    Object c() {
        return new Object() {
            @Override
            public String toString() {
                return "inner " + a + j;
            }
        };
    }
}
