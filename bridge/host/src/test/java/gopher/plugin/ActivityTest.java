package gopher.plugin;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertThrows;

import java.util.ArrayList;
import java.util.List;
import org.junit.jupiter.api.Test;

class ActivityTest {
    private final List<String> updates = new ArrayList<>();
    private final Activity activity = new Activity(null);

    @Test
    void leavingReturnsToTheOneOutside() {
        activity.sendTo((plugin, since, depth) -> updates.add(plugin + "@" + depth));
        activity.enter(4, "a");
        activity.enter(2, "b");
        activity.leave();
        activity.leave();
        assertEquals(List.of("4@1", "2@2", "4@1", "-1@0"), updates);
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
