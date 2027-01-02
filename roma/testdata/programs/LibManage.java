import java.lang.management.ClassLoadingMXBean;
import java.lang.management.GarbageCollectorMXBean;
import java.lang.management.ManagementFactory;
import java.lang.management.MemoryPoolMXBean;
import java.lang.management.MemoryType;
import java.lang.management.ThreadInfo;
import java.util.Arrays;
import java.util.Locale;
import java.util.Set;
import javax.management.Attribute;
import javax.management.AttributeList;
import javax.management.MBeanAttributeInfo;
import javax.management.MBeanInfo;
import javax.management.MBeanOperationInfo;
import javax.management.MBeanServer;
import javax.management.Notification;
import javax.management.NotificationBroadcasterSupport;
import javax.management.NotificationListener;
import javax.management.ObjectName;
import javax.management.StandardMBean;

/** The management beans a plugin reaches through the platform MBean server. */
public class LibManage {
    static final String DOMAIN = "roma.test";
    static ObjectName NAME;

    static ObjectName counterName() {
        try {
            return new ObjectName(DOMAIN + ":name=libmanage,kind=counter");
        } catch (javax.management.MalformedObjectNameException e) {
            return null;
        }
    }

    public static void main(String[] args) {
        run();
    }

    static void run() {
        beans();
        memory();
        threads();
        runtime();
        ownMBean();
    }

    static String f(String fmt, Object... args) {
        return String.format(Locale.ROOT, fmt, args);
    }

    static String joined(String[] values) {
        String[] copy = values.clone();
        Arrays.sort(copy);
        StringBuilder out = new StringBuilder();
        for (String value : copy) {
            if (out.length() > 0) out.append(" ");
            out.append(value);
        }
        return out.length() == 0 ? "<empty>" : out.toString();
    }

    static void beans() {
        java.util.TreeSet<String> factory = new java.util.TreeSet<String>();
        for (java.lang.reflect.Method method : ManagementFactory.class.getMethods()) {
            factory.add(method.getName());
        }
        System.out.println("factory methods: " + factory);
        System.out.println("server domain: " + ManagementFactory.getPlatformMBeanServer().getDefaultDomain());
        System.out.println("server same: " + (ManagementFactory.getPlatformMBeanServer()
                == ManagementFactory.getPlatformMBeanServer()));
        System.out.println("server count: " + (ManagementFactory.getPlatformMBeanServer().getMBeanCount() >= 0));
        System.out.println("server beans: " + (ManagementFactory.getPlatformMBeanServer().getMBeanCount() > 0));
        System.out.println("single beans: runtime " + (ManagementFactory.getRuntimeMXBean() != null)
                + " classloading " + (ManagementFactory.getClassLoadingMXBean() != null)
                + " memory " + (ManagementFactory.getMemoryMXBean() != null)
                + " os " + (ManagementFactory.getOperatingSystemMXBean() != null)
                + " thread " + (ManagementFactory.getThreadMXBean() != null));
        for (GarbageCollectorMXBean bean : ManagementFactory.getGarbageCollectorMXBeans()) {
            System.out.println("collector " + bean.getName() + ": counts " + (bean.getCollectionCount() >= 0)
                    + " time " + (bean.getCollectionTime() >= 0)
                    + " pools " + bean.getMemoryPoolNames().length + " > " + (bean.getMemoryPoolNames().length > 0));
        }
        System.out.println("collector names: " + joined(ManagementFactory.getGarbageCollectorMXBeans().stream().map(GarbageCollectorMXBean::getName).toArray(String[]::new)));
    }

