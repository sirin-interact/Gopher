package ca.spottedleaf.common.time;

import java.util.function.Supplier;

/** How long the ticks of some time took, under the names by which plugins look for that in the server. */
public final class TickData {
    private final Supplier<long[]> source;

    public TickData(Supplier<long[]> source) {
        this.source = source;
    }

    /** Null while there was no tick. */
    public TickReportData generateTickReport(TickTime current, long now, long interval) {
        long[] times = source.get();
        return times.length == 0 ? null : new TickReportData(new SegmentedAverage(times));
    }

    public record TickReportData(SegmentedAverage timePerTickData) {}

    /** The times are in nanoseconds. */
    public record SegmentedAverage(long[] rawData) {}
}
