// Switch statements over int, String, enum and pattern types.
public class Switches {
    // Non-final fields, so that javac cannot fold the values into constants.
    static int low = -5;
    static int zero = 0;
    static int big = 2147483647;
    static int small = -2147483648;
    static int mid = 1000;

    enum SwitchesColor {
        RED, GREEN, BLUE
    }

    enum SwitchesSize {
        SMALL, LARGE
    }

    record SwitchesPoint(int x, int y) {
    }

    record SwitchesBox(Object value) {
    }

    interface SwitchesShape {
        String name();
    }

    record SwitchesSquare(String name, double side) implements SwitchesShape {
        public String name() {
            return name;
        }
    }

    record SwitchesCircle(String name, double radius) implements SwitchesShape {
        public String name() {
            return name;
        }
    }

    record SwitchesLabel(String text, int id) {
    }

    static int i(String label, int value) {
        System.out.println(label + ": " + value);
        return value;
    }

    static void s(String label, String value) {
        System.out.println(label + ": " + value);
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    public static void main(String[] args) {
        intPositive();
        intNegative();
        intLimits();
        intSparse();
        intFallThrough();
        intDefaultOrder();
        intNested();
        intNoDefault();
        stringSwitch();
        stringEdge();
        enumSwitch();
        enumNested();
        patternBasic();
        patternGuards();
        patternRecords();
        patternNested();
        patternMix();
        try {
            int key = 2;
            dense(key);
            negative(key);
            sparse(key);
            fall(key);
            classify(key);
            dense(zero);
            negative(small);
            sparse(low);
            fall(mid);
            classify(big);
        } catch (Throwable t) {
            err("looped.switch", t);
        }
        System.out.println("switches.done: 1");
    }

    static int dense(int key) {
        switch (key) {
            case 0:
                return i("dense.zero", 0);
            case 1:
                return i("dense.one", 1);
            case 2:
                return i("dense.two", 2);
            case 3:
                return i("dense.three", 3);
            case 4:
                return i("dense.four", 4);
            case 5:
                return i("dense.five", 5);
            default:
                return i("dense.other", key);
        }
    }

    static void intPositive() {
        dense(0);
        dense(1);
        dense(2);
        dense(3);
        dense(4);
        dense(5);
        dense(6);
        dense(9);
        dense(mid);
        dense(big);
        dense(small);
    }

    static int negative(int key) {
        switch (key) {
            case -5:
                return i("negative.minus.five", -5);
            case -4:
                return i("negative.minus.four", -4);
            case -1:
                return i("negative.minus.one", -1);
            case 0:
                return i("negative.zero", 0);
            case 1:
                return i("negative.one", 1);
            default:
                return i("negative.default", key);
        }
    }

    static void intNegative() {
        negative(-5);
        negative(-4);
        negative(-3);
        negative(-1);
        negative(0);
        negative(1);
        negative(2);
        negative(low);
        negative(zero);
        negative(-2147483648);
    }

    static void intLimits() {
        switch (big) {
            case 2147483647:
                i("limits.int.max", 1);
                break;
            default:
                i("limits.int.max.default", 0);
                break;
        }
        switch (small) {
            case -2147483648:
                i("limits.int.min", 1);
                break;
            default:
                i("limits.int.min.default", 0);
                break;
        }
        switch (mid) {
            case -2147483648:
            case 2147483647:
                i("limits.both.extreme", 1);
                break;
            default:
                i("limits.both.extreme.default", 0);
                break;
        }
        switch (big - 1) {
            case 2147483646:
                i("limits.below.max", 1);
                break;
            default:
                i("limits.below.max.default", 0);
                break;
        }
        switch (small + 1) {
            case -2147483647:
                i("limits.above.min", 1);
                break;
            default:
                i("limits.above.min.default", 0);
                break;
        }
    }

    static int sparse(int key) {
        switch (key) {
            case -1000000:
                return i("sparse.far.negative", -1000000);
            case -7:
                return i("sparse.minus.seven", -7);
            case 0:
                return i("sparse.zero", 0);
            case 777:
                return i("sparse.seven.seven.seven", 777);
            case 500000:
                return i("sparse.half.million", 500000);
            case 2000000000:
                return i("sparse.two.billion", 2000000000);
            default:
                return i("sparse.default", key);
        }
    }

    static void intSparse() {
        sparse(-1000000);
        sparse(-7);
        sparse(-1);
        sparse(0);
        sparse(1);
        sparse(777);
        sparse(500000);
        sparse(2000000000);
        sparse(999999999);
    }

    static int fall(int key) {
        int seen = 0;
        switch (key) {
            case 1:
            case 2:
            case 3:
                seen += 1;
            case 4:
                seen += 10;
            case 5:
                seen += 100;
                break;
            case 6:
            default:
                seen += 1000;
            case 7:
                seen += 10000;
        }
        return i("fall.key." + key, seen);
    }

    static void intFallThrough() {
        fall(1);
        fall(2);
        fall(3);
        fall(4);
        fall(5);
        fall(6);
        fall(7);
        fall(8);
    }

    static int defaultOrder(int key) {
        switch (key) {
            default:
                return i("order.default.first", key);
            case 2:
                return i("order.case.two", 2);
        }
    }

    static int defaultOrder2(int key) {
        switch (key) {
            case 2:
                return i("order.case.first", 2);
            default:
                return i("order.default.second", key);
        }
    }

    static void intDefaultOrder() {
        defaultOrder(1);
        defaultOrder(2);
        defaultOrder2(1);
        defaultOrder2(2);
        defaultOrder2(3);
    }

    static String outer(int key) {
        switch (key) {
            case 0:
                switch (1) {
                    case 1:
                        i("nested.inner.zero", 0);
                        return "inner.zero";
                    case 2:
                        i("nested.inner.two", 2);
                        return "inner.two";
                }
                i("nested.inner.none", -1);
                return "inner.none";
            case 1:
                switch (2) {
                    case 1:
                        i("nested.two.one", 1);
                        return "two.one";
                    case 2:
                        i("nested.two.two", 2);
                        return "two.two";
                }
                i("nested.two.none", -1);
                return "two.none";
            default:
                return "outer.default";
        }
    }

    static String outerBreak(int key) {
        String tag = "none";
        outer:
        switch (key) {
            case 1:
                switch (1) {
                    case 1:
                        tag = "inner.hit";
                        break outer;
                }
            case 2:
                tag = "outer.two";
                break;
            default:
                tag = "outer.default";
                break;
        }
        return tag;
    }

    static void intNested() {
        s("nested.zero", outer(0));
        s("nested.one", outer(1));
        s("nested.two", outer(2));
        s("nested.label.zero", outerBreak(0));
        s("nested.label.one", outerBreak(1));
        s("nested.label.two", outerBreak(2));
        s("nested.label.three", outerBreak(3));
    }

    static int noDefault(int key) {
        int result = 0;
        switch (key) {
            case 5:
                result = 50;
                break;
            case 6:
                result = 60;
                break;
        }
        return i("nodefault.key." + key, result);
    }

    static void intNoDefault() {
        noDefault(5);
        noDefault(6);
        noDefault(7);
        noDefault(-1);
        noDefault(zero);
    }

    static String byName(String name) {
        switch (name) {
            case "red":
                return "color.red";
            case "green":
                return "color.green";
            case "blue":
                return "color.blue";
            default:
                return "color.unknown";
        }
    }

    static String byNameDefault(String name) {
        switch (name) {
            case "x":
                return "named.x";
            case "y":
                return "named.y";
            default:
                return "named.other:" + name;
        }
    }

    static void stringSwitch() {
        s("string.red", byName("red"));
        s("string.green", byName("green"));
        s("string.blue", byName("blue"));
        s("string.yellow", byName("yellow"));
        s("string.empty", byName(""));
        s("string.blank", byName(" "));
        s("string.Red", byName("Red"));
        s("string.redSpace", byName("red "));
        s("string.x", byNameDefault("x"));
        s("string.y", byNameDefault("y"));
        s("string.z", byNameDefault("z"));
        s("string.emptyDefault", byNameDefault(""));
    }

    static void stringEdge() {
        try {
            s("string.null", byNameDefault(null));
        } catch (Throwable t) {
            err("string.null", t);
        }
        try {
            String none = null;
            s("string.null.switch", byName(none));
        } catch (Throwable t) {
            err("string.null.switch", t);
        }
        String built = new String(new char[] {'r', 'e', 'd'});
        s("string.built", byName(built));
        String interned = "red";
        s("string.interned", byName(interned));
        String upper = "RED";
        s("string.upper", byName(upper));
        String longKey = "red-red-red";
        s("string.long", byName(longKey));
        s("string.empty.default", byNameDefault(""));
        s("string.tab", byName("\t"));
    }

    static String kind(Object value) {
        switch (value) {
            case Integer n:
                return "int:" + n;
            case Long n:
                return "long:" + n;
            case String text:
                return "string:" + text;
            case SwitchesColor color:
                return "enum:" + color.name();
            case null:
                return "null";
            default:
                return "other:" + value.getClass().getName();
        }
    }

    static void patternBasic() {
        s("pattern.int", kind(7));
        s("pattern.int.zero", kind(0));
        s("pattern.long", kind(7L));
        s("pattern.string", kind("seven"));
        s("pattern.enum", kind(SwitchesColor.GREEN));
        s("pattern.null", kind(null));
        s("pattern.double", kind(7.0d));
        s("pattern.boolean", kind(Boolean.TRUE));
        s("pattern.char", kind('c'));
        try {
            s("pattern.bad", kind(new Object()));
        } catch (Throwable t) {
            err("pattern.bad", t);
        }
    }

    static String guarded(Object value) {
        switch (value) {
            case Integer n when n < 0:
                return "negative:" + n;
            case Integer n when n > 100:
                return "over:" + n;
            case Integer n:
                return "inRange:" + n;
            case String text when text.isEmpty():
                return "emptyString";
            case String text:
                return "string:" + text;
            case null:
                return "null";
            default:
                return "other";
        }
    }

    static void patternGuards() {
        s("guard.neg", guarded(-3));
        s("guard.zero", guarded(0));
        s("guard.mid", guarded(50));
        s("guard.over", guarded(1000));
        s("guard.hundred", guarded(100));
        s("guard.empty", guarded(""));
        s("guard.text", guarded("abc"));
        s("guard.null", guarded(null));
        s("guard.other", guarded(1.5d));
        s("guard.int.max", guarded(Integer.MAX_VALUE));
        s("guard.int.min", guarded(Integer.MIN_VALUE));
    }

    static int byColor(SwitchesColor color) {
        switch (color) {
            case RED:
                return 1;
            case GREEN:
                return 2;
            case BLUE:
                return 3;
            default:
                return -1;
        }
    }

    static int byColorDefault(SwitchesColor color) {
        switch (color) {
            case RED:
                return 10;
            case BLUE:
                return 30;
            default:
                return 99;
        }
    }

    static void enumSwitch() {
        i("enum.red", byColor(SwitchesColor.RED));
        i("enum.green", byColor(SwitchesColor.GREEN));
        i("enum.blue", byColor(SwitchesColor.BLUE));
        i("enum.red.default", byColorDefault(SwitchesColor.RED));
        i("enum.yellow.default", byColorDefault(SwitchesColor.BLUE));
        i("enum.valueof", SwitchesColor.valueOf("GREEN").ordinal());
        i("enum.ordinal.red", SwitchesColor.RED.ordinal());
        i("enum.ordinal.blue", SwitchesColor.BLUE.ordinal());
        i("enum.count", SwitchesColor.values().length);
        i("enum.size.small", SwitchesSize.SMALL.ordinal());
    }

    static String outerEnum(SwitchesColor color, SwitchesSize size) {
        switch (size) {
            case SMALL:
                switch (color) {
                    case RED:
                        return "enum.nested.small.red";
                    case GREEN:
                        return "enum.nested.small.green";
                    default:
                        return "enum.nested.small.other";
                }
            case LARGE:
                switch (color) {
                    case RED:
                        return "enum.nested.large.red";
                    default:
                        return "enum.nested.large.other";
                }
            default:
                return "enum.nested.outer.default";
        }
    }

    static void enumNested() {
        s("enum.nested.red.small", outerEnum(SwitchesColor.RED, SwitchesSize.SMALL));
        s("enum.nested.green.small", outerEnum(SwitchesColor.GREEN, SwitchesSize.SMALL));
        s("enum.nested.blue.small", outerEnum(SwitchesColor.BLUE, SwitchesSize.SMALL));
        s("enum.nested.red.large", outerEnum(SwitchesColor.RED, SwitchesSize.LARGE));
        s("enum.nested.green.large", outerEnum(SwitchesColor.GREEN, SwitchesSize.LARGE));
        s("enum.nested.blue.large", outerEnum(SwitchesColor.BLUE, SwitchesSize.LARGE));
        for (SwitchesColor color : SwitchesColor.values()) {
            for (SwitchesSize size : SwitchesSize.values()) {
                s("enum.loop." + color.name() + "." + size.name(), outerEnum(color, size));
            }
        }
    }

    static String point(SwitchesPoint point) {
        switch (point) {
            case SwitchesPoint(int x, int y) when x == 0 && y == 0:
                return "point.origin";
            case SwitchesPoint(int x, int y) when x == y:
                return "point.diagonal:" + x;
            case SwitchesPoint(int x, int y):
                return "point.xy:" + x + "," + y;
            default:
                return "point.none";
        }
    }

    static String label(SwitchesLabel label) {
        switch (label) {
            case SwitchesLabel(String text, var id) when "a".equals(text):
                return "label.a:" + id;
            case SwitchesLabel(String text, var id) when "b".equals(text) && id > 5:
                return "label.b.big:" + id;
            case SwitchesLabel(String text, var id) when "b".equals(text):
                return "label.b.small:" + id;
            case SwitchesLabel(var text, var id):
                return "label.other:" + text + ":" + id;
            default:
                return "label.none";
        }
    }

    static void patternRecords() {
        s("record.origin", point(new SwitchesPoint(0, 0)));
        s("record.diagonal", point(new SwitchesPoint(4, 4)));
        s("record.xy", point(new SwitchesPoint(1, 2)));
        s("record.negative", point(new SwitchesPoint(-3, -3)));
        s("record.zero.x", point(new SwitchesPoint(0, 5)));
        s("record.zero.y", point(new SwitchesPoint(5, 0)));
        s("label.a", label(new SwitchesLabel("a", 1)));
        s("label.b.big", label(new SwitchesLabel("b", 9)));
        s("label.b.small", label(new SwitchesLabel("b", 2)));
        s("label.c", label(new SwitchesLabel("c", 7)));
        s("label.empty", label(new SwitchesLabel("", 0)));
        s("label.a.zero", label(new SwitchesLabel("a", 0)));
    }

    static String nested(Object value) {
        switch (value) {
            case Integer n:
                switch (n) {
                    case 1:
                        return "nested.one";
                    default:
                        return "nested.int:" + n;
                }
            case String text:
                switch (text) {
                    case "hit":
                        return "nested.hit";
                    default:
                        return "nested.text:" + text;
                }
            case SwitchesPoint(int x, int y):
                return "nested.point:" + (x + y);
            case null:
                return "nested.null";
            default:
                return "nested.other";
        }
    }

    static String boxed(SwitchesBox box) {
        switch (box) {
            case SwitchesBox(Object inner):
                return "boxed.value:" + inner;
            default:
                return "boxed.none";
        }
    }

    static String shape(SwitchesShape shape) {
        switch (shape) {
            case SwitchesSquare sq:
                return "shape.square:" + sq.name() + ":" + sq.side();
            case SwitchesCircle ci:
                return "shape.circle:" + ci.name();
            case null:
                return "shape.null";
            default:
                return "shape.other";
        }
    }

    static void shapeNested() {
        s("boxed.int", boxed(new SwitchesBox(3)));
        s("boxed.string", boxed(new SwitchesBox("text")));
        s("boxed.null", boxed(new SwitchesBox(null)));
        s("boxed.box", boxed(new SwitchesBox(new SwitchesBox(1))));
        s("shape.square", shape(new SwitchesSquare("sq", 2.0d)));
        s("shape.circle", shape(new SwitchesCircle("ci", 1.5d)));
        s("shape.null", shape(null));
        s("shape.square.zero", shape(new SwitchesSquare("zero", 0.0d)));
    }

    static void patternNested() {
        s("nested.int.one", nested(1));
        s("nested.int.two", nested(2));
        s("nested.text.hit", nested("hit"));
        s("nested.text.miss", nested("miss"));
        s("nested.point", nested(new SwitchesPoint(2, 3)));
        s("nested.null", nested(null));
        s("nested.other", nested(1.0d));
        shapeNested();
        s("shape.switch", shapeOf(2));
        s("shape.switch.circle", shapeOf(3));
        s("shape.switch.other", shapeOf(4));
    }

    static String shapeOf(int kind) {
        SwitchesShape shape = switch (kind) {
            case 2 -> new SwitchesSquare("two", 2.0d);
            case 3 -> new SwitchesCircle("three", 3.0d);
            default -> new SwitchesSquare("other", 1.0d);
        };
        return "shapeOf." + shape.name();
    }

    static String mixed(Object value) {
        switch (value) {
            case null -> {
                return "mix.null";
            }
            case Integer n when n > 0 -> {
                return "mix.positive:" + n;
            }
            case Integer n -> {
                return "mix.nonpositive:" + n;
            }
            case String s -> {
                return "mix.string:" + s;
            }
            case SwitchesColor c -> {
                return "mix.color:" + c.name();
            }
            case int[] arr -> {
                return "mix.intArray:" + arr.length;
            }
            case Object other -> {
                return "mix.object:" + other.getClass().getSimpleName();
            }
        }
    }

    static int classify(int value) {
        switch (value) {
            case 1, 2:
                return 10;
            case 3, 4, 5:
                return 20;
            case 6, 7, 8, 9:
                return 30;
            case 10:
                return 40;
            default:
                return -1;
        }
    }

    static void multiLabels() {
        for (int k = 0; k <= 11; k++) {
            i("multi." + k, classify(k));
        }
        i("multi.minus", classify(-3));
        i("multi.min", classify(Integer.MIN_VALUE));
        i("multi.max", classify(Integer.MAX_VALUE));
    }

    static int rank(String name) {
        int rank = switch (name) {
            case "first" -> 1;
            case "second" -> 2;
            case "third" -> 3;
            default -> {
                i("rank.default", name.length());
                yield -1;
            }
        };
        return rank;
    }

    static int parity(int value) {
        int rest = switch (value % 2) {
            case 0 -> 0;
            case 1 -> 1;
            default -> 9;
        };
        return rest + value;
    }

    static void valueSwitches() {
        i("value.first", rank("first"));
        i("value.second", rank("second"));
        i("value.third", rank("third"));
        i("value.fourth", rank("fourth"));
        i("value.empty", rank(""));
        i("value.zero", parity(0));
        i("value.one", parity(1));
        i("value.minus.one", parity(-1));
        i("value.min", parity(Integer.MIN_VALUE));
        i("value.max", parity(Integer.MAX_VALUE));
        int total = 0;
        for (int k = -4; k <= 4; k++) {
            total = total + parity(k);
        }
        i("value.total", total);
    }

    static int loopSwitch(int key) {
        int total = 0;
        while (key < 3) {
            switch (key) {
                case 0:
                case 1:
                case 2:
                    total += key + 1;
                    key++;
                    continue;
                default:
                    total += 100;
                    key = 3;
            }
        }
        return total;
    }

    static void patternMix() {
        s("mix.null", mixed(null));
        s("mix.positive", mixed(5));
        s("mix.zero", mixed(0));
        s("mix.negative", mixed(-5));
        s("mix.string", mixed("text"));
        s("mix.color", mixed(SwitchesColor.BLUE));
        s("mix.array", mixed(new int[] {1, 2, 3}));
        s("mix.array.empty", mixed(new int[0]));
        s("mix.object", mixed(new SwitchesSize[] {SwitchesSize.LARGE}));
        i("mix.loop.0", loopSwitch(0));
        i("mix.loop.1", loopSwitch(1));
        i("mix.loop.3", loopSwitch(3));
        valueSwitches();
        multiLabels();
    }
}