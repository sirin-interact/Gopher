package gopher.scenario;

import gopher.boot.Exit;
import gopher.boot.HostModule;
import gopher.boot.HostRuntime;
import gopher.boot.launch.ApiLoader;
import gopher.boot.log.LogOutput;
import gopher.boot.log.Logging;
import gopher.synth.Missing;
import gopher.value.ValueChecks;
import gopher.value.ValueModule;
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
            loader.service(HostModule.class.getName(), ValueModule.class.getName() + "\n" + FakeModule.class.getName());
            HostRuntime runtime = new HostRuntime(loader);
            Path folder = Path.of(arguments[1]);
            runtime.boot(read(arguments[0]), folder, folder.resolve("plugins"), arguments[2]);
            result("boot.ms", (System.nanoTime() - start) / 1_000_000);
            switch (arguments[3]) {
                case "api" -> ApiCheck.run(runtime, Path.of(arguments[4]), Path.of(arguments[5]));
                case "race" -> RaceCheck.run(loader, Path.of(arguments[4]), Long.parseLong(arguments[5]));
                case "values" -> {
                    FakeModule.instance.openWorlds();
                    ValueChecks.run(runtime, folder);
                }
                case "plugins" -> PluginScript.run(runtime, Path.of(arguments[4]));
                default -> throw new IllegalArgumentException("unknown scenario " + arguments[3]);
            }
            Missing.hits().forEach((method, count) -> result("missing", count + "x " + method));
        } catch (Throwable e) {
            LOG.log(Level.SEVERE, "The scenario failed", e);
            code = 1;
        }
        Exit.orderly(code);
    }

    private static byte[] read(String file) throws IOException {
        return Files.readAllBytes(Path.of(file));
    }
}
