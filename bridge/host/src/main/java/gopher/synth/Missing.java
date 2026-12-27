package gopher.synth;

import io.papermc.paper.plugin.provider.classloader.ConfiguredPluginClassLoader;
import java.lang.reflect.Array;
import java.util.Collection;
import java.util.Collections;
import java.util.Iterator;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.OptionalDouble;
import java.util.OptionalInt;
import java.util.OptionalLong;
import java.util.Set;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.ConcurrentSkipListMap;
import java.util.concurrent.atomic.LongAdder;
import java.util.function.Consumer;
import net.kyori.adventure.text.Component;

/** Answers API methods nobody implemented: a neutral value where that is honest, an exception where it would mislead. */
public final class Missing {
    private static final StackWalker STACK = StackWalker.getInstance(StackWalker.Option.RETAIN_CLASS_REFERENCE);
    private static final Set<String> NEVER_NEUTRAL =
            Set.of("canSee", "hasPermission", "isPermissionSet", "isBanned", "isOp", "isWhitelisted");
    private static final List<String> QUESTIONS = List.of("is", "has", "can", "should", "was", "are", "does", "get",
            "contains", "allows", "matches", "equals", "supports", "will", "use", "show");
    private static final Map<Class<?>, Object> NEUTRAL = Map.ofEntries(
            Map.entry(String.class, ""),
            Map.entry(Optional.class, Optional.empty()),
            Map.entry(OptionalInt.class, OptionalInt.empty()),
            Map.entry(OptionalLong.class, OptionalLong.empty()),
            Map.entry(OptionalDouble.class, OptionalDouble.empty()),
            Map.entry(Map.class, Map.of()),
            Map.entry(Set.class, Set.of()),
            Map.entry(List.class, List.of()),
            Map.entry(Collection.class, List.of()),
            Map.entry(Iterable.class, List.of()),
            Map.entry(Iterator.class, Collections.emptyIterator()),
            Map.entry(Component.class, Component.empty()),
            Map.entry(CompletableFuture.class,
                    CompletableFuture.failedFuture(new UnsupportedOperationException("not implemented by Gopher yet"))));
    private static final int ALWAYS_INSPECTED = 64;
    private static final int SAMPLE_MASK = 4095;

    private static final Map<String, LongAdder> HITS = new ConcurrentSkipListMap<>();
    private static volatile Consumer<String> reporter = line -> {};
    private static volatile boolean strict;

    private Missing() {}

    public static void configure(Consumer<String> reporter, boolean alwaysThrow) {
        Missing.reporter = reporter;
        strict = alwaysThrow;
    }

    /** Number of calls per method and caller, for the calls that were inspected. */
    public static Map<String, LongAdder> hits() {
        return Collections.unmodifiableMap(HITS);
    }

    /** One unimplemented method. Linked once per generated class and method. */
    static final class Method {
        private final String description;
        private final Object value;
        private final boolean fails;
        private final String outcome;
        private int calls;

        Method(MethodRef ref, boolean nullable) {
            description = ref.toString();
            value = neutral(ref.returnType());
            boolean noHonestValue = value == null && !nullable && !ref.returnType().isPrimitive();
            fails = noHonestValue || misleads(ref);
            outcome = value == null && !ref.returnType().isPrimitive() ? "null" : "neutral";
        }

        Object call() {
            boolean fails = this.fails || strict;
            int call = calls++;
            if (call < ALWAYS_INSPECTED || (call & SAMPLE_MASK) == 0) {
                report(fails ? "throws" : outcome);
            }
            if (fails) {
                throw new UnsupportedOperationException("Gopher does not implement " + description + " yet");
            }
            return value;
        }

        private void report(String result) {
            String line = description + " [" + caller() + "] -> " + result;
            LongAdder counter = new LongAdder();
            LongAdder earlier = HITS.putIfAbsent(line, counter);
            (earlier == null ? counter : earlier).increment();
            if (earlier == null) {
                reporter.accept("[missing] " + line);
            }
        }
    }

    static boolean misleads(MethodRef ref) {
        if (ref.returnType() != boolean.class) {
            return false;
        }
        return NEVER_NEUTRAL.contains(ref.name()) || QUESTIONS.stream().noneMatch(ref.name()::startsWith);
    }

    private static String caller() {
        return STACK.walk(frames -> frames
                .map(StackWalker.StackFrame::getDeclaringClass)
                .filter(type -> type.getClassLoader() instanceof ConfiguredPluginClassLoader)
                .findFirst()
                .map(type -> ((ConfiguredPluginClassLoader) type.getClassLoader()).getConfiguration().getName()
                        + " at " + type.getName())
                .orElse("host"));
    }

    static Object neutral(Class<?> type) {
        if (type.isArray()) {
            return Array.newInstance(type.componentType(), 0);
        }
        return NEUTRAL.get(type);
    }
}
