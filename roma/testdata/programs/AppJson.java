// JSON parser and printer with escapes, error positions and round trips.
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;

public class AppJson {

    static final int MAX_DEPTH = 64;

    static void s(String label, Object value) {
        System.out.println(label + ": " + value);
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    // Escapes newlines so that a multi line document stays one output line.
    static void line(String label, String text) {
        System.out.println(label + ": " + text.replace("\n", "\\n").replace("\t", "\\t"));
    }

    public static void main(String[] args) {
        parseScalars();
        parseContainers();
        parseNumbers();
        parseErrors();
        printing();
        roundTrips();
    }

    // ------------------------------------------------------------------ values

    sealed interface AppJsonValue permits AppJsonNull, AppJsonBool, AppJsonNumber,
            AppJsonString, AppJsonArray, AppJsonObject {}

    record AppJsonNull() implements AppJsonValue {}
    record AppJsonBool(boolean value) implements AppJsonValue {}
    record AppJsonNumber(String text, double value) implements AppJsonValue {}
    record AppJsonString(String value) implements AppJsonValue {}
    record AppJsonArray(List<AppJsonValue> items) implements AppJsonValue {}
    record AppJsonObject(Map<String, AppJsonValue> fields) implements AppJsonValue {}

    static final AppJsonNull NULL = new AppJsonNull();

    static AppJsonArray array(AppJsonValue... items) {
        return new AppJsonArray(new ArrayList<>(List.of(items)));
    }

    static AppJsonObject object() {
        return new AppJsonObject(new LinkedHashMap<String, AppJsonValue>());
    }

    static AppJsonObject put(AppJsonObject o, String key, AppJsonValue v) {
        o.fields().put(key, v);
        return o;
    }

    static AppJsonNumber number(String text) {
        return new AppJsonNumber(text, Double.parseDouble(text));
    }

    // ------------------------------------------------------------------ parser

    static final class AppJsonException extends Exception {
        AppJsonException(String message) {
            super(message);
        }
    }

    static final class AppJsonParser {
        private final String src;
        private int pos;

        AppJsonParser(String src) {
            this.src = src;
        }

        AppJsonValue parse() throws AppJsonException {
            AppJsonValue v = value(0);
            skipWs();
            if (pos != src.length()) {
                throw error(pos, "expected end of input");
            }
            return v;
        }

        private AppJsonException error(int at, String msg) {
            int line = 1;
            int col = 1;
            for (int i = 0; i < at && i < src.length(); i++) {
                if (src.charAt(i) == '\n') {
                    line++;
                    col = 1;
                } else {
                    col++;
                }
            }
            return new AppJsonException(String.format(Locale.ROOT, "%s at line %d column %d", msg, line, col));
        }

        private void skipWs() {
            while (pos < src.length()) {
                char c = src.charAt(pos);
                if (c == ' ' || c == '\t' || c == '\r' || c == '\n') {
                    pos++;
                } else {
                    return;
                }
            }
        }

        private char peek() throws AppJsonException {
            if (pos >= src.length()) {
                throw error(pos, "expected a value");
            }
            return src.charAt(pos);
        }

        private void literal(String word) throws AppJsonException {
            if (!src.startsWith(word, pos)) {
                throw error(pos, "expected " + word);
            }
            pos += word.length();
        }

        private AppJsonValue value(int depth) throws AppJsonException {
            if (depth > MAX_DEPTH) {
                throw error(pos, "nesting too deep");
            }
            skipWs();
            char c = peek();
            switch (c) {
                case '{':
                    return objectValue(depth);
                case '[':
                    return arrayValue(depth);
                case '"':
                    return new AppJsonString(string());
                case 't':
                    literal("true");
                    return new AppJsonBool(true);
                case 'f':
                    literal("false");
                    return new AppJsonBool(false);
                case 'n':
                    literal("null");
                    return NULL;
                default:
                    if (c == '-' || (c >= '0' && c <= '9')) {
                        return number();
                    }
                    throw error(pos, "expected a value");
            }
        }

        private AppJsonValue objectValue(int depth) throws AppJsonException {
            pos++; // '{'
            AppJsonObject result = AppJson.object();
            skipWs();
            if (peek() == '}') {
                pos++;
                return result;
            }
            while (true) {
                skipWs();
                if (peek() != '"') {
                    throw error(pos, "expected a field name");
                }
                String key = string();
                skipWs();
                if (peek() != ':') {
                    throw error(pos, "expected ':'");
                }
                pos++;
                result.fields().put(key, value(depth + 1));
                skipWs();
                char c = peek();
                if (c == ',') {
                    pos++;
                    continue;
                }
                if (c == '}') {
                    pos++;
                    return result;
                }
                throw error(pos, "expected ',' or '}'");
            }
        }

        private AppJsonValue arrayValue(int depth) throws AppJsonException {
            pos++; // '['
            List<AppJsonValue> items = new ArrayList<>();
            skipWs();
            if (peek() == ']') {
                pos++;
                return new AppJsonArray(items);
            }
            while (true) {
                items.add(value(depth + 1));
                skipWs();
                char c = peek();
                if (c == ',') {
                    pos++;
                    continue;
                }
                if (c == ']') {
                    pos++;
                    return new AppJsonArray(items);
                }
                throw error(pos, "expected ',' or ']'");
            }
        }

        private String string() throws AppJsonException {
            pos++; // '"'
            StringBuilder sb = new StringBuilder();
            while (true) {
                if (pos >= src.length()) {
                    throw error(pos, "unterminated string");
                }
                char c = src.charAt(pos++);
                if (c == '"') {
                    return sb.toString();
                }
                if (c == '\\') {
                    sb.append(escape());
                } else if (c < 0x20) {
                    pos--;
                    throw error(pos, "unescaped control character");
                } else {
                    sb.append(c);
                }
            }
        }

        private char escape() throws AppJsonException {
            if (pos >= src.length()) {
                throw error(pos, "unterminated escape");
            }
            char c = src.charAt(pos++);
            switch (c) {
                case '"':
                case '\\':
                case '/':
                    return c;
                case 'b':
                    return '\b';
                case 'f':
                    return '\f';
                case 'n':
                    return '\n';
                case 'r':
                    return '\r';
                case 't':
                    return '\t';
                case 'u':
                    return unicode();
                default:
                    pos--;
                    throw error(pos, "bad escape '\\" + c + "'");
            }
        }

        private char unicode() throws AppJsonException {
            if (pos + 4 > src.length()) {
                throw error(pos, "bad unicode escape");
            }
            int v = 0;
            for (int i = 0; i < 4; i++) {
                int d = Character.digit(src.charAt(pos + i), 16);
                if (d < 0) {
                    throw error(pos, "bad unicode escape");
                }
                v = v * 16 + d;
            }
            pos += 4;
            return (char) v;
        }

        private AppJsonValue number() throws AppJsonException {
            int start = pos;
            if (pos < src.length() && src.charAt(pos) == '-') {
                pos++;
            }
            if (pos >= src.length() || !isDigit(src.charAt(pos))) {
                throw error(pos, "expected a digit");
            }
            if (src.charAt(pos) == '0') {
                pos++;
                if (pos < src.length() && isDigit(src.charAt(pos))) {
                    throw error(pos, "unexpected digit after leading zero");
                }
            } else {
                while (pos < src.length() && isDigit(src.charAt(pos))) {
                    pos++;
                }
            }
            if (pos < src.length() && src.charAt(pos) == '.') {
                pos++;
                if (pos >= src.length() || !isDigit(src.charAt(pos))) {
                    throw error(pos, "expected a digit after '.'");
                }
                while (pos < src.length() && isDigit(src.charAt(pos))) {
                    pos++;
                }
            }
            if (pos < src.length() && (src.charAt(pos) == 'e' || src.charAt(pos) == 'E')) {
                pos++;
                if (pos < src.length() && (src.charAt(pos) == '+' || src.charAt(pos) == '-')) {
                    pos++;
                }
                if (pos >= src.length() || !isDigit(src.charAt(pos))) {
                    throw error(pos, "expected a digit in the exponent");
                }
                while (pos < src.length() && isDigit(src.charAt(pos))) {
                    pos++;
                }
            }
            String text = src.substring(start, pos);
            return new AppJsonNumber(text, Double.parseDouble(text));
        }

        private static boolean isDigit(char c) {
            return c >= '0' && c <= '9';
        }
    }

    static AppJsonValue parse(String src) throws AppJsonException {
        return new AppJsonParser(src).parse();
    }

    // ---------------------------------------------------------------- printer

    static String print(AppJsonValue v) {
        StringBuilder sb = new StringBuilder();
        write(sb, v, 0);
        return sb.toString();
    }

    static String printCompact(AppJsonValue v) {
        StringBuilder sb = new StringBuilder();
        writeCompact(sb, v);
        return sb.toString();
    }

    private static void indent(StringBuilder sb, int depth) {
        sb.append('\n');
        for (int i = 0; i < depth; i++) {
            sb.append("  ");
        }
    }

    private static void write(StringBuilder sb, AppJsonValue v, int depth) {
        switch (v) {
            case AppJsonNull n -> sb.append("null");
            case AppJsonBool b -> sb.append(b.value() ? "true" : "false");
            case AppJsonNumber num -> sb.append(num.text());
            case AppJsonString str -> writeString(sb, str.value());
            case AppJsonArray arr -> {
                if (arr.items().isEmpty()) {
                    sb.append("[]");
                    break;
                }
                sb.append('[');
                List<AppJsonValue> items = arr.items();
                for (int i = 0; i < items.size(); i++) {
                    indent(sb, depth + 1);
                    write(sb, items.get(i), depth + 1);
                    if (i < items.size() - 1) {
                        sb.append(',');
                    }
                }
                indent(sb, depth);
                sb.append(']');
            }
            case AppJsonObject obj -> {
                if (obj.fields().isEmpty()) {
                    sb.append("{}");
                    break;
                }
                sb.append('{');
                List<Map.Entry<String, AppJsonValue>> entries = new ArrayList<>(obj.fields().entrySet());
                for (int i = 0; i < entries.size(); i++) {
                    Map.Entry<String, AppJsonValue> e = entries.get(i);
                    indent(sb, depth + 1);
                    writeString(sb, e.getKey());
                    sb.append(": ");
                    write(sb, e.getValue(), depth + 1);
                    if (i < entries.size() - 1) {
                        sb.append(',');
                    }
                }
                indent(sb, depth);
                sb.append('}');
            }
        }
    }

    private static void writeCompact(StringBuilder sb, AppJsonValue v) {
        switch (v) {
            case AppJsonNull n -> sb.append("null");
            case AppJsonBool b -> sb.append(b.value() ? "true" : "false");
            case AppJsonNumber num -> sb.append(num.text());
            case AppJsonString str -> writeString(sb, str.value());
            case AppJsonArray arr -> {
                sb.append('[');
                for (int i = 0; i < arr.items().size(); i++) {
                    if (i > 0) {
                        sb.append(',');
                    }
                    writeCompact(sb, arr.items().get(i));
                }
                sb.append(']');
            }
            case AppJsonObject obj -> {
                sb.append('{');
                boolean first = true;
                for (Map.Entry<String, AppJsonValue> e : obj.fields().entrySet()) {
                    if (!first) {
                        sb.append(',');
                    }
                    first = false;
                    writeString(sb, e.getKey());
                    sb.append(':');
                    writeCompact(sb, e.getValue());
                }
                sb.append('}');
            }
        }
    }

    static void writeString(StringBuilder sb, String text) {
        sb.append('"');
        for (int i = 0; i < text.length(); i++) {
            char c = text.charAt(i);
            switch (c) {
                case '"' -> sb.append("\\\"");
                case '\\' -> sb.append("\\\\");
                case '\b' -> sb.append("\\b");
                case '\f' -> sb.append("\\f");
                case '\n' -> sb.append("\\n");
                case '\r' -> sb.append("\\r");
                case '\t' -> sb.append("\\t");
                default -> {
                    if (c < 0x20) {
                        sb.append(String.format(Locale.ROOT, "\\u%04x", (int) c));
                    } else {
                        sb.append(c);
                    }
                }
            }
        }
        sb.append('"');
    }

    // ------------------------------------------------------------------- tests

    static void parseScalars() {
        String[] docs = { "true", "false", "null", "\"hi\"", "\"\\n\\t\\u00e9\"", "  42  ",
                "\"\\/A\\u0042\"", "\"emoji \\ud83d\\ude00\"", "0e0", "\"\"" };
        String[] labels = { "bool.true", "bool.false", "null", "str.plain", "str.escapes", "num.padded",
                "str.slash", "str.surrogates", "num.exp", "str.empty" };
        for (int i = 0; i < docs.length; i++) {
            try {
                AppJsonValue v = parse(docs[i]);
                String shown = switch (v) {
                    case AppJsonNull n -> "null";
                    case AppJsonBool b -> "bool " + b.value();
                    case AppJsonNumber num -> "num " + num.value();
                    case AppJsonString str -> "str " + str.value().replace("\n", "\\n").replace("\t", "\\t");
                    default -> v.toString();
                };
                s("parse." + labels[i], shown);
            } catch (AppJsonException e) {
                err("parse." + labels[i], e);
            }
        }
        AppJsonObject single = object();
        try {
            put(single, "empty", parse("{}"));
            put(single, "emptyArr", parse("[]"));
            s("parse.obj.empty", printCompact(single));
        } catch (AppJsonException e) {
            err("parse.obj.empty", e);
        }
    }

    static void parseContainers() {
        String doc = "{\n  \"name\": \"mix\",\n  \"tags\": [\"a\", \"b\"],\n"
                + "  \"child\": { \"on\": true, \"depth\": 2 },\n  \"missing\": null\n}";
        try {
            AppJsonObject o = (AppJsonObject) parse(doc);
            s("parse.obj.size", o.fields().size());
            s("parse.obj.name", ((AppJsonString) o.fields().get("name")).value());
            AppJsonArray tags = (AppJsonArray) o.fields().get("tags");
            s("parse.obj.tags.size", tags.items().size());
            s("parse.obj.tags[1]", ((AppJsonString) tags.items().get(1)).value());
            AppJsonObject child = (AppJsonObject) o.fields().get("child");
            s("parse.obj.child.on", ((AppJsonBool) child.fields().get("on")).value());
            s("parse.obj.missing.isNull", o.fields().get("missing") instanceof AppJsonNull);
            s("parse.obj.keyOrder", String.join(",", o.fields().keySet()));
        } catch (AppJsonException e) {
            err("parse.obj", e);
        }
        try {
            AppJsonArray nested = (AppJsonArray) parse("[[[]]]");
            s("parse.arr.nested", nested.items().size());
            AppJsonArray inner = (AppJsonArray) nested.items().get(0);
            AppJsonArray inner2 = (AppJsonArray) inner.items().get(0);
            s("parse.arr.nestedInnerEmpty", inner2.items().isEmpty());
        } catch (AppJsonException e) {
            err("parse.arr.nested", e);
        }
    }

    static void parseNumbers() {
        String[] texts = { "0", "-0", "-0.0", "0.5", "1e3", "-2.5E-3", "1e400", "-1e400",
                "123456789", "9223372036854775807", "9223372036854775808", "2.2250738585072014e-308" };
        for (String text : texts) {
            try {
                AppJsonNumber n = (AppJsonNumber) parse(text);
                double v = n.value();
                String shown = v + (v == 0.0 && Double.doubleToRawLongBits(v) < 0 ? " -zero" : "");
                s("parse.num[" + text + "]", shown + " text=" + n.text());
            } catch (AppJsonException e) {
                err("parse.num[" + text + "]", e);
            }
        }
    }

    static void parseErrors() {
        String[] bad = {
            "", "   ", "{", "{\"a\"}", "{\"a\":}", "{\"a\": 1,}", "[1 2]", "[1,2",
            "\"abc", "\"\\q\"", "\"a\tb\"", "01", "1.", "1e", "1e+", "-", "+1", "123abc",
            "tru", "{\"a\":1}{\"b\":2}", "[[[[[[]]]]]] ", "\"\\u00\"", "\"\\uXY12\"",
        };
        for (int i = 0; i < bad.length; i++) {
            try {
                AppJsonValue v = parse(bad[i]);
                s("bad[" + i + "]", "no error: " + printCompact(v));
            } catch (AppJsonException e) {
                s("bad[" + i + "]", "parse error: " + e.getMessage());
            }
        }
        StringBuilder deep = new StringBuilder();
        for (int i = 0; i < MAX_DEPTH + 6; i++) {
            deep.append('[');
        }
        for (int i = 0; i < MAX_DEPTH + 6; i++) {
            deep.append(']');
        }
        try {
            parse(deep.toString());
            s("bad.depth", "no error");
        } catch (AppJsonException e) {
            s("bad.depth", "parse error: " + e.getMessage());
        }
        String multiline = "{\n  \"a\": 1,\n  \"b\": ??\n}";
        try {
            parse(multiline);
            s("bad.multiline", "no error");
        } catch (AppJsonException e) {
            s("bad.multiline", "parse error: " + e.getMessage());
        }
    }

    static AppJsonValue sampleDocument() {
        AppJsonObject root = object();
        put(root, "schema", new AppJsonString("https://example.invalid/a"));
        put(root, "count", number("3"));
        put(root, "ratio", number("-0.0"));
        put(root, "big", number("1e400"));
        put(root, "odd", new AppJsonString("quote\" back\\ slash/ nl\n tab\t ctrl\u0001 \u00e9\u4e2d"));
        put(root, "flags", array(new AppJsonBool(true), new AppJsonBool(false)));
        put(root, "missing", NULL);
        put(root, "list", array(number("0"), number("-2.5E-3"), array(), object()));
        return root;
    }

    static void printing() {
        AppJsonValue v = sampleDocument();
        line("print.compact", printCompact(v));
        line("print.pretty", print(v));
        s("print.pretty.lines", print(v).split("\n", -1).length);
        s("print.null", printCompact(NULL));
        s("print.bool", printCompact(new AppJsonBool(true)));
        s("print.emptyArr", printCompact(array()));
        s("print.emptyObj", printCompact(object()));
        AppJsonString tricky = new AppJsonString("\b\f\r\u0000\u001f\u007f");
        s("print.ctrlEscapes", printCompact(tricky).replaceAll("\u0000|\u001f|\u007f", "?"));
        s("print.ctrlEscapesRaw", escapeCheck(printCompact(tricky)));
        // Repeated identical values must still get commas between them.
        try {
            AppJsonArray withNulls = (AppJsonArray) parse("[null,null,null]");
            String compact = printCompact(withNulls);
            s("print.dupArr", compact);
            s("print.dupArrRound", parse(compact).equals(withNulls));
            AppJsonObject withNullFields = object();
            put(withNullFields, "a", NULL);
            put(withNullFields, "b", NULL);
            String objCompact = printCompact(withNullFields);
            s("print.dupObj", objCompact);
            s("print.dupObjRound", parse(objCompact).equals(withNullFields));
            String pretty = print(withNullFields);
            s("print.dupObjPrettyLines", pretty.split("\n", -1).length);
        } catch (AppJsonException e) {
            err("print.dup", e);
        }
    }

    // Unicode escapes must be pure ASCII, so any raw control byte is a bug.
    static String escapeCheck(String printed) {
        boolean pureAscii = true;
        for (int i = 0; i < printed.length(); i++) {
            char c = printed.charAt(i);
            if (c < 0x20 || c == 0x7f) {
                pureAscii = false;
            }
        }
        return "ascii=" + pureAscii + " len=" + printed.length();
    }

    static void roundTrips() {
        String generated = printCompact(sampleDocument());
        s("roundtrip.gen.size", generated.length());
        try {
            AppJsonValue reparsed = parse(generated);
            s("roundtrip.gen.equals", reparsed.equals(sampleDocument()));
            s("roundtrip.gen.reprint", printCompact(reparsed).equals(generated));
            AppJsonObject o = (AppJsonObject) reparsed;
            s("roundtrip.gen.fieldCount", o.fields().size());
            s("roundtrip.gen.count", ((AppJsonNumber) o.fields().get("count")).value());
            s("roundtrip.gen.big", ((AppJsonNumber) o.fields().get("big")).value());
            AppJsonString odd = (AppJsonString) o.fields().get("odd");
            s("roundtrip.gen.oddCodepoints", odd.value().length());
            int tail1 = odd.value().charAt(odd.value().length() - 2);
            int tail2 = odd.value().charAt(odd.value().length() - 1);
            s("roundtrip.gen.oddEnds", String.format(Locale.ROOT, "%d %d", tail1, tail2));
        } catch (AppJsonException e) {
            err("roundtrip.gen", e);
        }
        String[] sources = {
            "{\"a\":[1,2,{\"b\":null}],\"c\":{}}",
            "[true,false,null,null,[]]",
            "\"\\u0041\\u0042\\n\"",
            "-0.0e0",
            "[[[[[[[[[[[[[[[[[[[[1]]]]]]]]]]]]]]]]]]]",
        };
        for (int i = 0; i < sources.length; i++) {
            try {
                AppJsonValue v = parse(sources[i]);
                String compact = printCompact(v);
                AppJsonValue again = parse(compact);
                String recompacted = printCompact(again);
                s("roundtrip.src[" + i + "]", v.equals(again) && recompacted.equals(compact)
                        ? "stable " + compact : "changed " + compact + " vs " + recompacted);
            } catch (AppJsonException e) {
                err("roundtrip.src[" + i + "]", e);
            }
        }
        // A document with the same fields in another order is not equal.
        try {
            AppJsonValue a = parse("{\"x\":1,\"y\":2}");
            AppJsonValue b = parse("{\"y\":2,\"x\":1}");
            s("roundtrip.orderMatters", a.equals(b) ? "equal" : "not equal");
            s("roundtrip.sameText", printCompact(a).equals("{\"x\":1,\"y\":2}"));
        } catch (AppJsonException e) {
            err("roundtrip.order", e);
        }
    }
}