package gopher.value.nbt;

import java.math.BigInteger;
import java.util.ArrayList;
import java.util.Collections;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;

/** Reads values out of a longer text, such as the arguments of a command. */
public final class SnbtParser {
    private static final char NOTHING = 0;

    private final String text;
    private int position;

    public SnbtParser(String text, int position) {
        this.text = text;
        this.position = position;
    }

    public int position() {
        return position;
    }

    public NbtException error(String message) {
        return new NbtException(message + " at position " + position + " of: " + text);
    }

    /** The next character that is not a space, or 0 at the end. */
    public char peek() {
        while (position < text.length() && Character.isWhitespace(text.charAt(position))) {
            position++;
        }
        return position < text.length() ? text.charAt(position) : NOTHING;
    }

    public boolean skip(char expected) {
        if (peek() != expected) {
            return false;
        }
        position++;
        return true;
    }

    public void require(char expected) {
        if (!skip(expected)) {
            throw error("expected '" + expected + "'");
        }
    }

    public void requireEnd() {
        if (peek() != NOTHING) {
            throw error("unexpected text");
        }
    }

    public Object value() {
        return value(0);
    }

    private Object value(int depth) {
        if (depth > Nbt.MAX_DEPTH) {
            throw error("nested too deep");
        }
        char c = peek();
        return switch (c) {
            case '{' -> compound(depth);
            case '[' -> isArray() ? array() : list(depth);
            case '"', '\'' -> quoted();
            default -> {
                if (!isWord(c)) {
                    throw error("expected a value");
                }
                yield scalar(word());
            }
        };
    }

    private Compound compound(int depth) {
        require('{');
        Map<String, Object> entries = new LinkedHashMap<>();
        while (!skip('}')) {
            String key = key();
            require(':');
            entries.put(key, value(depth + 1));
            separator('}');
        }
        return Compound.owning(entries);
    }

    private String key() {
        char c = peek();
        if (c == '"' || c == '\'') {
            return quoted();
        }
        if (!isWord(c)) {
            throw error("expected a key");
        }
        return word();
    }

    /** A name of the game, which may have a colon and slashes. */
    public String name() {
        peek();
        int start = position;
        while (position < text.length() && (isWord(text.charAt(position)) || ":/".indexOf(text.charAt(position)) >= 0)) {
            position++;
        }
        if (start == position) {
            throw error("expected a name");
        }
        return text.substring(start, position);
    }

    private void separator(char end) {
        if (!skip(',') && peek() != end) {
            throw error("expected ',' or '" + end + "'");
        }
    }

    private List<Object> list(int depth) {
        require('[');
        List<Object> elements = new ArrayList<>();
        while (!skip(']')) {
            elements.add(value(depth + 1));
            separator(']');
        }
        return Collections.unmodifiableList(elements);
    }

    private boolean isArray() {
        return position + 2 < text.length() && text.charAt(position + 2) == ';'
                && "BIL".indexOf(text.charAt(position + 1)) >= 0;
    }

    private Object array() {
        char kind = text.charAt(position + 1);
        position += 3;
        List<Object> elements = new ArrayList<>();
        while (!skip(']')) {
            Object element = isWord(peek()) ? scalar(word()) : null;
            if (!(element instanceof Number number) || element instanceof Float || element instanceof Double) {
                throw error("expected a whole number");
            }
            elements.add(switch (kind) {
                case 'B' -> number.byteValue();
                case 'I' -> number.intValue();
                default -> number.longValue();
            });
            separator(']');
        }
        return switch (kind) {
            case 'I' -> elements.stream().mapToInt(element -> (Integer) element).toArray();
            case 'L' -> elements.stream().mapToLong(element -> (Long) element).toArray();
            default -> {
                byte[] bytes = new byte[elements.size()];
                for (int i = 0; i < bytes.length; i++) {
                    bytes[i] = (Byte) elements.get(i);
                }
                yield bytes;
            }
        };
    }

    private static boolean isWord(char c) {
        return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
                || c == '_' || c == '-' || c == '.' || c == '+';
    }

