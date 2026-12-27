package gopher.relink;

import gopher.boot.HostContext;
import gopher.synth.ClassSpec;
import gopher.synth.HostObject;
import gopher.synth.MethodInfo;
import gopher.synth.Synthesizer;
import java.io.File;
import java.lang.constant.MethodTypeDesc;
import java.lang.invoke.MethodType;
import java.lang.reflect.Method;
import java.lang.reflect.Modifier;
import java.util.HashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import net.kyori.adventure.text.event.ClickEvent;
import org.bukkit.Bukkit;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.Registry;
import org.bukkit.Server;
import org.bukkit.configuration.file.YamlConfiguration;
import org.bukkit.enchantments.Enchantment;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.meta.ItemMeta;
import org.bukkit.material.MaterialData;

/**
 * Bodies for API members that plugins still call although they are gone. A replacement for an instance method takes the
 * receiver first.
 */
public final class RemovedMembers {
    private static final String ACTION = "net/kyori/adventure/text/event/ClickEvent$Action";
    private static final String ITEM_META = "org/bukkit/inventory/meta/ItemMeta";
    static final String ITEM_META_SPIGOT = "org.bukkit.inventory.meta.ItemMeta$Spigot";

    /** Removed member, by owner, name and parameters, to the method here. */
    private static final Map<String, String> REPLACEMENTS = Map.ofEntries(
            Map.entry("org/bukkit/Material.getMaterial(I)", "materialById"),
            Map.entry("org/bukkit/enchantments/Enchantment.getById(I)", "enchantmentById"),
            Map.entry("org/bukkit/enchantments/Enchantment.getId()", "enchantmentId"),
            Map.entry("org/bukkit/Server$Spigot.getConfig()", "bukkitConfig"),
            Map.entry("org/bukkit/Server$Spigot.getBukkitConfig()", "bukkitConfig"),
            Map.entry("org/bukkit/Server$Spigot.getSpigotConfig()", "spigotConfig"),
            Map.entry("org/bukkit/Server$Spigot.getPaperConfig()", "paperConfig"),
            Map.entry(ITEM_META + ".spigot()", "itemMetaSpigot"),
            Map.entry(ACTION + ".values()", "clickActions"),
            Map.entry(ACTION + ".valueOf(Ljava/lang/String;)", "clickAction"),
            Map.entry(ACTION + ".ordinal()", "clickActionOrdinal"));

    /** The same for plugins from before 1.13, where these members exist but mean something else. */
    private static final Map<String, String> LEGACY_REPLACEMENTS = Map.of(
            "org/bukkit/Material.getId()", "legacyMaterialId",
            "org/bukkit/Material.getMaterial(Ljava/lang/String;)", "legacyMaterial",
            "org/bukkit/Material.valueOf(Ljava/lang/String;)", "legacyMaterialValue",
            "org/bukkit/Material.matchMaterial(Ljava/lang/String;)", "legacyMaterialMatch",
            "org/bukkit/material/MaterialData.toItemStack(I)", "materialDataItem",
            "org/bukkit/material/MaterialData.toItemStack()", "materialDataItem");

    /**
     * Old constructors of ItemStack, by parameters, to a method that makes such an item. The new object then copies it.
     */
    private static final Map<String, String> LEGACY_ITEM_CONSTRUCTORS = Map.of(
            "(Lorg/bukkit/Material;IS)", "legacyItem",
            "(Lorg/bukkit/Material;ISLjava/lang/Byte;)", "legacyItem",
            "(I)", "legacyItem",
            "(II)", "legacyItem",
            "(IIS)", "legacyItem");

    private static final List<String> ENCHANTMENTS = List.of("protection", "fire_protection", "feather_falling",
            "blast_protection", "projectile_protection", "respiration", "aqua_affinity", "thorns", "depth_strider",
            "frost_walker", "binding_curse");
    private static final Map<Integer, String> OTHER_ENCHANTMENTS = Map.ofEntries(
            Map.entry(16, "sharpness"), Map.entry(17, "smite"), Map.entry(18, "bane_of_arthropods"),
            Map.entry(19, "knockback"), Map.entry(20, "fire_aspect"), Map.entry(21, "looting"),
            Map.entry(22, "sweeping_edge"), Map.entry(32, "efficiency"), Map.entry(33, "silk_touch"),
            Map.entry(34, "unbreaking"), Map.entry(35, "fortune"), Map.entry(48, "power"), Map.entry(49, "punch"),
            Map.entry(50, "flame"), Map.entry(51, "infinity"), Map.entry(61, "luck_of_the_sea"),
            Map.entry(62, "lure"), Map.entry(70, "mending"), Map.entry(71, "vanishing_curse"));

    /** Public methods of this class by name and parameters. */
    private static final Map<String, MethodTypeDesc> TYPES = new HashMap<>();

    static {
        for (Method method : RemovedMembers.class.getDeclaredMethods()) {
            if (Modifier.isPublic(method.getModifiers())) {
                String descriptor = MethodType.methodType(method.getReturnType(), method.getParameterTypes())
                        .toMethodDescriptorString();
                TYPES.put(method.getName() + MethodInfo.parameters(descriptor), MethodTypeDesc.ofDescriptor(descriptor));
            }
        }
    }

    /** A method of this class and its type. */
    record Replacement(String name, MethodTypeDesc type) {}

    private RemovedMembers() {}

