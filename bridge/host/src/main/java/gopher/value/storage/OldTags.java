package gopher.value.storage;

import gopher.value.data.Forms;
import gopher.value.nbt.Compound;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import org.bukkit.inventory.ItemFlag;

/** Items from before 1.20.5, which had one tag for everything. The names in it have not changed since 1.13. */
final class OldTags {
    private static final List<ItemFlag> FLAG_BITS = List.of(ItemFlag.HIDE_ENCHANTS, ItemFlag.HIDE_ATTRIBUTES,
            ItemFlag.HIDE_UNBREAKABLE, ItemFlag.HIDE_DESTROYS, ItemFlag.HIDE_PLACED_ON,
            ItemFlag.HIDE_ADDITIONAL_TOOLTIP, ItemFlag.HIDE_DYE, ItemFlag.HIDE_ARMOR_TRIM);
    private static final int LARGEST_LEVEL = 255;
    private static final List<String> OPERATIONS = List.of("add_value", "add_multiplied_base", "add_multiplied_total");
    private static final List<String> EXPLOSIONS = List.of("small_ball", "large_ball", "star", "creeper", "burst");

    private final Map<String, Object> rest;
    private final Compound.Builder components = Compound.builder();
    private final String item;

    private OldTags(Compound tag, String item) {
        rest = new LinkedHashMap<>(tag.entries());
        this.item = item;
    }

    /** The components with the same meaning. What nobody knows becomes custom data, as in the game. */
    static Compound toComponents(Compound tag, String item) {
        OldTags old = new OldTags(tag, item);
        old.convert();
        Compound result = old.components.build();
        return old.rest.isEmpty() ? result
                : result.with("minecraft:custom_data", Compound.owning(new LinkedHashMap<>(old.rest)));
    }

    private Object take(String key) {
        return rest.remove(key);
    }

    private void put(String component, Object value) {
        components.put("minecraft:" + component, value);
    }

    private void move(String key, String component) {
        put(component, take(key));
    }

    private void convert() {
        if (take("display") instanceof Compound display) {
            put("custom_name", display.get("Name"));
            put("lore", display.get("Lore"));
            put("dyed_color", display.get("color"));
            put("map_color", display.get("MapColor"));
        }
        move("Damage", "damage");
        move("RepairCost", "repair_cost");
        move("map", "map_id");
        move("instrument", "instrument");
        move("BlockStateTag", "block_state");
        put("enchantments", enchantments(take("Enchantments")));
        put("stored_enchantments", enchantments(take("StoredEnchantments")));
        put("unbreakable", take("Unbreakable") instanceof Number flag && flag.byteValue() != 0 ? Compound.EMPTY : null);
        put("custom_model_data", take("CustomModelData") instanceof Number number
                ? Compound.of("floats", List.of(number.floatValue())) : null);
        put("attribute_modifiers", modifiers(take("AttributeModifiers")));
        hide(take("HideFlags"));
        put("profile", profile(take("SkullOwner")));
        put("trim", take("Trim"));
        convertPotion();
        convertBook();
        convertFireworks();
        put("bundle_contents", items(take("Items")));
        boolean charged = take("Charged") instanceof Number flag && flag.byteValue() != 0;
        List<Object> projectiles = items(take("ChargedProjectiles"));
        put("charged_projectiles", charged ? projectiles : null);
        put("recipes", take("Recipes"));
        put("entity_data", take("EntityTag") instanceof Compound entity && entity.has("id") ? entity : null);
        if (take("BlockEntityTag") instanceof Compound block) {
            convertBlock(block);
        }
        convertCompass();
    }

    private static Object enchantments(Object list) {
        if (!(list instanceof List<?> elements)) {
            return null;
        }
        Compound.Builder levels = Compound.builder();
        for (Object element : elements) {
            Compound enchantment = (Compound) element;
            int level = enchantment.integer("lvl", 0);
            if (level > 0 && enchantment.string("id") instanceof String id) {
                boolean renamed = id.equals("minecraft:sweeping") || id.equals("sweeping");
                levels.put(renamed ? "minecraft:sweeping_edge" : id, Math.min(level, LARGEST_LEVEL));
            }
        }
        return levels.build();
    }

    private static Object modifiers(Object list) {
        if (!(list instanceof List<?> elements)) {
            return null;
        }
        List<Object> modifiers = new ArrayList<>();
        for (Object element : elements) {
            Compound old = (Compound) element;
            Object id = old.get("UUID") instanceof int[] parts ? Forms.uuid(parts) : UUID.randomUUID();
            String slot = old.string("Slot");
            modifiers.add(Compound.builder()
                    .put("type", OldComponents.attributeName(old.string("AttributeName")))
                    .put("id", "minecraft:" + id).put("amount", old.get("Amount"))
                    .put("operation", OPERATIONS.get(Math.clamp(old.integer("Operation", 0), 0, 2)))
                    .put("slot", slot == null ? "any" : slot).build());
        }
        return modifiers;
    }

