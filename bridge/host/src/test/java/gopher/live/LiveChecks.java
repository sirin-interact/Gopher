package gopher.live;

import gopher.boot.HostRuntime;
import gopher.live.core.MemoryCore;
import gopher.scenario.Scenario;

/** Runs all checks of the live objects and reports those that fail. */
public final class LiveChecks {
    private LiveChecks() {}

    public static void run(HostRuntime runtime, MemoryCore core) throws ReflectiveOperationException, InterruptedException {
        core.addWorld("minecraft:overworld", "world", 0);
        core.join("Alice");
        CoverageChecks.missing(core).forEach(method -> Scenario.result("unwritten", method));
    }
}
