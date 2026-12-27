package gopher.value.storage;

import java.util.List;
import org.bukkit.inventory.ItemFlag;

/** The components whose lines in the tooltip a flag hides. */
public final class TooltipParts {
    static final List<Object> ADDITIONAL = List.of("minecraft:banner_patterns", "minecraft:bees",
            "minecraft:block_entity_data", "minecraft:block_state", "minecraft:bundle_contents",
            "minecraft:charged_projectiles", "minecraft:container", "minecraft:container_loot",
            "minecraft:firework_explosion", "minecraft:fireworks", "minecraft:instrument", "minecraft:map_id",
            "minecraft:painting/variant", "minecraft:pot_decorations", "minecraft:potion_contents",
            "minecraft:tropical_fish/pattern", "minecraft:written_book_content");

    private TooltipParts() {}

    public static List<Object> of(ItemFlag flag) {
        return switch (flag) {
            case HIDE_ENCHANTS -> List.of("minecraft:enchantments");
            case HIDE_ATTRIBUTES -> List.of("minecraft:attribute_modifiers");
            case HIDE_UNBREAKABLE -> List.of("minecraft:unbreakable");
            case HIDE_DESTROYS -> List.of("minecraft:can_break");
            case HIDE_PLACED_ON -> List.of("minecraft:can_place_on");
            case HIDE_ADDITIONAL_TOOLTIP -> ADDITIONAL;
            case HIDE_DYE -> List.of("minecraft:dyed_color");
            case HIDE_ARMOR_TRIM -> List.of("minecraft:trim");
            case HIDE_STORED_ENCHANTS -> List.of("minecraft:stored_enchantments");
        };
    }
}
