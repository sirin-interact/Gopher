package gopher.value.block;

import gopher.value.item.ItemKind;
import gopher.value.nbt.Compound;
import org.bukkit.Location;
import org.bukkit.block.BlockState;
import org.bukkit.block.data.BlockData;

/** What block data and items need from the blocks of a world. The live objects supply it. */
public interface BlockWorld {
    /** Whether the block would stay at this place. */
    boolean isSupported(BlockData block, Location location);

    /** A state without a place. */
    BlockState stateOf(BlockData block);

    /** The state a block would have after this item was placed. */
    BlockState fromItem(ItemKind item, Compound components);

    /** The components of an item that places a block in this state, by full name and in disk form. */
    Compound toItem(BlockState state);

    static BlockWorld current() {
        return Holder.current;
    }

    static void install(BlockWorld world) {
        Holder.current = world;
    }

    /** Refuses to answer until somebody can. */
    final class Holder {
        private static volatile BlockWorld current = new BlockWorld() {
            private static UnsupportedOperationException missing() {
                return new UnsupportedOperationException("Gopher does not implement block states yet");
            }

            @Override
            public boolean isSupported(BlockData block, Location location) {
                throw missing();
            }

            @Override
            public BlockState stateOf(BlockData block) {
                throw missing();
            }

            @Override
            public BlockState fromItem(ItemKind item, Compound components) {
                throw missing();
            }

            @Override
            public Compound toItem(BlockState state) {
                throw missing();
            }
        };

        private Holder() {}
    }
}
