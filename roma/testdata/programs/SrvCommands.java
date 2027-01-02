// A command tree with typed arguments: parsing with error positions,
// suggestions, permissions, aliases and paged help.
import java.util.ArrayList;
import java.util.Comparator;
import java.util.List;
import java.util.Locale;

public class SrvCommands {

    static void s(String label, Object value) {
        System.out.println(label + ": " + value);
    }

    static void f(String label, double value) {
        System.out.println(label + ": " + String.format(Locale.ROOT, "%.4f", value));
    }

    // ------------------------------------------------------------- arguments

    abstract static class SrvCommandsArg {
        final String name;

        SrvCommandsArg(String name) {
            this.name = name;
        }

        String name() {
            return name;
        }

        abstract String usage();

        abstract String literal();

        abstract boolean matches(String token);

        abstract Object parse(String token) throws SrvCommandsError;

        abstract List<String> suggest(String prefix);
    }

    static final class SrvCommandsInt extends SrvCommandsArg {
        final long min;
        final long max;
        final int radix;

        SrvCommandsInt(String name, long min, long max, int radix) {
            super(name);
            this.min = min;
            this.max = max;
            this.radix = radix;
        }

        String usage() {
            return "<" + name + ":" + min + ".." + max + ">";
        }

        String literal() {
            return "<" + name + ">";
        }

        boolean matches(String token) {
            return token.startsWith("-") || (!token.isEmpty() && Character.isDigit(token.charAt(0)));
        }

        Long parse(String token) throws SrvCommandsError {
            long value;
            try {
                value = Long.parseLong(token, radix);
            } catch (NumberFormatException e) {
                throw new SrvCommandsError("expected an integer but found " + token);
            }
            if (value < min || value > max) {
                throw new SrvCommandsError(name + " must be in " + min + ".." + max + " but was " + value);
            }
            return value;
        }

        List<String> suggest(String prefix) {
            long value = Long.MIN_VALUE;
            try {
                value = Long.parseLong(prefix, radix);
            } catch (NumberFormatException e) {
                return List.of();
            }
            List<String> out = new ArrayList<>();
            for (long c = -3; c <= 3; c++) {
                long next = addSaturating(value, c);
                if (next >= min && next <= max) {
                    out.add(Long.toString(next, radix));
                }
            }
            return out;
        }
    }

    // addSaturating exists so that the suggestion window cannot overflow at
    // the ends of the long range.
    static long addSaturating(long a, long b) {
        long sum = a + b;
        if ((a > 0) == (b > 0) && sum < 0) {
            return Long.MAX_VALUE;
        }
        if ((a > 0) != (b > 0) && sum > 0) {
            return Long.MIN_VALUE;
        }
        return sum;
    }

    static final class SrvCommandsDouble extends SrvCommandsArg {
        final double min;
        final double max;

        SrvCommandsDouble(String name, double min, double max) {
            super(name);
            this.min = min;
            this.max = max;
        }

        String usage() {
            return "<" + name + ">";
        }

        String literal() {
            return "<" + name + ">";
        }

        boolean matches(String token) {
            return token.startsWith("-") || token.startsWith(".") || isNumeric(token);
        }

        Double parse(String token) throws SrvCommandsError {
            double value;
            try {
                value = Double.parseDouble(token);
            } catch (NumberFormatException e) {
                throw new SrvCommandsError("expected a number but found " + token);
            }
            if (Double.isNaN(value)) {
                throw new SrvCommandsError(name + " must not be NaN");
            }
            if (value < min || value > max) {
                throw new SrvCommandsError(name + " must be in " + min + ".." + max + " but was " + value);
            }
            return value;
        }

        List<String> suggest(String prefix) {
            List<String> out = new ArrayList<>();
            for (double d : new double[] { min, 0.5, 1.0 }) {
                String text = String.format(Locale.ROOT, "%.1f", d);
                if (text.startsWith(prefix)) {
                    out.add(text);
                }
            }
            return out;
        }
    }

