// Proxies: java.lang.reflect.Proxy with several interfaces, default methods
// and exceptions thrown by the handler.
import java.lang.reflect.InvocationHandler;
import java.lang.reflect.InvocationTargetException;
import java.lang.reflect.Method;
import java.lang.reflect.Proxy;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;
import java.util.Locale;

/** Checked exception that the handler throws on purpose. */
class ProxiesBoom extends Exception {
    ProxiesBoom(String message) {
        super(message);
    }
}

public class Proxies {

    interface ProxiesNamed {
        String name();

        default String shout() {
            return name().toUpperCase(Locale.ROOT) + "!";
        }

        default String twice() {
            return name() + "/" + name();
        }

        static String helper() {
            return "static-helper";
        }
    }

    interface ProxiesCounter {
        int next();

        default int nextTwice() {
            next();
            return next();
        }
    }

    interface ProxiesBase extends ProxiesNamed {
        int size();

        default String baseDefault() {
            return "base:" + name();
        }
    }

    interface ProxiesDerived extends ProxiesBase {
        @Override
        default String baseDefault() {
            return "derived:" + name();
        }
    }

    interface ProxiesFailing {
        void boom() throws ProxiesBoom;

        void unchecked();

        void raw() throws Throwable;
    }

    interface ProxiesTypes {
        String echo(String value);

        int primitive();

        void nothing();

        Object maybe();

        int[] array(int[] values);

        long wide(long value);
    }

    interface ProxiesLeft {
        default String both() {
            return "left";
        }
    }

    interface ProxiesRight {
        default String both() {
            return "right";
        }
    }

    interface ProxiesGeneric<T> {
        T get();

        default int weight() {
            return get() == null ? 0 : 1;
        }
    }

    /** Records every call so the test can see how often the handler ran. */
    static class ProxiesHandler implements InvocationHandler {
        final List<String> calls = new ArrayList<>();
        int counter = 0;
        boolean useDefault;

        ProxiesHandler(boolean useDefault) {
            this.useDefault = useDefault;
        }

        @Override
        public Object invoke(Object proxy, Method method, Object[] args) throws Throwable {
            String call = method.getName() + "/" + (args == null ? 0 : args.length);
            calls.add(call);
            // Proxy classes forward default methods to the handler as well, so
            // the default body only runs when the handler asks for it.
            if (method.isDefault()) {
                if (useDefault) {
                    return InvocationHandler.invokeDefault(proxy, method, args);
                }
                return null;
            }
            switch (method.getName()) {
                case "name":
                    return "alpha";
                case "size":
                    return 4;
                case "echo":
                    return args[0] == null ? null : "echo(" + args[0] + ")";
                case "primitive":
                    return 42;
                case "nothing":
                    return null;
                case "maybe":
                    return null;
                case "array":
                    return args[0];
                case "wide":
                    return ((Long) args[0]) * 2L;
                case "get":
                    return "generic";
                case "next":
                    return counter++;
                case "both":
                    return "handler-both";
                case "boom":
                    throw new ProxiesBoom("handler-boom");
                case "unchecked":
                    throw new IllegalStateException("handler-illegal");
                case "raw":
                    throw new Error("handler-error");
                case "equals":
                    return proxy == args[0];
                case "hashCode":
                    return 7;
                case "toString":
                    return "proxied-text";
                default:
                    return null;
            }
        }
    }

