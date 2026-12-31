package gopher.value;

import static gopher.value.Check.fails;
import static gopher.value.Check.holds;
import static gopher.value.Check.hasPack;
import static gopher.value.Check.needsPack;
import static gopher.value.Check.patch;
import static gopher.value.Check.same;

import gopher.gen.Item;
import gopher.value.item.HostStack;
import gopher.value.item.StackTexts;
import gopher.value.item.Stacks;
import io.papermc.paper.inventory.tooltip.TooltipContext;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.Random;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.format.NamedTextColor;
import org.bukkit.Bukkit;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.enchantments.Enchantment;
import org.bukkit.entity.EntityType;
import org.bukkit.inventory.EquipmentSlot;
import org.bukkit.inventory.ItemRarity;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.meta.EnchantmentStorageMeta;
import org.bukkit.inventory.meta.ItemMeta;
import org.bukkit.inventory.meta.SkullMeta;
import org.bukkit.persistence.PersistentDataType;

/** Item stacks as plugins and the bridge use them. */
@SuppressWarnings("deprecation")
final class StackChecks {
    private StackChecks() {}

    public static void everyItemCanBeStacked() {
        List<String> failed = new ArrayList<>();
        int items = 0;
        for (Material material : Material.values()) {
            if (material.isLegacy() || !material.isItem() || material.isAir()) {
                continue;
            }
            items++;
            ItemStack stack = new ItemStack(material, 2);
            ItemMeta meta = stack.getItemMeta();
            boolean fine = stack.getType() == material && stack.getAmount() == 2 && !stack.hasItemMeta()
                    && stack.setItemMeta(meta) && !stack.hasItemMeta() && stack.equals(new ItemStack(material, 2))
                    && Stacks.fromWire(Stacks.toWire(stack)).equals(stack)
                    && material.asItemType().getItemMetaClass().isInstance(meta);
            if (!fine) {
                failed.add(material.name());
            }
        }
        if (hasPack()) {
            same(List.of(), failed);
        }
        holds(items > 1000 && failed.size() < 2, "only " + items + " items");
    }

    public static void emptyStacksAreAir() {
        ItemStack empty = ItemStack.empty();
        same(Material.AIR, empty.getType());
        same(0, empty.getAmount());
        same(null, empty.getItemMeta());
        same(Item.EMPTY, Stacks.toWire(new ItemStack(Material.AIR)));
        same(empty, new ItemStack(Material.AIR));
        holds(!empty.equals(new ItemStack(Material.STONE)), "nothing equals stone");
    }

    public static void airFollowsTheLoadedRegistry() {
        var air = Stacks.of(Material.AIR, 4);
        holds(air.isEmpty(), "air with a positive count");
        same(Stacks.empty().kind(), air.kind());
        same(Material.AIR, air.kind().material());
        same(0, air.getAmount());
    }

    public static void settingAirDetachesOnlyThatView() {
        HostStack original = Stacks.of(Material.STONE, 4);
        original.addUnsafeEnchantment(Enchantment.SHARPNESS, 1);
        List<Item> written = new ArrayList<>();
        HostStack slot = Stacks.mirror(Stacks.toWire(original), changed -> written.add(Stacks.toWire(changed)));
        HostStack.Twin link = new HostStack.Twin() {
            @Override
            public void pull(HostStack stack) {}

            @Override
            public void push(HostStack stack) {
                holds(!stack.isEmpty(), "the handle was cleared");
            }
        };
        slot.twin(link);
        HostStack first = slot.view();
        HostStack other = slot.view();
        first.setType(Material.AIR);
        same(ItemStack.empty(), first);
        same(original, other);
        same(original, slot);
        same(null, first.twin());
        same(link, other.twin());
        first.setType(Material.APPLE);
        same(new ItemStack(Material.APPLE), first);
        first.setAmount(6);
        same(original, other);
        same(List.of(), written);
        other.setAmount(2);
        same(2, slot.getAmount());
        same(1, written.size());

        HostStack copy = original.clone();
        copy.setType(Material.AIR);
        copy.setAmount(7);
        copy.setType(Material.DIRT);
        same(new ItemStack(Material.DIRT), copy);
        ItemStack empty = ItemStack.empty();
        empty.setAmount(7);
        empty.setType(Material.DIRT);
        same(new ItemStack(Material.DIRT), empty);
        copy = original.clone();
        copy.setAmount(0);
        copy.setType(Material.AIR);
        copy.setAmount(4);
        same(original, copy);
    }

