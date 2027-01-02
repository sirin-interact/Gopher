import java.text.Bidi;
import java.text.BreakIterator;
import java.text.ChoiceFormat;
import java.text.Collator;
import java.text.DateFormat;
import java.text.DecimalFormatSymbols;
import java.text.DecimalFormat;
import java.text.Normalizer;
import java.text.RuleBasedCollator;
import java.text.NumberFormat;
import java.text.ParsePosition;
import java.text.SimpleDateFormat;
import java.util.Calendar;
import java.util.Currency;
import java.util.GregorianCalendar;
import java.util.Locale;
import java.util.TimeZone;

/** Parts of java.text and java.util.Locale that Minecraft plugins use for text. */
public class LibText {
    static final String[] LOCALES = {"en", "de", "fr", "sv", "ja", "th", "root"};
    static final String[] TAGS = {"en", "de", "th"};

    public static void main(String[] args) {
        collators();
        boundaries();
        normalization();
        numbers();
        dates();
        choices();
        bidi();
        formatting();
        locales();
        currencies();
    }

    static String f(String fmt, Object... args) {
        return String.format(Locale.ROOT, fmt, args);
    }

    static void collators() {
        String[][] pairs = {
            {"a", "B"}, {"B", "a"}, {"a", "a"}, {"é", "e"}, {"e", "é"}, {"ß", "ss"}, {"ss", "ß"},
            {"ä", "z"}, {"z", "ä"}, {"a", "ä"}, {" ", "a"}, {"", "a"}, {"a", ""}, {"", ""},
            {"aa", "ab"}, {"ab", "aa"}, {"ba", "ab"}, {"Ärger", "arger"}, {"ch", "sch"},
        };
        for (String tag : LOCALES) {
            Collator collator = Collator.getInstance(new Locale.Builder().setLanguageTag(tag).build());
            StringBuilder out = new StringBuilder();
            for (String[] pair : pairs) {
                out.append(collator.compare(pair[0], pair[1]));
                out.append(" ");
            }
            System.out.println("collate " + tag + ": " + out.toString().trim());
            System.out.println("collator " + tag + ": strength " + collator.getStrength()
                    + " rules " + (collator instanceof RuleBasedCollator)
                    + " equals " + collator.equals(Collator.getInstance(new Locale.Builder().setLanguageTag(tag).build())));
        }
        Collator primary = Collator.getInstance(Locale.ROOT);
        primary.setStrength(Collator.PRIMARY);
        System.out.println("primary strength: " + primary.getStrength() + " " + primary.compare("a", "A") + " " + primary.compare("e", "é"));
        Collator secondary = Collator.getInstance(Locale.ROOT);
        secondary.setStrength(Collator.SECONDARY);
        System.out.println("secondary strength: " + secondary.getStrength() + " " + secondary.compare("a", "A") + " " + secondary.compare("e", "é"));
        Collator full = Collator.getInstance(Locale.ROOT);
        full.setStrength(Collator.IDENTICAL);
        System.out.println("identical strength: " + full.getStrength() + " " + full.compare("a", "A") + " " + full.compare("e", "é"));
        System.out.println("strength bounds: " + Collator.PRIMARY + " " + Collator.SECONDARY + " " + Collator.TERTIARY + " " + Collator.IDENTICAL);
        System.out.println("available collators: " + Collator.getAvailableLocales().length);
    }

    static String text(String key) {
        switch (key) {
            case "latin": return "Das ist ein Satz. Zwei Sätze, drei! Vier? Fünf.";
            case "empty": return "";
            case "noSpace": return "aaaa";
            case "mixed": return "한글과 English, 日本語 mixed.";
            case "arabic": return "مرحبا بالعالم. هذا نص.";
            case "digits": return "Preis 1.234,56 und 42 Stück.";
            default: return key;
        }
    }

    static BreakIterator instance(String name) {
        switch (name) {
            case "WORD": return BreakIterator.getWordInstance(Locale.ROOT);
            case "SENTENCE": return BreakIterator.getSentenceInstance(Locale.ROOT);
            case "LINE": return BreakIterator.getLineInstance(Locale.ROOT);
            default: return BreakIterator.getCharacterInstance(Locale.ROOT);
        }
    }

