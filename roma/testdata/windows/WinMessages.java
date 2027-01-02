import java.io.*; import java.net.*; import java.nio.*; import java.nio.channels.*; import java.nio.file.*;
public class WinMessages { interface R { Object run() throws Exception; } static void t(String n, R r) { try { System.out.println(n + " = " + r.run()); } catch (Throwable e) { System.out.println(n + " ! " + e); } }
 public static void main(String[] a) throws Exception {
  InetAddress lo = InetAddress.getLoopbackAddress(); ServerSocket s = new ServerSocket(0, 5, lo); int p = s.getLocalPort();
  t("bind twice", () -> new ServerSocket(p, 5, lo)); t("nio bind twice", () -> ServerSocketChannel.open().bind(new InetSocketAddress(lo, p))); t("udp twice", () -> { DatagramSocket d = new DatagramSocket(0, lo); return new DatagramSocket(d.getLocalPort(), lo); });
  t("bind elsewhere", () -> new ServerSocket(0, 5, InetAddress.getByName("192.0.2.1")));
  ServerSocket gone = new ServerSocket(0, 5, lo); int q = gone.getLocalPort(); gone.close();
  t("refused", () -> new Socket(lo, q)); t("refused timeout", () -> { Socket x = new Socket(); x.connect(new InetSocketAddress(lo, q), 5000); return x; }); t("nio refused", () -> SocketChannel.open(new InetSocketAddress(lo, q)));
  t("nio nonblocking", () -> { SocketChannel c = SocketChannel.open(); c.configureBlocking(false); c.connect(new InetSocketAddress(lo, q)); while (!c.finishConnect()) Thread.sleep(10); return c; });
  t("port 0", () -> new Socket(lo, 0)); t("unknown", () -> InetAddress.getByName("no.such.host.invalid"));
  t("reset read", () -> { Socket c = new Socket(lo, p); Socket x = s.accept(); x.setSoLinger(true, 0); x.close(); return c.getInputStream().read(); });
  t("reset write", () -> { Socket c = new Socket(lo, p); Socket x = s.accept(); x.setSoLinger(true, 0); x.close(); Thread.sleep(100); for (int i = 0; i < 5; i++) { c.getOutputStream().write(1); Thread.sleep(50); } return 0; });
  t("nio reset read", () -> { SocketChannel c = SocketChannel.open(new InetSocketAddress(lo, p)); Socket x = s.accept(); x.setSoLinger(true, 0); x.close(); return c.read(ByteBuffer.allocate(5)); });
  t("nio reset write", () -> { SocketChannel c = SocketChannel.open(new InetSocketAddress(lo, p)); Socket x = s.accept(); x.setSoLinger(true, 0); x.close(); Thread.sleep(100); for (int i = 0; i < 5; i++) { c.write(ByteBuffer.allocate(5)); Thread.sleep(50); } return 0; });
  t("udp unreachable", () -> { DatagramSocket d = new DatagramSocket(0, lo); d.connect(lo, q); d.send(new DatagramPacket(new byte[3], 3)); d.setSoTimeout(1000); d.receive(new DatagramPacket(new byte[3], 3)); return 0; });
  t("udp large", () -> { DatagramSocket d = new DatagramSocket(0, lo); d.send(new DatagramPacket(new byte[65530], 65530, lo, q)); return 0; });
  t("file", () -> new FileInputStream("no\\such")); t("dir", () -> new FileInputStream("C:\\Windows")); t("dir out", () -> new FileOutputStream("C:\\Windows")); t("name", () -> new FileInputStream("a?b")); t("nio file", () -> Files.readAllBytes(Path.of("nope"))); t("nio dir", () -> Files.readAllBytes(Path.of("C:\\Windows")));
  t("nio list", () -> Files.list(Path.of("nope"))); t("nio delete", () -> { Files.delete(Path.of("C:\\Windows")); return 0; }); t("raf", () -> new RandomAccessFile("x\\y", "rw")); t("create", () -> new File("q\\z").createNewFile()); t("exec", () -> Runtime.getRuntime().exec(new String[]{"nope"}));
  t("locked", () -> { Path f = Files.createTempFile("m", "x"); FileChannel c = FileChannel.open(f, StandardOpenOption.WRITE); c.write(ByteBuffer.allocate(9)); FileLock l = c.lock(); try { return Files.readAllBytes(f).length; } finally { l.release(); c.close(); Files.delete(f); } });
  t("in use", () -> { Path f = Files.createTempFile("m", "x"); try (FileInputStream i = new FileInputStream(f.toFile())) { Files.delete(f); return 0; } finally { f.toFile().delete(); } });
  t("not empty", () -> { Path f = Files.createTempDirectory("m"); Files.createFile(f.resolve("a")); try { Files.delete(f); return 0; } finally { Files.delete(f.resolve("a")); Files.delete(f); } });
  Socket c = new Socket(lo, p); Socket x = s.accept(); t("closed by me", () -> { new Thread(() -> { try { Thread.sleep(100); c.close(); } catch (Exception e) {} }).start(); return c.getInputStream().read(); }); t("after close", () -> c.getInputStream()); 
 } }
