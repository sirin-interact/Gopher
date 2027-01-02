// A subset of YAML: a reader that keeps the comments, typed getters with
// defaults, a migration of older files and a writer for both formats.
import java.util.ArrayList;
import java.util.Collections;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Optional;
import java.util.OptionalDouble;
import java.util.OptionalInt;
import java.util.OptionalLong;
import java.util.TreeMap;

public class SrvConfig {

    static void s(String label, Object value) {
        System.out.println(label + ": " + value);
    }

    static void f(String label, double value) {
        System.out.println(label + ": " + String.format(Locale.ROOT, "%.4f", value));
    }

    // --------------------------------------------------------------- values

    sealed interface SrvConfigValue {
    }

    record SrvConfigScalar(String text) implements SrvConfigValue {
        boolean isQuoted() {
            return text.length() > 1 && (text.charAt(0) == '"' || text.charAt(0) == '\'');
        }

        String unquoted() {
            if (!isQuoted()) {
                return text;
            }
            char quote = text.charAt(0);
            String body = text.substring(1, text.length() - 1);
            if (quote == '"') {
                return body.replace("\\n", "\n").replace("\\\"", "\"").replace("\\\\", "\\");
            }
            return body.replace("''", "'");
        }
    }

    record SrvConfigList(List<SrvConfigValue> items, List<String> comments) implements SrvConfigValue {
    }

    /** A map keeps the order of its keys and the comment that was written above each one. */
    record SrvConfigMap(Map<String, Entry> entries, List<String> comments) implements SrvConfigValue {

        record Entry(SrvConfigValue value, List<String> comments) {
        }

        static SrvConfigMap of(List<String> keys, List<SrvConfigValue> values, List<String> comments) {
            Map<String, Entry> map = new TreeMap<>();
            for (int i = 0; i < keys.size(); i++) {
                map.put(keys.get(i), new Entry(values.get(i),
                        i < comments.size() ? List.of(comments.get(i)) : List.of()));
            }
            return new SrvConfigMap(map, comments);
        }

        List<String> keys() {
            return new ArrayList<>(entries.keySet());
        }

        SrvConfigValue get(String key) {
            Entry e = entries.get(key);
            return e == null ? null : e.value();
        }

        List<String> comments(String key) {
            Entry e = entries.get(key);
            return e == null ? List.of() : e.comments();
        }

        int size() {
            return entries.size();
        }
    }

    static class SrvConfigError extends Exception {
        SrvConfigError(String at, String message) {
            super(at + ": " + message);
        }
    }

    // -------------------------------------------------------------- reading

    static final class SrvConfigReader {
        final List<String> lines;
        int index;

        SrvConfigReader(String text) {
            this.lines = splitLines(text);
        }

        static List<String> splitLines(String text) {
            List<String> out = new ArrayList<>();
            int start = 0;
            for (int i = 0; i < text.length(); i++) {
                if (text.charAt(i) == '\n') {
                    out.add(text.substring(start, i));
                    start = i + 1;
                }
            }
            out.add(text.substring(start));
            return out;
        }

        SrvConfigMap readDocument() throws SrvConfigError {
            List<String> pending = new ArrayList<>();
            List<String> keys = new ArrayList<>();
            List<SrvConfigValue> values = new ArrayList<>();
            while (index < lines.size()) {
                String raw = lines.get(index);
                String line = stripComment(raw);
                index++;
                if (line.isBlank()) {
                    continue;
                }
                String trimmed = line.stripLeading();
                if (trimmed.startsWith("#")) {
                    pending.add(trimmed.substring(1).stripLeading());
                    continue;
                }
                int colon = findColon(trimmed);
                if (colon < 0) {
                    throw new SrvConfigError("line " + index, "expected key: value but found " + trimmed);
                }
                String key = trimmed.substring(0, colon).strip();
                String rest = trimmed.substring(colon + 1).strip();
                if (key.isEmpty()) {
                    throw new SrvConfigError("line " + index, "empty key");
                }
                keys.add(key);
                values.add(readValue(rest, indentOf(line), pending));
                pending = new ArrayList<>();
            }
            return SrvConfigMap.of(keys, values, List.of());
        }

