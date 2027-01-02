import java.io.*;
import java.net.*;
import java.nio.channels.*;
import java.util.concurrent.*;
import java.util.concurrent.locks.*;

/** Threads in everything in which a thread can be when its VM has to end. The argument names one of them, or all. */
public class Hang {
    static final Object LOCK = new Object();
    static volatile boolean never;
    static long sink;

    interface Body {
        void run() throws Exception;
    }

    static long fib(int n) {
        return n < 2 ? n : fib(n - 1) + fib(n - 2);
    }

    static void body(String name) throws Exception {
        switch (name) {
            case "loop" -> { while (!never) sink++; }
            case "spin" -> { while (!never) Thread.onSpinWait(); }
            case "recursion" -> { while (!never) sink += fib(25); }
            case "garbage" -> { while (!never) sink += new byte[10000].length; }
            case "catch" -> { while (true) try { throw new IllegalStateException(); } catch (Throwable e) { sink++; } }
            case "finally" -> { while (true) try { Thread.sleep(1); } finally { continue; } }
            case "sleep" -> Thread.sleep(1_000_000);
            case "park" -> { while (true) LockSupport.park(); }
            case "wait" -> { synchronized (new Object()) { Object o = new Object(); synchronized (o) { o.wait(); } } }
            case "timedwait" -> { Object o = new Object(); synchronized (o) { while (true) o.wait(5); } }
            case "deadlock" -> {
                Object a = new Object(), b = new Object();
                CountDownLatch both = new CountDownLatch(2);
                start(() -> { synchronized (a) { both.countDown(); both.await(); synchronized (b) { sink++; } } });
                synchronized (b) { both.countDown(); both.await(); synchronized (a) { sink++; } }
            }
            case "holder" -> { synchronized (LOCK) { Thread.sleep(1_000_000); } }
            case "blocked" -> { Thread.sleep(50); synchronized (LOCK) { sink++; } }
            case "accept" -> { try (ServerSocket s = new ServerSocket(0, 5, InetAddress.getLoopbackAddress())) { s.accept(); } }
            case "nioaccept" -> { try (ServerSocketChannel s = ServerSocketChannel.open().bind(new InetSocketAddress(InetAddress.getLoopbackAddress(), 0))) { s.accept(); } }
            case "read" -> {
                ServerSocket s = new ServerSocket(0, 5, InetAddress.getLoopbackAddress());
                Socket c = new Socket(s.getInetAddress(), s.getLocalPort());
                s.accept().getInputStream().read();
            }
            case "nioread" -> {
                ServerSocketChannel s = ServerSocketChannel.open().bind(new InetSocketAddress(InetAddress.getLoopbackAddress(), 0));
                SocketChannel c = SocketChannel.open(s.getLocalAddress());
                s.accept().read(java.nio.ByteBuffer.allocate(10));
            }
            case "select" -> { try (Selector s = Selector.open()) { s.select(); } }
            case "pipe" -> Pipe.open().source().read(java.nio.ByteBuffer.allocate(10));
            case "process" -> new ProcessBuilder("sleep", "1000").start().waitFor();
            case "processout" -> new ProcessBuilder("sleep", "1000").start().getInputStream().read();
            case "queue" -> new LinkedBlockingQueue<String>().take();
            case "pool" -> { try (ExecutorService e = Executors.newFixedThreadPool(3)) { for (int i = 0; i < 3; i++) e.submit(() -> { while (true) sink++; }); } }
            case "virtual" -> Thread.ofVirtual().start(() -> { while (true) LockSupport.park(); }).join();
            case "gc" -> { while (true) System.gc(); }
            case "hook" -> Runtime.getRuntime().addShutdownHook(new Thread(() -> { while (true) sink++; }));
            case "exit", "return" -> { }
            case "late" -> { Thread.sleep(600); sink += Runtime.getRuntime().totalMemory(); while (true) sink++; }
            case "init" -> sink += HangInit.value;
            default -> throw new IllegalArgumentException(name);
        }
    }

    static class HangInit {
        static int value;
        static { while (!never) sink++; }
    }

    static Thread start(Body b) {
        Thread t = new Thread(() -> {
            try {
                b.run();
            } catch (Exception e) {
                System.out.println("unexpected " + e);
            }
        });
        t.start();
        return t;
    }

    public static void main(String[] args) throws Exception {
        for (String name : args) {
            if (name.equals("main")) {
                System.out.println("ready");
                while (true) sink++;
            }
            start(() -> body(name));
        }
        Thread.sleep(args.length > 3 ? 500 : 100);
        System.out.println("ready");
        for (String name : args) {
            if (name.equals("exit")) System.exit(7);
            if (name.equals("return")) return;
        }
    }
}
