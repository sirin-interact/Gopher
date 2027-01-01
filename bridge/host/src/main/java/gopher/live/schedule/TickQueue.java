package gopher.live.schedule;

import java.util.List;
import java.util.Map;
import java.util.PriorityQueue;
import java.util.Queue;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.ConcurrentLinkedQueue;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.function.Consumer;
import java.util.function.Supplier;
import org.bukkit.plugin.Plugin;

/** The tasks that wait for a tick, whichever scheduler they came through. */
final class TickQueue {
    private final AtomicInteger lastId = new AtomicInteger();
    private final Queue<Task> added = new ConcurrentLinkedQueue<>();
    private final Map<Integer, Task> alive = new ConcurrentHashMap<>();
    private final PriorityQueue<Task> waiting = new PriorityQueue<>();
    private final Queue<Task> urgent = new ConcurrentLinkedQueue<>();
    private final AtomicBoolean asked = new AtomicBoolean();
    private final Consumer<Task> elsewhere;
    private final Runnable hurry;
    private volatile Supplier<Turn> waiter = () -> null;
    private volatile long now;

    /**
     * Tasks that do not belong on the server thread are handed over when they are due. When somebody waits for a task,
     * hurry asks for a call of takeTurns.
     */
    TickQueue(Consumer<Task> elsewhere, Runnable hurry) {
        this.elsewhere = elsewhere;
        this.hurry = hurry;
    }

    void waiting(Supplier<Turn> who) {
        waiter = who;
    }

    int nextId() {
        return lastId.incrementAndGet();
    }

    Task add(Class<?> scheduler, Plugin plugin, Consumer<Task> action, boolean sync, long delay, long period) {
        Turn turn = sync && delay <= 0 && period <= 0 ? waiter.get() : null;
        return turn == null ? add(scheduler, plugin, action, sync, delay, period, task -> { })
                : add(scheduler, plugin, action, turn, () -> { });
    }

    /** Work that somebody may wait for. The last argument runs once the task is over, whether it has run or not. */
    void call(Class<?> scheduler, Plugin plugin, Consumer<Task> action, Runnable over) {
        Turn turn = waiter.get();
        if (turn != null) {
            add(scheduler, plugin, action, turn, over);
            return;
        }
        add(scheduler, plugin, action, true, 0, 0, task -> task.onEnd(() -> {
            forget(task);
            over.run();
        }));
    }

    /** Plugins write Long.MAX_VALUE for never. */
    private long in(long ticks) {
        long due = now + ticks;
        return due < 0 ? Long.MAX_VALUE : due;
    }

    /**
     * A task runs in the next tick at the earliest, also when another task has made it. It is prepared before the
     * server thread can see it.
     */
    Task add(Class<?> scheduler, Plugin plugin, Consumer<Task> action, boolean sync, long delay, long period, Consumer<Task> prepare) {
        Task task = new Task(nextId(), scheduler, plugin, action, sync, in(Math.max(1, delay)), period <= 0 ? 0 : period);
        task.onEnd(() -> forget(task));
        prepare.accept(task);
        alive.put(task.id(), task);
        added.add(task);
        return task;
    }

    private Task add(Class<?> scheduler, Plugin plugin, Consumer<Task> action, Turn turn, Runnable over) {
        Task task;
        try {
            task = new Task(nextId(), scheduler, plugin, self -> turn.take(() -> action.accept(self)), true, now, 0);
        } catch (RuntimeException e) {
            turn.pass();
            throw e;
        }
        task.onEnd(() -> {
            forget(task);
            turn.pass();
            over.run();
        });
        alive.put(task.id(), task);
        urgent.add(task);
        if (asked.compareAndSet(false, true)) {
            hurry.run();
        }
        return task;
    }

    void takeTurns() {
        asked.set(false);
        for (Task task = urgent.poll(); task != null; task = urgent.poll()) {
            if (!task.isCancelled()) {
                task.run();
            }
        }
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

    /** Each scheduler only knows its own tasks. Once a plugin is disabled, all of its tasks go. */
    void cancel(Class<?> scheduler, Plugin plugin) {
        for (Task task : alive.values()) {
            if (task.getOwningPlugin().equals(plugin) && (task.scheduler() == scheduler || !plugin.isEnabled())) {
                task.view().cancel();
            }
        }
    }

    /** Server thread only, once per tick. */
    void tick() {
        now++;
        takeTurns();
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
                task.dueAt(in(task.period()));
                waiting.add(task);
            }
        }
    }
}
