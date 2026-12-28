package gopher.adapter;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertSame;
import static org.junit.jupiter.api.Assertions.assertThrows;

import java.util.OptionalInt;
import org.junit.jupiter.api.Test;

class ShapesTest {
    /** Stands for a type that only the plugin has. */
    public record Theirs(String name) {}

    public interface Shape<T> {
        Theirs named(String name, long number, Theirs other);

        OptionalInt number(Theirs value);

        OptionalInt number(String text);

        T any(T value);

        default String kept() {
            return "default";
        }

        default boolean replaced(int count, double share, Theirs value) {
            return false;
        }

        void unknown(Theirs value);

        static int constant() {
            return 1;
        }
    }

    /** Knows nothing of Theirs. */
    public static class Ours {
        public Object named(String name, long number, Object other) {
            return other == null ? new Theirs(name + number) : other;
        }

        public OptionalInt number(Object value) {
            return OptionalInt.of(1);
        }

        public OptionalInt number(String text) {
            return OptionalInt.of(2);
        }

        public Object any(Object value) {
            return value;
        }

        public boolean replaced(int count, double share, Object value) {
            return count == 3 && share == 0.5 && value instanceof Theirs;
        }
    }

    @Test
    @SuppressWarnings("unchecked")
    void ourMethodsAnswerForTheInterfaceOfAPlugin() throws ReflectiveOperationException {
        Class<? extends Ours> type = Shapes.implement(Shape.class, Ours.class, "Shaped");
        assertSame(type, Class.forName(Shape.class.getPackageName() + ".Shaped", false, Shape.class.getClassLoader()));
        Shape<String> shape = (Shape<String>) type.getConstructor().newInstance();
        Theirs value = new Theirs("a");
        assertSame(value, shape.named("b", 1, value));
        assertEquals(new Theirs("b7"), shape.named("b", 7, null));
        assertEquals(1, shape.number(value).getAsInt());
        assertEquals(2, shape.number("text").getAsInt());
        assertEquals("c", shape.any("c"));
        assertEquals("default", shape.kept());
        assertEquals(true, shape.replaced(3, 0.5, value));
        assertEquals("this server cannot do unknown",
                assertThrows(UnsupportedOperationException.class, () -> shape.unknown(value)).getMessage());
    }
}
