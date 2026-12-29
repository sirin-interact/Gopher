package gopher.live.world;

import gopher.gen.BlockSet;
import gopher.gen.OpException;
import gopher.gen.Tree;
import gopher.live.Enums;
import gopher.live.Live;
import gopher.live.world.state.BlockStates;
import gopher.value.block.BlockForms;
import java.util.ArrayList;
import java.util.List;
import java.util.Random;
import java.util.concurrent.ThreadLocalRandom;
import java.util.function.Consumer;
import java.util.function.Predicate;
import java.util.function.Supplier;
import org.bukkit.BlockChangeDelegate;
import org.bukkit.Location;
import org.bukkit.TreeType;
import org.bukkit.block.BlockState;

/** Trees that plugins let grow. The core says which blocks they need, and only then the world changes. */
public final class Trees {
    private static final TreeType[] SPECIES = Enums.table(TreeType.class, Tree.values(), TreeType.TREE);

    private Trees() {}

    /** No blocks when there is no room for the tree, or when the core cannot grow such a one. */
    private static List<BlockSet> plan(Location at, Random random, TreeType species) {
        long seed = random == null ? ThreadLocalRandom.current().nextLong() : random.nextLong();
        return grown(() -> Live.core().worldTree(Places.toWire(at), number(species), seed));
    }

    public static int number(TreeType species) {
        return Enums.number(SPECIES, species);
    }

    /** No blocks where the core refuses to grow a tree. */
    public static List<BlockSet> grown(Supplier<List<BlockSet>> plan) {
        try {
            return plan.get();
        } catch (OpException e) {
            Live.requireRefusal(e);
            return List.of();
        }
    }

    private static boolean plant(HostWorld world, List<BlockSet> blocks) {
        if (!blocks.isEmpty()) {
            Live.core().blockSetMany(world.id(), blocks, true);
        }
        return !blocks.isEmpty();
    }

    static boolean grow(HostWorld world, Location at, Random random, TreeType species) {
        return plant(world, plan(in(world, at), random, species));
    }

    private static Location in(HostWorld world, Location at) {
        return new Location(world, at.getX(), at.getY(), at.getZ());
    }

    static boolean grow(HostWorld world, Location at, Random random, TreeType species, Predicate<? super BlockState> wanted) {
        List<BlockSet> blocks = new ArrayList<>();
        for (BlockSet block : plan(in(world, at), random, species)) {
            BlockState state = BlockStates.planned(world.getBlockAt(block.x(), block.y(), block.z()), BlockForms.of(block.s()));
            if (wanted.test(state)) {
                blocks.add(new BlockSet(block.x(), block.y(), block.z(), BlockForms.stateOf(state.getBlockData())));
            }
        }
        return plant(world, blocks);
    }

    static boolean growChanged(
            HostWorld world, Location at, Random random, TreeType species, Consumer<? super BlockState> change) {
        return grow(world, at, random, species, state -> {
            change.accept(state);
            return true;
        });
    }

    /** The world does not change. All blocks go to the plugin. */
    static boolean grow(HostWorld world, Location at, TreeType species, BlockChangeDelegate receiver) {
        List<BlockSet> blocks = plan(in(world, at), null, species);
        for (BlockSet block : blocks) {
            receiver.setBlockData(block.x(), block.y(), block.z(), BlockForms.of(block.s()));
        }
        return !blocks.isEmpty();
    }
}
