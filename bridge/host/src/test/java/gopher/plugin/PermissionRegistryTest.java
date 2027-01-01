package gopher.plugin;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertSame;

import java.lang.reflect.Proxy;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.Future;
import java.util.concurrent.TimeUnit;
import org.bukkit.permissions.Permissible;
import org.bukkit.permissions.Permission;
import org.bukkit.permissions.PermissionDefault;
import org.bukkit.plugin.SimplePluginManager;
import org.junit.jupiter.api.Test;

class PermissionRegistryTest {
    private static final int THREADS = 8;
    private static final int EACH = 2000;
    private static final int NAMES = 50;

    private final SimplePluginManager fields = new SimplePluginManager(null, null);
    private final PermissionRegistry registry = new PermissionRegistry(fields);

    /** Equals everybody who has the same name. */
    private static Permissible visitor(String name) {
        return (Permissible) Proxy.newProxyInstance(Permissible.class.getClassLoader(), new Class<?>[] {Permissible.class},
                (self, method, arguments) -> switch (method.getName()) {
                    case "hashCode" -> name.hashCode();
                    case "toString" -> name;
                    case "equals" -> name.equals(arguments[0].toString());
                    default -> null;
                });
    }

    private static Permissible somebody() {
        return (Permissible) Proxy.newProxyInstance(Permissible.class.getClassLoader(), new Class<?>[] {Permissible.class},
                (self, method, arguments) -> switch (method.getName()) {
                    case "hashCode" -> System.identityHashCode(self);
                    case "equals" -> self == arguments[0];
                    default -> null;
                });
    }

    /** Permission plugins put maps of their own there, which ask the players. One of those may just hold what a plugin needs for its answer. */
    @Test
    void mapsOfPluginsMayWaitForThreadsThatAskToo() throws Exception {
        Permissible somebody = somebody();
        try (ExecutorService pool = Executors.newSingleThreadExecutor()) {
            Map<Permissible, Boolean> foreign = new HashMap<>() {
                @Override
                public Set<Permissible> keySet() {
                    try {
                        pool.submit(() -> registry.getPermission("name")).get(10, TimeUnit.SECONDS);
                    } catch (Exception e) {
                        throw new IllegalStateException("the other thread waits for this one", e);
                    }
                    return super.keySet();
                }
            };
            foreign.put(somebody, true);
            fields.permSubs.put("name", foreign);
            assertEquals(Set.of(somebody), registry.getPermissionSubscriptions("name"));
            fields.defSubs.put(true, foreign);
            assertEquals(Set.of(somebody), registry.getDefaultPermSubscriptions(true));
        }
    }

    @Test
    void whoComesBackTakesThePlaceOfTheEarlierVisit() {
        Permissible before = visitor("Alice");
        Permissible now = visitor("Alice");
        registry.subscribeToPermission("name", before);
        registry.subscribeToPermission("name", now);
        assertEquals(1, registry.getPermissionSubscriptions("name").size());
        assertSame(now, registry.getPermissionSubscriptions("name").iterator().next());
        registry.unsubscribeFromPermission("name", before);
        assertEquals(Set.of(), registry.getPermissionSubscriptions("name"));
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
