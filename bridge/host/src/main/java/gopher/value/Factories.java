package gopher.value;

import gopher.boot.HostContext;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;
import java.util.function.Function;
import java.util.function.Supplier;

/** Makes objects for types of the API. The class behind a type is only generated and looked up for the first one. */
public final class Factories {
    private final Map<Class<?>, Supplier<Object>> known = new ConcurrentHashMap<>();
    private final Function<Class<?>, Class<?>> implementation;

    public Factories(Function<Class<?>, Class<?>> implementation) {
        this.implementation = implementation;
    }

    public Object create(Class<?> type) {
        Supplier<Object> factory = known.get(type);
        if (factory == null) {
            factory = HostContext.current().synthesizer().factory(implementation.apply(type));
            known.put(type, factory);
        }
        return factory.get();
    }
}