    static void memory() {
        System.out.println("heap: init " + (ManagementFactory.getMemoryMXBean().getHeapMemoryUsage().getInit() >= 0)
                + " used " + (ManagementFactory.getMemoryMXBean().getHeapMemoryUsage().getUsed() > 0)
                + " committed " + (ManagementFactory.getMemoryMXBean().getHeapMemoryUsage().getCommitted() > 0)
                + " max " + (ManagementFactory.getMemoryMXBean().getHeapMemoryUsage().getMax() > 0));
        System.out.println("heap order: " + (ManagementFactory.getMemoryMXBean().getHeapMemoryUsage().getUsed()
                <= ManagementFactory.getMemoryMXBean().getHeapMemoryUsage().getCommitted()) + " "
                + (ManagementFactory.getMemoryMXBean().getHeapMemoryUsage().getCommitted()
                <= ManagementFactory.getMemoryMXBean().getHeapMemoryUsage().getMax()
                || ManagementFactory.getMemoryMXBean().getHeapMemoryUsage().getMax() < 0));
        System.out.println("non heap: " + (ManagementFactory.getMemoryMXBean().getNonHeapMemoryUsage().getUsed() >= 0)
                + " " + (ManagementFactory.getMemoryMXBean().getNonHeapMemoryUsage().getMax() >= 0));
        System.out.println("finalizers: " + (ManagementFactory.getMemoryMXBean().getObjectPendingFinalizationCount() >= 0));
        System.out.println("memory managers: " + ManagementFactory.getMemoryManagerMXBeans().size());
        int heaps = 0;
        int others = 0;
        for (MemoryPoolMXBean pool : ManagementFactory.getMemoryPoolMXBeans()) {
            System.out.println("pool " + pool.getName() + ": " + pool.getType()
                    + " used " + (pool.getUsage() == null ? "none" : pool.getUsage().getUsed() >= 0)
                    + " peak " + (pool.getPeakUsage() == null ? "none" : pool.getPeakUsage().getUsed() >= 0)
                    + " collection " + (pool.getCollectionUsage() == null ? "none" : pool.getCollectionUsage().getUsed() >= 0)
                    + " managers " + pool.getMemoryManagerNames().length);
            if (pool.getType() == MemoryType.HEAP) {
                heaps++;
            } else {
                others++;
            }
        }
        System.out.println("pool counts: heap " + (heaps > 0) + " other " + (others > 0) + " total " + (heaps + others));
        for (MemoryPoolMXBean pool : ManagementFactory.getMemoryPoolMXBeans()) {
            try {
                pool.setCollectionUsageThreshold(Long.valueOf(1024L));
                System.out.println("pool threshold " + pool.getName() + ": " + pool.getCollectionUsageThreshold());
            } catch (Exception e) {
                System.out.println("pool threshold " + pool.getName() + ": " + e.getClass().getSimpleName()
                        + " " + (e.getMessage() == null ? "none" : e.getMessage().length()));
            }
            System.out.println("pool managers " + pool.getName() + ": " + joined(pool.getMemoryManagerNames())
                    + " object " + (pool.getObjectName() == null ? "none" : pool.getObjectName().getDomain()));
        }
        for (MemoryType type : MemoryType.values()) {
            System.out.println("type " + type + ": " + type.ordinal() + " " + type.values().length);
        }
        System.out.println("pool types: " + (heaps > 0) + " " + (others > 0) + " " + (heaps > others ? "heap first" : "more other"));
    }

