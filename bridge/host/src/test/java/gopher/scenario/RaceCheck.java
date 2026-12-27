package gopher.scenario;

import gopher.boot.launch.ApiLoader;
import io.papermc.paper.datacomponent.item.attribute.AttributeModifierDisplay;
import io.papermc.paper.registry.RegistryAccess;
import io.papermc.paper.registry.RegistryKey;
import java.io.IOException;
import java.lang.reflect.Field;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.Collections;
import java.util.List;
import java.util.Random;
import java.util.concurrent.BrokenBarrierException;
import java.util.concurrent.CyclicBarrier;
import org.bukkit.Keyed;

/** Lets 32 threads race into registries and into classes whose initialiser needs the server. */
final class RaceCheck {
    private static final int THREADS = 32;
    private static final long LIMIT_MILLIS = 60_000;

    private RaceCheck() {}

    static void run(ApiLoader loader, Path rootsFile, long seed)
            throws IOException, IllegalAccessException, InterruptedException {
        List<String> roots = Files.readAllLines(rootsFile);
        List<RegistryKey<?>> registries = new ArrayList<>();
        for (Field field : RegistryKey.class.getFields()) {
            if (field.getType() == RegistryKey.class) {
                registries.add((RegistryKey<?>) field.get(null));
            }
        }
        Random random = new Random(seed);
        CyclicBarrier start = new CyclicBarrier(THREADS);
        List<Thread> threads = new ArrayList<>();
        for (int i = 0; i < THREADS; i++) {
            RegistryKey<?> registry = i % 2 == 0 ? registries.get(random.nextInt(registries.size())) : null;
            List<String> order = new ArrayList<>(roots);
            Collections.shuffle(order, random);
            Thread thread = new Thread(() -> race(loader, start, registry, order), "racer " + i);
            thread.setDaemon(true);
            thread.setContextClassLoader(ClassLoader.getSystemClassLoader());
            threads.add(thread);
            thread.start();
        }
        long end = System.currentTimeMillis() + LIMIT_MILLIS;
        int stuck = 0;
        for (Thread thread : threads) {
            thread.join(Math.max(1, end - System.currentTimeMillis()));
            stuck += thread.isAlive() ? 1 : 0;
        }
        Scenario.result("stuck", stuck);
        Thread foreign = new Thread(RaceCheck::useService);
        foreign.setContextClassLoader(ClassLoader.getSystemClassLoader());
        foreign.start();
        foreign.join();
    }

    /** The API looks this service up through the context loader of whoever comes first, and never again. */
    private static void useService() {
        try {
            AttributeModifierDisplay.hidden();
        } catch (UnsupportedOperationException provided) {
            Scenario.result("service", "found");
        } catch (RuntimeException | LinkageError e) {
            Scenario.result("service", e);
        }
    }

    @SuppressWarnings("unchecked")
    private static void race(ApiLoader loader, CyclicBarrier start, RegistryKey<?> registry, List<String> roots) {
        try {
            start.await();
        } catch (InterruptedException | BrokenBarrierException e) {
            throw new IllegalStateException(e);
        }
        if (registry != null) {
            RegistryAccess.registryAccess().getRegistry((RegistryKey<Keyed>) registry).forEach(Object::hashCode);
        }
        for (String root : roots) {
            try {
                Class.forName(root.replace('/', '.'), true, loader);
            } catch (ClassNotFoundException | LinkageError e) {
                Scenario.result("race.error", root + " " + e);
            }
        }
    }
}
