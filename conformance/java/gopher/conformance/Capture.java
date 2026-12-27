package gopher.conformance;

import java.io.BufferedInputStream;
import java.io.DataInputStream;
import java.io.IOException;
import java.nio.file.Files;
import java.nio.file.Path;

/** Reads the packets of a connection in the order in which they were recorded. */
final class Capture implements AutoCloseable {
    record Packet(State state, boolean clientbound, byte[] data) {
    }

    enum State {
        HANDSHAKE, STATUS, LOGIN, CONFIGURATION, PLAY
    }

    private static final int MAGIC = 0x47435031;
    private static final int CLIENTBOUND = 0x80;
    private static final int MAX_PACKET = 1 << 23;

    final int protocol;
    private final DataInputStream in;

    Capture(Path path) throws IOException {
        in = new DataInputStream(new BufferedInputStream(Files.newInputStream(path)));
        if (in.readInt() != MAGIC) {
            throw new IOException(path + " is not a capture");
        }
        protocol = in.readInt();
    }

    /** Returns null at the end. */
    Packet next() throws IOException {
        int kind = in.read();
        if (kind < 0) {
            return null;
        }
        int state = kind & ~CLIENTBOUND;
        int size = in.readInt();
        if (state >= State.values().length || size < 0 || size > MAX_PACKET) {
            throw new IOException("the capture is damaged");
        }
        byte[] data = new byte[size];
        in.readFully(data);
        return new Packet(State.values()[state], (kind & CLIENTBOUND) != 0, data);
    }

    @Override
    public void close() throws IOException {
        in.close();
    }
}
