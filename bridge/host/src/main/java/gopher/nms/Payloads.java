package gopher.nms;

import static gopher.nms.Official.create;
import static gopher.nms.Official.get;
import static gopher.nms.Official.set;
import static gopher.nms.Official.type;

import io.netty.buffer.ByteBuf;
import java.util.Map;

/**
 * Keeps the content of messages that the game does not know. The official classes read over it, but here every packet
 * goes on after plugins have seen it.
 */
public final class Payloads {
    private static final String CONTENT = "data";
    private static final int LONGEST_QUERY = 1 << 20;

    private Payloads() {}

    /** The constructor with which plugins make a message for a player. */
    public static void around(Object payload, Object id, byte[] content) {
        set(payload, "id", id);
        set(payload, CONTENT, content);
    }

    public static Object codec(Object id, int limit) {
        Stand.Reply decode = arguments -> holding(
                create(type("network.protocol.common.custom.DiscardedPayload"), id), (ByteBuf) arguments[0], limit);
        Stand.Reply encode = arguments -> {
            write(arguments[1], arguments[0]);
            return null;
        };
        return Stand.in(type("network.codec.StreamCodec"), Map.of("decode", decode, "encode", encode));
    }

    public static Object question(Object id, Object from) {
        return holding(create(type("network.protocol.login.custom.DiscardedQueryPayload"), id), (ByteBuf) from, LONGEST_QUERY);
    }

    /** Null when the client did not understand the question. The official class reads over this, too, but writes it. */
    public static Object answer(Object from) {
        ByteBuf rest = (ByteBuf) from;
        return rest.readBoolean()
                ? holding(create(type("network.protocol.login.custom.DiscardedQueryAnswerPayload")), rest, LONGEST_QUERY) : null;
    }

    private static Object holding(Object payload, ByteBuf from, int limit) {
        if (from.readableBytes() > limit) {
            throw new IllegalArgumentException("a message has " + from.readableBytes() + " bytes, allowed are " + limit);
        }
        byte[] content = new byte[from.readableBytes()];
        from.readBytes(content);
        set(payload, CONTENT, content);
        return payload;
    }

    /** Those that plugins make have no content. */
    public static void write(Object payload, Object to) {
        if (get(payload, CONTENT) instanceof byte[] content) {
            ((ByteBuf) to).writeBytes(content);
        }
    }
}
