package gopher.nms;

import static org.junit.jupiter.api.Assertions.assertEquals;

import org.junit.jupiter.api.Test;

class InternalsTest {
    @Test
    void filesForOtherSystemsAreOtherLibraries() {
        assertEquals("guava", Internals.artifactOf("guava-33.8.0.jar"));
        assertEquals("log4j-slf4j2-impl", Internals.artifactOf("log4j-slf4j2-impl-2.26.0.jar"));
        assertEquals("netty-epoll-linux-x86_64", Internals.artifactOf("netty-epoll-4.2.19.Final-linux-x86_64.jar"));
        assertEquals("netty-epoll-linux-aarch_64", Internals.artifactOf("netty-epoll-4.2.19.Final-linux-aarch_64.jar"));
    }
}