    static boolean isNumeric(String token) {
        for (int i = 0; i < token.length(); i++) {
            char c = token.charAt(i);
            if (!Character.isDigit(c) && c != '.' && c != '-' && c != '+' && c != 'e' && c != 'E') {
                return false;
            }
        }
        return !token.isEmpty();
    }

    static final class SrvCommandsString extends SrvCommandsArg {
        final int min;
        final int max;
        final boolean quoted;

        SrvCommandsString(String name, int min, int max, boolean quoted) {
            super(name);
            this.min = min;
            this.max = max;
            this.quoted = quoted;
        }

        String usage() {
            return (quoted ? "[" : "<") + name + (quoted ? "]" : ">");
        }

        String literal() {
            return usage();
        }

        boolean matches(String token) {
            return quoted && token.length() > 1 && token.charAt(0) == '"' && token.endsWith("\"");
        }

        String parse(String token) throws SrvCommandsError {
            String value = token;
            if (token.length() > 1 && token.charAt(0) == '"') {
                if (token.charAt(token.length() - 1) != '"') {
                    throw new SrvCommandsError("unterminated string " + token);
                }
                value = token.substring(1, token.length() - 1).replace("\"\"", "\"");
            }
            if (value.length() < min || value.length() > max) {
                throw new SrvCommandsError(name + " must have a length in " + min + ".." + max
                        + " but was " + value.length());
            }
            return value;
        }

        List<String> suggest(String prefix) {
            List<String> out = new ArrayList<>();
            for (String word : new String[] { "keep", "inventory", "keys" }) {
                if (word.startsWith(prefix)) {
                    out.add(quoted ? "\"" + word + "\"" : word);
                }
            }
            return out;
        }
    }

    static final class SrvCommandsPlayer extends SrvCommandsArg {
        final boolean allowSelectors;

        SrvCommandsPlayer(String name, boolean allowSelectors) {
            super(name);
            this.allowSelectors = allowSelectors;
        }

        String usage() {
            return "<" + name + ">";
        }

        String literal() {
            return usage();
        }

        boolean matches(String token) {
            return allowSelectors && token.startsWith("@");
        }

        String parse(String token) throws SrvCommandsError {
            if (allowSelectors && token.startsWith("@")) {
                if (token.length() < 2) {
                    throw new SrvCommandsError("selector " + token + " needs a target");
                }
                char kind = token.charAt(1);
                if (kind != 'p' && kind != 'a' && kind != 'r' && kind != 'e' && kind != 's') {
                    throw new SrvCommandsError("unknown selector " + token);
                }
                return "selector" + kind;
            }
            if (token.isEmpty()) {
                throw new SrvCommandsError("player name must not be empty");
            }
            for (int i = 0; i < token.length(); i++) {
                char c = token.charAt(i);
                if (!Character.isLetterOrDigit(c) && c != '_') {
                    throw new SrvCommandsError("player name " + token + " has a bad character");
                }
            }
            return token;
        }

        List<String> suggest(String prefix) {
            List<String> out = new ArrayList<>();
            if (allowSelectors) {
                for (String sel : new String[] { "@p", "@a", "@r" }) {
                    if (sel.startsWith(prefix)) {
                        out.add(sel);
                    }
                }
            }
            for (String name : new String[] { "alice", "bob", "ann" }) {
                if (name.startsWith(prefix)) {
                    out.add(name);
                }
            }
            return out;
        }
    }

    static final class SrvCommandsCoord extends SrvCommandsArg {
        final double scale;

        SrvCommandsCoord(String name, double scale) {
            super(name);
            this.scale = scale;
        }

        String usage() {
            return "<" + name + "(~)>";
        }

        String literal() {
            return usage();
        }

        boolean matches(String token) {
            return token.startsWith("~");
        }