        private SrvConfigValue readValue(String rest, int indent, List<String> pending) throws SrvConfigError {
            if (rest.isEmpty()) {
                return readBlock(indent + 1, pending);
            }
            if (rest.startsWith("[") || rest.startsWith("{")) {
                return readInline(rest);
            }
            return new SrvConfigScalar(rest);
        }

        private SrvConfigValue readBlock(int indent, List<String> pending) throws SrvConfigError {
            List<String> comments = new ArrayList<>(pending);
            List<String> keys = new ArrayList<>();
            List<SrvConfigValue> values = new ArrayList<>();
            List<SrvConfigScalar> items = new ArrayList<>();
            boolean list = false;
            while (index < lines.size()) {
                String raw = lines.get(index);
                String line = stripComment(raw);
                index++;
                if (line.isBlank()) {
                    continue;
                }
                if (indentOf(line) < indent) {
                    break;
                }
                String trimmed = line.stripLeading();
                if (trimmed.startsWith("#")) {
                    continue;
                }
                if (trimmed.startsWith("- ") || trimmed.equals("-")) {
                    list = true;
                    String rest = trimmed.equals("-") ? "" : trimmed.substring(2).strip();
                    if (rest.isEmpty()) {
                        throw new SrvConfigError("line " + index, "nested list entries are not supported");
                    }
                    items.add(new SrvConfigScalar(rest));
                    continue;
                }
                list = false;
                int colon = findColon(trimmed);
                if (colon < 0) {
                    throw new SrvConfigError("line " + index, "expected key: value but found " + trimmed);
                }
                keys.add(trimmed.substring(0, colon).strip());
                values.add(readValue(trimmed.substring(colon + 1).strip(), indentOf(line), List.of()));
            }
            if (list) {
                return new SrvConfigList(new ArrayList<>(items), comments);
            }
            return SrvConfigMap.of(keys, values, comments);
        }

        private SrvConfigValue readInline(String text) throws SrvConfigError {
            List<String> parts = splitTopLevel(text);
            if (parts.isEmpty()) {
                throw new SrvConfigError("line " + index, "empty inline collection");
            }
            List<SrvConfigValue> out = new ArrayList<>();
            for (String part : parts) {
                out.add(new SrvConfigScalar(part.strip()));
            }
            return new SrvConfigList(out, List.of());
        }

        static List<String> splitTopLevel(String text) {
            List<String> out = new ArrayList<>();
            int depth = 0;
            char quote = 0;
            int start = 0;
            for (int i = 0; i < text.length(); i++) {
                char c = text.charAt(i);
                if (quote != 0) {
                    if (c == quote) {
                        quote = 0;
                    }
                    continue;
                }
                if (c == '"' || c == '\'') {
                    quote = c;
                } else if (c == '[' || c == '{') {
                    depth++;
                } else if (c == ']' || c == '}') {
                    depth--;
                } else if (c == ',' && depth == 0) {
                    out.add(text.substring(start, i));
                    start = i + 1;
                }
            }
            if (quote != 0) {
                out.add(text.substring(start) + " (unterminated)");
                return out;
            }
            out.add(text.substring(start));
            return out;
        }
    }

    static int indentOf(String line) {
        int n = 0;
        while (n < line.length() && line.charAt(n) == ' ') {
            n++;
        }
        return n;
    }

    // A comment character inside a quoted value is part of the value.
    static String stripComment(String line) {
        char quote = 0;
        for (int i = 0; i < line.length(); i++) {
            char c = line.charAt(i);
            if (quote != 0) {
                if (c == quote) {
                    quote = 0;
                }
                continue;
            }
            if (c == '"' || c == '\'') {
                quote = c;
                continue;
            }
            if (c == '#' && (i == 0 || line.charAt(i - 1) == ' ' || line.charAt(i - 1) == '\t')) {
                return line.substring(0, i);
            }
        }
        return line;
    }