    public static void stackThatWasUsedUpCanBeRefilled() {
        ItemStack stack = new ItemStack(Material.STONE);
        stack.setAmount(0);
        same(Material.AIR, stack.getType());
        stack.setAmount(3);
        same(new ItemStack(Material.STONE, 3), stack);
    }

    public static void readTheOfficialStackOnceForEachAnswer() {
        HostStack root = Stacks.of(Material.STONE, 1);
        HostStack view = root.view();
        class Official implements HostStack.Twin {
            HostStack value = Stacks.of(Material.DIRT, 3);
            int reads;

            @Override
            public void pull(HostStack stack) {
                holds(stack == root, "the original stack");
                reads++;
                stack.replace(value.kind(), value.getAmount(), value.patch());
            }

            @Override
            public void push(HostStack stack) {
                throw new AssertionError("reading changed the other stack");
            }
        }
        Official other = new Official();
        root.twin(other);
        same(Material.DIRT, view.getType());
        same(1, other.reads);
        HostStack copy = view.clone();
        same(other.value, copy);
        same(2, other.reads);

        other.value = Stacks.of(Material.DIAMOND_SWORD, 1);
        other.value.editMeta(meta -> meta.setUnbreakable(true));
        holds(root.hasItemMeta(), "stale meta");
        holds(view.getItemMeta().isUnbreakable(), "unbreakable");
        same(other.value.hashCode(), view.hashCode());
        same(other.value.storedPatch(), view.storedPatch());
        same(other.value.component("minecraft:damage"), view.component("minecraft:damage"));
        same(7, other.reads);
        other.value = Stacks.empty();
        same(Material.AIR, view.getType());
        same(null, root.getItemMeta());
        same(9, other.reads);
        same(Material.DIRT, copy.getType());
        same(3, copy.getAmount());
    }

    public static void copiesOfUsedUpStacksStayEmpty() {
        ItemStack used = new ItemStack(Material.STONE, 4);
        used.addUnsafeEnchantment(Enchantment.SHARPNESS, 1);
        for (int amount : new int[] {0, -1}) {
            used.setAmount(amount);
            for (ItemStack copy : List.of(used.clone(), new ItemStack(used), used.asOne(), used.asQuantity(3))) {
                copy.setAmount(6);
                same(ItemStack.empty(), copy);
                copy.setType(Material.APPLE);
                copy.setAmount(3);
                same(ItemStack.empty(), copy);
                same(false, copy.hasItemMeta());
            }
            ItemStack changed = used.withType(Material.DIRT);
            same(ItemStack.empty(), changed);
            changed.setType(Material.APPLE);
            same(new ItemStack(Material.APPLE), changed);
            used.setAmount(4);
            same(Material.STONE, used.getType());
            same(1, used.getEnchantmentLevel(Enchantment.SHARPNESS));
        }
        ItemStack air = ItemStack.empty().clone();
        air.setType(Material.DIRT);
        same(new ItemStack(Material.DIRT), air);
    }

    public static void copiesAreIndependent() {
        ItemStack stack = new ItemStack(Material.DIAMOND_SWORD);
        ItemStack copy = stack.clone();
        copy.addUnsafeEnchantment(Enchantment.SHARPNESS, 7);
        holds(!stack.hasItemMeta() && !stack.isSimilar(copy), "the original changed");
        ItemMeta meta = copy.getItemMeta();
        meta.setUnbreakable(true);
        holds(!copy.getItemMeta().isUnbreakable(), "the meta is no copy");
        same(7, new ItemStack(copy).getEnchantmentLevel(Enchantment.SHARPNESS));
    }

