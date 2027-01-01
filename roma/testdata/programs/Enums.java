// Enum features: constant bodies, EnumMap, EnumSet, valueOf failures and switch.
import java.util.EnumMap;
import java.util.EnumSet;
import java.util.Locale;
import java.util.Map;

public class Enums {

    enum EnumsColor {
        RED("red", 1),
        GREEN("green", 2),
        BLUE("blue", 3);

        final String label;
        final int code;

        EnumsColor(String label, int code) {
            this.label = label;
            this.code = code;
        }

        public String toString() {
            return "color:" + name() + "(" + code + ")";
        }

        String describe() {
            return label + "/" + code;
        }
    }

    // Constant specific class bodies with an abstract method and fields.
    enum EnumsShape {
        CIRCLE {
            double radius = 2.0;

            double area() {
                return Math.PI * radius * radius;
            }

            String kind() {
                return "circle";
            }
        },
        SQUARE {
            double radius = 3.0;

            double area() {
                return radius * radius;
            }

            String kind() {
                return "square";
            }
        },
        TRIANGLE {
            double radius = 4.0;

            double area() {
                return Math.sqrt(3.0) / 4.0 * radius * radius;
            }

            String kind() {
                return "triangle";
            }
        };

        abstract double area();

        abstract String kind();

        final int slot = 100;

        EnumsShape() {
        }

        int slotValue() {
            return slot;
        }
    }

    enum EnumsOp {
        ADD('+'),
        SUB('-');

        final char symbol;

        EnumsOp(char symbol) {
            this.symbol = symbol;
        }

        int apply(int a, int b) {
            return symbol == '+' ? a + b : a - b;
        }
    }

