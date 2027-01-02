import java.io.*;
import java.net.*;
import java.nio.*;
import java.nio.channels.*;
import java.nio.charset.StandardCharsets;
import java.util.*;
import java.util.concurrent.atomic.AtomicInteger;

/** Stream sockets, selectors and datagrams on the loopback address. */
public class Sockets {
    public static void main(String[] args) throws Exception {
        addresses();
        echo();
        timeouts();
        channels();
        datagrams();
    }

    static void addresses() {
        try {
            InetAddress loop = InetAddress.getByName("127.0.0.1");
            System.out.println("loopback: " + loop.isLoopbackAddress());
            System.out.println("loopback text: " + loop.getHostAddress());
            System.out.println("loopback equals: " + loop.equals(InetAddress.getLoopbackAddress()));
            System.out.println("any local: " + InetAddress.getByName("0.0.0.0").isAnyLocalAddress());
            System.out.println("multicast: " + InetAddress.getByName("224.0.0.5").isMulticastAddress());
            System.out.println("wildcard multicast: " + InetAddress.getByName("224.0.0.5").isLoopbackAddress());
            InetSocketAddress unresolved = InetSocketAddress.createUnresolved("localhost", 6502);
            System.out.println("unresolved: " + unresolved.isUnresolved() + " " + unresolved.isUnresolved());
            InetSocketAddress resolved = new InetSocketAddress(loop, 80);
            System.out.println("resolved: " + resolved.isUnresolved() + " " + resolved.getAddress().isLoopbackAddress());
            System.out.println("resolved equals: " + resolved.equals(new InetSocketAddress("127.0.0.1", 80)));
            System.out.println("port range: " + (new InetSocketAddress(loop, 0).getPort() == 0));
            System.out.println("bad port: " + portOf(loop, -1));
            System.out.println("bad port high: " + portOf(loop, 70000));
        } catch (IOException e) {
            System.out.println("addresses: " + e.getClass().getSimpleName() + " " + e.getMessage());
        }
    }

    static String portOf(InetAddress address, int port) {
        try {
            return "no error " + new InetSocketAddress(address, port).getPort();
        } catch (IllegalArgumentException e) {
            return e.getClass().getSimpleName();
        }
    }

    static final int CLIENTS = 8;
    static final int PER_CLIENT = 6;

    static void echo() throws Exception {
        try (ServerSocket server = new ServerSocket(0, 16, InetAddress.getLoopbackAddress())) {
            System.out.println("server bound: " + server.isBound());
            System.out.println("server closed: " + server.isClosed());
            System.out.println("server loopback: " + server.getInetAddress().isLoopbackAddress());
            System.out.println("server buffer: " + (server.getReceiveBufferSize() > 0));
            // Threads must not print directly, so every thread fills its own slot and main prints in order.
            String[] clientLines = new String[CLIENTS];
            String[] serverLines = new String[1];
            AtomicInteger accepted = new AtomicInteger();
            Thread worker = new Thread(() -> serve(server, accepted, serverLines));
            worker.start();
            Thread[] clients = new Thread[CLIENTS];
            for (int c = 0; c < CLIENTS; c++) {
                int id = c;
                clients[c] = new Thread(() -> {
                    StringBuilder lines = new StringBuilder();
                    try (Socket s = new Socket(server.getInetAddress(), server.getLocalPort());
                         DataInputStream in = new DataInputStream(s.getInputStream());
                         DataOutputStream out = new DataOutputStream(s.getOutputStream())) {
                        lines.append("client ").append(id).append(" open: ").append(s.isConnected()).append(" ").append(s.isBound()).append(" ").append(s.isClosed()).append("\n");
                        lines.append("client ").append(id).append(" remote: ").append(s.getRemoteSocketAddress().equals(new InetSocketAddress("127.0.0.1", server.getLocalPort()))).append("\n");
                        s.setTcpNoDelay(true);
                        lines.append("client ").append(id).append(" nodelay: ").append(s.getTcpNoDelay()).append("\n");
                        lines.append("client ").append(id).append(" linger: ").append(s.getSoLinger()).append("\n");
                        for (int i = 0; i < PER_CLIENT; i++) {
                            String text = "msg " + id + "/" + i + " grüße";
                            out.writeUTF(text);
                            out.writeInt(i * 37);
                            out.writeByte(id * 3 + i);
                            out.flush();
                            lines.append("client ").append(id).append(" echo ").append(i).append(" ").append(in.readUTF()).append(" ").append(in.readInt()).append(" ").append(in.readByte()).append("\n");
                        }
                        out.writeUTF("bye");
                        out.flush();
                    } catch (IOException e) {
                        lines.append("client ").append(id).append(" failure: ").append(e.getClass().getSimpleName()).append("\n");
                    }
                    clientLines[id] = lines.toString();
                });
            }
            for (Thread t : clients) t.start();
            for (Thread t : clients) t.join();
            worker.join();
            print(serverLines);
            print(clientLines);
            System.out.println("server accepted: " + accepted.get());
            System.out.println("server closed after: " + server.isClosed());
        }
    }

