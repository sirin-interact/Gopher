package gopher.helper;

import java.io.BufferedInputStream;
import java.io.ByteArrayInputStream;
import java.io.DataInputStream;
import java.io.EOFException;
import java.io.IOException;
import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.net.StandardSocketOptions;
import java.nio.ByteBuffer;
import java.nio.channels.Channels;
import java.nio.channels.SocketChannel;
import java.nio.charset.StandardCharsets;
import java.util.HexFormat;

/** The connection to the core: requests come in, answers go out in any order. */
final class Link implements AutoCloseable {
    private static final int LARGEST = 1 << 28;
    private static final byte ANSWER = 0;
    private static final byte FAILURE = 1;

    record Request(int id, byte kind, DataInputStream content) {
    }

    private final SocketChannel channel;
    private final DataInputStream in;

    /** Connects to a port of this machine and shows the token. */
    Link(int port, String token) throws IOException {
        channel = SocketChannel.open(new InetSocketAddress(InetAddress.getLoopbackAddress(), port));
        channel.setOption(StandardSocketOptions.TCP_NODELAY, true);
        in = new DataInputStream(new BufferedInputStream(Channels.newInputStream(channel), 1 << 16));
        send(ByteBuffer.wrap(HexFormat.of().parseHex(token)));
    }

    /** Waits for the next request and returns null when the core has hung up. */
    Request next() throws IOException {
        int size;
        try {
            size = in.readInt();
        } catch (EOFException e) {
            return null;
        }
        if (size < 5 || size > LARGEST) {
            throw new IOException("a request of " + size + " bytes");
        }
        int id = in.readInt();
        byte kind = in.readByte();
        return new Request(id, kind, new DataInputStream(new ByteArrayInputStream(in.readNBytes(size - 5))));
    }

    void answer(int id, byte[] content) throws IOException {
        send(id, ANSWER, content);
    }

    void fail(int id, String reason) throws IOException {
        send(id, FAILURE, reason.getBytes(StandardCharsets.UTF_8));
    }

    private void send(int id, byte kind, byte[] content) throws IOException {
        ByteBuffer frame = ByteBuffer.allocate(9 + content.length).putInt(5 + content.length).putInt(id).put(kind).put(content);
        send(frame.flip());
    }

    private synchronized void send(ByteBuffer frame) throws IOException {
        while (frame.hasRemaining()) {
            channel.write(frame);
        }
    }

    @Override
    public void close() throws IOException {
        channel.close();
    }
}