        Double parse(String token) throws SrvCommandsError {
            if (!token.startsWith("~")) {
                throw new SrvCommandsError("expected ~ relative coordinate but found " + token);
            }
            String rest = token.substring(1);
            double value = 0.0;
            if (!rest.isEmpty()) {
                if (rest.equals("-")) {
                    value = -1.0;
                } else {
                    try {
                        value = Double.parseDouble(rest);
                    } catch (NumberFormatException e) {
                        throw new SrvCommandsError("bad relative coordinate " + token);
                    }
                }
            }
            double scaled = value * scale;
            if (scaled == 0.0) {
                // Multiplying a small negative value can round onto a zero that
                // keeps its sign, which must not leak into the output.
                return 0.0;
            }
            return scaled;
        }

        List<String> suggest(String prefix) {
            List<String> out = new ArrayList<>();
            for (String text : new String[] { "~", "~/", "~1.5" }) {
                if (text.startsWith(prefix)) {
                    out.add(text);
                }
            }
            return out;
        }
    }

    static final class SrvCommandsError extends Exception {
        SrvCommandsError(String message) {
            super(message);
        }
    }

    // ---------------------------------------------------------------- nodes

    static final class SrvCommandsContext {
        final long[] origin = new long[] { 0L, 64L, -2147483648L };
        final List<String> roster = List.of("alice", "bob", "ann");

        long[] relative() {
            return origin;
        }
    }

    static final class SrvCommandsResult {
        final SrvCommandsNode node;
        final List<String> args;
        final List<Object> values;
        final int consumed;

        SrvCommandsResult(SrvCommandsNode node, List<String> args, List<Object> values, int consumed) {
            this.node = node;
            this.args = args;
            this.values = values;
            this.consumed = consumed;
        }

        String describe() {
            return (node.path() == null ? "(root)" : node.path()) + " " + values;
        }
    }

    static class SrvCommandsNode {
        final String name;
        final List<SrvCommandsNode> children;
        final SrvCommandsArg arg;
        final String permission;
        final List<String> aliases;
        final String help;
        SrvCommandsNode parent;
        String path;
        SrvCommandsNode handler = null;

        SrvCommandsNode(String name, SrvCommandsArg arg, String permission, List<String> aliases, String help) {
            this.name = name;
            this.arg = arg;
            this.permission = permission;
            this.aliases = aliases;
            this.help = help;
            this.children = new ArrayList<>();
        }

        void add(SrvCommandsNode child) {
            child.parent = this;
            child.path = path() == null ? child.name : path() + " " + child.name;
            children.add(child);
            children.sort(Comparator.comparing((SrvCommandsNode c) -> c.name)
                    .thenComparing(c -> c.arg == null ? "" : c.arg.name()));
        }

        String path() {
            return path;
        }

        SrvCommandsNode child(String token) {
            for (SrvCommandsNode c : children) {
                if (c.name.equals(token) || c.aliases.contains(token)) {
                    return c;
                }
            }
            return null;
        }

        SrvCommandsNode exact(String token) {
            for (SrvCommandsNode c : children) {
                if (c.name.equals(token)) {
                    return c;
                }
            }
            return null;
        }

        List<SrvCommandsNode> prefixMatches(String token) {
            List<SrvCommandsNode> out = new ArrayList<>();
            for (SrvCommandsNode c : children) {
                if (c.name.startsWith(token) || c.aliases.contains(token)) {
                    out.add(c);
                }
            }
            return out;
        }

        List<String> childNames() {
            List<String> out = new ArrayList<>();
            for (SrvCommandsNode c : children) {
                out.add(c.name);
            }
            return out;
        }

        String usage() {
            String head = path == null ? "" : path;
            if (arg != null) {
                head = head.isEmpty() ? arg.usage() : head + " " + arg.usage();
            }
            return head;
        }

        String parse(List<String> tokens, int offset, SrvCommandsContext context) {
            return null;
        }

        String complete(int index, List<String> tokens, String token, SrvCommandsContext context) {
            return null;
        }
    }

    static final class SrvCommandsLeaf extends SrvCommandsNode {
        SrvCommandsLeaf(String name, SrvCommandsArg arg, String permission, List<String> aliases, String help) {
            super(name, arg, permission, aliases, help);
        }

