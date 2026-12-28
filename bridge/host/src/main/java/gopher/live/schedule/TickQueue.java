package gopher.live.schedule;

import java.util.List;
import java.util.Map;
import java.util.PriorityQueue;
import java.util.Queue;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.ConcurrentLinkedQueue;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.function.Consumer;
import org.bukkit.plugin.Plugin;

/** The tasks that wait for a tick, whichever scheduler they came through. */
final class TickQueue {
    private final AtomicInteger lastId = new AtomicInteger();
    private final Queue<Task> added = new ConcurrentLinkedQueue<>();
    private final Map<Integer, Task> alive = new ConcurrentHashMap<>();
    private final PriorityQueue<Task> waiting = new PriorityQueue<>();
    private final Consumer<Task> elsewhere;
    private volatile long now;

    /** Tasks that do not belong on the server thread are handed over when they are due. */
    TickQueue(Consumer<Task> elsewhere) {
        this.elsewhere = elsewhere;
    }

    int nextId() {
        return lastId.incrementAndGet();
    }

    Task add(Plugin plugin, Consumer<Task> action, boolean sync, long delay, long period) {
        return add(plugin, action, sync, delay, period, task -> { });
    }

    /**
     * A task runs in the next tick at the earliest, also when another task has made it. It is prepared before the
     * server thread can see it.
     */
    Task add(Plugin plugin, Consumer<Task> action, boolean sync, long delay, long period, Consumer<Task> prepare) {
        Task task = new Task(nextId(), plugin, action, sync, now + Math.max(1, delay), period <= 0 ? 0 : period);
        task.onEnd(() -> forget(task));
        prepare.accept(task);
        alive.put(task.id(), task);
        added.add(task);
        return task;
    }

    /** Makes the task known without giving it a tick. */
    void enter(Task task) {
        task.onEnd(() -> forget(task));
        alive.put(task.id(), task);
    }

    void forget(Task task) {
        alive.remove(task.id());
    }

    Task find(int id) {
        return alive.get(id);
    }

    List<Task> all() {
        return List.copyOf(alive.values());
    }

    void cancel(Plugin plugin) {
        for (Task task : alive.values()) {
            if (task.getOwningPlugin().equals(plugin)) {
                task.cancel();
            }
        }
    }

    /** Server thread only, once per tick. */
    void tick() {
        now++;
        for (Task task = added.poll(); task != null; task = added.poll()) {
            waiting.add(task);
        }
        while (!waiting.isEmpty() && waiting.peek().due() <= now) {
            Task task = waiting.poll();
            if (task.isCancelled()) {
                continue;
            }
            if (task.isSync()) {
                task.run();
            } else {
                elsewhere.accept(task);
            }
            if (task.period() > 0 && !task.isCancelled()) {
                task.dueAt(now + task.period());
                waiting.add(task);
            }
        }
    }
}
