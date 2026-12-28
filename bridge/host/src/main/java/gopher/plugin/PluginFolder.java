package gopher.plugin;

import java.io.IOException;
import java.io.InputStream;
import java.nio.file.Files;
import java.nio.file.Path;
import java.nio.file.StandardCopyOption;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.jar.JarEntry;
import java.util.jar.JarFile;
import java.util.logging.Level;
import java.util.logging.Logger;
import java.util.stream.Stream;
import org.bukkit.plugin.InvalidDescriptionException;
import org.bukkit.plugin.PluginDescriptionFile;
import org.yaml.snakeyaml.error.YAMLException;

/** Finds the plugin jars and reads their descriptors. */
final class PluginFolder {
    private static final String PAPER_DESCRIPTOR = "paper-plugin.yml";
    private static final String DESCRIPTOR = "plugin.yml";

    private final Path folder;
    private final List<Path> more;
    private final String updates;
    private final Logger logger;

    /** The other places are jars or folders with jars. The folder with updates is inside the first one, or has no name. */
    PluginFolder(Path folder, List<Path> more, String updates, Logger logger) {
        this.folder = folder;
        this.more = more;
        this.updates = updates;
        this.logger = logger;
    }

    List<PluginEntry> read() {
        List<PluginEntry> found = new ArrayList<>();
        List<Path> files = new ArrayList<>(jars(folder));
        more.forEach(place -> files.addAll(Files.isDirectory(place) ? jars(place) : List.of(place)));
        for (Path file : files) {
            try {
                found.add(read(file));
            } catch (IOException | InvalidDescriptionException e) {
                logger.log(Level.SEVERE, "Could not load plugin file " + file.getFileName(), e);
            }
        }
        return update(found);
    }

    /** A paper-plugin.yml wins when a jar has both descriptors. */
    static PluginEntry read(Path file) throws IOException, InvalidDescriptionException {
        try (JarFile jar = new JarFile(file.toFile())) {
            JarEntry paper = jar.getJarEntry(PAPER_DESCRIPTOR);
            JarEntry plain = jar.getJarEntry(DESCRIPTOR);
            if (paper == null && plain == null) {
                throw new InvalidDescriptionException("the jar has neither " + PAPER_DESCRIPTOR + " nor " + DESCRIPTOR);
            }
            try (InputStream in = jar.getInputStream(paper == null ? plain : paper)) {
                return new PluginEntry(file, paper == null ? new PluginDescriptionFile(in) : PaperPluginMeta.read(in));
            }
        } catch (YAMLException | SecurityException e) {
            throw new InvalidDescriptionException(e, "the descriptor is not valid YAML or was changed after signing");
        }
    }

    private List<Path> jars(Path directory) {
        if (!Files.isDirectory(directory)) {
            return List.of();
        }
        try (Stream<Path> files = Files.list(directory)) {
            return files.filter(file -> file.getFileName().toString().endsWith(".jar") && Files.isRegularFile(file))
                    .sorted().toList();
        } catch (IOException e) {
            logger.log(Level.SEVERE, "Could not list " + directory, e);
            return List.of();
        }
    }

    /** Moves newer jars from the update folder over the installed ones with the same file or plugin name. */
    private List<PluginEntry> update(List<PluginEntry> installed) {
        if (updates.isEmpty()) {
            return installed;
        }
        Map<String, PluginEntry> newer = new HashMap<>();
        for (Path file : jars(folder.resolve(updates))) {
            try {
                PluginEntry update = read(file);
                newer.put(update.name(), update);
            } catch (IOException | InvalidDescriptionException e) {
                logger.log(Level.WARNING, "Ignoring the update " + file.getFileName(), e);
            }
        }
        List<PluginEntry> result = new ArrayList<>();
        for (PluginEntry plugin : installed) {
            PluginEntry update = newer.get(plugin.name());
            result.add(update == null ? plugin : replace(plugin, update));
        }
        return result;
    }

    private PluginEntry replace(PluginEntry plugin, PluginEntry update) {
        try {
            Files.move(update.file, plugin.file, StandardCopyOption.REPLACE_EXISTING);
            logger.info("Updated " + plugin.name() + " from " + plugin.meta.getVersion() + " to "
                    + update.meta.getVersion());
            return new PluginEntry(plugin.file, update.meta);
        } catch (IOException e) {
            logger.log(Level.WARNING, "Could not update " + plugin.name(), e);
            return plugin;
        }
    }
}
