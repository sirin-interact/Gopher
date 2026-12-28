package gopher.plugin;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;

import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.nio.file.FileSystem;
import java.nio.file.FileSystems;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.List;
import java.util.jar.JarOutputStream;
import java.util.logging.Logger;
import java.util.zip.ZipEntry;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.io.TempDir;

class PluginFolderTest {
    private static final Logger SILENT = Logger.getAnonymousLogger();

    static {
        SILENT.setUseParentHandlers(false);
    }

    @TempDir
    Path folder;

    private void jar(String file, String descriptor) throws IOException {
        Path path = folder.resolve(file);
        Files.createDirectories(path.getParent());
        try (JarOutputStream jar = new JarOutputStream(Files.newOutputStream(path))) {
            jar.putNextEntry(new ZipEntry("plugin.yml"));
            jar.write(descriptor.getBytes(StandardCharsets.UTF_8));
        }
    }

    private List<String> read() {
        return new PluginFolder(folder, List.of(), "update", SILENT).read().stream()
                .map(plugin -> plugin.file.getFileName() + " " + plugin.meta.getDisplayName()).toList();
    }

    @Test
    void badFilesDoNotKeepOthersFromLoading() throws IOException {
        jar("good.jar", "name: Good\nversion: 1\nmain: a.B");
        jar("nameless.jar", "version: 1\nmain: a.B");
        jar("unreadable.jar", "name: [Bad\nversion: 1\nmain: a.B");
        Files.writeString(folder.resolve("text.jar"), "no archive");
        Files.writeString(folder.resolve("notes.txt"), "no plugin");
        Files.createDirectories(folder.resolve("folder.jar"));
        assertEquals(List.of("good.jar Good v1"), read());
    }

    private void tool(String name, String... arguments) throws IOException, InterruptedException {
        List<String> command = new ArrayList<>(List.of(Path.of(System.getProperty("java.home"), "bin", name).toString()));
        command.addAll(List.of(arguments));
        Process process = new ProcessBuilder(command).directory(folder.toFile())
                .redirectErrorStream(true).redirectOutput(folder.resolve(name + ".txt").toFile()).start();
        assertEquals(0, process.waitFor(), () -> name + " failed");
    }

    @Test
    void anEditedSignedJarDoesNotKeepOthersFromLoading() throws IOException, InterruptedException {
        jar("good.jar", "name: Good\nversion: 1\nmain: a.B");
        jar("signed.jar", "name: Signed\nversion: 1\nmain: a.B");
        tool("keytool", "-genkeypair", "-keystore", "keys", "-storepass", "secret", "-alias", "me",
                "-dname", "CN=me", "-keyalg", "EC");
        tool("jarsigner", "-keystore", "keys", "-storepass", "secret", "signed.jar", "me");
        assertEquals(List.of("good.jar Good v1", "signed.jar Signed v1"), read());
        try (FileSystem jar = FileSystems.newFileSystem(folder.resolve("signed.jar"))) {
            Files.writeString(jar.getPath("plugin.yml"), "name: Signed\nversion: 2\nmain: a.B");
        }
        assertEquals(List.of("good.jar Good v1"), read());
    }

    @Test
    void updatesReplaceThePluginOfTheSameName() throws IOException {
        jar("old-name.jar", "name: Shop\nversion: 1\nmain: a.B");
        jar("other.jar", "name: Other\nversion: 1\nmain: a.B");
        jar("update/shop-2.jar", "name: Shop\nversion: 2\nmain: a.B");
        jar("update/unknown.jar", "name: Unknown\nversion: 2\nmain: a.B");
        assertEquals(List.of("old-name.jar Shop v2", "other.jar Other v1"), read());
        assertFalse(Files.exists(folder.resolve("update/shop-2.jar")));
        assertEquals(List.of("old-name.jar Shop v2", "other.jar Other v1"), read());
    }

    @Test
    void withoutAFolderForThemThereAreNoUpdates() throws IOException {
        jar("shop.jar", "name: Shop\nversion: 1\nmain: a.B");
        assertEquals(1, new PluginFolder(folder, List.of(), "", SILENT).read().size());
        assertEquals(List.of("shop.jar Shop v1"), read());
    }

    @Test
    void otherPlacesAreJarsOrFolders() throws IOException {
        jar("one.jar", "name: One\nversion: 1\nmain: a.B");
        jar("more/two.jar", "name: Two\nversion: 1\nmain: a.B");
        jar("elsewhere/three.jar", "name: Three\nversion: 1\nmain: a.B");
        jar("elsewhere/four.jar", "name: Four\nversion: 1\nmain: a.B");
        List<Path> more = List.of(folder.resolve("more"), folder.resolve("elsewhere/three.jar"), folder.resolve("absent"));
        assertEquals(List.of("One", "Two", "Three"),
                new PluginFolder(folder, more, "", SILENT).read().stream().map(PluginEntry::name).toList());
    }

    @Test
    void aMissingFolderIsAnEmptyOne() {
        assertEquals(0, new PluginFolder(folder.resolve("absent"), List.of(), "update", SILENT).read().size());
    }
}
