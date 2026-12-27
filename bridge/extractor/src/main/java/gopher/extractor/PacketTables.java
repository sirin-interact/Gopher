package gopher.extractor;

import static gopher.extractor.Reflect.asInt;
import static gopher.extractor.Reflect.call;
import static gopher.extractor.Reflect.game;
import static gopher.extractor.Reflect.get;
import static gopher.extractor.Reflect.getStatic;
import static gopher.extractor.Reflect.hasField;
import static gopher.extractor.Reflect.read;

import java.lang.reflect.Field;
import java.lang.reflect.Proxy;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.util.HexFormat;
import java.util.List;
import java.util.function.BiConsumer;

/** Packet ids and a fingerprint of everything whose byte layout needs code on our side. */
final class PacketTables {
    private static final List<String> PROTOCOLS = List.of("handshake.HandshakeProtocols", "status.StatusProtocols", "login.LoginProtocols",
        "configuration.ConfigurationProtocols", "game.GameProtocols");

    private final Game game;
    private final Pack pack;

    PacketTables(Game game, Pack pack) {
        this.game = game;
        this.pack = pack;
    }

    private record Protocol(String state, String direction, Object template, Object details) {
    }

    private static void forEachProtocol(BiConsumer<Protocol, Object> action) {
        for (String name : PROTOCOLS) {
            Class<?> holder = game("network.protocol." + name);
            for (String side : List.of("SERVERBOUND_TEMPLATE", "CLIENTBOUND_TEMPLATE")) {
                if (!hasField(holder, side)) {
                    continue;
                }
                Object template = getStatic(holder, side);
                Object details = call(template, "details");
                String state = (String) call(call(details, "id"), "id");
                String direction = (String) call(call(details, "flow"), "id");
                action.accept(new Protocol(state, direction, template, details), details);
            }
        }
    }

    void packets() {
        Class<?> visitor = game("network.ProtocolInfo$Details$PacketVisitor");
        Pack.Table t = pack.table("packet");
        forEachProtocol((protocol, details) -> call(details, "listPackets",
            Proxy.newProxyInstance(visitor.getClassLoader(), new Class<?>[]{visitor}, (proxy, method, arguments) -> {
                if (method.getName().equals("accept")) {
                    t.string("state", protocol.state)
                        .string("direction", protocol.direction)
                        .uint("id", asInt(arguments[1]))
                        .string("name", packetName(arguments[0]))
                        .end();
                }
                return null;
            })));
    }

    private static String packetName(Object packetType) {
        return Game.shortName(call(packetType, "id").toString());
    }

    void layouts() {
        LayoutReader reader = new LayoutReader(game, pack);
        forEachProtocol((protocol, details) -> {
            for (Object entry : packetEntries(protocol.template)) {
                String name = protocol.state + "/" + protocol.direction + "/" + packetName(get(entry, "type"));
                layout("packet", name, reader.describe(get(entry, "serializer")));
            }
        });
        Object components = game.registry("data_component_type");
        for (Object type : Game.values(components)) {
            layout("component", Game.name(components, type), reader.describe(call(type, "streamCodec")));
        }
        Object particles = game.registry("particle_type");
        for (Object type : Game.values(particles)) {
            layout("particle", Game.name(particles, type), reader.describe(call(type, "streamCodec")));
        }
        Class<?> serializers = game("network.syncher.EntityDataSerializers");
        for (Object serializer : EntityTables.serializerList()) {
            layout("serializer", ConstantNames.of(serializers, serializer), reader.describe(call(serializer, "codec")));
        }
        reader.numberedEnums().forEach((name, constants) -> pack.table("numbered_enum")
            .string("name", name)
            .uints("ids", constants.keySet())
            .strings("constants", constants.values())
            .end());
    }

    private static List<?> packetEntries(Object template) {
        for (Field field : template.getClass().getDeclaredFields()) {
            if (read(field, template) instanceof List<?> entries) {
                return entries;
            }
        }
        throw new Reflect.Missing("packet list of " + template.getClass().getName());
    }

    private void layout(String kind, String name, String text) {
        pack.table("layout").string("kind", kind).string("name", name).string("hash", fingerprint(text)).string("layout", text).end();
    }

    private static String fingerprint(String text) {
        try {
            byte[] digest = MessageDigest.getInstance("SHA-256").digest(text.getBytes(StandardCharsets.UTF_8));
            return HexFormat.of().formatHex(digest, 0, 8);
        } catch (NoSuchAlgorithmException e) {
            throw new IllegalStateException(e);
        }
    }
}
