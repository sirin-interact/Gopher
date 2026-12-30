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
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.Registry;
import org.bukkit.Server;
import org.bukkit.World;
import org.bukkit.block.Block;
import org.bukkit.block.BlockState;
import org.bukkit.block.data.BlockData;
import org.bukkit.configuration.file.YamlConfiguration;
import org.bukkit.enchantments.Enchantment;
import org.bukkit.entity.Player;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.meta.ItemMeta;
import org.bukkit.material.MaterialData;

/**
 * Bodies for API members that plugins still call although they are gone. A replacement for an instance method takes the
 * receiver first.
 */
public final class RemovedMembers {
    private static final String MATERIAL = "org/bukkit/Material";
    private static final String OLD_NAME = "LEGACY_";
    private static final String ACTION = "net/kyori/adventure/text/event/ClickEvent$Action";
    private static final String ITEM_META = "org/bukkit/inventory/meta/ItemMeta";
    private static final String ITEM_STACK = "org/bukkit/inventory/ItemStack";
    private static final String BLOCK = "org/bukkit/block/Block";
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
            Map.entry(BLOCK + ".getTypeId()", "typeId"),
            Map.entry(BLOCK + ".setTypeId(I)", "setTypeId"),
            Map.entry(BLOCK + ".setTypeId(IZ)", "setTypeId"),
            Map.entry(BLOCK + ".setTypeIdAndData(IBZ)", "setTypeIdAndData"),
            Map.entry(BLOCK + ".setData(B)", "setData"),
            Map.entry(BLOCK + ".setData(BZ)", "setData"),
            Map.entry("org/bukkit/block/BlockState.getTypeId()", "typeId"),
            Map.entry("org/bukkit/block/BlockState.setTypeId(I)", "setTypeId"),
            Map.entry("org/bukkit/World.getBlockTypeIdAt(III)", "blockTypeIdAt"),
            Map.entry("org/bukkit/World.getBlockTypeIdAt(Lorg/bukkit/Location;)", "blockTypeIdAt"),
            Map.entry("org/bukkit/entity/Player.sendBlockChange(Lorg/bukkit/Location;IB)", "sendBlockChange"),
            Map.entry(ITEM_STACK + ".getTypeId()", "typeId"),
            Map.entry(ITEM_STACK + ".setTypeId(I)", "setTypeId"),
            Map.entry(ACTION + ".values()", "clickActions"),
            Map.entry(ACTION + ".valueOf(Ljava/lang/String;)", "clickAction"),
            Map.entry(ACTION + ".ordinal()", "clickActionOrdinal"));

    /** The same for plugins from before 1.13, where these members exist but mean something else. */
    private static final Map<String, String> LEGACY_REPLACEMENTS = Map.ofEntries(
            Map.entry(MATERIAL + ".getId()", "idOf"),
            Map.entry(MATERIAL + ".name()", "oldName"),
            Map.entry(MATERIAL + ".toString()", "oldName"),
            Map.entry(MATERIAL + ".getMaterial(I)", "oldMaterial"),
            Map.entry(MATERIAL + ".getMaterial(Ljava/lang/String;)", "oldMaterial"),
            Map.entry(MATERIAL + ".valueOf(Ljava/lang/String;)", "oldMaterialValue"),
            Map.entry(MATERIAL + ".matchMaterial(Ljava/lang/String;)", "oldMaterialMatch"),
            Map.entry(ITEM_STACK + ".getDurability()", "durability"),
            Map.entry(ITEM_STACK + ".setDurability(S)", "setDurability"),
            Map.entry(ITEM_STACK + ".getData()", "itemData"),
            Map.entry("org/bukkit/material/MaterialData.toItemStack(I)", "materialDataItem"),
            Map.entry("org/bukkit/material/MaterialData.toItemStack()", "materialDataItem"));

    /** The same for all others, who do not know about the old materials. */
    private static final Map<String, String> PRESENT_REPLACEMENTS = Map.of(MATERIAL + ".values()", "presentMaterials");

    /**
     * Old constructors of ItemStack, by parameters, to a method that makes such an item. The new object then copies it.
     */
    private static final Map<String, String> ITEM_CONSTRUCTORS = Map.of(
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
        String method = (legacyPlugin ? LEGACY_REPLACEMENTS : PRESENT_REPLACEMENTS).get(member);
        method = method == null ? REPLACEMENTS.get(member) : method;
        if (method == null) {
            return null;
        }
        MethodTypeDesc onStatic = TYPES.get(method + parameters);
        MethodTypeDesc onReceiver = TYPES.get(method + "(L" + owner + ";" + parameters.substring(1));
        return new Replacement(method, onStatic == null ? onReceiver : onStatic);
    }

    /** Whether the member exists, but has another meaning for plugins from after 1.13. */
    static boolean differsToday(String owner, String name, String parameters) {
        return PRESENT_REPLACEMENTS.containsKey(owner + '.' + name + parameters);
    }

    /** Many plugins go through all materials, and the old ones have neither keys nor blocks. */
    public static Material[] presentMaterials() {
        return LegacyMaterials.PRESENT.clone();
    }

    static Replacement itemFactory(String parameters) {
        String method = ITEM_CONSTRUCTORS.get(parameters);
        return method == null ? null : new Replacement(method, TYPES.get(method + parameters));
    }

    public static ItemStack legacyItem(Material material, int amount, short data) {
        Material variant = LegacyMaterials.variant(material, data);
        return variant == null ? new ItemStack(modernMaterial(material), amount, data) : new ItemStack(variant, amount);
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

    /** For plugins that know the materials of today and still use one that is gone. */
    public static Material legacyMaterial(String name) {
        return LegacyMaterials.modern(name, 0);
    }

    // Plugins from before 1.13 keep the old constants. These turn into present ones on their way into the API and back.

    public static Material modernMaterial(Material material) {
        return LegacyMaterials.modern(material, 0);
    }

    public static Material oldBlock(Material material) {
        return LegacyMaterials.blockOf(material);
    }

    public static Material oldItem(Material material) {
        return LegacyMaterials.itemOf(material);
    }

    public static String oldName(Material material) {
        return material.isLegacy() ? material.name().substring(OLD_NAME.length()) : material.name();
    }

    public static Material oldMaterial(String name) {
        Material old = Material.getMaterial(OLD_NAME + name);
        return old == null ? Material.getMaterial(name) : old;
    }

    public static Material oldMaterial(int id) {
        for (Material material : Material.values()) {
            if (material.isLegacy() && material.getId() == id) {
                return material;
            }
        }
        return null;
    }

    public static Material oldMaterialValue(String name) {
        Material material = oldMaterial(name);
        if (material == null) {
            throw new IllegalArgumentException("No enum constant org.bukkit.Material." + name);
        }
        return material;
    }

    public static Material oldMaterialMatch(String name) {
        Material old = null;
        try {
            old = oldMaterial(Integer.parseInt(name));
        } catch (NumberFormatException e) {
            old = oldMaterial(name.toUpperCase(Locale.ROOT).replaceAll("\\s+", "_").replaceAll("\\W", ""));
        }
        return old == null ? Material.matchMaterial(name) : old;
    }

    /** Materials that are newer than numbers count as air. */
    public static int idOf(Material material) {
        return material.isLegacy() ? material.getId() : 0;
    }

    public static int typeId(Block block) {
        return idOf(LegacyMaterials.blockOf(block.getType()));
    }

    public static boolean setTypeId(Block block, int id) {
        return setTypeId(block, id, true);
    }

    public static boolean setTypeId(Block block, int id, boolean physics) {
        return setTypeIdAndData(block, id, (byte) 0, physics);
    }

    public static boolean setTypeIdAndData(Block block, int id, byte data, boolean physics) {
        block.setBlockData(blockById(id, data), physics);
        return true;
    }

    public static void setData(Block block, byte data) {
        setData(block, data, true);
    }

    public static void setData(Block block, byte data, boolean physics) {
        block.setBlockData(Bukkit.getUnsafe().fromLegacy(block.getType(), data), physics);
    }

    private static BlockData blockById(int id, byte data) {
        Material material = oldMaterial(id);
        return Bukkit.getUnsafe().fromLegacy(material == null ? Material.LEGACY_AIR : material, data);
    }

    public static int typeId(BlockState block) {
        return idOf(LegacyMaterials.blockOf(block.getType()));
    }

    public static boolean setTypeId(BlockState block, int id) {
        block.setBlockData(blockById(id, (byte) 0));
        return true;
    }

    public static int blockTypeIdAt(World world, int x, int y, int z) {
        return typeId(world.getBlockAt(x, y, z));
    }

    public static int blockTypeIdAt(World world, Location at) {
        return typeId(world.getBlockAt(at));
    }

    public static void sendBlockChange(Player player, Location at, int id, byte data) {
        player.sendBlockChange(at, blockById(id, data));
    }

    public static int typeId(ItemStack item) {
        return idOf(LegacyMaterials.itemOf(item.getType()));
    }

    public static void setTypeId(ItemStack item, int id) {
        Material material = materialById(id);
        item.setType(material == null ? Material.AIR : material);
    }

    /** The color of wool was the damage of the item. */
    public static short durability(ItemStack item) {
        short damage = item.getDurability();
        return damage == 0 ? LegacyMaterials.itemNumber(item.getType()) : damage;
    }

    public static void setDurability(ItemStack item, short durability) {
        Material variant = item.getType().getMaxDurability() > 0 ? null
                : LegacyMaterials.variant(item.getType(), durability);
        if (variant == null) {
            item.setDurability(durability);
        } else if (variant != item.getType()) {
            item.setType(variant);
        }
    }

    public static MaterialData itemData(ItemStack item) {
        Material old = LegacyMaterials.itemOf(item.getType());
        return old.isLegacy() ? old.getNewData((byte) durability(item)) : item.getData();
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
        File file = HostContext.current().serverFolder().resolve(path).toFile();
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
