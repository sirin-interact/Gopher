// java.time in depth: zones with daylight saving transitions, periods, durations,
// adjusters, ISO weeks, formatting and parsing, overflow and the old Calendar.
import java.text.ParseException;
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
import java.time.ZoneOffset;
import java.time.ZonedDateTime;
import java.time.zone.ZoneOffsetTransition;
import java.time.zone.ZoneRules;
import java.time.format.DateTimeFormatter;
import java.time.format.DateTimeFormatterBuilder;
import java.time.format.DateTimeParseException;
import java.time.format.FormatStyle;
import java.time.format.TextStyle;
import java.time.temporal.ChronoField;
import java.time.temporal.ChronoUnit;
import java.time.temporal.IsoFields;
import java.time.temporal.JulianFields;
import java.time.temporal.TemporalAdjusters;
import java.time.temporal.WeekFields;
import java.util.Calendar;
import java.util.GregorianCalendar;
import java.util.Locale;
import java.util.SimpleTimeZone;
import java.util.TimeZone;

public class Lib2Time {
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

    interface Lib2TimeJob {
        void run() throws Exception;
    }

    static void run(String label, Lib2TimeJob body) {
        try {
            body.run();
        } catch (Throwable t) {
            err(label, t);
        }
    }

    public static void main(String[] args) {
        zones();
        transitions();
        periods();
        durations();
        adjusters();
        isoWeeks();
        printing();
        parsing();
        overflow();
        legacy();
        System.out.println("lib2time.done: 1");
    }

    static final String[] ZONES = {"Europe/Berlin", "America/New_York", "Asia/Seoul", "Australia/Lord_Howe", "UTC"};

    static void zones() {
        ZoneId system = ZoneId.systemDefault();
        b("zones.systemDefault.fixed", system.getRules().isFixedOffset());
        for (String id : ZONES) {
            ZoneId zone = ZoneId.of(id);
            ZoneRules rules = zone.getRules();
            l("zones." + id + ".fixed", rules.isFixedOffset() ? 1 : 0);
            l("zones." + id + ".rulesEpochSeconds", rules.getStandardOffset(Instant.EPOCH).getTotalSeconds());
            l("zones." + id + ".rulesOffsetNow", rules.getOffset(Instant.EPOCH.plusSeconds(1)).getTotalSeconds());
            Instant probe = Instant.parse("2026-07-01T12:00:00Z");
            l("zones." + id + ".offsetJuly", rules.getOffset(probe).getTotalSeconds());
            l("zones." + id + ".dstJuly", rules.getDaylightSavings(probe).getSeconds());
        }
        for (String offset : new String[] {"+02:00", "-05:30", "Z", "+14:00"}) {
            ZoneOffset zone = ZoneOffset.of(offset);
            i("zones.offset" + offset + ".seconds", zone.getTotalSeconds());
            s("zones.offset" + offset + ".id", zone.getId());
        }
        run("zones.offsetBad", () -> {
            ZoneOffset.of("+07:90");
        });
        l("zones.ofInstantEpoch", ZonedDateTime.ofInstant(Instant.EPOCH, ZoneId.of("Europe/Berlin")).toEpochSecond());
    }