        String run(List<Object> values) {
            StringBuilder b = new StringBuilder();
            b.append(path == null ? "(root)" : path).append("(");
            for (int i = 0; i < values.size(); i++) {
                if (i > 0) {
                    b.append(", ");
                }
                Object v = values.get(i);
                b.append(v.getClass().getSimpleName()).append("=").append(v);
            }
            return b.append(")").toString();
        }
    }

    static final class SrvCommandsLiteral extends SrvCommandsNode {
        SrvCommandsLiteral(String name, String permission, List<String> aliases, String help) {
            super(name, null, permission, aliases, help);
        }

        String parse(List<String> tokens, int offset, SrvCommandsContext context) {
            if (offset >= tokens.size()) {
                return "expected a sub command";
            }
            SrvCommandsNode next = child(tokens.get(offset));
            if (next == null) {
                return "unknown sub command " + tokens.get(offset);
            }
            return next.parse(tokens, offset + 1, context);
        }

        String complete(int index, List<String> tokens, String token, SrvCommandsContext context) {
            return String.join(",", childNames());
        }
    }

    // ------------------------------------------------------------- the tree

    static final class SrvCommandsTree {
        final SrvCommandsNode root;
        final SrvCommandsContext context = new SrvCommandsContext();
        int parseErrors;
        int executions;

        SrvCommandsTree() {
            root = new SrvCommandsNode("minecraft", null, null, List.of("mc"), null);
        }

        void register(SrvCommandsNode node) {
            String[] parts = node.name.split(" ");
            SrvCommandsNode cursor = root;
            for (int i = 0; i < parts.length - 1; i++) {
                SrvCommandsNode next = cursor.exact(parts[i]);
                if (next == null) {
                    next = new SrvCommandsLiteral(parts[i], null, List.of(), "");
                    cursor.add(next);
                }
                cursor = next;
            }
            String leafName = parts[parts.length - 1];
            SrvCommandsNode existing = cursor.exact(leafName);
            if (existing != null && existing.arg == null && node.arg == null) {
                List<String> merged = new ArrayList<>(existing.aliases);
                boolean changed = false;
                for (String a : node.aliases) {
                    if (!merged.contains(a)) {
                        merged.add(a);
                        changed = true;
                    }
                }
                if (changed) {
                    merged.sort(Comparator.naturalOrder());
                    int slot = cursor.children.indexOf(existing);
                    SrvCommandsNode rebuilt =
                            new SrvCommandsLiteral(leafName, existing.permission, merged, existing.help);
                    rebuilt.path = existing.path;
                    cursor.children.set(slot, rebuilt);
                }
                return;
            }
            cursor.add(node);
        }

        SrvCommandsNode lookup(String... names) {
            SrvCommandsNode cursor = root;
            for (String n : names) {
                cursor = cursor == null ? null : cursor.child(n);
            }
            return cursor;
        }

        String execute(String line, boolean permitted) {
            List<String> tokens = tokenize(line);
            if (tokens.isEmpty()) {
                return "empty command";
            }
            SrvCommandsResult result = parseResult(tokens, 0);
            if (result == null) {
                parseErrors++;
                return lastError;
            }
            SrvCommandsNode node = result.node;
            if (node.permission != null && !permitted) {
                return "no permission for " + node.path;
            }
            executions++;
            if (node.arg != null) {
                return node.path + " " + result.values;
            }
            SrvCommandsNode handler = node.handler;
            if (handler == null) {
                return node.path + ": needs arguments" + node.usage();
            }
            return ((SrvCommandsLeaf) handler).run(result.values);
        }

        String lastError = "";

