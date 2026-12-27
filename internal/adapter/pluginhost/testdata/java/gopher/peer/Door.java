package gopher.peer;

import java.io.IOException;
import java.io.UncheckedIOException;
import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.net.StandardProtocolFamily;
import java.net.StandardSocketOptions;
import java.net.UnixDomainSocketAddress;
import java.nio.ByteBuffer;
import java.nio.channels.SelectionKey;
import java.nio.channels.Selector;
import java.nio.channels.SocketChannel;
import java.util.HexFormat;

/** The socket that wakes a sleeping side. A selector is used because an interrupt would close a blocking channel. */
final class Door {
    private final SocketChannel socket;
    private final Selector selector;
    private final ByteBuffer one = ByteBuffer.allocateDirect(1);
    private final ByteBuffer in = ByteBuffer.allocateDirect(64);

    Door(int channel) throws IOException {
        String address = System.getenv("GOPHER_DOOR");
        if (address.startsWith("unix:")) {
            socket = SocketChannel.open(StandardProtocolFamily.UNIX);
            socket.connect(UnixDomainSocketAddress.of(address.substring(5)));
        } else {
            socket = SocketChannel.open();
            socket.connect(new InetSocketAddress(InetAddress.getLoopbackAddress(), Integer.parseInt(address.substring(4))));
            socket.setOption(StandardSocketOptions.TCP_NODELAY, true);
        }
        byte[] token = HexFormat.of().parseHex(System.getenv("GOPHER_TOKEN"));
        ByteBuffer hello = ByteBuffer.allocate(token.length + 1).put(token).put((byte) channel).flip();
        while (hello.hasRemaining()) {
            socket.write(hello);
        }
        socket.configureBlocking(false);
        selector = Selector.open();
        socket.register(selector, SelectionKey.OP_READ);
    }

    synchronized void ring() {
        try {
            one.clear();
            socket.write(one);
        } catch (IOException e) {
            Shared.die(72, "doorbell: " + e);
        }
    }

    /** Sleeps until the core rings and returns whether the thread was interrupted meanwhile. */
    boolean sleep() {
        try {
            boolean interrupted = Thread.interrupted();
            selector.select();
            selector.selectedKeys().clear();
            interrupted |= Thread.interrupted();
            in.clear();
            if (socket.read(in) < 0) {
                Shared.die(72, "the core has closed the doorbell");
            }
            return interrupted;
        } catch (IOException e) {
            throw new UncheckedIOException(e);
        }
    }
}