    static void transitions() {
        Instant probe = Instant.parse("2026-01-01T00:00:00Z");
        for (String id : ZONES) {
            ZoneId zone = ZoneId.of(id);
            ZoneRules rules = zone.getRules();
            ZoneOffsetTransition next = rules.nextTransition(probe);
            ZoneOffsetTransition previous = rules.previousTransition(probe);
            s("trans." + id + ".next", next == null ? "none" : next.toString() + " gap" + (next.isGap() ? 1 : 0));
            s("trans." + id + ".previous", previous == null ? "none" : previous.toString() + " overlap" + (previous.isOverlap() ? 1 : 0));
            l("trans." + id + ".nextDuration", next == null ? 0 : next.getDuration().getSeconds());
            l("trans." + id + ".beforeProbe", rules.getOffset(probe).getTotalSeconds());
            l("trans." + id + ".standardProbe", rules.getStandardOffset(probe).getTotalSeconds());
            l("trans." + id + ".daylightProbe", rules.getDaylightSavings(probe).getSeconds());
            l("trans." + id + ".daylightWinter", rules.getDaylightSavings(LocalDate.of(2026, 1, 1).atStartOfDay(zone).toInstant()).getSeconds());
            l("trans." + id + ".daylightSummer", rules.getDaylightSavings(LocalDate.of(2026, 7, 1).atStartOfDay(zone).toInstant()).getSeconds());
            scanYear("trans." + id, rules, LocalDate.of(2026, 1, 1));
        }
        LocalDateTime overlap = LocalDate.of(2026, 10, 25).atTime(2, 30);
        ZoneId berlin = ZoneId.of("Europe/Berlin");
        i("trans.berlin.overlapCount", berlin.getRules().getValidOffsets(overlap).size());
        s("trans.berlin.overlapFirst", ZonedDateTime.ofLocal(overlap, berlin, berlin.getRules().getValidOffsets(overlap).get(0)).toInstant().getEpochSecond());
        s("trans.berlin.overlapLast", ZonedDateTime.ofLocal(overlap, berlin, berlin.getRules().getValidOffsets(overlap).get(1)).toInstant().getEpochSecond());
        LocalDateTime gap = LocalDate.of(2026, 3, 29).atTime(2, 30);
        l("trans.berlin.gapShifted", ZonedDateTime.of(gap, berlin).getHour());
        l("trans.berlin.gapMinute", ZonedDateTime.of(gap, berlin).getMinute());
        l("trans.berlin.gapOffset", ZonedDateTime.of(gap, berlin).getOffset().getTotalSeconds());
        ZoneOffset seoulOffset = ZoneId.of("Asia/Seoul").getRules().getOffset(Instant.parse("1990-01-01T00:00:00Z"));
        l("trans.seoul.pastOffset", seoulOffset.getTotalSeconds());
        l("trans.seoul.nowOffset", ZoneId.of("Asia/Seoul").getRules().getOffset(Instant.parse("2026-01-01T00:00:00Z")).getTotalSeconds());
        ZonedDateTime moved = ZonedDateTime.of(2026, 3, 29, 1, 30, 0, 0, ZoneId.of("Europe/Berlin"));
        ZonedDateTime pushed = moved.plusDays(1);
        l("trans.plusOneDayHour", pushed.getHour());
        l("trans.plusOneDayOffset", pushed.getOffset().getTotalSeconds());
        l("trans.plusOneDayMinutes", ChronoUnit.MINUTES.between(moved, pushed));
        l("trans.plusMonthsHour", ZonedDateTime.of(2026, 3, 29, 0, 30, 0, 0, ZoneId.of("Europe/Berlin")).plusMonths(1).getHour());
        i("trans.lordHoweMinutes", (ZoneId.of("Australia/Lord_Howe").getRules().getOffset(Instant.parse("2026-07-01T00:00:00Z")).getTotalSeconds() / 60) % 60);
    }

    static void scanYear(String label, ZoneRules rules, LocalDate start) {
        LocalDate day = start;
        LocalDate end = start.plusYears(1);
        int changes = 0;
        ZoneOffset previous = rules.getOffset(day.atTime(12, 0));
        while (day.isBefore(end)) {
            day = day.plusDays(1);
            ZoneOffset current = rules.getOffset(day.atTime(12, 0));
            if (!current.equals(previous)) {
                changes++;
                if (changes <= 1) {
                    s(label + ".change" + changes, day + " " + previous.getTotalSeconds() + "->" + current.getTotalSeconds());
                }
                previous = current;
            }
        }
        i(label + ".changes", changes);
        s(label + ".gapOffsets", rules.getValidOffsets(LocalDate.of(2026, 3, 29).atTime(2, 30))
                + " " + rules.getValidOffsets(LocalDate.of(2026, 10, 25).atTime(2, 30))
                + " " + rules.getValidOffsets(LocalDate.of(2026, 10, 4).atTime(2, 15))
                + " " + rules.getValidOffsets(LocalDate.of(2026, 4, 5).atTime(2, 30)));
    }

