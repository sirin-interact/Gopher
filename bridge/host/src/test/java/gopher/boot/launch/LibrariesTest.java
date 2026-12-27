package gopher.boot.launch;

import static org.junit.jupiter.api.Assertions.assertArrayEquals;
import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;

import com.sun.net.httpserver.HttpServer;
import java.io.IOException;
import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.net.ServerSocket;
import java.net.Socket;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.security.MessageDigest;
import java.time.Duration;
import java.util.HexFormat;
import java.util.List;
import java.util.concurrent.CopyOnWriteArrayList;
import java.util.concurrent.atomic.AtomicInteger;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.Timeout;
import org.junit.jupiter.api.io.TempDir;

class LibrariesTest {
    private static final byte[] CONTENT = "the content of a jar".getBytes(StandardCharsets.UTF_8);
    private static final String PATH = "org/example/lib/1/lib-1.jar";

    private final AtomicInteger requests = new AtomicInteger();
    private HttpServer server;
    private byte[] served = CONTENT;

    @TempDir
    Path folder;

    @BeforeEach
    void start() throws IOException {
        server = HttpServer.create(new InetSocketAddress(InetAddress.getLoopbackAddress(), 0), 0);
        server.createContext("/", exchange -> {
            boolean flaky = requests.incrementAndGet() == 1;
            exchange.sendResponseHeaders(flaky ? 503 : 200, flaky ? -1 : served.length);
            if (!flaky) {
                exchange.getResponseBody().write(served);
            }
            exchange.close();
        });
        server.start();
    }

    @AfterEach
    void stop() {
        server.stop(0);
    }

    private Libraries libraries() throws Exception {
        return libraries(server.getAddress().getPort(), Duration.ofSeconds(30));
    }

    private Libraries libraries(int port, Duration patience) throws Exception {
        String hash = HexFormat.of().formatHex(MessageDigest.getInstance("SHA-256").digest(CONTENT));
        return new Libraries(List.of(Libraries.Library.parse(hash + " " + CONTENT.length + " " + PATH
                + " http://127.0.0.1:" + port + "/")), folder.resolve("cache"), patience);
    }

    /** The server sends the headers and the first byte of every file, and then nothing. */
    @Test
    @Timeout(value = 60, threadMode = Timeout.ThreadMode.SEPARATE_THREAD)
    void givesUpOnATransferThatStalls() throws Exception {
        List<Socket> connections = new CopyOnWriteArrayList<>();
        try (ServerSocket stalling = new ServerSocket(0, 0, InetAddress.getLoopbackAddress())) {
            Thread.ofPlatform().daemon().start(() -> {
                try {
                    while (true) {
                        Socket connection = stalling.accept();
                        connections.add(connection);
                        connection.getOutputStream().write(("HTTP/1.1 200 OK\r\nContent-Length: "
                                + CONTENT.length + "\r\n\r\nt").getBytes(StandardCharsets.US_ASCII));
                    }
                } catch (IOException closed) {
                    return;
                }
            });
            IOException failure = assertThrows(IOException.class,
                    () -> libraries(stalling.getLocalPort(), Duration.ofSeconds(1)).prepare(List.of()));
            assertTrue(failure.getMessage().contains("did not send the file"), failure::toString);
        }
        for (Socket connection : connections) {
            connection.close();
        }
    }

    private Path target() {
        return folder.resolve("cache").resolve(PATH);
    }

    @Test
    void downloadsOnceAndRetriesAfterAFailure() throws Exception {
        libraries().prepare(List.of());
        assertArrayEquals(CONTENT, Files.readAllBytes(target()));
        assertEquals(2, requests.get());
        libraries().prepare(List.of());
        assertEquals(2, requests.get());
        assertEquals(target().toUri().toURL(), libraries().urls().getFirst());
    }

    @Test
    void refusesAnAlteredFile() throws Exception {
        served = "another content of a jar".getBytes(StandardCharsets.UTF_8);
        IOException failure = assertThrows(IOException.class, () -> libraries().prepare(List.of()));
        assertTrue(failure.getMessage().contains("not the expected one"), failure::toString);
        assertFalse(Files.exists(target()));
        try (var left = Files.list(target().getParent())) {
            assertEquals(0, left.count());
        }
    }

    @Test
    void takesVerifiedFilesOfAnotherInstallation() throws Exception {
        Path good = folder.resolve("libraries").resolve(PATH);
        Path altered = folder.resolve("altered").resolve(PATH);
        Files.createDirectories(good.getParent());
        Files.createDirectories(altered.getParent());
        Files.write(good, CONTENT);
        Files.write(altered, "the_content_of_a_jar".getBytes(StandardCharsets.UTF_8));
        libraries().prepare(List.of(folder.resolve("altered"), folder.resolve("libraries")));
        assertArrayEquals(CONTENT, Files.readAllBytes(target()));
        assertEquals(0, requests.get());
    }

    @Test
    void namesAnUnsupportedVersion() {
        IOException failure = assertThrows(IOException.class, () -> new Libraries("1.8.8", folder));
        assertTrue(failure.getMessage().contains("1.8.8 is not supported"));
    }
}