    static int findColon(String line) {
        char quote = 0;
        for (int i = 0; i < line.length(); i++) {
            char c = line.charAt(i);
            if (quote != 0) {
                if (c == quote) {
                    quote = 0;
                }
                continue;
            }
            if (c == '"' || c == '\'') {
                quote = c;
                continue;
            }
            if (c == ':') {
                return i;
            }
        }
        return -1;
    }

    // ------------------------------------------------------- typed getters

    static final class SrvConfigView {
        final SrvConfigMap root;

        SrvConfigView(SrvConfigMap root) {
            this.root = root;
        }

        Optional<SrvConfigMap> section(String key) {
            return Optional.ofNullable(root.get(key)).filter(v -> v instanceof SrvConfigMap)
                    .map(v -> (SrvConfigMap) v);
        }

        String getString(String key, String fallback) {
            return scalar(key).map(SrvConfigScalar::unquoted).orElse(fallback);
        }

        Optional<String> findString(String key) {
            return scalar(key).map(SrvConfigScalar::unquoted);
        }

        int getInt(String key, int fallback) {
            OptionalInt value = scalar(key).map(SrvConfigView::toInt).orElse(OptionalInt.empty());
            return value.isPresent() ? value.getAsInt() : fallback;
        }

        long getLong(String key, long fallback) {
            OptionalLong value = scalar(key).map(SrvConfigView::toLong).orElse(OptionalLong.empty());
            return value.isPresent() ? value.getAsLong() : fallback;
        }

        double getDouble(String key, double fallback) {
            OptionalDouble value = scalar(key).map(SrvConfigView::toDouble).orElse(OptionalDouble.empty());
            return value.isPresent() ? value.getAsDouble() : fallback;
        }

        boolean getBoolean(String key, boolean fallback) {
            Optional<String> text = findString(key);
            if (text.isEmpty()) {
                return fallback;
            }
            String value = text.get().toLowerCase(Locale.ROOT);
            switch (value) {
                case "true":
                case "yes":
                case "on":
                case "1":
                    return true;
                case "false":
                case "no":
                case "off":
                case "0":
                    return false;
                default:
                    return fallback;
            }
        }

        List<String> getStringList(String key) {
            SrvConfigValue value = root.get(key);
            if (value instanceof SrvConfigList list) {
                List<String> out = new ArrayList<>();
                for (SrvConfigValue item : list.items()) {
                    if (item instanceof SrvConfigScalar scalar) {
                        out.add(scalar.unquoted());
                    }
                }
                return out;
            }
            if (value instanceof SrvConfigScalar scalar) {
                return List.of(scalar.unquoted());
            }
            return List.of();
        }

        Optional<SrvConfigScalar> scalar(String key) {
            return Optional.ofNullable(root.get(key)).filter(v -> v instanceof SrvConfigScalar)
                    .map(v -> (SrvConfigScalar) v);
        }

        static OptionalInt toInt(SrvConfigScalar scalar) {
            try {
                String text = scalar.unquoted();
                return OptionalInt.of(Integer.parseInt(text));
            } catch (NumberFormatException e) {
                return OptionalInt.empty();
            }
        }

        static OptionalLong toLong(SrvConfigScalar scalar) {
            try {
                String text = scalar.unquoted();
                return OptionalLong.of(Long.parseLong(text));
            } catch (NumberFormatException e) {
                return OptionalLong.empty();
            }
        }

        static OptionalDouble toDouble(SrvConfigScalar scalar) {
            try {
                String text = scalar.unquoted();
                return OptionalDouble.of(Double.parseDouble(text));
            } catch (NumberFormatException e) {
                return OptionalDouble.empty();
            }
        }
    }

