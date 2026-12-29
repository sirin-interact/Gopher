package gopher.command;

import static org.junit.jupiter.api.Assertions.assertEquals;

import gopher.plugin.HandlerTiming;
import gopher.plugin.Ledger;
import java.util.List;
import java.util.Map;
import org.junit.jupiter.api.Test;

class HostReportsTest {
    @Test
    void theSlowestPluginComesFirst() {
        assertEquals(List.of(
                "Time in event handlers since the start, slowest plugin first:",
                " - Shop 2.0: 7.5 ms, most of it for PlayerMoveEvent",
                " - Bans 1.1: 3.0 ms, most of it for PlayerJoinEvent",
                " - Quiet 3: 0.0 ms"),
                HostReports.times(Map.of("Bans", "1.1", "Quiet", "3", "Shop", "2.0"), List.of(
                        new HandlerTiming("Bans", "PlayerJoinEvent", "a", 3, 3_000_000),
                        new HandlerTiming("Shop", "PlayerMoveEvent", "b", 9, 3_000_000),
                        new HandlerTiming("Shop", "PlayerMoveEvent", "c", 9, 2_500_000),
                        new HandlerTiming("Shop", "BlockBreakEvent", "c", 1, 2_000_000))));
    }

    @Test
    void onlyWhatCountsIsNamed() {
        assertEquals("BlockBreakEvent 75%, /shop 24%", HostReports.shares(List.of(
                new Ledger.Entry(new Ledger.Work(1, "BlockBreakEvent"), 750),
                new Ledger.Entry(new Ledger.Work(1, "/shop"), 245),
                new Ledger.Entry(new Ledger.Work(1, "task Shop"), 5))));
        assertEquals("", HostReports.shares(List.of()));
    }
}
