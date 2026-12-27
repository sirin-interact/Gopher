package gopher.scenario;

import gopher.boot.launch.ApiLoader;
import java.io.File;
import java.io.IOException;
import java.net.URL;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.List;

/** Starts a scenario in a process of its own, with the same loader as the real host. */
public final class ScenarioLauncher {
    private ScenarioLauncher() {}

    /** Arguments: class path of host and tests, a file with that of the API, then those of Scenario. */
    public static void main(String[] arguments) throws ReflectiveOperationException, IOException {
        List<String> entries = new ArrayList<>(List.of(arguments[0].split(File.pathSeparator)));
        entries.addAll(Files.readAllLines(Path.of(arguments[1])));
        List<URL> classpath = new ArrayList<>();
        for (String entry : entries) {
            classpath.add(new File(entry).toURI().toURL());
        }
        ApiLoader loader = new ApiLoader(classpath.toArray(URL[]::new), ClassLoader.getPlatformClassLoader());
        Thread.currentThread().setContextClassLoader(loader);
        String[] rest = List.of(arguments).subList(2, arguments.length).toArray(String[]::new);
        loader.loadClass("gopher.scenario.Scenario").getMethod("main", ApiLoader.class, String[].class)
                .invoke(null, loader, rest);
    }
}
