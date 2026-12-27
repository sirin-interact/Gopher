package gopher.boot.launch;

import java.io.IOException;
import java.lang.reflect.InvocationTargetException;
import java.net.URL;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.List;

/**
 * Entry point of the plugin host. Fetches missing libraries, creates the loader for the API and enters the host inside
 * it. With the argument "prepare" it stops after the first step.
 */
public final class Launcher {
    private static final String VERSION = "gopher.version";
    private static final String LIBRARIES = "gopher.libraries";
    private static final String DEFAULT_LIBRARIES = ".gopher/cache/libraries";
    private static final String PAPER_LIBRARIES = "libraries";
    private static final String HOST = "gopher.link.HostProcess";

    private Launcher() {}

    public static void main(String[] arguments) throws ReflectiveOperationException {
        List<URL> classpath = new ArrayList<>();
        classpath.add(Launcher.class.getProtectionDomain().getCodeSource().getLocation());
        try {
            String version = System.getProperty(VERSION);
            if (version == null) {
                throw new IOException("the property " + VERSION + " does not name a Minecraft version");
            }
            Libraries libraries = new Libraries(version, Path.of(System.getProperty(LIBRARIES, DEFAULT_LIBRARIES)));
            libraries.prepare(List.of(Path.of(PAPER_LIBRARIES)));
            classpath.addAll(libraries.urls());
        } catch (IOException e) {
            fail("The plugin host cannot start: " + e.getMessage(), e);
        }
        if (arguments.length > 0 && arguments[0].equals("prepare")) {
            return;
        }
        enter(new ApiLoader(classpath.toArray(URL[]::new), ClassLoader.getPlatformClassLoader()), HOST);
    }

    static void enter(ApiLoader loader, String mainClass) throws ReflectiveOperationException {
        // Some services of the API are looked up through the context loader.
        Thread.currentThread().setContextClassLoader(loader);
        try {
            loader.loadClass(mainClass).getMethod("main", ApiLoader.class).invoke(null, loader);
        } catch (InvocationTargetException e) {
            fail("The plugin host cannot start", e.getCause());
        }
    }

    private static void fail(String message, Throwable cause) {
        System.err.println(message);
        cause.printStackTrace();
        System.exit(1);
    }
}
