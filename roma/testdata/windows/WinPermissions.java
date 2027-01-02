import java.io.*; import java.nio.file.*;
public class WinPermissions { public static void main(String[] a) throws Exception { File f = File.createTempFile("www", "x");
  Object[] r = {f.setReadable(true), f.setWritable(true, true), f.setExecutable(true), f.canWrite()}; System.out.println(java.util.Arrays.toString(r));
  Object[] q = {f.setReadable(false), f.canRead(), f.setExecutable(false), f.canExecute(), f.canWrite(), f.setWritable(false), f.canWrite(), f.setWritable(true, true), f.canWrite(), f.setReadOnly(), f.canWrite()}; System.out.println(java.util.Arrays.toString(q));
  try { Files.delete(f.toPath()); System.out.println("deleted"); } catch (Exception e) { System.out.println(e.getClass()); } System.out.println(f.exists() + " " + f.delete());
  File d = Files.createTempDirectory("www").toFile(); System.out.println(d.setWritable(false) + " " + d.canWrite() + " " + d.setReadOnly() + " " + d.canWrite() + " " + d.delete());
  File g = File.createTempFile("www", "y"); FileOutputStream o = new FileOutputStream(g); System.out.println("open " + g.delete()); o.close(); System.out.println(g.delete());
  File h = File.createTempFile("www", "z"); FileInputStream i = new FileInputStream(h); System.out.println("open " + h.delete()); i.close(); System.out.println(h.delete());
  Path p = Files.createTempFile("www", "n"); OutputStream s = Files.newOutputStream(p); Files.delete(p); System.out.println("nio open " + Files.exists(p)); s.close(); System.out.println(Files.exists(p));
  Path c = Files.createTempFile("www", "c"); try (InputStream in = WinPermissions.class.getResourceAsStream("WinPermissions.class")) { Files.copy(in, c, StandardCopyOption.REPLACE_EXISTING); } try (InputStream in = Files.newInputStream(c)) { in.read(); } Files.delete(c); System.out.println(Files.exists(c));
} }
