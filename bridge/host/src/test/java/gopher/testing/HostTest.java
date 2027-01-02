package gopher.testing;

import static org.junit.jupiter.api.Assertions.assertAll;
import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertTrue;

import gopher.command.TreeNode;
import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.List;
import java.util.jar.JarEntry;
import java.util.jar.JarFile;
import java.util.jar.JarOutputStream;
import java.util.regex.Matcher;
import java.util.regex.Pattern;
import java.util.stream.Stream;
import java.util.zip.ZipEntry;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.io.TempDir;
import org.junit.jupiter.api.parallel.Execution;
import org.junit.jupiter.api.parallel.ExecutionMode;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.MethodSource;

/** The whole plugin host with a fake core, against every supported version of the API. */
@Execution(ExecutionMode.CONCURRENT)
class HostTest {
    private static final Path PLUGINS = HostRun.BUILD.resolve("testPlugins");

    @TempDir
    Path folder;

    static List<String> versions() {
        return HostRun.versions();
    }

    private Path script(String... lines) throws IOException {
        return Files.write(folder.resolve("script.txt"), List.of(lines));
    }

    private void install(String... plugins) throws IOException {
        Files.createDirectories(folder.resolve("plugins"));
        for (String plugin : plugins) {
            Files.copy(PLUGINS.resolve(plugin + ".jar"), folder.resolve("plugins").resolve(plugin + ".jar"));
        }
    }

    /** Criteria need a scoreboard, skin patches need item values. The template is never meant to be initialised. */
    @ParameterizedTest
    @MethodSource("versions")
    void everyApiClassInitialisesAndEveryOpenTypeCanBeImplemented(String version) throws IOException {
        Path events = Files.write(folder.resolve("events.txt"), ApiEvents.of(HostRun.apiJar(versions().getFirst())));
        HostRun run = HostRun.start(version, folder, "api", HostRun.apiJar(version).toString(), events.toString());
        List<String> unexpected = run.results("uninitialised").stream()
                .filter(line -> !line.startsWith("org/bukkit/scoreboard/Criteria"))
                .filter(line -> !line.contains("ResolvableProfile$SkinPatch"))
                .filter(line -> !line.contains("EventExecutorTemplate"))
                .filter(line -> HostRun.hasRealPacks() || !line.contains("Tag"))
                .toList();
        assertAll(
                () -> assertEquals(0, run.exitCode(), run::toString),
                () -> assertEquals(List.of(), unexpected),
                () -> assertEquals(List.of(), run.results("unimplemented").stream()
                        .filter(line -> !line.startsWith("org/bukkit/plugin/java/JavaPlugin")).toList()),
                () -> assertTrue(Integer.parseInt(run.results("implemented").getFirst()) > 900),
                () -> assertEquals(List.of(), run.results("unconstructible")),
                () -> assertTrue(Integer.parseInt(run.results("constructible").getFirst()) > 250));
    }

    @ParameterizedTest
    @MethodSource("versions")
    void racingThreadsDoNotDeadlockAfterWarmUp(String version) throws IOException {
        Path roots = Files.write(folder.resolve("roots.txt"), ServerRoots.of(HostRun.apiJar(version)));
        for (int seed = 0; seed < Integer.getInteger("gopher.test.starts"); seed++) {
            HostRun run = HostRun.start(version, folder.resolve("run" + seed), "race", roots.toString(), "" + seed);
            assertAll(
                    () -> assertEquals(0, run.exitCode(), run::toString),
                    () -> assertEquals(List.of("0"), run.results("stuck"), run::toString),
                    () -> assertEquals(List.of("found"), run.results("service"), run::toString));
        }
    }

