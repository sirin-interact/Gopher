package gopher.synth;

import java.lang.invoke.MethodHandle;
import java.lang.invoke.MethodHandles;
import java.lang.invoke.MethodType;
import java.util.List;
import java.util.Map;
import org.jspecify.annotations.Nullable;

/** Types for the generator to implement. */
public final class Shapes {
    private Shapes() {}

    public interface Animal {
        String name();

        int legs();

        @Nullable Object owner();

        Object friend();

        List<String> toys();

        boolean feed(String food);

        boolean isTame();

        long age();

        void rename(String name);

        default String sound() {
            return "nothing";
        }
    }

    public interface Louder extends Animal {
        @Override
        String sound();
    }

    /** Written for another version of the interface: other return types, wider parameters. */
    public abstract static class Dog implements Animal {
        private String name = "Rex";

        public CharSequence title() {
            return "a dog";
        }

        public StringBuilder friend(Object unused) {
            return new StringBuilder("cat");
        }

        @Override
        public String name() {
            return name;
        }

        @Override
        public void rename(String name) {
            this.name = name;
        }

        public abstract String field$tag();

        public abstract void field$tag(String tag);
    }

    public interface Titled {
        String title();

        Object friend(String who);
    }

    public static final class DogFallbacks {
        private DogFallbacks() {}

        public static String name(Object self) {
            return "the dog has one of its own";
        }

        public static int legs(Object self) {
            return 4;
        }
    }

    public static final class AnimalTraits {
        private AnimalTraits() {}

        public static Integer legs(Object self) {
            return HostObject.stateOf(self);
        }

        public static String sound(Animal self) {
            return "loud " + self.legs();
        }

        public static String toString(Object self) {
            return "generated";
        }
    }

    /** Answers from a map in which the method name is the key. */
    public static final class MapBody {
        private MapBody() {}

        public static MethodHandle bind(MethodRef method) throws ReflectiveOperationException {
            return MethodHandles.insertArguments(MethodHandles.lookup().findStatic(MapBody.class, "answer",
                    MethodType.methodType(Object.class, MethodRef.class, Object.class, Object[].class)), 0, method);
        }

        public static Object answer(MethodRef method, Object self, Object[] arguments) {
            Map<String, Object> values = HostObject.stateOf(self);
            return arguments.length == 0 ? values.get(method.name()) : values.put(method.name(), arguments[0]);
        }
    }

    public sealed interface Closed permits Closed.Only {
        record Only() implements Closed {}
    }

    interface Hidden {
        static int nothing(Object self) {
            return 0;
        }
    }
}
