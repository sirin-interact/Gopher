import java.io.File;
import java.io.FileInputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.List;
import java.util.concurrent.TimeUnit;

public class WinProcess {

    static void show(String label, Object value) {
        System.out.println(label + ": " + value);
    }

    static String read(InputStream in) throws IOException {
        return new String(in.readAllBytes(), StandardCharsets.UTF_8);
    }

    static Process start(String... command) throws IOException {
        return new ProcessBuilder(command).start();
    }

    public static void main(String[] args) throws Exception {
        Process p;

        p = start("cmd.exe", "/c", "echo hello");
        show("echo.out", read(p.getInputStream()).trim());
        show("echo.exit", p.waitFor());

        p = start("cmd.exe", "/c", "exit 7");
        show("exit.seven", p.waitFor());
        p = start("cmd.exe", "/c", "exit 0");
        show("exit.zero", p.waitFor());
        p = start("cmd.exe", "/c", "exit /b 255");
        show("exit.255", p.waitFor());

        p = new ProcessBuilder("cmd.exe", "/c", "echo out& echo err 1>&2").redirectErrorStream(true).start();
        show("merged.text", read(p.getInputStream()).replace("\r\n", "|").trim());
        show("merged.exit", p.waitFor());

        p = start("cmd.exe", "/c", "echo out& echo err 1>&2");
        show("apart.out", read(p.getInputStream()).trim());
        show("apart.err", read(p.getErrorStream()).trim());
        show("apart.exit", p.waitFor());

        p = new ProcessBuilder("cmd.exe", "/v:on", "/c", "set /p X=&echo got !X!").start();
        OutputStream os = p.getOutputStream();
        os.write("hello\r\n".getBytes(StandardCharsets.UTF_8));
        os.flush();
        os.close();
        show("pipe.in", read(p.getInputStream()).trim());
        show("pipe.exit", p.waitFor());

        ProcessBuilder b = new ProcessBuilder("cmd.exe", "/c", "echo %ROMA_WPT%");
        b.environment().put("ROMA_WPT", "changed");
        p = b.start();
        show("env.changed", read(p.getInputStream()).trim());
        show("env.exit", p.waitFor());
        b = new ProcessBuilder("cmd.exe", "/c", "if defined PATH (echo yes) else (echo no)");
        b.environment().remove("PATH");
        p = b.start();
        show("env.removed", read(p.getInputStream()).trim());
        p = start("cmd.exe", "/c", "if defined PATH (echo yes) else (echo no)");
        show("env.kept", read(p.getInputStream()).trim());

        File tmp = new File(System.getProperty("java.io.tmpdir"));
        p = new ProcessBuilder("cmd.exe", "/c", "cd").directory(tmp).start();
        show("dir.under", read(p.getInputStream()).contains(tmp.getAbsolutePath()));
        show("dir.exit", p.waitFor());

        try {
            start("no-such-program-xyz.exe");
            show("missing", "none");
        } catch (IOException e) {
            show("missing", e.getClass().getSimpleName());
        }

        p = start("cmd.exe", "/c", "ping -n 30 127.0.0.1 > nul");
        show("destroy.alive", p.isAlive());
        Thread.sleep(300);
        p.destroy();
        show("destroy.finished", p.waitFor(30, TimeUnit.SECONDS));
        show("destroy.alive2", p.isAlive());
        show("destroy.exit", p.exitValue());

        p = start("cmd.exe", "/c", "ping -n 30 127.0.0.1 > nul");
        show("timeout.first", p.waitFor(200, TimeUnit.MILLISECONDS));
        show("timeout.alive", p.isAlive());
        p.destroyForcibly();
        show("timeout.exited", p.waitFor(30, TimeUnit.SECONDS));
        show("timeout.again", p.waitFor(1, TimeUnit.SECONDS));

        p = start("cmd.exe", "/c", "exit 5");
        show("onexit.code", p.onExit().get().exitValue());

        File f = File.createTempFile("winprocess", ".out");
        p = new ProcessBuilder("cmd.exe", "/c", "echo filetest").redirectOutput(f).start();
        show("file.exit", p.waitFor());
        show("file.text", read(new FileInputStream(f)).trim());
        p = new ProcessBuilder("cmd.exe", "/c", "echo more").redirectOutput(ProcessBuilder.Redirect.appendTo(f)).start();
        show("append.exit", p.waitFor());
        show("append.text", read(new FileInputStream(f)).replace("\r\n", "|").trim());
        f.delete();

        p = start("cmd.exe", "/c", "for /l %i in (1,1,200) do @echo line%i");
        String[] lines = read(p.getInputStream()).trim().split("\r\n");
        show("big.lines", lines.length);
        show("big.last", lines[lines.length - 1]);
        show("big.exit", p.waitFor());

        show("current.alive", ProcessHandle.current().isAlive());
        show("current.parent", ProcessHandle.current().parent().isPresent());

        p = start("cmd.exe", "/c", "ping -n 30 127.0.0.1 > nul");
        Thread.sleep(300);
        show("children.count", p.toHandle().children().count() >= 1);
        show("child.parent", p.toHandle().children().findFirst().map(h -> h.parent().isPresent()).orElse(false));
        show("info.command", "cmd.exe".equals(p.toHandle().info().command().orElse("")));
        p.destroy();
        show("child.exited", p.waitFor(30, TimeUnit.SECONDS));

        List<Process> many = new ArrayList<>();
        for (int i = 0; i < 20; i++) {
            many.add(start("cmd.exe", "/c", "echo m" + i));
        }
        int ok = 0;
        for (int i = 0; i < many.size(); i++) {
            Process q = many.get(i);
            if (q.waitFor(30, TimeUnit.SECONDS) && q.exitValue() == 0 && read(q.getInputStream()).trim().equals("m" + i)) {
                ok++;
            }
        }
        show("many.ok", ok);
        show("many.alive", many.stream().filter(Process::isAlive).count());
    }
}