    @ParameterizedTest
    @MethodSource("versions")
    void pluginsOfBothKindsLiveThroughAllStages(String version) throws IOException {
        install("plain", "paper");
        HostRun run = HostRun.start(version, folder, "plugins", script(
                "plain a b",
                "join Alice",
                "as Alice /plain x",
                "as Alice secret",
                "as Alice tree creative 1 ~2 3 4",
                "as Alice branch survival ^ ^ ^1 5",
                "as Alice tree survival 1 2 3 9",
                "as Alice basic a b ",
                "complete Alice tree s",
                "complete Alice undecided x",
                "tree Alice",
                "nothing",
                "as Alice later",
                "as Alice fresh",
                "as Alice basic gone",
                "disable PaperPlugin",
                "as Alice basic again").toString());
        assertAll(
                () -> assertEquals(0, run.exitCode(), run::toString),
                () -> assertEquals(List.of("[PlainPlugin, PaperPlugin]"), run.results("loaded")),
                () -> assertEquals(List.of("PlainPlugin enabled", "PaperPlugin enabled"), run.results("plugin")),
                () -> assertEquals(List.of("0"), run.checks("worlds before load")),
                () -> assertEquals(List.of("3"), run.checks("config")),
                () -> assertEquals(List.of("org.bukkit.craftbukkit"), run.checks("package")),
                () -> assertEquals(List.of("PlainPlugin"), run.checks("provider")),
                () -> assertEquals(List.of("kept"), run.checks("resolved")),
                () -> assertEquals(List.of("[]"), run.checks("broken serializers")),
                () -> assertEquals(List.of("CraftCommandMap true"), run.checks("commandMap")),
                () -> assertEquals(List.of("PlainPlugin", "PaperPlugin"), run.checks("enabled")),
                () -> assertEquals(List.of("ServerLoadEvent STARTUP"), run.checks("event")),
                () -> assertEquals(List.of("PaperPlugin"), run.checks("bootstrap")),
                () -> assertEquals(List.of("made by the bootstrapper"), run.checks("origin")),
                () -> assertEquals(List.of("run"), run.checks("fresh")),
                () -> assertEquals(List.of("true true PlainPlugin false true"), run.checks("behind")),
                () -> assertEquals(List.of("PaperPlugin nothing"), run.checks("lent")),
                () -> assertEquals(List.of("true PaperPlugin false"), run.checks("owners")),
                () -> assertEquals(List.of("PaperPlugin false true true"), run.checks("twin")),
                () -> assertEquals(List.of("a class of PlainPlugin"), run.checks("joined")),
                () -> assertEquals(List.of("rejected"), run.checks("getCommand")),
                () -> assertEquals(List.of("plain [a, b] ticked true", "plain [x] ticked true"), run.checks("command")),
                () -> assertEquals(List.of("CREATIVE 66 4", "SURVIVAL 64 5"), run.checks("arguments")),
                () -> assertEquals(List.of("[a, b, ]"), run.checks("basic")),
                () -> assertEquals(List.of("[spectator, survival]", "[]"), run.results("complete")),
                () -> assertEquals(List.of("true", "false"), run.results("command")),
                () -> assertEquals(List.of("true"), run.checks("stopping")),
                () -> assertEquals(List.of("0"), run.results("threads")),
                () -> assertTrue(run.logged("Nobody sees the command fragile")),
                () -> assertEquals("false", run.results("as").get(1), "whether a player finds a command that is not for him"),
                () -> assertTrue(run.logged("Could not pass event PlayerJoinEvent to PlainPlugin v1.0")),
                () -> assertEquals(List.of("refused"), run.checks("biomes")),
                () -> assertTrue(run.logged("Lorg/bukkit/generator/BiomeProvider; [PlainPlugin at plain.PlainPlugin] -> throws")));
        checkTree(run.results("node"));
    }

    /** Some plugins still describe themselves as Paper 1.19 wanted it. */
    @Test
    void theFirstFormOfTheDescriptorIsUnderstood() throws IOException {
        install("plain");
        try (JarFile paper = new JarFile(PLUGINS.resolve("paper.jar").toFile());
                JarOutputStream jar = new JarOutputStream(Files.newOutputStream(folder.resolve("plugins/former.jar")))) {
            for (JarEntry entry : paper.stream().filter(entry -> entry.getName().endsWith(".class")).toList()) {
                jar.putNextEntry(new ZipEntry(entry.getName()));
                paper.getInputStream(entry).transferTo(jar);
            }
            jar.putNextEntry(new ZipEntry("paper-plugin.yml"));
            jar.write("""
                    name: PaperPlugin
                    version: 1
                    main: paper.PaperPlugin
                    bootstrapper: paper.Bootstrap
                    api-version: "1.19"
                    dependencies:
                      - name: PlainPlugin
                        required: true
                    load-after:
                      - name: PlainPlugin
                    """.getBytes(StandardCharsets.UTF_8));
        }
        HostRun run = HostRun.start(versions().getFirst(), folder, "plugins", script().toString());
        assertAll(
                () -> assertEquals(0, run.exitCode(), run::toString),
                () -> assertEquals(List.of("[PlainPlugin, PaperPlugin]"), run.results("loaded"), run::toString),
                () -> assertEquals(List.of("a class of PlainPlugin"), run.checks("joined"), run::toString));
    }