    static void threads() {
        java.lang.management.ThreadMXBean threads = ManagementFactory.getThreadMXBean();
        System.out.println("thread count: " + (threads.getThreadCount() > 0) + " " + (threads.getDaemonThreadCount() >= 0)
                + " peak " + (threads.getPeakThreadCount() > 0)
                + " started " + (threads.getTotalStartedThreadCount() > 0));
        System.out.println("thread ids: " + (threads.getAllThreadIds().length > 0) + " " + (threads.getAllThreadIds().length > 0));
        System.out.println("deadlocks: " + (threads.findDeadlockedThreads() == null) + " " + (threads.findMonitorDeadlockedThreads() == null));
        System.out.println("cpu time: " + (threads.getCurrentThreadCpuTime() > 0) + " " + (threads.getCurrentThreadUserTime() >= 0));
        System.out.println("supported: cpu " + threads.isThreadCpuTimeSupported() + " contention " + threads.isThreadContentionMonitoringSupported()
                + " current " + threads.isCurrentThreadCpuTimeSupported());
        ThreadInfo[] all = threads.getThreadInfo(threads.getAllThreadIds());
        ThreadInfo info = all == null || all.length == 0 ? null : all[0];
        System.out.println("thread info: " + (info == null ? "none" : info.getThreadId() + " " + info.getThreadState()
                + " daemon " + info.isDaemon() + " suspended " + info.isSuspended()
                + " monitors " + info.getLockedMonitors().length
                + " syncs " + info.getLockedSynchronizers().length));
        ThreadInfo current = threads.getThreadInfo(new long[] {Thread.currentThread().getId()}, true, true)[0];
        System.out.println("current thread: " + current.getThreadId() + " " + current.getThreadState()
                + " priority " + current.getPriority() + " blocked " + (current.getBlockedTime() >= 0)
                + " waited " + (current.getWaitedTime() >= 0)
                + " frames " + current.getStackTrace().length + " in native " + current.isInNative());
        long[] ids = threads.getAllThreadIds();
        for (int at = 0; at < ids.length && at < 3; at++) {
            ThreadInfo each = threads.getThreadInfo(new long[] {ids[at]})[0];
            System.out.println("thread " + each.getThreadId() + ": " + each.getThreadState() + " daemon " + each.isDaemon()
                    + " priority " + each.getPriority() + " monitors " + each.getLockedMonitors().length
                    + " waited " + each.getWaitedCount() + " blocked " + each.getBlockedCount()
                    + " lock owner " + each.getLockOwnerId());
        }
        System.out.println("thread cpu: " + (threads.getThreadCpuTime(Thread.currentThread().getId()) >= 0) + " "
                + (threads.getThreadUserTime(Thread.currentThread().getId()) >= 0)
                + " enabled " + threads.isThreadCpuTimeEnabled()
                + " monitor usage " + threads.isObjectMonitorUsageSupported());
        Thread worker = new Thread(new LibManageWorker(), "libmanage-worker");
        System.out.println("worker before: " + worker.isAlive() + " daemon " + worker.isDaemon() + " interrupted " + worker.isInterrupted());
        worker.setDaemon(true);
        worker.start();
        try {
            worker.join();
        } catch (InterruptedException e) {
            System.out.println("worker join: " + e.getClass().getSimpleName());
        }
        System.out.println("worker after: " + worker.isAlive() + " daemon " + worker.isDaemon()
                + " state " + worker.getState() + " priority " + worker.getPriority());
        System.out.println("thread limits: " + Thread.MIN_PRIORITY + " " + Thread.NORM_PRIORITY + " " + Thread.MAX_PRIORITY
                + " stack " + (Thread.currentThread().getStackTrace().length > 0));
        System.out.println("thread names: " + (Thread.currentThread().getName().length() > 0) + " " + (worker.getName().length() > 0));
    }

    static void runtime() {
        java.lang.management.RuntimeMXBean runtime = ManagementFactory.getRuntimeMXBean();
        System.out.println("spec: " + runtime.getSpecName() + " " + runtime.getSpecVendor() + " " + runtime.getSpecVersion());
        System.out.println("vm: " + runtime.getVmName() + " " + runtime.getVmVendor() + " " + (runtime.getVmVersion().length() > 0));
        System.out.println("boot: supported " + runtime.isBootClassPathSupported() + " library " + (runtime.getLibraryPath().length() > 0)
                + " class path " + (runtime.getClassPath().length() > 0));
        System.out.println("arguments: " + (runtime.getInputArguments().size() > 0) + " uptime " + (runtime.getUptime() > 0)
                + " start " + (runtime.getStartTime() > 0));
        System.out.println("properties: " + (runtime.getSystemProperties().size() > 0) + " " + runtime.getSystemProperties().containsKey("java.version")
                + " " + runtime.getSystemProperties().containsKey("os.name")
                + " user " + runtime.getSystemProperties().containsKey("user.home"));
        System.out.println("management: " + runtime.getManagementSpecVersion() + " " + (runtime.getName().length() > 0));
        java.lang.management.OperatingSystemMXBean os = ManagementFactory.getOperatingSystemMXBean();
        System.out.println("os: " + os.getName() + " " + os.getArch() + " " + (os.getAvailableProcessors() > 0)
                + " load " + (os.getSystemLoadAverage() >= -1.0));
        System.out.println("runtime: max " + (Runtime.getRuntime().maxMemory() > 0) + " free " + (Runtime.getRuntime().freeMemory() >= 0)
                + " processors " + (Runtime.getRuntime().availableProcessors() > 0)
                + " heap after gc " + (MemoryMXBeanCheck.after()));
        ClassLoadingMXBeanProbe.loading();
    }

