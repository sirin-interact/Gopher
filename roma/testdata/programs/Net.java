import java.io.*;
import java.net.*;
import java.net.http.*;
import java.nio.*;
import java.nio.channels.*;
import java.nio.charset.StandardCharsets;
import java.nio.file.*;
import java.util.*;
import java.util.concurrent.*;

/** Sockets, selectors, datagrams, HTTP over the loopback address, and child processes. */
public class Net {
    public static void main(String[] args) throws Exception {
        try (ServerSocket server = new ServerSocket(0, 50, InetAddress.getLoopbackAddress())) {
            Thread t = new Thread(() -> {
                try (Socket s = server.accept(); DataInputStream in = new DataInputStream(s.getInputStream()); DataOutputStream out = new DataOutputStream(s.getOutputStream())) {
                    String text = in.readUTF();
                    out.writeUTF(text.toUpperCase(Locale.ROOT));
                    out.writeInt(text.length());
                } catch (IOException e) {
                    System.out.println("server: " + e);
                }
            });
            t.start();
            try (Socket s = new Socket(InetAddress.getLoopbackAddress(), server.getLocalPort())) {
                s.setTcpNoDelay(true);
                System.out.println("nodelay: " + s.getTcpNoDelay());
                DataOutputStream out = new DataOutputStream(s.getOutputStream());
                out.writeUTF("grüße");
                DataInputStream in = new DataInputStream(s.getInputStream());
                System.out.println("answer: " + in.readUTF() + " " + in.readInt() + " end " + in.read());
            }
            t.join();
            server.setSoTimeout(50);
            try { server.accept(); } catch (SocketTimeoutException e) { System.out.println("timeout: " + e.getMessage()); }
        }
        int closed;
        try (ServerSocket s = new ServerSocket(0)) { closed = s.getLocalPort(); }
        try { new Socket("127.0.0.1", closed); } catch (ConnectException e) { System.out.println("refused: " + e.getMessage()); }

        try (Selector selector = Selector.open(); ServerSocketChannel server = ServerSocketChannel.open()) {
            server.bind(new InetSocketAddress(InetAddress.getLoopbackAddress(), 0)).configureBlocking(false);
            server.register(selector, SelectionKey.OP_ACCEPT);
            ExecutorService pool = Executors.newFixedThreadPool(4);
            List<Future<String>> answers = new ArrayList<>();
            for (int i = 0; i < 20; i++) {
                int n = i;
                answers.add(pool.submit(() -> {
                    try (SocketChannel c = SocketChannel.open(server.getLocalAddress())) {
                        c.write(ByteBuffer.wrap(("message " + n + "\n").getBytes(StandardCharsets.UTF_8)));
                        ByteBuffer b = ByteBuffer.allocateDirect(64);
                        while (c.read(b) >= 0) { }
                        return StandardCharsets.UTF_8.decode(b.flip()).toString().trim();
                    }
                }));
            }
            int open = 20;
            while (open > 0) {
                selector.select();
                for (Iterator<SelectionKey> it = selector.selectedKeys().iterator(); it.hasNext(); ) {
                    SelectionKey k = it.next();
                    it.remove();
                    if (k.isAcceptable()) {
                        SocketChannel c = server.accept();
                        if (c != null) c.configureBlocking(false).register(selector, SelectionKey.OP_READ, ByteBuffer.allocate(64));
                    } else if (k.isReadable()) {
                        ByteBuffer b = (ByteBuffer) k.attachment();
                        SocketChannel c = (SocketChannel) k.channel();
                        c.read(b);
                        if (b.position() > 0 && b.get(b.position() - 1) == '\n') {
                            b.flip();
                            c.write(new ByteBuffer[] {ByteBuffer.wrap("echo ".getBytes()), b});
                            c.close();
                            open--;
                        }
                    }
                }
            }
            for (Future<String> f : answers) System.out.println("selector: " + f.get());
            pool.shutdown();
        }

        try (DatagramSocket a = new DatagramSocket(0, InetAddress.getLoopbackAddress()); DatagramSocket b = new DatagramSocket(0, InetAddress.getLoopbackAddress())) {
            a.send(new DatagramPacket("ping".getBytes(), 4, b.getLocalSocketAddress()));
            DatagramPacket p = new DatagramPacket(new byte[10], 10);
            b.receive(p);
            System.out.println("datagram: " + new String(p.getData(), 0, p.getLength()) + " " + (p.getPort() == a.getLocalPort()));
        }

        com.sun.net.httpserver.HttpServer web = com.sun.net.httpserver.HttpServer.create(new InetSocketAddress(InetAddress.getLoopbackAddress(), 0), 0);
        web.createContext("/", x -> {
            byte[] body = (x.getRequestMethod() + " " + x.getRequestURI() + " " + new String(x.getRequestBody().readAllBytes())).getBytes();
            x.sendResponseHeaders(200, body.length);
            try (OutputStream o = x.getResponseBody()) { o.write(body); }
        });
        web.start();
        URI base = URI.create("http://127.0.0.1:" + web.getAddress().getPort() + "/a?b=c");
        try (HttpClient client = HttpClient.newHttpClient()) {
            System.out.println("http: " + client.send(HttpRequest.newBuilder(base).build(), HttpResponse.BodyHandlers.ofString()).body());
            System.out.println("post: " + client.sendAsync(HttpRequest.newBuilder(base).POST(HttpRequest.BodyPublishers.ofString("hello")).build(), HttpResponse.BodyHandlers.ofString()).get().body());
        }
        URLConnection old = base.toURL().openConnection();
        System.out.println("url: " + new String(old.getInputStream().readAllBytes()) + " " + old.getContentLength());
        web.stop(0);

        System.out.println("localhost: " + InetAddress.getByName("127.0.0.1").isLoopbackAddress() + " " + InetAddress.getByName("::1"));
        try { InetAddress.getByName("no-such-host.invalid"); } catch (UnknownHostException e) { System.out.println("unknown: " + e.getMessage().startsWith("no-such-host.invalid")); }
        System.out.println("loopback up: " + NetworkInterface.getByInetAddress(InetAddress.getLoopbackAddress()).isUp());

        Process p = new ProcessBuilder("sh", "-c", "cat; echo $X >&2; exit 7").redirectErrorStream(true).start();
        p.destroy();
        ProcessBuilder pb = new ProcessBuilder("sh", "-c", "cat; echo $X; exit 7");
        pb.environment().put("X", "from the environment");
        p = pb.start();
        try (OutputStream o = p.getOutputStream()) { o.write("to the child\n".getBytes()); }
        System.out.println("child: " + new String(p.getInputStream().readAllBytes()).replace('\n', '|') + " " + p.waitFor());
        try { new ProcessBuilder("/no/such/program").start(); } catch (IOException e) { System.out.println("no program: " + e.getMessage()); }

        Path dir = Files.createTempDirectory("roma");
        try (WatchService w = dir.getFileSystem().newWatchService()) {
            dir.register(w, StandardWatchEventKinds.ENTRY_CREATE);
            Files.writeString(dir.resolve("new.txt"), "x");
            WatchKey k = w.poll(5, TimeUnit.SECONDS);
            System.out.println("watch: " + k.pollEvents().get(0).context());
        }
        try (var l = Files.walk(dir)) { for (Path x : l.sorted(Comparator.reverseOrder()).toList()) Files.delete(x); }
        for (int i = 0; i < 20; i++) System.out.println("end " + i);
    }
}