    private static void checkTree(List<String> nodes) {
        assertAll(
                () -> assertTrue(nodes.getFirst().contains("kind=0")),
                () -> assertTrue(nodes.stream().anyMatch(node -> node.contains("name=plainplugin:plain,"))),
                () -> assertTrue(nodes.stream().anyMatch(node ->
                        node.contains("name=count") && node.contains("minimum=1.0, maximum=5.0"))),
                () -> assertFalse(nodes.stream().anyMatch(node -> node.contains("name=secret") || node.contains("name=fragile"))),
                () -> assertFalse(nodes.stream().anyMatch(node -> node.contains("gopher:callback"))));
    }

    @ParameterizedTest
    @MethodSource("versions")
    void pluginsFromMinecraft112AndMinecraft116FindWhatTheyWereCompiledAgainst(String version) throws IOException {
        install("old", "middle");
        HostRun run = HostRun.start(version, folder, "plugins", script("join Alice", "old", "as Alice middle").toString());
        assertAll(
                () -> assertEquals(0, run.exitCode(), run::toString),
                // sizes of stacks and damage come from the pack
                () -> assertEquals(List.of(HostRun.hasRealPacks() ? "49/49" : "47/49"), run.checks("old"), run::toString),
                () -> assertEquals(List.of("13/13"), run.checks("middle"), run::toString),
                () -> assertEquals(List.of("3/3"), run.checks("entities"), run::toString),
                () -> assertEquals(HostRun.hasRealPacks() ? List.of("12/12") : run.checks("blocks"), run.checks("blocks"),
                        run::toString));
    }

    @ParameterizedTest
    @MethodSource("versions")
    void commandsOfCoreAliasesAndCallbacksShareOneMap(String version) throws IOException {
        install("plain");
        Files.writeString(folder.resolve("commands.yml"), "aliases:\n  hello:\n  - plain $1- again\n");
        Files.writeString(folder.resolve("permissions.yml"),
                "server.extra:\n  default: true\n  children:\n    plain.secret: true\n");
        HostRun run = HostRun.start(version, folder, "plugins", script(
                "join Alice",
                "as Alice hello world",
                "as Alice secret",
                "core seed",
                "core plain",
                "as Alice seed 5",
                "as Alice minecraft:plain 6",
                "as Alice plain 7",
                "as Alice //wand 8",
                "dispatch Alice /wand 9",
                "dispatch Alice /plain 10",
                "click Alice",
                "plugins",
                "help plain",
                "help seed").toString());
        assertAll(
                () -> assertEquals(0, run.exitCode(), run::toString),
                () -> assertEquals(List.of("plain [world, again] ticked true", "secret [] ticked true",
                        "plain [7] ticked true", "/wand [8] ticked true", "/wand [9] ticked true",
                        "plain [10] ticked true"), run.checks("command"), run::toString),
                () -> assertEquals(List.of("Alice seed 5", "Alice plain 6"), run.results("core")),
                () -> assertEquals(List.of("true"), run.results("clicked")),
                () -> assertEquals(List.of("true", "true", "true"), run.results("command")),
                () -> assertTrue(run.logged("PlainPlugin"), run::toString),
                () -> assertTrue(run.logged("Answers with its arguments"), run::toString),
                () -> assertTrue(run.logged("A command of the core"), run::toString));
    }

