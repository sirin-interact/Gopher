package gopher.live.schedule;

import gopher.live.Live;
import gopher.live.entity.HostEntity;
import gopher.plugin.PluginLog;
import io.papermc.paper.threadedregions.scheduler.EntityScheduler;
import io.papermc.paper.threadedregions.scheduler.ScheduledTask;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.function.Consumer;
import java.util.logging.Level;
import org.bukkit.plugin.Plugin;

/** Tasks that only make sense while an entity exists. */
public final class EntityTasks implements EntityScheduler {
    private static final Runnable NOTHING = () -> { };

    private final HostEntity entity;
    /** What to do instead of each task when the entity goes first. Null once it has gone. */
    private Map<Task, Runnable> pending = new LinkedHashMap<>();

    public EntityTasks(HostEntity entity) {
        this.entity = entity;
    }

    private Task add(Plugin plugin, Consumer<ScheduledTask> action, Runnable retired, long delay, long period) {
        if (action == null) {
            throw new IllegalArgumentException("no task");
        }
        TickQueue queue = Live.schedulers().queue();
        synchronized (this) {
            if (pending == null || entity.isGone()) {
                return null;
            }
            return queue.add(EntityScheduler.class, plugin, new Task.Code(action, action::accept), true, delay, period, task -> {
                pending.put(task, retired == null ? NOTHING : retired);
                task.onEnd(() -> ended(queue, task));
            });
        }
    }

    private void ended(TickQueue queue, Task task) {
        queue.forget(task);
        synchronized (this) {
            if (pending != null) {
                pending.remove(task);
            }
        }
    }

    /** Called on the server thread when the entity is gone. */
    public void retire() {
        List<Map.Entry<Task, Runnable>> left;
        synchronized (this) {
            if (pending == null) {
                return;
            }
            left = List.copyOf(pending.entrySet());
            pending = null;
        }
        for (Map.Entry<Task, Runnable> entry : left) {
            if (entry.getKey().cancel() == ScheduledTask.CancelledState.RUNNING) {
                continue; // the entity goes because of what it does
            }
            try {
                entry.getValue().run();
            } catch (Throwable e) {
                PluginLog.failure(entry.getKey().getOwningPlugin(), Level.WARNING,
                        "The retired callback for " + entity + " generated an exception", e);
            }
        }
    }

    @Override
    public boolean execute(Plugin plugin, Runnable action, Runnable retired, long delay) {
        return add(plugin, task -> action.run(), retired, delay, 0) != null;
    }

    @Override
    public ScheduledTask run(Plugin plugin, Consumer<ScheduledTask> action, Runnable retired) {
        return add(plugin, action, retired, 1, 0);
    }

    @Override
    public ScheduledTask runDelayed(Plugin plugin, Consumer<ScheduledTask> action, Runnable retired, long delay) {
        if (delay <= 0) {
            throw new IllegalArgumentException("a delay has to be at least one tick");
        }
        return add(plugin, action, retired, delay, 0);
    }

    @Override
    public ScheduledTask runAtFixedRate(
            Plugin plugin, Consumer<ScheduledTask> action, Runnable retired, long delay, long period) {
        if (delay <= 0 || period <= 0) {
            throw new IllegalArgumentException("a delay and a period have to be at least one tick");
        }
        return add(plugin, action, retired, delay, period);
    }
}
