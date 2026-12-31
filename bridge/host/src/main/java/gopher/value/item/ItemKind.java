package gopher.value.item;

import gopher.value.component.ComponentShapes;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import org.bukkit.Material;
import org.bukkit.inventory.meta.ItemMeta;

/** One type of item with everything that is the same for all its stacks. */
public final class ItemKind {
    private static final int LARGEST_STACK = 64;

    private final ItemKinds kinds;
    private final int id;
    private final String name;
    private volatile Compound defaults;
    private volatile Class<? extends ItemMeta> metaType;
    private Material material;

    ItemKind(ItemKinds kinds, int id, String name) {
        this.kinds = kinds;
        this.id = id;
        this.name = name;
    }

    void material(Material material) {
        this.material = material;
    }

    /** Network id. */
    public int id() {
        return id;
    }

    public String name() {
        return name;
    }

    /** The constant of the API, or null for an item that the API does not know. */
    public Material material() {
        return material;
    }

    public boolean isAir() {
        return material == Material.AIR;
    }

    /** The components of a stack nobody has changed. */
    public Compound defaults() {
        Compound known = defaults;
        if (known == null) {
            defaults = known = kinds.defaults(id);
        }
        return known;
    }

    public int maxStackSize() {
        return defaults().integer("minecraft:max_stack_size", LARGEST_STACK);
    }

    public int maxDurability() {
        return defaults().integer("minecraft:max_damage", 0);
    }

    public String translationKey() {
        return kinds.translation(id);
    }

    /** What stays in the crafting grid, or null. */
    public ItemKind remainder() {
        return kinds.remainder(id);
    }

    /** Names of the classes that implement the item in the game, the most specific one first. */
    public List<String> classes() {
        return kinds.classes(id);
    }

    /** Ticks in a furnace, or 0. */
    public int burnTime() {
        return kinds.burnTime(id);
    }

    /** From 0 to 1. */
    public float compostChance() {
        return kinds.compostChance(id);
    }

    /** The block this item places, or null. */
    public String block() {
        return kinds.block(id);
    }

    /** The type of block entity that the block of this item has, or null. */
    public String blockEntity() {
        return kinds.blockEntity(id);
    }

    /** The entity a spawn egg, boat or minecart makes, or null. */
    public String entity() {
        return kinds.entity(id);
    }

    /** The kind of meta, which is ItemMeta itself for most items. */
    public Class<? extends ItemMeta> metaType() {
        Class<? extends ItemMeta> known = metaType;
        if (known == null) {
            metaType = known = kinds.metaType(name);
        }
        return known;
    }

    /** Leaves out what does not differ from the defaults. The values must be normalised already. */
    Compound withoutDefaults(Compound patch) {
        Map<String, Object> result = null;
        for (Map.Entry<String, Object> entry : patch.entries().entrySet()) {
            if (isDefault(entry.getKey(), entry.getValue())) {
                if (result == null) {
                    result = new LinkedHashMap<>(patch.entries());
                }
                result.remove(entry.getKey());
            }
        }
        return result == null ? patch : Compound.owning(result);
    }

    private boolean isDefault(String key, Object value) {
        return key.startsWith(ComponentShapes.REMOVED)
                ? !defaults().has(key.substring(1))
                : Nbt.equal(value, defaults().get(key));
    }

    @Override
    public String toString() {
        return name;
    }
}
