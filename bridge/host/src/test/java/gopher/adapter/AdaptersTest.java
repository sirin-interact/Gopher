package gopher.adapter;

import static org.junit.jupiter.api.Assertions.assertEquals;

import java.io.IOException;
import java.net.URL;
import java.net.URLClassLoader;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.List;
import java.util.logging.Handler;
import java.util.logging.LogRecord;
import java.util.logging.Logger;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.io.TempDir;

class AdaptersTest {
    private static final String CHOICE = "worldedit.bukkit.adapter";
    private static final String PLACE = "com.sk89q.worldedit.bukkit.adapter.";

    @TempDir
    Path classes;

    /** What the server says about an editor that comes when this adapter is chosen already. */
    private List<String> saidAfter(String chosen) throws IOException {
        Path shape = classes.resolve(PLACE.replace('.', '/') + "BukkitImplAdapter.class");
        Files.createDirectories(shape.getParent());
        Files.write(shape, new byte[0]);
        List<String> said = new ArrayList<>();
        Logger logger = Logger.getAnonymousLogger();
        logger.setUseParentHandlers(false);
        logger.addHandler(new Handler() {
            @Override
            public void publish(LogRecord line) {
                said.add(line.getLevel() + " " + line.getMessage());
            }

            @Override
            public void flush() {}

            @Override
            public void close() {}
        });
        System.setProperty(CHOICE, chosen);
        try (URLClassLoader editor = new URLClassLoader(new URL[] {classes.toUri().toURL()}, null)) {
            Adapters.install(editor, logger);
        } finally {
            System.clearProperty(CHOICE);
        }
        return said;
    }

    @Test
    void anEditorThatIsLoadedAgainSaysWhatItLacks() throws IOException {
        assertEquals(List.of("WARNING A world editor was loaded before this one, perhaps the same. "
                + "This one cannot change blocks as it should until the server is restarted"), saidAfter(PLACE + "GopherAdapter"));
        assertEquals(List.of(), saidAfter("org.example.AdapterOfTheOwner"));
    }
}
