package gopher.value.data;

import com.google.common.base.CaseFormat;
import java.lang.reflect.Method;
import java.util.HashMap;
import java.util.Map;
import java.util.Set;

/** Which part of a stored value the methods of the API read and write. */
final class FieldNames {
    static final String WHOLE = "";

    /** Values that consist of a single thing, which the game stores without a name. */
    private static final Set<String> SINGLE = Set.of("BannerPatternLayers", "BundleContents", "ChargedProjectiles",
            "ItemContainerContents", "DyedItemColor", "MapItemColor", "ItemLore", "ItemEnchantments", "MapId",
            "OminousBottleAmplifier", "JukeboxPlayable", "SulfurCubeContent", "UseRemainder", "SuspiciousStewEffects",
            "ItemAdventurePredicate", "ItemAttributeModifiers", "MapDecorations", "ItemArmorTrim");

    /** Where the API uses another word than the game. */
    private static final Map<String, String> RENAMED = Map.ofEntries(
            Map.entry("Consumable.consumeEffects", "on_consume_effects"),
            Map.entry("Consumable.effects", "on_consume_effects"),
            Map.entry("Consumable.addEffect", "on_consume_effects"),
            Map.entry("DeathProtection.addEffect", "death_effects"),
            Map.entry("BlocksAttacks.disableSound", "disabled_sound"),
            Map.entry("Equippable.shearSound", "shearing_sound"),
            Map.entry("Fireworks.effects", "explosions"),
            Map.entry("Fireworks.addEffect", "explosions"),
            Map.entry("SignText.lines", "messages"),
            Map.entry("Repairable.types", "items"),
            Map.entry("RemoveStatusEffects.removeEffects", "effects"),
            Map.entry("ConfirmationType.yesButton", "yes"),
            Map.entry("ConfirmationType.noButton", "no"),
            Map.entry("SingleOptionDialogInput.entries", "options"),
            Map.entry("InstrumentRegistryEntry.duration", "use_duration"),
            Map.entry("SoundEventRegistryEntry.location", "sound_id"),
            Map.entry("SoundEventRegistryEntry.fixedRange", "range"),
            Map.entry("TrimMaterialRegistryEntry.baseAssetPath", "asset_name"),
            Map.entry("TrimMaterialRegistryEntry.assetPathOverrides", "override_armor_assets"),
            Map.entry("WritableBookContent.addFilteredPage", "pages"),
            Map.entry("WrittenBookContent.addFilteredPage", "pages"),
            Map.entry("WrittenBookContent.filteredTitle", "title"));
    private static final Map<String, String> SNAKE = new HashMap<>();

    private FieldNames() {}

    static String ofGetter(Method method) {
        return of(method.getDeclaringClass().getSimpleName(), method.getName());
    }

    /** Adders have the singular or the plural of the field in their name. */
    static String ofAdder(String type, String method) {
        String singular = method.endsWith("s") ? method.substring(0, method.length() - 1) : method;
        if (SINGLE.contains(type)) {
            return WHOLE;
        }
        String renamed = RENAMED.get(type + '.' + singular);
        return renamed != null ? renamed : snake(singular.substring("add".length())) + 's';
    }

    static String of(String type, String method) {
        if (SINGLE.contains(type)) {
            return WHOLE;
        }
        String renamed = RENAMED.get(type + '.' + method);
        return renamed != null ? renamed : snake(method);
    }

    private static String snake(String name) {
        synchronized (SNAKE) {
            return SNAKE.computeIfAbsent(name, camel -> CaseFormat.LOWER_CAMEL.to(CaseFormat.LOWER_UNDERSCORE,
                    Character.toLowerCase(camel.charAt(0)) + camel.substring(1)));
        }
    }
}