    static void ownMBean() {
        NAME = counterName();
        MBeanServer server = ManagementFactory.getPlatformMBeanServer();
        LibManageCounter counter = new LibManageCounter();
        LibManageListener listener = new LibManageListener();
        try {
            server.registerMBean(counter, NAME);
            System.out.println("registered: " + server.isRegistered(NAME) + " " + server.isRegistered(NAME));
            System.out.println("server after register: " + (server.getMBeanCount() > 0) + " domain " + NAME.getDomain());
            server.addNotificationListener(NAME, listener, null, null);
            MBeanInfo info = server.getMBeanInfo(NAME);
            System.out.println("mbean info: class " + info.getClassName() + " description " + info.getDescription()
                    + " attributes " + info.getAttributes().length + " operations " + info.getOperations().length);
            for (MBeanAttributeInfo attribute : info.getAttributes()) {
                System.out.println("attribute " + attribute.getName() + ": " + attribute.getType()
                        + " readable " + attribute.isReadable() + " writable " + attribute.isWritable());
            }
            for (MBeanOperationInfo operation : info.getOperations()) {
                System.out.println("operation " + operation.getName() + ": " + operation.getReturnType()
                        + " args " + operation.getSignature().length);
            }
            System.out.println("mbean descriptor: " + info.getDescriptor() + " " + info.getConstructors().length);
            System.out.println("attribute get: " + server.getAttribute(NAME, "Count") + " " + server.getAttribute(NAME, "Label"));
            server.setAttribute(NAME, new Attribute("Count", Integer.valueOf(7)));
            server.setAttribute(NAME, new Attribute("Label", "seven"));
            System.out.println("attribute set: " + server.getAttribute(NAME, "Count") + " " + server.getAttribute(NAME, "Label"));
            AttributeList answer = server.getAttributes(NAME, new String[] {"Count", "Label"});
            System.out.println("attribute list: " + answer.size() + " " + answer.get(0) + " " + answer.get(1));
            answer.add(new Attribute("Count", Integer.valueOf(11)));
            server.setAttributes(NAME, answer);
            System.out.println("attribute list set: " + server.getAttribute(NAME, "Count"));
            System.out.println("operation: " + server.invoke(NAME, "add", new Object[] {Integer.valueOf(2), Integer.valueOf(3)},
                    new String[] {"ii"}) + " " + server.getAttribute(NAME, "Count"));
            System.out.println("operation negative: " + server.invoke(NAME, "add", new Object[] {Integer.valueOf(-5), Integer.valueOf(2)},
                    new String[] {"ii"}) + " " + server.getAttribute(NAME, "Count"));
            System.out.println("operation bump: " + server.invoke(NAME, "bump", new Object[] {}, new String[0])
                    + " " + server.getAttribute(NAME, "Count"));
            System.out.println("notifications: " + listener.count + " " + (listener.count > 0) + " first " + listener.first);
            System.out.println("notification types: " + joined(listener.types()));
            try {
                server.invoke(NAME, "missing", new Object[] {}, new String[0]);
                System.out.println("operation missing: no exception");
            } catch (Exception e) {
                System.out.println("operation missing: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage().length()));
            }
            try {
                server.invoke(NAME, "add", new Object[] {Integer.valueOf(1), Integer.valueOf(2)}, new String[] {"iii"});
                System.out.println("operation signature: no exception");
            } catch (Exception e) {
                System.out.println("operation signature: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage().length()));
            }
            try {
                server.getAttribute(NAME, "Nothing");
                System.out.println("attribute missing: no exception");
            } catch (Exception e) {
                System.out.println("attribute missing: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage().length()));
            }
            try {
                server.setAttribute(NAME, new Attribute("Readonly", Integer.valueOf(1)));
                System.out.println("attribute readonly: no exception");
            } catch (Exception e) {
                System.out.println("attribute readonly: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage().length()));
            }
            try {
                server.registerMBean(new LibManageCounter(), NAME);
                System.out.println("register twice: no exception");
            } catch (Exception e) {
                System.out.println("register twice: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage().length()));
            }
            Set<ObjectName> found = server.queryNames(new ObjectName(DOMAIN + ":*"), null);
            System.out.println("query pattern: " + found.contains(NAME) + " " + found.size());
            Set<ObjectName> all = server.queryNames(null, null);
            System.out.println("query all: " + (all.size() > 0) + " " + (all.size() >= found.size()));
            System.out.println("domains: " + server.getDomains().length + " " + (server.getDomains().length > 0));
            Set<javax.management.ObjectInstance> instances = server.queryMBeans(new ObjectName(DOMAIN + ":*"), null);
            System.out.println("query instances: " + instances.size() + " " + (instances.size() > 0));
            for (javax.management.ObjectInstance instance : instances) {
                System.out.println("instance: " + instance.getObjectName().getKeyPropertyList()
                        + " class " + instance.getClassName());
            }
            System.out.println("notifications of mbean: " + server.getMBeanInfo(NAME).getNotifications().length);
            System.out.println("instance of: " + server.isInstanceOf(NAME, "java.lang.Object") + " " + server.isInstanceOf(NAME, "java.lang.String"));
            server.removeNotificationListener(NAME, listener);
            server.unregisterMBean(NAME);
            System.out.println("unregistered: " + server.isRegistered(NAME) + " " + server.isRegistered(NAME));
            server.registerMBean(counter, NAME);
            System.out.println("renamed: " + new ObjectName(DOMAIN + ":name=other,kind=counter").getKeyPropertyList());
        } catch (Exception e) {
            System.out.println("mbean error: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage()));
        }
        try {
            ObjectName bad = new ObjectName("roma.test:[]=x");
            System.out.println("object name: " + bad);
        } catch (Exception e) {
            System.out.println("object name: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage().length()));
        }
        try {
            System.out.println("standard mbean: " + (new StandardMBean(new LibManageCounter(), LibManageCounterMXBean.class) != null));
        } catch (javax.management.NotCompliantMBeanException e) {
            System.out.println("standard mbean: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage().length()));
        }
        System.out.println("platform: " + ManagementFactory.getPlatformMXBean(java.lang.management.MemoryMXBean.class).getClass().getSimpleName());
    }

    /** The MBean a plugin would register for its own counters. */
    public static class LibManageCounter extends NotificationBroadcasterSupport implements LibManageCounterMXBean {
        private int count;
        private String label = "counter";
        private long sequence;

        public int getCount() {
            return count;
        }

        public void setCount(int value) {
            this.count = value;
            send("roma.test.count", "count is now " + value);
        }

        public String getLabel() {
            return label;
        }

        public void setLabel(String value) {
            this.label = value == null ? "<null>" : value;
            send("roma.test.label", "label is now " + value);
        }

        public int add(int left, int right) {
            count += left + right;
            send("roma.test.add", "added " + left + " and " + right);
            return count;
        }

        public int bump() {
            count++;
            send("roma.test.bump", "count is now " + count);
            return count;
        }

        private void send(String type, String message) {
            sendNotification(new Notification(type, this, sequence++, message));
        }
    }

    public interface LibManageCounterMXBean {
        int getCount();

        void setCount(int value);

        String getLabel();

        void setLabel(String value);

        int add(int left, int right);

        int bump();
    }

    public static class LibManageListener implements NotificationListener {
        int count;
        String first = "none";
        final java.util.ArrayList<String> seen = new java.util.ArrayList<String>();

        public void handleNotification(Notification notification, Object handback) {
            count++;
            if (first.equals("none")) {
                first = notification.getType() + " " + notification.getSequenceNumber() + " " + notification.getMessage();
            }
            seen.add(notification.getType());
        }

        String[] types() {
            return seen.toArray(new String[seen.size()]);
        }
    }

    public static class LibManageWorker implements Runnable {
        public void run() {
            int total = 0;
            for (int i = 0; i < 8; i++) {
                total += i * i;
            }
            if (total < 0) {
                System.out.println("worker: negative");
            }
        }
    }

    static final class MemoryMXBeanCheck {
        // gc() has no result, so only that the heap stays usable afterwards is printed.
        static boolean after() {
            Runtime.getRuntime().gc();
            return Runtime.getRuntime().freeMemory() >= 0 && Runtime.getRuntime().totalMemory() > 0;
        }
    }

    static final class ClassLoadingMXBeanProbe {
        static void loading() {
            ClassLoadingMXBean beans = ManagementFactory.getClassLoadingMXBean();
            System.out.println("class loading: loaded " + (beans.getLoadedClassCount() > 0) + " total "
                    + (beans.getTotalLoadedClassCount() >= beans.getLoadedClassCount())
                    + " unloaded " + (beans.getUnloadedClassCount() >= 0) + " verbose " + beans.isVerbose());
            System.out.println("compilation: " + ManagementFactory.getCompilationMXBean() + " > "
                    + (ManagementFactory.getCompilationMXBean() != null)
                    + " memory managers " + ManagementFactory.getMemoryManagerMXBeans().size());
        }
    }
}