package gopher.live;

import static org.junit.jupiter.api.Assertions.assertAll;
import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.junit.jupiter.api.Assumptions.assumeTrue;

import gopher.testing.HostRun;
import java.io.IOException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.List;
import java.util.Set;
import java.util.stream.Collectors;
import java.util.stream.Stream;
import org.junit.jupiter.api.io.TempDir;
import org.junit.jupiter.api.parallel.Execution;
import org.junit.jupiter.api.parallel.ExecutionMode;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.MethodSource;

/** Worlds, entities, players and their events, with a core in the memory of the same process. */
@Execution(ExecutionMode.CONCURRENT)
class LiveTest {
    private static final Path SCHEMA = HostRun.BUILD.resolve("../../idl/bridge.idl");

    @TempDir
    Path folder;

    static List<String> versions() {
        return HostRun.versions();
    }

    @ParameterizedTest
    @MethodSource("versions")
    void objectsBehaveLikeThoseOfAServer(String version) {
        HostRun run = HostRun.start(version, folder, "live", SCHEMA.normalize().toString());
        assertAll(
                () -> assertEquals(0, run.exitCode(), run::toString),
                () -> assertEquals(List.of(), run.results("live.failed"), run::toString),
                () -> assertEquals(Set.of("8x not in this core [host] -> ignored",
                                "1x ingredients of the type Heavy [host] -> ignored", "1x no chorus plants [host] -> ignored"),
                        run.results("missing").stream().filter(line -> line.endsWith("ignored")).collect(Collectors.toSet())),
                () -> assertTrue(Integer.parseInt(run.results("live.passed").getFirst()) > 40, run::toString));
    }

    /** Real plugins are not part of this repository. GOPHER_PLUGINS names a folder with their jars. */
    @ParameterizedTest
    @MethodSource("versions")
    void realPluginsFindEverythingTheyCall(String version) throws IOException {
        String jars = System.getenv("GOPHER_PLUGINS");
        assumeTrue(jars != null && HostRun.hasRealPacks(), "needs GOPHER_PLUGINS and GOPHER_PACKS");
        Files.createDirectories(folder.resolve("plugins"));
        try (Stream<Path> files = Files.list(Path.of(jars))) {
            for (Path jar : files.filter(file -> file.toString().endsWith(".jar")).toList()) {
                Files.copy(jar, folder.resolve("plugins").resolve(jar.getFileName()));
            }
        }
        Path script = Files.write(folder.resolve("script.txt"), List.of(
                "join Alice", "join Bob", "lp user Alice permission set * true", "wait 100",
                "as Alice /sethome base", "as Alice /home base", "eco give Alice 100", "as Alice /pay Bob 10",
                "as Alice /msg Bob hi", "points give Alice 5", "say Alice hello",
                "dig Alice 0 63 0", "place Alice 0 64 0 OAK_LOG", "place Alice 0 65 0 OAK_LOG", "dig Alice 0 64 0",
                "give Alice diamond_sword 1", "as Alice /enchant sharpness 5", "as Alice /workbench",
                "as Alice /recipe stick", "as Alice /spawnmob cow 2", "as Alice /world world_nether", "as Alice /top",
                "as Alice /tempban Bob 1h test", "as Alice /unban Bob", "as Alice /huskhomes:sethome x",
                "chunky radius 3", "chunky start", "chunky cancel", "move Alice 20 64 20", "quit Alice"));
        HostRun run = HostRun.start(version, folder, "plugins", script.toString());
        assertAll(
                () -> assertEquals(0, run.exitCode(), run::toString),
                () -> assertTrue(run.results("plugin").stream().allMatch(line -> line.endsWith(" enabled")), run::toString),
                () -> assertEquals(List.of(), run.results("missing")),
                () -> assertFalse(run.logged("Could not pass event"), run::toString));
    }

