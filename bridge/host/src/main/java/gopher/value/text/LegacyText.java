package gopher.value.text;

import java.net.URI;
import java.net.URISyntaxException;
import java.util.ArrayList;
import java.util.HexFormat;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Objects;
import java.util.regex.MatchResult;
import java.util.regex.Matcher;
import java.util.regex.Pattern;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.TextComponent;
import net.kyori.adventure.text.event.ClickEvent;
import net.kyori.adventure.text.format.NamedTextColor;
import net.kyori.adventure.text.format.Style;
import net.kyori.adventure.text.format.TextColor;
import net.kyori.adventure.text.format.TextDecoration;

/** Text with section signs. A colour ends all formats, so names and lore written this way are not italic. */
public final class LegacyText {
    private static final char SECTION = '\u00a7';
    private static final char HEX = 'x';
    private static final int HEX_LENGTH = 14;
    private static final int HEX_COLOR_DIGITS = 6;
    private static final HexFormat HEX_DIGITS = HexFormat.of().withUpperCase();
    private static final String COLOR_CODES = "0123456789abcdef";
    private static final List<NamedTextColor> COLORS = List.of(
            NamedTextColor.BLACK, NamedTextColor.DARK_BLUE, NamedTextColor.DARK_GREEN, NamedTextColor.DARK_AQUA,
            NamedTextColor.DARK_RED, NamedTextColor.DARK_PURPLE, NamedTextColor.GOLD, NamedTextColor.GRAY,
            NamedTextColor.DARK_GRAY, NamedTextColor.BLUE, NamedTextColor.GREEN, NamedTextColor.AQUA,
            NamedTextColor.RED, NamedTextColor.LIGHT_PURPLE, NamedTextColor.YELLOW, NamedTextColor.WHITE);
    private static final Map<Character, TextDecoration> FORMATS = Map.of(
            'l', TextDecoration.BOLD, 'o', TextDecoration.ITALIC, 'n', TextDecoration.UNDERLINED,
            'm', TextDecoration.STRIKETHROUGH, 'k', TextDecoration.OBFUSCATED);
    /** The same formats without their codes. */
    private static final TextDecoration[] DECORATIONS = FORMATS.values().toArray(TextDecoration[]::new);
    /** The order in which the codes are written. */
    private static final String FORMAT_CODES = "lonmk";
    private static final Style RESET = Style.style().decorations(
            Map.of(TextDecoration.BOLD, TextDecoration.State.FALSE, TextDecoration.ITALIC, TextDecoration.State.FALSE,
                    TextDecoration.UNDERLINED, TextDecoration.State.FALSE,
                    TextDecoration.STRIKETHROUGH, TextDecoration.State.FALSE,
                    TextDecoration.OBFUSCATED, TextDecoration.State.FALSE)).build();

    /** Something with a dot and letters behind it, up to the next space. A mark at the end belongs to the sentence. */
    private static final Pattern LINK =
            Pattern.compile("(https?://)?[-\\w.]{2,}\\.[a-z]{2,4}\\S*?(?=[.?!,;:]?(?:\\s|$))", Pattern.CASE_INSENSITIVE);

    private LegacyText() {}

    /** With addresses that players can click on. */
    public static Component parse(String text) {
        return parse(text, true);
    }

    /** Its lines without the empty ones. A colour goes on in the next line. */
    static List<Component> lines(String text) {
        if (text.indexOf('\n') < 0) {
            return List.of(parse(text));
        }
        List<Component> lines = new ArrayList<>();
        Pen pen = new Pen();
        for (String line : text.split("\n")) {
            if (!line.isEmpty()) {
                lines.add(parse(line, pen, true));
            }
        }
        return lines.isEmpty() ? List.of(Component.empty()) : lines;
    }

    public static Component parse(String text, boolean linked) {
        return parse(text, new Pen(), linked);
    }

