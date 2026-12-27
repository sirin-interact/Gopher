package gopher.value.profile;

import static gopher.value.Check.holds;
import static gopher.value.Check.same;

import com.destroystokyo.paper.profile.PlayerProfile;
import com.destroystokyo.paper.profile.ProfileProperty;
import com.sun.net.httpserver.HttpServer;
import gopher.value.Values;
import java.io.IOException;
import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.net.URI;
import java.nio.charset.StandardCharsets;
import java.util.List;
import java.util.UUID;
import java.util.concurrent.CopyOnWriteArrayList;

/** Profiles are looked up over HTTP, here at a small server that answers like the public services. */
public final class LookupChecks {
    private static final String ID = "00000000000000010000000000000002";

    private LookupChecks() {}

    private static String answer(String path) {
        return switch (path) {
            case "/name/alice" -> "{\"id\":\"" + ID + "\",\"name\":\"Alice\"}";
            case "/name/odd" -> "{\"id\":\"12\",\"name\":\"Odd\"}";
            case "/id/" + ID -> "{\"id\":\"" + ID + "\",\"name\":\"Alice\",\"properties\":["
                    + "{\"name\":\"textures\",\"value\":\"e30=\",\"signature\":\"s\"},{\"name\":\"broken\"}]}";
            case "/name/noise" -> "<html>";
            default -> null;
        };
    }

    public static void profilesAreFoundAndKept() throws IOException {
        List<String> asked = new CopyOnWriteArrayList<>();
        HttpServer server = HttpServer.create(new InetSocketAddress(InetAddress.getLoopbackAddress(), 0), 0);
        server.createContext("/", exchange -> {
            String path = exchange.getRequestURI().getPath();
            asked.add(path);
            String answer = answer(path);
            byte[] body = answer == null ? new byte[0] : answer.getBytes(StandardCharsets.UTF_8);
            exchange.sendResponseHeaders(answer == null ? 404 : 200, body.length == 0 ? -1 : body.length);
            exchange.getResponseBody().write(body);
            exchange.close();
        });
        server.start();
        try {
            URI root = URI.create("http://127.0.0.1:" + server.getAddress().getPort() + "/");
            ProfileSource source = new MojangProfiles(
                    Values.current().host().logger(), root.resolve("name/"), root.resolve("id/"));
            PlayerProfile alice = source.find(null, "Alice");
            same(new UUID(1, 2), alice.getId());
            same("Alice", alice.getName());
            holds(alice.getProperties().size() == 1
                    && alice.getProperties().contains(new ProfileProperty("textures", "e30=", "s")), "properties");
            same(alice, source.find(new UUID(1, 2), null));
            same(null, source.find(null, "nobody"));
            same(null, source.find(null, "nobody"));
            same(List.of("/name/alice", "/id/" + ID, "/name/nobody"), asked);
            for (String name : List.of("odd", "noise", "not a name", "")) {
                same(null, source.find(null, name));
            }
        } finally {
            server.stop(0);
        }
    }
}