    static void periods() {
        Period one = Period.of(2, -3, 4);
        l("periods.days", one.getDays());
        l("periods.months", one.getMonths());
        l("periods.years", one.getYears());
        s("periods.toString", one.toString());
        s("periods.normalized", one.normalized().toString());
        s("periods.negated", one.negated().toString());
        l("periods.between", Period.between(LocalDate.of(2000, 2, 29), LocalDate.of(2026, 1, 1)).getDays());
        l("periods.betweenMonths", Period.between(LocalDate.of(2000, 2, 29), LocalDate.of(2026, 1, 1)).getMonths());
        l("periods.betweenNegative", Period.between(LocalDate.of(2026, 1, 1), LocalDate.of(2000, 2, 29)).getDays());
        s("periods.addToDate", LocalDate.of(2024, 2, 29).plus(one));
        s("periods.addToDate2", LocalDate.of(2024, 2, 29).plusYears(4));
        s("periods.addToDateNeg", LocalDate.of(2024, 2, 29).minusYears(1));
        l("periods.multiplied", Period.ofDays(3).multipliedBy(7).getDays());
        l("periods.multipliedMonths", Period.ofMonths(13).multipliedBy(3).toTotalMonths());
        i("periods.multipliedZero", Period.of(1, 2, 3).multipliedBy(0).isZero() ? 1 : 0);
        l("periods.addToMonthEnd", LocalDate.of(2026, 1, 31).plusMonths(1).getDayOfMonth());
        l("periods.addToMonthEndNeg", LocalDate.of(2026, 3, 31).minusMonths(1).getDayOfMonth());
        l("periods.totalMonths", Period.of(-1, -13, -1).toTotalMonths());
        l("periods.betweenYearsLeap", Period.between(LocalDate.of(2000, 1, 1), LocalDate.of(2100, 1, 1)).getYears());
        b("periods.leap2000", Year.isLeap(2000L));
        b("periods.leap1900", Year.isLeap(1900L));
        b("periods.leap2100", Year.isLeap(2100L));
        l("periods.lengthOf2100", Year.of(2100).length());
        l("periods.monthLength2100", YearMonth.of(2100, 2).lengthOfMonth());
        s("periods.yearMonthBetween", YearMonth.of(2026, 12).plusMonths(3));
        s("periods.yearMonthMinus", YearMonth.from(LocalDate.of(2026, 1, 1)).minusMonths(13));
        l("periods.chronoUnitBetween", ChronoUnit.MONTHS.between(LocalDate.of(2024, 2, 29), LocalDate.of(2026, 2, 28)));
        l("periods.untilLeap", LocalDate.of(2024, 2, 29).until(LocalDate.of(2028, 2, 29), ChronoUnit.YEARS));
    }

    static void durations() {
        Duration d = Duration.ofDays(2).plus(Duration.ofHours(3).plusSeconds(30));
        l("durations.seconds", d.getSeconds());
        l("durations.nano", d.getNano());
        l("durations.toDays", d.toDays());
        l("durations.toHours", d.toHours());
        l("durations.toMinutesPart", d.toMinutesPart());
        l("durations.toMillis", d.toMillis());
        s("durations.toString", d.toString());
        l("durations.negated", Duration.ofMinutes(-5).negated().toSeconds());
        run("durations.absolute", () -> {
            l("durations.absolute.seconds", Duration.between(LocalTime.of(23, 30), LocalTime.of(0, 30)).getSeconds());
        });
        run("durations.betweenDates", () -> {
            l("durations.betweenDates.seconds", Duration.between(LocalDate.of(2026, 1, 1), LocalDate.of(2026, 1, 2)).getSeconds());
        });
        l("durations.betweenDateLocal", Duration.between(LocalDate.of(2026, 1, 1).atStartOfDay(), LocalDate.of(2026, 1, 2).atStartOfDay()).getSeconds());
        l("durations.betweenInstants", Duration.ofSeconds(5).abs().between(Instant.EPOCH, Instant.ofEpochSecond(10)).getSeconds());
        b("durations.zero", Duration.ZERO.isZero());
        l("durations.localShift", Duration.between(LocalDateTime.of(2026, 3, 29, 1, 30), LocalDateTime.of(2026, 3, 29, 2, 30)).getSeconds());
        l("durations.truncatedToDays", Duration.ofSeconds(90000).truncatedTo(ChronoUnit.DAYS).getSeconds());
        l("durations.truncatedHours", Duration.ofMinutes(45).truncatedTo(ChronoUnit.HOURS).toMinutes());
        l("durations.maxAdd", Duration.ofSeconds(Long.MAX_VALUE / 2).plusSeconds(Long.MAX_VALUE / 4).getSeconds());
        run("durations.maxOverflow", () -> {
            l("durations.maxOverflow.seconds", Duration.ofSeconds(Long.MAX_VALUE - 10).plusSeconds(20).getSeconds());
        });
        l("durations.parseSeconds", Duration.parse("PT1H30M10.5S").toNanos());
        l("durations.addToInstant", Instant.ofEpochSecond(100).plus(Duration.ofSeconds(-150)).getEpochSecond());
        l("durations.addToInstantNano", Instant.ofEpochSecond(100).plusNanos(900_000_000L).getNano());
        s("durations.addToTime", LocalTime.of(23, 0).plus(Duration.ofHours(2)));
        run("durations.parseBad", () -> {
            Duration.parse("P1Y");
        });
    }

