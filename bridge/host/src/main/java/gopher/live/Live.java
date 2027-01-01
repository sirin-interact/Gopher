package gopher.live;

import gopher.boot.HostContext;
import gopher.gen.Core;
import gopher.gen.Err;
import gopher.gen.OpException;
import gopher.link.Region;
import gopher.live.board.Boards;
import gopher.live.entity.Entities;
import gopher.live.inventory.Inventories;
import gopher.live.map.Maps;
import gopher.live.player.Cookies;
import gopher.live.player.Guests;
import gopher.live.player.Leavers;
import gopher.live.player.Operators;
import gopher.live.player.Players;
import gopher.live.progress.Advancements;
import gopher.live.schedule.Schedulers;
import gopher.live.world.Worlds;
import gopher.synth.Missing;
import java.util.Queue;
import java.util.concurrent.ConcurrentLinkedQueue;
import java.util.logging.Level;
import java.util.logging.Logger;

/** The core and what is known here of its worlds, entities and players. There is one per process. */
public final class Live {
    private static volatile Live current;

    private final Core core;
    private final Region region;
    private final Thread serverThread = Thread.currentThread();
    final ServerState serverState = new ServerState();
    private final Worlds worlds = new Worlds();
    private final Entities entities = new Entities();
    private final Players players = new Players();
    private final Leavers leavers = new Leavers();
    private final Guests guests = new Guests();
    private final Cookies cookies = new Cookies();
    private final Inventories inventories = new Inventories();
    private final Boards boards = new Boards();
    private final Maps maps = new Maps();
    private final Advancements advancements = new Advancements();
    private final Operators operators = new Operators();
    private final Metadata metadata = new Metadata();
    private final Pending pending = new Pending();
    private final Queue<Runnable> later = new ConcurrentLinkedQueue<>();
    private Schedulers schedulers;
    private volatile int tick;

    private Live(Core core, Region region) {
        this.core = core;
        this.region = region;
    }

    static Live connect(Core core, Region region) {
        return current = new Live(core, region);
    }

    static Live current() {
        return current;
    }

    public static Core core() {
        return current.core;
    }

    public static Region region() {
        return current.region;
    }

    public static Worlds worlds() {
        return current.worlds;
    }

    public static Entities entities() {
        return current.entities;
    }

    public static Players players() {
        return current.players;
    }

    public static Leavers leavers() {
        return current.leavers;
    }

    public static Guests guests() {
        return current.guests;
    }

    public static Cookies cookies() {
        return current.cookies;
    }

    public static Inventories inventories() {
        return current.inventories;
    }

    public static Boards boards() {
        return current.boards;
    }

    public static Maps maps() {
        return current.maps;
    }

    public static Advancements advancements() {
        return current.advancements;
    }

    public static Operators operators() {
        return current.operators;
    }

    public static Metadata metadata() {
        return current.metadata;
    }

    public static Pending pending() {
        return current.pending;
    }

    public static Schedulers schedulers() {
        return current.schedulers;
    }

    void schedulers(Schedulers schedulers) {
        this.schedulers = schedulers;
    }

    /** Returns when the core has done what this thread told it to do, or at once with false on other threads than that of the server. */
    public static boolean settle() {
        if (!onServerThread()) {
            return false;
        }
        if (region().isUnanswered()) {
            try {
                core().worldLoaded(0, 0, 0);
            } catch (OpException e) {
                return true; // any answer will do, because the core takes one after the other
            }
        }
        return true;
    }

    /** Runs something at the start of the next tick. */
    public static void nextTick(Runnable action) {
        current.later.add(action);
    }

    void runLater() {
        for (int left = later.size(); left > 0; left--) {
            try {
                later.remove().run();
            } catch (RuntimeException e) {
                logger().log(Level.WARNING, "Something that had to wait for this tick failed", e);
            }
        }
    }

    public static int tick() {
        return current.tick;
    }

    void tick(int tick) {
        this.tick = tick;
    }

    public static boolean onServerThread() {
        return Thread.currentThread() == current.serverThread;
    }

    public static Logger logger() {
        return HostContext.current().logger();
    }

    /** What the core cannot do yet is named once and has no effect. All other failures of an op go to the plugin. */
    public static void requireRefusal(OpException failure) {
        if (failure.code != Err.UNSUPPORTED) {
            throw failure;
        }
        Missing.refused(failure);
    }

    /** An entity that is gone has an answer of its own. All other failures of an op go to the plugin. */
    public static void requireGone(OpException failure) {
        if (failure.code != Err.GONE) {
            throw failure;
        }
    }
}
