package sceptic;

import java.lang.reflect.InvocationTargetException;
import java.lang.reflect.Method;
import java.util.Arrays;
import java.util.List;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;
import org.bukkit.Bukkit;

/** Asks the core itself, past everything that the server remembers of earlier answers. */
final class Truth {
    /** There is no such thing any more. */
    static final Object GONE = new Refusal("GONE");

    /** The core has no answer. */
    private record Refusal(String why) {}

    static boolean isRefusal(Object answer) {
        return answer instanceof Refusal;
    }

    private static final Map<String, Method> METHODS = new ConcurrentHashMap<>();

    private Truth() {}

    static Class<?> type(String name) {
        try {
            return Class.forName("gopher." + name, true, Bukkit.getServer().getClass().getClassLoader());
        } catch (ClassNotFoundException e) {
            throw new IllegalStateException(e);
        }
    }

    private static Method find(Class<?> type, String name, int arguments) {
        return METHODS.computeIfAbsent(type.getName() + '.' + name + arguments, ignored -> {
            for (Class<?> at = type; at != null; at = at.getSuperclass()) {
                for (Method method : at.getDeclaredMethods()) {
                    if (method.getName().equals(name) && method.getParameterCount() == arguments && !method.isBridge()) {
                        method.setAccessible(true);
                        return method;
                    }
                }
            }
            throw new IllegalStateException(type + " has no " + name);
        });
    }

    static Object invoke(Object target, String name, Object... arguments) {
        Class<?> type = target instanceof Class<?> itself ? itself : target.getClass();
        try {
            return find(type, name, arguments.length).invoke(target instanceof Class<?> ? null : target, arguments);
        } catch (InvocationTargetException e) {
            if (e.getCause() instanceof RuntimeException failure) {
                throw failure;
            }
            throw new IllegalStateException(e.getCause());
        } catch (IllegalAccessException e) {
            throw new IllegalStateException(e);
        }
    }

    static Object live(String part) {
        return invoke(type("live.Live"), part);
    }

    /** An op of the core. The answer is GONE for an entity that has left. */
    static Object ask(String op, Object... arguments) {
        try {
            return invoke(live("core"), op, arguments);
        } catch (RuntimeException e) {
            String code = codeOf(e);
            if (code.isEmpty()) {
                throw e;
            }
            return new Refusal(code);
        }
    }

    private static String codeOf(RuntimeException e) {
        try {
            return e.getClass().getField("code").get(e).toString();
        } catch (ReflectiveOperationException other) {
            return "";
        }
    }

    /** Two answers are the same when they read the same. */
    static String words(Object value) {
        return switch (value) {
            case null -> "null";
            case byte[] bytes -> Arrays.toString(bytes);
            case int[] numbers -> Arrays.toString(numbers);
            case List<?> list -> list.stream().map(Truth::words).toList().toString();
            case Record made -> Arrays.stream(made.getClass().getRecordComponents())
                    .map(part -> part.getName() + '=' + words(invoke(made, part.getName()))).toList().toString();
            default -> value.toString();
        };
    }
}