    static void adjusters() {
        LocalDate base = LocalDate.of(2026, 5, 13);
        s("adjusters.firstInMonth", base.with(TemporalAdjusters.firstInMonth(DayOfWeek.FRIDAY)).toString());
        s("adjusters.lastInMonth", base.with(TemporalAdjusters.lastInMonth(DayOfWeek.MONDAY)).toString());
        s("adjusters.lastDayOfMonth", base.with(TemporalAdjusters.lastDayOfMonth()).toString());
        s("adjusters.firstDayOfNextMonth", base.with(TemporalAdjusters.firstDayOfNextMonth()).toString());
        s("adjusters.firstDayOfYear", base.with(TemporalAdjusters.firstDayOfYear()).toString());
        s("adjusters.lastDayOfYear", base.with(TemporalAdjusters.lastDayOfYear()).toString());
        s("adjusters.nextMonday", base.with(TemporalAdjusters.next(DayOfWeek.MONDAY)).toString());
        s("adjusters.nextSameDay", base.with(TemporalAdjusters.next(DayOfWeek.WEDNESDAY)).toString());
        s("adjusters.previousFriday", base.with(TemporalAdjusters.previous(DayOfWeek.FRIDAY)).toString());
        s("adjusters.nextOrSame", base.with(TemporalAdjusters.nextOrSame(DayOfWeek.WEDNESDAY)).toString());
        s("adjusters.previousOrSame", base.with(TemporalAdjusters.previousOrSame(DayOfWeek.SUNDAY)).toString());
        s("adjusters.dayOfWeekInMonth2", base.with(TemporalAdjusters.dayOfWeekInMonth(2, DayOfWeek.SUNDAY)).toString());
        s("adjusters.dayOfWeekInMonthNeg", base.with(TemporalAdjusters.dayOfWeekInMonth(-1, DayOfWeek.SUNDAY)).toString());
        s("adjusters.dayOfWeekInMonth4", base.with(TemporalAdjusters.dayOfWeekInMonth(4, DayOfWeek.SUNDAY)).toString());
        s("adjusters.onFeb29", LocalDate.of(2024, 2, 29).plusYears(1).toString());
        s("adjusters.onFeb29Minus", LocalDate.of(2028, 2, 29).minusYears(1).toString());
        s("adjusters.chain", base.with(TemporalAdjusters.lastDayOfMonth()).with(TemporalAdjusters.firstDayOfMonth()).toString());
        s("adjusters.dayOfWeekText", base.getDayOfWeek().getDisplayName(TextStyle.SHORT, Locale.ROOT));
        s("adjusters.monthText", base.getMonth().getDisplayName(TextStyle.FULL, Locale.ROOT));
        i("adjusters.dayOfYear", base.getDayOfYear());
        l("adjusters.julianDay", base.getLong(JulianFields.JULIAN_DAY));
        l("adjusters.modifiedJulian", base.getLong(JulianFields.MODIFIED_JULIAN_DAY));
        l("adjusters.dayOfQuarter", LocalDate.of(2026, 5, 1).get(IsoFields.DAY_OF_QUARTER));
        s("adjusters.alignedQuarter", LocalDate.of(2026, 5, 13).with(IsoFields.DAY_OF_QUARTER, 1));
        s("adjusters.minusDaysWrap", LocalDate.of(2026, 3, 1).minusDays(40));
        s("adjusters.localTime", LocalTime.of(23, 59, 59, 999_999_999).withNano(0));
        s("adjusters.truncated", LocalTime.of(13, 45, 30, 500).truncatedTo(ChronoUnit.MINUTES));
        l("adjusters.roundedMinute", LocalTime.of(13, 45, 30).until(LocalTime.of(13, 45, 30).plusMinutes(1), ChronoUnit.MINUTES));
    }


