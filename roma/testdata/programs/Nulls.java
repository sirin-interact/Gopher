// The helpful NullPointerException messages, one per line.
import java.util.List;
import java.util.Map;
import java.util.concurrent.Callable;
import java.lang.invoke.VarHandle;

public class Nulls {

    static class Box {
        Object value;
        int n;
        Box next;
        Object[] data;
        Box deep1, deep2, deep3, deep4, deep5, deep6;

        Object get() {
            return null;
        }

        Box self() {
            return null;
        }

        int onIt(Object p) {
            return p.hashCode();
        }

        Box box() {
            return null;
        }

        int priv() {
            return 1;
        }
    }

    static Box st;
    static Object sField;
    static Object[] sArray;

    static class Broken {
        Object value;

        Broken() {
            value.toString();
        }
    }


    static void err(String label, Throwable e) {
        System.out.println(label + ": " + e.getMessage());
    }

    static <R> void t(String label, Callable<R> c) {
        try {
            c.call();
            System.out.println(label + ": no-error");
        } catch (Throwable e) {
            err(label, e);
        }
    }

    static int onParam(Object p) {
        return p.hashCode();
    }

    static int onParam2(List<Integer> l, int k) {
        return l.get(k);
    }

    static Object many(Object a, int b, long c, char d, String e, float f) {
        return null;
    }

    public static void main(String[] args) {
        String s = null;
        Object o = null;
        String[] sarr = null;
        Object[] oa = null;
        Box b = new Box();
        b.deep1 = new Box();
        b.deep1.deep2 = new Box();
        b.deep1.deep2.deep3 = new Box();
        b.deep1.deep2.deep3.deep4 = new Box();
        b.deep1.deep2.deep3.deep4.deep5 = new Box();
        Box holder = new Box();
        java.util.List<String> list = null;
        Map<String, String> map = null;
        int i = 0;

        t("invoke.local", () -> s.length());
        t("invoke.string", () -> s.hashCode());
        t("invoke.object", () -> o.toString());
        t("invoke.field", () -> holder.value.toString());
        t("invoke.list", () -> list.get(0));
        t("invoke.map", () -> map.put("a", "b"));
        t("invoke.param", () -> onParam(null));
        t("invoke.param2", () -> onParam2(null, 3));
        t("invoke.private", () -> ((Box) null).priv());
        t("invoke.result", () -> holder.get().toString());
        t("invoke.result2", () -> {
            Object x = holder.box().value;
            return x;
        });
        t("invoke.size", () -> list.size());
        t("invoke.equals", () -> s.equals(o));
        t("invoke.chain", () -> holder.self().self().toString());
        t("invoke.array", () -> sarr.clone());
        t("invoke.boolean", () -> ((Boolean) null).booleanValue());
        t("invoke.it", () -> b.onIt(null));
        t("invoke.list.add", () -> list.add("x"));
        t("invoke.params.result", () -> many(null, 1, 2L, 'c', null, 3f).toString());
        t("invoke.switch", () -> {
            String key = null;
            switch (key) {
                case "a" -> System.out.println("a");
                default -> System.out.println("d");
            }
            return null;
        });

        t("getfield.local", () -> holder.value.toString());
        t("getfield.field", () -> {
            Object x = holder.next.value;
            return x;
        });
        t("getfield.nested", () -> b.deep1.deep2.deep3.deep4.deep5.deep6.toString());
        t("putfield.local", () -> holder.value = o);
        t("putfield.field", () -> holder.next.value = o);
        t("getstatic.source", () -> sField.toString());
        t("getstatic.of", () -> st.value);
        t("getstatic.array", () -> sArray.length);
        t("length.field", () -> holder.data.length);
        t("length.of.field", () -> holder.next.data.length);
        t("putfield.static", () -> st.value = o);
        t("invoke.array.toString", () -> oa.toString());
        t("getfield.deep", () -> {
            Object x = b.deep1.deep2.deep3.deep4.deep5.deep6.value;
            return x;
        });
        t("getfield.chain2", () -> holder.next.next.value);
        t("monitor.field", () -> {
            synchronized (holder.data) {
                System.out.println("in");
            }
            return null;
        });
        t("rethrow", () -> {
            try {
                s.length();
            } catch (NullPointerException e) {
                throw e;
            }
            return null;
        });

        int[] ia = null;
        byte[] ba = null;
        boolean[] pa = null;
        char[] ca = null;
        short[] sa = null;
        long[] la = null;
        float[] fa = null;
        double[] da = null;
        int[][] grid = null;
        t("load.int", () -> ia[i]);
        t("load.const", () -> ia[2]);
        t("load.byte", () -> ba[0]);
        t("load.boolean", () -> pa[0]);
        t("load.char", () -> ca[0]);
        t("load.short", () -> sa[0]);
        t("load.long", () -> la[0]);
        t("load.float", () -> fa[0]);
        t("load.double", () -> da[0]);
        t("load.object", () -> oa[0]);
        t("load.string", () -> sarr[0]);
        t("load.local.index", () -> oa[i]);
        t("load.field.index", () -> oa[b.n]);
        t("load.grid", () -> grid[0]);
        t("load.grid.inner", () -> grid[0][1]);
        t("store.int", () -> ia[0] = 1);
        t("store.byte", () -> ba[0] = 1);
        t("store.boolean", () -> pa[0] = true);
        t("store.char", () -> ca[0] = 'c');
        t("store.short", () -> sa[0] = 1);
        t("store.long", () -> la[0] = 1);
        t("store.float", () -> fa[0] = 1);
        t("store.double", () -> da[0] = 1);
        t("store.object", () -> oa[0] = o);
        t("length.array", () -> oa.length);
        t("length.int", () -> ia.length);
        t("length.string", () -> sarr.length);
        t("store.index", () -> oa[b.n] = o);
        t("store.nested", () -> grid[0][1] = 1);
        t("load.nested.index", () -> grid[i][2]);
        t("putfield.of.result", () -> {
            holder.box().value = o;
            return null;
        });
        t("getfield.of.result", () -> {
            Object x = holder.self().value;
            return x;
        });

        Exception toThrow = null;
        t("athrow", () -> {
            throw toThrow;
        });
        t("monitor", () -> {
            synchronized (o) {
                System.out.println("in");
            }
            return null;
        });
        t("cast.through", () -> ((String) o).length());
        t("ternary.merged", () -> (i == 0 ? oa : sarr).length);
        t("loop.carry", () -> {
            Object p = oa;
            while (p != null) {
                p = holder.next;
            }
            return p.toString();
        });

        VarHandle vh = null;
        t("varhandle", () -> vh.get(o));
        t("constructor", Broken::new);
        t("lambda.nested", () -> {
            Callable<Integer> r = () -> s.length();
            return r.call();
        });
        NullPointerException bare = new NullPointerException();
        System.out.println("bare.message: " + bare.getMessage());
        NullPointerException made = new NullPointerException("made");
        System.out.println("made.message: " + made.getMessage());
        System.out.println("lines: done");
    }
}