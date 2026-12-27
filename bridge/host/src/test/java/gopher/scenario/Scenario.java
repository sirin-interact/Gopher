package gopher.scenario;

import gopher.boot.Exit;
import gopher.boot.HostModule;
import gopher.boot.HostRuntime;
import gopher.boot.launch.ApiLoader;
import gopher.boot.log.LogOutput;
import gopher.boot.log.Logging;
import gopher.gen.Core;
import gopher.link.LiveObjects;
import gopher.link.Region;
import gopher.link.TestRegion;
import gopher.live.LiveChecks;
import gopher.live.core.MemoryCore;
import gopher.synth.Missing;
import gopher.value.ValueChecks;
import java.io.IOException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.logging.Level;
import java.util.logging.Logger;

/** What the test process does. Results are log lines that start with RESULT. */
public final class Scenario {
    static final Logger LOG = Logger.getLogger("");

    private Scenario() {}

    /** Arguments: pack file, server folder, Minecraft version, scenario, its arguments. */
    public static void main(ApiLoader loader, String[] arguments) {
        Logging.install(new LogOutput(false));
        Thread server = new Thread(null, () -> run(loader, arguments), "Server thread", 16 << 20);
        server.setContextClassLoader(loader);
        server.start();
    }

    public static void result(String name, Object value) {
        LOG.info("RESULT " + name + "=" + value);
    }

    private static void run(ApiLoader loader, String[] arguments) {
        int code = 0;
        try {
            long start = System.nanoTime();
            HostRuntime runtime = new HostRuntime(loader);
            Region region = TestRegion.create();
            MemoryCore core = connect(runtime, region);
            Path folder = Path.of(arguments[1]);
            runtime.boot(read(arguments[0]), folder, folder.resolve("plugins"), arguments[2]);
            runtime.plugins().subscriptions().sendTo(region::wanted);
            result("boot.ms", (System.nanoTime() - start) / 1_000_000);
            switch (arguments[3]) {
                case "api" -> ApiCheck.run(runtime, Path.of(arguments[4]), Path.of(arguments[5]));
                case "race" -> RaceCheck.run(loader, Path.of(arguments[4]), Long.parseLong(arguments[5]));
                case "values" -> {
                    core.addWorld("minecraft:overworld", "world", 0);
                    ValueChecks.run(runtime, folder);
                }
                case "live" -> LiveChecks.run(runtime, core, Path.of(arguments[4]));
                case "plugins" -> PluginScript.run(runtime, core, Path.of(arguments[4]));
                default -> throw new IllegalArgumentException("unknown scenario " + arguments[3]);
            }
            Missing.hits().forEach((method, count) -> result("missing", count + "x " + method));
        } catch (Throwable e) {
            LOG.log(Level.SEVERE, "The scenario failed", e);
            code = 1;
        }
        Exit.orderly(code);
    }

    /** Puts a core into the memory of this process and links the host to it. */
    private static MemoryCore connect(HostRuntime runtime, Region region) {
        MemoryCore core = new MemoryCore(region);
        for (HostModule module : runtime.modules()) {
            if (module instanceof LiveObjects live) {
                core.attach(live);
                live.connect(new Core(core), region);
            }
        }
        return core;
    }

    private static byte[] read(String file) throws IOException {
        return Files.readAllBytes(Path.of(file));
    }
}
