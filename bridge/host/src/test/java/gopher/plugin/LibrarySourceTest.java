package gopher.plugin;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTimeoutPreemptively;
import static org.junit.jupiter.api.Assertions.assertTrue;

import com.sun.net.httpserver.HttpServer;
import io.papermc.paper.plugin.loader.library.impl.MavenLibraryResolver;
import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.StringReader;
import java.lang.reflect.Field;
import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.net.SocketTimeoutException;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.time.Duration;
import java.util.ArrayList;
import java.util.HexFormat;
import java.util.List;
import java.util.concurrent.CopyOnWriteArrayList;
import java.util.logging.Handler;
import java.util.logging.LogRecord;
import java.util.logging.Logger;
import java.util.zip.ZipEntry;
import java.util.zip.ZipOutputStream;
import org.bukkit.plugin.PluginDescriptionFile;
import org.bukkit.plugin.java.LibraryLoader;
import org.eclipse.aether.DefaultRepositorySystemSession;
import org.eclipse.aether.RepositorySystem;
import org.eclipse.aether.artifact.DefaultArtifact;
import org.eclipse.aether.graph.Dependency;
import org.eclipse.aether.repository.LocalRepository;
import org.eclipse.aether.repository.RemoteRepository;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.io.TempDir;

class LibrarySourceTest {
    private static final Logger LOGGER = Logger.getLogger("LibrarySourceTest");
    private static final int REFUSED = 429;
    private static final int GONE = 404;
    private static final int FINE = 200;

    private final List<String> asked = new CopyOnWriteArrayList<>();
    private final List<String> said = new CopyOnWriteArrayList<>();
    private final Handler ear = new Handler() {
        @Override
        public void publish(LogRecord line) {
            said.add(line.getMessage());
        }

        @Override
        public void flush() {}

        @Override
        public void close() {}
    };
    private HttpServer server;
    private volatile int central = REFUSED;
    private volatile int mirror = FINE;

    @TempDir
    Path folder;

    @BeforeEach
    void start() throws IOException {
        server = HttpServer.create(new InetSocketAddress(InetAddress.getLoopbackAddress(), 0), 0);
        server.createContext("/", exchange -> {
            String path = exchange.getRequestURI().getPath();
            boolean first = path.startsWith("/central/");
            byte[] content = file(path.substring(path.lastIndexOf('/') + 1));
            int status = first ? central : mirror;
            if (status == FINE && content == null) {
                status = GONE;
            }
            asked.add(path);
            exchange.getResponseHeaders().add("Retry-After", "60");
            exchange.sendResponseHeaders(status, status == FINE ? content.length : -1);
            if (status == FINE) {
                exchange.getResponseBody().write(content);
            }
            exchange.close();
        });
        server.start();
        LOGGER.addHandler(ear);
    }

    @AfterEach
    void stop() {
        LOGGER.removeHandler(ear);
        server.stop(0);
    }

    /** The first library needs the second one. */
    private static byte[] file(String name) {
        if (name.endsWith(".sha1")) {
            byte[] content = file(name.substring(0, name.length() - ".sha1".length()));
            return content == null ? null : sum(content);
        }
        return switch (name) {
            case "first-1.pom" -> pom("first", "<dependencies><dependency><groupId>org.example</groupId><artifactId>second</artifactId>"
                    + "<version>1</version></dependency></dependencies>");
            case "second-1.pom" -> pom("second", "");
            case "third-1.pom" -> pom("third", "");
            case "first-1.jar", "second-1.jar", "third-1.jar" -> jar();
            default -> null;
        };
    }

    private static byte[] sum(byte[] content) {
        try {
            return HexFormat.of().formatHex(MessageDigest.getInstance("SHA-1").digest(content)).getBytes(StandardCharsets.UTF_8);
        } catch (NoSuchAlgorithmException e) {
            throw new IllegalStateException(e);
        }
    }

    private static byte[] pom(String name, String more) {
        return ("<project><modelVersion>4.0.0</modelVersion><groupId>org.example</groupId><artifactId>" + name
                + "</artifactId><version>1</version>" + more + "</project>").getBytes(StandardCharsets.UTF_8);
    }

    private static byte[] jar() {
        ByteArrayOutputStream bytes = new ByteArrayOutputStream();
        try (ZipOutputStream out = new ZipOutputStream(bytes)) {
            out.putNextEntry(new ZipEntry("a.txt"));
        } catch (IOException e) {
            throw new IllegalStateException(e);
        }
        return bytes.toByteArray();
    }

    private String url(String place) {
        return "http://127.0.0.1:" + server.getAddress().getPort() + "/" + place;
    }

    /** The two places have the same host here, so the second one gets another name for it. */
    private LibraryPlaces places() {
        return new LibraryPlaces(url("mirror").replace("127.0.0.1", "localhost") + " " + url("central"), folder.resolve("refused"));
    }

    private static Object get(Object of, String name) throws ReflectiveOperationException {
        Field field = of.getClass().getDeclaredField(name);
        field.setAccessible(true);
        return field.get(of);
    }

    /** The one of the API, with a folder of its own. */
    private MavenLibraryResolver resolver(String place, String... libraries) throws ReflectiveOperationException {
        MavenLibraryResolver resolver = new MavenLibraryResolver();
        for (String library : libraries) {
            resolver.addDependency(new Dependency(new DefaultArtifact("org.example:" + library + ":1"), null));
        }
        resolver.addRepository(new RemoteRepository.Builder("wanted", "default", url(place)).build());
        Object session = get(resolver, "session");
        Field files = session.getClass().getDeclaredField("localRepositoryManager");
        files.setAccessible(true);
        files.set(session, ((RepositorySystem) get(resolver, "repository")).newLocalRepositoryManager(
                (DefaultRepositorySystemSession) session, new LocalRepository(folder.resolve("libraries").toFile())));
        return resolver;
    }

