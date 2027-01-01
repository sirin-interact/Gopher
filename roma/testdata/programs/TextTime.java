// java.time with fixed dates and zones, formatters with Locale.ROOT, MessageFormat and DecimalFormat.
import java.text.DecimalFormat;
import java.text.DecimalFormatSymbols;
import java.text.MessageFormat;
import java.text.ParseException;
import java.time.Clock;
import java.time.DayOfWeek;
import java.time.Duration;
import java.time.Instant;
import java.time.LocalDate;
import java.time.LocalDateTime;
import java.time.LocalTime;
import java.time.Month;
import java.time.Period;
import java.time.Year;
import java.time.YearMonth;
import java.time.ZoneId;
import java.time.ZonedDateTime;
import java.time.chrono.IsoChronology;
import java.time.format.DateTimeFormatter;
import java.time.format.DateTimeParseException;
import java.time.format.FormatStyle;
import java.time.format.TextStyle;
import java.time.temporal.ChronoUnit;
import java.time.temporal.TemporalAdjusters;
import java.util.Locale;

public class TextTime {
    static final ZoneId BERLIN = ZoneId.of("Europe/Berlin");

    static void s(String label, Object value) {
        System.out.println(label + ": " + value);
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    public static void main(String[] args) {
        dates();
        periodsAndDurations();
        zones();
        formatting();
        messages();
        decimals();
    }

    static void dates() {
        LocalDate leap = LocalDate.of(2024, 2, 29);
        s("d.date", leap);
        s("d.dayOfYear", leap.getDayOfYear());
        s("d.dayOfWeek", leap.getDayOfWeek());
        s("d.dayOfWeek.value", leap.getDayOfWeek().getValue());
        s("d.lengthOfMonth", leap.lengthOfMonth());
        s("d.leap", leap.isLeapYear());
        s("d.plusMonths", LocalDate.of(2024, 1, 31).plusMonths(1));
        s("d.minusDays", LocalDate.of(2024, 3, 1).minusDays(2));
        s("d.plusYears", LocalDate.of(2024, 2, 29).plusYears(1));
        s("d.lastDay", LocalDate.of(2024, 2, 10).with(TemporalAdjusters.lastDayOfMonth()));
        s("d.nextWed", LocalDate.of(2024, 3, 1).with(TemporalAdjusters.next(DayOfWeek.WEDNESDAY)));
        s("d.parse", LocalDate.parse("2024-02-29"));
        s("d.parseYearMonth", YearMonth.parse("2024-02"));
        s("d.isoDate", LocalDate.of(2024, 2, 29).atTime(17, 30, 5, 123_000_000).atZone(BERLIN).toInstant());
        s("d.localTime", LocalTime.of(23, 59, 59));
        s("d.timePlus", LocalTime.of(23, 59, 59).plusMinutes(2));
        s("d.midnight", LocalTime.MIDNIGHT);
        s("d.noon", LocalTime.NOON);
        s("d.year", Year.of(2024));
        s("d.yearLeap", Year.of(2100).isLeap());
        s("d.monthLen", Month.FEBRUARY.length(false));
        s("d.monthLenTrue", Month.FEBRUARY.length(true));
        s("d.yearMonth", YearMonth.of(2024, 2).atEndOfMonth());
        s("d.between", ChronoUnit.DAYS.between(LocalDate.of(2024, 1, 1), LocalDate.of(2024, 3, 1)));
        s("d.until", LocalDate.of(2024, 1, 1).until(LocalDate.of(2025, 3, 1), ChronoUnit.MONTHS));
        s("d.withDay", LocalDate.of(2024, 5, 17).withDayOfMonth(1));
        s("d.chronology", IsoChronology.INSTANCE.date(LocalDate.of(2024, 2, 29)));
    }

    // A Clock whose instant is fixed, so atInstant output cannot depend on the machine.
    static class TextTimeClock extends Clock {
        ZoneId zone = ZoneId.of("UTC");

        @Override
        public ZoneId getZone() {
            return zone;
        }

        @Override
        public Clock withZone(ZoneId z) {
            TextTimeClock c = new TextTimeClock();
            c.zone = z;
            return c;
        }

        @Override
        public Instant instant() {
            return Instant.parse("2024-06-01T12:00:00Z");
        }
    }

    static void periodsAndDurations() {
        Period p = Period.between(LocalDate.of(2000, 1, 31), LocalDate.of(2024, 3, 15));
        s("p.between", p);
        s("p.years", p.getYears());
        s("p.months", p.getMonths());
        s("p.days", p.getDays());
        s("p.negated", p.negated());
        s("p.ofYears", Period.ofYears(3));
        s("p.multiplied", Period.of(1, 2, 3).multipliedBy(2));
        s("p.normalized", Period.of(0, 14, 400).normalized());
        s("p.zero", Period.ZERO.isZero());
        s("p.addTo", Period.of(1, 2, 3).addTo(LocalDate.of(2024, 1, 1)));
        Duration d = Duration.between(LocalDateTime.of(2024, 1, 1, 0, 0), LocalDateTime.of(2024, 1, 3, 6, 30));
        s("du.between", d);
        s("du.hours", d.toHours());
        s("du.secondsPart", d.toSeconds() % 60);
        s("du.abs", Duration.ofSeconds(-90).abs());
        s("du.multiplied", Duration.ofMinutes(90).multipliedBy(2));
        s("du.divided", Duration.ofHours(3).dividedBy(2));
        s("du.plus", Duration.ofHours(1).plusMinutes(90));
        s("du.minus", Duration.ofHours(1).minusMinutes(90));
        s("du.isNegative", Duration.ofSeconds(-1).isNegative());
        s("du.zero", Duration.ZERO.isZero());
        s("du.betweenTimes", Duration.between(LocalTime.of(22, 0), LocalTime.of(2, 0)));
        s("du.toDaysPart", Duration.ofDays(8).toDays() % 7);
    }

    static void zones() {
        ZonedDateTime spring = ZonedDateTime.of(2024, 3, 31, 1, 30, 0, 0, BERLIN);
        s("z.before", spring);
        s("z.after", spring.plusHours(1));
        ZonedDateTime gap = LocalDateTime.of(2024, 3, 31, 2, 30).atZone(BERLIN);
        s("z.gap", gap);
        ZonedDateTime overlap = LocalDateTime.of(2024, 10, 27, 2, 30).atZone(BERLIN);
        s("z.overlap", overlap);
        s("z.overlapEarlier", overlap.withEarlierOffsetAtOverlap());
        s("z.overlapLater", overlap.withLaterOffsetAtOverlap());
        s("z.dstBefore", BERLIN.getRules().isDaylightSavings(Instant.parse("2024-03-31T00:30:00Z")));
        s("z.dstAfter", BERLIN.getRules().isDaylightSavings(Instant.parse("2024-03-31T01:30:00Z")));
        s("z.offsetBefore", BERLIN.getRules().getOffset(Instant.parse("2024-03-31T00:30:00Z")));
        s("z.offsetAfter", BERLIN.getRules().getOffset(Instant.parse("2024-03-31T01:30:00Z")));
        ZonedDateTime utc = Instant.parse("2024-07-01T12:00:00Z").atZone(BERLIN);
        s("z.summer", utc);
        s("z.winter", Instant.parse("2024-01-01T12:00:00Z").atZone(BERLIN));
        s("z.fixed", utc.withFixedOffsetZone());
        s("z.sameInstant", utc.withZoneSameInstant(ZoneId.of("Asia/Kolkata")));
        s("z.parse", ZonedDateTime.parse("2024-07-01T12:00:00+02:00[Europe/Berlin]"));
        s("z.clockNow", LocalDateTime.now(new TextTimeClock()));
        s("z.clockUtc", LocalDateTime.now(Clock.fixed(Instant.parse("2024-07-01T12:00:00Z"), BERLIN)));
        s("z.epoch", Instant.EPOCH.atZone(BERLIN));
        s("z.zoneId", ZoneId.of("Europe/Berlin").normalized());
        try {
            ZonedDateTime.ofStrict(LocalDateTime.of(2024, 3, 31, 2, 30), java.time.ZoneOffset.ofHours(2), BERLIN);
        } catch (Throwable t) {
            err("zerr.gap", t);
        }
        try {
            LocalDate.of(2023, 2, 29);
        } catch (Throwable t) {
            err("zerr.badDay", t);
        }
        try {
            LocalDate.of(2024, 13, 1);
        } catch (Throwable t) {
            err("zerr.badMonth", t);
        }
        try {
            LocalTime.of(25, 0);
        } catch (Throwable t) {
            err("zerr.badHour", t);
        }
    }

    static void formatting() {
        LocalDate date = LocalDate.of(2024, 2, 29);
        s("f.pattern", date.format(DateTimeFormatter.ofPattern("dd.MM.yyyy")));
        s("f.quoted", date.format(DateTimeFormatter.ofPattern("dd. MM. yyyy 'GG'")));
        s("f.time", LocalTime.of(9, 5, 30).format(DateTimeFormatter.ofPattern("HH:mm:ss")));
        s("f.iso", date.format(DateTimeFormatter.ISO_LOCAL_DATE));
        s("f.isoTime", LocalDateTime.of(2024, 2, 29, 9, 5, 30)
                .format(DateTimeFormatter.ISO_LOCAL_DATE_TIME));
        s("f.isoZone", ZonedDateTime.of(2024, 2, 29, 9, 5, 30, 0, BERLIN)
                .format(DateTimeFormatter.ISO_ZONED_DATE_TIME));
        s("f.localized", date.format(DateTimeFormatter.ofLocalizedDate(FormatStyle.FULL)
                .withLocale(Locale.ROOT)));
        s("f.localizedShort", date.format(DateTimeFormatter.ofLocalizedDate(FormatStyle.SHORT)
                .withLocale(Locale.ROOT)));
        s("f.dayName", DayOfWeek.THURSDAY.getDisplayName(TextStyle.FULL, Locale.ROOT));
        s("f.monthName", Month.FEBRUARY.getDisplayName(TextStyle.SHORT_STANDALONE, Locale.ROOT));
        s("f.amPm", LocalTime.of(15, 4).format(DateTimeFormatter.ofPattern("h:mm a", Locale.ROOT)));
        s("f.roundTrip", LocalDateTime.parse("2024-02-29T09:05:30"));
        s("f.withResolver", LocalDate.parse("2024-02-29", DateTimeFormatter.ofPattern("yyyy-MM-dd", Locale.ROOT)));
        s("f.upper", DateTimeFormatter.ofPattern("MMMM", Locale.ROOT).format(date));
        try {
            LocalDate.parse("2024-02-30");
        } catch (Throwable t) {
            err("ferr.badDay", t);
        }
        try {
            LocalDate.parse("29.02.2024");
        } catch (Throwable t) {
            err("ferr.badPattern", t);
        }
        try {
            date.format(DateTimeFormatter.ofPattern("HH:mm", Locale.ROOT));
        } catch (Throwable t) {
            err("ferr.timeField", t);
        }
        try {
            date.format(DateTimeFormatter.ISO_INSTANT);
        } catch (Throwable t) {
            err("ferr.instantField", t);
        }
        try {
            DateTimeFormatter.ISO_LOCAL_DATE.parse("nope", LocalDate::from);
        } catch (Throwable t) {
            err("ferr.parseText", t);
        }
    }

    static void messages() {
        MessageFormat count = new MessageFormat("{0} von {1} Elementen", Locale.ROOT);
        s("m.simple", count.format(new Object[] {5, 10}));
        s("m.zero", count.format(new Object[] {0, 10}));
        s("m.numberArg", new MessageFormat("{0,number,integer} Dateien", Locale.ROOT)
                .format(new Object[] {1234567.891}));
        s("m.decimalArg", new MessageFormat("{0,number}", Locale.ROOT)
                .format(new Object[] {0.5}));
        s("m.choice", new MessageFormat(
                "{0,choice,0#keine|1#eine Datei|1<{0} Dateien}", Locale.ROOT)
                .format(new Object[] {3}));
        s("m.choiceZero", new MessageFormat(
                "{0,choice,0#keine|1#eine Datei|1<{0} Dateien}", Locale.ROOT)
                .format(new Object[] {0}));
        s("m.nested", new MessageFormat("{0} und {0}", Locale.ROOT)
                .format(new Object[] {"x"}));
        s("m.dollar", new MessageFormat("{0}", Locale.ROOT).format(new Object[] {"a$b"}));
        s("m.stringArgs", count.format(new Object[] {"a", "b"}));
        s("m.equals", count.equals(new MessageFormat("{0} von {1} Elementen", Locale.ROOT)));
        try {
            new MessageFormat("{0", Locale.ROOT);
        } catch (Throwable t) {
            err("merr.brace", t);
        }
        try {
            new MessageFormat("{9,number}", Locale.ROOT);
        } catch (Throwable t) {
            err("merr.highIndex", t);
        }
        try {
            new MessageFormat("{0,number", Locale.ROOT);
        } catch (Throwable t) {
            err("merr.badChoice", t);
        }
    }

    static void decimals() {
        DecimalFormatSymbols root = DecimalFormatSymbols.getInstance(Locale.ROOT);
        s("df.symbols", root.getDecimalSeparator() + " " + root.getGroupingSeparator());
        DecimalFormat plain = new DecimalFormat("#,##0.###", root);
        s("df.format", plain.format(1234567.891));
        s("df.formatRound", plain.format(1234567.8916));
        s("df.formatInt", plain.format(42));
        s("df.formatNeg", plain.format(-1234567.891));
        DecimalFormat fixed = new DecimalFormat("0.00", root);
        s("df.fixed", fixed.format(3.14159));
        s("df.fixedHalfEven", fixed.format(2.5));
        s("df.negZero", fixed.format(-0.0));
        DecimalFormat percent = new DecimalFormat("0.00%", root);
        s("df.percent", percent.format(0.456));
        DecimalFormat even = new DecimalFormat("0", root);
        even.setRoundingMode(java.math.RoundingMode.HALF_EVEN);
        s("df.halfEven", even.format(2.5));
        even.setRoundingMode(java.math.RoundingMode.CEILING);
        s("df.ceiling", even.format(2.3));
        even.setRoundingMode(java.math.RoundingMode.UNNECESSARY);
        try {
            s("df.unnecessary", even.format(2.5));
        } catch (Throwable t) {
            err("dferr.unnecessary", t);
        }
        DecimalFormat parse = new DecimalFormat("#,##0.###", root);
        try {
            s("df.parse", parse.parse("1,234.56"));
        } catch (Throwable t) {
            err("dferr.parse", t);
        }
        try {
            parse.parse("x");
        } catch (ParseException t) {
            err("dferr.parseText", t);
        }
        DecimalFormatSymbols swapped = new DecimalFormatSymbols(Locale.ROOT);
        swapped.setDecimalSeparator(',');
        swapped.setGroupingSeparator('.');
        // The pattern is written with ROOT symbols and printed with the swapped ones.
        DecimalFormat de = new DecimalFormat("#,##0.00", swapped);
        s("df.german", de.format(1234.5));
        try {
            s("df.germanParse", de.parse("1.234,50"));
        } catch (ParseException t) {
            err("dferr.germanParse", t);
        }
        DecimalFormat money = new DecimalFormat("¤#,##0.00", root);
        s("df.currency", money.format(1234.5));
        var iter = plain.formatToCharacterIterator(1234.5);
        StringBuilder chars = new StringBuilder();
        for (char c = iter.first(); c != java.text.AttributedCharacterIterator.DONE; c = iter.next()) {
            chars.append(c);
        }
        s("df.iterText", chars.toString());
    }
}