    static void isoWeeks() {
        LocalDate xmas = LocalDate.of(2026, 12, 28);
        LocalDate first = LocalDate.of(2027, 1, 3);
        WeekFields iso = WeekFields.ISO;
        l("weeks.isoWeekOf", xmas.get(iso.weekOfWeekBasedYear()));
        l("weeks.isoWeekYearOf", xmas.get(iso.weekBasedYear()));
        l("weeks.isoWeekOfNext", first.get(iso.weekOfWeekBasedYear()));
        l("weeks.isoWeekYearOfNext", first.get(iso.weekBasedYear()));
        l("weeks.isoWeek2026", LocalDate.of(2026, 1, 1).get(iso.weekOfWeekBasedYear()));
        l("weeks.isoWeekYear2026", LocalDate.of(2026, 1, 1).get(iso.weekBasedYear()));
        l("weeks.isoWeek2021", LocalDate.of(2021, 1, 1).get(iso.weekOfWeekBasedYear()));
        l("weeks.isoWeekYear2021", LocalDate.of(2021, 1, 1).get(iso.weekBasedYear()));
        l("weeks.isoDayOfWeek", xmas.get(iso.dayOfWeek()));
        l("weeks.isoDayOfWeekSunday", LocalDate.of(2026, 12, 27).get(iso.dayOfWeek()));
        l("weeks.isoWeekOfYear", xmas.get(iso.weekOfYear()));
        l("weeks.isoQuarterOfYear", LocalDate.of(2026, 5, 13).get(IsoFields.QUARTER_OF_YEAR));
        l("weeks.isoAlignedDayOfQuarter", LocalDate.of(2026, 5, 13).with(IsoFields.DAY_OF_QUARTER, IsoFields.DAY_OF_QUARTER.range().getMinimum()).get(ChronoField.DAY_OF_MONTH));
        for (int days : new int[] {1, 4, 7}) {
            WeekFields wf = WeekFields.of(DayOfWeek.MONDAY, days);
            l("weeks.of" + days + ".week", LocalDate.of(2026, 1, 1).get(wf.weekOfWeekBasedYear()));
            l("weeks.of" + days + ".weekOfYear", LocalDate.of(2026, 1, 1).get(wf.weekOfYear()));
        }
        for (DayOfWeek dow : new DayOfWeek[] {DayOfWeek.SUNDAY, DayOfWeek.MONDAY}) {
            WeekFields wf = WeekFields.of(dow, 4);
            l("weeks.firstDay" + dow.getValue(), LocalDate.of(2026, 1, 1).get(wf.dayOfWeek()));
        }
        l("weeks.plusWeeksDay", LocalDate.of(2026, 12, 28).plusWeeks(1).get(ChronoField.DAY_OF_MONTH));
        s("weeks.sundayOfWeek", LocalDate.of(2026, 5, 13).with(TemporalAdjusters.nextOrSame(DayOfWeek.SUNDAY)));
        l("weeks.leapWeeks2020", LocalDate.of(2020, 12, 31).get(iso.weekOfWeekBasedYear()));
        l("weeks.leapWeekYear2020", LocalDate.of(2020, 12, 31).get(iso.weekBasedYear()));
    }