    private static Component parse(String text, Pen pen, boolean linked) {
        TextComponent.Builder root = Component.text();
        int start = 0;
        int i = 0;
        while (i < text.length()) {
            int length = codeLength(text, i);
            if (length == 0) {
                i++;
                continue;
            }
            append(root, text.substring(start, i), pen.style, linked);
            pen.read(text.substring(i, i + length).toLowerCase(Locale.ROOT));
            i += length;
            start = i;
        }
        append(root, text.substring(start), pen.style, linked);
        if (start == text.length() && start > 0) { // plugins expect to read the codes at the end again
            root.append(Component.text("", pen.style));
        }
        return root.asComponent();
    }

    private static void append(TextComponent.Builder root, String text, Style style, boolean linked) {
        int start = 0;
        if (linked && text.indexOf('.') > 0) {
            for (Matcher link = LINK.matcher(text); link.find(); start = link.end()) {
                append(root, text.substring(start, link.start()), style);
                append(root, link.group(), opening(style, link));
            }
        }
        append(root, text.substring(start), style);
    }

    private static void append(TextComponent.Builder root, String text, Style style) {
        if (!text.isEmpty()) {
            root.append(Component.text(text, style));
        }
    }

    /** No client would open what is no address. */
    private static Style opening(Style style, MatchResult link) {
        String address = link.group(1) == null ? "http://" + link.group() : link.group();
        try {
            return style.clickEvent(ClickEvent.openUrl(new URI(address).toString()));
        } catch (URISyntaxException e) {
            return style;
        }
    }

    private static int codeLength(String text, int position) {
        if (text.charAt(position) != SECTION || position + 1 == text.length()) {
            return 0;
        }
        char code = Character.toLowerCase(text.charAt(position + 1));
        if (code == HEX) {
            return isHex(text, position) ? HEX_LENGTH : 0;
        }
        return code == 'r' || COLOR_CODES.indexOf(code) >= 0 || FORMATS.containsKey(code) ? 2 : 0;
    }

    /** A free colour is written as x and its six digits, each behind a section sign. */
    private static boolean isHex(String text, int position) {
        if (position + HEX_LENGTH > text.length()) {
            return false;
        }
        for (int i = position + 2; i < position + HEX_LENGTH; i += 2) {
            if (text.charAt(i) != SECTION || Character.digit(text.charAt(i + 1), 16) < 0) {
                return false;
            }
        }
        return true;
    }

    /**
     * What the codes so far have come to. Items keep every format that is switched off by name, so names from other
     * servers are only equal to new ones if both say no more than this: the first colour ends all formats, as any free
     * one does, and those behind it end italics and what was on.
     */
    private static final class Pen {
        private Style style = Style.empty();
        private boolean hasReset;

        void read(String code) {
            char kind = code.charAt(1);
            if (kind == HEX) {
                style = RESET.color(TextColor.color(Integer.parseInt(code.substring(2).replace("" + SECTION, ""), 16)));
            } else if (FORMATS.containsKey(kind)) {
                style = style.decoration(FORMATS.get(kind), true);
            } else {
                style = (hasReset ? ended() : RESET).color(kind == 'r' ? null : COLORS.get(COLOR_CODES.indexOf(kind)));
                hasReset = true;
            }
        }

        private Style ended() {
            Style.Builder ended = Style.style().decoration(TextDecoration.ITALIC, false);
            for (TextDecoration format : FORMATS.values()) {
                if (style.hasDecoration(format)) {
                    ended.decoration(format, false);
                }
            }
            return ended.build();
        }
    }

    public static String printListName(Component component) {
        Printer printer = new Printer();
        printer.listName(component);
        return printer.out.toString();
    }

    public static String print(Component component) {
        Printer printer = new Printer();
        printer.print(component, Style.empty());
        return printer.out.toString();
    }

    /** The six digits of a colour. */
    static String hex(TextColor color) {
        return HEX_DIGITS.toHexDigits(color.value(), HEX_COLOR_DIGITS);
    }

