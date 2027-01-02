// SrvChat: a tree of styled text components, a tag language, legacy colour
// codes, wrapping by width and placeholders with nested arguments.
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;

public class SrvChat {

    static void p(String label, Object value) {
        System.out.println(label + ": " + value);
    }

    static void pi(String label, long value) {
        System.out.println(String.format(Locale.ROOT, "%s: %d", label, value));
    }

    static void perr(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    record SrvChatStyle(String colour, boolean bold, boolean italic, boolean underline) {

        static final SrvChatStyle PLAIN = new SrvChatStyle(null, false, false, false);

        SrvChatStyle merge(SrvChatStyle other) {
            String c = other.colour() != null ? other.colour() : colour();
            return new SrvChatStyle(c, bold || other.bold(), italic || other.italic(),
                    underline || other.underline());
        }

        String render() {
            StringBuilder b = new StringBuilder();
            if (colour() != null) {
                b.append(colour());
            }
            if (bold()) {
                b.append('+');
            }
            if (italic()) {
                b.append('i');
            }
            if (underline()) {
                b.append('u');
            }
            return b.length() == 0 ? "-" : b.toString();
        }
    }

    record SrvChatClick(String action, String value) {

        SrvChatClick run() {
            return new SrvChatClick("run_command", value);
        }
    }

    static final class SrvChatComponent {
        String text;
        SrvChatStyle style = SrvChatStyle.PLAIN;
        SrvChatClick click;
        final List<SrvChatComponent> children = new ArrayList<>();

        SrvChatComponent(String text) {
            this.text = text;
        }

        SrvChatComponent append(SrvChatComponent child) {
            children.add(child);
            return this;
        }

        SrvChatComponent styled(SrvChatStyle s) {
            style = style.merge(s);
            return this;
        }

        SrvChatComponent click(SrvChatClick c) {
            click = c;
            return this;
        }

        String plain() {
            StringBuilder b = new StringBuilder(text);
            for (SrvChatComponent c : children) {
                b.append(c.plain());
            }
            return b.toString();
        }

        int depth() {
            int max = 0;
            for (SrvChatComponent c : children) {
                max = Math.max(max, 1 + c.depth());
            }
            return max;
        }

        int nodeCount() {
            int n = 1;
            for (SrvChatComponent c : children) {
                n += c.nodeCount();
            }
            return n;
        }

        List<String> styled() {
            List<String> out = new ArrayList<>();
            collect(out, 0);
            return out;
        }

        void collect(List<String> out, int at) {
            out.add(String.format(Locale.ROOT, "%s%d: %s", "  ".repeat(at), nodeCount(), style.render()) + text);
            for (SrvChatComponent c : children) {
                c.collect(out, at + 1);
            }
        }
    }

    // The tag language is a flat list of open and close tags around text, so
    // the parser can report the depth where it fails.
    static final class SrvChatParser {
        static final class Failure extends RuntimeException {
            final int depth;

            Failure(String message, int depth) {
                super(message + " at depth " + depth);
                this.depth = depth;
            }
        }

        static SrvChatComponent parse(String src, Map<String, SrvChatStyle> known) {
            SrvChatComponent root = new SrvChatComponent("");
            List<SrvChatComponent> stack = new ArrayList<>();
            stack.add(root);
            int i = 0;
            while (i < src.length()) {
                char c = src.charAt(i);
                if (c == '<') {
                    int end = src.indexOf('>', i);
                    if (end < 0) {
                        throw new Failure("unterminated tag", stack.size() - 1);
                    }
                    String tag = src.substring(i + 1, end);
                    i = end + 1;
                    if (tag.startsWith("/")) {
                        String name = tag.substring(1);
                        if (stack.size() == 1) {
                            throw new Failure("close without open: " + name, 0);
                        }
                        stack.remove(stack.size() - 1);
                        continue;
                    }
                    if (tag.isEmpty()) {
                        throw new Failure("empty tag", stack.size() - 1);
                    }
                    SrvChatStyle style = known.get(tag);
                    if (style == null) {
                        throw new Failure("unknown tag: " + tag, stack.size() - 1);
                    }
                    SrvChatComponent node = new SrvChatComponent("");
                    stack.get(stack.size() - 1).append(node);
                    node.style = node.style.merge(style);
                    stack.add(node);
                    continue;
                }
                if (c == '\\') {
                    if (i + 1 >= src.length()) {
                        throw new Failure("trailing escape", stack.size() - 1);
                    }
                    stack.get(stack.size() - 1).text += src.charAt(i + 1);
                    i += 2;
                    continue;
                }
                stack.get(stack.size() - 1).text += c;
                i++;
            }
            if (stack.size() != 1) {
                throw new Failure("unclosed tag", stack.size() - 1);
            }
            return root;
        }
    }

    static final class SrvChatLegacy {
        // Section sign codes and the hex form, which needs six hex digits and
        // a reset before the next styled run.
        static final char SECTION = '§';

        static String expand(String src) {
            StringBuilder out = new StringBuilder();
            int i = 0;
            while (i < src.length()) {
                char c = src.charAt(i);
                if (c != SECTION) {
                    out.append(c);
                    i++;
                    continue;
                }
                if (i + 1 >= src.length()) {
                    out.append("<reset>");
                    break;
                }
                char code = src.charAt(i + 1);
                if (code == 'x' || code == 'X') {
                    int j = i + 2;
                    if (j + 6 <= src.length() && isHex(src, j, 6)) {
                        out.append("<#").append(src.substring(j, j + 6).toUpperCase(Locale.ROOT)).append(">");
                        i = j + 6;
                        continue;
                    }
                    out.append("<badhex>");
                    i = j;
                    continue;
                }
                if ("0123456789abcdefklmnor".indexOf(code) >= 0) {
                    out.append('<').append(code).append('>');
                    i += 2;
                    continue;
                }
                out.append("<unknown:").append(code).append('>');
                i += 2;
            }
            return out.toString();
        }

        static boolean isHex(String s, int at, int n) {
            for (int i = at; i < at + n; i++) {
                char c = s.charAt(i);
                boolean ok = (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F');
                if (!ok) {
                    return false;
                }
            }
            return true;
        }
    }

    // Greedy wrap. A word longer than the width is cut, and a width of zero
    // or less puts every word on its own line instead of looping.
    static final class SrvChatWrap {
        final int width;
        int lines;
        int broken;

        SrvChatWrap(int width) {
            this.width = width;
        }

        List<String> wrap(String text) {
            List<String> out = new ArrayList<>();
            if (text == null) {
                return out;
            }
            String[] words = text.split(" ", -1);
            StringBuilder line = new StringBuilder();
            for (String w : words) {
                if (w.isEmpty()) {
                    continue;
                }
                int space = line.length() == 0 ? 0 : 1;
                if (line.length() + space + w.length() > Math.max(0, width)) {
                    if (line.length() > 0) {
                        out.add(line.toString());
                        lines++;
                        line.setLength(0);
                    }
                    if (w.length() > Math.max(0, width)) {
                        int cut = Math.max(0, width);
                        while (cut > 0 && w.length() > cut) {
                            out.add(w.substring(0, cut));
                            lines++;
                            broken++;
                            w = w.substring(cut);
                        }
                        if (w.isEmpty()) {
                            continue;
                        }
                    }
                }
                if (line.length() > 0) {
                    line.append(' ');
                }
                line.append(w);
            }
            if (line.length() > 0) {
                out.add(line.toString());
                lines++;
            }
            return out;
        }
    }

    // ${name} with nested arguments inside the braces, for example
    // ${prefix(${name})}. Unknown names fall back to a default and the depth
    // is bounded so a self referencing placeholder cannot loop forever.
    static final class SrvChatPlaceholders {
        static final int MAX_DEPTH = 8;

        final Map<String, String> values = new LinkedHashMap<>();
        int replacements;
        int fallbacks;

        SrvChatPlaceholders set(String name, String value) {
            values.put(name, value);
            return this;
        }

        String expand(String src) {
            return expand(src, 0);
        }

        String expand(String src, int depth) {
            StringBuilder out = new StringBuilder();
            int i = 0;
            while (i < src.length()) {
                int at = src.indexOf("${", i);
                if (at < 0) {
                    out.append(src, i, src.length());
                    break;
                }
                out.append(src, i, at);
                int paren = src.indexOf('(', at + 2);
                int brace = src.indexOf('}', at + 2);
                if (brace < 0) {
                    out.append("${");
                    i = at + 2;
                    continue;
                }
                boolean nested = paren > at + 1 && paren < brace;
                i = brace + 1;
                if (depth >= MAX_DEPTH) {
                    out.append("{depth}");
                    continue;
                }
                String body = src.substring(at + 2, brace);
                if (!nested) {
                    String value = values.get(body);
                    if (value == null) {
                        fallbacks++;
                        out.append("<").append(body).append(">");
                    } else {
                        replacements++;
                        out.append(expand(value, depth + 1));
                    }
                    continue;
                }
                int close = matching(src, paren + 1);
                String name = body.substring(0, paren - at - 2);
                String rest = src.substring(paren + 1, close < 0 ? brace : close);
                String inner = expand(rest, depth + 1);
                String key = name + "(" + inner + ")";
                String value = values.get(key);
                if (value == null) {
                    fallbacks++;
                    out.append(name).append('=').append(inner);
                } else {
                    replacements++;
                    out.append(expand(value, depth + 1));
                }
            }
            return out.toString();
        }

        static int matching(String s, int at) {
            int depth = 1;
            for (int i = at; i < s.length(); i++) {
                char c = s.charAt(i);
                if (c == '(') {
                    depth++;
                } else if (c == ')' && --depth == 0) {
                    return i;
                }
            }
            return -1;
        }
    }

    // Plural selection by count, where the boundary cases are zero, one and a
    // count that must be clamped before it reaches a format.
    static String plural(long count, String single, String many) {
        long n = Math.abs(count);
        return n == 1 ? single : many;
    }

    static String pluralWithCount(long count, String single, String many) {
        long n = Math.max(Long.MIN_VALUE, Math.min(count, Long.MAX_VALUE));
        return (n == 1 ? single : many) + " (" + n + ")";
    }

    static String number(double value) {
        if (Double.isNaN(value)) {
            return "NaN";
        }
        if (Double.isInfinite(value)) {
            return value > 0 ? "Inf" : "-Inf";
        }
        if (value == 0.0) {
            return 1.0 / value < 0 ? "-0" : "0";
        }
        return String.format(Locale.ROOT, "%.3f", value);
    }

    static String grouping(long value) {
        return String.format(Locale.ROOT, "%,d", value);
    }

    static Map<String, SrvChatStyle> styles() {
        Map<String, SrvChatStyle> known = new LinkedHashMap<>();
        known.put("red", new SrvChatStyle("red", false, false, false));
        known.put("blue", new SrvChatStyle("blue", false, false, false));
        known.put("bold", SrvChatStyle.PLAIN.merge(new SrvChatStyle(null, true, false, false)));
        known.put("italic", SrvChatStyle.PLAIN.merge(new SrvChatStyle(null, false, true, false)));
        known.put("gold", new SrvChatStyle("gold", true, false, true));
        return known;
    }

    public static void main(String[] args) {
        components();
        tags();
        legacy();
        wrapping();
        placeholders();
        forms();
        ticks();
        System.out.println("srvChat.done: 1");
    }

    static void components() {
        SrvChatComponent root = new SrvChatComponent("Hello ");
        SrvChatComponent name = new SrvChatComponent("Steve").styled(new SrvChatStyle("gold", true, false, false));
        SrvChatComponent join = root.append(new SrvChatComponent(" joined"));
        name.click(new SrvChatClick("tellraw", "/w Steve hi"));
        root.append(name);
        p("comp.plain", root.plain());
        pi("comp.nodes", root.nodeCount());
        pi("comp.depth", root.depth());
        p("comp.style", root.style.render());
        p("comp.childStyle", name.style.render());
        p("comp.click", name.click.run());
        p("comp.noClick", String.valueOf(join.click));
        p("comp.styled", root.styled());
        SrvChatComponent nested = new SrvChatComponent("a");
        SrvChatComponent b = nested.append(new SrvChatComponent("b"));
        b.append(new SrvChatComponent("c"));
        pi("comp.nestedDepth", nested.depth());
        pi("comp.nestedNodes", nested.nodeCount());
        SrvChatComponent merged = new SrvChatComponent("x").styled(new SrvChatStyle("red", true, false, false))
                .styled(new SrvChatStyle(null, false, true, false));
        p("comp.merged", merged.style.render());
        p("comp.plainColour", merged.style.colour());
        try {
            SrvChatComponent bad = new SrvChatComponent(null);
            p("comp.nullText", bad.plain().length());
        } catch (RuntimeException e) {
            perr("comp.nullText", e);
        }
    }

    static void tags() {
        Map<String, SrvChatStyle> known = styles();
        p("tag.simple", SrvChatParser.parse("<red>hot<bold> lava</bold></red>", known).plain());
        SrvChatComponent tree = SrvChatParser.parse("<red><bold>deep</bold></red>", known);
        pi("tag.nodes", tree.nodeCount());
        p("tag.styled", tree.styled());
        p("tag.nested", SrvChatParser.parse("<gold><italic>x</italic>y</gold>", known).plain());
        p("tag.escape", SrvChatParser.parse("<red>a\\<b</red>", known).plain());
        p("tag.empty", SrvChatParser.parse("", known).plain());
        try {
            SrvChatParser.parse("<red>open", known);
            p("tag.unclosed", "no exception");
        } catch (SrvChatParser.Failure e) {
            perr("tag.unclosed", e);
            pi("tag.unclosedDepth", e.depth);
        }
        try {
            SrvChatParser.parse("</red>closed", known);
            p("tag.orphan", "no exception");
        } catch (SrvChatParser.Failure e) {
            perr("tag.orphan", e);
        }
        try {
            SrvChatParser.parse("<purple>x", known);
            p("tag.unknown", "no exception");
        } catch (SrvChatParser.Failure e) {
            perr("tag.unknown", e);
        }
        try {
            SrvChatParser.parse("<>", known);
            p("tag.emptyTag", "no exception");
        } catch (SrvChatParser.Failure e) {
            perr("tag.emptyTag", e);
        }
        try {
            SrvChatParser.parse("<red>tail\\", known);
            p("tag.escapeTail", "no exception");
        } catch (SrvChatParser.Failure e) {
            perr("tag.escapeTail", e);
        }
        try {
            SrvChatParser.parse("<red>no end", known);
            p("tag.noAngle", "no exception");
        } catch (SrvChatParser.Failure e) {
            perr("tag.noAngle", e);
        }
    }

    static void legacy() {
        p("legacy.colour", SrvChatLegacy.expand("§cRed§r and §lBold"));
        p("legacy.hex", SrvChatLegacy.expand("§x§f§f§f§f§f§f" + "nope"));
        p("legacy.hex2", SrvChatLegacy.expand("§xabcdef done"));
        p("legacy.badHex", SrvChatLegacy.expand("§xzzz123 tail"));
        p("legacy.unknown", SrvChatLegacy.expand("§q odd"));
        p("legacy.trailing", SrvChatLegacy.expand("ends with §"));
        p("legacy.plain", SrvChatLegacy.expand("nothing here"));
        p("legacy.upperHex", SrvChatLegacy.expand("§XABCDEF"));
        pi("legacy.length", SrvChatLegacy.expand("§l§n§obreaking").length());
        p("legacy.mixed", SrvChatLegacy.expand("a§lb§mc§d"));
    }

    static void wrapping() {
        String text = "the quick brown fox jumps over the lazy dog again and again";
        for (int width : new int[] {10, 20, 40, 0, -5}) {
            SrvChatWrap w = new SrvChatWrap(width);
            List<String> lines = w.wrap(text);
            p("wrap." + width + ".lines", lines.size());
            pi("wrap." + width + ".broken", w.broken);
            if (!lines.isEmpty()) {
                p("wrap." + width + ".first", lines.get(0));
                p("wrap." + width + ".last", lines.get(lines.size() - 1));
            }
        }
        SrvChatWrap longWord = new SrvChatWrap(5);
        p("wrap.longWord", longWord.wrap("supercalifragilistic"));
        SrvChatWrap empty = new SrvChatWrap(4);
        pi("empty.lines", empty.wrap("").size());
        pi("empty.spaces", empty.wrap("    ").size());
        SrvChatWrap nullWrap = new SrvChatWrap(4);
        pi("wrap.nullLines", nullWrap.wrap(null).size());
    }

    static void placeholders() {
        SrvChatPlaceholders ph = new SrvChatPlaceholders()
                .set("player", "Steve")
                .set("prefix(player)", "the ")
                .set("greet(prefix(player))", "hi");
        p("ph.simple", ph.expand("hello ${player}!"));
        p("ph.nested", ph.expand("${greet(${prefix(${player})})}"));
        p("ph.missing", ph.expand("${nope}"));
        p("ph.missingNested", ph.expand("${unknown(${player})}"));
        p("ph.unterminated", ph.expand("a ${player"));
        p("ph.empty", ph.expand("${}"));
        p("ph.two", ph.expand("${player}-${player}"));
        p("ph.noArgs", ph.expand("plain text"));
        pi("ph.replacements", ph.replacements);
        pi("ph.fallbacks", ph.fallbacks);
        SrvChatPlaceholders loop = new SrvChatPlaceholders().set("self", "x${self}x");
        p("ph.loop", loop.expand("${self}"));
        pi("ph.loopDepth", loop.fallbacks + loop.replacements);
    }

    static void forms() {
        for (long n : new long[] {-3, -1, 0, 1, 2, Long.MIN_VALUE}) {
            p("plural." + n, plural(n, "sword", "swords"));
            p("pluralCount." + n, pluralWithCount(n, "sword", "swords"));
        }
        p("num.nan", number(Double.NaN));
        p("num.negZero", number(-0.0));
        p("num.zero", number(0.0));
        p("num.inf", number(Double.POSITIVE_INFINITY));
        p("num.negInf", number(Double.NEGATIVE_INFINITY));
        p("num.small", number(1.0 / 3.0));
        p("num.big", number(1e21));
        pi("group.thousands", Long.parseLong(grouping(1234567).replace(",", "")));
        p("group.text", grouping(-987654321L));
        p("group.max", grouping(Long.MAX_VALUE));
        p("group.min", grouping(Long.MIN_VALUE));
        p("fmt.root", String.format(Locale.ROOT, "%s has %,.1f%% at %d", "ore", 12.5, 3));
        p("fmt.width", String.format(Locale.ROOT, "|%-8s|", "ab"));
        p("fmt.hash", String.format(Locale.ROOT, "%d", Integer.MIN_VALUE));
    }

    // A few hundred ticks of a channel broadcasting styled messages, expanding
    // them and wrapping them for a client width.
    static void ticks() {
        Map<String, SrvChatStyle> known = styles();
        String[] templates = {
            "<red>§c${player} broke %d ${block}",
            "${greet(${prefix(${player})})} joined",
            "plain words without any marker at all",
            "<gold><bold>§xabcdef admin</bold></gold>",
            "<italic>unclosed <red>nesting",
        };
        String[] blocks = {"stone", "oak log", "deepslate diamond ore"};
        long broadcasts = 0;
        long wrapped = 0;
        long failed = 0;

        for (int tick = 0; tick < 260; tick++) {
            String template = templates[tick % templates.length];
            String player = (tick % 3 == 0 ? "" : "Player" + (tick % 17));
            String block = blocks[tick % blocks.length];
            SrvChatPlaceholders ph = new SrvChatPlaceholders()
                    .set("player", player)
                    .set("block", block)
                    .set("prefix(player)", "the ");
            String text = ph.expand(template);
            for (int i = 0; i < 4; i++) {
                text = text.replace("%d", String.valueOf(tick + i));
            }
            String expanded = SrvChatLegacy.expand(text);
            try {
                SrvChatComponent parsed = SrvChatParser.parse(expanded, known);
                SrvChatWrap wrap = new SrvChatWrap(12 + tick % 9);
                List<String> lines = wrap.wrap(parsed.plain());
                wrapped += lines.size();
                broadcasts++;
            } catch (SrvChatParser.Failure e) {
                failed++;
            }
            if (tick % 40 == 39) {
                SrvChatComponent sample = new SrvChatComponent("msg" + tick)
                        .styled(new SrvChatStyle("aqua", tick % 2 == 0, false, tick % 5 == 0));
                p("ticks." + tick + ".broadcasts", broadcasts);
                p("ticks." + tick + ".lines", wrapped);
                p("ticks." + tick + ".failed", failed);
                pi("ticks." + tick + ".nodes", sample.nodeCount());
                p("ticks." + tick + ".style", sample.style.render());
                p("ticks." + tick + ".last", ph.expand(templates[(tick + 1) % templates.length]));
                SrvChatWrap w = new SrvChatWrap(16);
                p("ticks." + tick + ".wrapCount", w.wrap(player.isEmpty() ? "single" : player + " said hello").size());
                p("ticks." + tick + ".plural", plural(tick % 7, "ore", "ores") + ":" + (tick % 7));
                p("ticks." + tick + ".number", number((tick % 13) / 4.0));
                p("ticks." + tick + ".group", grouping(tick * 100003L));
            }
        }
        pi("ticks.finalBroadcasts", broadcasts);
        pi("ticks.finalFailed", failed);
        pi("ticks.finalLines", wrapped);
    }
}