    static void printing() {
        ZonedDateTime instant = ZonedDateTime.of(2026, 5, 13, 14, 45, 30, 123_000_000, ZoneId.of("Europe/Berlin"));
        s("print.isoInstant", instant.toInstant().toString());
        s("print.isoZonedDateTime", instant.toString());
        s("print.isoLocalDate", LocalDate.of(2026, 5, 13).toString());
        s("print.isoLocalTime", LocalTime.of(14, 45, 30, 123_000_000).toString());
        s("print.isoLocalDateTime", LocalDateTime.of(2026, 5, 13, 14, 45).toString());
        s("print.formatterIso", DateTimeFormatter.ISO_INSTANT.format(instant.toInstant()));
        s("print.formatterOffset", DateTimeFormatter.ISO_OFFSET_DATE_TIME.format(instant));
        s("print.formatterZonedId", DateTimeFormatter.ISO_ZONED_DATE_TIME.format(instant));
        DateTimeFormatter pattern = DateTimeFormatter.ofPattern("dd.MM.yyyy HH:mm:ss z", Locale.ROOT);
        s("print.pattern", pattern.format(instant));
        s("print.patternUs", DateTimeFormatter.ofPattern("EEE, d MMMM yyyy", Locale.US).format(instant));
        s("print.patternRoot", DateTimeFormatter.ofPattern("EEEE dd MMM yy G", Locale.ROOT).format(instant));
        s("print.localizedShort", DateTimeFormatter.ofLocalizedDate(FormatStyle.SHORT).withLocale(Locale.US).format(LocalDate.of(2026, 5, 13)));
        s("print.localizedMedium", DateTimeFormatter.ofLocalizedDateTime(FormatStyle.MEDIUM).withLocale(Locale.US).withZone(ZoneId.of("UTC")).format(instant));
        s("print.withLocale", pattern.withLocale(Locale.US).format(instant));
        DateTimeFormatter built = new DateTimeFormatterBuilder().appendValue(ChronoField.YEAR, 4).appendLiteral('-')
                .appendValue(ChronoField.MONTH_OF_YEAR, 2).appendLiteral('-').appendValue(ChronoField.DAY_OF_MONTH, 2).toFormatter(Locale.ROOT);
        s("print.builder", built.format(LocalDate.of(2026, 5, 3)));
        s("print.builderOffset", new DateTimeFormatterBuilder().appendOffset("+HHmm", "Z").toFormatter(Locale.ROOT)
                .format(ZoneOffset.ofHoursMinutes(5, 30)));
        s("print.builderOptional", new DateTimeFormatterBuilder().appendLiteral("x=").optionalStart().appendValue(ChronoField.YEAR).optionalEnd().toFormatter(Locale.ROOT)
                .format(LocalDate.of(2026, 5, 3)));
        s("print.zoneNameShort", instant.getZone().getDisplayName(TextStyle.SHORT, Locale.US));
        s("print.monthDisplay", Month.FEBRUARY.getDisplayName(TextStyle.SHORT, Locale.ROOT));
        s("print.formatInstantNano", DateTimeFormatter.ISO_INSTANT.format(Instant.ofEpochSecond(-1, 500_000_000)));
        s("print.formatMax", DateTimeFormatter.ISO_LOCAL_DATE.format(LocalDate.MAX));
        s("print.formatTimeMax", LocalTime.MAX.toString());
    }

    static void parsing() {
        s("parse.localDate", LocalDate.parse("2026-05-13").toString());
        s("parse.localTime", LocalTime.parse("14:45:30").toString());
        s("parse.localDateTime", LocalDateTime.parse("2026-05-13T14:45:30").toString());
        s("parse.zonedDateTime", ZonedDateTime.parse("2026-05-13T14:45:30+02:00[Europe/Berlin]").toString());
        s("parse.instant", Instant.parse("2026-05-13T12:45:30Z").toString());
        l("parse.offsetSeconds", ZonedDateTime.parse("2026-05-13T14:45:30+05:30").getOffset().getTotalSeconds());
        run("parse.isoWeekDate", () -> {
            s("parse.isoWeekDate.value", LocalDate.parse("2026-W20-3"));
        });
        s("parse.isoWeekDateBuilder", LocalDate.parse("2026-W20-3", new DateTimeFormatterBuilder()
                .appendValue(WeekFields.ISO.weekBasedYear(), 4)
                .appendLiteral("-W")
                .appendValue(WeekFields.ISO.weekOfWeekBasedYear(), 2)
                .appendLiteral("-")
                .appendValue(WeekFields.ISO.dayOfWeek(), 1)
                .toFormatter(Locale.ROOT)));
        s("parse.duration", Duration.parse("PT2H").toString());
        s("parse.period", Period.parse("P1Y2M3D").toString());
        s("parse.yearMonth", YearMonth.parse("2026-05").toString());
        s("parse.withFormatter", DateTimeFormatter.ofPattern("dd/MM/yyyy", Locale.ROOT).parse("13/05/2026", LocalDate::from).toString());
        s("parse.withFormatterUs", DateTimeFormatter.ofPattern("d.M.yyyy", Locale.US).parse("3.5.2026", LocalDate::from).toString());
        s("parse.withZoneSeoul", ZonedDateTime.parse("2026-05-13T14:45:30Z[UTC]").withZoneSameInstant(ZoneId.of("Asia/Seoul")));
        l("parse.offsetFromInstant", ZonedDateTime.parse("2026-05-13T14:45:30+02:00[UTC]", DateTimeFormatter.ISO_ZONED_DATE_TIME).getOffset().getTotalSeconds());
        run("parse.badDate", () -> {
            LocalDate.parse("2026-02-30");
        });
        run("parse.badText", () -> {
            LocalDate.parse("not a date");
        });
        run("parse.empty", () -> {
            LocalDate.parse("");
        });
        run("parse.truncated", () -> {
            LocalDate.parse("2026-13-45");
        });
        run("parse.wrongFormatter", () -> {
            DateTimeFormatter.ofPattern("yyyy-MM-dd", Locale.ROOT).parse("13/05/2026", LocalDate::from);
        });
        run("parse.textNotFound", () -> {
            DateTimeFormatter.ofPattern("yyyy-MM-dd HH:mm", Locale.ROOT).parse("2026-05-13", LocalDateTime::from);
        });
        s("parse.partial", new DateTimeFormatterBuilder().appendValue(ChronoField.YEAR).toFormatter(Locale.ROOT)
                .parse("2026", Lib2Time::yearFrom).getClass().getSimpleName());
        l("parse.partialYear", new DateTimeFormatterBuilder().appendValue(ChronoField.YEAR).toFormatter(Locale.ROOT)
                .parse("2026", Lib2Time::yearFrom).getValue());
    }

