package gopher.link;

import gopher.boot.launch.ApiLoader;
import java.io.File;
import java.io.IOException;
import java.net.URL;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.List;

/** Starts the real host process with the fake worlds and players in it. */
public final class ProcessLauncher {
    private ProcessLauncher() {}

    /** Arguments: class path of host and tests, a file with that of the API. */
    public static void main(String[] arguments) throws ReflectiveOperationException, IOException {
        List<String> entries = new ArrayList<>(List.of(arguments[0].split(File.pathSeparator)));
        entries.addAll(Files.readAllLines(Path.of(arguments[1])));
        List<URL> classpath = new ArrayList<>();
        for (String entry : entries) {
            classpath.add(new File(entry).toURI().toURL());
        }
        ApiLoader loader = new ApiLoader(classpath.toArray(URL[]::new), ClassLoader.getPlatformClassLoader());
        loader.service("gopher.boot.HostModule", "gopher.value.ValueModule\ngopher.link.LiveFake");
        Thread.currentThread().setContextClassLoader(loader);
        loader.loadClass("gopher.link.HostProcess").getMethod("main", ApiLoader.class).invoke(null, loader);
    }
}