    private String word() {
        int start = position;
        while (position < text.length() && isWord(text.charAt(position))) {
            position++;
        }
        return text.substring(start, position);
    }

    private String quoted() {
        char quote = text.charAt(position++);
        StringBuilder out = new StringBuilder();
        while (position < text.length()) {
            char c = text.charAt(position++);
            if (c == quote) {
                return out.toString();
            }
            if (c == '\\') {
                escape(out);
            } else {
                out.append(c);
            }
        }
        throw error("unterminated string");
    }

    private void escape(StringBuilder out) {
        char c = position < text.length() ? text.charAt(position++) : NOTHING;
        switch (c) {
            case '\\', '"', '\'' -> out.append(c);
            case 'n' -> out.append('\n');
            case 'r' -> out.append('\r');
            case 't' -> out.append('\t');
            case 'b' -> out.append('\b');
            case 'f' -> out.append('\f');
            case 's' -> out.append(' ');
            case 'x' -> out.appendCodePoint(codePoint(2));
            case 'u' -> out.append((char) codePoint(4));
            case 'U' -> out.appendCodePoint(codePoint(8));
            default -> throw error("unknown escape");
        }
    }

    private int codePoint(int digits) {
        int value = -1;
        if (position + digits <= text.length()) {
            try {
                value = Integer.parseUnsignedInt(text, position, position + digits, 16);
            } catch (NumberFormatException e) {
                throw error("invalid escape");
            }
        }
        if (!Character.isValidCodePoint(value)) {
            throw error("invalid escape");
        }
        position += digits;
        return value;
    }

    /** Anything that is not a number or a boolean stays text. */
    private static Object scalar(String word) {
        String lower = word.toLowerCase(Locale.ROOT);
        if (lower.equals("true") || lower.equals("false")) {
            return Nbt.flag(lower.equals("true"));
        }
        char first = lower.charAt(0);
        if (first >= 'a' && first <= 'z' || first == '_') {
            return word;
        }
        boolean hex = radix(lower) == 16;
        char last = lower.charAt(lower.length() - 1);
        char suffix = !hex && lower.length() > 1 && "bslfd".indexOf(last) >= 0 ? last : NOTHING;
        String digits = (suffix == NOTHING ? lower : lower.substring(0, lower.length() - 1)).replace("_", "");
        try {
            Object number = suffix == 'f' || suffix == 'd' ? null : whole(digits, suffix);
            return number == null ? fraction(digits, suffix, word) : number;
        } catch (NumberFormatException | ArithmeticException e) {
            return word;
        }
    }

    private static boolean isSigned(String number) {
        return number.charAt(0) == '+' || number.charAt(0) == '-';
    }

    /** The base that a prefix such as 0x stands for. */
    private static int radix(String number) {
        int prefix = isSigned(number) ? 1 : 0;
        if (number.length() < prefix + 3 || number.charAt(prefix) != '0') {
            return 10;
        }
        return switch (number.charAt(prefix + 1)) {
            case 'x' -> 16;
            case 'b' -> 2;
            default -> 10;
        };
    }

    private static Object whole(String digits, char suffix) {
        int radix = radix(digits);
        if (radix == 10 && (digits.indexOf('.') >= 0 || digits.indexOf('e') >= 0)) {
            return null;
        }
        int prefix = isSigned(digits) ? 1 : 0;
        BigInteger number = new BigInteger(
                radix == 10 ? digits : digits.substring(0, prefix) + digits.substring(prefix + 2), radix);
        return switch (suffix) {
            case 'b' -> number.byteValueExact();
            case 's' -> number.shortValueExact();
            case 'l' -> number.longValueExact();
            default -> number.intValueExact();
        };
    }

    private static Object fraction(String digits, char suffix, String word) {
        if (suffix != NOTHING && suffix != 'f' && suffix != 'd' || digits.chars().anyMatch(c -> "xnip".indexOf(c) >= 0)) {
            return word;
        }
        if (suffix == 'f') {
            float number = Float.parseFloat(digits);
            return Float.isInfinite(number) ? word : number;
        }
        double number = Double.parseDouble(digits);
        return Double.isInfinite(number) ? word : number;
    }
}