    // ------------------------------------------------------------- migration

    /** An old configuration used different key names; the migration renames them. */
    static SrvConfigMap migrate(SrvConfigMap old) {
        Map<String, SrvConfigValue> out = new TreeMap<>();
        for (String key : old.keys()) {
            SrvConfigValue value = old.get(key);
            switch (key) {
                case "max-players":
                    out.put("limits.maxPlayers", value);
                    break;
                case "spawn-protection":
                    out.put("world.spawnProtection", value);
                    break;
                case "motd":
                    out.put("motd.text", value);
                    break;
                case "broadcast":
                    out.put("motd.broadcast", value);
                    break;
                case "whitelist":
                    out.put("access.whitelist", value);
                    break;
                default:
                    out.put(key, value);
                    break;
            }
        }
        Map<String, SrvConfigMap.Entry> entries = new TreeMap<>();
        for (Map.Entry<String, SrvConfigValue> e : out.entrySet()) {
            entries.put(e.getKey(), new SrvConfigMap.Entry(e.getValue(), List.of("migrated")));
        }
        return new SrvConfigMap(entries, List.of("produced by the migration"));
    }

    // --------------------------------------------------------------- writing

    static String writeYaml(SrvConfigMap map) {
        StringBuilder out = new StringBuilder();
        writeYaml(map, "", out);
        return out.toString();
    }

    static void writeYaml(SrvConfigMap map, String prefix, StringBuilder out) {
        for (String c : map.comments()) {
            out.append(prefix).append("# ").append(c).append("\n");
        }
        for (String key : map.keys()) {
            for (String c : map.comments(key)) {
                out.append(prefix).append("# ").append(c).append("\n");
            }
            SrvConfigValue value = map.get(key);
            if (value instanceof SrvConfigScalar scalar) {
                out.append(prefix).append(key).append(": ").append(scalar.text()).append("\n");
            } else if (value instanceof SrvConfigList list) {
                out.append(prefix).append(key).append(":").append("\n");
                for (SrvConfigValue item : list.items()) {
                    out.append(prefix).append("  - ")
                            .append(item instanceof SrvConfigScalar sc ? sc.text() : "null").append("\n");
                }
            } else if (value instanceof SrvConfigMap nested) {
                out.append(prefix).append(key).append(":").append("\n");
                writeYaml(nested, prefix + "  ", out);
            } else {
                out.append(prefix).append(key).append(": null").append("\n");
            }
        }
    }

    static final String SrvConfigSample = String.join("\n",
            "# server configuration",
            "# written by hand",
            "name: \"Survival World\"    # the name",
            "motd: 'a server'",
            "max-players: 20",
            "spawn-protection: 16",
            "broadcast: true",
            "whitelist: [alice, bob]",
            "ratio: 0.75",
            "empty:",
            "  nested:",
            "    deep: yes",
            "    level: 3",
            "    # a comment inside",
            "    flag: off",
            "quoted: \"a: b # c\"",
            "escaped: \"line\\nbreak\"",
            "single: 'it''s here'",
            "negative: -17",
            "huge: 9223372036854775807",
            "overflow: 99999999999999999999",
            "");

    static SrvConfigView view() {
        try {
            SrvConfigReader reader = new SrvConfigReader(SrvConfigSample);
            return new SrvConfigView(reader.readDocument());
        } catch (SrvConfigError e) {
            throw new IllegalStateException(e.toString());
        }
    }

