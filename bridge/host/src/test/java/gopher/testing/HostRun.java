package gopher.testing;

import static org.junit.jupiter.api.Assumptions.assumeTrue;

import gopher.scenario.ScenarioLauncher;
import java.io.IOException;
import java.io.UncheckedIOException;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.List;
import java.util.concurrent.TimeUnit;
import java.util.stream.Stream;

/** One run of the plugin host in a process of its own. */
public final class HostRun {
    public static final Path BUILD = Path.of(System.getProperty("gopher.test.build"));
    private static final String PACKS = "GOPHER_PACKS";
    private static final String RESULT = "RESULT ";

    private final List<String> lines;
    private final int exitCode;

    private HostRun(List<String> lines, int exitCode) {
        this.lines = lines;
        this.exitCode = exitCode;
    }

    /** The API versions the build was asked to test. */
    public static List<String> versions() {
        return List.of(System.getProperty("gopher.test.versions").split(","));
    }

    /** Real packs contain data of Mojang, so they are used only where somebody has made them. */
    public static boolean hasRealPacks() {
        return System.getenv(PACKS) != null;
    }

    /** Copies plugins that are not part of this repository from the folder that GOPHER_PLUGINS names, or skips the test. */
    public static void installReal(Path folder, String... names) throws IOException {
        String jars = System.getenv("GOPHER_PLUGINS");
        assumeTrue(jars != null && hasRealPacks(), "needs GOPHER_PLUGINS and GOPHER_PACKS");
        Files.createDirectories(folder.resolve("plugins"));
        for (String name : names) {
            Files.copy(Path.of(jars, name + ".jar"), folder.resolve("plugins").resolve(name + ".jar"));
        }
    }

    private static Path classpath(String version) {
        return BUILD.resolve("classpaths").resolve(version + ".txt");
    }

    public static Path apiJar(String version) {
        try (Stream<String> entries = Files.lines(classpath(version))) {
            return entries.map(Path::of).filter(entry -> entry.getFileName().toString().startsWith("paper-api"))
                    .findFirst().orElseThrow();
        } catch (IOException e) {
            throw new UncheckedIOException(e);
        }
    }

    /** The version pack to boot from, made in this folder. */
    public static Path pack(String version, Path folder) throws IOException {
        Path file = folder.resolve("version.pack");
        if (!Files.exists(file)) {
            byte[] content = ApiPack.of(apiJar(version));
            if (hasRealPacks()) {
                Path packs = Path.of(System.getenv(PACKS));
                content = PackWriter.join(Files.readAllBytes(packs.resolve(version + ".gvp")),
                        Files.readAllBytes(packs.resolve(version + ".gvpd")));
            }
            Files.write(file, content);
        }
        return file;
    }

    public static HostRun start(String version, Path folder, String scenario, String... arguments) {
        String host = System.getProperty("gopher.test.host");
        List<String> command = new ArrayList<>(List.of(
                Path.of(System.getProperty("java.home"), "bin", "java").toString(),
                "-ea", "-Xmx512m", "-Dfile.encoding=UTF-8", "-Dstdout.encoding=UTF-8",
                "-cp", host, ScenarioLauncher.class.getName(), host, classpath(version).toString()));
        try {
            Files.createDirectories(folder.resolve("plugins"));
            command.addAll(List.of(pack(version, folder).toString(), folder.toString(), version, scenario));
            command.addAll(List.of(arguments));
            return run(command, folder);
        } catch (IOException e) {
            throw new UncheckedIOException(e);
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
            throw new IllegalStateException(e);
        }
    }

    private static HostRun run(List<String> command, Path folder) throws IOException, InterruptedException {
        Path log = folder.resolve("log.txt");
        Process process = new ProcessBuilder(command).directory(folder.toFile())
                .redirectErrorStream(true).redirectOutput(log.toFile()).start();
        try {
            if (!process.waitFor(5, TimeUnit.MINUTES)) {
                throw new IllegalStateException("the host does not end:\n" + Files.readString(log));
            }
        } finally {
            process.destroyForcibly();
        }
        return new HostRun(Files.readAllLines(log, StandardCharsets.UTF_8), process.exitValue());
    }

    public int exitCode() {
        return exitCode;
    }

    /** Values of all results with this name, in order. */
    public List<String> results(String name) {
        return texts(RESULT + name + "=");
    }

    /** What the test plugins reported under this name. */
    public List<String> checks(String name) {
        return texts("CHECK " + name + "=");
    }

    private List<String> texts(String marker) {
        List<String> found = new ArrayList<>();
        for (String line : lines) {
            int at = line.indexOf(marker);
            if (at >= 0) {
                found.add(line.substring(at + marker.length()));
            }
        }
        return found;
    }

    public boolean logged(String text) {
        return lines.stream().anyMatch(line -> line.contains(text));
    }

    /** The whole log, for the message of a failed assertion. */
    @Override
    public String toString() {
        return "exit code " + exitCode + "\n" + String.join("\n", lines);
    }
}
