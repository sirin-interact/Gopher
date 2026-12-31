package gopher.nms;

import static gopher.nms.Official.allocate;
import static gopher.nms.Official.callStatic;
import static gopher.nms.Official.constant;
import static gopher.nms.Official.type;

import io.netty.buffer.ByteBuf;
import io.netty.channel.ChannelFutureListener;
import java.lang.invoke.MethodHandle;
import java.lang.reflect.Proxy;
import java.util.function.Function;

/** The phases of a connection and how the official code reads and writes their packets. */
final class Protocols {
    /** What packets of one phase look like. The listener is never asked to handle one. */
    record Phase(String name, Object serverbound, Object clientbound, Class<?> listener,
            Object serverboundCodec, Object clientboundCodec) {
        // Bound ProtocolInfo instances are stable for this registry. Packet objects
        // and buffers, on the other hand, belong to a single trip through plugins.
        Phase(String name, Object serverbound, Object clientbound, Class<?> listener) {
            this(name, serverbound, clientbound, listener, codec(serverbound), codec(clientbound));
        }

        private static Object codec(Object info) {
            try {
                return info == null ? null : CODEC.invokeExact(info);
            } catch (Throwable e) {
                throw Official.rethrow(e);
            }
        }

        Object decode(ByteBuf packet) throws Throwable {
            return DECODE.invokeExact(clientboundCodec, (Object) packet);
        }

        void encode(ByteBuf to, Object packet) throws Throwable {
            ENCODE.invokeExact(serverboundCodec, (Object) to, packet);
        }

        Object newListener() {
            return allocate(listener);
        }
    }

    private static final Class<?> PACKET = type("network.protocol.Packet");
    private static final Class<?> CONNECTION = type("network.Connection");
    private static final MethodHandle CODEC = Official.handle(type("network.ProtocolInfo"), "codec");
    private static final MethodHandle DECODE =
            Official.handle(type("network.codec.StreamDecoder"), "decode", Object.class);
    private static final MethodHandle ENCODE =
            Official.handle(type("network.codec.StreamEncoder"), "encode", Object.class, Object.class);
    private static final MethodHandle SEND =
            Official.handle(CONNECTION, "send", PACKET, ChannelFutureListener.class, boolean.class);
    private static final MethodHandle TERMINAL = Official.handle(PACKET, "isTerminal");

    final Phase handshake;
    final Phase status;
    final Phase login;
    final Phase configuration;
    final Phase play;

    Protocols(Object access) {
        handshake = new Phase("handshake", constant(protocol("handshake.Handshake"), "SERVERBOUND"), null,
                type("server.network.ServerHandshakePacketListenerImpl"));
        status = phase("status", "status.Status", "server.network.ServerStatusPacketListenerImpl");
        login = phase("login", "login.Login", "server.network.ServerLoginPacketListenerImpl");
        configuration = phase("configuration", "configuration.Configuration",
                "server.network.ServerConfigurationPacketListenerImpl");
        Class<?> game = protocol("game.Game");
        Function<?, ?> decorator =
                (Function<?, ?>) callStatic(type("network.RegistryFriendlyByteBuf"), "decorator", access);
        play = new Phase("play",
                Official.call(constant(game, "SERVERBOUND_TEMPLATE"), "bind", decorator, allowingAll()),
                Official.call(constant(game, "CLIENTBOUND_TEMPLATE"), "bind", decorator),
                type("server.network.ServerGamePacketListenerImpl"));
    }

    private static Class<?> protocol(String name) {
        return type("network.protocol." + name + "Protocols");
    }

    private static Phase phase(String name, String protocol, String listener) {
        Class<?> constants = protocol(protocol);
        return new Phase(name, constant(constants, "SERVERBOUND"), constant(constants, "CLIENTBOUND"), type(listener));
    }

    /** The core checks what a player may send, so here everything can be read. */
    private static Object allowingAll() {
        Class<?> context = type("network.protocol.game.GameProtocols$Context");
        return Proxy.newProxyInstance(context.getClassLoader(), new Class<?>[] {context}, (self, method, arguments) -> true);
    }

    static boolean isTerminal(Object packet) throws Throwable {
        return (boolean) TERMINAL.invoke(packet);
    }

    /** Sends like the official server, but leaves the flush to the caller. */
    static void send(Object connection, Object packet) throws Throwable {
        SEND.invoke(connection, packet, (ChannelFutureListener) null, false);
    }
}