    /** Registers classes that the API no longer has. */
    public static void install(Synthesizer synthesizer) {
        synthesizer.register(ClassSpec.named(ITEM_META_SPIGOT).extending(ItemMetaSpigot.class.getName()));
    }

    static Replacement find(String owner, String name, String parameters, boolean legacyPlugin) {
        String member = owner + '.' + name + parameters;
        String method = legacyPlugin ? LEGACY_REPLACEMENTS.get(member) : null;
        method = method == null ? REPLACEMENTS.get(member) : method;
        if (method == null) {
            return null;
        }
        MethodTypeDesc onStatic = TYPES.get(method + parameters);
        MethodTypeDesc onReceiver = TYPES.get(method + "(L" + owner + ";" + parameters.substring(1));
        return new Replacement(method, onStatic == null ? onReceiver : onStatic);
    }

    static Replacement itemFactory(String parameters) {
        String method = LEGACY_ITEM_CONSTRUCTORS.get(parameters);
        return method == null ? null : new Replacement(method, TYPES.get(method + parameters));
    }

    public static ItemStack legacyItem(Material material, int amount, short data) {
        Material variant = LegacyMaterials.variant(material, data);
        return variant == null ? new ItemStack(material, amount, data) : new ItemStack(variant, amount);
    }

    public static ItemStack legacyItem(Material material, int amount, short damage, Byte data) {
        return legacyItem(material, amount, data == null ? damage : data);
    }

    public static ItemStack legacyItem(int id) {
        return legacyItem(id, 1);
    }

    public static ItemStack legacyItem(int id, int amount) {
        return legacyItem(id, amount, (short) 0);
    }

    public static ItemStack legacyItem(int id, int amount, short data) {
        return legacyItem(materialById(id), amount, data);
    }

    public static ItemStack materialDataItem(MaterialData self) {
        return materialDataItem(self, 1);
    }

    public static ItemStack materialDataItem(MaterialData self, int amount) {
        return legacyItem(self.getItemType(), amount, self.getData());
    }

    public static Material materialById(int id) {
        for (Material material : Material.values()) {
            if (material.isLegacy() && material.getId() == id) {
                return LegacyMaterials.modern(material, 0);
            }
        }
        return null;
    }

    public static int legacyMaterialId(Material material) {
        return LegacyMaterials.legacy(material).getId();
    }

    public static Material legacyMaterial(String name) {
        return LegacyMaterials.modern(name, 0);
    }

    public static Material legacyMaterialValue(String name) {
        Material material = legacyMaterial(name);
        if (material == null) {
            throw new IllegalArgumentException("No enum constant org.bukkit.Material." + name);
        }
        return material;
    }

    public static Material legacyMaterialMatch(String name) {
        Material material = Material.matchMaterial(name);
        return material != null ? material
                : legacyMaterial(name.toUpperCase(Locale.ROOT).replaceAll("\\s+", "_").replaceAll("\\W", ""));
    }

    public static Enchantment enchantmentById(int id) {
        String key = id >= 0 && id < ENCHANTMENTS.size() ? ENCHANTMENTS.get(id) : OTHER_ENCHANTMENTS.get(id);
        return key == null ? null : Registry.ENCHANTMENT.get(NamespacedKey.minecraft(key));
    }

    public static int enchantmentId(Enchantment enchantment) {
        String key = enchantment.getKey().getKey();
        int id = ENCHANTMENTS.indexOf(key);
        if (id >= 0) {
            return id;
        }
        for (Map.Entry<Integer, String> entry : OTHER_ENCHANTMENTS.entrySet()) {
            if (entry.getValue().equals(key)) {
                return entry.getKey();
            }
        }
        return -1;
    }

    public static YamlConfiguration bukkitConfig(Server.Spigot self) {
        return config("bukkit.yml");
    }

    public static YamlConfiguration spigotConfig(Server.Spigot self) {
        return config("spigot.yml");
    }

    public static YamlConfiguration paperConfig(Server.Spigot self) {
        return config("config/paper-global.yml");
    }

    private static YamlConfiguration config(String path) {
        File file = new File(Bukkit.getWorldContainer(), path);
        return file.exists() ? YamlConfiguration.loadConfiguration(file) : new YamlConfiguration();
    }

    public static Object itemMetaSpigot(ItemMeta self) {
        Synthesizer synthesizer = HostContext.current().synthesizer();
        return synthesizer.instantiate(synthesizer.load(ITEM_META_SPIGOT), self);
    }

    /** The class that ItemMeta#spigot used to return. */
    public abstract static class ItemMetaSpigot {
        private ItemMeta meta() {
            return HostObject.stateOf(this);
        }

        public void setUnbreakable(boolean unbreakable) {
            meta().setUnbreakable(unbreakable);
        }

        public boolean isUnbreakable() {
            return meta().isUnbreakable();
        }
    }

    private static List<ClickEvent.Action<?>> actions() {
        return List.copyOf(ClickEvent.Action.NAMES.values());
    }

    public static ClickEvent.Action<?>[] clickActions() {
        return actions().toArray(ClickEvent.Action<?>[]::new);
    }

    public static ClickEvent.Action<?> clickAction(String name) {
        ClickEvent.Action<?> action = ClickEvent.Action.NAMES.value(name.toLowerCase(Locale.ROOT));
        if (action == null) {
            throw new IllegalArgumentException("No constant ClickEvent.Action." + name);
        }
        return action;
    }

    public static int clickActionOrdinal(ClickEvent.Action<?> self) {
        return actions().indexOf(self);
    }
}
