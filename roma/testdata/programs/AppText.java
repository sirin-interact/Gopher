import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;

public class AppText {

    static String f(String fmt, Object... args) {
        return String.format(Locale.ROOT, fmt, args);
    }

    static final class AppTextMissing extends RuntimeException {
        AppTextMissing(String name) {
            super("no value for placeholder " + name);
        }
    }

    // Replaces {{name}} and {{name|default}}. A {{ inside is written \{{ .
    static String render(String template, Map<String, String> vars) {
        StringBuilder out = new StringBuilder();
        int i = 0;
        while (i < template.length()) {
            char c = template.charAt(i);
            if (c == '\\' && i + 2 < template.length()
                    && template.charAt(i + 1) == '{' && template.charAt(i + 2) == '{') {
                out.append("{{");
                i += 3;
                continue;
            }
            if (c == '{' && i + 1 < template.length() && template.charAt(i + 1) == '{') {
                int end = template.indexOf("}}", i + 2);
                if (end < 0) {
                    out.append(c);
                    i++;
                    continue;
                }
                String body = template.substring(i + 2, end);
                int bar = body.indexOf('|');
                String name = bar < 0 ? body : body.substring(0, bar);
                String def = bar < 0 ? null : body.substring(bar + 1);
                String value = vars.get(name);
                if (value == null) {
                    if (def == null) {
                        throw new AppTextMissing(name);
                    }
                    value = def;
                }
                out.append(value);
                i = end + 2;
                continue;
            }
            out.append(c);
            i++;
        }
        return out.toString();
    }

    static String plural(int count, String one, String many) {
        return count + " " + (count == 1 ? one : many);
    }

    static String pluralWords(int count, String single, String pluralName) {
        return f("%d %s", count, count == 1 ? single : pluralName);
    }

    static final class AppTextColour {
        static final Map<Character, Character> CODES = new LinkedHashMap<>();

        static {
            CODES.put('0', '0');
            CODES.put('1', '1');
            CODES.put('a', 'a');
            CODES.put('f', 'f');
            CODES.put('k', 'k');
            CODES.put('l', 'l');
            CODES.put('m', 'm');
            CODES.put('n', 'n');
            CODES.put('r', 'r');
        }

        static String paint(String s) {
            StringBuilder out = new StringBuilder();
            for (int i = 0; i < s.length(); i++) {
                char c = s.charAt(i);
                if (c == '&' && i + 1 < s.length() && CODES.containsKey(s.charAt(i + 1))) {
                    out.append('§').append(s.charAt(i + 1));
                    i++;
                } else {
                    out.append(c);
                }
            }
            return out.toString();
        }

        static String strip(String s) {
            StringBuilder out = new StringBuilder();
            for (int i = 0; i < s.length(); i++) {
                char c = s.charAt(i);
                if (c == '§' && i + 1 < s.length()) {
                    i++;
                    continue;
                }
                out.append(c);
            }
            return out.toString();
        }
    }

    // Greedy word wrap. Widths of zero or less return the text as one line,
    // words longer than the width stay on their own line.
    static List<String> wrap(String text, int width) {
        List<String> lines = new ArrayList<>();
        if (width <= 0) {
            lines.add(text);
            return lines;
        }
        String[] words = text.split(" ");
        StringBuilder line = new StringBuilder();
        for (String word : words) {
            if (line.length() == 0) {
                line.append(word);
                continue;
            }
            if (line.length() + 1 + word.length() <= width) {
                line.append(' ').append(word);
            } else {
                lines.add(line.toString());
                line.setLength(0);
                line.append(word);
            }
        }
        lines.add(line.toString());
        return lines;
    }

    static final class AppTextTable {
        static final int LEFT = 0;
        static final int RIGHT = 1;

        final List<int[]> columns = new ArrayList<>();

        AppTextTable column(int width, int align) {
            columns.add(new int[] { width, align });
            return this;
        }

        List<String> render(List<String[]> rows) {
            List<String> out = new ArrayList<>();
            StringBuilder rule = new StringBuilder();
            for (int[] col : columns) {
                for (int i = 0; i < col[0]; i++) {
                    rule.append('-');
                }
                rule.append('+');
            }
            out.add(rule.toString());
            for (String[] row : rows) {
                StringBuilder line = new StringBuilder("|");
                for (int c = 0; c < columns.size(); c++) {
                    int[] col = columns.get(c);
                    String cell = c < row.length ? row[c] : "";
                    if (cell.length() > col[0]) {
                        cell = cell.substring(0, col[0]);
                    }
                    int pad = col[0] - cell.length();
                    if (col[1] == RIGHT) {
                        for (int i = 0; i < pad; i++) {
                            line.append(' ');
                        }
                        line.append(cell);
                    } else {
                        line.append(cell);
                        for (int i = 0; i < pad; i++) {
                            line.append(' ');
                        }
                    }
                    line.append('|');
                }
                out.add(line.toString());
            }
            out.add(rule.toString());
            return out;
        }
    }

