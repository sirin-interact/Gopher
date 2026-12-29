package gopher.boot.log;

import java.io.DataInputStream;
import java.io.EOFException;
import java.io.IOException;
import java.io.InputStream;
import java.nio.ByteBuffer;
import java.nio.charset.StandardCharsets;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.LinkedBlockingQueue;
import java.util.concurrent.TimeUnit;

/**
 * Shows the lines that the core is about to log to the filters and appenders of plugins, on a thread of its own. The core holds
 * each of them back until it hears whether it may be written.
 */
public final class ServerLines {
    /** What the game itself logs under. Plugins look for its beginning. */
    private static final String SERVER = "net.minecraft.server.MinecraftServer";
    private static final LogOutput.Level[] LEVELS = {LogOutput.Level.INFO, LogOutput.Level.WARN, LogOutput.Level.ERROR};
    private static final long LAST_LINES_MILLIS = 1000;

    private static final LinkedBlockingQueue<ByteBuffer> WAITING = new LinkedBlockingQueue<>();
    private static final ByteBuffer END = ByteBuffer.allocate(0);
    private static final CountDownLatch ENDED = new CountDownLatch(1);

    private ServerLines() {}

    /** Reads until the core closes the stream. */
    public static void read(InputStream stream) throws IOException {
        DataInputStream in = new DataInputStream(stream);
        Thread reader = null;
        while (true) {
            byte[] line;
            try {
                line = in.readNBytes(in.readInt());
            } catch (EOFException e) {
                break;
            }
            if (reader == null) {
                reader = new Thread(ServerLines::run, "Server log");
                reader.setDaemon(true);
                reader.start();
            }
            WAITING.add(ByteBuffer.wrap(line));
        }
        if (reader != null) {
            WAITING.add(END);
        } else {
            ENDED.countDown();
        }
    }

    /** Gives the last lines a moment. */
    public static void finish() {
        try {
            ENDED.await(LAST_LINES_MILLIS, TimeUnit.MILLISECONDS);
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
        }
    }

    private static void run() {
        try {
            for (ByteBuffer line = WAITING.take(); line != END; line = WAITING.take()) {
                show(line);
            }
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
        } finally {
            ENDED.countDown();
        }
    }

    private static void show(ByteBuffer line) {
        long number = line.getLong();
        LogOutput.Level level = LEVELS[Math.min(line.get(), LEVELS.length - 1)];
        int threadLength = line.getShort();
        int nameLength = line.getShort();
        String thread = text(line, threadLength);
        String name = text(line, nameLength);
        boolean kept = true;
        try {
            kept = Log4jFactory.show(name.isEmpty() ? SERVER : name, level, thread, text(line, line.remaining()));
        } catch (Throwable e) {
            Logging.error("A plugin failed to look at a line of the log", e);
        }
        Logging.output().order(kept ? 'K' : 'N', number);
    }

    private static String text(ByteBuffer from, int length) {
        String text = new String(from.array(), from.position(), length, StandardCharsets.UTF_8);
        from.position(from.position() + length);
        return text;
    }
}