    /** Plugins change what an inventory gives them and expect the slot to follow. */
    public static void compareLinkedStacksOnce() {
        class Link implements HostStack.Twin {
            int reads;

            @Override
            public void pull(HostStack stack) {
                reads++;
            }

            @Override
            public void push(HostStack stack) {
            }
        }
        HostStack left = Stacks.of(Material.STONE, 2);
        HostStack right = left.clone();
        Link a = new Link();
        Link b = new Link();
        left.twin(a);
        right.twin(b);
        same(true, left.view().equals(right));
        same(1, a.reads);
        same(1, b.reads);
        same(true, left.isSimilar(left.view()));
        same(2, a.reads);
        right.setAmount(1);
        same(true, left.isSimilar(right));
        same(false, left.equals(right));
        left.setAmount(0);
        right.setAmount(-1);
        same(0, right.getAmount());
        same(true, left.equals(right));
        same(left.hashCode(), right.hashCode());

        ItemStack plugin = new ItemStack(Material.STONE, 2) {
            @Override
            public int getAmount() {
                return 3;
            }
        };
        left.setAmount(2);
        same(true, left.isSimilar(plugin));
        same(false, left.equals(plugin));
        left.setAmount(3);
        same(true, left.equals(plugin));
    }

    public static void mirrorsReportEveryChange() {
        List<Item> written = new ArrayList<>();
        Item sword = Stacks.toWire(new ItemStack(Material.DIAMOND_SWORD));
        HostStack stack = Stacks.mirror(sword, changed -> written.add(Stacks.toWire(changed)));
        stack.setAmount(2);
        stack.addUnsafeEnchantment(Enchantment.UNBREAKING, 1);
        stack.editMeta(meta -> meta.setCustomModelData(5));
        stack.editPersistentDataContainer(data -> data.set(new NamespacedKey("x", "y"), PersistentDataType.INTEGER, 1));
        stack.setType(Material.STONE);
        same(5, written.size());
        same(stack, Stacks.fromWire(written.getLast()));
        stack.clone().setAmount(1);
        same(5, written.size());
    }

    public static void countWritesKeepTheLinkedComponents() {
        List<Item> written = new ArrayList<>();
        List<Integer> counts = new ArrayList<>();
        HostStack stack = Stacks.mirror(Stacks.toWire(new ItemStack(Material.STONE, 2)),
                changed -> written.add(Stacks.toWire(changed)));
        stack.twin(new HostStack.Twin() {
            @Override
            public void pull(HostStack stack) {}

            @Override
            public void push(HostStack stack) {
                counts.add(null);
            }

            @Override
            public void pushCount(HostStack stack, int count) {
                same(stack.getAmount(), count);
                counts.add(count);
            }
        });
        stack.view().setAmount(4);
        stack.setAmount(4);
        same(List.of(4, 4), counts);
        same(2, written.size());
        same(stack, Stacks.fromWire(written.getLast()));

        counts.clear();
        stack.setAmount(0);
        stack.setAmount(3);
        stack.setAmount(-1);
        stack.setAmount(2);
        stack.setType(Material.DIRT);
        same(5, counts.size());
        holds(counts.stream().allMatch(n -> n == null), "the whole stack must be written");
        same(7, written.size());
        same(stack, Stacks.fromWire(written.getLast()));
    }

    public static void bridgeCarriesOnlyDifferences() {
        ItemStack stack = new ItemStack(Material.IRON_PICKAXE);
        same(0, Stacks.toWire(stack).patch().length);
        same(Material.IRON_PICKAXE.getKey().toString(), Stacks.unwrap(stack).kind().name());
        stack.editMeta(meta -> meta.customName(Component.text("Pick", NamedTextColor.RED)));
        patch("{'minecraft:custom_name':{text:Pick,color:red}}", stack);
        stack.setItemMeta(null);
        holds(!stack.hasItemMeta(), "meta is still there");
    }

