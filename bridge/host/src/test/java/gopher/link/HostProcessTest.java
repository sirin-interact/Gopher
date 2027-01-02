package gopher.link;

import static org.junit.jupiter.api.Assertions.assertAll;
import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.junit.jupiter.api.Assertions.fail;

import gopher.gen.Err;
import gopher.gen.In;
import gopher.gen.Layout;
import gopher.gen.OpException;
import gopher.gen.Out;
import gopher.gen.Vec;
import gopher.testing.HostRun;
import gopher.value.nbt.Compound;
import gopher.value.nbt.NbtWriter;
import java.io.IOException;
import java.lang.foreign.Arena;
import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.nio.ByteBuffer;
import java.nio.channels.FileChannel;
import java.nio.channels.ServerSocketChannel;
import java.nio.channels.SocketChannel;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.nio.file.StandardOpenOption;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import java.util.concurrent.TimeUnit;
import java.util.function.Consumer;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.io.TempDir;

/** The process as the core starts it: handshake, all control calls, and the ways in which it ends. */
class HostProcessTest {
    private static final int CONSOLE = -2;
    private static final int ALICE = 7;
    private static final int STATE = 105;
    private static final int COMMANDS = 106;
    private static final int SETTINGS = 108;
    private static final int MESSAGE = 122;
    private static final int WORLD_FIELD = 223;
    private static final int LIST = 343;
    private static final String TOKEN = "00112233445566778899aabbccddeeff";

    @TempDir
    Path folder;

    private final Arena arena = Arena.ofShared();
    private Process process;
    private FakeCore core;
    private final List<String> heard = new ArrayList<>();
    private Path log;

    @BeforeEach
    void start() throws IOException, InterruptedException {
        String version = HostRun.versions().getFirst();
        Files.createDirectories(folder.resolve("plugins"));
        Files.copy(HostRun.BUILD.resolve("testPlugins/plain.jar"), folder.resolve("plugins/plain.jar"));
        log = folder.resolve("log.txt");
        Path file = Files.createTempFile(folder, "region", "");
        Region region;
        try (FileChannel channel = FileChannel.open(file, StandardOpenOption.READ, StandardOpenOption.WRITE)) {
            region = FakeCore.format(channel.map(
                    FileChannel.MapMode.READ_WRITE, 0, FakeCore.SIZE, arena), 50_000);
        }
        try (ServerSocketChannel door = ServerSocketChannel.open()
                .bind(new InetSocketAddress(InetAddress.getLoopbackAddress(), 0))) {
            String host = System.getProperty("gopher.test.host");
            ProcessBuilder builder = new ProcessBuilder(
                    Path.of(System.getProperty("java.home"), "bin", "java").toString(), "-Xmx512m",
                    "-cp", host, ProcessLauncher.class.getName(), host,
                    HostRun.BUILD.resolve("classpaths").resolve(version + ".txt").toString());
            builder.environment().put("GOPHER_REGION", file.toString());
            builder.environment().put("GOPHER_DOOR", "tcp:" + ((InetSocketAddress) door.getLocalAddress()).getPort());
            builder.environment().put("GOPHER_TOKEN", TOKEN);
            process = builder.directory(folder.toFile()).redirectErrorStream(true).redirectOutput(log.toFile()).start();
            core = new FakeCore(region, greeted(visitor(door), 0), greeted(visitor(door), 1));
        }
        In hello = core.main.read();
        assertEquals(Layout.HELLO, core.main.kind);
        assertEquals(Layout.SCHEMA, hello.i64());
    }

    /** A process that has ended connects to nobody, and says in its log why. */
    private SocketChannel visitor(ServerSocketChannel door) throws IOException, InterruptedException {
        door.configureBlocking(false);
        long until = System.nanoTime() + TimeUnit.MINUTES.toNanos(2);
        SocketChannel socket;
        while ((socket = door.accept()) == null) {
            if (process.waitFor(5, TimeUnit.MILLISECONDS) || System.nanoTime() > until) {
                fail("the process does not connect:\n" + Files.readString(log));
            }
        }
        return socket;
    }

    private static Doorbell greeted(SocketChannel socket, int channel) throws IOException {
        ByteBuffer greeting = ByteBuffer.allocate(17);
        while (greeting.hasRemaining()) {
            assertTrue(socket.read(greeting) >= 0, "the process has hung up");
        }
        assertEquals(channel, greeting.get(16));
        return FakeCore.doorbell(socket);
    }

    @AfterEach
    void stop() throws InterruptedException, IOException {
        if (process != null) {
            process.destroyForcibly().waitFor();
        }
        if (core != null) {
            core.close();
        }
        arena.close();
    }

