package gopher.conformance;

import java.io.PrintStream;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

/**
 * Replays the packets of a recorded connection through the codecs and the registry loader of the vanilla client.
 * The jars of the game are on the class path; nothing of it is needed to compile this program.
 */
public final class Main {
    /** When it is set, the answer to the end of a configuration has every item of the creative inventory. */
    private static final String MENU = "CONFORMANCE_MENU";

    private final Client client;
    private final Values values = new Values();
    private final Codecs codecs = new Codecs();
    private Chunks chunks;
    private Chat chat;

    private Main() {
        client = new Client();
    }

    /** Writes one line of JSON for every packet. */
    public static void main(String[] arguments) throws Exception {
        if (arguments.length != 2) {
            System.err.println("usage: gopher.conformance.Main <capture> <report>");
            System.exit(2);
        }
        PrintStream console = System.out;
        PrintStream errors = System.err;
        Class<?> version = Reflect.game("SharedConstants");
        Reflect.callStatic(version, "tryDetectVersion");
        Reflect.callStatic(Reflect.game("server.Bootstrap"), "bootStrap");
        System.setOut(console);
        System.setErr(errors);
        try (Capture capture = new Capture(Path.of(arguments[0]));
             PrintStream report = new PrintStream(Files.newOutputStream(Path.of(arguments[1])), false, StandardCharsets.UTF_8)) {
            int protocol = (Integer) Reflect.callStatic(version, "getProtocolVersion");
            if (capture.protocol != protocol) {
                System.err.println("the capture has protocol " + capture.protocol + ", the jars have " + protocol);
                System.exit(1);
            }
            Main main = new Main();
            for (Capture.Packet packet = capture.next(); packet != null; packet = capture.next()) {
                report.println(Json.write(main.check(packet)));
            }
            if (report.checkError()) {
                System.err.println("cannot write " + arguments[1]);
                System.exit(1);
            }
        }
        // The game leaves threads behind, so the process has to be ended explicitly.
        System.exit(0);
    }

    private Map<String, Object> check(Capture.Packet packet) {
        Map<String, Object> out = new LinkedHashMap<>();
        out.put("state", packet.state().name().toLowerCase());
        out.put("clientbound", packet.clientbound());
        try {
            Object decoded = codecs.decode(packet);
            out.put("packet", Codecs.packetName(decoded));
            out.put("value", values.plain(decoded));
            out.put("again", codecs.differs(packet, decoded));
            apply(packet, decoded, out);
        } catch (Exception | LinkageError | StackOverflowError e) {
            out.put("error", Client.explain(e));
        }
        return out;
    }

    /** Does what the client does with the packets that decide how later ones are read. */
    private void apply(Capture.Packet packet, Object decoded, Map<String, Object> out) throws Exception {
        String name = Codecs.packetName(decoded).replaceFirst("^minecraft:", "");
        if (packet.state() == Capture.State.CONFIGURATION && packet.clientbound()) {
            switch (name) {
                case "select_known_packs" -> client.offerPacks(decoded);
                case "registry_data" -> client.addRegistry(decoded);
                case "update_tags" -> client.addTags(decoded);
                case "finish_configuration" -> {
                    out.put("registries", client.load());
                    codecs.bindPlay(client.registries());
                    if (System.getenv(MENU) != null) {
                        out.put("menu", codecs.menu(client.registries()));
                    }
                    chunks = new Chunks(client.registries());
                }
                default -> {
                }
            }
        } else if (packet.state() == Capture.State.CONFIGURATION && name.equals("select_known_packs")) {
            List<String> answer = Client.packNames(decoded);
            if (!answer.equals(client.selected())) {
                throw new IllegalStateException("the answer was " + answer + ", a client says " + client.selected());
            }
        } else if (packet.state() == Capture.State.PLAY && packet.clientbound()) {
            switch (name) {
                case "login" -> {
                    chunks.enter(decoded);
                    chat = new Chat(decoded);
                }
                case "respawn" -> chunks.enter(decoded);
                case "player_info_update" -> chat.meet(decoded);
                case "player_info_remove" -> chat.forget(decoded);
                case "player_chat" -> out.put("chat", chat.hear(decoded));
                case "level_chunk_with_light" -> out.put("sections", chunks.read(decoded));
                default -> {
                }
            }
        }
    }
}