    private void hide(Object flags) {
        List<Object> hidden = new ArrayList<>();
        for (int i = 0; flags instanceof Number bits && i < FLAG_BITS.size(); i++) {
            if ((bits.intValue() >> i & 1) == 0) {
                continue;
            }
            if (FLAG_BITS.get(i) == ItemFlag.HIDE_ADDITIONAL_TOOLTIP) {
                put("hide_additional_tooltip", Compound.EMPTY);
            } else {
                hidden.addAll(TooltipParts.of(FLAG_BITS.get(i)));
            }
        }
        put("tooltip_display", hidden.isEmpty() ? null : Compound.of("hidden_components", hidden));
    }

    private static Object profile(Object owner) {
        if (!(owner instanceof Compound profile)) {
            return owner instanceof String name && !name.isBlank() ? Compound.of("name", name) : null;
        }
        List<Object> properties = new ArrayList<>();
        if (profile.compound("Properties") instanceof Compound byName) {
            byName.forEach((name, values) -> {
                for (Object value : (List<?>) values) {
                    Compound property = (Compound) value;
                    properties.add(Compound.builder().put("name", name).put("value", property.get("Value"))
                            .put("signature", property.get("Signature")).build());
                }
            });
        }
        return Compound.builder().put("id", profile.get("Id")).put("name", profile.get("Name"))
                .put("properties", properties).build();
    }

    private void convertPotion() {
        Object potion = take("Potion");
        Object color = take("CustomPotionColor");
        Object effects = rest.containsKey("custom_potion_effects")
                ? take("custom_potion_effects") : take("CustomPotionEffects");
        if (potion == null && color == null && effects == null) {
            return;
        }
        boolean none = potion instanceof String name && name.endsWith("empty");
        put("potion_contents", Compound.builder().put("potion", none ? null : potion).put("custom_color", color)
                .put("custom_effects", effects).build());
    }

    private void convertBook() {
        boolean written = item.equals("minecraft:written_book");
        Object pages = take("pages");
        Object title = take("title");
        Object author = take("author");
        Object generation = take("generation");
        take("resolved");
        if (written && (title != null || pages != null)) {
            List<Object> texts = pages instanceof List<?> list
                    ? list.stream().map(page -> (Object) Compound.of("raw", page)).toList() : List.of();
            put("written_book_content", Compound.builder()
                    .put("title", Compound.of("raw", title == null ? "" : title))
                    .put("author", author == null ? "" : author).put("generation", generation)
                    .put("pages", texts).put("resolved", true).build());
        } else if (pages != null) {
            put("writable_book_content", Compound.of("pages", pages));
        }
    }

    private static Object explosion(Compound old) {
        return Compound.builder().put("shape", EXPLOSIONS.get(Math.clamp(old.integer("Type", 0), 0, 4)))
                .put("colors", old.get("Colors")).put("fade_colors", old.get("FadeColors"))
                .put("has_trail", old.get("Trail")).put("has_twinkle", old.get("Flicker")).build();
    }

    private void convertFireworks() {
        put("firework_explosion", take("Explosion") instanceof Compound single ? explosion(single) : null);
        if (take("Fireworks") instanceof Compound fireworks) {
            put("fireworks", Compound.builder().put("flight_duration", fireworks.get("Flight"))
                    .put("explosions", fireworks.list("Explosions").stream()
                            .map(old -> explosion((Compound) old)).toList()).build());
        }
    }

    private static List<Object> items(Object list) {
        if (!(list instanceof List<?> elements)) {
            return null;
        }
        List<Object> items = new ArrayList<>();
        for (Object element : elements) {
            if (((Compound) element).string("id") instanceof String id && !id.endsWith(":air")) {
                items.add(StackStorage.fromOldItem((Compound) element));
            }
        }
        return items;
    }

    private void convertBlock(Compound block) {
        Compound left = block;
        if (block.get("Items") instanceof List<?> stacks) {
            List<Object> slots = new ArrayList<>();
            for (Object element : stacks) {
                Compound stack = (Compound) element;
                slots.add(Compound.builder().put("slot", stack.integer("Slot", 0) & 0xFF)
                        .put("item", StackStorage.fromOldItem(stack)).build());
            }
            put("container", slots);
            left = left.without("Items");
        }
        if (left.get("Base") instanceof Number base) {
            put("base_color", OldColors.byId(base.intValue()));
            left = left.without("Base");
        }
        if (left.get("Patterns") instanceof List<?> patterns) {
            put("banner_patterns", OldColors.patterns(patterns));
            left = left.without("Patterns");
        }
        if (left.has("id") && left.size() > 1) {
            put("block_entity_data", left);
        }
    }

    private void convertCompass() {
        Object position = take("LodestonePos");
        Object dimension = take("LodestoneDimension");
        Object tracked = take("LodestoneTracked");
        if (tracked != null || position != null) {
            Compound target = position instanceof Compound at && dimension != null
                    ? Compound.builder().put("dimension", dimension).put("pos", new int[] {at.integer("X", 0),
                            at.integer("Y", 0), at.integer("Z", 0)}).build() : null;
            put("lodestone_tracker", Compound.builder().put("target", target).put("tracked", tracked).build());
        }
    }
}
