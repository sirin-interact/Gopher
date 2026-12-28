package gopher.nms;

import java.lang.reflect.InvocationHandler;
import java.lang.reflect.Proxy;
import java.util.Map;

/** Answers for an official interface that nothing here implements: a few known values, and nothing for the rest. */
final class Stand {
    /** A value that depends on the arguments. */
    interface Reply {
        Object to(Object[] arguments);
    }

    private static final Map<Class<?>, Object> NOTHING = Map.of(boolean.class, false, int.class, 0, long.class, 0L,
            float.class, 0F, double.class, 0D, byte.class, (byte) 0, short.class, (short) 0, char.class, (char) 0);

    private Stand() {}

    static Object in(Class<?> type, Map<String, Object> answers) {
        return Proxy.newProxyInstance(type.getClassLoader(), new Class<?>[] {type}, (self, method, arguments) -> {
            Object answer = answers.get(method.getName());
            if (answer != null) {
                return answer instanceof Reply reply ? reply.to(arguments) : answer;
            }
            if (method.isDefault()) {
                return InvocationHandler.invokeDefault(self, method, arguments);
            }
            return switch (method.getName()) {
                case "toString" -> "empty " + type.getSimpleName();
                case "hashCode" -> System.identityHashCode(self);
                case "equals" -> self == arguments[0];
                default -> NOTHING.get(method.getReturnType());
            };
        });
    }
}