    static void boundaries() {
        String[] keys = {"latin", "empty", "mixed", "arabic"};
        String[] names = {"CHARACTER", "WORD", "SENTENCE", "LINE"};
        for (String key : keys) {
            String value = text(key);
            for (String name : names) {
                BreakIterator iterator = instance(name);
                iterator.setText(value);
                StringBuilder out = new StringBuilder();
                int count = 0;
                int at = iterator.first();
                while (at != BreakIterator.DONE && count < 12) {
                    out.append(at);
                    out.append(" ");
                    at = iterator.next();
                    count++;
                }
                System.out.println("break " + key + " " + name + ": " + out.toString().trim() + " done "
                        + (at == BreakIterator.DONE) + " boundary "
                        + (count < value.length() ? iterator.isBoundary(count) : "<last>"));
            }
            BreakIterator character = BreakIterator.getCharacterInstance(Locale.ROOT);
            character.setText(value);
            StringBuilder out = new StringBuilder();
            int start = character.first();
            for (int at = character.next(); at != BreakIterator.DONE; at = character.next()) {
                out.append("<").append(value, start, at).append(">");
                start = at;
            }
            System.out.println("graphemes " + key + ": " + (start == value.length()) + " " + out.toString());
            BreakIterator word = BreakIterator.getWordInstance(new Locale.Builder().setLanguageTag("de").build());
            word.setText(value);
            int from = word.first();
            int end = word.next();
            StringBuilder words = new StringBuilder();
            int guard = 0;
            while (end != BreakIterator.DONE && guard++ < 6) {
                words.append("[").append(value, from, end).append("]");
                from = end;
                end = word.next();
            }
            System.out.println("words " + key + ": " + words.toString() + " rest " + (end == BreakIterator.DONE));
        }
        System.out.println("break instances: " + (BreakIterator.getCharacterInstance(Locale.ROOT).getClass().getSimpleName())
                + " " + (BreakIterator.getWordInstance(Locale.ROOT).getClass().getSimpleName())
                + " " + (BreakIterator.getSentenceInstance(Locale.ROOT).getClass().getSimpleName())
                + " " + (BreakIterator.getLineInstance(Locale.ROOT).getClass().getSimpleName()));
    }

    static String first(String text) {
        return text.isEmpty() ? "<empty>" : f("%04X", Integer.valueOf(text.codePointAt(0)));
    }