    /** Frameworks for commands tell clients in an event what words their commands take. */
    @ParameterizedTest
    @MethodSource("versions")
    void pluginsOfferTreesForTheirCommands(String version) throws IOException {
        install("plain", "eye");
        HostRun run = HostRun.start(version, folder, "plugins", script("join Alice", "tree Alice", "as Alice eye lift").toString());
        List<String> nodes = run.results("node");
        assertAll(
                () -> assertEquals(0, run.exitCode(), run::toString),
                () -> assertTrue(nodes.stream().anyMatch(node -> node.contains("name=eye,")), run::toString),
                () -> assertTrue(nodes.stream().anyMatch(node -> node.contains("name=lift,")), run::toString),
                () -> assertTrue(nodes.stream().anyMatch(node ->
                        node.contains("name=times,") && node.contains("minimum=1.0, maximum=5.0")), run::toString),
                () -> assertTrue(nodes.stream().anyMatch(node -> node.contains("name=plain,")), run::toString),
                () -> assertFalse(nodes.stream().anyMatch(node -> node.contains("name=secret,") || node.contains("eyeplugin:eye")),
                        run::toString),
                () -> assertFalse(run.logged("could not run the command"), run::toString));
    }

    @ParameterizedTest
    @MethodSource("versions")
    void pluginsChangeWhatClientsSeeOfCommands(String version) throws IOException {
        install("usher");
        HostRun run = HostRun.start(version, folder, "plugins", script("core trigger", "core me", "join Guest", "tree Guest",
                "as Guest hall keys 3", "join Knot", "tree Knot", "join Late", "tree Late", "join Never", "tree Never").toString());
        List<String> usual = List.of("usher:bell args", "bell args", "usher:again args", "again args");
        List<String> core = List.of("minecraft:trigger args", "trigger args", "minecraft:me args", "me args");
        assertAll(
                () -> assertEquals(0, run.exitCode(), run::toString),
                () -> assertEquals(List.of("async true, before false, beside true, hall [open, keys, back]",
                        "async false, before true, beside false, hall [open, back]"), run.checks("Guest"), run::toString),
                () -> assertEquals(List.of("keys 3"), run.checks("hall"), "what is hidden works as before"),
                () -> assertTrue(run.logged("have made of the commands of Knot"), run::toString),
                () -> assertEquals(Stream.of(
                        List.of("/", "usher:again args", "again args", "hall*128 open", "hall*128 back ->0", "usher:hall*128 open",
                                "usher:hall*128 keys count", "usher:hall*128 back ->0", "trigger*192 party", "minecraft:me args", "map*128 north0",
                                "map*128 south", "me*128 tea", "usher:bell*64", "bell*64", "minecraft:trigger*64"),
                        List.of("/"), usual, hall(""), core,
                        List.of("/"), usual, hall("*128"), core, List.of("patience*128"),
                        List.of("/"), usual, hall(""), core).flatMap(List::stream).toList(),
                        shown(run.results("node")), run::toString),
                () -> assertFalse(run.logged("Could not pass event"), run::toString));
    }

    private static List<String> hall(String mark) {
        return Stream.of("hall", "usher:hall").flatMap(label -> Stream.of("open", "keys count", "back ->0").map(way -> label + mark + ' ' + way)).toList();
    }

    /** Every way through the trees that has an end, with the mark of its first word, but for the commands of the API. Each tree begins with "/". */
    private static List<String> shown(List<String> nodes) {
        Pattern form = Pattern.compile("TreeNode\\[kind=(\\d), name=(.*), flags=(\\d+), children=\\[(.*)], redirect=(-?\\d+), parser=.*");
        List<String> ways = new ArrayList<>();
        int start = 0;
        for (int i = 1; i <= nodes.size(); i++) {
            if (i == nodes.size() || nodes.get(i).startsWith("TreeNode[kind=0")) {
                ways.add("/");
                walk(nodes.subList(start, i).stream().map(node -> {
                    Matcher parts = form.matcher(node);
                    assertTrue(parts.matches(), node);
                    return parts;
                }).toList(), 0, "", ways);
                start = i;
            }
        }
        ways.removeIf(way -> way.matches("(bukkit:)?(plugins|pl|version|ver|about|help|\\?) args"));
        return ways;
    }

