package gopher.scenario;

import gopher.boot.HostContext;
import gopher.boot.registry.Element;
import gopher.synth.HostObject;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import org.bukkit.Material;
import org.bukkit.enchantments.Enchantment;
import org.bukkit.inventory.ItemFactory;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.ItemType;
import org.bukkit.inventory.meta.ItemMeta;

/** Items that know their type, amount and a few properties. */
public abstract class FakeItems implements ItemFactory {
    @Override
    public ItemMeta getItemMeta(Material type) {
        return type.isAir() ? null : meta(new LinkedHashMap<>());
    }

    @Override
    public boolean isApplicable(ItemMeta meta, ItemStack item) {
        return true;
    }

    @Override
    public boolean isApplicable(ItemMeta meta, Material type) {
        return true;
    }

    @Override
    public ItemMeta asMetaFor(ItemMeta meta, Material type) {
        return meta;
    }

    @Override
    public ItemMeta asMetaFor(ItemMeta meta, ItemStack item) {
        return meta;
    }

    static ItemStack empty() {
        return new Stack(Material.AIR, 0);
    }

    private static ItemMeta meta(Map<String, Object> properties) {
        return HostContext.current().synthesizer().create(ItemMeta.class.getName(), properties, MetaTraits.class.getName());
    }

    static final class Stack extends ItemStack {
        private Material type;
        private int amount;
        private ItemMeta meta;

        Stack(Material type, int amount) {
            this.type = type;
            this.amount = amount;
        }

        @Override
        public Material getType() {
            return amount <= 0 ? Material.AIR : type;
        }

        @Override
        public void setType(Material type) {
            this.type = type;
        }

        @Override
        public int getAmount() {
            return amount;
        }

        @Override
        public void setAmount(int amount) {
            this.amount = amount;
        }

        @Override
        public boolean isEmpty() {
            return amount <= 0 || type.isAir();
        }

        @Override
        public Stack clone() {
            Stack copy = new Stack(type, amount);
            copy.meta = meta == null ? null : meta.clone();
            return copy;
        }

        @Override
        public boolean hasItemMeta() {
            return meta != null;
        }

        @Override
        public ItemMeta getItemMeta() {
            return meta == null ? FakeItems.meta(new LinkedHashMap<>()) : meta.clone();
        }

        @Override
        public boolean setItemMeta(ItemMeta meta) {
            this.meta = meta;
            return true;
        }

        @Override
        public short getDurability() {
            return 0;
        }

        @Override
        public void setDurability(short value) {}

        @Override
        public boolean isSimilar(ItemStack other) {
            return other != null && other.getType() == getType();
        }

        @Override
        public boolean equals(Object other) {
            return other instanceof ItemStack stack && isSimilar(stack) && stack.getAmount() == amount;
        }

        @Override
        public int hashCode() {
            return type.hashCode();
        }

        @Override
        public String toString() {
            return type + " x " + amount;
        }
    }

    public static final class TypeTraits {
        private TypeTraits() {}

        private static Material material(Object self) {
            return Material.getMaterial(Element.of(self).key().getKey().toUpperCase(Locale.ROOT));
        }

        public static ItemType.Typed<?> typed(Object self) {
            return (ItemType.Typed<?>) self;
        }

        public static Material asMaterial(Object self) {
            return material(self);
        }

        public static ItemStack createItemStack(Object self) {
            return new Stack(material(self), 1);
        }

        public static ItemStack createItemStack(Object self, int amount) {
            return new Stack(material(self), amount);
        }

        public static int getMaxStackSize(Object self) {
            return 64;
        }
    }

    public static final class EnchantmentTraits {
        private EnchantmentTraits() {}

        public static int getMaxLevel(Object self) {
            return Element.of(self).definition().get("max_level").getAsInt();
        }

        public static int getStartLevel(Object self) {
            return 1;
        }

        public static boolean isCursed(Object self) {
            return false;
        }
    }

    public static final class MetaTraits {
        private MetaTraits() {}

        private static Map<String, Object> properties(Object self) {
            return HostObject.stateOf(self);
        }

        public static boolean hasDisplayName(Object self) {
            return properties(self).containsKey("name");
        }

        public static String getDisplayName(Object self) {
            return (String) properties(self).getOrDefault("name", "");
        }

        public static void setDisplayName(Object self, String name) {
            properties(self).put("name", name);
        }

        @SuppressWarnings("unchecked")
        public static List<String> getLore(Object self) {
            List<String> lore = (List<String>) properties(self).get("lore");
            return lore == null ? null : new ArrayList<>(lore);
        }

        public static void setLore(Object self, List<String> lore) {
            properties(self).put("lore", lore);
        }

        public static boolean isUnbreakable(Object self) {
            return Boolean.TRUE.equals(properties(self).get("unbreakable"));
        }

        public static void setUnbreakable(Object self, boolean value) {
            properties(self).put("unbreakable", value);
        }

        public static boolean hasEnchants(Object self) {
            return false;
        }

        public static Map<Enchantment, Integer> getEnchants(Object self) {
            return Map.of();
        }

        public static ItemMeta clone(Object self) {
            return meta(new LinkedHashMap<>(properties(self)));
        }
    }
}
