package gopher.nms;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertTrue;

import org.junit.jupiter.api.Test;

class InternalsTest {
    @Test
    void filesForOtherSystemsAreOtherLibraries() {
        assertEquals("guava", Internals.artifactOf("guava-33.8.0.jar"));
        assertEquals("log4j-slf4j2-impl", Internals.artifactOf("log4j-slf4j2-impl-2.26.0.jar"));
        assertEquals("netty-epoll-linux-x86_64", Internals.artifactOf("netty-epoll-4.2.19.Final-linux-x86_64.jar"));
        assertEquals("netty-epoll-linux-aarch_64", Internals.artifactOf("netty-epoll-4.2.19.Final-linux-aarch_64.jar"));
    }

    @Test
    void whatIsMissingIsSeenBehindOtherFailures() {
        Throwable missing = new IllegalStateException("no units", new ExceptionInInitializerError(new RuntimeException(
                new ClassNotFoundException("net.minecraft.world.entity.Entity"))));
        assertTrue(Internals.isWant(missing));
        assertTrue(Internals.isWant(new NoClassDefFoundError("org/bukkit/craftbukkit/CraftServer")));
        assertFalse(Internals.isWant(new RuntimeException("net.minecraft.world.entity.Entity")));
        assertFalse(Internals.isWant(new NoClassDefFoundError("net/luckperms/api/LuckPerms")));
    }
}
