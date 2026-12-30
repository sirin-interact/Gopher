package gopher.plugin;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertThrows;

import java.util.ArrayList;
import java.util.List;
import org.junit.jupiter.api.Test;

class ActivityTest {
    private static final long MILLI = 1_000_000;

    private final List<String> updates = new ArrayList<>();
    private final List<String> slow = new ArrayList<>();
    private long now;
    private final Activity activity = new Activity(null, () -> now, (work, times, within, longest) ->
            slow.add(work.plugin() + " " + work.what() + " " + times + " in " + within / MILLI + ", " + longest / MILLI));

    private void work(int plugin, String what, long millis) {
        activity.enter(plugin, what);
        now += millis * MILLI;
        activity.leave();
    }

    @Test
    void leavingReturnsToTheOneOutside() {
        activity.sendTo((plugin, since, depth) -> updates.add(plugin + "@" + depth));
        activity.enter(4, "a");
        activity.enter(2, "b");
        activity.leave();
        activity.leave();
        assertEquals(List.of("4@1", "2@2", "4@1", "-1@0"), updates);
    }

    @Test
    void whoIsSlowAgainAndAgainIsNamedOnce() {
        for (int i = 0; i < 40; i++) {
            work(1, "slow", 60 + i);
            work(1, "quick", 49);
            work(2, "slow", 10);
            work(Activity.NOBODY, "/save-all", 500);
            work(3, Ledger.LIFE, 900);
            now += 1000 * MILLI;
        }
        assertEquals(List.of("1 slow 3 in 5101, 62"), slow);
        now += Delays.SPAN;
        work(1, "slow", 80);
        work(1, "slow", 90);
        assertEquals(1, slow.size());
        work(1, "slow", 80);
        assertEquals("1 slow 3 in 250, 90", slow.getLast());
    }

    @Test
    void theLogSaysWhoAndWhen() {
        assertEquals("Shop has held up the server 3 times in 40 seconds, for up to 147 ms: PlayerDeathEvent. Players notice that, because a tick has only 50 ms",
                Activity.sentence("Shop", "PlayerDeathEvent", 3, 40_900 * MILLI, 147 * MILLI));
        assertEquals("Shop has held up the server 3 times in a second, for up to 60 ms: /shop. Players notice that, because a tick has only 50 ms",
                Activity.sentence("Shop", "/shop", 3, 180 * MILLI, 60 * MILLI));
    }

    @Test
    void rareDelaysAreNoMatter() {
        for (int i = 0; i < 20; i++) {
            work(1, "slow", 200);
            now += Delays.SPAN / 2;
        }
        assertEquals(List.of(), slow);
    }

    /** One plugin breaks a block, and another one takes its time with the event. */
    @Test
    void othersInBetweenHaveToAnswerForThemselves() {
        for (int i = 0; i < 3; i++) {
            activity.enter(1, "task");
            now += 30 * MILLI;
            work(2, "event", 70);
            work(3, "event", 5);
            now += 10 * MILLI;
            activity.leave();
        }
        assertEquals(List.of("2 event 3 in 300, 70"), slow);
    }

    /** The caller never gets to leave when entering failed. */
    @Test
    void anOverflowWhileEnteringLeavesNothingBehind() {
        activity.sendTo((plugin, since, depth) -> {
            throw new StackOverflowError();
        });
        assertThrows(StackOverflowError.class, () -> activity.enter(4, "a"));
        activity.sendTo((plugin, since, depth) -> updates.add(plugin + "@" + depth));
        activity.enter(2, "b");
        activity.leave();
        assertEquals(List.of("2@1", "-1@0"), updates);
    }
}