    static Year yearFrom(java.time.temporal.TemporalAccessor parsed) {
        return Year.from(parsed);
    }

    static long yearNumber(java.time.temporal.TemporalAccessor parsed) {
        return parsed.get(ChronoField.YEAR);
    }

    static void overflow() {
        run("overflow.dateMax", () -> {
            l("overflow.dateMax.value", LocalDate.MAX.plusDays(1).toEpochDay());
        });
        run("overflow.dateMin", () -> {
            l("overflow.dateMin.value", LocalDate.MIN.minusDays(1).toEpochDay());
        });
        s("overflow.dateAddYears", LocalDate.of(2024, 2, 29).plusYears(3).toString());
        run("overflow.timePlus", () -> {
            l("overflow.timePlus.value", LocalTime.of(23, 0).plusHours(2).toSecondOfDay());
        });
        s("overflow.timePlusHours", LocalTime.of(23, 0).plusHours(24));
        s("overflow.timePlusHoursBack", LocalTime.of(1, 0).plusHours(-3));
        s("overflow.timeMinusDays", LocalTime.of(0, 30).minusNanos(1));
        run("overflow.zonedGap", () -> {
            l("overflow.zonedGap.value", ZonedDateTime.of(2026, 3, 29, 2, 30, 0, 0, ZoneId.of("Europe/Berlin")).toEpochSecond());
        });
        l("overflow.zonedOverlapFirst", ZonedDateTime.of(2026, 10, 25, 2, 30, 0, 0, ZoneId.of("Europe/Berlin")).getOffset().getTotalSeconds());
        l("overflow.zonedMinusDays", ZonedDateTime.of(2026, 3, 29, 12, 0, 0, 0, ZoneId.of("Europe/Berlin")).minusDays(1).getOffset().getTotalSeconds());
        s("overflow.zonedMax", ZonedDateTime.of(LocalDate.MAX.with(ChronoField.DAY_OF_MONTH, 1).with(ChronoField.MONTH_OF_YEAR, 12).atTime(LocalTime.MIDNIGHT), ZoneId.of("Europe/Berlin")));
        run("overflow.zonedMaxPlus", () -> {
            l("overflow.zonedMaxPlus.value", ZonedDateTime.of(LocalDate.MAX.with(ChronoField.DAY_OF_MONTH, 1).with(ChronoField.MONTH_OF_YEAR, 12).atTime(LocalTime.MIDNIGHT), ZoneId.of("Europe/Berlin")).plusDays(1).toEpochSecond());
        });
        l("overflow.instantMinSeconds", Instant.MIN.getEpochSecond());
        l("overflow.instantMaxNanos", Instant.MAX.getNano());
        l("overflow.instantEpochMinus", Instant.ofEpochSecond(Instant.MIN.getEpochSecond() / 2, 500_000_000).getNano());
        l("overflow.chronoBetweenDays", ChronoUnit.DAYS.between(LocalDate.MIN, LocalDate.MAX));
        run("overflow.millisOverflow", () -> {
            l("overflow.millisOverflow.value", Duration.ofDays(Long.MAX_VALUE / 86400L).multipliedBy(2).toDays());
        });
        l("overflow.durationHalf", Duration.ofDays(Long.MAX_VALUE / 172800L).multipliedBy(2).toDays());
        l("overflow.periodYearsMax", Period.ofYears(Integer.MAX_VALUE - 1).plusYears(1).getYears());
        l("overflow.dateEpochDay", LocalDate.of(1970, 1, 1).toEpochDay());
        l("overflow.dateEpochDayMin", LocalDate.MIN.toEpochDay());
        l("overflow.timeNanoMax", LocalTime.MAX.getNano());
        s("overflow.zonedWithEarlier", ZonedDateTime.ofLocal(LocalDate.of(2026, 3, 29).atTime(2, 30), ZoneId.of("Europe/Berlin"), ZoneOffset.ofHours(1)).toString());
    }