        SrvCommandsResult parseResult(List<String> tokens, int offset) {
            SrvCommandsNode cursor = root;
            int i = offset;
            List<Object> values = new ArrayList<>();
            while (true) {
                if (i >= tokens.size()) {
                    if (cursor.arg == null && cursor.children.isEmpty()) {
                        return new SrvCommandsResult(cursor, tokens.subList(offset, i), values, i);
                    }
                    return null;
                }
                SrvCommandsNode next = cursor.child(tokens.get(i));
                if (next == null) {
                    return null;
                }
                if (next.arg != null) {
                    try {
                        values.add(next.arg.parse(tokens.get(i)));
                    } catch (SrvCommandsError e) {
                        lastError = at(i, tokens.get(i), e.getMessage());
                        return null;
                    }
                    i++;
                    if (i == tokens.size()) {
                        return new SrvCommandsResult(next, tokens.subList(offset, i), values, i);
                    }
                    return null;
                }
                cursor = next;
                i++;
            }
        }

        static String at(int index, String token, String message) {
            return "position " + index + " (" + token + "): " + message;
        }

        String complete(String line) {
            List<String> tokens = tokenize(line);
            String token = line.endsWith(" ") ? "" : (tokens.isEmpty() ? "" : tokens.get(tokens.size() - 1));
            int index = line.endsWith(" ") ? tokens.size() : Math.max(0, tokens.size() - 1);
            SrvCommandsNode cursor = root;
            for (int i = 0; i < index; i++) {
                SrvCommandsNode next = cursor.child(tokens.get(i));
                if (next == null) {
                    return "no suggestions after " + tokens.get(i);
                }
                if (next.arg != null) {
                    if (i == index - 1) {
                        return String.join(",", next.arg.suggest(token));
                    }
                    return "argument " + next.arg.name + " already given";
                }
                cursor = next;
            }
            return cursor.complete(index, tokens, token, context);
        }

        String help(String line) {
            List<String> tokens = tokenize(line);
            SrvCommandsNode cursor = root;
            for (String t : tokens) {
                SrvCommandsNode next = cursor.child(t);
                if (next == null) {
                    return "(none)";
                }
                if (next.arg != null) {
                    return next.path() + " " + next.arg.usage();
                }
                cursor = next;
            }
            if (cursor.children.isEmpty()) {
                return cursor.path() + ": " + cursor.help;
            }
            List<String> names = cursor.childNames();
            return String.join(",", names);
        }

        int depth() {
            return depthOf(root, 0);
        }

        static int depthOf(SrvCommandsNode node, int d) {
            int best = d;
            for (SrvCommandsNode c : node.children) {
                best = Math.max(best, depthOf(c, d + 1));
            }
            return best;
        }

        int nodes() {
            return count(root);
        }

        static int count(SrvCommandsNode node) {
            int n = 1;
            for (SrvCommandsNode c : node.children) {
                n += count(c);
            }
            return n;
        }
    }

    static SrvCommandsTree buildTree() {
        SrvCommandsTree tree = new SrvCommandsTree();
        tree.register(new SrvCommandsLiteral("give", null, List.of("g"), "give items to a player"));
        tree.register(new SrvCommandsLeaf("give all", null, null, List.of("a"), "give every item"));
        tree.register(new SrvCommandsLeaf("give keep", null, "srv.give", List.of("k"), "give the kept items"));
        tree.register(new SrvCommandsLiteral("tp", null, List.of("t"), "teleport somebody"));
        tree.register(new SrvCommandsLeaf("tp to", new SrvCommandsPlayer("target", true), null,
                List.of("tpto"), "teleport to a player"));
        tree.register(new SrvCommandsLeaf("teleport at", new SrvCommandsCoord("x", 1.0), null,
                List.of("tpa"), "teleport relative to a position"));
        tree.register(new SrvCommandsLeaf("teleport to", new SrvCommandsCoord("x", 16.0), null,
                List.of(), "scaled coordinate"));
        tree.register(new SrvCommandsLeaf("summon", new SrvCommandsString("entity", 1, 16, true),
                null, List.of("s"), "summon an entity"));
        tree.register(new SrvCommandsLeaf("count", new SrvCommandsInt("n", 0, 255, 10), null,
                List.of(), "count a number"));
        tree.register(new SrvCommandsLeaf("count hex", new SrvCommandsInt("n", 0, 4294967295L, 16), null,
                List.of(), "count in hex"));
        tree.register(new SrvCommandsLeaf("measure", new SrvCommandsDouble("v", 0.0, 1024.0), null,
                List.of(), "measure a distance"));
        return tree;
    }

