package gopher.nms;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertSame;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;

import gopher.relink.Relinker;
import gopher.synth.ClassIndex;
import io.netty.channel.ChannelHandler;
import io.netty.channel.ChannelHandlerContext;
import io.netty.channel.ChannelInboundHandler;
import io.netty.channel.ChannelOutboundHandler;
import io.netty.channel.ChannelOutboundHandlerAdapter;
import io.netty.channel.ChannelPipeline;
import io.netty.channel.ChannelPipelineException;
import io.netty.channel.embedded.EmbeddedChannel;
import java.io.IOException;
import java.io.UncheckedIOException;
import java.lang.classfile.ClassFile;
import java.lang.constant.ClassDesc;
import java.lang.reflect.Proxy;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.List;
import java.util.function.Function;
import java.util.jar.JarEntry;
import java.util.jar.JarOutputStream;
import java.util.logging.Logger;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.io.TempDir;

class WatchedPipelineTest {
    @TempDir
    Path folder;

    private static ChannelHandler plugin(Class<? extends ChannelHandler> role) {
        ClassLoader loader = new ClassLoader(WatchedPipelineTest.class.getClassLoader()) {};
        return (ChannelHandler) Proxy.newProxyInstance(loader, new Class<?>[] {role}, (self, method, args) -> null);
    }

    public static class Observer {
        public static ChannelPipeline direct(ChannelHandlerContext context) {
            return context.pipeline();
        }

        public static ChannelPipeline reference(ChannelHandlerContext context) {
            Function<ChannelHandlerContext, ChannelPipeline> get = ChannelHandlerContext::pipeline;
            return get.apply(context);
        }
    }

    private static byte[] resource(String name) {
        // Only the presence of the server type is needed to exercise plugin linking.
        if (name.equals("net.minecraft.server.MinecraftServer")) {
            return ClassFile.of().build(ClassDesc.of(name), ignored -> {});
        }
        try (var in = Observer.class.getResourceAsStream('/' + name.replace('.', '/') + ".class")) {
            return in == null ? null : in.readAllBytes();
        } catch (IOException e) {
            throw new UncheckedIOException(e);
        }
    }

    private static Class<?> linkObserver(Path file) throws IOException {
        String name = Observer.class.getName();
        String path = name.replace('.', '/') + ".class";
        byte[] original = resource(name);
        try (var jar = new JarOutputStream(Files.newOutputStream(file))) {
            jar.putNextEntry(new JarEntry(path));
            jar.write(original);
        }
        var linker = new Relinker(new ClassIndex(WatchedPipelineTest::resource), file, false, true, Logger.getAnonymousLogger());
        byte[] linked = linker.process(path, original);
        return new ClassLoader(Observer.class.getClassLoader()) {
            Class<?> define() {
                return defineClass(name, linked, 0, linked.length);
            }
        }.define();
    }

    @Test
    void contextChangesReachThePlayerWatcher() throws Exception {
        Class<?> observer = linkObserver(folder.resolve("observer.jar"));
        var player = new PlayerChannel(null, null, null, null);
        var direct = player.direct();
        direct.addLast("encoder", new ChannelOutboundHandlerAdapter());
        direct.addLast("reader", plugin(ChannelInboundHandler.class));
        List<Boolean> needsObjects = new ArrayList<>();
        player.onPipelineChange(() -> needsObjects.add(WatchedPipeline.inspect(direct).objects()));
        var get = observer.getMethod("direct", ChannelHandlerContext.class);
        ChannelPipeline context = (ChannelPipeline) get.invoke(null, direct.context("reader"));
        assertSame(player.pipeline(), context);
        assertSame(context, observer.getMethod("reference", ChannelHandlerContext.class).invoke(null, direct.context("reader")));
        context.addAfter("encoder", "late", plugin(ChannelOutboundHandler.class));
        context.replace("late", "new", plugin(ChannelInboundHandler.class));
        context.replace("new", "late", plugin(ChannelOutboundHandler.class));
        context.remove("late");
        assertEquals(List.of(true, false, true, false), needsObjects);

        EmbeddedChannel other = new EmbeddedChannel(new ChannelOutboundHandlerAdapter());
        try {
            assertSame(other.pipeline(), get.invoke(null, other.pipeline().firstContext()));
        } finally {
            other.finishAndReleaseAll();
        }
    }

    @Test
    void failedBulkChangeStillReportsInstalledHandlers() {
        EmbeddedChannel channel = new EmbeddedChannel();
        try {
            ChannelPipeline direct = channel.pipeline();
            direct.addLast("encoder", new ChannelOutboundHandlerAdapter());
            var once = new ChannelOutboundHandlerAdapter();
            direct.addLast("once", once);
            List<Boolean> states = new ArrayList<>();
            ChannelPipeline watched = WatchedPipeline.of(direct, () -> states.add(WatchedPipeline.inspect(direct).objects()));

            // Netty keeps the first handler when the second cannot be shared.
            assertThrows(ChannelPipelineException.class, () -> watched.addLast(plugin(ChannelOutboundHandler.class), once));
            assertTrue(WatchedPipeline.inspect(direct).objects());
            assertEquals(List.of(true), states);
        } finally {
            channel.finishAndReleaseAll();
        }
    }

    @Test
    void aFailedRefreshKeepsTheOriginalPipelineError() {
        EmbeddedChannel channel = new EmbeddedChannel();
        try {
            var once = new ChannelOutboundHandlerAdapter();
            channel.pipeline().addLast(once);
            var failure = new IllegalStateException("refresh failed");
            ChannelPipeline watched = WatchedPipeline.of(channel.pipeline(), () -> { throw failure; });
            var error = assertThrows(ChannelPipelineException.class, () -> watched.addLast(new ChannelOutboundHandlerAdapter(), once));
            assertEquals(List.of(failure), List.of(error.getSuppressed()));
        } finally {
            channel.finishAndReleaseAll();
        }
    }

    @Test
    void selectsObjectDecodingOnlyForObserversOnTheObjectSide() {
        EmbeddedChannel channel = new EmbeddedChannel();
        try {
            ChannelPipeline direct = channel.pipeline();
            var none = new WatchedPipeline.Interest(false, false);
            var bytes = new WatchedPipeline.Interest(true, false);
            var objects = new WatchedPipeline.Interest(true, true);
            List<WatchedPipeline.Interest> states = new ArrayList<>();
            ChannelPipeline watched = WatchedPipeline.of(direct, () -> states.add(WatchedPipeline.inspect(direct)));
            assertSame(watched, watched.addLast("encoder", new ChannelOutboundHandlerAdapter()));
            watched.addLast("reader", plugin(ChannelInboundHandler.class));
            watched.addBefore("encoder", "bytes", plugin(ChannelOutboundHandler.class));
            watched.addAfter("encoder", "objects", plugin(ChannelOutboundHandler.class));
            watched.replace("encoder", "outbound_config", new ChannelOutboundHandlerAdapter());
            watched.remove("objects");
            watched.remove("bytes");
            watched.remove("reader");
            watched.names();
            assertEquals(List.of(none, bytes, bytes, objects, objects, bytes, bytes, none), states);
        } finally {
            channel.finishAndReleaseAll();
        }
    }
}
