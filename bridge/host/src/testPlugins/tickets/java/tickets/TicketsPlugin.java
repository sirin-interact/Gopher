package tickets;

import io.netty.buffer.ByteBuf;
import io.netty.channel.Channel;
import io.netty.channel.ChannelHandlerContext;
import io.netty.channel.ChannelOutboundHandlerAdapter;
import io.netty.channel.ChannelPromise;
import java.lang.reflect.Field;
import java.nio.charset.StandardCharsets;
import org.bukkit.Bukkit;
import org.bukkit.command.Command;
import org.bukkit.command.CommandSender;
import org.bukkit.entity.Player;
import org.bukkit.plugin.java.JavaPlugin;

/** Attach to one live channel after login. Keep Snoop unchanged for comparisons between releases. */
public final class TicketsPlugin extends JavaPlugin {
    private static final String INTERNALS = "net/minecraft/";

    @Override
    public boolean onCommand(CommandSender sender, Command command, String label, String[] arguments) {
        Player player = arguments.length == 1 ? Bukkit.getPlayerExact(arguments[0]) : null;
        if (player == null) {
            return false;
        }
        try {
            Object handle = player.getClass().getMethod("getHandle").invoke(player);
            Channel channel = (Channel) field(field(field(handle, "connection"), "connection"), "channel");
            channel.eventLoop().execute(() -> {
                channel.pipeline().addBefore("encoder", "tickets", new Edit());
                getLogger().info("Frame check ready");
            });
            return true;
        } catch (ReflectiveOperationException e) {
            throw new IllegalStateException(e);
        }
    }

    private static Object field(Object target, String name) throws ReflectiveOperationException {
        for (Class<?> type = target.getClass(); type != null; type = type.getSuperclass()) {
            for (Field field : type.getDeclaredFields()) {
                if (field.getName().equals(name)) {
                    field.setAccessible(true);
                    return field.get(target);
                }
            }
        }
        throw new NoSuchFieldException(name);
    }

    private static final class Edit extends ChannelOutboundHandlerAdapter {
        private final byte[] prefix = "frame-check-".getBytes(StandardCharsets.UTF_8);
        private ByteBuf held;

        private int marker(ByteBuf bytes) {
            for (int i = bytes.readerIndex(); i < bytes.writerIndex() - prefix.length; i++) {
                int j = 0;
                while (j < prefix.length && bytes.getByte(i + j) == prefix[j]) {
                    j++;
                }
                if (j == prefix.length) {
                    return i + j;
                }
            }
            return -1;
        }

        @Override
        public void write(ChannelHandlerContext ctx, Object packet, ChannelPromise promise) throws Exception {
            if (packet instanceof ByteBuf bytes && bytes.readableBytes() > 256) {
                int at = marker(bytes);
                if (at >= 0) {
                    switch (bytes.getByte(at)) {
                        case 'M' -> bytes.setByte(at, 'X');
                        case 'S' -> bytes.slice(at, 1).setByte(0, 'Y');
                        case 'N' -> bytes.nioBuffer(at, 1).put(0, (byte) 'W');
                        case 'D' -> ctx.write(bytes.retainedDuplicate(), ctx.newPromise());
                        case 'C' -> {
                            bytes.release();
                            promise.trySuccess();
                            return;
                        }
                        case 'H' -> {
                            held = bytes;
                            promise.trySuccess();
                            return;
                        }
                        case 'Z' -> {
                            ctx.write(held, ctx.newPromise());
                            held = null;
                        }
                    }
                }
            }
            super.write(ctx, packet, promise);
        }

        @Override
        public void handlerRemoved(ChannelHandlerContext ctx) {
            if (held != null) {
                held.release();
            }
        }
    }
}
