package gopher.live.schedule;

import gopher.live.Live;
import io.papermc.paper.threadedregions.scheduler.AsyncScheduler;
import io.papermc.paper.threadedregions.scheduler.GlobalRegionScheduler;
import io.papermc.paper.threadedregions.scheduler.RegionScheduler;
import java.util.function.Supplier;

/** All schedulers of the API over one queue and one pool of threads. */
public final class Schedulers {
    private final Workers workers = new Workers();
    private final TickQueue queue = new TickQueue(this::dispatch, () -> Live.core().serverTurn());
    private final HostScheduler ticks = new HostScheduler(queue, workers);
    private final TimedTasks timed = new TimedTasks(queue, workers);
    private final GlobalRegionScheduler global = new Regions.Global(queue);
    private final RegionScheduler regions = new Regions.Region(queue);

    /** Who waits for a task that this thread is about to start, or null. */
    public void waiting(Supplier<Turn> who) {
        queue.waiting(who);
    }

    /** Runs the tasks that somebody waits for. Server thread only. */
    public void takeTurns() {
        queue.takeTurns();
    }

    private void dispatch(Task task) {
        if (task.isRepeatingTask()) {
            timed.dispatch(task);
        } else {
            workers.start(task);
        }
    }

    TickQueue queue() {
        return queue;
    }

    public HostScheduler ticks() {
        return ticks;
    }

    public AsyncScheduler timed() {
        return timed;
    }

    public GlobalRegionScheduler global() {
        return global;
    }

    public RegionScheduler regions() {
        return regions;
    }

    /** Server thread only, once per tick. */
    public void tick() {
        queue.tick();
    }

    public void stop() {
        timed.stop();
        workers.stop();
    }
}