    static void parsing() {
        SrvConfigView v = view();
        s("parse.keys", v.root.keys());
        s("parse.size", v.root.size());
        s("parse.name", v.findString("name"));
        s("parse.motd", v.findString("motd"));
        s("parse.quoted", v.findString("quoted"));
        s("parse.escaped", v.findString("escaped"));
        s("parse.single", v.findString("single"));
        s("parse.whitelist", v.getStringList("whitelist"));
        s("parse.missingList", v.getStringList("nope"));
        s("parse.scalarList", v.getStringList("name"));
        s("parse.nestedKeys", v.section("nested").map(SrvConfigMap::keys));
        s("parse.nestedMissing", v.section("missing").isPresent());
        s("parse.scalarSection", v.section("name").isPresent());
        s("parse.emptyValue", String.valueOf(v.root.get("empty")));
        s("parse.commentsOfName", v.root.comments("name"));
        s("parse.commentsOfBroadcast", v.root.comments("broadcast"));
    }

    static void typedGetters() {
        SrvConfigView v = view();
        s("get.maxPlayers", v.getInt("max-players", 10));
        s("get.maxPlayersMissing", v.getInt("absent", 10));
        s("get.maxPlayersBad", v.getInt("quoted", 10));
        s("get.huge", v.getLong("huge", 0L));
        s("get.overflowLong", v.getLong("overflow", -1L));
        s("get.overflowInt", v.getInt("overflow", -1));
        s("get.negative", v.getInt("negative", 0));
        s("get.ratio", v.getDouble("ratio", 1.0));
        s("get.ratioBad", v.getDouble("name", 1.0));
        s("get.broadcastOn", v.getBoolean("broadcast", false));
        s("get.whitelistOn", v.getBoolean("whitelist", false));
        s("get.broadcastMissing", v.getBoolean("absent", true));
        s("get.nestedDeep", v.section("nested").map(n -> {
            SrvConfigView inner = new SrvConfigView(n);
            return inner.getString("deep", "?") + "/" + inner.getInt("level", -1) + "/"
                    + inner.getBoolean("flag", true);
        }).orElse("(none)"));
        s("get.intRange", v.getInt("huge", 0));
        s("get.doubleRange", v.getDouble("overflow", 0.0));
        s("get.longRange", v.getLong("max-players", 0L));
        f("get.ratioFormatted", v.getDouble("ratio", 0.0));
        f("get.zero", -0.0);
        s("get.nanDefault", v.getDouble("name", Double.NaN));
    }

    static void migration() {
        SrvConfigView v = view();
        SrvConfigMap old = v.root;
        SrvConfigMap migrated = migrate(old);
        s("migrate.keys", migrated.keys());
        s("migrate.maxPlayers", new SrvConfigView(migrated).getInt("limits.maxPlayers", -1));
        s("migrate.keysAfter", new SrvConfigView(migrated).root.keys());
        s("migrate.comments", migrated.comments("limits.maxPlayers"));
        s("migrate.docComments", migrated.comments());
        SrvConfigView moved = new SrvConfigView(migrated);
        s("migrate.section", moved.section("limits").map(SrvConfigMap::keys));
        s("migrate.idempotent", migrate(migrated).keys());
        s("migrate.motdText", moved.getString("motd.text", "(none)"));
        s("migrate.motdBroadcast", moved.getBoolean("motd.broadcast", false));
    }

    static void yamlWriting() {
        SrvConfigView v = view();
        String text = writeYaml(v.root);
        s("yaml.lines", SrvConfigReader.splitLines(text).size());
        s("yaml.text", text.replace("\n", "|"));
        try {
            SrvConfigMap again = new SrvConfigReader(text).readDocument();
            s("yaml.roundTripKeys", again.keys());
            s("yaml.roundTripMax", new SrvConfigView(again).getInt("max-players", -1));
            s("yaml.roundTripNested", new SrvConfigView(again).section("empty")
                    .map(n -> new SrvConfigView(n).section("nested").isPresent()).orElse(false));
            s("yaml.roundTripComments", again.comments("name"));
        } catch (SrvConfigError e) {
            s("yaml.roundTrip", e.toString());
        }
    }

