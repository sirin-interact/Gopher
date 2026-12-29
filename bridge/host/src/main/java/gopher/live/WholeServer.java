package gopher.live;

import com.sun.management.OperatingSystemMXBean;
import com.sun.management.UnixOperatingSystemMXBean;
import gopher.gen.Usage;
import java.lang.management.ManagementFactory;
import java.lang.management.MemoryMXBean;
import java.lang.management.MemoryUsage;
import java.lang.reflect.InvocationTargetException;
import java.lang.reflect.Method;
import java.lang.reflect.Proxy;
import java.util.Map;
import java.util.function.Supplier;
import java.util.logging.Level;
import javax.management.JMException;
import javax.management.MBeanServer;
import javax.management.NotificationEmitter;
import javax.management.ObjectName;
import javax.management.StandardMBean;

/**
 * Answers for Java when plugins ask how much processor time and memory the server takes. Java knows only its own process,
 * and the worlds live in another one. The methods here are called like those of ManagementFactory.
 */
public final class WholeServer {
    private static final String MANAGEMENT = "java/lang/management/ManagementFactory";

    private static final OperatingSystemMXBean JAVA =
            (OperatingSystemMXBean) ManagementFactory.getOperatingSystemMXBean();
    private static final MemoryMXBean HEAP = ManagementFactory.getMemoryMXBean();
    private static final Load LOAD = new Load(JAVA.getAvailableProcessors());

    private static final Class<? extends OperatingSystemMXBean> SYSTEM_TYPE =
            JAVA instanceof UnixOperatingSystemMXBean ? UnixOperatingSystemMXBean.class : OperatingSystemMXBean.class;
    private static final OperatingSystemMXBean SYSTEM = SYSTEM_TYPE.cast(instead(JAVA, Map.of(
            "getProcessCpuTime", WholeServer::busy, "getProcessCpuLoad", () -> LOAD.now(System.nanoTime(), busy())), SYSTEM_TYPE));
    private static final MemoryMXBean MEMORY = (MemoryMXBean) instead(HEAP, Map.of("getHeapMemoryUsage", WholeServer::memory),
            MemoryMXBean.class, NotificationEmitter.class);

    private WholeServer() {}

    /** Whether something here has to do the work of a method. */
    public static boolean replaces(String owner, String name) {
        return owner.equals(MANAGEMENT) && switch (name) {
            case "getOperatingSystemMXBean", "getMemoryMXBean", "getPlatformMBeanServer" -> true;
            default -> false;
        };
    }

    public static java.lang.management.OperatingSystemMXBean getOperatingSystemMXBean() {
        return SYSTEM;
    }

    public static MemoryMXBean getMemoryMXBean() {
        return MEMORY;
    }

    /** Some ask the server of beans instead, which takes long to begin, so it does not before a plugin wants it. */
    public static MBeanServer getPlatformMBeanServer() {
        return Beans.SERVER;
    }

    private static final class Beans {
        private static final MBeanServer SERVER = withOurs(ManagementFactory.getPlatformMBeanServer());

        private static MBeanServer withOurs(MBeanServer server) {
            try {
                ObjectName name = ObjectName.getInstance(ManagementFactory.OPERATING_SYSTEM_MXBEAN_NAME);
                server.unregisterMBean(name);
                server.registerMBean(bean(SYSTEM_TYPE), name);
            } catch (JMException e) {
                Live.logger().log(Level.WARNING, "Plugins see the processor time of the plugins alone", e);
            }
            return server;
        }

        private static <T extends OperatingSystemMXBean> StandardMBean bean(Class<T> type) {
            return new StandardMBean(type.cast(SYSTEM), type, true);
        }
    }

    private static Object instead(Object original, Map<String, Supplier<Object>> answers, Class<?>... types) {
        return Proxy.newProxyInstance(WholeServer.class.getClassLoader(), types, (proxy, method, arguments) -> {
            Supplier<Object> answer = answers.get(method.getName());
            return answer == null ? ask(original, method, arguments) : answer.get();
        });
    }

    private static Object ask(Object original, Method method, Object[] arguments) throws Throwable {
        try {
            return method.invoke(original, arguments);
        } catch (InvocationTargetException e) {
            throw e.getCause();
        }
    }

    private static Usage core() {
        try {
            return Live.core().serverUsage();
        } catch (IllegalStateException e) { // it has just ended
            return new Usage(0, 0, 0);
        }
    }

    private static long busy() {
        return JAVA.getProcessCpuTime() + core().busy();
    }

    private static MemoryUsage memory() {
        MemoryUsage heap = HEAP.getHeapMemoryUsage();
        Usage core = core();
        long committed = heap.getCommitted() + core.memory();
        return new MemoryUsage(heap.getInit(), heap.getUsed() + core.memory(), committed,
                heap.getMax() < 0 ? heap.getMax() : Math.max(heap.getMax() + core.most(), committed));
    }

    /** The share of all processors that was used since somebody asked before. */
    static final class Load {
        private static final long SHORTEST = 250_000_000;

        private final int processors;
        private boolean begun;
        private long at;
        private long busy;
        private double share;

        Load(int processors) {
            this.processors = processors;
        }

        synchronized double now(long now, long total) {
            if (!begun || now - at >= SHORTEST) {
                if (begun) {
                    share = Math.clamp((double) (total - busy) / (now - at) / processors, 0, 1);
                }
                begun = true;
                at = now;
                busy = total;
            }
            return share;
        }
    }
}