    static String usageOf(SrvCommandsTree tree, String... names) {
        SrvCommandsNode node = tree.lookup(names);
        return node == null ? "(none)" : node.usage();
    }

    static String pathOf(SrvCommandsTree tree, String... names) {
        SrvCommandsNode node = tree.lookup(names);
        return node == null ? "(none)" : String.valueOf(node.path());
    }

    static void treeShape() {
        SrvCommandsTree tree = buildTree();
        s("tree.nodes", tree.nodes());
        s("tree.depth", tree.depth());
        s("tree.rootChildren", tree.root.childNames());
        s("tree.giveChildren", tree.lookup("give").childNames());
        s("tree.countChildren", tree.lookup("count").childNames());
        s("tree.giveUsage", usageOf(tree, "give"));
        s("tree.tpUsage", usageOf(tree, "tp"));
        s("tree.tpToUsage", usageOf(tree, "tp", "to"));
        s("tree.countHexUsage", usageOf(tree, "count", "hex"));
        s("tree.summonUsage", usageOf(tree, "summon"));
        s("tree.givePath", pathOf(tree, "g"));
        s("tree.giveAllPath", pathOf(tree, "give", "a"));
        s("tree.tpToPath", pathOf(tree, "tpto"));
        s("tree.helpRoot", tree.help(""));
        s("tree.helpGive", tree.help("give"));
        s("tree.helpGiveAll", tree.help("give all"));
        s("tree.helpUnknown", tree.help("frobnicate"));
        s("tree.helpEmptyLiteral", tree.help("summon"));
    }

    static void parsing() {
        SrvCommandsTree tree = buildTree();
        s("exec.countPlain", tree.execute("count 42", true));
        s("exec.countZero", tree.execute("count 0", true));
        s("exec.countHex", tree.execute("count hex ff", true));
        s("exec.countOverflow", tree.execute("count hex 100000000", true));
        s("exec.countNegative", tree.execute("count -1", true));
        s("exec.countRadix", tree.execute("count 0x1f", true));
        s("exec.countSpace", tree.execute("count   7  ", true));
        s("exec.giveAll", tree.execute("give all", true));
        s("exec.giveAllAlias", tree.execute("g a", true));
        s("exec.giveKeep", tree.execute("g k", true));
        s("exec.giveMissing", tree.execute("give", true));
        s("exec.giveBare", tree.execute("g", true));
        s("exec.tpTo", tree.execute("tp to alice", true));
        s("exec.tpToSelector", tree.execute("t @r", true));
        s("exec.tpToBadSelector", tree.execute("tp to @", true));
        s("exec.tpToUnknownSelector", tree.execute("tp to @z", true));
        s("exec.tpToQuoted", tree.execute("tp \"bob\"", true));
        s("exec.tpToEmpty", tree.execute("tp \"\"", true));
        s("exec.summonQuoted", tree.execute("summon \"minecraft:b  le\"", true));
        s("exec.summonEscaped", tree.execute("summon \"say \"\"hi\"\"\"", true));
        s("exec.summonUnterminated", tree.execute("summon \"oops", true));
        s("exec.summonLong", tree.execute("summon \"a very long entity name here\"", true));
        s("exec.unknownRoot", tree.execute("frobnicate 1", true));
        s("exec.unknownChild", tree.execute("give nope", true));
        s("exec.truncated", tree.execute("give all extra", true));
        s("exec.parseErrors", tree.parseErrors);
        s("exec.executions", tree.executions);
    }

