package gopher.plugin;

import gopher.boot.HostSettings;
import java.io.File;
import java.io.IOException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;
import java.util.stream.Stream;

/** Where the plugins are. It needs no class of the API, so it can be asked before anything else. */
public final class PluginJars {
    private static final String FOLDER = "gopher.plugins";
    private static final String USUAL_FOLDER = "plugins";
    /** Names further jars and folders with jars, separated like a class path. */
    private static final String MORE = "gopher.plugins.more";

    private PluginJars() {}

    public static Path folder(Path serverFolder) {
        return serverFolder.resolve(System.getProperty(FOLDER, USUAL_FOLDER));
    }

    static List<Path> more(Path serverFolder) {
        return Arrays.stream(System.getProperty(MORE, "").split(File.pathSeparator))
                .filter(name -> !name.isEmpty()).map(serverFolder::resolve).toList();
    }

    static List<Path> in(Path directory) throws IOException {
        if (!Files.isDirectory(directory)) {
            return List.of();
        }
        try (Stream<Path> files = Files.list(directory)) {
            return files.filter(file -> file.getFileName().toString().endsWith(".jar") && Files.isRegularFile(file))
                    .sorted().toList();
        }
    }

    /** All that is installed, with updates that are not in place yet. */
    public static List<Path> all(Path serverFolder) throws IOException {
        Path folder = folder(serverFolder);
        List<Path> jars = new ArrayList<>(in(folder));
        if (!HostSettings.UPDATE_FOLDER.isEmpty()) {
            jars.addAll(in(folder.resolve(HostSettings.UPDATE_FOLDER)));
        }
        for (Path place : more(serverFolder)) {
            jars.addAll(Files.isDirectory(place) ? in(place) : List.of(place));
        }
        return jars;
    }
}