    private static void walk(List<Matcher> nodes, int at, String way, List<String> ways) {
        Matcher node = nodes.get(at);
        if (node.group(4).isEmpty()) {
            ways.add(way + (node.group(5).equals("-1") ? "" : " ->" + node.group(5)));
            return;
        }
        for (String child : node.group(4).split(", ")) {
            Matcher next = nodes.get(Integer.parseInt(child));
            int mark = at == 0 ? Integer.parseInt(next.group(3)) & TreeNode.ON_TOP : 0;
            walk(nodes, Integer.parseInt(child), (way + ' ' + next.group(2)).strip() + (mark == 0 ? "" : "*" + mark), ways);
        }
    }

    /** Plugins that make commands while the server runs ask for a reload of the data to have them registered. */
    @ParameterizedTest
    @MethodSource("versions")
    void commandsComeAndGoWithAReloadOfTheData(String version) throws IOException {
        install("plain", "paper");
        HostRun run = HostRun.start(version, folder, "plugins", script(
                "join Alice",
                "core seed",
                "as Alice seed 1",
                "as Alice learn",
                "as Alice seed",
                "as Alice basic a",
                "as Alice learn",
                "as Alice seed 2",
                "as Alice basic b").toString());
        assertAll(
                () -> assertEquals(0, run.exitCode(), run::toString),
                () -> assertEquals(List.of("RELOAD"), run.checks("learned"), run::toString),
                () -> assertEquals(List.of("PLUGIN", "PLUGIN"), run.checks("reloaded"), run::toString),
                () -> assertEquals(List.of("[a]", "[b]"), run.checks("basic"), run::toString),
                () -> assertEquals(List.of("Alice seed 1", "Alice seed 2"), run.results("core"), run::toString));
    }

    /** SmartSpawner names WorldGuard in its paper-plugin.yml, but not WorldEdit, whose classes it needs to ask WorldGuard anything. */
    @Test
    void pluginsSeeWhatTheirDependenciesDependOn() throws IOException {
        install("plain", "paper", "patient");
        HostRun run = HostRun.start(versions().getFirst(), folder, "plugins", script().toString());
        assertAll(
                () -> assertEquals(0, run.exitCode(), run::toString),
                () -> assertEquals(List.of("patient.PatientPlugin"), run.checks("reached"), run::toString));
    }

    @Test
    void eventsReachTheirHandlersWithoutAllocating() throws IOException {
        install("plain");
        HostRun run = HostRun.start(versions().getFirst(), folder, "plugins", script("measure events").toString());
        assertAll(
                () -> assertEquals(0, run.exitCode(), run::toString),
                () -> assertEquals(List.of("true"), run.results("event.handled")),
                () -> assertEquals(List.of("0"), run.results("event.bytes")));
    }

    @Test
    void pluginThatRefusesToStopDoesNotKeepTheProcessAlive() throws IOException {
        install("rude", "plain");
        HostRun run = HostRun.start(versions().getFirst(), folder, "plugins", script().toString());
        assertAll(
                () -> assertEquals(0, run.exitCode(), run::toString),
                () -> assertEquals(List.of("1"), run.results("threads")),
                () -> assertTrue(run.results("late class").contains("true"), "its threads still find their classes"),
                () -> assertTrue(run.logged("RudePlugin did not stop its threads: rude worker"), run::toString),
                () -> assertEquals(List.of("true"), run.checks("stopping"), "other plugins are still disabled"));
    }

    @Test
    void pluginsThatCannotWorkAreNamedAndLeftOut() throws IOException {
        install("paper");
        pluginNamed("ProtocolLib", folder.resolve("plugins/protocollib.jar"));
        Files.writeString(folder.resolve("plugins/broken.jar"), "this is no archive");
        HostRun run = HostRun.start(versions().getFirst(), folder, "plugins", script().toString());
        assertAll(
                () -> assertEquals(0, run.exitCode(), run::toString),
                () -> assertEquals(List.of("[PaperPlugin]"), run.results("loaded")),
                () -> assertTrue(run.logged("ProtocolLib 5 is not loaded: it needs server internals, but"),
                        run::toString),
                () -> assertTrue(run.logged("Could not load plugin file broken.jar")),
                () -> assertTrue(run.logged("Could not load PaperPlugin v2.10: it needs the plugin PlainPlugin, "
                        + "which is not installed"), run::toString));
    }

