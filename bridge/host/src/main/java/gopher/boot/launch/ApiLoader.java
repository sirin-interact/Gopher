package gopher.boot.launch;

import java.io.ByteArrayInputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.UncheckedIOException;
import java.net.MalformedURLException;
import java.net.URI;
import java.net.URL;
import java.net.URLClassLoader;
import java.net.URLConnection;
import java.net.URLStreamHandler;
import java.nio.charset.StandardCharsets;
import java.security.CodeSigner;
import java.security.CodeSource;
import java.security.ProtectionDomain;
import java.util.Collections;
import java.util.Enumeration;
import java.util.List;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;
import java.util.function.Supplier;

/** Defines paper-api, its libraries, the bridge and all generated classes, so package-private API types are in reach. */
public final class ApiLoader extends URLClassLoader {
    private static final String SERVICES = "META-INF/services/";
    private static final String LAUNCH_PACKAGE = ApiLoader.class.getPackageName() + ".";

    static {
        registerAsParallelCapable();
    }

    /** Changes class files before they are defined. */
    public interface Adapter {
        boolean concerns(String className);

        byte[] adapt(String className, byte[] classFile);
    }

    private volatile Adapter adapter;
    private final Map<String, Supplier<byte[]>> generators = new ConcurrentHashMap<>();
    private final Map<String, byte[]> generated = new ConcurrentHashMap<>();
    private final Map<String, String> services = new ConcurrentHashMap<>();
    private final ProtectionDomain generatedDomain =
            new ProtectionDomain(new CodeSource(null, (CodeSigner[]) null), null, this, null);

    public ApiLoader(URL[] classpath, ClassLoader parent) {
        super("gopher-api", classpath, parent);
    }

    /** The class is generated on first use. The generator must be a pure function: it may run twice. */
    public void generate(String className, Supplier<byte[]> generator) {
        generators.put(className, generator);
    }

    /** Adds jars behind the others. The adapter sees all classes that are defined from now on. */
    public void extend(List<URL> jars, Adapter adapter) {
        this.adapter = adapter;
        generated.keySet().removeIf(adapter::concerns);
        jars.forEach(this::addURL);
    }

    public boolean generates(String className) {
        return generators.containsKey(className);
    }

    public void service(String serviceName, String implementationName) {
        services.put(serviceName, implementationName);
    }

    /** Class file bytes of any visible class, or null. Never loads the class. */
    public byte[] classFile(String className) {
        Supplier<byte[]> generator = generators.get(className);
        if (generator != null) {
            return generatedBytes(className, generator);
        }
        try (InputStream in = getResourceAsStream(className.replace('.', '/') + ".class")) {
            return in == null ? null : adapted(className, in.readAllBytes());
        } catch (IOException e) {
            throw new UncheckedIOException("reading class " + className, e);
        }
    }

    private byte[] adapted(String className, byte[] classFile) {
        Adapter current = adapter;
        return current == null || !current.concerns(className) ? classFile : current.adapt(className, classFile);
    }

    // No lock here: a generator may ask for other generated classes, and class loading holds locks of its own.
    private byte[] generatedBytes(String className, Supplier<byte[]> generator) {
        byte[] bytes = generated.get(className);
        if (bytes == null) {
            byte[] fresh = adapted(className, generator.get());
            byte[] earlier = generated.putIfAbsent(className, fresh);
            bytes = earlier == null ? fresh : earlier;
        }
        return bytes;
    }

    @Override
    protected Class<?> findClass(String name) throws ClassNotFoundException {
        if (name.startsWith(LAUNCH_PACKAGE)) {
            return ApiLoader.class.getClassLoader().loadClass(name);
        }
        Supplier<byte[]> generator = generators.get(name);
        Adapter current = adapter;
        if (generator == null && (current == null || !current.concerns(name))) {
            return super.findClass(name);
        }
        byte[] bytes = classFile(name);
        if (bytes == null) {
            throw new ClassNotFoundException(name);
        }
        return defineClass(name, bytes, 0, bytes.length, generatedDomain);
    }

    @Override
    public URL findResource(String name) {
        URL url = serviceFile(name);
        return url == null ? super.findResource(name) : url;
    }

    @Override
    public Enumeration<URL> findResources(String name) throws IOException {
        URL url = serviceFile(name);
        return url == null ? super.findResources(name) : Collections.enumeration(List.of(url));
    }

    private URL serviceFile(String resource) {
        if (!resource.startsWith(SERVICES)) {
            return null;
        }
        String implementation = services.get(resource.substring(SERVICES.length()));
        if (implementation == null) {
            return null;
        }
        byte[] content = implementation.getBytes(StandardCharsets.UTF_8);
        try {
            return URL.of(URI.create("gopher-service:///" + resource), new MemoryHandler(content));
        } catch (MalformedURLException e) {
            throw new IllegalStateException("service file " + resource, e);
        }
    }

    private static final class MemoryHandler extends URLStreamHandler {
        private final byte[] content;

        MemoryHandler(byte[] content) {
            this.content = content;
        }

        @Override
        protected URLConnection openConnection(URL url) {
            return new URLConnection(url) {
                @Override
                public void connect() {
                    connected = true;
                }

                @Override
                public InputStream getInputStream() {
                    return new ByteArrayInputStream(content);
                }
            };
        }
    }
}