    public static void typesKnowTheirProperties() {
        needsPack();
        same(16, new ItemStack(Material.EGG).getMaxStackSize());
        same(1, Material.DIAMOND_SWORD.getMaxStackSize());
        same((short) 1561, Material.DIAMOND_SWORD.getMaxDurability());
        same(64, Material.STONE.getMaxStackSize());
        holds(Material.APPLE.isEdible() && !Material.STONE.isEdible(), "what can be eaten");
        holds(Material.COAL.isFuel() && !Material.STONE.isFuel(), "what burns");
        holds(Material.MUSIC_DISC_CAT.isRecord() && !Material.APPLE.isRecord(), "what plays");
        same(1600, Material.COAL.asItemType().getBurnDuration());
        same(Material.BUCKET, Material.MILK_BUCKET.getCraftingRemainingItem());
        same(null, Material.STONE.getCraftingRemainingItem());
        holds(Material.WHEAT.isCompostable() && Material.WHEAT.getCompostChance() > 0.6f, "what rots");
        same("item.minecraft.diamond_sword", Material.DIAMOND_SWORD.getItemTranslationKey());
        same("block.minecraft.stone", new ItemStack(Material.STONE).translationKey());
        same(2, Material.DIAMOND_SWORD.getDefaultAttributeModifiers().size());
        same(0, Material.DIAMOND_SWORD.getDefaultAttributeModifiers(EquipmentSlot.HEAD).size());
        same(Material.PIG_SPAWN_EGG, Bukkit.getItemFactory().getSpawnEgg(EntityType.PIG));
    }

    public static void damageStaysInItsLimits() {
        needsPack();
        ItemStack sword = new ItemStack(Material.DIAMOND_SWORD);
        sword.setDurability((short) 5000);
        same((short) 1561, sword.getDurability());
        sword.setDurability((short) 0);
        holds(!sword.hasItemMeta(), "an undamaged sword is an ordinary one");
        ItemStack stone = new ItemStack(Material.STONE);
        stone.setDurability((short) 3);
        holds(!stone.hasItemMeta(), "stone cannot be damaged");
        holds(sword.isRepairableBy(new ItemStack(Material.DIAMOND)), "diamonds repair a diamond sword");
        holds(!sword.isRepairableBy(new ItemStack(Material.STICK)), "sticks do not");
        same(32, new ItemStack(Material.APPLE).getMaxItemUseDuration(null));
        same(72000, new ItemStack(Material.BOW).getMaxItemUseDuration(null));
    }

    public static void changingADepletedItemDoesNotRefillIt() {
        for (int amount : new int[] {0, -1}) {
            for (Material type : List.of(Material.DIRT, Material.STONE)) {
                ItemStack used = new ItemStack(Material.STONE, 4);
                used.addUnsafeEnchantment(Enchantment.SHARPNESS, 1);
                used.setAmount(amount);
                used.setType(type);
                same(ItemStack.empty(), used);
                used.setAmount(3);
                same(new ItemStack(type, 3), used);
            }
        }

        List<Item> writes = new ArrayList<>();
        HostStack slot = Stacks.mirror(Stacks.toWire(new ItemStack(Material.STONE, 3)),
                changed -> writes.add(Stacks.toWire(changed)));
        ItemStack held = slot.view();
        held.setAmount(0);
        held.setType(Material.APPLE);
        same(ItemStack.empty(), slot);
        same(Item.EMPTY, writes.getLast());
        held.setAmount(6);
        same(new ItemStack(Material.APPLE, 6), slot);
        same(slot, Stacks.fromWire(writes.getLast()));
    }