    private static void pluginNamed(String name, Path file) throws IOException {
        try (JarOutputStream jar = new JarOutputStream(Files.newOutputStream(file))) {
            jar.putNextEntry(new ZipEntry("plugin.yml"));
            jar.write(("name: " + name + "\nversion: 5\nmain: none.Here\n").getBytes(StandardCharsets.UTF_8));
        }
    }

    @Test
    void pluginsThatCannotWorkAreRefusedLaterAsWell() throws IOException {
        Path late = folder.resolve("late.jar");
        pluginNamed("ProtocolLib", late);
        HostRun run = HostRun.start(versions().getFirst(), folder, "plugins", script("load " + late).toString());
        assertAll(
                () -> assertEquals(0, run.exitCode(), run::toString),
                () -> assertTrue(run.results("load").getFirst().startsWith("ProtocolLib 5 is not loaded: it needs server internals, but"),
                        run::toString));
    }

    /** Its class loader exists already when it turns out that the main class does not. */
    @Test
    void pluginThatFailedHalfwayOffersNoClasses() throws IOException {
        install("plain");
        String path = "rude/RudePlugin.class";
        try (JarFile rude = new JarFile(PLUGINS.resolve("rude.jar").toFile());
                JarOutputStream jar = new JarOutputStream(
                        Files.newOutputStream(folder.resolve("plugins/halfway.jar")))) {
            jar.putNextEntry(new ZipEntry("plugin.yml"));
            jar.write("name: Halfway\nversion: 1\nmain: rude.Nothing\n".getBytes(StandardCharsets.UTF_8));
            jar.putNextEntry(new ZipEntry(path));
            rude.getInputStream(rude.getEntry(path)).transferTo(jar);
        }
        HostRun run = HostRun.start(versions().getFirst(), folder, "plugins",
                script("sees PlainPlugin rude.RudePlugin").toString());
        assertAll(
                () -> assertEquals(0, run.exitCode(), run::toString),
                () -> assertTrue(run.logged("Could not load Halfway"), run::toString),
                () -> assertEquals(List.of("false"), run.results("sees"), run::toString));
    }

    @ParameterizedTest
    @MethodSource("versions")
    void pluginManagersUnloadAndLoadPlugins(String version) throws IOException {
        install("plain", "paper");
        HostRun run = HostRun.start(version, folder, "plugins", script(
                "join Alice",
                "unload PaperPlugin",
                "unload PlainPlugin",
                "load plugins/plain.jar",
                "as Alice plain x").toString());
        assertAll(
                () -> assertEquals(0, run.exitCode(), run::toString),
                () -> assertEquals(List.of("null 1", "null 0"), run.results("unloaded"), run::toString),
                () -> assertEquals(List.of("PlainPlugin"), run.results("load"), run::toString),
                () -> assertEquals(List.of("plain [x] ticked true"), run.checks("command"), run::toString));
    }

    @ParameterizedTest
    @MethodSource("versions")
    void luckPermsAcceptsALoginAndDecidesPermissions(String version) throws IOException {
        HostRun.installReal(folder, "luckperms");
        install("plain");
        HostRun run = HostRun.start(version, folder, "plugins", script(
                "join Alice",
                "as Alice secret",
                "lp user Alice permission set plain.secret true",
                "wait 200",
                "as Alice secret").toString());
        assertAll(
                () -> assertEquals(0, run.exitCode(), run::toString),
                () -> assertEquals(List.of("Alice accepted with "
                        + "me.lucko.luckperms.bukkit.inject.permissible.LuckPermsPermissible"), run.results("join")),
                () -> assertTrue(run.results("plugin").stream().allMatch(line -> line.endsWith(" enabled")),
                        run::toString),
                () -> assertEquals(List.of("secret [] ticked true"), run.checks("command")));
    }
}