    private In call(int number, Consumer<Out> arguments) {
        return core.exchange(Layout.CALL, number, arguments, this::answer);
    }

    /** The ops that the host needs for this test. */
    private void answer(int op, In in, Out result) {
        switch (op) {
            case STATE -> result.bytes(NbtWriter.network(Compound.of("maxPlayers", 20)));
            case SETTINGS -> TestRegion.settings(result, Map.of("maxPlayers", 20));
            case COMMANDS, LIST -> result.i32(0);
            case MESSAGE -> {
                in.i32();
                heard.add(new String(in.bytes(), StandardCharsets.UTF_8));
            }
            case WORLD_FIELD -> {
                in.i32();
                in.str();
                result.bytes(NbtWriter.network((byte) 0));
            }
            default -> throw new OpException(Err.UNSUPPORTED, "no op " + op + " in this test");
        }
    }

    private void note(int number, Consumer<Out> arguments) throws IOException {
        Out out = new Out();
        arguments.accept(out);
        core.main.write(Layout.ONEWAY, number, 0, out);
    }

    private void boot() throws IOException {
        byte[] pack = Files.readAllBytes(HostRun.pack(HostRun.versions().getFirst(), folder));
        call(1, out -> {
            out.bytes(pack);
            out.str(folder.toString());
            out.str(HostRun.versions().getFirst());
        });
        assertEquals(List.of("PlainPlugin"), call(2, out -> { }).list(In::str));
        call(3, out -> out.bool(false));
        call(9, out -> {
            out.i32(0);
            out.str("minecraft:overworld");
            out.str("world");
            out.uuid(new UUID(1, 2));
            out.u8(0);
            out.i32(-64);
            out.i32(320);
            out.i64(5);
            out.i32(63);
        });
        call(3, out -> out.bool(true));
    }

    private boolean command(int sender, String line) {
        return call(6, out -> {
            out.i32(sender);
            out.str(line);
        }).bool();
    }

    @Test
    void servesTheCallsOfTheCoreAndEndsWhenAsked() throws Exception {
        boot();
        note(11, HostProcessTest::alice);
        assertTrue(command(CONSOLE, "plain from the console"));
        assertTrue(command(ALICE, "/plain from Alice"));
        assertEquals(false, command(ALICE, "nothing"));
        assertEquals(List.of("Alice"), call(7, out -> {
            out.i32(ALICE);
            out.str("plain A");
        }).list(In::str));
        call(4, out -> out.i64(3));
        core.async.write(Layout.ONEWAY, 14, 0, new Out());
        OpException unknown = assertThrows(OpException.class, () -> call(99, out -> { }));
        assertTrue(unknown.getMessage().contains("unknown call 99"), unknown::getMessage);

        call(5, out -> { });
        long before = System.nanoTime();
        process.getOutputStream().close();
        assertTrue(process.waitFor(20, TimeUnit.SECONDS), "the process has to end");
        String output = Files.readString(log);
        assertAll(
                () -> assertEquals(0, process.exitValue(), output),
                () -> assertTrue(System.nanoTime() - before < TimeUnit.SECONDS.toNanos(3), "within the time the core gives"),
                () -> assertTrue(output.contains("CHECK command=plain [from, the, console]"), output),
                () -> assertTrue(heard.stream().anyMatch(text -> text.contains("CHECK command=plain [from, Alice]")), output),
                () -> assertTrue(output.contains("Threads of the plugin host:"), output),
                () -> assertTrue(output.contains("CHECK stopping=true"), output));
    }

    /** A PlayerInfo, field by field, because only the core writes them. */
    private static void alice(Out out) {
        out.i32(ALICE);
        out.uuid(new UUID(3, 4));
        out.i32(0);
        out.i32(0);
        out.vec(new Vec(0, 64, 0));
        out.f32(0);
        out.f32(0);
        out.vec(new Vec(0, 0, 0));
        out.i32(0);
        out.bool(false);
        out.str("Alice");
        out.uuid(new UUID(3, 4));
        out.str("Alice");
        out.i32(0);
        out.str("en_us");
        out.u8(0);
        out.str("127.0.0.1");
        out.i64(0);
        out.i64(0);
    }

    @Test
    void endsAtOnceWhenTheCoreIsGone() throws Exception {
        boot();
        process.getOutputStream().close();
        assertTrue(process.waitFor(5, TimeUnit.SECONDS), "an orphan must not go on");
        assertEquals(72, process.exitValue());
    }
}