    static void jsonWriting() {
        SrvConfigView v = view();
        String json = writeJson(v.root);
        s("json.text", json);
        s("json.length", json.length());
        s("json.quotedKey", writeJson(SrvConfigMap.of(List.of("a\"b"),
                List.of(new SrvConfigScalar("x\\y\nz")), List.of())));
        s("json.empty", writeJson(new SrvConfigMap(Map.of(), List.of())));
        s("json.list", writeJson(SrvConfigMap.of(List.of("l"),
                List.of(new SrvConfigList(List.of(new SrvConfigScalar("1"), new SrvConfigScalar("\"2\"")),
                        List.of())), List.of())));
    }

    static void failures() {
        report("fail.nocolon", "just a line");
        report("fail.tabIndent", "\tkey: 1");
        report("fail.deepList", "list:\n  - a\n    - b");
        report("fail.empty", "");
        report("fail.onlyComments", "# one\n# two");
        report("fail.emptyKey", ": value");
        report("fail.trailingColon", "key:");
        report("fail.badInline", "list: [a, b");
        report("fail.inlineQuote", "list: [\"a, b\"]");
        report("fail.commentOnlyHash", "#");
        report("fail.crlf", "a: 1\r\nb: 2\r\n");
        report("fail.noNewline", "a: 1");
    }

    static void report(String label, String text) {
        try {
            SrvConfigMap map = new SrvConfigReader(text).readDocument();
            s(label, new SrvConfigView(map).root.keys());
        } catch (SrvConfigError e) {
            s(label, e.toString());
        }
    }

    static void scannerChecks() {
        s("scan.stripHash", stripComment("a: b # c"));
        s("scan.hashInQuotes", stripComment("a: \"b # c\""));
        s("scan.hashNoSpace", stripComment("a: b#c"));
        s("scan.colonInQuotes", String.valueOf(findColon("\"a: b\": c")));
        s("scan.colonNone", String.valueOf(findColon("nope")));
        s("scan.indent", indentOf("    x"));
        s("scan.splitTop", SrvConfigReader.splitTopLevel("[a, [b, c], \"d, e\"]"));
        s("scan.splitEmpty", SrvConfigReader.splitTopLevel("").size());
        s("scan.lines", SrvConfigReader.splitLines("a\nb\n").size());
        s("scan.linesEmpty", SrvConfigReader.splitLines("").size());
    }

    static String deepText(int levels) {
        StringBuilder out = new StringBuilder();
        for (int i = 0; i < levels; i++) {
            out.append("  ".repeat(i)).append("level").append(i).append(":\n");
        }
        out.append("  ".repeat(levels)).append("leaf: 1\n");
        return out.toString();
    }

    static int depthOf(SrvConfigValue value) {
        if (value instanceof SrvConfigMap map) {
            int best = 0;
            for (String key : map.keys()) {
                best = Math.max(best, depthOf(map.get(key)));
            }
            return best + 1;
        }
        return 0;
    }

    static void deepNesting() {
        try {
            SrvConfigMap map = new SrvConfigReader(deepText(8)).readDocument();
            s("deep.depth", depthOf(map));
            s("deep.keys", map.keys());
            s("deep.firstChild", String.valueOf(map.get("level0")));
            s("deep.writeLines", writeYaml(map).split("\n", -1).length);
            s("deep.json", writeJson(map).length());
            SrvConfigMap again = new SrvConfigReader(writeYaml(map)).readDocument();
            s("deep.roundTripDepth", depthOf(again));
            s("deep.roundTripJson", writeJson(again).length());
        } catch (SrvConfigError e) {
            s("deep.error", e.toString());
        }
    }

