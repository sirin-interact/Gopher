package gopher.live.schedule;

import io.papermc.paper.threadedregions.scheduler.AsyncScheduler;
import io.papermc.paper.threadedregions.scheduler.GlobalRegionScheduler;
import io.papermc.paper.threadedregions.scheduler.RegionScheduler;

/** All schedulers of the API over one queue and one pool of threads. */
public final class Schedulers {
    private final Workers workers = new Workers();
    private final TickQueue queue = new TickQueue(workers::start);
    private final HostScheduler ticks = new HostScheduler(queue, workers);
    private final TimedTasks timed = new TimedTasks(queue, workers);
    private final GlobalRegionScheduler global = new Regions.Global(queue);
    private final RegionScheduler regions = new Regions.Region(queue);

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
