package gopher.live.world.state;

import gopher.value.Values;
import gopher.value.block.BlockForms;
import gopher.value.block.BlockWorld;
import gopher.value.item.ItemKind;
import gopher.value.nbt.Compound;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import org.bukkit.Location;
import org.bukkit.block.BlockState;
import org.bukkit.block.data.BlockData;

/** What items and block data need from the blocks of the worlds. */
public final class LiveBlocks implements BlockWorld {
    private static final String ENTITY_DATA = "minecraft:block_entity_data";
    private static final String SHIELD = "minecraft:shield";
    private static final String STATE = "minecraft:block_state";
    private static final String CONTAINER = "minecraft:container";
    private static final String ITEMS = "Items";
    /** Values that an item keeps as a component of its own and a block entity under a key. */
    private static final Map<String, String> SHARED = Map.of(
            "minecraft:banner_patterns", "patterns", "minecraft:profile", "profile",
            "minecraft:note_block_sound", "note_block_sound", "minecraft:custom_name", "CustomName",
            "minecraft:lock", "lock", "minecraft:container_loot", "LootTable", "minecraft:bees", "bees",
            "minecraft:pot_decorations", "sherds");

    /** Only the blocks in the way are looked at. The core decides the rest when the block is placed. */
    @Override
    public boolean isSupported(BlockData block, Location location) {
        return location.getWorld() != null && location.getBlock().isReplaceable();
    }

    @Override
    public BlockState stateOf(BlockData block) {
        return BlockStates.create(null, block, null, true);
    }

    @Override
    public BlockState fromItem(ItemKind item, Compound components) {
        String block = item.name().equals(SHIELD) ? bannerOf(components) : item.block();
        if (block == null) {
            throw new IllegalArgumentException(item + " places no block");
        }
        BlockData data = BlockForms.of(Values.current().blocks().byName(block).defaultState());
        Compound properties = components.compound(STATE);
        if (properties != null) {
            data = BlockForms.with(data, properties.entries());
        }
        Compound entity = components.compound(ENTITY_DATA);
        Compound.Builder tile = Compound.builder();
        if (entity != null) {
            tile.putAll(entity.without("id"));
        }
        SHARED.forEach((component, key) -> tile.put(key, components.get(component)));
        List<Object> container = components.list(CONTAINER);
        if (!container.isEmpty()) {
            tile.put(ITEMS, container.stream().map(LiveBlocks::toSaved).toList());
        }
        return BlockStates.create(null, data, tile.build(), true);
    }

    /** A shield shows the patterns of a banner. */
    private static String bannerOf(Compound components) {
        String color = components.string("minecraft:base_color");
        return "minecraft:" + (color == null ? "white" : color) + "_banner";
    }

    /** {slot: 3, item: {id, count}} becomes {Slot: 3b, id, count}. */
    private static Compound toSaved(Object slot) {
        Compound entry = (Compound) slot;
        return entry.compound("item").with("Slot", (byte) entry.integer("slot", 0));
    }

    private static Compound toComponent(Object saved) {
        Compound item = (Compound) saved;
        return Compound.builder().put("slot", item.integer("Slot", 0) & 0xFF).put("item", item.without("Slot")).build();
    }

    @Override
    public Compound toItem(BlockState state) {
        HostBlockState block = (HostBlockState) state;
        Compound.Builder components = Compound.builder();
        Map<String, Object> rest = new LinkedHashMap<>(block.tile() == null ? Map.of() : block.tile().entries());
        SHARED.forEach((component, key) -> components.put(component, rest.remove(key)));
        if (rest.remove(ITEMS) instanceof List<?> items && !items.isEmpty()) {
            components.put(CONTAINER, items.stream().map(LiveBlocks::toComponent).toList());
        }
        if (!rest.isEmpty()) {
            rest.putIfAbsent("id", BlockStates.entityOf(state.getBlockData()));
            components.put(ENTITY_DATA, Compound.owning(rest));
        }
        return components.build();
    }
}