    public static void namesFollowTheGame() {
        needsPack();
        ItemStack stack = new ItemStack(Material.DIAMOND_SWORD);
        same(Component.translatable("item.minecraft.diamond_sword"),
                StackTexts.name(Stacks.unwrap(stack)));
        stack.addEnchantment(Enchantment.SHARPNESS, 1);
        same(ItemRarity.RARE.color(), stack.effectiveName().color());
        holds(stack.displayName().hoverEvent() != null, "the name shows no item");
        same("Diamond Sword", stack.getI18NDisplayName());
        same(2, stack.computeTooltipLines(
                TooltipContext.create(false, false), null).size());
    }

    public static void commandsDescribeStacks() {
        ItemStack stack = Bukkit.getItemFactory().createItemStack(
                "minecraft:diamond_sword[custom_name=\"Blade\",enchantments={sharpness:5},!lore,minecraft:unbreakable={}]");
        same("Blade", stack.getItemMeta().getDisplayName());
        same(Map.of(Enchantment.SHARPNESS, 5), stack.getEnchantments());
        holds(stack.getItemMeta().isUnbreakable(), "it breaks");
        same(stack, Bukkit.getItemFactory().createItemStack("diamond_sword" + stack.getItemMeta().getAsComponentString()));
        fails(IllegalArgumentException.class, () -> Bukkit.getItemFactory().createItemStack("nothing_at_all"));
        fails(IllegalArgumentException.class, () -> Bukkit.getItemFactory().createItemStack("stone[damage=x]"));
        fails(IllegalArgumentException.class, () -> Bukkit.getItemFactory().createItemStack("stone[damage=1"));
        same(stack, Bukkit.getUnsafe().modifyItemStack(new ItemStack(Material.DIAMOND_SWORD),
                stack.getItemMeta().getAsComponentString()));
    }

    public static void translationKeysAreAnsweredInBothForms() {
        ItemStack stack = new ItemStack(Material.STONE);
        same(stack.translationKey(), stack.getTranslationKey());
        stack.editMeta(meta -> meta.itemName(Component.translatable("a.b")));
        same("a.b", stack.getTranslationKey());
    }

    public static void metaIsAdaptedToTheItem() {
        ItemStack head = new ItemStack(Material.PLAYER_HEAD);
        ItemMeta meta = head.getItemMeta();
        ((SkullMeta) meta).setOwner("Notch");
        meta.setDisplayName("x");
        ItemStack stone = new ItemStack(Material.STONE);
        holds(!Bukkit.getItemFactory().isApplicable(meta, stone), "a skull meta fits on stone");
        holds(Bukkit.getItemFactory().isApplicable(stone.getItemMeta(), head), "plain meta fits everywhere");
        holds(!stone.setItemMeta(meta) && !stone.hasItemMeta(), "stone took the meta of a skull");
        holds(stone.setItemMeta(Bukkit.getItemFactory().asMetaFor(meta, stone)), "stone refused its own meta");
        same("x", stone.getItemMeta().getDisplayName());
        holds(!Stacks.unwrap(stone).patch().has("minecraft:profile"), "stone has an owner");
        holds(Bukkit.getItemFactory().equals(null, new ItemStack(Material.STONE).getItemMeta()), "empty meta is no meta");
    }

    public static void enchantingGivesWhatTheTableCould() {
        needsPack();
        Random random = new Random(1);
        for (int level = 1; level <= 30; level++) {
            ItemStack sword = new ItemStack(Material.DIAMOND_SWORD).enchantWithLevels(level, false, random);
            for (Map.Entry<Enchantment, Integer> entry : sword.getEnchantments().entrySet()) {
                holds(entry.getKey().canEnchantItem(sword) && entry.getValue() <= entry.getKey().getMaxLevel()
                        && !entry.getKey().isTreasure(), "impossible " + entry);
            }
        }
        ItemStack book = new ItemStack(Material.BOOK).enchantWithLevels(30, true, random);
        same(Material.ENCHANTED_BOOK, book.getType());
        holds(((EnchantmentStorageMeta) book.getItemMeta()).hasStoredEnchants(), "an empty book");
    }
}
