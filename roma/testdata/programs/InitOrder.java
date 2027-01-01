/** Order of class and interface initialisation and what it does not initialise. */
public class InitOrder {
    static int marks = 0;

    static {
        System.out.println("clinit.main: first");
    }

    static void i(String label, int value) {
        System.out.println(label + ": " + value);
    }

    static void s(String label, String value) {
        System.out.println(label + ": " + value);
    }

    static void err(String label, Throwable t) {
        Throwable cause = t.getCause();
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage()
                + (cause == null ? "" : " caused by " + cause.getClass().getName() + " " + cause.getMessage()));
    }

    // print runs while a field initialiser runs, so its output shows the order.
    static int print(String label, int value) {
        marks++;
        System.out.println(label + ": " + value);
        return value;
    }

    public static void main(String[] args) {
        i("start.marks", marks);
        hierarchy();
        constants();
        lazy();
        interfacesInit();
        byName();
        recursion();
        failing();
        selfRecursion();
        chain();
        i("end.marks", marks);
        instanceOrder();
        i("end2.marks", marks);
    }

    static class InitOrderBase {
        static int first = print("base.first", 1);

        static {
            System.out.println("base.block1");
        }

        static int second = print("base.second", 2);
        static final String CONST = "base const";

        static {
            System.out.println("base.block2 " + second + " " + first + " " + CONST);
        }

        int instanceField = print("base.instanceField", 3);

        {
            System.out.println("base.instanceBlock");
        }

        InitOrderBase() {
            System.out.println("base.ctor");
        }
    }

    static class InitOrderSub extends InitOrderBase {
        static int sub = print("sub.field", 4);

        static {
            System.out.println("sub.block " + sub + " " + InitOrderBase.CONST);
        }

        int subField = print("sub.instanceField", 5);

        {
            System.out.println("sub.instanceBlock");
        }

        InitOrderSub() {
            System.out.println("sub.ctor");
        }
    }

    static void hierarchy() {
        InitOrderSub created = new InitOrderSub();
        i("hierarchy.first", created.first);
        i("hierarchy.sub", InitOrderSub.sub);
        System.out.println("hierarchy.afterSecond: " + new InitOrderSub().subField);
        i("hierarchy.marks", marks);
    }

    static class InitOrderConst {
        static final int INLINE = print("const.notInlined", 7);
        static final String TEXT = "text";
        static final int[] ARRAY = new int[] { 1, 2, 3 };
        static int loaded = print("const.loaded", 0);
    }

    static void constants() {
        i("const.inlined", InitOrderConst.INLINE);
        s("const.text", InitOrderConst.TEXT);
        i("const.textLength", InitOrderConst.TEXT.length());
        i("const.arrayLength", InitOrderConst.ARRAY.length);
        i("const.loaded", InitOrderConst.loaded);
        i("const.inlinedAgain", InitOrderConst.INLINE + InitOrderConst.INLINE);
        i("const.sum", InitOrderConst.ARRAY[0] + InitOrderConst.ARRAY[2]);
    }

    static class InitOrderLazy {
        static int builds = 0;

        static class InitOrderLazyHolder {
            static final int VALUE = build();
        }

        static int build() {
            builds++;
            System.out.println("lazy.build " + builds);
            return builds * 10;
        }

        static int value() {
            return InitOrderLazyHolder.VALUE;
        }
    }

    static void lazy() {
        i("lazy.buildsBefore", InitOrderLazy.builds);
        i("lazy.value", InitOrderLazy.value());
        i("lazy.valueAgain", InitOrderLazy.value());
        i("lazy.buildsAfter", InitOrderLazy.builds);
        i("lazy.other", InitOrderLazy.value() + 1);
        i("lazy.buildsEnd", InitOrderLazy.builds);
    }

    interface InitOrderIface {
        int VALUE = Integer.parseInt("12") + 1;

        static int call() {
            System.out.println("iface.call");
            return VALUE;
        }
    }

    static class InitOrderIfaceImpl implements InitOrderIface {
        static int own = print("ifaceImpl.own", 1);
    }

    static void interfacesInit() {
        InitOrderIfaceImpl impl = new InitOrderIfaceImpl();
        i("iface.instanceOwn", impl.own);
        System.out.println("iface.beforeValue");
        i("iface.value", InitOrderIface.VALUE);
        i("iface.valueViaImpl", InitOrderIfaceImpl.VALUE);
        i("iface.call", InitOrderIface.call());
        i("iface.second", InitOrderIface.VALUE * 2);
    }

    static class InitOrderNamed {
        static int value = print("named.value", 21);
    }

    static void byName() {
        try {
            Class<?> named = Class.forName("InitOrder$InitOrderNamed");
            s("byname.simple", named.getSimpleName());
            i("byname.value", InitOrderNamed.value);
            i("byname.hashStable", named.getName().length());
        } catch (ClassNotFoundException e) {
            err("byname", e);
        }
    }

    static class InitOrderRecA {
        static int a = print("recA.a", InitOrderRecB.b + 1);
        static int b = print("recA.b", 5);
    }

    static class InitOrderRecB {
        static int b = print("recB.b", InitOrderRecA.a + 1);
        static int a = print("recB.a", 9);
    }

    static void recursion() {
        i("recursion.a", InitOrderRecA.a);
        i("recursion.b", InitOrderRecA.b);
        i("recursion.bFromB", InitOrderRecB.b);
        i("recursion.aFromB", InitOrderRecB.a);
        i("recursion.again", InitOrderRecA.a + InitOrderRecB.a);
    }

    static class InitOrderBoom {
        static int value = explode();

        static int explode() {
            System.out.println("boom.explode value " + value);
            throw new IllegalStateException("boom at " + value);
        }
    }

    static class InitOrderAfterBoom {
        static int value = print("afterBoom.value", InitOrderBoom.value);
    }

    static void failing() {
        try {
            i("boom.value", InitOrderBoom.value);
        } catch (Throwable t) {
            err("boom.first", t);
        }
        try {
            i("boom.valueAgain", InitOrderBoom.value);
        } catch (Throwable t) {
            err("boom.second", t);
        }
        try {
            i("afterBoom.value", InitOrderAfterBoom.value);
        } catch (Throwable t) {
            err("afterBoom.first", t);
        }
        i("boom.marker", 1);
    }

    static void instanceOrder() {
        InitOrderBase plain = new InitOrderBase();
        i("instance.base", plain.instanceField);
        for (int k = 0; k < 3; k++) {
            InitOrderSub again = new InitOrderSub();
            i("instance.loop" + k, again.subField + again.instanceField);
        }
        i("instance.marks", marks);
    }

    static class InitOrderSelfRec {
        static int x = print("selfRec.x", InitOrderSelfRec.y + 1);
        static int y = print("selfRec.y", 4);
    }

    static void selfRecursion() {
        i("selfRec.x", InitOrderSelfRec.x);
        i("selfRec.y", InitOrderSelfRec.y);
        i("selfRec.computed", InitOrderSelfRec.x * InitOrderSelfRec.y);
    }

    static class InitOrderChainC {
        static int value = print("chainC.value", InitOrderChainB.marker + 1);
    }

    static class InitOrderChainB {
        static int marker = print("chainB.marker", InitOrderChainA.marker * 2);
    }

    static class InitOrderChainA {
        static int marker = print("chainA.marker", 3);
    }

    static void chain() {
        i("chain.value", InitOrderChainC.value);
        i("chain.marker", InitOrderChainA.marker);
        i("chain.b", InitOrderChainB.marker);
        i("chain.sum", InitOrderChainC.value + InitOrderChainB.marker + InitOrderChainA.marker);
    }
}