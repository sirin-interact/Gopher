package gopher.extractor;

import static gopher.extractor.Reflect.asInt;
import static gopher.extractor.Reflect.call;
import static gopher.extractor.Reflect.callStatic;
import static gopher.extractor.Reflect.construct;
import static gopher.extractor.Reflect.external;

import java.lang.reflect.Constructor;
import java.util.Arrays;

/** Encodes values with the game's own stream codecs. */
final class Wire {
    private final Game game;
    private final Class<?> bufferType = Reflect.game("network.RegistryFriendlyByteBuf");

    Wire(Game game) {
        this.game = game;
    }

    byte[] encode(Object streamCodec, Object value) {
        Object buffer = newBuffer();
        Reflect.invoke(Reflect.methods(streamCodec.getClass(), "encode", 2, false).getLast(), streamCodec, buffer, value);
        byte[] out = new byte[asInt(call(buffer, "readableBytes"))];
        call(buffer, "readBytes", (Object) out);
        call(buffer, "release");
        return out;
    }

    /** The buffer takes registries in every constructor argument after the first; their number depends on the version. */
    private Object newBuffer() {
        Object memory = callStatic(external("io.netty.buffer.Unpooled"), "buffer");
        for (Constructor<?> c : bufferType.getDeclaredConstructors()) {
            Object[] arguments = new Object[c.getParameterCount()];
            Arrays.fill(arguments, game.access);
            arguments[0] = memory;
            try {
                return construct(bufferType, arguments);
            } catch (Reflect.Missing e) {
                continue;
            }
        }
        throw new Reflect.Missing("usable constructor of " + bufferType.getName());
    }
}
