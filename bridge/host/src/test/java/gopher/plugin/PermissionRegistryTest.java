package gopher.plugin;

import static org.junit.jupiter.api.Assertions.assertEquals;

import java.lang.reflect.Proxy;
import java.util.ArrayList;
import java.util.List;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.Future;
import org.bukkit.permissions.Permissible;
import org.bukkit.permissions.Permission;
import org.bukkit.permissions.PermissionDefault;
import org.bukkit.plugin.SimplePluginManager;
import org.junit.jupiter.api.Test;

class PermissionRegistryTest {
    private static final int THREADS = 8;
    private static final int EACH = 2000;
    private static final int NAMES = 50;

    private final PermissionRegistry registry = new PermissionRegistry(new SimplePluginManager(null, null));

    private static Permissible somebody() {
        return (Permissible) Proxy.newProxyInstance(Permissible.class.getClassLoader(), new Class<?>[] {Permissible.class},
                (self, method, arguments) -> switch (method.getName()) {
                    case "hashCode" -> System.identityHashCode(self);
                    case "equals" -> self == arguments[0];
                    default -> null;
                });
    }

    /** Players who log in ask for their permissions on threads of their own, while others join and plugins start. */
    @Test
    void manyThreadsSubscribeAtOnce() throws Exception {
        List<List<Permissible>> all = new ArrayList<>();
        try (ExecutorService pool = Executors.newFixedThreadPool(THREADS)) {
            List<Future<List<Permissible>>> jobs = new ArrayList<>();
            for (int thread = 0; thread < THREADS; thread++) {
                int number = thread;
                jobs.add(pool.submit(() -> work(number)));
            }
            for (Future<List<Permissible>> job : jobs) {
                all.add(job.get());
            }
        }
        for (boolean op : new boolean[] {true, false}) {
            assertEquals(THREADS * EACH / 4, registry.getDefaultPermSubscriptions(op).size());
        }
        assertEquals(THREADS * EACH / 2 / NAMES, registry.getPermissionSubscriptions("name.0").size());
        assertEquals(THREADS * EACH / NAMES, registry.getDefaultPermissions(false).size());
        assertEquals(THREADS, all.size()); // so that nobody is collected before
    }

    /** Half of them leave again. */
    private List<Permissible> work(int number) {
        List<Permissible> all = new ArrayList<>();
        for (int i = 0; i < EACH; i++) {
            Permissible somebody = somebody();
            all.add(somebody);
            boolean op = i % 4 < 2;
            String name = "name." + i % NAMES;
            registry.subscribeToDefaultPerms(op, somebody);
            registry.subscribeToPermission(name, somebody);
            if (i % NAMES == 0) {
                registry.addPermission(new Permission("own." + number + "." + i, PermissionDefault.TRUE));
            }
            registry.getDefaultPermissions(op).forEach(Permission::getName);
            if (i % 2 == 1) {
                registry.unsubscribeFromDefaultPerms(op, somebody);
            }
            if ((i / NAMES) % 2 == 1) {
                registry.unsubscribeFromPermission(name, somebody);
            }
        }
        return all;
    }
}
