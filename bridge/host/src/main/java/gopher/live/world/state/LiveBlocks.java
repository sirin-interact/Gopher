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
            "minecraft:lock", "lock", "minecraft:bees", "bees",
            "minecraft:pot_decorations", "sherds");
    private static final String LOOT = "minecraft:container_loot";
    private static final String TABLE = "LootTable";
    private static final String SEED = "LootTableSeed";
    private static final String POT = "minecraft:decorated_pot";
    private static final String IN_POT = "item";
    /** Since 26.3 signs keep their texts and their wax in components, too. */
    private static final int SIGN_COMPONENTS = 777;
    private static final Map<String, String> SIGN_TEXTS =
            Map.of("minecraft:sign_text_front", "front_text", "minecraft:sign_text_back", "back_text");
    private static final Compound NO_TEXT = Compound.builder().put("messages", List.of("", "", "", ""))
            .put("color", "black").put("has_glowing_text", false).build();
    private static final String WAXED = "minecraft:waxed";
    private static final String IS_WAXED = "is_waxed";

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
        Compound loot = components.compound(LOOT);
        if (loot != null) {
            tile.put(TABLE, loot.get("loot_table")).put(SEED, loot.get("seed"));
        }
        List<Object> container = components.list(CONTAINER);
        String kind = BlockStates.entityOf(data);
        if (!container.isEmpty() && POT.equals(kind)) {
            tile.put(IN_POT, toSaved(container.getFirst()).without("Slot"));
        } else if (!container.isEmpty()) {
            tile.put(ITEMS, container.stream().map(LiveBlocks::toSaved).toList());
        }
        if (isSign(kind)) {
            SIGN_TEXTS.forEach((component, key) -> tile.put(key, components.get(component)));
            tile.put(IS_WAXED, components.has(WAXED) ? true : null);
        }
        return BlockStates.create(null, data, tile.build(), true);
    }

    private static boolean isSign(String kind) {
        return "minecraft:sign".equals(kind) || "minecraft:hanging_sign".equals(kind);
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
        if (rest.remove(TABLE) instanceof String table) {
            components.put(LOOT, Compound.builder().put("loot_table", table).put("seed", rest.remove(SEED)).build());
        }
        String kind = BlockStates.entityOf(state.getBlockData());
        if (rest.remove(ITEMS) instanceof List<?> items && !items.isEmpty()) {
            components.put(CONTAINER, items.stream().map(LiveBlocks::toComponent).toList());
        }
        if (POT.equals(kind) && rest.remove(IN_POT) instanceof Compound item) {
            components.put(CONTAINER, List.of(toComponent(item)));
        }
        if (isSign(kind) && Values.current().protocol() >= SIGN_COMPONENTS) {
            SIGN_TEXTS.forEach((component, key) -> {
                Object text = rest.remove(key);
                components.put(component, NO_TEXT.equals(text) ? null : text);
            });
            if (rest.remove(IS_WAXED) instanceof Number waxed && waxed.byteValue() != 0) {
                components.put(WAXED, Compound.EMPTY);
            }
        }
        if (!rest.isEmpty()) {
            rest.putIfAbsent("id", kind);
            components.put(ENTITY_DATA, Compound.owning(rest));
        }
        return components.build();
    }
}