    // Each thread hands its lines over as one block so that main decides the order.
    static void print(String[] blocks) {
        for (String block : blocks) {
            if (block == null) continue;
            for (String line : block.split("\n")) {
                if (!line.isEmpty()) System.out.println(line);
            }
        }
    }

    static void serve(ServerSocket server, AtomicInteger accepted, String[] serverLines) {
        StringBuilder lines = new StringBuilder();
        for (int c = 0; c < CLIENTS; c++) {
            try (Socket s = server.accept();
                 DataInputStream in = new DataInputStream(s.getInputStream());
                 DataOutputStream out = new DataOutputStream(s.getOutputStream())) {
                accepted.incrementAndGet();
                for (int i = 0; ; i++) {
                    String text = in.readUTF();
                    if (text.equals("bye")) break;
                    out.writeUTF(text.toUpperCase(Locale.ROOT));
                    out.writeInt(in.readInt() * 2);
                    out.writeByte(in.readByte());
                }
            } catch (IOException e) {
                lines.append("server failure: ").append(e.getClass().getSimpleName()).append("\n");
            }
        }
        serverLines[0] = lines.toString();
    }

    static void timeouts() throws Exception {
        try (ServerSocket server = new ServerSocket(0, 4, InetAddress.getLoopbackAddress())) {
            server.setSoTimeout(40);
            System.out.println("accept timeout: " + attemptAccept(server));
            try (Socket s = new Socket()) {
                s.bind(new InetSocketAddress(InetAddress.getLoopbackAddress(), 0));
                s.connect(new InetSocketAddress(InetAddress.getLoopbackAddress(), server.getLocalPort()), 2000);
                System.out.println("local bind: " + s.isConnected() + " " + s.isBound());
                SocketAddress local = s.getLocalSocketAddress();
                System.out.println("local port matches: " + (local instanceof InetSocketAddress)
                        + " " + (((InetSocketAddress) local).getPort() == s.getLocalPort()));
            }
            String[] readerLine = new String[1];
            Thread reader = new Thread(() -> {
                try (Socket s = server.accept(); InputStream in = s.getInputStream()) {
                    s.setSoTimeout(400);
                    readerLine[0] = "blocking read: " + in.read();
                } catch (SocketTimeoutException e) {
                    readerLine[0] = "blocking read: " + e.getClass().getSimpleName();
                } catch (IOException e) {
                    readerLine[0] = "blocking read: " + e.getClass().getSimpleName();
                }
            });
            reader.start();
            try (Socket s = new Socket(InetAddress.getLoopbackAddress(), server.getLocalPort())) {
                s.setSoTimeout(30);
                try (DataInputStream in = new DataInputStream(s.getInputStream())) {
                    in.read();
                    System.out.println("read timeout: none");
                } catch (SocketTimeoutException e) {
                    System.out.println("read timeout: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null));
                }
                reader.interrupt();
                System.out.println("interrupt wait: " + finished(reader));
            }
            reader.join();
            System.out.println(readerLine[0]);
            System.out.println("traffic class: " + trafficClass());
            System.out.println("send buffer: " + buffers());
        }
        try (ServerSocket dead = new ServerSocket(0, 1, InetAddress.getLoopbackAddress())) {
            int port = dead.getLocalPort();
            try (Socket s = new Socket()) {
                s.connect(new InetSocketAddress(InetAddress.getLoopbackAddress(), port), 2000);
                s.close();
                dead.close();
                try (DataInputStream in = new DataInputStream(s.getInputStream())) {
                    System.out.println("after close: " + in.read());
                } catch (IOException e) {
                    System.out.println("after close: " + e.getClass().getSimpleName());
                }
            }
            try (Socket s = new Socket()) {
                s.connect(new InetSocketAddress(InetAddress.getLoopbackAddress(), port), 10);
                System.out.println("reused port: connected");
            } catch (IOException e) {
                System.out.println("reused port: " + e.getClass().getSimpleName());
            }
        }
        try (Socket s = new Socket(InetAddress.getLoopbackAddress(), closedPort())) {
            System.out.println("refused: connected");
        } catch (ConnectException e) {
            System.out.println("refused: " + e.getClass().getSimpleName() + " " + refusedText(e) + " " + (e.getCause() == null));
        }
        try (Socket s = new Socket()) {
            s.connect(new InetSocketAddress(InetAddress.getLoopbackAddress(), closedPort()), 1000);
            System.out.println("refused again: connected");
        } catch (ConnectException e) {
            System.out.println("refused again: " + e.getClass().getSimpleName());
        }
    }

    static int closedPort() throws Exception {
        try (ServerSocket s = new ServerSocket(0, 1, InetAddress.getLoopbackAddress())) {
            return s.getLocalPort();
        }
    }

    static String attemptAccept(ServerSocket server) {
        try {
            server.accept();
            return "accepted";
        } catch (SocketTimeoutException e) {
            return "timed out";
        } catch (IOException e) {
            return e.getClass().getSimpleName();
        }
    }

    static boolean refusedText(Throwable e) {
        String m = e.getMessage();
        return m != null && m.toLowerCase(Locale.ROOT).contains("refused");
    }

    static boolean finished(Thread t) throws InterruptedException {
        t.join(1000);
        return !t.isAlive();
    }

    static String trafficClass() throws Exception {
        try (ServerSocket server = new ServerSocket(0, 1, InetAddress.getLoopbackAddress());
             Socket s = new Socket(InetAddress.getLoopbackAddress(), server.getLocalPort())) {
            s.setTrafficClass(0x18);
            return "class " + s.getTrafficClass();
        }
    }

    static String buffers() throws Exception {
        try (ServerSocket server = new ServerSocket(0, 1, InetAddress.getLoopbackAddress());
             Socket s = new Socket(InetAddress.getLoopbackAddress(), server.getLocalPort())) {
            s.setReceiveBufferSize(4096);
            int got = s.getReceiveBufferSize();
            return "positive " + (got > 0) + " not raised " + (got <= 4096);
        }
    }

    static void channels() throws Exception {
        try (SocketChannel probe = SocketChannel.open()) {
            System.out.println("supported options: " + probe.supportedOptions().size());
            System.out.println("nodelay supported: " + probe.supportedOptions().contains(StandardSocketOptions.TCP_NODELAY));
            System.out.println("broadcast supported: " + probe.supportedOptions().contains(StandardSocketOptions.SO_BROADCAST));
        }
        System.out.println("readiness bits: " + (SelectionKey.OP_ACCEPT | SelectionKey.OP_READ | SelectionKey.OP_WRITE | SelectionKey.OP_CONNECT));
        try (Selector selector = Selector.open()) {
            System.out.println("empty select: " + (selector.select(30) == 0));
            System.out.println("no keys: " + selector.keys().isEmpty());
            try (ServerSocketChannel server = ServerSocketChannel.open()) {
                server.setOption(StandardSocketOptions.SO_REUSEADDR, true);
                System.out.println("reuse set: " + server.getOption(StandardSocketOptions.SO_REUSEADDR));
                server.bind(new InetSocketAddress(InetAddress.getLoopbackAddress(), 0));
                server.configureBlocking(false);
                System.out.println("blocking flag: " + server.isBlocking());
                System.out.println("accept empty: " + (server.accept() == null));
                server.register(selector, SelectionKey.OP_ACCEPT);
                SocketChannel[] conns = new SocketChannel[CLIENTS];
                ByteBuffer[] buffers = new ByteBuffer[CLIENTS];
                String[] replies = new String[CLIENTS];
                for (int c = 0; c < CLIENTS; c++) {
                    SocketChannel ch = SocketChannel.open();
                    ch.configureBlocking(false);
                    ch.connect(new InetSocketAddress(InetAddress.getLoopbackAddress(), server.socket().getLocalPort()));
                    buffers[c] = ByteBuffer.allocate(128);
                    ch.register(selector, SelectionKey.OP_CONNECT, Integer.valueOf(c));
                    conns[c] = ch;
                }
                int accepted = 0;
                int answered = 0;
                int rounds = 0;
                while (answered < CLIENTS && rounds++ < 400) {
                    selector.select(200);
                    for (Iterator<SelectionKey> it = selector.selectedKeys().iterator(); it.hasNext(); ) {
                        SelectionKey key = it.next();
                        it.remove();
                        if (key.isAcceptable()) {
                            SocketChannel incoming = server.accept();
                            incoming.configureBlocking(false);
                            incoming.register(selector, SelectionKey.OP_READ, ByteBuffer.allocate(128));
                            accepted++;
                            continue;
                        }
                        SocketChannel ch = (SocketChannel) key.channel();
                        if (key.isConnectable()) {
                            System.out.println("connect result: " + ch.finishConnect());
                            ByteBuffer out = ByteBuffer.wrap(("line " + key.attachment() + "\n").getBytes(StandardCharsets.UTF_8));
                            while (out.hasRemaining()) ch.write(out);
                            key.interestOps(SelectionKey.OP_READ);
                        } else if (key.isReadable()) {
                            Object attachment = key.attachment();
                            if (attachment instanceof Integer) {
                                int index = (Integer) attachment;
                                ByteBuffer buffer = buffers[index];
                                if (ch.read(buffer) == -1) {
                                    ch.close();
                                } else if (endsInLine(buffer)) {
                                    buffer.flip();
                                    replies[index] = StandardCharsets.UTF_8.decode(buffer).toString().trim();
                                    answered++;
                                    key.interestOps(0);
                                    ch.close();
                                }
                            } else {
                                ByteBuffer in = (ByteBuffer) attachment;
                                if (ch.read(in) == -1) {
                                    ch.close();
                                } else if (endsInLine(in)) {
                                    in.flip();
                                    String text = StandardCharsets.UTF_8.decode(in).toString().trim();
                                    ch.write(ByteBuffer.wrap((text.toUpperCase(Locale.ROOT) + "\n").getBytes(StandardCharsets.UTF_8)));
                                    in.clear();
                                }
                            }
                        }
                    }
                }
                for (int c = 0; c < CLIENTS; c++) {
                    System.out.println("selector " + c + ": " + replies[c]);
                }
                System.out.println("selector accepted: " + accepted + " answered: " + answered);
                for (SocketChannel ch : conns) ch.close();
            }
        }
        wakeup();
    }

    // A read may stop in the middle of a line, so wait for the line break before answering.
    static boolean endsInLine(ByteBuffer buffer) {
        int position = buffer.position();
        return position > 0 && buffer.get(position - 1) == '\n';
    }

    static void wakeup() throws Exception {
        try (Selector selector = Selector.open(); ServerSocketChannel server = ServerSocketChannel.open()) {
            server.bind(new InetSocketAddress(InetAddress.getLoopbackAddress(), 0)).configureBlocking(false);
            server.register(selector, SelectionKey.OP_ACCEPT);
            Thread waker = new Thread(() -> selector.wakeup());
            waker.start();
            waker.join();
            System.out.println("after wakeup: " + selector.selectNow());
            System.out.println("selected keys: " + selector.selectedKeys().size());
            selector.wakeup();
            System.out.println("select now again: " + selector.selectNow());
            System.out.println("keys before close: " + selector.keys().size());
            selector.close();
            try {
                selector.selectNow();
                System.out.println("select after close: yes");
            } catch (ClosedSelectorException e) {
                System.out.println("select after close: " + e.getClass().getSimpleName());
            }
            System.out.println("channels open: " + server.isOpen());
        }
    }

    static void datagrams() throws Exception {
        try (DatagramSocket sender = new DatagramSocket(0, InetAddress.getLoopbackAddress());
             DatagramSocket receiver = new DatagramSocket(0, InetAddress.getLoopbackAddress())) {
            System.out.println("datagram closed: " + sender.isClosed());
            byte[] payload = new byte[1400];
            for (int i = 0; i < payload.length; i++) payload[i] = (byte) ('a' + i % 26);
            String head = new String(payload, 0, 8, StandardCharsets.UTF_8);
            for (int i = 0; i < 4; i++) {
                sender.send(new DatagramPacket(payload, payload.length, receiver.getLocalSocketAddress()));
                DatagramPacket got = new DatagramPacket(new byte[1400], 1400);
                receiver.setSoTimeout(2000);
                receiver.receive(got);
                System.out.println("datagram " + i + " length " + got.getLength() + " offset " + got.getOffset()
                        + " head " + new String(got.getData(), got.getOffset(), got.getLength(), StandardCharsets.UTF_8).substring(0, 8)
                        + " from sender " + (got.getPort() == sender.getLocalPort()));
            }
            System.out.println("datagram text: " + head);
            sender.send(new DatagramPacket(payload, 5, 12, receiver.getLocalSocketAddress()));
            DatagramPacket small = new DatagramPacket(new byte[8], 8);
            receiver.receive(small);
            System.out.println("truncated: " + small.getLength() + " " + new String(small.getData(), 0, 3, StandardCharsets.UTF_8));
            System.out.println("source equals: " + small.getAddress().equals(sender.getLocalAddress()));
            sender.setSoTimeout(30);
            System.out.println("timeout getter: " + sender.getSoTimeout());
            try {
                sender.receive(new DatagramPacket(new byte[16], 16));
                System.out.println("own packet: received");
            } catch (SocketTimeoutException e) {
                System.out.println("own packet: " + e.getClass().getSimpleName());
            }
            try {
                sender.receive(new DatagramPacket(new byte[32], 32));
                System.out.println("own packet again: received");
            } catch (SocketTimeoutException e) {
                System.out.println("own packet again: " + e.getClass().getSimpleName());
            }
        }
        channelDatagram();
    }

    static void channelDatagram() throws Exception {
        try (DatagramSocket receiver = new DatagramSocket(0, InetAddress.getLoopbackAddress());
             DatagramChannel channel = DatagramChannel.open()) {
            channel.connect(new InetSocketAddress(InetAddress.getLoopbackAddress(), receiver.getLocalPort()));
            SocketAddress remote = channel.getRemoteAddress();
            System.out.println("channel remote: " + (remote instanceof InetSocketAddress)
                    + " " + ((InetSocketAddress) remote).getAddress().isLoopbackAddress()
                    + " port matches " + (((InetSocketAddress) remote).getPort() == receiver.getLocalPort()));
            channel.configureBlocking(false);
            System.out.println("channel blocking: " + channel.isBlocking());
            ByteBuffer empty = ByteBuffer.allocate(16);
            System.out.println("read empty: " + (channel.read(empty) == 0) + " " + (empty.position() == 0));
            System.out.println("receive unconnected: " + (channel.receive(ByteBuffer.allocate(16)) == null));
            ByteBuffer out = ByteBuffer.wrap("ping".getBytes(StandardCharsets.UTF_8));
            channel.write(out);
            DatagramPacket got = new DatagramPacket(new byte[16], 16);
            receiver.setSoTimeout(2000);
            receiver.receive(got);
            System.out.println("channel datagram: " + new String(got.getData(), 0, got.getLength(), StandardCharsets.UTF_8));
            channel.socket().setSoTimeout(30);
            try {
                channel.read(ByteBuffer.allocate(16));
                System.out.println("channel second read: data");
            } catch (SocketTimeoutException e) {
                System.out.println("channel second read: " + e.getClass().getSimpleName());
            }
            channel.disconnect();
            System.out.println("disconnected: " + (channel.getRemoteAddress() == null));
        }
    }
}