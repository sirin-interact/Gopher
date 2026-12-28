package gopher.value.meta;

import gopher.value.block.BlockWorld;
import gopher.value.data.Forms;
import gopher.value.item.Enchantments;
import gopher.value.item.Stacks;
import gopher.value.nbt.Compound;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import org.bukkit.Material;
import org.bukkit.MusicInstrument;
import org.bukkit.NamespacedKey;
import org.bukkit.Tag;
import org.bukkit.block.BlockState;
import org.bukkit.enchantments.Enchantment;
import org.bukkit.inventory.ItemStack;

/** Items that hold other things: items, recipes, enchantments, blocks with content and sounds. */
public final class ContentMetas {
    private ContentMetas() {}

    private static List<ItemStack> stacks(HostMeta meta, String component) {
        List<ItemStack> stacks = new ArrayList<>();
        if (meta.has(component)) {
            meta.patch().list("minecraft:" + component).forEach(template ->
                    stacks.add(Stacks.fromTemplate((Compound) template)));
        }
        return stacks;
    }

    private static void write(HostMeta meta, String component, List<ItemStack> stacks) {
        List<Object> templates = new ArrayList<>();
        for (ItemStack stack : stacks == null ? List.<ItemStack>of() : stacks) {
            if (stack != null && !stack.isEmpty()) {
                templates.add(Stacks.toTemplate(stack));
            }
        }
        meta.set(component, templates.isEmpty() ? null : templates);
    }

    private static void add(HostMeta meta, String component, ItemStack stack) {
        if (stack == null || stack.isEmpty()) {
            throw new IllegalArgumentException("an empty stack cannot be put into an item");
        }
        List<ItemStack> stacks = stacks(meta, component);
        stacks.add(stack);
        write(meta, component, stacks);
    }

    public static final class Bundle {
        private static final String CONTENTS = "bundle_contents";

        private Bundle() {}

        public static boolean hasItems(HostMeta self) {
            return !getItems(self).isEmpty();
        }

        public static List<ItemStack> getItems(HostMeta self) {
            return stacks(self, CONTENTS);
        }

        public static void setItems(HostMeta self, List<ItemStack> items) {
            write(self, CONTENTS, items);
        }

        public static void addItem(HostMeta self, ItemStack item) {
            add(self, CONTENTS, item);
        }
    }

    public static final class Crossbow {
        private static final String PROJECTILES = "charged_projectiles";

        private Crossbow() {}

        public static boolean hasChargedProjectiles(HostMeta self) {
            return !getChargedProjectiles(self).isEmpty();
        }

        public static List<ItemStack> getChargedProjectiles(HostMeta self) {
            return stacks(self, PROJECTILES);
        }

        public static void setChargedProjectiles(HostMeta self, List<ItemStack> projectiles) {
            if (projectiles != null) {
                projectiles.forEach(Crossbow::requireProjectile);
            }
            write(self, PROJECTILES, projectiles);
        }

        public static void addChargedProjectile(HostMeta self, ItemStack projectile) {
            requireProjectile(projectile);
            add(self, PROJECTILES, projectile);
        }

        private static void requireProjectile(ItemStack stack) {
            if (stack.getType() != Material.FIREWORK_ROCKET && !Tag.ITEMS_ARROWS.isTagged(stack.getType())) {
                throw new IllegalArgumentException("a crossbow cannot shoot " + stack.getType());
            }
        }
    }

    public static final class KnowledgeBook {
        private static final String RECIPES = "recipes";

        private KnowledgeBook() {}

        public static boolean hasRecipes(HostMeta self) {
            return !getRecipes(self).isEmpty();
        }

        public static List<NamespacedKey> getRecipes(HostMeta self) {
            List<NamespacedKey> recipes = new ArrayList<>();
            if (self.has(RECIPES)) {
                self.patch().list("minecraft:" + RECIPES).forEach(name ->
                        recipes.add(NamespacedKey.fromString((String) name)));
            }
            return recipes;
        }

        public static void setRecipes(HostMeta self, List<NamespacedKey> recipes) {
            self.set(RECIPES, recipes == null || recipes.isEmpty() ? null
                    : recipes.stream().map(NamespacedKey::toString).toList());
        }

        public static void addRecipe(HostMeta self, NamespacedKey... recipes) {
            List<NamespacedKey> known = getRecipes(self);
            known.addAll(List.of(recipes));
            setRecipes(self, known);
        }
    }

    public static final class EnchantedBook {
        private static final String STORED = "stored_enchantments";

        private EnchantedBook() {}

        private static Compound levels(HostMeta self) {
            return self.get(STORED) instanceof Compound levels ? levels : Compound.EMPTY;
        }

        public static boolean hasStoredEnchants(HostMeta self) {
            return !levels(self).isEmpty();
        }

        public static boolean hasStoredEnchant(HostMeta self, Enchantment enchantment) {
            return getStoredEnchantLevel(self, enchantment) > 0;
        }

        public static int getStoredEnchantLevel(HostMeta self, Enchantment enchantment) {
            return Enchantments.level(levels(self), enchantment);
        }

        public static Map<Enchantment, Integer> getStoredEnchants(HostMeta self) {
            return Enchantments.toJava(levels(self));
        }

        public static boolean addStoredEnchant(HostMeta self, Enchantment enchantment, int level, boolean ignore) {
            return self.addTo(STORED, enchantment, level, ignore);
        }

        public static boolean removeStoredEnchant(HostMeta self, Enchantment enchantment) {
            boolean known = hasStoredEnchant(self, enchantment);
            if (known) {
                self.set(STORED, Enchantments.with(levels(self), enchantment, 0));
            }
            return known;
        }

        public static boolean hasConflictingStoredEnchant(HostMeta self, Enchantment enchantment) {
            return getStoredEnchants(self).keySet().stream().anyMatch(enchantment::conflictsWith);
        }
    }

    public static final class BlockStates {
        private BlockStates() {}

        public static boolean hasBlockState(HostMeta self) {
            return MetaKinds.componentsOf("BlockStateMeta").stream().anyMatch(self.patch()::has);
        }

        public static BlockState getBlockState(HostMeta self) {
            return BlockWorld.current().fromItem(self.kind(), self.patch());
        }

        public static void setBlockState(HostMeta self, BlockState state) {
            clearBlockState(self);
            BlockWorld.current().toItem(state).forEach((component, value) ->
                    self.set(component.substring(component.indexOf(':') + 1), value));
        }

        public static void clearBlockState(HostMeta self) {
            for (String component : MetaKinds.componentsOf("BlockStateMeta")) {
                self.set(component.substring(component.indexOf(':') + 1), null);
            }
        }
    }

    public static final class Instrument {
        private Instrument() {}

        public static MusicInstrument getInstrument(HostMeta self) {
            return HostMeta.element(MusicInstrument.class, self.get("instrument"));
        }

        public static void setInstrument(HostMeta self, MusicInstrument instrument) {
            self.set("instrument", instrument == null ? null : Forms.toStored(instrument));
        }
    }
}
