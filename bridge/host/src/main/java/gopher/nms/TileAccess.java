package gopher.nms;

import static gopher.nms.Official.call;
import static gopher.nms.Official.create;
import static gopher.nms.Official.get;
import static gopher.nms.Official.type;

import gopher.live.world.state.HostBlockState;
import gopher.value.nbt.Compound;
import gopher.value.persistent.DataContainer;
import java.util.Queue;
import java.util.concurrent.ConcurrentLinkedQueue;
import org.bukkit.block.Block;

/** Lends official block entities of blocks in the core. What plugins change in them is stored there. */
public final class TileAccess {
    private static final String[] PLACE = {"id", "x", "y", "z"};
    /** Those that plugins got in this tick, with what they held. */
    private static final Queue<Loan> LOANS = new ConcurrentLinkedQueue<>();

    private record Loan(Block block, Object official, Compound before) {}

    private TileAccess() {}

    public static Object at(Object level, Object position) {
        Block block = LevelAccess.block(level, position);
        if (!(block.getState() instanceof HostBlockState state) || state.tile() == null) {
            return null;
        }
        Compound tile = state.tile().with("id", state.kindOfTile());
        Object official = Official.callStatic(type("world.level.block.entity.BlockEntity"), "loadStatic", position,
                LevelAccess.blockState(level, position), Bridges.toTag(tile), Internals.hollow().data().access);
        if (official != null) {
            call(official, "setLevel", level);
            Official.set(official, "lentBlock", block);
            LOANS.add(new Loan(block, official, known(official)));
        }
        return official;
    }

    /** What the official class knows. Data of plugins is not among it. */
    private static Compound known(Object official) {
        return Bridges.fromTag(call(official, Grafts.REPLACED + "saveWithoutMetadata", Internals.hollow().data().access));
    }

    /** Nobody has to remember that, because every one of them is looked at again. */
    public static void changed(Object level, Object position) {}

    /** Changes that went around the load method are found at the end of the tick. */
    static void settle() {
        for (int left = LOANS.size(); left > 0; left--) {
            Loan loan = LOANS.remove();
            Hollow.attempt(() -> settle(loan));
        }
    }

    private static void settle(Loan loan) {
        Compound now = known(loan.official);
        if (!now.equals(loan.before) && loan.block.getState() instanceof HostBlockState state && state.tile() != null) {
            store(state, Compound.builder().putAll(state.tile()).putAll(now).build());
        }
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
        Object output = Official.callStatic(type("world.level.storage.TagValueOutput"), "createWithContext",
                Official.constant(type("util.ProblemReporter"), "DISCARDING"), registries);
        save(official, output);
        return call(output, "buildResult");
    }

    private static void addPluginData(Object official, Object output) {
        if (get(official, "lentBlock") instanceof Block block && block.getState() instanceof HostBlockState state
                && state.tile() != null && state.tile().get(DataContainer.STORED) instanceof Compound data) {
            call(get(output, "output"), "put", DataContainer.STORED, Bridges.toTag(data));
        }
    }
}
