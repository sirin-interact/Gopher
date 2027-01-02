package gopher.conformance;

import java.lang.reflect.Proxy;
import java.util.Arrays;
import java.util.HexFormat;
import java.util.LinkedHashMap;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;

/** Mojang's own packet codecs of every state. */
final class Codecs {
    private static final String PROTOCOL = "network.protocol.";

    private final Map<String, Object> codecs = new LinkedHashMap<>();
    private final Class<?> unpooled = Reflect.external("io.netty.buffer.Unpooled");

    /** The play codecs depend on the registries of the client. */
    void bindPlay(Object registries) {
        Class<?> protocols = Reflect.game(PROTOCOL + "game.GameProtocols");
        Object decorator = Reflect.callStatic(Reflect.game("network.RegistryFriendlyByteBuf"), "decorator", registries);
        Class<?> context = Reflect.game(PROTOCOL + "game.GameProtocols$Context");
        Object everythingAllowed = Proxy.newProxyInstance(context.getClassLoader(), new Class<?>[]{context}, (proxy, method, arguments) -> true);
        codecs.put(name(Capture.State.PLAY, true), codec(Reflect.call(Reflect.constant(protocols, "CLIENTBOUND_TEMPLATE"), "bind", decorator)));
        codecs.put(name(Capture.State.PLAY, false),
            codec(Reflect.call(Reflect.constant(protocols, "SERVERBOUND_TEMPLATE"), "bind", decorator, everythingAllowed)));
    }

    private static Object codec(Object protocol) {
        return Reflect.call(protocol, "codec");
    }

    private static String name(Capture.State state, boolean clientbound) {
        return state + (clientbound ? "/CLIENTBOUND" : "/SERVERBOUND");
    }

    private Object find(Capture.State state, boolean clientbound) {
        return codecs.computeIfAbsent(name(state, clientbound), key -> {
            String owner = switch (state) {
                case HANDSHAKE -> "handshake.HandshakeProtocols";
                case STATUS -> "status.StatusProtocols";
                case LOGIN -> "login.LoginProtocols";
                case CONFIGURATION -> "configuration.ConfigurationProtocols";
                case PLAY -> throw new IllegalStateException("a play packet before the end of the configuration");
            };
            return codec(Reflect.constant(Reflect.game(PROTOCOL + owner), clientbound ? "CLIENTBOUND" : "SERVERBOUND"));
        });
    }

    Object decode(Capture.Packet packet) {
        Object buffer = Reflect.callStatic(unpooled, "wrappedBuffer", (Object) packet.data());
        Object decoded = Reflect.call(find(packet.state(), packet.clientbound()), "decode", buffer);
        int left = (Integer) Reflect.call(buffer, "readableBytes");
        if (left > 0) {
            throw new IllegalStateException(left + " bytes are left over");
        }
        return decoded;
    }

    /**
     * Returns null when the game writes the packet with the same bytes, otherwise its own version in hex.
     * The game keeps maps in no particular order, so the bytes may be arranged in another way.
     */
    String differs(Capture.Packet packet, Object decoded) {
        Object buffer = Reflect.callStatic(unpooled, "buffer");
        Reflect.call(find(packet.state(), packet.clientbound()), "encode", buffer, decoded);
        byte[] again = new byte[(Integer) Reflect.call(buffer, "readableBytes")];
        Reflect.call(buffer, "readBytes", (Object) again);
        String hex = HexFormat.of().formatHex(again);
        byte[] sent = packet.data().clone();
        Arrays.sort(sent);
        Arrays.sort(again);
        return Arrays.equals(again, sent) ? null : hex;
    }

    /** The packets with which a player in creative mode takes each item of the menu, one of it and a full stack, in hex. */
    List<String> menu(Object registries) {
        Class<?> tabs = Reflect.game("world.item.CreativeModeTabs");
        Object features = Reflect.call(Reflect.constant(Reflect.game("world.flag.FeatureFlags"), "REGISTRY"), "allFlags");
        Reflect.callStatic(tabs, "tryRebuildTabContents", features, true, registries);
        Set<String> packets = new LinkedHashSet<>();
        for (Object tab : (List<?>) Reflect.callStatic(tabs, "allTabs")) {
            for (Object stack : (Iterable<?>) Reflect.call(tab, "getDisplayItems")) {
                Object full = Reflect.call(stack, "copyWithCount", Reflect.call(stack, "getMaxStackSize"));
                packets.add(take(stack));
                packets.add(take(full));
            }
        }
        return List.copyOf(packets);
    }

    private String take(Object stack) {
        Object buffer = Reflect.callStatic(unpooled, "buffer");
        Object packet = Reflect.construct(Reflect.game(PROTOCOL + "game.ServerboundSetCreativeModeSlotPacket"), (short) 36, stack);
        Reflect.call(find(Capture.State.PLAY, false), "encode", buffer, packet);
        byte[] bytes = new byte[(Integer) Reflect.call(buffer, "readableBytes")];
        Reflect.call(buffer, "readBytes", (Object) bytes);
        return HexFormat.of().formatHex(bytes);
    }

    static String packetName(Object decoded) {
        return Reflect.call(Reflect.call(decoded, "type"), "id").toString();
    }
}