    private static List<Path> fetch(LibrarySource source, MavenLibraryResolver resolver) throws Exception {
        return source.fetch(resolver, "Plugin", LOGGER, () -> {
            List<Path> found = new ArrayList<>();
            resolver.register(found::add);
            return found;
        });
    }

    private static LibrarySource source(LibraryPlaces places) {
        return new LibrarySource(places, 300, 10);
    }

    private long asks(String place) {
        return asked.stream().filter(path -> path.startsWith("/" + place + "/")).count();
    }

    @Test
    void asksThePlaceThatRefusesOnlyOnce() throws Exception {
        long begin = System.nanoTime();
        LibraryPlaces places = places();
        assertEquals(2, fetch(source(places), resolver("central", "first")).size());
        assertEquals(1, asks("central"), asked::toString);
        assertTrue(places.fetched);
        asked.clear();
        assertEquals(1, fetch(source(places()), resolver("central", "third")).size());
        assertEquals(0, asks("central"), asked::toString);
        assertTrue(System.nanoTime() - begin < 20_000_000_000L, "it has waited as long as the server wanted");
        assertTrue(Files.readString(folder.resolve("refused")).matches("127\\.0\\.0\\.1:\\d+ \\d+\n"));
    }

    @Test
    void goesOnForAWhileWhenNobodyHasAnything() throws Exception {
        mirror = 503;
        LibrarySource source = source(places());
        assertThrows(Exception.class, () -> fetch(source, resolver("central", "first")));
        assertTrue(asks("mirror") > 2, asked::toString);
        assertTrue(said.stream().anyMatch(line -> line.contains("The libraries of Plugin cannot be fetched at the moment")), said::toString);
        asked.clear();
        said.clear();
        assertThrows(Exception.class, () -> fetch(source, resolver("central", "third")));
        assertTrue(asked.size() <= 4, asked::toString);
        assertEquals(List.of(), said);
    }

    /** Each of them comes first in its turn, and names itself in what it says. */
    @Test
    void givesUpWhenBothAreBroken() {
        central = 503;
        mirror = 503;
        assertTimeoutPreemptively(Duration.ofMinutes(1), () ->
                assertThrows(Exception.class, () -> fetch(source(places()), resolver("central", "first"))));
        assertTrue(asks("central") > 1, asked::toString);
    }

    /** Whatever goes wrong, and however it is called. */
    @Test
    void givesUpWhenEveryTroubleIsNew() {
        int[] tries = {0};
        assertTimeoutPreemptively(Duration.ofMinutes(1), () -> assertThrows(RuntimeException.class, () ->
                source(places()).fetch(new Object(), "Plugin", LOGGER, () -> {
                    throw new RuntimeException("try " + ++tries[0], new SocketTimeoutException("Read timed out"));
                })));
    }

    @Test
    void doesNotWaitForWhatDoesNotExist() {
        assertThrows(Exception.class, () -> fetch(source(places()), resolver("central", "fourth")));
        assertEquals(List.of(), said);
    }

    @Test
    void comesBackWhenTheOtherPlaceIsBroken() throws Exception {
        LibraryPlaces places = places();
        fetch(source(places), resolver("central", "first"));
        central = FINE;
        mirror = 503;
        assertEquals(1, fetch(source(places), resolver("central", "third")).size());
    }

    @Test
    void leavesOtherPlacesAlone() throws Exception {
        MavenLibraryResolver resolver = resolver("mirror", "first");
        LibrarySource source = new LibrarySource(new LibraryPlaces(LibraryPlaces.TWINS, null), 300, 10);
        assertEquals(2, fetch(source, resolver).size());
        assertEquals(1, ((List<?>) get(resolver, "repositories")).size());
    }

    @Test
    void knowsTheLoaderOfTheApi() throws Exception {
        LibraryLoader loader = new LibraryLoader(LOGGER);
        PluginDescriptionFile plugin = new PluginDescriptionFile(new StringReader("name: A\nversion: 1\nmain: a.B\n"));
        LibrarySource source = new LibrarySource(new LibraryPlaces(LibraryPlaces.TWINS, null), 300, 10);
        assertEquals("A", source.fetch(loader, "A", LOGGER, plugin::getName));
        assertEquals(List.of(LibraryPlaces.TWINS.split(" ")), ((List<?>) get(loader, "repositories")).stream()
                .map(repository -> ((RemoteRepository) repository).getUrl()).toList());
    }

    /** Like the ones of the API, as far as the settings go. */
    private static final class Source {
        private final DefaultRepositorySystemSession session = new DefaultRepositorySystemSession();
        private int asked;

        String answer(int silent) throws Exception {
            if (++asked <= silent) {
                throw new RuntimeException("Error resolving libraries", new SocketTimeoutException("Read timed out"));
            }
            return "found";
        }
    }

    @Test
    void asksAgainWhenAConnectionGoesSilent() throws Exception {
        Source source = new Source();
        source.session.setReadOnly();
        assertEquals("found", source(places()).fetch(source, "Plugin", LOGGER, () -> source.answer(3)));
        assertEquals(4, source.asked);
        assertEquals(10_000, source.session.getConfigProperties().get(LibrarySource.LIMIT));
    }

    @Test
    void doesNotRepeatOtherFailures() {
        int[] tries = {0};
        assertThrows(IllegalStateException.class, () -> source(places()).fetch(new Object(), "Plugin", LOGGER, () -> {
            tries[0]++;
            throw new IllegalStateException("there is no such library");
        }));
        assertEquals(1, tries[0]);
        assertFalse(Files.exists(folder.resolve("refused")));
    }
}