    static int levenshtein(String a, String b) {
        int[] prev = new int[b.length() + 1];
        int[] cur = new int[b.length() + 1];
        for (int j = 0; j <= b.length(); j++) {
            prev[j] = j;
        }
        for (int i = 1; i <= a.length(); i++) {
            cur[0] = i;
            for (int j = 1; j <= b.length(); j++) {
                int cost = a.charAt(i - 1) == b.charAt(j - 1) ? 0 : 1;
                int best = prev[j - 1] + cost;
                if (prev[j] + 1 < best) {
                    best = prev[j] + 1;
                }
                if (cur[j - 1] + 1 < best) {
                    best = cur[j - 1] + 1;
                }
                cur[j] = best;
            }
            int[] swap = prev;
            prev = cur;
            cur = swap;
        }
        return prev[b.length()];
    }

    // Capped variant: stops once the distance can only exceed cap.
    static int levenshteinWithin(String a, String b, int cap) {
        if (StrictMath.abs(a.length() - b.length()) > cap) {
            return cap + 1;
        }
        return levenshtein(a, b);
    }

    // Word level diff by longest common subsequence. The result is a list of
    // tokens, each starting with "=", "+" or "-".
    static List<String> diffWords(String[] from, String[] to) {
        int n = from.length;
        int m = to.length;
        int[][] lcs = new int[n + 1][m + 1];
        for (int i = n - 1; i >= 0; i--) {
            for (int j = m - 1; j >= 0; j--) {
                if (from[i].equals(to[j])) {
                    lcs[i][j] = lcs[i + 1][j + 1] + 1;
                } else {
                    lcs[i][j] = StrictMath.max(lcs[i + 1][j], lcs[i][j + 1]);
                }
            }
        }
        List<String> out = new ArrayList<>();
        int i = 0;
        int j = 0;
        while (i < n && j < m) {
            if (from[i].equals(to[j])) {
                out.add("=" + from[i]);
                i++;
                j++;
            } else if (lcs[i + 1][j] >= lcs[i][j + 1]) {
                out.add("-" + from[i]);
                i++;
            } else {
                out.add("+" + to[j]);
                j++;
            }
        }
        while (i < n) {
            out.add("-" + from[i++]);
        }
        while (j < m) {
            out.add("+" + to[j++]);
        }
        return out;
    }

    static String code(String line) {
        StringBuilder out = new StringBuilder(line.length() + 4);
        for (int i = 0; i < line.length(); i++) {
            int cp = line.codePointAt(i);
            if (cp > 0xFFFF) {
                i++;
            }
            out.append(Integer.toString(cp, 16));
            out.append(' ');
        }
        return out.toString().trim();
    }