    static void numbersAndBounds() {
        SrvCommandsTree tree = buildTree();
        s("num.maxInt", tree.execute("count 2147483647", true));
        s("num.maxIntPlus", tree.execute("count 2147483648", true));
        s("num.longMin", tree.execute("count -9223372036854775808", true));
        s("num.unsignedAbove", tree.execute("count hex 40000000", true));
        s("num.hexUpper", tree.execute("count hex DEADBEEF", true));
        s("num.hexBadDigit", tree.execute("count hex GG", true));
        s("num.measureHalf", tree.execute("measure 0.5", true));
        s("num.measureNegZero", tree.execute("measure -0.0", true));
        s("num.measureInf", tree.execute("measure Infinity", true));
        s("num.measureNan", tree.execute("measure NaN", true));
        s("num.measureTooBig", tree.execute("measure 1025", true));
        s("num.measureMinus", tree.execute("measure -1", true));
        s("num.doubleExponent", tree.execute("measure 1e3", true));
        s("coord.relative", tree.execute("teleport at ~", true));
        s("coord.relativeOne", tree.execute("teleport at ~1", true));
        s("coord.relativeMinus", tree.execute("teleport at ~-", true));
        s("coord.relativeNeg", tree.execute("teleport at ~-2.5", true));
        s("coord.scaled", tree.execute("teleport to ~3", true));
        s("coord.scaledSmall", tree.execute("teleport to ~-0.0000001", true));
        s("coord.absolute", tree.execute("teleport to 5", true));
        s("coord.bad", tree.execute("teleport at ~x", true));
    }

    static void suggestions() {
        SrvCommandsTree tree = buildTree();
        s("sug.root", tree.complete(""));
        s("sug.giv", tree.complete("giv"));
        s("sug.giveSpace", tree.complete("give "));
        s("sug.giveA", tree.complete("give a"));
        s("sug.giveN", tree.complete("give n"));
        s("sug.tp", tree.complete("tp "));
        s("sug.count", tree.complete("count "));
        s("sug.countPartial", tree.complete("count 2"));
        s("sug.countHex", tree.complete("count hex "));
        s("sug.tpTo", tree.complete("tp to "));
        s("sug.tpAt", tree.complete("tp @"));
        s("sug.measure", tree.complete("measure "));
        s("sug.summon", tree.complete("summon \"inv"));
        s("sug.coord", tree.complete("teleport at ~"));
        s("sug.deep", tree.complete("give all "));
        s("sug.unknown", tree.complete("zzz"));
        s("sug.truncated", tree.complete("count 42 "));
    }

    static void permissions() {
        SrvCommandsTree tree = buildTree();
        s("perm.rootOpen", tree.execute("give", true));
        s("perm.giveDenied", tree.execute("give", false));
        s("perm.allGranted", tree.execute("give all", true));
        s("perm.allDenied", tree.execute("g a", false));
        s("perm.keepDenied", tree.execute("give keep", false));
        s("perm.keepGranted", tree.execute("give keep", true));
        s("perm.giveStillWorks", tree.execute("give", true));
        s("perm.tpDenied", tree.execute("tp to alice", false));
        s("perm.countDenied", tree.execute("count 1", false));
    }

    static void aliases() {
        SrvCommandsTree tree = buildTree();
        s("alias.rootAlias", tree.execute("mc give", true));
        s("alias.rootChild", tree.execute("mc", true));
        s("alias.giveAlias", tree.execute("g keep", true));
        s("alias.tpAlias", tree.execute("t to ann", true));
        s("alias.tpToAlias", tree.execute("tpto bob", true));
        s("alias.teleportAlias", tree.execute("tpa ~2", true));
        s("alias.summonAlias", tree.execute("s \"zombie\"", true));
        s("alias.countNoAlias", tree.execute("count 1", true));
        s("alias.badAlias", tree.execute("g nope", true));
    }