    static void edgeValues() {
        String text = String.join("\n",
                "zero: 0",
                "zeroPad: 007",
                "plus: +5",
                "hexish: 0x10",
                "sci: 1.5e2",
                "negZero: -0.0",
                "inf: Infinity",
                "nan: NaN",
                "empty: ",
                "emptyList: []",
                "unicode: \"héllo\"",
                "tabs: \"a\tb\"",
                "long: " + "x".repeat(200),
                "");
        try {
            SrvConfigView v = new SrvConfigView(new SrvConfigReader(text).readDocument());
            s("edge.zero", v.getInt("zero", -1));
            s("edge.zeroPad", v.getInt("zeroPad", -1));
            s("edge.plus", v.getInt("plus", -1));
            s("edge.hexish", v.getInt("hexish", -1));
            s("edge.sci", v.getDouble("sci", -1.0));
            s("edge.negZero", v.getDouble("negZero", 1.0));
            s("edge.negZeroString", String.valueOf(v.findString("negZero")));
            s("edge.inf", v.getDouble("inf", -1.0));
            s("edge.nan", v.getDouble("nan", -1.0));
            s("edge.empty", v.findString("empty"));
            s("edge.emptyList", v.getStringList("emptyList"));
            s("edge.unicode", v.findString("unicode"));
            s("edge.tabs", v.findString("tabs"));
            s("edge.longLength", v.getString("long", "?").length());
            s("edge.json", writeJson(v.root));
        } catch (SrvConfigError e) {
            s("edge.error", e.toString());
        }
    }

    static void repeatedKeys() {
        try {
            SrvConfigMap map = new SrvConfigReader("a: 1\na: 2\nb: 3").readDocument();
            s("dup.keys", map.keys());
            s("dup.value", String.valueOf(map.get("a")));
            s("dup.size", map.size());
            SrvConfigMap empty = new SrvConfigMap(Map.of(), List.of());
            s("dup.emptyJson", writeJson(empty));
            s("dup.emptyYaml", writeYaml(empty).replace("\n", "|"));
            s("dup.emptyDepth", depthOf(empty));
        } catch (SrvConfigError e) {
            s("dup.error", e.toString());
        }
    }

    public static void main(String[] args) {
        parsing();
        typedGetters();
        migration();
        yamlWriting();
        jsonWriting();
        failures();
        scannerChecks();
        deepNesting();
        edgeValues();
        repeatedKeys();
    }

    static String writeJson(SrvConfigMap map) {
        StringBuilder out = new StringBuilder();
        writeJsonObject(map, out);
        return out.toString();
    }

    static void writeJsonObject(SrvConfigMap map, StringBuilder out) {
        out.append("{");
        boolean first = true;
        for (String key : map.keys()) {
            if (!first) {
                out.append(",");
            }
            first = false;
            out.append(jsonString(key)).append(":");
            writeJsonValue(map.get(key), out);
        }
        out.append("}");
    }

    static void writeJsonValue(SrvConfigValue value, StringBuilder out) {
        if (value instanceof SrvConfigScalar scalar) {
            out.append(jsonString(scalar.unquoted()));
        } else if (value instanceof SrvConfigList list) {
            out.append("[");
            for (int i = 0; i < list.items().size(); i++) {
                if (i > 0) {
                    out.append(",");
                }
                writeJsonValue(list.items().get(i), out);
            }
            out.append("]");
        } else if (value instanceof SrvConfigMap nested) {
            writeJsonObject(nested, out);
        } else {
            out.append("null");
        }
    }

    static String jsonString(String text) {
        StringBuilder out = new StringBuilder("\"");
        for (int i = 0; i < text.length(); i++) {
            char c = text.charAt(i);
            switch (c) {
                case '"':
                    out.append("\\\"");
                    break;
                case '\\':
                    out.append("\\\\");
                    break;
                case '\n':
                    out.append("\\n");
                    break;
                case '\t':
                    out.append("\\t");
                    break;
                case '\r':
                    out.append("\\r");
                    break;
                default:
                    if (c < 0x20) {
                        out.append(String.format(Locale.ROOT, "\\u%04x", (int) c));
                    } else {
                        out.append(c);
                    }
                    break;
            }
        }
        return out.append("\"").toString();
    }
}