    private static final class Printer {
        private final StringBuilder out = new StringBuilder();
        private Style current = Style.empty();

        void print(Component component, Style inherited) {
            Style style = component.style().merge(inherited, Style.Merge.Strategy.IF_ABSENT_ON_TARGET);
            boolean coloured = component.style().color() != null;
            if (component instanceof TextComponent text && text.content().isEmpty()) {
                if (coloured || isFormatted(component)) {
                    printCodes(style, coloured);
                    current = style;
                }
            } else {
                boolean[] first = {coloured};
                English.FLATTENER.flatten(component.children(List.of()), part -> {
                    append(part, style, first[0]);
                    first[0] &= part.isEmpty();
                });
            }
            component.children().forEach(child -> print(child, style));
        }

        // List names repeat codes for each part, including a trailing colour.
        void listName(Component component) {
            Style style = component.style();
            if (component instanceof TextComponent text) {
                listPart(text.content(), style);
            } else {
                English.FLATTENER.flatten(component.children(List.of()), part -> listPart(part, style));
            }
            component.children().forEach(this::listName);
        }

        private boolean formatted;

        private void listPart(String text, Style style) {
            if (style.color() != null || formatted && !text.isEmpty()) {
                printColor(style.color());
            }
            formatted = style.color() != null;
            for (int i = 0; i < FORMAT_CODES.length(); i++) {
                char code = FORMAT_CODES.charAt(i);
                if (style.hasDecoration(FORMATS.get(code))) {
                    out.append(SECTION).append(code);
                    formatted = true;
                }
            }
            out.append(text);
        }

        private void append(String text, Style style, boolean coloured) {
            if (!text.isEmpty()) {
                printCodes(style, coloured);
                current = style;
                out.append(text);
            }
        }

        /** When a part has a colour of its own and yet looks like the one before, somebody wrote the same colour twice. */
        private void printCodes(Style style, boolean coloured) {
            boolean same = !(coloured && looksAlike(style, current)) && Objects.equals(style.color(), current.color());
            for (TextDecoration format : DECORATIONS) {
                same &= style.hasDecoration(format) || !current.hasDecoration(format);
            }
            boolean restarts = !same || isReset(style) && !isReset(current) && style.color() == null;
            if (restarts) {
                printColor(style.color());
            }
            for (int i = 0; i < FORMAT_CODES.length(); i++) {
                TextDecoration format = FORMATS.get(FORMAT_CODES.charAt(i));
                if (style.hasDecoration(format) && (restarts || !current.hasDecoration(format))) {
                    out.append(SECTION).append(FORMAT_CODES.charAt(i));
                }
            }
        }

        /** A link begins a new part without a colour of its own. */
        private static boolean looksAlike(Style one, Style other) {
            for (TextDecoration format : DECORATIONS) {
                if (one.hasDecoration(format) != other.hasDecoration(format)) {
                    return false;
                }
            }
            return Objects.equals(one.color(), other.color()) && Objects.equals(one.clickEvent(), other.clickEvent());
        }

        private static boolean isFormatted(Component component) {
            for (TextDecoration format : DECORATIONS) {
                if (component.hasDecoration(format)) {
                    return true;
                }
            }
            return false;
        }

        private static boolean isReset(Style style) {
            for (TextDecoration format : DECORATIONS) {
                if (style.decoration(format) == TextDecoration.State.NOT_SET) {
                    return false;
                }
            }
            return true;
        }

        private void printColor(TextColor color) {
            if (color == null) {
                out.append(SECTION).append('r');
            } else if (color instanceof NamedTextColor named) {
                out.append(SECTION).append(COLOR_CODES.charAt(COLORS.indexOf(named)));
            } else {
                out.append(SECTION).append(HEX);
                String digits = hex(color);
                for (int i = 0; i < digits.length(); i++) {
                    out.append(SECTION).append(digits.charAt(i));
                }
            }
        }
    }
}