    public static void main(String[] args) {
        Map<String, String> vars = new LinkedHashMap<>();
        vars.put("player", "Notch");
        vars.put("score", "17");
        vars.put("empty", "");

        System.out.println("tpl.simple: " + render("hi {{player}}", vars));
        System.out.println("tpl.two: " + render("{{player}} has {{score}} pts", vars));
        System.out.println("tpl.default: " + render("{{missing|guest}} joined", vars));
        System.out.println("tpl.emptyValue: [" + render("[{{empty}}]", vars) + "]");
        System.out.println("tpl.escaped: " + render("\\{{literal}} and {{player}}", vars));
        System.out.println("tpl.unclosed: " + render("open {{player and more", vars));
        System.out.println("tpl.nested: [" + render("{{", vars) + "]");
        System.out.println("tpl.empty: [" + render("", vars) + "]");
        System.out.println("tpl.backToBack: " + render("{{player}}{{player}}", vars));
        System.out.println("tpl.defaultEmpty: [" + render("{{missing|}}", vars) + "]");
        try {
            render("value is {{nope}}", vars);
            System.out.println("tpl.missing: none");
        } catch (AppTextMissing e) {
            System.out.println("tpl.missing.class: " + e.getClass().getSimpleName());
            System.out.println("tpl.missing.message: " + e.getMessage());
        }
        try {
            render("{{a}}{{b|d}}", new LinkedHashMap<>());
            System.out.println("tpl.missing2: none");
        } catch (AppTextMissing e) {
            System.out.println("tpl.missing2.class: " + e.getClass().getSimpleName());
        }
        System.out.println("tpl.stable: " + (render("{{player}}={{score}}", vars)
                .equals(render("{{player}}={{score}}", vars))));

        System.out.println("plural.c0: " + plural(0, "block", "blocks"));
        System.out.println("plural.c1: " + plural(1, "block", "blocks"));
        System.out.println("plural.c2: " + plural(2, "block", "blocks"));
        System.out.println("plural.neg: " + plural(-3, "wolf", "wolves"));
        System.out.println("plural.w0: " + pluralWords(0, "item", "items"));
        System.out.println("plural.w1: " + pluralWords(1, "item", "items"));
        System.out.println("plural.w7: " + pluralWords(7, "item", "items"));

        String painted = AppTextColour.paint("&aHello &lbold&r plain");
        System.out.println("colour.coded: " + code(painted));
        System.out.println("colour.strip: " + AppTextColour.strip(painted));
        System.out.println("colour.unknown: " + code(AppTextColour.paint("&z and &")));
        System.out.println("colour.empty: " + code(AppTextColour.paint("")));
        System.out.println("colour.plain: " + AppTextColour.strip("nothing to strip"));

        String prose = "the quick brown fox jumps over the lazy dog again and again";
        int[] widths = { 10, 12, 23, 80, 0, -4 };
        for (int width : widths) {
            List<String> lines = wrap(prose, width);
            System.out.println(f("wrap.%d.count: %d", width, lines.size()));
            for (int k = 0; k < lines.size(); k++) {
                System.out.println(f("wrap.%d.line%d: %s", width, k, lines.get(k)));
            }
        }
        List<String> empty = wrap("", 10);
        System.out.println("wrap.empty.count: " + empty.size());
        System.out.println("wrap.empty.line0: [" + empty.get(0) + "]");
        List<String> longWord = wrap("antidisestablishmentarianism x", 5);
        System.out.println("wrap.longWord.count: " + longWord.size());
        for (int k = 0; k < longWord.size(); k++) {
            System.out.println(f("wrap.longWord.line%d: %s", k, longWord.get(k)));
        }

        AppTextTable table = new AppTextTable()
                .column(10, AppTextTable.LEFT)
                .column(6, AppTextTable.RIGHT);
        List<String[]> rows = new ArrayList<>();
        rows.add(new String[] { "name", "score" });
        rows.add(new String[] { "Notch", "17" });
        rows.add(new String[] { "a very long name here", "999999" });
        rows.add(new String[] { "short" });
        int n = 0;
        for (String line : table.render(rows)) {
            System.out.println("table.line" + n + ": " + line);
            n++;
        }
        AppTextTable wide = new AppTextTable()
                .column(4, AppTextTable.RIGHT)
                .column(4, AppTextTable.RIGHT);
        for (String line : wide.render(List.<String[]>of(new String[] { "-1", "123456" }))) {
            System.out.println("table.wide: " + line);
        }

        String[][] lev = {
            { "", "" }, { "", "abc" }, { "abc", "" }, { "abc", "abc" },
            { "kitten", "sitting" }, { "saturday", "sunday" },
            { "ab", "ba" }, { "abcdef", "fedcba" },
        };
        for (String[] pair : lev) {
            System.out.println(f("lev.%s.%s: %d", pair[0], pair[1], levenshtein(pair[0], pair[1])));
        }
        System.out.println("lev.capSame: " + levenshteinWithin("kitten", "kitten", 2));
        System.out.println("lev.capHit: " + levenshteinWithin("kitten", "sitting", 2));
        System.out.println("lev.capLen: " + levenshteinWithin("a", "abcdefghij", 2));
        System.out.println("lev.capExact: " + (levenshteinWithin("flaw", "lawn", 2)
                == levenshtein("flaw", "lawn")));

        String[] before = { "the", "cat", "sat", "on", "mat" };
        String[] after = { "the", "dog", "sat", "down", "on", "mat" };
        for (String token : diffWords(before, after)) {
            System.out.println("diff.op: " + token);
        }
        for (String token : diffWords(before, before)) {
            System.out.println("diff.same: " + token);
        }
        for (String token : diffWords(new String[0], after)) {
            System.out.println("diff.insert: " + token);
        }
        for (String token : diffWords(before, new String[0])) {
            System.out.println("diff.delete: " + token);
        }
        System.out.println("diff.unicode: " + code("naïve café stra\u00dfe \u4e16\u754c"));

        long totalDistance = 0;
        for (String[] pair : lev) {
            totalDistance += levenshtein(pair[0], pair[1]);
        }
        System.out.println("summary.levTotal: " + totalDistance);
        int wrappedLines = 0;
        for (int width : widths) {
            wrappedLines += wrap(prose, width).size();
        }
        System.out.println("summary.wrappedLines: " + wrappedLines);
        System.out.println("summary.done: 1");
    }
}