    /** One line of the script for each thing that plugins may rely on, and one for each that used to surprise them. */
    @ParameterizedTest
    @MethodSource("versions")
    void rulesForPluginsHold(String version) throws IOException {
        Files.createDirectories(folder.resolve("plugins"));
        for (String plugin : List.of("plain.jar", "rules.jar")) {
            Files.copy(HostRun.BUILD.resolve("testPlugins").resolve(plugin), folder.resolve("plugins").resolve(plugin));
        }
        Path script = Files.write(folder.resolve("script.txt"), List.of(
                "join Alice", "rules entered",
                "dig Alice 1 63 0", "rules priorities", "rules look 1 63 0",
                "place Alice 1 64 5 STONE", "rules look 1 64 5",
                "rules next threads", "dig Alice 2 63 0",
                "rules next waiting", "dig Alice 3 63 0",
                "rules next replace", "dig Alice 4 63 0", "rules look 4 63 0",
                "rules next load", "dig Alice 5 63 0",
                "rules next unload", "dig Alice 6 63 0", "rules chunk",
                "rules next mutate", "dig Alice 7 63 0",
                "rules next slow", "dig Alice 8 63 0",
                "move Alice 1 64 0", "move Alice 2 64 0", "move Alice 3 64 0", "rules moves",
                "rules tasks", "rules ran",
                "rules threads", "say Alice hello",
                "rules keep Alice", "rules deep",
                "rules next disable", "dig Alice 9 63 0",
                "quit Alice", "reload cow", "rules kept", "join Alice", "rules again"));
        HostRun run = HostRun.start(version, folder, "plugins", script.toString());
        assertAll(
                () -> assertEquals(0, run.exitCode(), run::toString),
                () -> assertEquals(List.of("[prelogin false, login true false, join true true]"), run.checks("entered")),
                () -> assertEquals(List.of("GRASS_BLOCK"), run.checks("before the effect")),
                () -> assertEquals(List.of("[lowest, normal, second, monitor]"), run.checks("priorities")),
                () -> assertEquals(List.of("AIR STONE STONE"), run.checks("placed")),
                () -> assertEquals(List.of("AIR", "STONE", "GOLD_BLOCK"), run.checks("look")),
                () -> assertEquals(List.of("GRASS_BLOCK Alice false"), run.checks("joined thread")),
                () -> assertEquals(List.of("done"), run.checks("waiting for the own thread")),
                () -> assertEquals(List.of("false [load] true"), run.checks("load in handler")),
                () -> assertEquals(List.of("true []"), run.checks("unload in handler")),
                () -> assertEquals(List.of("true [unload]"), run.checks("unloaded later")),
                () -> assertEquals(List.of("GRASS_BLOCK true"), run.checks("held block")),
                () -> assertEquals(List.of("1000"), run.checks("mutated")),
                () -> assertEquals(List.of("[1, 2, 3]"), run.checks("moves")),
                () -> assertEquals(List.of("Server thread true"), run.checks("sync task")),
                () -> assertEquals(List.of("BCEAD"), run.checks("ran")),
                () -> assertEquals(List.of("false"), run.checks("async task")),
                () -> assertEquals(List.of("Server thread true"), run.checks("sync from async")),
                () -> assertEquals(List.of("refused"), run.checks("sync event from async")),
                () -> assertEquals(List.of("true false"), run.checks("chat")),
                () -> assertEquals(List.of("256"), run.checks("too deep")),
                () -> assertEquals(List.of("256"), run.checks("nested")),
                () -> assertEquals(List.of("false 0"), run.checks("disabled")),
                () -> assertEquals(List.of("true true"), run.checks("quitting")),
                () -> assertEquals(List.of("Alice online false valid false health 13.0 food 20 y 64 teleported false"),
                        run.checks("kept player")),
                () -> assertEquals(List.of("true online true old online false"), run.checks("new player")),
                () -> assertEquals(List.of("true valid true old valid false same id false name null"),
                        run.checks("new cow")),
                () -> assertTrue(run.results("timing").stream().anyMatch(line ->
                        line.contains("RulesPlugin, event=BlockBreakEvent")), "slow handlers are named"));
    }
}
