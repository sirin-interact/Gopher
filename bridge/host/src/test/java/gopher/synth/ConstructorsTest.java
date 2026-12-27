package gopher.synth;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertThrows;

import java.lang.invoke.MethodHandle;
import java.lang.invoke.MethodType;
import org.junit.jupiter.api.Test;

class ConstructorsTest {
    /** An event of an old version. */
    public record Hit(String target, Integer by, double damage) {
        public Hit(String target) {
            this(target, 0, 0);
        }
    }

    /** The same event after it gained a parameter in the middle. */
    public record SourcedHit(String target, Thread source, Integer by, double damage) {}

    public record Pair(Number first, Integer second) {}

    private static MethodHandle hit(Class<?> event) {
        return Constructors.of(MethodType.methodType(event, String.class, Thread.class, Integer.class, double.class));
    }

    @Test
    void argumentsThatAVersionDoesNotTakeAreDropped() throws Throwable {
        Thread source = Thread.currentThread();
        assertEquals(new Hit("a", 7, 2.5), (Hit) hit(Hit.class).invokeExact("a", source, (Integer) 7, 2.5));
        assertEquals(new SourcedHit("a", source, 7, 2.5),
                (SourcedHit) hit(SourcedHit.class).invokeExact("a", source, (Integer) 7, 2.5));
    }

    @Test
    void exactTypesWinOverThoseThatHaveToBeCast() throws Throwable {
        MethodHandle pair = Constructors.of(MethodType.methodType(Pair.class, Object.class, Number.class, Integer.class));
        assertEquals(new Pair(2.5, 3), (Pair) pair.invokeExact((Object) "ignored", (Number) 2.5, (Integer) 3));
    }

    @Test
    void impossibleRequestsAreRefused() {
        MethodType offered = MethodType.methodType(Pair.class, String.class);
        String message = assertThrows(IllegalArgumentException.class, () -> Constructors.of(offered)).getMessage();
        assertEquals("no constructor finds its parameters in (String)Pair", message);
    }
}