    static List<String> helpLines(SrvCommandsTree tree, String base) {
        SrvCommandsNode node = tree.lookup(split(base));
        if (node == null) {
            return List.of("(none)");
        }
        List<String> lines = new ArrayList<>();
        if (!node.children.isEmpty()) {
            lines.add("subcommands: " + String.join(",", node.childNames()));
        }
        if (node.arg != null) {
            lines.add("usage: " + node.usage());
        }
        if (node.help != null && !node.help.isEmpty()) {
            lines.add("help: " + node.help);
        }
        if (!node.aliases.isEmpty()) {
            lines.add("aliases: " + String.join(",", node.aliases));
        }
        if (node.permission != null) {
            lines.add("permission: " + node.permission);
        }
        return lines;
    }

    static String[] split(String base) {
        if (base == null || base.isEmpty()) {
            return new String[0];
        }
        return base.split(" ");
    }

    static List<List<String>> paginate(List<String> lines, int perPage) {
        List<List<String>> pages = new ArrayList<>();
        if (perPage <= 0) {
            pages.add(lines);
            return pages;
        }
        for (int i = 0; i < lines.size(); i += perPage) {
            pages.add(lines.subList(i, Math.min(lines.size(), i + perPage)));
        }
        return pages;
    }

    static void helpPages() {
        SrvCommandsTree tree = buildTree();
        List<List<String>> pages = paginate(helpLines(tree, "give"), 2);
        s("help.pageCount", pages.size());
        for (int i = 0; i < pages.size(); i++) {
            s("help.page" + i, pages.get(i));
        }
        s("help.onePage", paginate(helpLines(tree, "count"), 1));
        s("help.zeroPerPage", paginate(helpLines(tree, "count"), 0).size());
        s("help.emptyLines", paginate(List.of(), 4).size());
    }

    static void failures() {
        for (String line : new String[] { "", "   ", "count", "count x", "count hex z", "give",
                "give all more", "give nothing", "tp", "tp to", "teleport at ~zz", "summon" }) {
            report("fail." + line.replace(' ', '_').replace('"', 'Q'), line);
        }
    }

    static void report(String label, String line) {
        SrvCommandsTree tree = buildTree();
        String result = tree.execute(line, true);
        s(label, result);
        s(label + ".err", tree.lastError);
    }

    static void stressTicks() {
        SrvCommandsTree tree = buildTree();
        int ok = 0;
        for (int tick = 0; tick < 400; tick++) {
            String line = "count " + (tick % 256);
            if (tree.execute(line, true).startsWith("count")) {
                ok++;
            } else {
                ok--;
            }
        }
        s("tick.ok", ok);
        s("tick.parseErrors", tree.parseErrors);
        s("tick.executions", tree.executions);
        long acc = 0L;
        for (int tick = 0; tick < 300; tick++) {
            acc = acc + (tick * 2654435761L);
        }
        s("tick.hash", acc);
    }

    static void tokenizeChecks() {
        s("tok.empty", tokenize(""));
        s("tok.quotedEmpty", tokenize("\"\""));
        s("tok.mixed", tokenize("a 'b c' \"d e\" ~1"));
        s("tok.quotes", tokenize("\"a b"));
        s("tok.tabs", tokenize("a\tb\nc"));
        s("tok.selectors", tokenize("@a[x=1] count 2"));
    }

    public static void main(String[] args) {
        treeShape();
        parsing();
        numbersAndBounds();
        suggestions();
        permissions();
        aliases();
        helpPages();
        failures();
        stressTicks();
        tokenizeChecks();
    }

    static List<String> tokenize(String line) {
        List<String> out = new ArrayList<>();
        int i = 0;
        while (i < line.length()) {
            char c = line.charAt(i);
            if (Character.isWhitespace(c)) {
                i++;
                continue;
            }
            if (c == '"' || c == '\'') {
                int start = i;
                i++;
                while (i < line.length() && line.charAt(i) != c) {
                    i++;
                }
                if (i >= line.length()) {
                    out.add(line.substring(start));
                    break;
                }
                out.add(line.substring(start, i + 1));
                i++;
                continue;
            }
            int start = i;
            while (i < line.length() && !Character.isWhitespace(line.charAt(i))) {
                i++;
            }
            out.add(line.substring(start, i));
        }
        return out;
    }
}