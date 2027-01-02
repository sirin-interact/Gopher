// Child processes: echo and cat, exit codes of sh, environment maps,
// redirects to files, a pipe between two processes, ProcessHandle of this
// process, destroy, and shutdown hooks whose output ends the program in a
// fixed order even though the hooks themselves run in parallel.
import java.io.File;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.util.List;
import java.util.Map;
import java.util.concurrent.CountDownLatch;

public class MoreProcess {
    static void ii(String label, long value) {
        System.out.println(label + ": " + value);
    }

    static void bl(String label, boolean value) {
        System.out.println(label + ": " + value);
    }

    static void str(String label, String value) {
        System.out.println(label + ": " + value);
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    static String read(InputStream in) throws IOException {
        byte[] all = in.readAllBytes();
        in.close();
        return new String(all, StandardCharsets.UTF_8);
    }

    static String text(File f) throws IOException {
        return new String(Files.readAllBytes(f.toPath()), StandardCharsets.UTF_8);
    }

    // Runs one command and returns the exit code and the trimmed output.
    static int run(String label, String... cmd) {
        try {
            Process p = new ProcessBuilder(cmd).start();
            String out = read(p.getInputStream()).trim();
            int code = p.waitFor();
            ii(label + ".code", code);
            str(label + ".out", out);
            return code;
        } catch (IOException e) {
            err(label, e);
            return -1;
        } catch (InterruptedException e) {
            err(label, e);
            return -1;
        }
    }

    static void echoAndCat() throws IOException, InterruptedException {
        run("echo.two", "echo", "hello", "world");
        run("echo.empty", "echo", "");
        run("echo.none", "echo");
        run("echo.flags", "echo", "-n", "x");
        Process cat = new ProcessBuilder("cat").start();
        OutputStream to = cat.getOutputStream();
        to.write("line one\nline two\n".getBytes(StandardCharsets.UTF_8));
        to.close();
        String out = read(cat.getInputStream());
        ii("cat.lines", out.split("\n").length);
        str("cat.last", out.trim());
        ii("cat.code", cat.waitFor());
        Process catEmpty = new ProcessBuilder("cat").start();
        catEmpty.getOutputStream().close();
        str("cat.emptyOut", read(catEmpty.getInputStream()));
        ii("cat.emptyCode", catEmpty.waitFor());
    }

    static void exitCodes() throws IOException, InterruptedException {
        int[] codes = {0, 1, 2, 7, 42, 100, 126, 127, 255};
        for (int c : codes) {
            Process p = new ProcessBuilder("sh", "-c", "exit " + c).start();
            int got = p.waitFor();
            ii("exit." + c, got);
        }
        run("exit.wraps", "sh", "-c", "exit 256");
        run("exit.wraps2", "sh", "-c", "exit 257");
        run("false", "false");
        run("true", "true");
        Process p = new ProcessBuilder("sh", "-c", "exit 42").start();
        ii("exit.handleCode", p.waitFor());
        bl("exit.handleExited", p.onExit().isDone());
        ii("exit.handleExitValue", p.exitValue());
        bl("exit.handleOfSame", ProcessHandle.of(p.pid()).orElse(null) == p.toHandle());
    }

    static void environment() throws IOException, InterruptedException {
        ProcessBuilder pb = new ProcessBuilder("sh", "-c", "printf \"%s-%s\" \"$MORE_ONE\" \"$MORE_TWO\"");
        Map<String, String> env = pb.environment();
        bl("env.sameMap", pb.environment() == env);
        env.clear();
        env.put("MORE_ONE", "1");
        env.put("MORE_TWO", "two words");
        String previous = env.put("MORE_ONE", "2");
        str("env.previous", previous);
        env.put("MORE_ONE", "1");
        Process p = pb.start();
        str("env.child", read(p.getInputStream()).trim());
        p.waitFor();
        bl("env.systemUnaffected", System.getenv("MORE_ONE") == null);
        ProcessBuilder pb2 = new ProcessBuilder("sh", "-c", "printf %s \"$HOME_SET\"");
        pb2.environment().put("HOME_SET", "set here");
        Process p2 = pb2.start();
        str("env.perBuilder", read(p2.getInputStream()).trim());
        p2.waitFor();
        ProcessBuilder pb3 = new ProcessBuilder("sh", "-c", "printf %s \"$MORE_ONE\"");
        pb3.environment().remove("MORE_ONE");
        Process p3 = pb3.start();
        str("env.removed", "[" + read(p3.getInputStream()).trim() + "]");
        p3.waitFor();
    }

    static void redirects(File dir) throws IOException, InterruptedException {
        File out = File.createTempFile("moreproc-out", ".txt", dir);
        File errFile = File.createTempFile("moreproc-err", ".txt", dir);
        File in = File.createTempFile("moreproc-in", ".txt", dir);
        File app = File.createTempFile("moreproc-app", ".txt", dir);
        Files.write(in.toPath(), "from a file\n".getBytes(StandardCharsets.UTF_8));
        Process p1 = new ProcessBuilder("sh", "-c", "printf written")
                .redirectOutput(ProcessBuilder.Redirect.to(out)).start();
        p1.waitFor();
        str("redirect.writeFile", text(out).trim());
        Process p2 = new ProcessBuilder("sh", "-c", "echo oops >&2")
                .redirectError(ProcessBuilder.Redirect.to(errFile)).start();
        p2.waitFor();
        str("redirect.writeErr", text(errFile).trim());
        Process p3 = new ProcessBuilder("cat").redirectInput(in).start();
        str("redirect.readIn", read(p3.getInputStream()).trim());
        p3.waitFor();
        Process p4 = new ProcessBuilder("sh", "-c", "printf line")
                .redirectOutput(ProcessBuilder.Redirect.appendTo(app)).start();
        p4.waitFor();
        Process p5 = new ProcessBuilder("sh", "-c", "printf \" more\"")
                .redirectOutput(ProcessBuilder.Redirect.appendTo(app)).start();
        p5.waitFor();
        str("redirect.appended", text(app).trim());
        Process p6 = new ProcessBuilder("sh", "-c", "printf x")
                .redirectOutput(ProcessBuilder.Redirect.INHERIT)
                .redirectError(ProcessBuilder.Redirect.INHERIT).start();
        p6.waitFor();
        ii("redirect.inheritCode", p6.exitValue());
        ProcessBuilder pb = new ProcessBuilder("sh", "-c", "true");
        pb.redirectOutput(out);
        ProcessBuilder.Redirect r = pb.redirectOutput();
        str("redirect.listType", r.type().name());
        bl("redirect.fileSet", r.file() != null);
    }

    static void pipes() throws IOException, InterruptedException {
        Process writer = new ProcessBuilder("sh", "-c", "printf 'pear\napple\nfig\n'").start();
        Process sorter = new ProcessBuilder("sh", "-c", "sort").start();
        Thread copy = new Thread(() -> {
            try {
                writer.getInputStream().transferTo(sorter.getOutputStream());
                sorter.getOutputStream().close();
            } catch (IOException e) {
                // the child ended first, nothing to report
            }
        });
        copy.start();
        String sorted = read(sorter.getInputStream());
        copy.join();
        ii("pipe.writerCode", writer.waitFor());
        ii("pipe.sorterCode", sorter.waitFor());
        str("pipe.sorted", sorted.replace("\n", ","));
        File pipeFile = File.createTempFile("moreproc-pipe", ".txt");
        Process feed = new ProcessBuilder("sh", "-c", "printf 'loud\nquiet\n'")
                .redirectOutput(ProcessBuilder.Redirect.to(pipeFile)).start();
        feed.waitFor();
        Process upper = new ProcessBuilder("sh", "-c", "tr a-z A-Z")
                .redirectInput(pipeFile).start();
        str("pipe.redirected", read(upper.getInputStream()).trim());
        ii("pipe.redirectedCode", upper.waitFor());
    }

    static void handlesAndDestroy() throws IOException, InterruptedException {
        ProcessHandle current = ProcessHandle.current();
        bl("handle.alive", current.isAlive());
        try {
            bl("handle.onExitPending", !current.onExit().isDone());
        } catch (RuntimeException e) {
            err("handle.onExit", e);
        }
        ii("handle.children", current.children().count());
        ii("handle.pidPositive", current.pid() > 0 ? 1 : 0);
        Process live = new ProcessBuilder("sh", "-c", "sleep 5").start();
        ProcessHandle child = live.toHandle();
        bl("child.aliveBefore", live.isAlive());
        bl("child.destroyReturns", child.destroy());
        int code = live.waitFor();
        ii("child.codeAfterDestroy", code);
        bl("child.aliveAfter", live.isAlive());
        bl("child.exited", live.onExit().isDone());
        bl("child.ofSame", ProcessHandle.of(live.pid()).orElse(null) == child);
        bl("child.destroyAgain", child.destroy());
        Process dead = new ProcessBuilder("true").start();
        dead.waitFor();
        bl("dead.alive", dead.isAlive());
        dead.destroy();
        bl("dead.stillDead", !dead.isAlive());
        bl("dead.forcibly", dead.destroyForcibly().isAlive());
        Process forced = new ProcessBuilder("sh", "-c", "sleep 5").start();
        ProcessHandle fh = forced.toHandle();
        forced.destroyForcibly();
        ii("forced.code", forced.waitFor());
        bl("forced.exited", forced.onExit().isDone());
    }

    static void streamsAndCommands() throws IOException, InterruptedException {
        Process p = new ProcessBuilder("sh", "-c", "printf a; printf b >&2").redirectErrorStream(true).start();
        str("stream.merged", read(p.getInputStream()).replace("\n", ","));
        p.waitFor();
        Process q = new ProcessBuilder("sh", "-c", "printf e >&2").start();
        str("stream.errOnly", read(q.getErrorStream()).trim());
        ii("stream.errCode", q.waitFor());
        Process r = new ProcessBuilder("sh", "-c", "printf done").start();
        str("stream.outOnly", read(r.getInputStream()).trim());
        r.waitFor();
        ProcessBuilder pb = new ProcessBuilder("sh", "-c", "true");
        List<String> cmd = pb.command();
        cmd.add("ignored");
        ii("command.size", cmd.size());
        bl("command.sameMap", pb.command() == cmd);
        cmd.set(0, "echo");
        str("command.set", cmd.get(0));
        Process s = new ProcessBuilder("sh", "-c", "printf x")
                .redirectError(ProcessBuilder.Redirect.INHERIT).start();
        s.waitFor();
        ii("command.startCode", s.exitValue());
        bl("command.notAlive", !s.isAlive());
    }

    static final CountDownLatch FIRST = new CountDownLatch(1);
    static final CountDownLatch SECOND = new CountDownLatch(1);

    static void shutdownHooks() {
        // The hooks run in parallel in an order the JVM chooses, so each one
        // waits for the previous, which makes the output order fixed.
        Runtime.getRuntime().addShutdownHook(new Thread(() -> {
            System.out.println("hook: one");
            FIRST.countDown();
        }));
        Runtime.getRuntime().addShutdownHook(new Thread(() -> {
            try {
                FIRST.await();
            } catch (InterruptedException e) {
                // the run ends anyway
            }
            System.out.println("hook: two");
            SECOND.countDown();
        }));
        Runtime.getRuntime().addShutdownHook(new Thread(() -> {
            try {
                SECOND.await();
            } catch (InterruptedException e) {
                // the run ends anyway
            }
            System.out.println("hook: three");
        }));
    }

    public static void main(String[] args) throws Exception {
        File dir = new File(System.getProperty("java.io.tmpdir"));
        echoAndCat();
        exitCodes();
        environment();
        redirects(dir);
        pipes();
        streamsAndCommands();
        handlesAndDestroy();
        System.out.println("main: done");
        shutdownHooks();
    }
}