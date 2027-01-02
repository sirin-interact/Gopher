// String.format and friends: conversions, flags, MessageFormat, DecimalFormat,
// ChoiceFormat, NumberFormat, Scanner, StringTokenizer, text blocks, HexFormat,
// Base64 and UUID from bytes.
import java.text.ChoiceFormat;
import java.text.DecimalFormat;
import java.text.DecimalFormatSymbols;
import java.text.MessageFormat;
import java.text.NumberFormat;
import java.util.Base64;
import java.util.HexFormat;
import java.util.Locale;
import java.util.MissingResourceException;
import java.util.Scanner;
import java.util.StringTokenizer;
import java.util.UUID;

public class Lib2Format {
    static void i(String label, int value) {
        System.out.println(label + ": " + value);
    }

    static void l(String label, long value) {
        System.out.println(label + ": " + value);
    }

    static void s(String label, Object value) {
        System.out.println(label + ": " + (value == null ? "null" : value));
    }

    static void b(String label, boolean value) {
        System.out.println(label + ": " + value);
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getSimpleName() + " " + t.getMessage());
    }

    interface Lib2FormatJob {
        void run() throws Exception;
    }

    static void run(String label, Lib2FormatJob body) {
        try {
            body.run();
        } catch (Throwable t) {
            err(label, t);
        }
    }

    public static void main(String[] args) {
        conversions();
        flagsAndWidth();
        floating();
        charsAndBools();
        errors();
        locales();
        messageFormats();
        decimalFormats();
        numberFormats();
        scannings();
        tokenizers();
        texts();
        hexBase64();
        identifiers();
        System.out.println("lib2format.done: 1");
    }

    static void conversions() {
        Object[] values = {42, -42, 42L, 3.5, true, 'x', (byte) -1, -0.0, Double.NaN};
        String[] names = {"int", "negInt", "long", "double", "bool", "char", "byte", "negZero", "nan"};
        for (int k = 0; k < values.length; k++) {
            s("conv." + names[k] + ".s", String.format(Locale.ROOT, "%s", values[k]));
            s("conv." + names[k] + ".h", String.format(Locale.ROOT, "%h", values[k]));
        }
        s("conv.int.o", String.format(Locale.ROOT, "%o", 42));
        s("conv.neg.o", String.format(Locale.ROOT, "%o", -42));
        s("conv.double.f", String.format(Locale.ROOT, "%f", 3.5));
        s("conv.float.f", String.format(Locale.ROOT, "%f", 3.5f));
        run("conv.intAsFloat.f", () -> {
            s("conv.intAsFloat.f.value", String.format(Locale.ROOT, "%f", 3));
        });
        s("conv.hex.d", String.format(Locale.ROOT, "%d", -1));
        s("conv.oct", String.format(Locale.ROOT, "%o", 8L));
        s("conv.hex", String.format(Locale.ROOT, "%x", 255L));
        s("conv.hexUpper", String.format(Locale.ROOT, "%X", 255L));
        s("conv.hashHex", String.format(Locale.ROOT, "%h", null));
        s("conv.hashInt", String.format(Locale.ROOT, "%h", Integer.valueOf(16)));
        s("conv.identityFree", String.format(Locale.ROOT, "%s", new Lib2FormatTag()));
        s("conv.char", String.format(Locale.ROOT, "%c", (int) 65));
        s("conv.charFromChar", String.format(Locale.ROOT, "%c", 'Z'));
        s("conv.percent", String.format(Locale.ROOT, "%d%%", 50));
        s("conv.newline", String.format(Locale.ROOT, "a%nb"));
        s("conv.literalNewline", String.format(Locale.ROOT, "a\nb"));
        s("conv.noArgs", String.format(Locale.ROOT, "plain"));
        s("conv.noArgsPercent", String.format(Locale.ROOT, "%d", 7));
        s("conv.multiple", String.format(Locale.ROOT, "%1$s %2$d %1$s", "x", 9));
        s("conv.indexOutOfOrder", String.format(Locale.ROOT, "%2$d %1$d", 5, 6));
        s("conv.mixedTypes", String.format(Locale.ROOT, "%s %s", 1, 2));
        s("conv.nullString", String.format(Locale.ROOT, "%s", null));
        s("conv.nullObject", String.format(Locale.ROOT, "%o", null));
        s("conv.objectToString", String.format(Locale.ROOT, "%s", new Lib2FormatTag()));
    }

    static final class Lib2FormatTag {
        @Override
        public String toString() {
            return "tag";
        }
    }

    static void flagsAndWidth() {
        s("flags.leftPad", String.format(Locale.ROOT, "|%10d|", 42));
        s("flags.rightPad", String.format(Locale.ROOT, "|%-10d|", 42));
        s("flags.zeroPad", String.format(Locale.ROOT, "|%010d|", 42));
        s("flags.zeroPadNegative", String.format(Locale.ROOT, "|%010d|", -42));
        s("flags.plus", String.format(Locale.ROOT, "%+d", 42));
        s("flags.space", String.format(Locale.ROOT, " %d", 42));
        s("flags.spaceNegative", String.format(Locale.ROOT, " %d", -42));
        s("flags.plusAndSpace", String.format(Locale.ROOT, "% d", 42));
        s("flags.comma", String.format(Locale.ROOT, "%,d", 1234567));
        s("flags.commaNegative", String.format(Locale.ROOT, "%,d", -1234567));
        s("flags.commaFloat", String.format(Locale.ROOT, "%,.2f", 1234.5678));
        s("flags.hashOctal", String.format(Locale.ROOT, "%#o", 8));
        s("flags.hashHexUpper", String.format(Locale.ROOT, "%#X", 255));
        s("flags.hashHexLower", String.format(Locale.ROOT, "%#x", 255));
        s("flags.widthAsterisk", String.format(Locale.ROOT, "|%8d|", 5));
        s("flags.precisionAsterisk", String.format(Locale.ROOT, "|%06d|", 5));
        s("flags.negativeWidth", String.format(Locale.ROOT, "|%-8d|", 5));
        s("flags.hugeWidth", String.format(Locale.ROOT, "%30d", 1));
        s("flags.unicodeGrouping", String.format(Locale.ROOT, "%,d", 1_000_000_000L));
        s("flags.leftAndComma", String.format(Locale.ROOT, "|%,10d|", 5));
        s("flags.plusAndComma", String.format(Locale.ROOT, "%,+10d", 5));
        run("flags.leftAndZero", () -> {
            s("flags.leftAndZero.value", String.format(Locale.ROOT, "|%-010d|", 5));
        });
    }

    static void floating() {
        s("floats.decimal", String.format(Locale.ROOT, "%f", 3.14159));
        s("floats.precision", String.format(Locale.ROOT, "%.3f", 3.14159));
        s("floats.precisionZero", String.format(Locale.ROOT, "%.0f", 2.5));
        s("floats.precisionHalfUp", String.format(Locale.ROOT, "%.0f", 3.5));
        s("floats.roundHalfEven", String.format(Locale.ROOT, "%.0f", 2.5));
        s("floats.sci", String.format(Locale.ROOT, "%e", 1234.5678));
        s("floats.sciUpper", String.format(Locale.ROOT, "%E", 1234.5678));
        s("floats.sciPrecision", String.format(Locale.ROOT, "%.2e", 0.0000012345));
        s("floats.general", String.format(Locale.ROOT, "%g", 1234567.0));
        s("floats.generalUpper", String.format(Locale.ROOT, "%G", 1234567.0));
        s("floats.generalPrecision", String.format(Locale.ROOT, "%.4g", 1234567.0));
        s("floats.generalTiny", String.format(Locale.ROOT, "%g", 0.00001));
        s("floats.nan", String.format(Locale.ROOT, "%f", Double.NaN));
        s("floats.negZero", String.format(Locale.ROOT, "%f", -0.0));
        s("floats.negZeroHex", String.format(Locale.ROOT, "%a", -0.0));
        s("floats.negativeInf", String.format(Locale.ROOT, "%e", Double.NEGATIVE_INFINITY));
        s("floats.hex", String.format(Locale.ROOT, "%a", 3.14159));
        s("floats.hexUpper", String.format(Locale.ROOT, "%A", 3.14159));
        s("floats.hexPlus", String.format(Locale.ROOT, "%+a", 1.0));
        s("floats.maxDouble", String.format(Locale.ROOT, "%.1f", Double.MAX_VALUE));
        s("floats.bigPrecision", String.format(Locale.ROOT, "%.300f", 1.0));
        s("floats.float", String.format(Locale.ROOT, "%f", 1.5f));
        s("floats.groupedFloat", String.format(Locale.US, "%,.1f", 1234567.891));
        s("floats.percentArg", String.format(Locale.ROOT, "%.10g", 1.0 / 3.0));
    }

    static void charsAndBools() {
        s("chars.escaped", String.format(Locale.ROOT, "%c%n", 'a'));
        s("chars.unicode", String.format(Locale.ROOT, "%c", 'ü'));
        s("chars.boolTrue", String.format(Locale.ROOT, "%b", Boolean.TRUE));
        s("chars.boolNull", String.format(Locale.ROOT, "%b", null));
        s("chars.objectAsBool", String.format(Locale.ROOT, "%b", new Object()));
        s("chars.padChar", String.format(Locale.ROOT, "|%10s|", "ab"));
        s("chars.widthCountsChars", String.format(Locale.ROOT, "|%-10s|", "abc"));
        l("chars.codePointCount", "a".codePointCount(0, 1));
    }

    static void errors() {
        run("errors.wrongType", () -> {
            s("errors.wrongType.value", String.format(Locale.ROOT, "%d", "text"));
        });
        run("errors.wrongTypeChar", () -> {
            s("errors.wrongTypeChar.value", String.format(Locale.ROOT, "%c", "text"));
        });
        run("errors.missingArg", () -> {
            s("errors.missingArg.value", String.format(Locale.ROOT, "%d %d", 1));
        });
        run("errors.indexTooHigh", () -> {
            s("errors.indexTooHigh.value", String.format(Locale.ROOT, "%3$d", 1));
        });
        run("errors.unknownConversion", () -> {
            s("errors.unknownConversion.value", String.format(Locale.ROOT, "%q", 1));
        });
        run("errors.badPrecision", () -> {
            s("errors.badPrecision.value", String.format(Locale.ROOT, "%10.3d", 1));
        });
        run("errors.badFlags", () -> {
            s("errors.badFlags.value", String.format(Locale.ROOT, "%#,d", 1));
        });
        run("errors.commaWithChar", () -> {
            s("errors.commaWithChar.value", String.format(Locale.ROOT, "%,c", 'a'));
        });
        run("errors.trailingPercent", () -> {
            s("errors.trailingPercent.value", String.format(Locale.ROOT, "%"));
        });
        run("errors.badIndex", () -> {
            s("errors.badIndex.value", String.format(Locale.ROOT, "%d$", 1));
        });
        run("errors.zeroWidthPercent", () -> {
            s("errors.zeroWidthPercent.value", String.format(Locale.ROOT, "%.f", 1.5));
        });
        s("errors.longArg", String.format(Locale.ROOT, "%d", 3L));
        s("errors.byteArg", String.format(Locale.ROOT, "%d", (byte) 3));
        s("errors.bigArg", String.format(Locale.ROOT, "%d", Long.MAX_VALUE));
        s("errors.negativeArg", String.format(Locale.ROOT, "%d", Long.MIN_VALUE));
    }

    static void locales() {
        s("locales.root", String.format(Locale.ROOT, "%,.2f", 1234.5));
        s("locales.us", String.format(Locale.US, "%,.2f", 1234.5));
        s("locales.germany", String.format(Locale.GERMANY, "%,.2f", 1234.5));
        s("locales.france", String.format(Locale.FRANCE, "%,.2f", 1234.5));
        s("locales.implicitRoot", String.format("%,.2f", 1234.5));
        s("locales.upper", "straße".toUpperCase(Locale.ROOT));
        s("locales.upperGerman", "straße".toUpperCase(Locale.GERMANY));
        s("locales.lowerTurkish", "I".toLowerCase(Locale.forLanguageTag("tr")));
        s("locales.lowerRoot", "İ".toLowerCase(Locale.ROOT));
        s("locales.rootHasCase", Locale.ROOT.getLanguage().isEmpty() ? 1 : 0);
        i("locales.count", Locale.getAvailableLocales().length);
        s("locales.rootTag", Locale.ROOT.toLanguageTag());
        b("locales.sameAsRoot", Locale.forLanguageTag("de-DE").equals(Locale.forLanguageTag("de-DE")));
        s("locales.languageOfGermany", Locale.GERMANY.getLanguage());
        s("locales.countryOfGermany", Locale.GERMANY.getCountry());
        s("locales.displayRoot", Locale.ROOT.getDisplayName(Locale.ROOT));
    }

    static void messageFormats() {
        MessageFormat simple = new MessageFormat("{0} hat {1,number,integer} Punkte", Locale.ROOT);
        s("messages.simple", simple.format(new Object[] {"Team", 12}));
        s("messages.indexOutOfOrder", new MessageFormat("{1} {0}", Locale.ROOT).format(new Object[] {"a", "b"}));
        s("messages.repeatedIndex", new MessageFormat("{0} {0,number}", Locale.ROOT).format(new Object[] {7}));
        s("messages.quotes", new MessageFormat("''{0}''{1}", Locale.ROOT).format(new Object[] {"x", "y"}));
        s("messages.singleQuotes", new MessageFormat("'a''b' {0}", Locale.ROOT).format(new Object[] {1}));
        s("messages.noArgs", new MessageFormat("text", Locale.ROOT).format(new Object[0]));
        s("messages.date", new MessageFormat("{0,date,short}", Locale.US).format(new Object[] {0L}));
        s("messages.numberPercent", new MessageFormat("{0,number,percent}", Locale.US).format(new Object[] {0.25}));
        s("messages.numberCurrency", new MessageFormat("{0,number,currency}", Locale.GERMANY).format(new Object[] {1234.5}));
        s("messages.timePattern", new MessageFormat("{0,time,long}", Locale.US).format(new Object[] {0L}));
        MessageFormat plural = new MessageFormat("{0,number,integer} {0,choice,0#keine|1#ein Eintrag|1<eintraege}", Locale.ROOT);
        s("messages.pluralOne", plural.format(new Object[] {1}));
        s("messages.pluralMany", plural.format(new Object[] {3}));
        s("messages.pluralZero", plural.format(new Object[] {0}));
        MessageFormat choice = new MessageFormat("{0,choice,0#keine|1#eine|2#{1} Stück}", Locale.ROOT);
        s("messages.choiceZero", choice.format(new Object[] {0}));
        s("messages.choiceOne", choice.format(new Object[] {1}));
        s("messages.choiceMany", choice.format(new Object[] {5}));
        s("messages.formatWidth", new MessageFormat("{0,number,00000}", Locale.ROOT).format(new Object[] {42}));
        MessageFormat reused = new MessageFormat("{0}", Locale.ROOT);
        reused.applyPattern("{1,number} {0}");
        s("messages.applyPattern", reused.format(new Object[] {"a", 2}));
        s("messages.toPattern", new MessageFormat("{0,number}", Locale.ROOT).toPattern());
        MessageFormat relabelled = new MessageFormat("{0,number}", Locale.ROOT);
        relabelled.setLocale(Locale.GERMANY);
        s("messages.setLocale", relabelled.getLocale().getLanguage());
        i("messages.subformats", new MessageFormat("{0,number,integer} {0,number,percent}", Locale.US).getFormatsByArgumentIndex().length);
        run("messages.badPattern", () -> {
            s("messages.badPattern.value", new MessageFormat("{0", Locale.ROOT).format(new Object[] {1}));
        });
        run("messages.unbalanced", () -> {
            s("messages.unbalanced.value", new MessageFormat("{0} }", Locale.ROOT).format(new Object[] {1}));
        });
        run("messages.badSubformat", () -> {
            s("messages.badSubformat.value", new MessageFormat("{0,number,integer}", Locale.ROOT).format(new Object[] {"x"}));
        });
        run("messages.missingArg", () -> {
            s("messages.missingArg.value", new MessageFormat("{2}", Locale.ROOT).format(new Object[] {1}));
        });
        run("messages.nullArg", () -> {
            s("messages.nullArg.value", new MessageFormat("{0,number}", Locale.ROOT).format(new Object[] {null}));
        });
    }

    static void decimalFormats() {
        DecimalFormat plain = new DecimalFormat("0.00", DecimalFormatSymbols.getInstance(Locale.ROOT));
        s("decimals.plain", plain.format(1234.5678));
        s("decimals.plainNegative", plain.format(-1234.5678));
        s("decimals.plainZero", plain.format(0.0));
        s("decimals.plainNegZero", plain.format(-0.0001));
        s("decimals.grouping", new DecimalFormat("#,##0.###", DecimalFormatSymbols.getInstance(Locale.US)).format(1234567.891));
        s("decimals.groupingGermany", new DecimalFormat("#,##0.###", DecimalFormatSymbols.getInstance(Locale.GERMANY)).format(1234567.891));
        s("decimals.minimumDigits", new DecimalFormat("00000", DecimalFormatSymbols.getInstance(Locale.ROOT)).format(42));
        s("decimals.percent", new DecimalFormat("0.0%", DecimalFormatSymbols.getInstance(Locale.ROOT)).format(0.1234));
        s("decimals.permille", new DecimalFormat("0.000\u2030", DecimalFormatSymbols.getInstance(Locale.ROOT)).format(0.1234));
        s("decimals.scientific", new DecimalFormat("0.0E0", DecimalFormatSymbols.getInstance(Locale.ROOT)).format(12345.6));
        s("decimals.currency", new DecimalFormat("\u00a4#,##0.00", DecimalFormatSymbols.getInstance(Locale.US)).format(1234.5));
        s("decimals.currencyGermany", new DecimalFormat("\u00a4#,##0.00", DecimalFormatSymbols.getInstance(Locale.GERMANY)).format(1234.5));
        s("decimals.rounding", new DecimalFormat("#", DecimalFormatSymbols.getInstance(Locale.ROOT)).format(2.5));
        DecimalFormat roundUp = new DecimalFormat("#", DecimalFormatSymbols.getInstance(Locale.ROOT));
        roundUp.setRoundingMode(java.math.RoundingMode.UP);
        s("decimals.roundingUp", roundUp.format(2.5));
        s("decimals.roundingHalfEven", new DecimalFormat("#", DecimalFormatSymbols.getInstance(Locale.ROOT)).isGroupingUsed() ? 1 : 0);
        DecimalFormat alwaysGroup = new DecimalFormat("#,##0.##", DecimalFormatSymbols.getInstance(Locale.ROOT));
        alwaysGroup.setGroupingSize(2);
        alwaysGroup.setGroupingUsed(true);
        s("decimals.groupSizeTwo", alwaysGroup.format(123456.75));
        DecimalFormat noGroup = new DecimalFormat("#,##0", DecimalFormatSymbols.getInstance(Locale.ROOT));
        noGroup.setGroupingUsed(false);
        s("decimals.groupingOff", noGroup.format(1234567));
        DecimalFormat decimalAlways = new DecimalFormat("0.00", DecimalFormatSymbols.getInstance(Locale.ROOT));
        decimalAlways.setDecimalSeparatorAlwaysShown(true);
        s("decimals.separatorShown", decimalAlways.format(1200));
        DecimalFormatSymbols symbols = DecimalFormatSymbols.getInstance(Locale.FRANCE);
        s("decimals.franceSeparator", String.valueOf(symbols.getDecimalSeparator()));
        s("decimals.franceGrouping", String.valueOf(symbols.getGroupingSeparator()));
        run("decimals.parse", () -> {
            DecimalFormat back = new DecimalFormat("#,##0.00", DecimalFormatSymbols.getInstance(Locale.US));
            l("decimals.parse.value", (long) back.parse("1,234.56").doubleValue());
        });
        run("decimals.parseTrailing", () -> {
            DecimalFormat back = new DecimalFormat("#,##0.00", DecimalFormatSymbols.getInstance(Locale.US));
            l("decimals.parseTrailing.value", (long) back.parse("42", new java.text.ParsePosition(0)).doubleValue());
        });
        run("decimals.parseBad", () -> {
            DecimalFormat back = new DecimalFormat("#,##0.00", DecimalFormatSymbols.getInstance(Locale.US));
            l("decimals.parseBad.value", (long) back.parse("x", new java.text.ParsePosition(0)).doubleValue());
        });
        run("decimals.formatBigDecimal", () -> {
            s("decimals.formatBigDecimal.value", new DecimalFormat("#.##", DecimalFormatSymbols.getInstance(Locale.ROOT)).format(new java.math.BigDecimal("1.235")));
        });
        run("decimals.formatLong", () -> {
            s("decimals.formatLong.value", new DecimalFormat("0", DecimalFormatSymbols.getInstance(Locale.ROOT)).format(Long.MAX_VALUE));
        });
    }

    static void numberFormats() {
        NumberFormat integer = NumberFormat.getIntegerInstance(Locale.US);
        s("numbers.integer", integer.format(1234567));
        s("numbers.integerGermany", NumberFormat.getIntegerInstance(Locale.GERMANY).format(1234567));
        s("numbers.integerFrance", NumberFormat.getIntegerInstance(Locale.FRANCE).format(1234567));
        integer.setMaximumFractionDigits(2);
        s("numbers.fractionDigits", integer.format(1234.5678));
        NumberFormat percent = NumberFormat.getPercentInstance(Locale.US);
        s("numbers.percent", percent.format(0.1234));
        NumberFormat percentGermany = NumberFormat.getPercentInstance(Locale.GERMANY);
        s("numbers.percentGermany", percentGermany.format(0.1234));
        NumberFormat currency = NumberFormat.getCurrencyInstance(Locale.US);
        s("numbers.currencyUs", currency.format(1234.5));
        s("numbers.currencyGermany", NumberFormat.getCurrencyInstance(Locale.GERMANY).format(1234.5));
        s("numbers.currencyFrance", NumberFormat.getCurrencyInstance(Locale.FRANCE).format(1234.5));
        s("numbers.currencyNegative", NumberFormat.getCurrencyInstance(Locale.US).format(-1234.5));
        NumberFormat instance = NumberFormat.getInstance(Locale.ROOT);
        instance.setMinimumIntegerDigits(4);
        s("numbers.minimumIntegerDigits", instance.format(42));
        s("numbers.maximumIntegerDigits", instance.format(123456));
        NumberFormat parsed = NumberFormat.getInstance(Locale.GERMANY);
        run("numbers.parseGermany", () -> {
            l("numbers.parseGermany.value", (long) parsed.parse("1.234,5").doubleValue());
        });
        run("numbers.parseUs", () -> {
            l("numbers.parseUs.value", (long) NumberFormat.getInstance(Locale.US).parse("1,234.5").doubleValue());
        });
        run("numbers.parseBad", () -> {
            l("numbers.parseBad.value", (long) NumberFormat.getInstance(Locale.US).parse("abc").doubleValue());
        });
        NumberFormat withRounding = NumberFormat.getInstance(Locale.US);
        withRounding.setRoundingMode(java.math.RoundingMode.CEILING);
        withRounding.setMaximumFractionDigits(0);
        s("numbers.roundingCeiling", withRounding.format(1.2));
        NumberFormat scientific = NumberFormat.getInstance(Locale.US);
        s("numbers.styleDefault", scientific.getMaximumFractionDigits());
        scientific.setGroupingUsed(false);
        s("numbers.groupingOff", scientific.format(1234567));
        NumberFormat percentInstance = NumberFormat.getPercentInstance(Locale.FRANCE);
        s("numbers.percentMaxFraction", percentInstance.getMaximumFractionDigits());
        l("numbers.currencyDigits", NumberFormat.getCurrencyInstance(Locale.US).getMinimumFractionDigits());
        ChoiceFormat grades = new ChoiceFormat(new double[] {0, 50, 90, 100}, new String[] {"schlecht", "mittel", "gut", "sehr gut"});
        s("choices.grade0", grades.format(0));
        s("choices.grade49", grades.format(49));
        s("choices.grade50", grades.format(50));
        s("choices.grade90", grades.format(90));
        s("choices.gradeAbove", grades.format(500));
        s("choices.doublePattern", new ChoiceFormat("0#null|1#eins|2#zwei|2<#mehr").format(1.5));
        s("choices.toPattern", new ChoiceFormat(new double[] {1, 3}, new String[] {"a", "b"}).toPattern());
        run("choices.parse", () -> {
            ChoiceFormat back = new ChoiceFormat(new double[] {0, 10}, new String[] {"low", "high", "top"});
            l("choices.parse.value", ((Number) back.parseObject("high")).intValue());
        });
        run("choices.parseBad", () -> {
            ChoiceFormat back = new ChoiceFormat(new double[] {0, 10}, new String[] {"low", "high", "top"});
            l("choices.parseBad.value", ((Number) back.parseObject("nope")).intValue());
        });
        ChoiceFormat numbers2 = new ChoiceFormat(new double[] {1, 2, 3}, new String[] {"a", "b", "c"});
        s("choices.range", numbers2.format(2.5));
        s("choices.rangeBelow", numbers2.format(0.5));
        s("choices.rangeAbove", numbers2.format(3.5));
    }

    static void scannings() {
        Scanner numbers = new Scanner("12 34\n56 78");
        l("scanner.first", numbers.nextInt());
        l("scanner.second", numbers.nextInt());
        l("scanner.third", numbers.nextInt());
        l("scanner.fourth", numbers.nextInt());
        b("scanner.hasNext", numbers.hasNextInt());
        numbers.close();
        Scanner words = new Scanner("alpha beta gamma");
        while (words.hasNext()) {
            s("scanner.word", words.next());
        }
        words.close();
        Scanner delimiters = new Scanner("a;b|c,d");
        delimiters.useDelimiter("[;|,]");
        while (delimiters.hasNext()) {
            s("scanner.split", delimiters.next());
        }
        delimiters.close();
        Scanner radix = new Scanner("ff 101 777");
        l("scanner.radix16", radix.nextInt(16));
        l("scanner.radix2", radix.nextInt(2));
        l("scanner.radix8", radix.nextInt(8));
        radix.close();
        Scanner decimals = new Scanner("1.5 2.25 3");
        l("scanner.double", (long) (decimals.nextDouble() * 100));
        l("scanner.bigDecimal", new java.math.BigDecimal(decimals.nextBigDecimal().toString()).scale());
        l("scanner.intFromDouble", decimals.nextInt());
        decimals.close();
        Scanner lines = new Scanner("a\nb\n\nc");
        while (lines.hasNextLine()) {
            s("scanner.line", lines.nextLine());
        }
        lines.close();
        Scanner mixed = new Scanner("text 42 more");
        b("scanner.hasNextIntBefore", mixed.hasNextInt());
        s("scanner.nextWhile", mixed.next());
        run("scanner.mismatch", () -> {
            Scanner bad = new Scanner("abc 1");
            l("scanner.mismatch.value", bad.nextInt());
            bad.close();
        });
        run("scanner.emptyInput", () -> {
            Scanner empty = new Scanner("");
            l("scanner.emptyInput.value", empty.nextInt());
            empty.close();
        });
        run("scanner.noSuchElement", () -> {
            Scanner none = new Scanner("1");
            none.nextInt();
            l("scanner.noSuchElement.value", none.nextInt());
            none.close();
        });
    }

    static void tokenizers() {
        StringTokenizer simple = new StringTokenizer("one,two,three", ",");
        while (simple.hasMoreTokens()) {
            s("tokens.token", simple.nextToken());
        }
        l("tokens.count", 3);
        StringTokenizer withDelims = new StringTokenizer("a,b c", ", ", true);
        while (withDelims.hasMoreTokens()) {
            s("tokens.withDelims", withDelims.nextToken());
        }
        b("tokens.hasMoreAfter", new StringTokenizer("a").hasMoreTokens());
        i("tokens.emptyCount", new StringTokenizer("", ",").countTokens());
        i("tokens.noDelims", new StringTokenizer("a b  c").countTokens());
        run("tokens.nextElement", () -> {
            s("tokens.nextElement.value", new StringTokenizer("a").nextElement());
        });
        run("tokens.nextTokenEmpty", () -> {
            s("tokens.nextTokenEmpty.value", new StringTokenizer("").nextToken());
        });
        StringTokenizer reparse = new StringTokenizer("a,b", ",");
        s("tokens.reparse", reparse.nextToken() + "|" + reparse.nextToken());
        StringTokenizer multi = new StringTokenizer("x::y::z", ":");
        i("tokens.multiCount", multi.countTokens());
        s("tokens.multiFirst", multi.nextToken());
    }

    static final String BLOCK = """
            line one
                line two
             """;

    static final String BLOCK_WITH_ESCAPES = """
            tab:\\t quote:\\" end:\\s
            """;

    static void texts() {
        l("textblock.length", BLOCK.length());
        l("textblock.stripIndentLength", BLOCK.stripIndent().length());
        l("textblock.lineCount", BLOCK.lines().count());
        l("textblock.repeatLength", "ab".repeat(3).length());
        run("textblock.repeatNegative", () -> {
            s("textblock.repeatNegative.value", "ab".repeat(-1));
        });
        l("textblock.isBlank", "   ".isBlank() ? 1 : 0);
        l("textblock.isBlankTabs", "\t\n".isBlank() ? 1 : 0);
        s("textblock.strip", "  ab  ".strip());
        s("textblock.stripLeading", "  ab  ".stripLeading());
        s("textblock.stripTrailing", "  ab  ".stripTrailing());
        s("textblock.stripUnicode", " ab ".strip());
        l("textblock.indentLength", "a\nb".indent(2).length());
        s("textblock.indent", "a\nb".indent(-1));
        s("textblock.transform", "ab".transform(t -> t.toUpperCase(Locale.ROOT)));
        s("textblock.formatted", "%s-%d".formatted("x", 3));
        l("textblock.charsSum", "abc".chars().sum());
        l("textblock.blockEscapes", BLOCK_WITH_ESCAPES.stripIndent().length());
        l("textblock.blockLines", BLOCK_WITH_ESCAPES.stripIndent().lines().count());
        s("textblock.blockJoined", BLOCK_WITH_ESCAPES.stripIndent().lines().reduce("", (a, c) -> a + c + "|"));
        l("textblock.charAt", "ab".charAt(0));
        run("textblock.indexOut", () -> {
            s("textblock.indexOut.value", "ab".charAt(5));
        });
        l("textblock.offsetByCodePoints", "ab".offsetByCodePoints(0, 2));
        l("textblock.toUpperCaseLength", "straße".toUpperCase(Locale.ROOT).length());
        s("textblock.replace", "aXbX".replace('X', 'y'));
        s("textblock.replaceLiteral", "aaa".replace("a", "bb"));
        s("textblock.replaceEmpty", "ab".replace("", "-"));
        l("textblock.indexOf", "abc".indexOf('c'));
        l("textblock.lastIndexOf", "aba".lastIndexOf('a'));
        l("textblock.subSequence", "abcd".substring(1, 3).length());
        l("textblock.hashCodeStable", "abc".hashCode());
    }

    static String hexOf(HexFormat format, byte[] value) {
        return format.formatHex(new StringBuilder(), value).toString();
    }

    static String hexOf(HexFormat format, byte[] value, int from, int to) {
        return format.formatHex(new StringBuilder(), value, from, to).toString();
    }

    static byte[] bytesOf(int... values) {
        byte[] out = new byte[values.length];
        for (int k = 0; k < values.length; k++) {
            out[k] = (byte) values[k];
        }
        return out;
    }

    static String bytesOf(HexFormat format, String text) {
        byte[] parsed = format.parseHex(text);
        StringBuilder out = new StringBuilder();
        for (byte value : parsed) {
            out.append(Integer.toHexString(value & 0xff)).append(",");
        }
        return out.toString();
    }

    static void hexBase64() {
        HexFormat digits = HexFormat.of();
        byte[] ff = bytesOf(0, 255, -1, 127);
        s("hex.lower", hexOf(digits, ff));
        s("hex.withPrefix", hexOf(HexFormat.of().withPrefix("0x"), ff));
        s("hex.withSuffix", hexOf(HexFormat.of().withSuffix("h"), ff));
        s("hex.delimiter", hexOf(HexFormat.ofDelimiter(":"), ff));
        s("hex.bytesEmpty", hexOf(digits, new byte[0]));
        s("hex.slice", hexOf(digits, ff, 1, 3));
        s("hex.sliceStart", hexOf(digits, ff, 2, 4));
        s("hex.parse", bytesOf(digits, "ff10"));
        s("hex.parseEmpty", bytesOf(digits, ""));
        s("hex.roundTrip", hexOf(digits, digits.parseHex("deadbeef")));
        l("hex.maxValue", hexOf(digits, bytesOf(127, -1)).length());
        l("hex.negativeValue", hexOf(digits, bytesOf(-1, -1)).length());
        run("hex.parseOdd", () -> {
            s("hex.parseOdd.value", bytesOf(digits, "abc"));
        });
        run("hex.parseBad", () -> {
            s("hex.parseBad.value", bytesOf(digits, "zz"));
        });
        run("hex.parseTooLong", () -> {
            s("hex.parseTooLong.value", bytesOf(digits, "ff10ff"));
        });
        l("hex.digitsLength", hexOf(digits, bytesOf(0)).length());
        byte[] data = new byte[17];
        for (int k = 0; k < data.length; k++) {
            data[k] = (byte) (k * 13);
        }
        String basic = Base64.getEncoder().encodeToString(data);
        String urlSafe = Base64.getUrlEncoder().encodeToString(data);
        String mime = Base64.getMimeEncoder(4, new byte[] {'\n'}).encodeToString(data);
        s("base64.basic", basic);
        s("base64.url", urlSafe);
        s("base64.mime", mime);
        l("base64.basicLength", basic.length());
        l("base64.size1", Base64.getEncoder().encodeToString(bytesOf(1)).length());
        l("base64.size3", Base64.getEncoder().encodeToString(bytesOf(1, 2, 3)).length());
        l("base64.size0", Base64.getEncoder().encodeToString(new byte[0]).length());
        s("base64.decode", new String(Base64.getDecoder().decode(basic), java.nio.charset.StandardCharsets.US_ASCII));
        b("base64.decodeRoundTrip", java.util.Arrays.equals(data, Base64.getDecoder().decode(basic)));
        b("base64.decodeUrl", java.util.Arrays.equals(data, Base64.getUrlDecoder().decode(urlSafe)));
        b("base64.decodeMime", java.util.Arrays.equals(data, Base64.getMimeDecoder().decode(mime)));
        s("base64.empty", Base64.getEncoder().encodeToString(new byte[0]));
        s("base64.encodeString", Base64.getEncoder().encodeToString("hello".getBytes(java.nio.charset.StandardCharsets.US_ASCII)));
        s("base64.decodeString", new String(Base64.getDecoder().decode("aGVsbG8="), java.nio.charset.StandardCharsets.US_ASCII));
        run("base64.decodeNoPadding", () -> {
            s("base64.decodeNoPadding.value", new String(Base64.getDecoder().decode("aGVsbG8"), java.nio.charset.StandardCharsets.US_ASCII));
        });
        run("base64.decodeIllegal", () -> {
            s("base64.decodeIllegal.value", new String(Base64.getDecoder().decode("a*GVsbG8="), java.nio.charset.StandardCharsets.US_ASCII));
        });
    }

    static void identifiers() {
        UUID fromBytes = UUID.nameUUIDFromBytes("roma".getBytes(java.nio.charset.StandardCharsets.US_ASCII));
        s("uuid.fromName", fromBytes.toString());
        l("uuid.fromNameMost", fromBytes.getMostSignificantBits());
        l("uuid.fromNameLeast", fromBytes.getLeastSignificantBits());
        b("uuid.nameStable", fromBytes.equals(UUID.nameUUIDFromBytes("roma".getBytes(java.nio.charset.StandardCharsets.US_ASCII))));
        byte[] bytes = new byte[16];
        for (int k = 0; k < bytes.length; k++) {
            bytes[k] = (byte) (k - 8);
        }
        UUID wrapped = new UUID(java.nio.ByteBuffer.wrap(bytes, 0, 8).getLong(), java.nio.ByteBuffer.wrap(bytes, 8, 8).getLong());
        s("uuid.fromBytes", wrapped.toString());
        l("uuid.version", wrapped.version());
        l("uuid.variant", wrapped.variant());
        s("uuid.upperCase", wrapped.toString().toUpperCase(Locale.ROOT));
        s("uuid.roundTrip", UUID.fromString(wrapped.toString()).equals(wrapped) ? 1 : 0);
        s("uuid.zero", new UUID(0, 0).toString());
        s("uuid.maxNeg", new UUID(-1, -1).toString());
        run("uuid.badText", () -> {
            s("uuid.badText.value", UUID.fromString("not-a-uuid"));
        });
        run("uuid.shortText", () -> {
            s("uuid.shortText.value", UUID.fromString("0-0-0-0-0"));
        });
        s("uuid.nameFromMd5Empty", UUID.nameUUIDFromBytes(new byte[] {1, 2, 3}).toString());
        i("uuid.bytesLength", bytes.length);
    }
}