    static void legacy() {
        TimeZone fixed = new SimpleTimeZone(3600_000, "FixedPlusOne");
        TimeZone berlin = TimeZone.getTimeZone("Europe/Berlin");
        Calendar cal = new GregorianCalendar(fixed, Locale.ROOT);
        cal.clear();
        cal.set(2026, Calendar.MAY, 13, 14, 45, 30);
        cal.setTimeZone(berlin);
        l("legacy.calMillis", cal.getTimeInMillis());
        i("legacy.calYear", cal.get(Calendar.YEAR));
        i("legacy.calMonth", cal.get(Calendar.MONTH));
        i("legacy.calDayOfMonth", cal.get(Calendar.DAY_OF_MONTH));
        i("legacy.calDayOfWeek", cal.get(Calendar.DAY_OF_WEEK));
        i("legacy.calHour", cal.get(Calendar.HOUR_OF_DAY));
        i("legacy.calZoneOffset", cal.get(Calendar.ZONE_OFFSET));
        i("legacy.calDstOffset", cal.get(Calendar.DST_OFFSET));
        l("legacy.calTimeFromZoned", ZonedDateTime.of(2026, 5, 13, 14, 45, 30, 0, ZoneId.of("Europe/Berlin")).toInstant().toEpochMilli());
        cal.add(Calendar.MONTH, 1);
        i("legacy.calAddMonthDay", cal.get(Calendar.DAY_OF_MONTH));
        cal.add(Calendar.DAY_OF_MONTH, -1);
        i("legacy.calAddDayDay", cal.get(Calendar.DAY_OF_MONTH));
        cal.roll(Calendar.DAY_OF_MONTH, true);
        i("legacy.calRollDay", cal.get(Calendar.DAY_OF_MONTH));
        i("legacy.calGmtOffset", cal.getTimeZone().getOffset(cal.getTimeInMillis()));
        s("legacy.calTimeZoneDisplay", cal.getTimeZone().getDisplayName(false, TimeZone.SHORT, Locale.ROOT));
        i("legacy.utcUseDst", TimeZone.getTimeZone("UTC").useDaylightTime() ? 1 : 0);
        java.text.SimpleDateFormat fmt = new java.text.SimpleDateFormat("yyyy-MM-dd HH:mm:ss z", Locale.ROOT);
        fmt.setTimeZone(fixed);
        String text = fmt.format(new java.util.Date(1778683530000L));
        s("legacy.sdfFormat", text);
        fmt.setTimeZone(berlin);
        s("legacy.sdfBerlin", fmt.format(new java.util.Date(1778683530000L)));
        fmt.applyPattern("yyyy-MM-dd'T'HH:mm:ssXXX");
        fmt.setTimeZone(TimeZone.getTimeZone("UTC"));
        s("legacy.sdfIso", fmt.format(new java.util.Date(0L)));
        fmt.applyPattern("dd.MM.yyyy");
        fmt.setTimeZone(fixed);
        try {
            l("legacy.sdfParse", fmt.parse("13.05.2026").getTime() % 86400000L);
        } catch (ParseException ex) {
            err("legacy.sdfParse", ex);
        }
        fmt.setTimeZone(fixed);
        try {
            java.util.Date parsed = fmt.parse("13.05.2026");
            Calendar back = new GregorianCalendar(fixed, Locale.ROOT);
            back.setTime(parsed);
            i("legacy.sdfParseDay", back.get(Calendar.DAY_OF_MONTH));
        } catch (ParseException ex) {
            err("legacy.sdfParseDay", ex);
        }
        run("legacy.sdfParseBad", () -> {
            fmt.setTimeZone(fixed);
            l("legacy.sdfParseBad.value", fmt.parse("13/05/2026").getTime());
        });
        run("legacy.sdfParseEmpty", () -> {
            l("legacy.sdfParseEmpty.value", fmt.parse("").getTime());
        });
        s("legacy.sdfPattern", fmt.toPattern());
        java.text.DateFormat sdfShort = java.text.DateFormat.getDateInstance(java.text.DateFormat.SHORT, Locale.US);
        s("legacy.sdfDateInstance", sdfShort.format(new java.util.Date(0L)));
    }
}