package gopher.nms;

import static gopher.nms.Official.call;
import static gopher.nms.Official.create;
import static gopher.nms.Official.get;
import static gopher.nms.Official.type;

import gopher.live.world.state.HostBlockState;
import gopher.value.nbt.Compound;
import gopher.value.persistent.DataContainer;
import java.util.Map;
import java.util.Queue;
import java.util.concurrent.ConcurrentLinkedQueue;
import org.bukkit.block.Block;
import org.bukkit.block.TileState;

/** Lends official block entities of blocks in the core. What plugins change in them is stored there. */
public final class TileAccess {
    private static final String[] PLACE = {"id", "x", "y", "z"};
    private static final Class<?> CONTAINER = type("world.Container");
    /** Those that plugins got in the present call and in earlier ones since the last tick. */
    private static final Queue<Loan> FRESH = new ConcurrentLinkedQueue<>();
    private static final Queue<Loan> EARLIER = new ConcurrentLinkedQueue<>();

    private static final class Loan {
        private final Block block;
        private final Object official;
        private Compound before;

        Loan(Block block, Object official) {
            this.block = block;
            this.official = official;
            before = known(official);
        }
    }

    private TileAccess() {}

    public static Object at(Object level, Object position) {
        Block block = LevelAccess.block(level, position);
        if (!(block.getState() instanceof HostBlockState state) || state.tile() == null) {
            return null;
        }
        Object official = make(position, LevelAccess.blockState(level, position), state);
        if (official != null) {
            call(official, "setLevel", level);
            Official.set(official, "lentBlock", block);
            Official.set(official, "persistentDataContainer", state instanceof TileState tile ? tile.getPersistentDataContainer() : null);
            FRESH.add(new Loan(block, official));
        }
        return official;
    }

    static Object make(Object position, Object block, HostBlockState state) {
        return Official.callStatic(type("world.level.block.entity.BlockEntity"), "loadStatic", position, block,
                Bridges.toTag(state.tile().with("id", state.kindOfTile())), Internals.hollow().data().access);
    }

    /** The official form of what a state of the API stands for: what is in the world, or the content of the copy. */
    public static Object ofState(Object state) {
        HostBlockState host = (HostBlockState) state;
        return host.hasPlace() ? at(Handles.level(host.getWorld()), Spots.position(host)) : ofCopy(host);
    }

    public static Object ofCopy(Object state) {
        HostBlockState host = (HostBlockState) state;
        Object official = host.tile() == null ? null : make(Spots.position(host), Handles.blockState(host), host);
        if (official != null) {
            Compound[] before = {known(official)};
            host.twin(content -> {
                Compound now = known(official);
                Compound earlier = before[0];
                before[0] = now;
                return now.equals(earlier) ? content : merged(earlier, now, content);
            });
        }
        return official;
    }

    public static Object tagOfCopy(Object state) {
        HostBlockState host = (HostBlockState) state;
        return Bridges.toTag(host.tile().with("id", host.kindOfTile()));
    }

    public static void loadCopy(Object state, Object tag) {
        Compound content = Bridges.fromTag(tag);
        for (String key : PLACE) {
            content = content.without(key);
        }
        ((HostBlockState) state).tile(content);
    }

    /** What the official class knows. Data of plugins is not among it. */
    static Compound known(Object official) {
        return Bridges.fromTag(call(official, Grafts.REPLACED + "saveWithoutMetadata", Internals.hollow().data().access));
    }

    /** Nobody has to remember that, because every one of them is looked at again. */
    public static void changed(Object level, Object position) {}

    /** Before the core goes on, because items must not be in the hands of somebody who has taken them and here as well. */
    static void collect() {
        for (Loan loan = FRESH.poll(); loan != null; loan = FRESH.poll()) {
            if (CONTAINER.isInstance(loan.official)) {
                settle(loan);
            }
            EARLIER.add(loan);
        }
    }

    /** Changes that went around the load method are found at the end of the tick. */
    static void settle() {
        collect();
        for (Loan loan = EARLIER.poll(); loan != null; loan = EARLIER.poll()) {
            settle(loan);
        }
    }

    private static void settle(Loan loan) {
        Hollow.attempt(() -> {
            Compound before = loan.before;
            Compound now = known(loan.official);
            if (now.equals(before) || !(loan.block.getState() instanceof HostBlockState state) || state.tile() == null) {
                return;
            }
            loan.before = now;
            store(state, merged(before, now, state.tile()));
        });
    }

    /** A tile with what has become different in its official form. */
    static Compound merged(Compound before, Compound now, Compound content) {
        Compound tile = content;
        for (String key : before.entries().keySet()) {
            tile = now.has(key) ? tile : tile.without(key);
        }
        for (Map.Entry<String, Object> entry : now.entries().entrySet()) {
            tile = entry.getValue().equals(before.get(entry.getKey())) ? tile : tile.with(entry.getKey(), entry.getValue());
        }
        return tile;
    }

    private static void store(HostBlockState state, Compound tile) {
        Compound content = tile;
        for (String key : PLACE) {
            content = content.without(key);
        }
        state.tile(content);
        state.update(true, false);
    }

    public static void load(Object official, Object input) {
        call(official, Grafts.REPLACED + "loadWithComponents", input);
        if (get(official, "lentBlock") instanceof Block block && block.getState() instanceof HostBlockState state
                && Official.hasField(input.getClass(), "input")) {
            store(state, Bridges.fromTag(get(input, "input")));
        }
    }

    public static void saveAll(Object official, Object output) {
        call(official, Grafts.REPLACED + "saveWithFullMetadata", output);
        addPluginData(official, output);
    }

    public static void save(Object official, Object output) {
        call(official, Grafts.REPLACED + "saveWithoutMetadata", output);
        addPluginData(official, output);
    }

    /** What goes over the methods that return a tag needs an output of its own first. */
    public static Object saveAsTag(Object official, Object registries) {
        Object output = output(registries);
        save(official, output);
        return call(output, "buildResult");
    }

    /** Something to write into that becomes a tag. */
    static Object output(Object registries) {
        return Official.callStatic(type("world.level.storage.TagValueOutput"), "createWithContext",
                Official.constant(type("util.ProblemReporter"), "DISCARDING"), registries);
    }

    private static void addPluginData(Object official, Object output) {
        if (get(official, "lentBlock") instanceof Block block && block.getState() instanceof HostBlockState state
                && state.tile() != null && state.tile().get(DataContainer.STORED) instanceof Compound data) {
            call(get(output, "output"), "put", DataContainer.STORED, Bridges.toTag(data));
        }
    }
}
