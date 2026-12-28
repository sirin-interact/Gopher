package gopher.link;

import java.io.EOFException;
import java.io.IOException;
import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.net.StandardProtocolFamily;
import java.net.StandardSocketOptions;
import java.net.UnixDomainSocketAddress;
import java.nio.ByteBuffer;
import java.nio.channels.SelectionKey;
import java.nio.channels.Selector;
import java.nio.channels.SocketChannel;

/**
 * The socket that wakes a sleeping side of a channel. Bytes carry no meaning beyond "look again". The socket is never
 * used in blocking mode: a plugin that leaves its thread interrupted would close it.
 */
final class Doorbell {
    private static final String UNIX = "unix:";
    private static final String TCP = "tcp:";

    private final SocketChannel socket;
    private final Selector selector;
    private final ByteBuffer bell = ByteBuffer.allocateDirect(1);
    private final ByteBuffer received = ByteBuffer.allocateDirect(64);

    Doorbell(SocketChannel socket) throws IOException {
        this.socket = socket;
        socket.configureBlocking(false);
        selector = Selector.open();
        socket.register(selector, SelectionKey.OP_READ);
    }

    static Doorbell connect(String address, byte[] token, int channel) throws IOException {
        SocketChannel socket;
        if (address.startsWith(UNIX)) {
            socket = SocketChannel.open(StandardProtocolFamily.UNIX);
            socket.connect(UnixDomainSocketAddress.of(address.substring(UNIX.length())));
        } else if (address.startsWith(TCP)) {
            socket = SocketChannel.open();
            int port = Integer.parseInt(address.substring(TCP.length()));
            socket.connect(new InetSocketAddress(InetAddress.getLoopbackAddress(), port));
            socket.setOption(StandardSocketOptions.TCP_NODELAY, true);
        } else {
            throw new IllegalArgumentException("unknown doorbell address " + address);
        }
        ByteBuffer greeting = ByteBuffer.allocate(token.length + 1).put(token).put((byte) channel).flip();
        while (greeting.hasRemaining()) {
            socket.write(greeting);
        }
        return new Doorbell(socket);
    }

    /** Wakes the other side. A full socket is fine, unread bytes wake it as well. */
    synchronized void ring() throws IOException {
        bell.clear();
        socket.write(bell);
    }

    /** Sleeps until the other side rings. Returns whether the thread was interrupted, and clears that flag. */
    boolean await() throws IOException {
        return await(Long.MAX_VALUE);
    }

    /** Like await, but wakes up after this time as well, and when somebody calls wake. */
    boolean await(long nanos) throws IOException {
        boolean interrupted = Thread.interrupted();
        if (nanos == Long.MAX_VALUE) {
            selector.select();
        } else {
            selector.select(Math.max(1, (nanos + 999_999) / 1_000_000));
        }
        selector.selectedKeys().clear();
        interrupted |= Thread.interrupted();
        received.clear();
        if (socket.read(received) < 0) {
            throw new EOFException("the core closed the connection");
        }
        return interrupted;
    }

    void wake() {
        selector.wakeup();
    }

    void close() throws IOException {
        selector.close();
        socket.close();
    }
}
