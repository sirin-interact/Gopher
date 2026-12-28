package gopher.value.nbt;

import java.util.List;
import java.util.Map;
import java.util.TreeMap;
import java.util.regex.Pattern;

/** NBT as text, printed exactly as the game prints it. */
public final class Snbt {
    private static final Pattern BARE_KEY = Pattern.compile("[A-Za-z._][A-Za-z0-9._+-]*");

    private Snbt() {}

    public static String print(Object value) {
        StringBuilder out = new StringBuilder();
        print(value, out);
        return out.toString();
    }

    public static Object parse(String text) {
        SnbtParser parser = new SnbtParser(text, 0);
        Object value = parser.value();
        parser.requireEnd();
        return value;
    }

    public static Compound parseCompound(String text) {
        if (parse(text) instanceof Compound compound) {
            return compound;
        }
        throw new NbtException("expected a compound: " + text);
    }

    private static void print(Object value, StringBuilder out) {
        switch (value) {
            case String text -> quote(text, out);
            case Compound compound -> printCompound(compound, out);
            case Byte number -> out.append(number).append('b');
            case Short number -> out.append(number).append('s');
            case Integer number -> out.append(number);
            case Long number -> out.append(number).append('L');
            case Float number -> out.append(number).append('f');
            case Double number -> out.append(number).append('d');
            case byte[] bytes -> printArray("[B;", Nbt.elements(bytes), "B", out);
            case int[] ints -> printArray("[I;", Nbt.elements(ints), "", out);
            case long[] longs -> printArray("[L;", Nbt.elements(longs), "L", out);
            case List<?> list -> printList(list, out);
            default -> throw new IllegalArgumentException(value.getClass().getName() + " is no NBT value");
        }
    }

    private static void printCompound(Compound compound, StringBuilder out) {
        out.append('{');
        String separator = "";
        for (Map.Entry<String, Object> entry : new TreeMap<>(compound.entries()).entrySet()) {
            out.append(separator);
            printKey(entry.getKey(), out);
            out.append(':');
            print(entry.getValue(), out);
            separator = ",";
        }
        out.append('}');
    }

    private static void printKey(String key, StringBuilder out) {
        boolean bare = BARE_KEY.matcher(key).matches()
                && !key.equalsIgnoreCase("true") && !key.equalsIgnoreCase("false");
        if (bare) {
            out.append(key);
        } else {
            quote(key, out);
        }
    }

    private static void printList(List<?> list, StringBuilder out) {
        out.append('[');
        for (int i = 0; i < list.size(); i++) {
            if (i > 0) {
                out.append(',');
            }
            print(list.get(i), out);
        }
        out.append(']');
    }

    private static void printArray(String start, List<Object> elements, String suffix, StringBuilder out) {
        out.append(start);
        for (int i = 0; i < elements.size(); i++) {
            if (i > 0) {
                out.append(',');
            }
            out.append(elements.get(i)).append(suffix);
        }
        out.append(']');
    }

    /** The first quote inside the text decides which kind goes around it. */
    private static void quote(String text, StringBuilder out) {
        int start = out.length();
        out.append('"');
        char quote = 0;
        for (int i = 0; i < text.length(); i++) {
            char c = text.charAt(i);
            if (c == '\\') {
                out.append("\\\\");
            } else if (c == '"' || c == '\'') {
                if (quote == 0) {
                    quote = c == '"' ? '\'' : '"';
                }
                if (quote == c) {
                    out.append('\\');
                }
                out.append(c);
            } else if (c < ' ') {
                escape(c, out);
            } else {
                out.append(c);
            }
        }
        quote = quote == 0 ? '"' : quote;
        out.setCharAt(start, quote);
        out.append(quote);
    }

    private static void escape(char c, StringBuilder out) {
        switch (c) {
            case '\b' -> out.append("\\b");
            case '\t' -> out.append("\\t");
            case '\n' -> out.append("\\n");
            case '\f' -> out.append("\\f");
            case '\r' -> out.append("\\r");
            default -> out.append(String.format("\\x%02x", (int) c));
        }
    }
}