    static void s(String label, Object value) {
        System.out.println(label + ": " + value);
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    public static void main(String[] args) {
        basicEnum();
        constantBodies();
        enumSwitch();
        enumSetOps();
        enumMapOps();
        valueOfFailures();
    }

    static void basicEnum() {
        s("color.values", java.util.Arrays.toString(EnumsColor.values()));
        s("color.valueOf", EnumsColor.valueOf("RED"));
        s("color.valueOf.class", Enum.valueOf(EnumsColor.class, "BLUE"));
        s("color.ordinal.0", EnumsColor.RED.ordinal());
        s("color.ordinal.2", EnumsColor.BLUE.ordinal());
        s("color.name", EnumsColor.GREEN.name());
        s("color.toString", EnumsColor.RED.toString());
        s("color.toString.via.concat", "" + EnumsColor.BLUE);
        s("color.describe", EnumsColor.GREEN.describe());
        s("color.code", EnumsColor.BLUE.code);
        s("color.compare", EnumsColor.RED.compareTo(EnumsColor.BLUE));
        s("color.compare.self", EnumsColor.GREEN.compareTo(EnumsColor.GREEN));
        s("constants.count", EnumsColor.values().length);
        // values() returns a fresh array each call, but equal content.
        EnumsColor[] v1 = EnumsColor.values();
        EnumsColor[] v2 = EnumsColor.values();
        s("values.distinct", v1 != v2);
        s("values.equal.content", java.util.Arrays.equals(v1, v2));
        s("class.enumConstants", EnumsColor.class.getEnumConstants().length);
        s("class.isEnum", EnumsColor.class.isEnum());
        s("class.isEnum.flag", java.util.Arrays.toString(
                new Object[] { EnumsColor.RED.equals(EnumsColor.RED),
                        EnumsColor.RED.equals(EnumsColor.BLUE) }));
        s("upper.name", EnumsColor.RED.name().toUpperCase(Locale.ROOT));
    }

    static void constantBodies() {
        s("shape.circle.kind", EnumsShape.CIRCLE.kind());
        s("shape.circle.area", String.format(Locale.ROOT, "%.6f", EnumsShape.CIRCLE.area()));
        s("shape.square.area", String.format(Locale.ROOT, "%.6f", EnumsShape.SQUARE.area()));
        s("shape.triangle.area", String.format(Locale.ROOT, "%.6f", EnumsShape.TRIANGLE.area()));
        s("shape.slot", EnumsShape.CIRCLE.slotValue());
        s("shape.slot.all", EnumsShape.SQUARE.slotValue() + EnumsShape.TRIANGLE.slotValue());
        s("shape.valueOf", EnumsShape.valueOf("SQUARE"));
        for (EnumsShape shape : EnumsShape.values()) {
            s("shape.iter.kind", shape.kind());
        }
        // Constant bodies are subclasses, so their types differ per constant.
        s("shape.circle.class", EnumsShape.CIRCLE.getClass().getSimpleName());
        s("shape.square.class", EnumsShape.SQUARE.getClass().getSimpleName());
        s("shape.circle.instanceOf", EnumsShape.CIRCLE instanceof EnumsShape);
    }

    static String opSwitch(EnumsOp op, int a, int b) {
        return switch (op) {
            case ADD -> "add=" + (a + b);
            case SUB -> "sub=" + (a - b);
        };
    }

    static void enumSwitch() {
        for (EnumsColor c : EnumsColor.values()) {
            String tier = switch (c) {
                case RED -> "warm";
                case GREEN, BLUE -> "cool";
            };
            s("switch.tier", c.name() + "=" + tier);
        }
        s("switch.op.add", opSwitch(EnumsOp.ADD, 6, 4));
        s("switch.op.sub", opSwitch(EnumsOp.SUB, 6, 4));
        // Statement switch with fallthrough via ordinal.
        for (EnumsOp op : EnumsOp.values()) {
            int total = 0;
            switch (op) {
                case ADD:
                    total += 5;
                case SUB:
                    total += 1;
                    break;
                default:
                    total += 100;
            }
            s("switch.statement", op.name() + "=" + total);
        }
        s("switch.op.apply", Integer.toString(EnumsOp.ADD.apply(20, 22)));
        s("switch.op.symbol", (int) EnumsOp.SUB.symbol);
        try {
            EnumsColor nullColor = null;
            String r = switch (nullColor) {
                case RED -> "r";
                default -> "d";
            };
            s("switch.null", r);
        } catch (NullPointerException e) {
            err("switch.null", e);
        }
    }

    static void enumSetOps() {
        EnumSet<EnumsColor> warm = EnumSet.of(EnumsColor.RED);
        EnumSet<EnumsColor> all = EnumSet.allOf(EnumsColor.class);
        EnumSet<EnumsColor> none = EnumSet.noneOf(EnumsColor.class);
        EnumSet<EnumsColor> range = EnumSet.range(EnumsColor.RED, EnumsColor.BLUE);
        EnumSet<EnumsColor> partial = EnumSet.range(EnumsColor.GREEN, EnumsColor.BLUE);
        s("enumset.none", none.toString());
        s("enumset.none.size", none.size());
        s("enumset.all", all.toString());
        s("enumset.range", range.toString());
        s("enumset.partial", partial.toString());
        s("enumset.single.range", EnumSet.range(EnumsColor.GREEN, EnumsColor.GREEN).toString());
        s("enumset.copyOf", EnumSet.copyOf(all).toString());
        s("enumset.copyOf.collection", EnumSet.copyOf(partial).toString());
        s("enumset.contains", warm.contains(EnumsColor.RED));
        s("enumset.contains.missing", warm.contains(EnumsColor.BLUE));
        s("enumset.complement", all.complementOf(warm).toString());
        s("enumset.complementOf.none", all.complementOf(none).toString());
        EnumSet<EnumsColor> mutable = EnumSet.of(EnumsColor.RED, EnumsColor.GREEN);
        mutable.add(EnumsColor.BLUE);
        s("enumset.after.add", mutable.toString());
        s("enumset.add.duplicate", mutable.add(EnumsColor.BLUE));
        s("enumset.remove", String.valueOf(mutable.remove(EnumsColor.GREEN)));
        s("enumset.remove.missing", String.valueOf(mutable.remove(EnumsColor.GREEN)));
        s("enumset.removeAll", String.valueOf(mutable.removeAll(warm)));
        s("enumset.after.removeAll", mutable.toString());
        EnumSet<EnumsColor> clone = mutable.clone();
        s("enumset.clone.equals", clone.equals(mutable));
        s("enumset.clone.class", clone.getClass().getSimpleName());
        s("enumset.retains", EnumSet.of(EnumsColor.RED, EnumsColor.BLUE).containsAll(partial));
        // EnumSet keyed on another enum, iterated in declaration order.
        EnumSet<EnumsOp> ops = EnumSet.complementOf(EnumSet.of(EnumsOp.ADD));
        for (EnumsOp op : ops) {
            s("enumset.ops.iter", op.name() + "=" + op.apply(9, 3));
        }
        // copyOf on a plain collection rebuilds the enum type from elements.
        java.util.List<EnumsColor> seeds = new java.util.ArrayList<>();
        seeds.add(EnumsColor.BLUE);
        seeds.add(EnumsColor.RED);
        EnumSet<EnumsColor> typed = EnumSet.copyOf(seeds);
        s("enumset.typed", typed.toString());
        s("enumset.typed.class", typed.getClass().getSimpleName());
        try {
            EnumSet.copyOf(java.util.List.<EnumsColor>of());
            s("enumset.copyOf.empty", "no-error");
        } catch (IllegalArgumentException e) {
            err("enumset.copyOf.empty", e);
        }
    }

    static void enumMapOps() {
        EnumMap<EnumsColor, Integer> map = new EnumMap<>(EnumsColor.class);
        map.put(EnumsColor.BLUE, 3);
        map.put(EnumsColor.RED, 1);
        map.put(EnumsColor.GREEN, 2);
        s("enummap.get", map.get(EnumsColor.RED));
        s("enummap.size", map.size());
        // Iteration follows the enum declaration order, not the insertion order.
        StringBuilder keys = new StringBuilder();
        for (EnumsColor c : map.keySet()) {
            keys.append(c.name()).append(",");
        }
        s("enummap.keyorder", keys.toString());
        StringBuilder values = new StringBuilder();
        for (Map.Entry<EnumsColor, Integer> e : map.entrySet()) {
            values.append(e.getKey().name()).append("=").append(e.getValue()).append(";");
        }
        s("enummap.entryorder", values.toString());
        s("enummap.containsKey", map.containsKey(EnumsColor.GREEN));
        s("enummap.putIfAbsent", String.valueOf(map.putIfAbsent(EnumsColor.RED, 99)));
        s("enummap.after.putIfAbsent", map.get(EnumsColor.RED));
        s("enummap.computeIfAbsent", map.computeIfAbsent(EnumsColor.BLUE, c -> 0) + 42);
        s("enummap.merge", map.merge(EnumsColor.RED, 10, Integer::sum));
        s("enummap.remove", String.valueOf(map.remove(EnumsColor.GREEN)));
        s("enummap.remove.missing", String.valueOf(map.remove(EnumsColor.GREEN)));
        s("enummap.after.remove", map.toString());
        EnumMap<EnumsColor, Integer> copy = (EnumMap<EnumsColor, Integer>) map.clone();
        s("enummap.clone.equals", copy.equals(map));
        s("enummap.equals.symmetry", map.equals(new EnumMap<>(map)));
        s("enummap.equals.other", map.equals(copy) && !map.equals(new java.util.HashMap<>(map)));
        s("enummap.keyset.class", map.keySet().getClass().getSimpleName());
        try {
            EnumMap<EnumsColor, Integer> bad = new EnumMap<>(EnumsColor.class);
            bad.put((EnumsColor) null, 1);
            s("enummap.nullkey", bad);
        } catch (NullPointerException e) {
            err("enummap.nullkey", e);
        }
        try {
            EnumMap<EnumsColor, Integer> bad = new EnumMap<>(EnumsColor.class);
            putString(bad);
            s("enummap.stringkey", bad);
        } catch (ClassCastException e) {
            err("enummap.stringkey", e);
        }
        EnumMap<EnumsOp, String> opMap = new EnumMap<>(EnumsOp.class);
        for (EnumsOp op : EnumsOp.values()) {
            opMap.put(op, op.name().toLowerCase(Locale.ROOT));
        }
        s("enummap.op.blue", opMap.get(EnumsOp.ADD));
        s("enummap.op.values", opMap.values().toString());
    }

    static void putString(EnumMap<EnumsColor, Integer> map) {
        // Raw reference so the key type check happens at run time.
        Map raw = map;
        raw.put("red", 1);
    }

    static void valueOfFailures() {
        try {
            EnumsColor c = EnumsColor.valueOf("red");
            s("valueof.lower", c);
        } catch (IllegalArgumentException e) {
            err("valueof.lower", e);
        }
        try {
            EnumsColor c = EnumsColor.valueOf("");
            s("valueof.empty", c);
        } catch (IllegalArgumentException e) {
            err("valueof.empty", e);
        }
        try {
            EnumsColor c = EnumsColor.valueOf("NOPE");
            s("valueof.missing", c);
        } catch (IllegalArgumentException e) {
            err("valueof.missing", e);
        }
        try {
            EnumsColor c = EnumsColor.valueOf("RED 1");
            s("valueof.space", c);
        } catch (IllegalArgumentException e) {
            err("valueof.space", e);
        }
        try {
            EnumsShape c = EnumsShape.valueOf("CIRCLE");
            s("valueof.shape", c.name());
        } catch (IllegalArgumentException e) {
            err("valueof.shape", e);
        }
        try {
            Enum.valueOf(EnumsColor.class, "RED");
            s("valueof.enum.class", "no-error");
        } catch (IllegalArgumentException e) {
            err("valueof.enum.class", e);
        }
        // Round trip over every constant.
        for (EnumsColor c : EnumsColor.values()) {
            s("valueof.roundtrip", EnumsColor.valueOf(c.name()) == c);
        }
        s("valueof.hashstable", EnumsColor.RED.hashCode() == EnumsColor.valueOf("RED").hashCode());
        s("valueof.declaredField", java.util.Arrays.toString(EnumsColor.class.getDeclaredFields()).length() > 0);
        s("enum.fields.names", java.util.Arrays.toString(
                new Object[] { EnumsColor.RED.name(), EnumsOp.ADD.name() }));
    }
}