    static void normalization() {
        String[] inputs = {
            "", "A", "A" + new String(Character.toChars(0x030A)), "é", "e" + new String(Character.toChars(0x0301)),
            "ﬁ", "①", "Ⅻ", "한", "\uD83D\uDE00", "e" + new String(Character.toChars(0x0301)) + "́",
            "A" + new String(Character.toChars(0x030A)) + new String(Character.toChars(0x0301)),
            "　", "\u00A0", "\u200B",
        };
        Normalizer.Form[] forms = {Normalizer.Form.NFC, Normalizer.Form.NFD, Normalizer.Form.NFKC, Normalizer.Form.NFKD};
        for (String input : inputs) {
            StringBuilder out = new StringBuilder();
            for (Normalizer.Form form : forms) {
                String result = Normalizer.normalize(input, form);
                out.append(Normalizer.isNormalized(result, form));
                out.append(" ");
            }
            StringBuilder codes = new StringBuilder();
            for (int i = 0; i < input.length(); i++) {
                if (codes.length() > 0) codes.append(" ");
                codes.append(f("%04X", Integer.valueOf(input.charAt(i))));
            }
            System.out.println("normalize input: " + codes.toString() + " len " + input.length()
                    + " cp " + input.codePointCount(0, input.length())
                    + " normalized " + out.toString().trim()
                    + " nfcEq " + Normalizer.isNormalized(input, Normalizer.Form.NFC)
                    + " nfdEq " + Normalizer.isNormalized(input, Normalizer.Form.NFD));
            String nfd = Normalizer.normalize(input, Normalizer.Form.NFD);
            StringBuilder decomposed = new StringBuilder();
            for (int i = 0; i < nfd.length(); i++) {
                if (decomposed.length() > 0) decomposed.append(" ");
                decomposed.append(f("%04X", Integer.valueOf(nfd.charAt(i))));
            }
            String nfc = Normalizer.normalize(nfd, Normalizer.Form.NFC);
            StringBuilder recomposed = new StringBuilder();
            for (int i = 0; i < nfc.length(); i++) {
                if (recomposed.length() > 0) recomposed.append(" ");
                recomposed.append(f("%04X", Integer.valueOf(nfc.charAt(i))));
            }
            System.out.println("normalize round " + first(input) + ": " + decomposed.toString()
                    + " -> " + recomposed.toString() + " equal " + input.equals(Normalizer.normalize(nfc, Normalizer.Form.NFC)));
        }
        try {
            Normalizer.normalize(null, Normalizer.Form.NFC);
            System.out.println("normalize null: no exception");
        } catch (Exception e) {
            System.out.println("normalize null: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage()));
        }
        try {
            System.out.println("normalize form: " + Normalizer.normalize("A", null));
        } catch (Exception e) {
            System.out.println("normalize form: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage()));
        }
        System.out.println("normalize empty: " + f("%d", Normalizer.normalize("", Normalizer.Form.NFKC).length()));
    }

    static void numbers() {
        double[] values = {0.0, -0.0, 1.0, -1.0, 0.5, 1234.5678, 1.0E20, 1.0E-20, 42.0, Double.NaN,
            Double.POSITIVE_INFINITY, Double.NEGATIVE_INFINITY, Double.MAX_VALUE, Double.MIN_VALUE};
        for (String tag : LOCALES) {
            Locale locale = new Locale.Builder().setLanguageTag(tag).build();
            DecimalFormat format = (DecimalFormat) NumberFormat.getNumberInstance(locale);
            StringBuilder out = new StringBuilder();
            for (double value : values) {
                out.append("[").append(format.format(Double.valueOf(value))).append("]");
            }
            System.out.println("number " + tag + ": " + out.toString()
                    + " max " + format.getMaximumFractionDigits() + " " + format.getMinimumIntegerDigits()
                    + " grouping " + format.getGroupingSize() + " " + format.isGroupingUsed()
                    + " rounding " + format.getRoundingMode()
                    + " symbols " + format.getDecimalFormatSymbols().getDecimalSeparator()
                    + f("%c", format.getDecimalFormatSymbols().getGroupingSeparator()));
        }
        for (String tag : LOCALES) {
            Locale locale = new Locale.Builder().setLanguageTag(tag).build();
            StringBuilder percent = new StringBuilder();
            for (double value : new double[] {0.25, -0.0, 12.0, Double.NaN}) {
                percent.append("[").append(NumberFormat.getPercentInstance(locale).format(Double.valueOf(value))).append("]");
            }
            StringBuilder integer = new StringBuilder();
            for (long value : new long[] {0L, -7L, Long.MAX_VALUE, Long.MIN_VALUE}) {
                integer.append("[").append(NumberFormat.getIntegerInstance(locale).format(Long.valueOf(value))).append("]");
            }
            System.out.println("percent " + tag + ": " + percent.toString()
                    + " integer: " + integer.toString()
                    + " class " + NumberFormat.getIntegerInstance(locale).getClass().getSimpleName());
        }
        DecimalFormat decimal = (DecimalFormat) NumberFormat.getNumberInstance(Locale.ROOT);
        System.out.println("pattern root: " + decimal.toPattern() + " " + decimal.isGroupingUsed());
        decimal.applyPattern("#,##0.000;-#,##0.000");
        System.out.println("pattern apply: " + decimal.toPattern() + " " + decimal.format(1234.5) + " " + decimal.format(-1234.5));
        decimal.setMinimumFractionDigits(4);
        decimal.setMaximumFractionDigits(6);
        decimal.setGroupingUsed(true);
        System.out.println("pattern digits: " + decimal.format(1.5) + " " + decimal.format(1234567.891) + " " + decimal.getMaximumFractionDigits());
        ParsePosition parse = new ParsePosition(0);
        System.out.println("parse good: " + decimal.parse("12,345.6", parse) + " " + parse.getIndex() + " " + parse.getErrorIndex());
        ParsePosition bad = new ParsePosition(0);
        Object failed = decimal.parse("12x", bad);
        System.out.println("parse bad: " + failed + " " + bad.getIndex() + " " + bad.getErrorIndex());
        ParsePosition empty = new ParsePosition(0);
        Object none = decimal.parse("", empty);
        System.out.println("parse empty: " + none + " " + empty.getIndex() + " " + empty.getErrorIndex());
        ParsePosition negative = new ParsePosition(5);
        System.out.println("parse offset: " + (negative.getIndex()) + " " + decimal.parse("x 42", negative) + " " + negative.getIndex());
        try {
            DecimalFormat broken = (DecimalFormat) NumberFormat.getInstance(Locale.ROOT);
            broken.applyPattern("###0.##");
            System.out.println("pattern broken: " + broken.format(1.0));
        } catch (Exception e) {
            System.out.println("pattern broken: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage()));
        }
        DecimalFormatSymbols symbols = decimal.getDecimalFormatSymbols();
        System.out.println("symbols: " + symbols.getZeroDigit() + " " + symbols.getDecimalSeparator() + " "
                + symbols.getGroupingSeparator() + " " + symbols.getMinusSign() + " " + symbols.getInfinity()
                + " " + symbols.getNaN() + " " + symbols.getPercent());
        System.out.println("formatting doubles: " + String.format(Locale.ROOT, "%f %g %.2e %d %s", -0.0, 1.0 / 3.0, 1234.5, Long.MAX_VALUE, "x"));
        System.out.println("formatting numbers: " + String.format(Locale.ROOT, "%,.2f %,.0f %d %b %c %%", 1234.5678, 2.5, 42, Boolean.TRUE, 'a'));
        System.out.println("formatting specials: " + String.format(Locale.ROOT, "%f %f %f %s", Double.NaN, Double.POSITIVE_INFINITY, Double.NEGATIVE_INFINITY, null));
        System.out.println("formatting flags: " + String.format(Locale.ROOT, "%(d %(f %+d % d %<s-%d", 5, -5.5, -7, 9, 9));
        System.out.println("formatting width: " + f("[%8d][%-8d][%08d][%.3f]", 42, 42, 42, 3.14159));
    }

    static GregorianCalendar calendar(long millis) {
        GregorianCalendar calendar = new GregorianCalendar(TimeZone.getTimeZone("UTC"), Locale.ROOT);
        calendar.setTimeInMillis(millis);
        return calendar;
    }

    // 2024-02-29T13:45:67.891Z, taken from a fixed instant so that no clock is read.
    static GregorianCalendar moment() {
        GregorianCalendar calendar = calendar(1709214367891L);
        calendar.setLenient(false);
        return calendar;
    }

    static void dates() {
        GregorianCalendar calendar = moment();
        int[] styles = {DateFormat.SHORT, DateFormat.MEDIUM, DateFormat.LONG, DateFormat.FULL};
        for (String tag : TAGS) {
            Locale locale = new Locale.Builder().setLanguageTag(tag).build();
            for (int style : styles) {
                DateFormat format = DateFormat.getDateTimeInstance(style, style, locale);
                format.setTimeZone(TimeZone.getTimeZone("UTC"));
                System.out.println("date " + tag + " " + style + ": " + format.format(calendar.getTime())
                        + " " + format.getClass().getSimpleName() + " len " + format.format(calendar.getTime()).length());
            }
            DateFormat time = DateFormat.getTimeInstance(DateFormat.MEDIUM, locale);
            time.setTimeZone(TimeZone.getTimeZone("UTC"));
            DateFormat date = DateFormat.getDateInstance(DateFormat.MEDIUM, locale);
            date.setTimeZone(TimeZone.getTimeZone("UTC"));
            System.out.println("date parts " + tag + ": " + time.format(calendar.getTime()) + " " + date.format(calendar.getTime())
                    + " " + date.getClass().getSimpleName());
        }
        for (String tag : TAGS) {
            Locale locale = new Locale.Builder().setLanguageTag(tag).build();
            SimpleDateFormat format = (SimpleDateFormat) DateFormat.getDateInstance(DateFormat.MEDIUM, locale);
            System.out.println("date pattern " + tag + ": " + format.toPattern() + " " + format.toLocalizedPattern());
            format.applyPattern("yyyy年MM月dd日 EE HH:mm:ss z");
            format.setTimeZone(TimeZone.getTimeZone("UTC"));
            String stamp = format.format(calendar.getTime());
            ParsePosition parsed = new ParsePosition(0);
            Object back = format.parse(stamp, parsed);
            System.out.println("date reparsed " + tag + ": " + stamp + " -> " + (back == null ? "null" : back.toString())
                    + " index " + parsed.getIndex() + " error " + parsed.getErrorIndex());
            ParsePosition broken = new ParsePosition(0);
            Object failed = format.parse("not a date", broken);
            System.out.println("date failed " + tag + ": " + failed + " index " + broken.getIndex() + " error " + broken.getErrorIndex());
        }
        SimpleDateFormat fixed = new SimpleDateFormat("yyyy-MM-dd'T'HH:mm:ss.SSSXXX", Locale.ROOT);
        fixed.setTimeZone(TimeZone.getTimeZone("UTC"));
        String stamp = fixed.format(calendar.getTime());
        System.out.println("date fixed: " + stamp + " millis " + calendar.getTimeInMillis()
                + " " + calendar.getTime().getTime() + " roundtrip " + stamp.equals(fixed.format(parse(stamp, fixed))));
        fixed.applyPattern("yyyy-MM-dd");
        System.out.println("date fixed day: " + fixed.format(calendar.getTime()) + " " + fixed.format(parse("2000-01-02", fixed)));
        GregorianCalendar leap = calendar(-2203891200000L);
        System.out.println("date lenient: " + fixed.format(leap.getTime()) + " isLenient " + leap.isLenient()
                + " " + leap.get(Calendar.YEAR) + " " + leap.get(Calendar.MONTH));
        leap.add(Calendar.DAY_OF_MONTH, 1);
        System.out.println("date rolling: " + fixed.format(leap.getTime()) + " " + leap.get(Calendar.DAY_OF_MONTH));
        GregorianCalendar era = calendar(1704067200000L);
        System.out.println("date era: " + era.get(Calendar.ERA) + " " + era.get(Calendar.YEAR) + " "
                + era.get(Calendar.WEEK_OF_YEAR) + " " + era.getFirstDayOfWeek() + " " + era.getMinimum(Calendar.DAY_OF_MONTH));
        era.add(Calendar.DAY_OF_MONTH, -1);
        System.out.println("date before: " + era.getTimeInMillis() + " " + fixed.format(era.getTime()));
        era.roll(Calendar.DAY_OF_MONTH, 40);
        System.out.println("date rolled: " + fixed.format(era.getTime()) + " " + era.get(Calendar.DAY_OF_MONTH));
        System.out.println("date zone: " + TimeZone.getTimeZone("UTC").getID() + " " + TimeZone.getTimeZone("No/Where").getID()
                + " " + moment().getTimeZone().getDisplayName(Locale.ROOT));
        System.out.println("date available: " + DateFormat.getAvailableLocales().length + " " + (DateFormat.getDateTimeInstance().getClass().getSimpleName()));
    }

    static java.util.Date parse(String text, SimpleDateFormat format) {
        ParsePosition position = new ParsePosition(0);
        java.util.Date date = format.parse(text, position);
        return date == null ? moment().getTime() : date;
    }

    static void choices() {
        String[] patterns = {
            "0#none|1#one|2#many", "-1.0<zero|0.0#none|100.0<hundred|200.0#two-hundred",
            "a", "0#zero|1.7976931348623157E308#max", "-0.0#none|0.0#zero|1.0#one",
            "5#five|10#ten|15<fifteen", "1.5#x", "0<x|1<y",
        };
        for (String pattern : patterns) {
            try {
                ChoiceFormat format = new ChoiceFormat(pattern);
                StringBuilder out = new StringBuilder();
                double[] probes = {Double.NEGATIVE_INFINITY, -100.0, -0.0, 0.0, 0.5, 1.0, 1.5, 2.0, 100.0, 150.0, 250.0, Double.POSITIVE_INFINITY, Double.NaN};
                for (double probe : probes) {
                    out.append("[").append(format.format(Double.valueOf(probe))).append("]");
                }
                System.out.println("choice " + pattern + ": " + out.toString() + " pattern " + format.toPattern()
                        + " zero " + format.format(Double.valueOf(0.0)));
            } catch (Exception e) {
                System.out.println("choice " + pattern + ": " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage()));
            }
        }
        ChoiceFormat built = new ChoiceFormat(new double[] {0.0, 1.0, 5.0}, new String[] {"none", "one", "some"});
        System.out.println("choice built: " + built.format(0.0) + " " + built.format(1.0) + " " + built.format(3.0) + " " + built.toPattern());
        built.applyPattern("1#a|2#b");
        System.out.println("choice applied: " + built.toPattern() + " " + built.format(1.0) + " " + built.format(5.0));
        try {
            new ChoiceFormat("");
            System.out.println("choice empty: no exception");
        } catch (Exception e) {
            System.out.println("choice empty: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage()));
        }
        try {
            new ChoiceFormat("x");
            System.out.println("choice bad: no exception");
        } catch (Exception e) {
            System.out.println("choice bad: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage()));
        }
        try {
            System.out.println("choice null: " + new ChoiceFormat((String) null).format(3.0));
        } catch (Exception e) {
            System.out.println("choice null: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage()));
        }
        System.out.println("choice equal: " + built.equals(new ChoiceFormat(built.toPattern()))
                + " " + built.clone().equals(built));
        ChoiceFormat number = new ChoiceFormat(new double[] {1.0, 2.0}, new String[] {"a", "b"});
        ParsePosition position = new ParsePosition(0);
        Object parsed = number.parse("b", position);
        System.out.println("choice parse: " + parsed + " index " + position.getIndex() + " error " + position.getErrorIndex());
        ParsePosition missing = new ParsePosition(0);
        Object gone = number.parse("z", missing);
        System.out.println("choice parse missing: " + gone + " index " + missing.getIndex() + " error " + missing.getErrorIndex());
        ParsePosition plain = new ParsePosition(0);
        System.out.println("choice parse number: " + number.parse("2", plain) + " index " + plain.getIndex());
    }

    static String hex(String text) {
        char[] buffer = new char[text.length()];
        text.getChars(0, text.length(), buffer, 0);
        return hex(buffer);
    }

    static String hex(char[] buffer) {
        StringBuilder out = new StringBuilder();
        for (int i = 0; i < buffer.length; i++) {
            if (out.length() > 0) out.append(" ");
            out.append(f("%04X", Integer.valueOf(buffer[i])));
        }
        return out.length() == 0 ? "<empty>" : out.toString();
    }


    static void bidi() {
        String[] texts = {"abc", "אbcd", "אבג", "א1ב", "אב1בג", "  אב  ", "\uD83D\uDE00א", "א", "123"};
        for (String text : texts) {
            try {
                Bidi run = new Bidi(text, Bidi.DIRECTION_DEFAULT_LEFT_TO_RIGHT);
                int length = run.getLength();
                StringBuilder levels = new StringBuilder();
                for (int at = 0; at < length; at++) {
                    levels.append(run.getLevelAt(at));
                }
                System.out.println("bidi " + hex(text) + ": base " + run.getBaseLevel()
                        + " length " + length + " levels " + levels.toString() + " runs " + run.getRunCount()
                        + " mixed " + run.isMixed() + " left " + run.isLeftToRight() + " right " + run.isRightToLeft()
                        + " baseLeft " + run.baseIsLeftToRight());
                System.out.println("bidi run: " + run.getRunStart(0) + " " + run.getRunLimit(0) + " "
                        + run.getRunLevel(0) + " " + run.getRunLimit(run.getRunCount() - 1)
                        + " " + run.getRunStart(run.getRunCount() - 1));
            } catch (Exception e) {
                System.out.println("bidi " + text.length() + ": " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage()));
            }
        }
        System.out.println("bidi directions: " + Bidi.DIRECTION_LEFT_TO_RIGHT + " " + Bidi.DIRECTION_RIGHT_TO_LEFT
                + " " + Bidi.DIRECTION_DEFAULT_LEFT_TO_RIGHT + " " + Bidi.DIRECTION_DEFAULT_RIGHT_TO_LEFT);
        System.out.println("bidi requires: " + Bidi.requiresBidi("abc".toCharArray(), 0, 3) + " "
                + Bidi.requiresBidi("אב".toCharArray(), 0, 2) + " " + Bidi.requiresBidi("".toCharArray(), 0, 0)
                + " " + Bidi.requiresBidi("ab".toCharArray(), 1, 1));
        try {
            new Bidi("אב", Bidi.DIRECTION_DEFAULT_RIGHT_TO_LEFT);
            System.out.println("bidi default right: no exception");
        } catch (Exception e) {
            System.out.println("bidi default right: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage()));
        }
        try {
            Bidi right = new Bidi("אב", Bidi.DIRECTION_RIGHT_TO_LEFT);
            System.out.println("bidi right: " + right.getBaseLevel() + " " + right.getRunCount() + " " + right.getLevelAt(0));
            Bidi line = right.createLineBidi(0, 2);
            System.out.println("bidi line: " + line.getBaseLevel() + " " + line.getLength() + " " + line.getRunCount());
            Bidi nested = line.createLineBidi(0, 1);
            System.out.println("bidi nested: " + nested.getBaseLevel() + " " + nested.getLength() + " " + nested.getRunLevel(0));
        } catch (Exception e) {
            System.out.println("bidi right: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage()));
        }
        try {
            Bidi empty = new Bidi("", Bidi.DIRECTION_DEFAULT_LEFT_TO_RIGHT);
            System.out.println("bidi empty: " + empty.getBaseLevel() + " " + empty.getLength() + " " + empty.getRunCount());
        } catch (Exception e) {
            System.out.println("bidi empty: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage()));
        }
        try {
            Bidi bad = new Bidi("abc", Bidi.DIRECTION_DEFAULT_RIGHT_TO_LEFT);
            System.out.println("bidi wrong direction: " + bad.getBaseLevel());
        } catch (Exception e) {
            System.out.println("bidi wrong direction: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage()));
        }
        System.out.println("bidi reorder: " + reorder("abc אב"));
        System.out.println("bidi reorder: " + reorder("אבג"));
        System.out.println("bidi toString: " + (new Bidi("אב", Bidi.DIRECTION_DEFAULT_LEFT_TO_RIGHT).toString().length() > 0));
        System.out.println("bidi chars: " + hex("אבג") + " " + hex("abc") + " " + hex(""));
    }

    static String reorder(String text) {
        char[] logical = new char[text.length()];
        text.getChars(0, text.length(), logical, 0);
        Object[] order = new Object[logical.length];
        for (int i = 0; i < logical.length; i++) {
            order[i] = Character.valueOf(logical[i]);
        }
        byte[] levels = new byte[logical.length];
        Bidi run = new Bidi(text, Bidi.DIRECTION_DEFAULT_LEFT_TO_RIGHT);
        for (int i = 0; i < levels.length; i++) {
            levels[i] = (byte) run.getLevelAt(i);
        }
        Bidi.reorderVisually(levels, 0, order, 0, order.length);
        char[] visual = new char[order.length];
        for (int i = 0; i < order.length; i++) {
            visual[i] = ((Character) order[i]).charValue();
        }
        return hex(visual);
    }

    static void formatting() {
        String[] formats = {
            "%,d %,d %.1f %,.2f", "%s,%s %,.3g %d", "%d %d", "%f %f", "%tc", "%tF", "%tT", "%tY-%tm-%td",
            "%1$S and %1$S", "%2$d %1$d", "%#d %#x %#o", "%+d %+f % d % f", "%(d %(f", "%05.2f %-8s %s",
            "%n %n", "%%", "%", "%5b %-5b", "%h", "%s%s%s",
        };
        GregorianCalendar calendar = moment();
        for (String tag : TAGS) {
            Locale locale = new Locale.Builder().setLanguageTag(tag).build();
            for (String format : formats) {
                try {
                    Object[] args = format.contains("t") && format.contains("%t")
                            ? new Object[] {calendar.getTime()}
                            : new Object[] {Integer.valueOf(1234567), Integer.valueOf(42), Double.valueOf(3.14159), "text", calendar.getTime()};
                    System.out.println("format " + tag + " " + format + ": " + String.format(locale, format, args).replace("\n", "\\n").replace("\r", "\\r"));
                } catch (Exception e) {
                    System.out.println("format " + tag + " " + format + ": " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage().length()));
                }
            }
        }
        Locale french = new Locale.Builder().setLanguageTag("fr").build();
        System.out.println("format grouping: " + f("%d|%d|%d", 0, 1234567, -1234567) + " "
                + String.format(french, "%,d", Integer.valueOf(1234567)) + " "
                + String.format(Locale.ROOT, "%,d", Integer.valueOf(1234567)));
        System.out.println("format big: " + String.format(Locale.ROOT, "%d %d %d", Long.MAX_VALUE, Long.MIN_VALUE, Integer.MIN_VALUE));
        System.out.println("format float: " + String.format(Locale.ROOT, "%f %e %g %.0f %.30e", 1e300, 1e-300, 1.0, 0.5, 1.0 / 3.0));
        System.out.println("format chars: " + String.format(Locale.ROOT, "%c %c %c %c", 'a', 65, 0x4E2D, (int) 'x'));
        try {
            System.out.println("format missing: " + String.format(Locale.ROOT, "%d %d", Integer.valueOf(1)));
        } catch (Exception e) {
            System.out.println("format missing: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage().length()));
        }
        try {
            System.out.println("format extra: " + String.format(Locale.ROOT, "%s", Integer.valueOf(1), Integer.valueOf(2)));
        } catch (Exception e) {
            System.out.println("format extra: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage().length()));
        }
        try {
            System.out.println("format bad: " + String.format(Locale.ROOT, "%q", Integer.valueOf(1)));
        } catch (Exception e) {
            System.out.println("format bad: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage().length()));
        }
        try {
            System.out.println("format null: " + String.format(Locale.ROOT, "%d", null));
        } catch (Exception e) {
            System.out.println("format null: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage().length()));
        }
        System.out.println("format locale null: " + String.format(Locale.ROOT, "%s", String.format(french, "%d", Integer.valueOf(7))));
        System.out.println("format width: " + f("[%10s][%-10s][%,d][%,d]", "x", "x", 1234567, 1234567));
    }

    static void locales() {
        Locale[] locales = {
            Locale.ROOT, new Locale("de"), new Locale("de", "CH"), new Locale("de", "CH", "ZH"),
            new Locale("zh", "TW", "_standalone"), Locale.forLanguageTag("sr-Cyrl-RS"),
            new Locale.Builder().setLanguage("en").setRegion("US").setUnicodeLocaleKeyword("kc", "val").build(),
        };
        for (Locale locale : locales) {
            System.out.println("locale " + locale.toLanguageTag() + ": " + locale.getLanguage() + " " + locale.getCountry()
                    + " " + locale.getVariant() + " display " + locale.getDisplayLanguage(Locale.ROOT) + " "
                    + locale.getDisplayCountry(Locale.ROOT) + " self " + locale.getDisplayName(Locale.ROOT)
                    + " ext " + locale.hasExtensions() + " " + locale.getExtensionKeys().size()
                    + " unicode " + locale.getUnicodeLocaleKeys().size() + " " + locale.getUnicodeLocaleAttributes().size());
        }
        Locale built = new Locale.Builder().setLanguage("de").setRegion("AT").setScript("Latn")
                .setUnicodeLocaleKeyword("kn", "true").setUnicodeLocaleKeyword("co", "phonebk").build();
        System.out.println("locale built: " + built.toLanguageTag() + " " + built.getScript() + " " + built.getUnicodeLocaleAttributes()
                + " " + built.getExtensionKeys().size() + " " + built.getExtension('u'));
        Locale parsed = Locale.forLanguageTag("de-AT-u-kn-true-x-calender-tel");
        System.out.println("locale parsed: " + parsed.toLanguageTag() + " extensions " + parsed.getExtension('x')
                + " unicode kn " + parsed.getUnicodeLocaleType("kn") + " keys " + parsed.getUnicodeLocaleKeys().size()
                + " attributes " + parsed.getUnicodeLocaleAttributes());
        System.out.println("locale methods: " + Locale.forLanguageTag("").toLanguageTag() + " " + Locale.forLanguageTag("en-Latn-US")
                + " " + Locale.forLanguageTag("und") + " " + Locale.forLanguageTag("de-u-nu").getUnicodeLocaleAttributes().size()
                + " " + Locale.forLanguageTag("de").stripExtensions().toLanguageTag()
                + " " + Locale.forLanguageTag("de-DE").caseFoldLanguageTag("DE-de")
                + " " + Locale.forLanguageTag("DE-De").caseFoldLanguageTag("de-DE"));
        try {
            System.out.println("locale bad: " + Locale.forLanguageTag("!!!"));
        } catch (Exception e) {
            System.out.println("locale bad: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage().length()));
        }
        try {
            new Locale.Builder().setLanguage("");
            System.out.println("locale builder empty: no exception");
        } catch (Exception e) {
            System.out.println("locale builder empty: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage().length()));
        }
        try {
            new Locale.Builder().build();
            System.out.println("locale builder none: no exception");
        } catch (Exception e) {
            System.out.println("locale builder none: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage().length()));
        }
        System.out.println("locale builder tags: " + new Locale.Builder().setLanguageTag("en-GB-oed").build().toLanguageTag()
                + " " + new Locale.Builder().setLanguageTag("de-u-co-phonebk").build().getExtension('u')
                + " " + new Locale.Builder().setLanguageTag("en-US").build().getISO3Language()
                + " " + Locale.of("fr", "CA").toLanguageTag() + " " + Locale.of("de").getScript()
                + " " + Locale.FilteringMode.values().length);
        Locale first = new Locale("de", "DE");
        Locale second = new Locale("de", "DE");
        System.out.println("locale compare: " + first.equals(second) + " " + (first.hashCode() == second.hashCode())
                + " " + first.getLanguage().length() + " " + Locale.getISOLanguages().length + " " + Locale.getISOCountries().length);
        System.out.println("locale scripts: " + Locale.forLanguageTag("zh-TW").getScript() + " "
                + Locale.forLanguageTag("de-AT-x-private").toLanguageTag() + " "
                + Locale.forLanguageTag("sr-Cyrl-RS").getScript() + " "
                + Locale.forLanguageTag("th").getDisplayScript(Locale.ROOT));
        Locale previous = Locale.getDefault();
        Locale.setDefault(Locale.forLanguageTag("fr"));
        System.out.println("locale default: " + Locale.getDefault().toLanguageTag() + " "
                + Locale.forLanguageTag("de").getDisplayLanguage(Locale.ROOT) + " "
                + Locale.getDefault().getDisplayLanguage(Locale.ROOT));
        Locale.setDefault(previous);
        System.out.println("locale restored: " + Locale.getDefault().toLanguageTag() + " "
                + (Locale.getDefault().equals(previous)));
        System.out.println("locale unicode: " + Locale.forLanguageTag("de-CH-u-kn").getUnicodeLocaleType("kn") + " "
                + Locale.forLanguageTag("de-CH-u-kn-false").getUnicodeLocaleType("kn") + " "
                + Locale.forLanguageTag("de-x-abc").getExtension('x') + " "
                + Locale.getAvailableLocales().length);
    }

    static void currencies() {
        String[] codes = {"USD", "EUR", "JPY", "CHF", "INR", "XYZ", "ZAR", "BRL"};
        for (String code : codes) {
            try {
                Currency currency = Currency.getInstance(code);
                StringBuilder out = new StringBuilder();
                for (String tag : LOCALES) {
                    Locale locale = new Locale.Builder().setLanguageTag(tag).build();
                    NumberFormat format = NumberFormat.getCurrencyInstance(locale);
                    out.append("[").append(format.format(Double.valueOf(1234.5))).append("]");
                    out.append("[").append(format.format(Double.valueOf(-1234.5))).append("]");
                }
                System.out.println("currency " + currency.getCurrencyCode() + ": " + out.toString()
                        + " name " + currency.getDisplayName(Locale.ROOT) + " digits " + currency.getDefaultFractionDigits()
                        + " numeric " + currency.getNumericCode() + " symbol " + NumberFormat.getCurrencyInstance(Locale.ROOT).getCurrency().getSymbol(Locale.ROOT));
            } catch (Exception e) {
                System.out.println("currency " + code + ": " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage().length()));
            }
        }
        for (String tag : LOCALES) {
            Locale locale = new Locale.Builder().setLanguageTag(tag).build();
            NumberFormat format = NumberFormat.getCurrencyInstance(locale);
            System.out.println("currency format " + tag + ": " + format.getClass().getSimpleName() + " "
                    + format.format(Double.valueOf(0.0)) + " " + format.format(Double.valueOf(-0.0)) + " "
                    + format.format(Double.valueOf(Double.NaN)) + " " + format.format(Long.valueOf(999999999999L))
                    + " " + format.getCurrency().getSymbol(locale));
        }
        System.out.println("currency default: " + NumberFormat.getCurrencyInstance(Locale.ROOT).getCurrency().getCurrencyCode()
                + " available " + Currency.getAvailableCurrencies().size()
                + " " + Currency.getInstance(Locale.forLanguageTag("de-DE")).getCurrencyCode()
                + " " + Currency.getInstance(Locale.forLanguageTag("ja-JP")).getCurrencyCode());
        try {
            System.out.println("currency root: " + Currency.getInstance(Locale.ROOT).getCurrencyCode());
        } catch (Exception e) {
            System.out.println("currency root: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage().length()));
        }
        Currency euro = Currency.getInstance("EUR");
        Currency same = Currency.getInstance("EUR");
        System.out.println("currency equal: " + euro.equals(same) + " " + (euro.hashCode() == same.hashCode())
                + " " + euro.getDisplayName(Locale.forLanguageTag("de")) + " " + Currency.getInstance(Locale.forLanguageTag("de-DE")).getCurrencyCode());
        try {
            System.out.println("currency unknown: " + Currency.getInstance("QQ"));
        } catch (Exception e) {
            System.out.println("currency unknown: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage().length()));
        }
        try {
            System.out.println("currency null: " + Currency.getInstance((String) null));
        } catch (Exception e) {
            System.out.println("currency null: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage().length()));
        }
        try {
            System.out.println("currency lowercase: " + Currency.getInstance("eur").getCurrencyCode());
        } catch (Exception e) {
            System.out.println("currency lowercase: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage().length()));
        }
        try {
            System.out.println("currency long: " + Currency.getInstance("EUROBALL").getCurrencyCode());
        } catch (Exception e) {
            System.out.println("currency long: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage().length()));
        }
    }
}