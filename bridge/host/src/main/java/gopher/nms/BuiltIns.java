package gopher.nms;

import static gopher.nms.Official.call;
import static gopher.nms.Official.constant;
import static gopher.nms.Official.get;
import static gopher.nms.Official.type;

import gopher.gen.AddedBlock;
import gopher.gen.AddedItem;
import gopher.gen.AddedProperty;
import gopher.gen.AddedState;
import gopher.value.Values;
import gopher.value.block.BlockKind;
import gopher.value.item.ItemKind;
import java.util.ArrayList;
import java.util.Collection;
import java.util.List;
import org.bukkit.Material;

/** The suffix of the official block, block state and item registries registered during bootstrap. */
public record BuiltIns(List<AddedBlock> blocks, List<AddedItem> items) {
    private static final int LIMIT = 1 << 16;
    private static final BuiltIns NONE = new BuiltIns(List.of(), List.of());

    /** No plugins needing server internals means there are no official classes to load. */
    public static BuiltIns discover() {
        OfficialData data = Internals.registryData();
        if (data == null) {
            return NONE;
        }
        Values values = Values.current();
        int blocks = values.shapes().vocabulary().names("block").size();
        int items = values.shapes().vocabulary().names("item").size();
        int states = values.blocks().stateCount();
        Class<?> registries = type("core.registries.BuiltInRegistries");
        Object blockTable = constant(registries, "BLOCK");
        Object itemTable = constant(registries, "ITEM");
        Object stateTable = constant(type("world.level.block.Block"), "BLOCK_STATE_REGISTRY");
        int blockCount = count(blockTable, blocks, "blocks");
        int itemCount = count(itemTable, items, "items");
        int stateCount = count(stateTable, states, "block states");
        if (blocks == blockCount && items == itemCount && states == stateCount) {
            return NONE;
        }
        checkOriginals(values, blockTable, itemTable, stateTable, blocks, items);
        List<AddedBlock> newBlocks = new ArrayList<>(blockCount - blocks);
        List<AddedItem> newItems = new ArrayList<>(itemCount - items);
        int next = states;
        for (int id = blocks; id < blockCount; id++) {
            Object block = entry(blockTable, id);
            OfficialData.bindTags(block);
            String name = nameOf(blockTable, block);
            Object definition = call(block, "getStateDefinition");
            List<?> all = (List<?>) call(definition, "getPossibleStates");
            if (all.isEmpty() || all.size() > stateCount - next) {
                throw new IllegalStateException(name + " has no complete range in the block state registry");
            }
            List<AddedProperty> properties = properties(definition);
            int first = next;
            int usual = (int) call(stateTable, "getId", call(block, "defaultBlockState"));
            Material material = Constants.ofBlock(block);
            BlockKind base = material == null ? null : values.blocks().of(material);
            if (base == null || base.material().isAir()) {
                base = values.blocks().of((boolean) get(block, "hasCollision") ? Material.STONE : Material.STRUCTURE_VOID);
            }
            List<AddedState> added = new ArrayList<>(all.size());
            for (Object state : all) {
                if (entry(stateTable, next) != state) {
                    throw new IllegalStateException("Unexpected state " + next + " of " + name);
                }
                added.add(new AddedState(base.defaultState(), (float) get(state, "destroySpeed"),
                        (int) call(state, "getLightEmission")));
                next++;
            }
            if (usual < first || usual >= next) {
                throw new IllegalStateException(name + " has no registered default state");
            }
            newBlocks.add(new AddedBlock(name, first, usual, properties, List.copyOf(added)));
        }
        if (next != stateCount) {
            throw new IllegalStateException((stateCount - next) + " block states without a registered block");
        }
        data.bindItems(itemTable, items, itemCount);
        for (int id = items; id < itemCount; id++) {
            Object item = entry(itemTable, id);
            int block = -1;
            ItemKind base = null;
            if (type("world.item.BlockItem").isInstance(item)) {
                Object placed = call(item, "getBlock");
                block = (int) call(blockTable, "getId", placed);
                if (block < 0 || block >= blockCount) {
                    throw new IllegalStateException(nameOf(itemTable, item) + " places an unknown block");
                }
                BlockKind kind = block < blocks ? values.blocks().byId(block)
                        : values.blocks().ofState(newBlocks.get(block - blocks).states().getFirst().display());
                if (kind.material() != null) {
                    base = values.items().of(kind.material());
                }
            }
            if (base == null || base.isAir()) {
                base = values.items().of(Material.PAPER);
            }
            int stack = (int) call(item, "getDefaultMaxStackSize");
            if (stack < 1 || stack > 99) {
                throw new IllegalStateException("Invalid maximum stack size " + stack + " for " + nameOf(itemTable, item));
            }
            newItems.add(new AddedItem(nameOf(itemTable, item), base.id(), block, stack));
        }
        data.palettes = ChunkPalettes.added(values, states, stateCount, newBlocks);
        Bridges.reserveStates(stateCount);
        return new BuiltIns(List.copyOf(newBlocks), List.copyOf(newItems));
    }

    /** Existing numeric ids are already in use in the version pack. Check them once, only when a plugin adds entries. */
    private static void checkOriginals(Values values, Object blockTable, Object itemTable, Object stateTable, int blocks, int items) {
        for (int id = 0; id < blocks; id++) {
            BlockKind kind = values.blocks().byId(id);
            Object block = entry(blockTable, id);
            if (!kind.name().equals(nameOf(blockTable, block))
                    || call(stateTable, "byId", kind.defaultState()) != call(block, "defaultBlockState")) {
                throw new IllegalStateException("Changed block or default state at " + id + " (" + kind.name() + ")");
            }
            List<?> states = (List<?>) call(call(block, "getStateDefinition"), "getPossibleStates");
            if (states.size() != kind.stateCount()) {
                throw new IllegalStateException("Changed state count of " + kind.name());
            }
            for (int i = 0; i < states.size(); i++) {
                if (call(stateTable, "byId", kind.firstState() + i) != states.get(i)) {
                    throw new IllegalStateException("Changed state " + (kind.firstState() + i) + " of " + kind.name());
                }
            }
        }
        for (int id = 0; id < items; id++) {
            String name = values.items().byId(id).name();
            if (!name.equals(nameOf(itemTable, entry(itemTable, id)))) {
                throw new IllegalStateException("Changed item at " + id + " (" + name + ")");
            }
        }
    }

    private static int count(Object registry, int previous, String what) {
        int count = (int) call(registry, "size");
        if (count < previous || count > LIMIT) {
            throw new IllegalStateException("Cannot change " + previous + " " + what + " to " + count);
        }
        return count;
    }

    private static Object entry(Object registry, int id) {
        Object entry = call(registry, "byId", id);
        if (entry == null || (int) call(registry, "getId", entry) != id) {
            throw new IllegalStateException("Missing or reused registry id " + id);
        }
        return entry;
    }

    private static String nameOf(Object table, Object value) {
        return Bridges.fromOfficialNamespacedKey(call(table, "getKey", value)).toString();
    }

    private static List<AddedProperty> properties(Object definition) {
        List<AddedProperty> result = new ArrayList<>();
        for (Object property : (Collection<?>) call(definition, "getProperties")) {
            List<String> names = new ArrayList<>();
            for (Object value : (Collection<?>) call(property, "getPossibleValues")) {
                names.add((String) call(property, "getName", value));
            }
            result.add(new AddedProperty((String) call(property, "getName"), List.copyOf(names)));
        }
        return List.copyOf(result);
    }
}