    static void s(String label, Object value) {
        System.out.println(label + ": " + value);
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    interface MethodLookup {
        Method get() throws ReflectiveOperationException;
    }

    static Object call(String label, MethodLookup lookup, Object target, Object... args) {
        Method m;
        try {
            m = lookup.get();
        } catch (ReflectiveOperationException e) {
            err(label, e);
            return "lookup";
        }
        return call(label, m, target, args);
    }

    static Object call(String label, Method m, Object target, Object... args) {
        try {
            return m.invoke(target, args);
        } catch (InvocationTargetException e) {
            err(label, e.getCause());
            return "threw";
        } catch (ReflectiveOperationException e) {
            err(label, e);
            return "reflect";
        }
    }

    public static void main(String[] args) {
        basicCalls();
        proxyClassFacts();
        interfaceInheritance();
        defaultMethods();
        objectMethods();
        handlerExceptions();
        returnTypes();
        invokeDefault();
        defaultConflict();
        generics();
    }

    static void basicCalls() {
        ProxiesHandler handler = new ProxiesHandler(true);
        ProxiesNamed named = (ProxiesNamed) Proxy.newProxyInstance(
                Proxies.class.getClassLoader(),
                new Class<?>[] { ProxiesNamed.class }, handler);
        s("name.value", named.name());
        s("name.calls", handler.calls);
        handler.calls.clear();
        s("shout.value", named.shout());
        s("shout.calls", handler.calls);
        handler.calls.clear();
        s("twice.value", named.twice());
        s("twice.calls", handler.calls);
        s("static.interface", ProxiesNamed.helper());
        // The same interfaces give another proxy object with the same class.
        ProxiesNamed other = (ProxiesNamed) Proxy.newProxyInstance(
                Proxies.class.getClassLoader(),
                new Class<?>[] { ProxiesNamed.class }, handler);
        s("same.class", named.getClass() == other.getClass());
        s("same.instance", named == other);
        s("equals.self", named.equals(named));
        s("equals.other", named.equals(other));
        s("hash.equals", named.hashCode() == other.hashCode());
        s("hash.value", named.hashCode());
        s("toString.forwarded", named.toString());
        // A proxy of one interface is not a proxy of an unrelated one.
        s("is.instance.of.named", named instanceof ProxiesNamed);
        s("is.instance.of.counter", named instanceof ProxiesCounter);
        s("null.is.instance", null instanceof ProxiesNamed);
        handler.calls.clear();
        call("reflective.name", () -> ProxiesNamed.class.getMethod("name"), named);
        s("reflective.calls", handler.calls);
        call("reflective.shout", () -> ProxiesNamed.class.getMethod("shout"), named);
        s("reflective.shout.calls", handler.calls);
    }

    static void proxyClassFacts() {
        Class<?>[] ifaces = { ProxiesNamed.class, ProxiesCounter.class };
        Class<?> proxyClass = Proxy.getProxyClass(Proxies.class.getClassLoader(), ifaces);
        // The generated name carries a counter of its own, so only its shape is printed.
        s("proxyClass.name", proxyClass.getName().startsWith("jdk.proxy"));
        s("proxyClass.simple", proxyClass.getSimpleName().startsWith("$Proxy"));
        s("proxyClass.isProxy", Proxy.isProxyClass(proxyClass));
        s("proxyClass.isInterface", proxyClass.isInterface());
        s("proxyClass.superclass", proxyClass.getSuperclass().getName());
        s("proxyClass.interfaces", Arrays.toString(proxyClass.getInterfaces()));
        s("proxyClass.modifiers", Integer.toString(proxyClass.getModifiers()));
        Class<?> cached = Proxy.getProxyClass(Proxies.class.getClassLoader(), ifaces);
        s("proxyClass.cached", cached == proxyClass);
        Class<?> reordered = Proxy.getProxyClass(Proxies.class.getClassLoader(),
                new Class<?>[] { ProxiesCounter.class, ProxiesNamed.class });
        s("proxyClass.reordered", reordered == proxyClass);
        s("named.isProxy", Proxy.isProxyClass(ProxiesNamed.class));
        s("interfaces.count", proxyClass.getInterfaces().length);
        ProxiesHandler handler = new ProxiesHandler(true);
        ProxiesNamed named = (ProxiesNamed) Proxy.newProxyInstance(
                Proxies.class.getClassLoader(), ifaces, handler);
        s("proxy.instance.interfaces", Arrays.toString(named.getClass().getInterfaces()));
        s("proxy.instanceof.named", named instanceof ProxiesNamed);
        s("proxy.instanceof.counter", named instanceof ProxiesCounter);
        s("proxy.instanceof.derived", named instanceof ProxiesDerived);
        Method[] declared = proxyClass.getDeclaredMethods();
        s("declared.methods", declared.length);
        List<String> names = new ArrayList<>();
        for (Method m : declared) {
            names.add(m.getName() + ":" + describeModifiers(m));
        }
        java.util.Collections.sort(names);
        s("declared.sorted", names);
        // Listing the same interface twice is rejected.
        Class<?>[] duplicated = { ProxiesNamed.class, ProxiesNamed.class };
        try {
            Object dup = Proxy.newProxyInstance(
                    Proxies.class.getClassLoader(), duplicated, handler);
            s("duplicated.interfaces", dup.getClass().getInterfaces().length);
        } catch (IllegalArgumentException e) {
            err("duplicated.interfaces", e);
        }
        // An interface that extends another one may be listed next to it.
        Class<?>[] related = { ProxiesNamed.class, ProxiesDerived.class };
        ProxiesDerived relatedProxy = (ProxiesDerived) Proxy.newProxyInstance(
                Proxies.class.getClassLoader(), related, handler);
        s("related.interfaces", relatedProxy.getClass().getInterfaces().length);
        s("related.name", relatedProxy.name());
    }

    static void interfaceInheritance() {
        ProxiesHandler handler = new ProxiesHandler(true);
        ProxiesDerived derived = (ProxiesDerived) Proxy.newProxyInstance(
                Proxies.class.getClassLoader(),
                new Class<?>[] { ProxiesDerived.class }, handler);
        s("derived.name", derived.name());
        s("derived.size", derived.size());
        s("derived.baseDefault", derived.baseDefault());
        handler.calls.clear();
        // Only the direct interfaces are listed, the inherited ones come with them.
        s("derived.listed", derived.getClass().getInterfaces());
        s("derived.instanceof.base", derived instanceof ProxiesBase);
        Method baseDefault = null;
        for (Method m : derived.getClass().getMethods()) {
            if (m.getName().equals("baseDefault")) {
                baseDefault = m;
            }
        }
        s("derived.baseDefault.owner", baseDefault.getDeclaringClass().getSimpleName());
        s("derived.baseDefault.calls", handler.calls);
        ProxiesBase base = (ProxiesBase) Proxy.newProxyInstance(
                Proxies.class.getClassLoader(),
                new Class<?>[] { ProxiesBase.class }, handler);
        s("base.view.baseDefault", base.baseDefault());
        s("base.view.named", base instanceof ProxiesNamed);
        s("base.view.derived", base instanceof ProxiesDerived);
        handler.calls.clear();
        s("derived.name.again", derived.name());
        s("derived.calls.after", handler.calls);
    }

    static void defaultMethods() {
        ProxiesHandler handler = new ProxiesHandler(true);
        ProxiesCounter counter = (ProxiesCounter) Proxy.newProxyInstance(
                Proxies.class.getClassLoader(),
                new Class<?>[] { ProxiesCounter.class }, handler);
        s("counter.first", counter.next());
        s("counter.second", counter.next());
        s("counter.nextTwice", counter.nextTwice());
        s("counter.calls", handler.calls);
        handler.calls.clear();
        ProxiesNamed named = (ProxiesNamed) Proxy.newProxyInstance(
                Proxies.class.getClassLoader(),
                new Class<?>[] { ProxiesNamed.class, ProxiesCounter.class }, handler);
        s("both.defaults.twice", ((ProxiesNamed) named).twice());
        s("both.defaults.calls", handler.calls);
        Method shout = null;
        try {
            shout = named.getClass().getMethod("shout");
        } catch (NoSuchMethodException e) {
            s("both.defaults.shout", "missing");
        }
        if (shout != null) {
            s("both.defaults.shout.owner", shout.getDeclaringClass().getName());
            s("both.defaults.shout.isDefault", shout.isDefault());
            call("both.defaults.shout.invoke", shout, named);
        }
        handler.calls.clear();
        call("counter.next", () -> ProxiesCounter.class.getMethod("next"), counter);
        s("counter.reflective.calls", handler.calls);
        handler.calls.clear();
        call("counter.nextTwice", () -> ProxiesCounter.class.getMethod("nextTwice"), counter);
        s("counter.twice.calls", handler.calls);
        // A default method may throw, and the caller sees it directly.
        ProxiesHandler throwing = new ProxiesHandler(true) {
            @Override
            public Object invoke(Object proxy, Method method, Object[] args) throws Throwable {
                super.calls.add(method.getName());
                if (method.isDefault()) {
                    throw new UnsupportedOperationException("default-" + method.getName());
                }
                return super.invoke(proxy, method, args);
            }
        };
        ProxiesNamed throwingNamed = (ProxiesNamed) Proxy.newProxyInstance(
                Proxies.class.getClassLoader(),
                new Class<?>[] { ProxiesNamed.class }, throwing);
        call("throwing.shout", () -> ProxiesNamed.class.getMethod("shout"), throwingNamed);
        s("throwing.calls", ((ProxiesHandler) throwing).calls);
        // Without invokeDefault a default method reaches the handler and its
        // result is used as it is.
        ProxiesHandler plain = new ProxiesHandler(false);
        ProxiesNamed plainNamed = (ProxiesNamed) Proxy.newProxyInstance(
                Proxies.class.getClassLoader(),
                new Class<?>[] { ProxiesNamed.class }, plain);
        s("plain.shout", plainNamed.shout());
        s("plain.calls", plain.calls);
        call("plain.counter", () -> ProxiesCounter.class.getMethod("nextTwice"),
                Proxy.newProxyInstance(Proxies.class.getClassLoader(),
                        new Class<?>[] { ProxiesCounter.class }, plain));
    }

    static void objectMethods() {
        ProxiesHandler handler = new ProxiesHandler(true);
        ProxiesNamed one = (ProxiesNamed) Proxy.newProxyInstance(
                Proxies.class.getClassLoader(),
                new Class<?>[] { ProxiesNamed.class }, handler);
        ProxiesNamed two = (ProxiesNamed) Proxy.newProxyInstance(
                Proxies.class.getClassLoader(),
                new Class<?>[] { ProxiesNamed.class }, handler);
        handler.calls.clear();
        s("object.equals.self", one.equals(one));
        s("object.equals.other", one.equals(two));
        s("object.equals.string", one.equals("alpha"));
        s("object.equals.null", one.equals(null));
        s("object.hashCode", one.hashCode());
        s("object.toString", one.toString());
        s("object.calls", handler.calls);
        handler.calls.clear();
        call("object.equals.reflective",
                () -> Object.class.getMethod("equals", Object.class), one, two);
        s("object.equals.calls", handler.calls);
        handler.calls.clear();
        // Only Object methods reach the handler for free, the rest are declared.
        List<String> proxyNames = new ArrayList<>();
        for (Method m : Proxy.getProxyClass(Proxies.class.getClassLoader(),
                new Class<?>[] { ProxiesNamed.class }).getDeclaredMethods()) {
            proxyNames.add(m.getName() + ":" + describeModifiers(m));
        }
        java.util.Collections.sort(proxyNames);
        s("object.declared", proxyNames);
        handler.calls.clear();
        String viaList = java.util.List.of(one, two).toString();
        s("list.uses.toString", viaList);
        s("list.calls", handler.calls.size());
    }

    static void handlerExceptions() {
        ProxiesHandler handler = new ProxiesHandler(true);
        ProxiesFailing failing = (ProxiesFailing) Proxy.newProxyInstance(
                Proxies.class.getClassLoader(),
                new Class<?>[] { ProxiesFailing.class }, handler);
        try {
            failing.boom();
            s("boom.thrown", "no-error");
        } catch (ProxiesBoom e) {
            s("boom.thrown", e.getMessage());
        }
        s("boom.calls", handler.calls);
        handler.calls.clear();
        try {
            failing.unchecked();
            s("unchecked.thrown", "no-error");
        } catch (RuntimeException e) {
            s("unchecked.thrown", e.getMessage());
        }
        handler.calls.clear();
        try {
            failing.raw();
            s("raw.thrown", "no-error");
        } catch (Throwable e) {
            s("raw.thrown", e.getMessage());
        }
        s("raw.calls", handler.calls);
        handler.calls.clear();
        Method boom = null;
        try {
            boom = ProxiesFailing.class.getMethod("boom");
        } catch (NoSuchMethodException e) {
            s("boom.method", "missing");
        }
        if (boom != null) {
            s("boom.throws", Arrays.toString(boom.getExceptionTypes()));
            Object result = call("boom.reflective", boom, failing);
            s("boom.reflective.result", result);
        }
        // A checked exception that the method does not declare becomes an
        // IllegalArgumentException from the reflective call.
        Method size = null;
        try {
            size = ProxiesBase.class.getMethod("size");
        } catch (NoSuchMethodException e) {
            s("undeclared.method", "missing");
        }
        if (size != null) {
            ProxiesHandler bad = new ProxiesHandler(true) {
                @Override
                public Object invoke(Object proxy, Method method, Object[] args) throws Throwable {
                    throw new ProxiesBoom("undeclared-checked");
                }
            };
            ProxiesBase proxyBad = (ProxiesBase) Proxy.newProxyInstance(
                    Proxies.class.getClassLoader(),
                    new Class<?>[] { ProxiesBase.class }, bad);
            try {
                Method sized = proxyBad.getClass().getMethod("size");
                sized.invoke(proxyBad);
                s("undeclared.checked", "no-error");
            } catch (InvocationTargetException e) {
                err("undeclared.checked", e.getCause());
            } catch (IllegalArgumentException e) {
                err("undeclared.checked", e);
            } catch (ReflectiveOperationException e) {
                err("undeclared.checked", e);
            }
            s("undeclared.checked.calls", bad.calls.size());
        }
        s("handler.exception.count", handler.calls.size());
    }

    static void returnTypes() {
        ProxiesHandler handler = new ProxiesHandler(true);
        ProxiesTypes types = (ProxiesTypes) Proxy.newProxyInstance(
                Proxies.class.getClassLoader(),
                new Class<?>[] { ProxiesTypes.class }, handler);
        s("types.echo", types.echo("x"));
        s("types.echo.null", types.echo(null));
        s("types.primitive", types.primitive());
        types.nothing();
        s("types.maybe", types.maybe());
        s("types.wide", types.wide(21L));
        s("types.array", Arrays.toString(types.array(new int[] { 1, 2 })));
        // Null returned for a primitive result fails when unboxed.
        Method primitive = null;
        try {
            primitive = ProxiesTypes.class.getMethod("primitive");
        } catch (NoSuchMethodException e) {
            s("types.primitive.method", "missing");
        }
        if (primitive != null) {
            final Method prim = primitive;
            ProxiesHandler nulls = new ProxiesHandler(true) {
                @Override
                public Object invoke(Object proxy, Method method, Object[] args) {
                    return null;
                }
            };
            ProxiesTypes nullTypes = (ProxiesTypes) Proxy.newProxyInstance(
                    Proxies.class.getClassLoader(),
                    new Class<?>[] { ProxiesTypes.class }, nulls);
            call("types.primitive.null", () -> prim, nullTypes);
            try {
                s("types.primitive.direct", nullTypes.primitive());
            } catch (RuntimeException e) {
                err("types.primitive.direct", e);
            }
            call("types.wrong.array", () -> ProxiesTypes.class.getMethod("array"), nullTypes,
                    new int[] { 5 });
        }
        s("types.return.count", handler.calls.size());
        // An interface with no methods at all still needs a handler.
        ProxiesEmpty empty = (ProxiesEmpty) Proxy.newProxyInstance(
                Proxies.class.getClassLoader(),
                new Class<?>[] { ProxiesEmpty.class }, handler);
        s("empty.marker", empty instanceof ProxiesEmpty);
        s("empty.toString", empty.toString());
    }

    interface ProxiesEmpty {
    }

    static void invokeDefault() {
        ProxiesHandler handler = new ProxiesHandler(true);
        ProxiesNamed named = (ProxiesNamed) Proxy.newProxyInstance(
                Proxies.class.getClassLoader(),
                new Class<?>[] { ProxiesNamed.class }, handler);
        s("invokeDefault.shout", named.shout());
        s("invokeDefault.shout.calls", handler.calls);
        handler.calls.clear();
        s("invokeDefault.twice", named.twice());
        s("invokeDefault.twice.calls", handler.calls);
        handler.calls.clear();
        s("invokeDefault.name", named.name());
        s("invokeDefault.name.calls", handler.calls);
        handler.calls.clear();
        ProxiesBase base = (ProxiesBase) Proxy.newProxyInstance(
                Proxies.class.getClassLoader(),
                new Class<?>[] { ProxiesBase.class }, handler);
        s("invokeDefault.baseDefault", base.baseDefault());
        s("invokeDefault.baseDefault.calls", handler.calls);
    }

    static void defaultConflict() {
        ProxiesHandler handler = new ProxiesHandler(true);
        Object both = Proxy.newProxyInstance(Proxies.class.getClassLoader(),
                new Class<?>[] { ProxiesLeft.class, ProxiesRight.class }, handler);
        Method m = null;
        try {
            m = both.getClass().getMethod("both");
        } catch (NoSuchMethodException e) {
            s("conflict.method", "missing");
        }
        if (m != null) {
            s("conflict.isDefault", m.isDefault());
            call("conflict.invoke", m, both);
            s("conflict.calls", handler.calls);
        }
        // A subclassed default wins over the superinterface one.
        ProxiesHandler h2 = new ProxiesHandler(true);
        ProxiesLeft left = (ProxiesLeft) Proxy.newProxyInstance(
                Proxies.class.getClassLoader(),
                new Class<?>[] { ProxiesLeft.class }, h2);
        call("conflict.single", () -> ProxiesLeft.class.getMethod("both"), left);
        s("conflict.single.calls", h2.calls);
    }

    static void generics() {
        ProxiesHandler handler = new ProxiesHandler(true);
        ProxiesGeneric<String> generic = (ProxiesGeneric<String>) Proxy.newProxyInstance(
                Proxies.class.getClassLoader(),
                new Class<?>[] { ProxiesGeneric.class }, handler);
        s("generic.get", generic.get());
        s("generic.weight", generic.weight());
        s("generic.calls", handler.calls);
        Method get = null;
        try {
            get = ProxiesGeneric.class.getMethod("get");
        } catch (NoSuchMethodException e) {
            s("generic.method", "missing");
        }
        if (get != null) {
            s("generic.return.type", get.getReturnType().getName());
            s("generic.generic.return", get.getGenericReturnType().getTypeName());
            call("generic.weight.owner", () -> ProxiesGeneric.class.getMethod("weight"), generic);
        } else {
            s("generic.weight.owner", "missing");
        }
        handler.calls.clear();
        // The erased signature is what the handler sees.
        ProxiesGeneric<?> ints = generic;
        s("generic.reused", ints.get());
        s("generic.reused.calls", handler.calls);
    }

    static String describeModifiers(Method m) {
        StringBuilder sb = new StringBuilder();
        if (m.isDefault()) {
            sb.append("default");
        }
        if (java.lang.reflect.Modifier.isAbstract(m.getModifiers())) {
            sb.append("abstract");
        }
        if (m.isBridge()) {
            sb.append("bridge");
        }
        if (m.isSynthetic()) {
            sb.append("synthetic");
        }
        return sb.toString();
    }
}