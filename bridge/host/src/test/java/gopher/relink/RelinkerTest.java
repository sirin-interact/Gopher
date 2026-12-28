package gopher.relink;

import static org.junit.jupiter.api.Assertions.assertDoesNotThrow;
import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertNotNull;
import static org.junit.jupiter.api.Assertions.assertNull;

import gopher.synth.ClassIndex;
import gopher.testing.HostRun;
import java.io.IOException;
import java.io.UncheckedIOException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.Arrays;
import java.util.LinkedHashMap;
import java.util.Map;
import java.util.Random;
import java.util.jar.JarEntry;
import java.util.jar.JarFile;
import java.util.jar.JarOutputStream;
import java.util.logging.Logger;
import java.util.zip.ZipEntry;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.io.TempDir;

class RelinkerTest {
    private static final Path OLD_PLUGIN = HostRun.BUILD.resolve("testPlugins/old.jar");
    private static final ClassIndex INDEX = new ClassIndex(RelinkerTest::classFile);
    private static final Logger QUIET = Logger.getAnonymousLogger();

    static {
        QUIET.setUseParentHandlers(false);
    }

    @TempDir
    Path folder;

    private static byte[] classFile(String name) {
        try (var in = RelinkerTest.class.getResourceAsStream('/' + name.replace('.', '/') + ".class")) {
            return in == null ? null : in.readAllBytes();
        } catch (IOException e) {
            throw new UncheckedIOException(e);
        }
    }

    private static Map<String, byte[]> classesOf(Path plugin) throws IOException {
        Map<String, byte[]> classes = new LinkedHashMap<>();
        try (JarFile jar = new JarFile(plugin.toFile())) {
            for (JarEntry entry : jar.stream().filter(entry -> entry.getName().endsWith(".class")).toList()) {
                classes.put(entry.getName(), jar.getInputStream(entry).readAllBytes());
            }
        }
        return classes;
    }

    /** Obfuscators leave broken classes behind. They are no reason to fail before anybody loads them. */
    @Test
    void damagedClassesDoNotStopTheScan() throws IOException {
        Map<String, byte[]> classes = classesOf(OLD_PLUGIN);
        Random random = new Random(1);
        for (int round = 0; round < 20; round++) {
            Path file = folder.resolve(round + ".jar");
            try (JarOutputStream jar = new JarOutputStream(Files.newOutputStream(file))) {
                for (Map.Entry<String, byte[]> entry : classes.entrySet()) {
                    jar.putNextEntry(new ZipEntry(entry.getKey()));
                    jar.write(damage(entry.getValue(), random));
                }
            }
            assertDoesNotThrow(() -> new Relinker(INDEX, file, true, QUIET));
        }
    }

    @Test
    void damagedClassesAreLeftForTheVirtualMachineToRefuse() throws IOException {
        Map<String, byte[]> classes = classesOf(OLD_PLUGIN);
        Relinker relinker = new Relinker(INDEX, OLD_PLUGIN, true, QUIET);
        Random random = new Random(1);
        for (int round = 0; round < 2000; round++) {
            classes.forEach((name, bytes) -> {
                byte[] damaged = damage(bytes, random);
                assertNotNull(assertDoesNotThrow(() -> relinker.process(name, damaged)));
            });
        }
    }

    @Test
    void parametersMayHaveBecomeMoreGeneral() {
        assertEquals("(I)Lorg/bukkit/map/MapView;",
                INDEX.methodAccepting("org/bukkit/Server", "getMap", "(S)").descriptor());
        assertNull(INDEX.methodAccepting("org/bukkit/Server", "getMap", "(Ljava/lang/String;)"));
    }

    private static byte[] damage(byte[] classFile, Random random) {
        byte[] damaged = classFile.clone();
        for (int i = random.nextInt(4); i >= 0; i--) {
            damaged[random.nextInt(damaged.length)] = (byte) random.nextInt(256);
        }
        return random.nextInt(8) == 0 ? Arrays.copyOf(damaged, random.nextInt(damaged.length)) : damaged;
    }
}
