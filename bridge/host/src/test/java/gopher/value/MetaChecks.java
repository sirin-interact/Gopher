package gopher.value;

import static gopher.value.Check.fails;
import static gopher.value.Check.holds;
import static gopher.value.Check.hasPack;
import static gopher.value.Check.needsPack;
import static gopher.value.Check.patch;
import static gopher.value.Check.same;

import com.destroystokyo.paper.profile.PlayerProfile;
import com.destroystokyo.paper.profile.ProfileProperty;
import com.google.common.collect.LinkedHashMultimap;
import com.google.common.collect.Multimap;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.UUID;
import java.util.function.Consumer;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.format.NamedTextColor;
import net.md_5.bungee.api.chat.BaseComponent;
import net.md_5.bungee.api.chat.TextComponent;
import org.bukkit.Bukkit;
import org.bukkit.Color;
import org.bukkit.DyeColor;
import org.bukkit.FireworkEffect;
import org.bukkit.JukeboxSong;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.MusicInstrument;
import org.bukkit.NamespacedKey;
import org.bukkit.Sound;
import org.bukkit.Tag;
import org.bukkit.attribute.Attribute;
import org.bukkit.attribute.AttributeModifier;
import org.bukkit.block.banner.Pattern;
import org.bukkit.block.banner.PatternType;
import org.bukkit.enchantments.Enchantment;
import org.bukkit.entity.Axolotl;
import org.bukkit.entity.EntityType;
import org.bukkit.entity.TropicalFish;
import org.bukkit.inventory.EquipmentSlot;
import org.bukkit.inventory.EquipmentSlotGroup;
import org.bukkit.inventory.ItemFlag;
import org.bukkit.inventory.ItemRarity;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.meta.ArmorMeta;
import org.bukkit.inventory.meta.AxolotlBucketMeta;
import org.bukkit.inventory.meta.BannerMeta;
import org.bukkit.inventory.meta.BlockDataMeta;
import org.bukkit.inventory.meta.BlockStateMeta;
import org.bukkit.inventory.meta.BookMeta;
import org.bukkit.inventory.meta.BundleMeta;
import org.bukkit.inventory.meta.ColorableArmorMeta;
import org.bukkit.inventory.meta.CompassMeta;
import org.bukkit.inventory.meta.CrossbowMeta;
import org.bukkit.inventory.meta.Damageable;
import org.bukkit.inventory.meta.EnchantmentStorageMeta;
import org.bukkit.inventory.meta.FireworkEffectMeta;
import org.bukkit.inventory.meta.FireworkMeta;
import org.bukkit.inventory.meta.ItemMeta;
import org.bukkit.inventory.meta.KnowledgeBookMeta;
import org.bukkit.inventory.meta.LeatherArmorMeta;
import org.bukkit.inventory.meta.MapMeta;
import org.bukkit.inventory.meta.MusicInstrumentMeta;
import org.bukkit.inventory.meta.OminousBottleMeta;
import org.bukkit.inventory.meta.PotionMeta;
import org.bukkit.inventory.meta.Repairable;
import org.bukkit.inventory.meta.ShieldMeta;
import org.bukkit.inventory.meta.SkullMeta;
import org.bukkit.inventory.meta.SpawnEggMeta;
import org.bukkit.inventory.meta.SuspiciousStewMeta;
import org.bukkit.inventory.meta.TropicalFishBucketMeta;
import org.bukkit.inventory.meta.WritableBookMeta;
import org.bukkit.inventory.meta.components.CustomModelDataComponent;
import org.bukkit.inventory.meta.components.EquippableComponent;
import org.bukkit.inventory.meta.components.FoodComponent;
import org.bukkit.inventory.meta.components.JukeboxPlayableComponent;
import org.bukkit.inventory.meta.components.ToolComponent;
import org.bukkit.inventory.meta.components.UseCooldownComponent;
import org.bukkit.inventory.meta.trim.ArmorTrim;
import org.bukkit.inventory.meta.trim.TrimMaterial;
import org.bukkit.inventory.meta.trim.TrimPattern;
import org.bukkit.persistence.PersistentDataType;
import org.bukkit.potion.PotionData;
import org.bukkit.potion.PotionEffect;
import org.bukkit.potion.PotionEffectType;
import org.bukkit.potion.PotionType;

/** Every kind of item meta: what a plugin writes, the components it becomes, and what a plugin reads again. */
@SuppressWarnings({"deprecation", "removal"})
final class MetaChecks {
    private MetaChecks() {}

    /** Changes a new stack through its meta, checks the components and hands the meta of the changed stack back. */
    private static <M extends ItemMeta> M edited(Material type, Class<M> kind, String expected, Consumer<M> change) {
        ItemStack stack = new ItemStack(type);
        holds(stack.editMeta(kind, change), type + " has no " + kind.getSimpleName());
        patch(expected, stack);
        ItemMeta meta = stack.getItemMeta();
        same(meta, meta.clone());
        ItemStack again = new ItemStack(type);
        again.setItemMeta(meta);
        same(stack, again);
        return kind.cast(meta);
    }

    /** Up to 1.21.11 the game also writes the count of a single item. */
    static String single(String item) {
        return "{id:'minecraft:" + item + "'" + (Values.current().protocol() <= 774 ? ",count:1}" : "}");
    }

    public static void namesAndLore() {
        ItemMeta meta = edited(Material.STONE, ItemMeta.class, "{'minecraft:custom_name':{text:N,color:red},"
                + "'minecraft:item_name':I,'minecraft:lore':[a,{text:b,color:blue}]}", m -> {
            m.customName(Component.text("N", NamedTextColor.RED));
            m.itemName(Component.text("I"));
            m.lore(List.of(Component.text("a"), Component.text("b", NamedTextColor.BLUE)));
        });
        same("\u00a7cN", meta.getDisplayName());
        same(List.of("a", "\u00a79b"), meta.getLore());
        holds(meta.hasDisplayName() && meta.hasItemName() && meta.hasLore() && !meta.hasLocalizedName(), "has");
        meta.setLore(null);
        meta.setDisplayName(null);
        same(null, meta.lore());
        same("", meta.getDisplayName());
        meta.setLore(List.of("\u00a7ax", ""));
        same(List.of("\u00a7ax", ""), meta.getLore());
        meta.setDisplayNameComponent(new BaseComponent[] {new TextComponent("old")});
        same("old", meta.getDisplayName());
    }

    public static void enchantments() {
        ItemMeta meta = edited(Material.DIAMOND_SWORD, ItemMeta.class,
                "{'minecraft:enchantments':{'minecraft:sharpness':10,'minecraft:unbreaking':3}}", m -> {
            holds(!m.addEnchant(Enchantment.SHARPNESS, 10, false), "level 10 is too high");
            holds(m.addEnchant(Enchantment.SHARPNESS, 10, true), "but can be forced");
            holds(m.addEnchant(Enchantment.UNBREAKING, 3, !hasPack()), "level 3 is fine");
            holds(!m.addEnchant(Enchantment.UNBREAKING, 3, false), "nothing changed");
        });
        same(Map.of(Enchantment.SHARPNESS, 10, Enchantment.UNBREAKING, 3), meta.getEnchants());
        holds(meta.removeEnchant(Enchantment.SHARPNESS) && !meta.removeEnchant(Enchantment.SHARPNESS), "removal");
        meta.removeEnchantments();
        holds(!meta.hasEnchants(), "still enchanted");
        EnchantmentStorageMeta book = edited(Material.ENCHANTED_BOOK, EnchantmentStorageMeta.class,
                "{'minecraft:stored_enchantments':{'minecraft:mending':1}}",
                m -> m.addStoredEnchant(Enchantment.MENDING, 1, false));
        same(1, book.getStoredEnchantLevel(Enchantment.MENDING));
        holds(book.removeStoredEnchant(Enchantment.MENDING) && !book.hasStoredEnchants(), "still stored");
    }

    public static void conflictsComeFromTheDatapack() {
        needsPack();
        ItemMeta meta = new ItemStack(Material.DIAMOND_SWORD).getItemMeta();
        meta.addEnchant(Enchantment.SHARPNESS, 1, false);
        holds(meta.hasConflictingEnchant(Enchantment.SMITE), "smite and sharpness exclude each other");
        holds(!meta.hasConflictingEnchant(Enchantment.LOOTING), "looting fits");
    }

    public static void flags() {
        ItemMeta meta = edited(Material.DIAMOND_SWORD, ItemMeta.class, "{'minecraft:tooltip_display':"
                + "{hidden_components:['minecraft:enchantments','minecraft:attribute_modifiers']},"
                + "'minecraft:unbreakable':{},'minecraft:enchantment_glint_override':1b,'minecraft:glider':{}}", m -> {
            m.addItemFlags(ItemFlag.HIDE_ENCHANTS, ItemFlag.HIDE_ATTRIBUTES, ItemFlag.HIDE_DYE);
            m.removeItemFlags(ItemFlag.HIDE_DYE);
            m.setUnbreakable(true);
            m.setEnchantmentGlintOverride(true);
            m.setGlider(true);
        });
        same(Set.of(ItemFlag.HIDE_ENCHANTS, ItemFlag.HIDE_ATTRIBUTES), meta.getItemFlags());
        holds(meta.isUnbreakable() && meta.getEnchantmentGlintOverride() && meta.isGlider(), "flags");
        meta.addItemFlags(ItemFlag.values());
        same(Set.of(ItemFlag.values()), meta.getItemFlags());
        meta.removeItemFlags(ItemFlag.values());
        same(Set.of(), meta.getItemFlags());
        edited(Material.STONE, ItemMeta.class, "{'minecraft:tooltip_display':{hide_tooltip:1b}}", m -> m.setHideTooltip(true));
    }

    public static void numbersAndNames() {
        ItemMeta meta = edited(Material.STONE, ItemMeta.class, "{'minecraft:custom_model_data':{floats:[7.0f]},"
                + "'minecraft:max_stack_size':16,'minecraft:rarity':epic,'minecraft:item_model':'a:b',"
                + "'minecraft:tooltip_style':'c:d','minecraft:enchantable':{value:5}}", m -> {
            m.setCustomModelData(7);
            m.setMaxStackSize(16);
            m.setRarity(ItemRarity.EPIC);
            m.setItemModel(new NamespacedKey("a", "b"));
            m.setTooltipStyle(new NamespacedKey("c", "d"));
            m.setEnchantable(5);
        });
        same(7, meta.getCustomModelData());
        same(16, meta.getMaxStackSize());
        same(ItemRarity.EPIC, meta.getRarity());
        same(new NamespacedKey("a", "b"), meta.getItemModel());
        same(5, meta.getEnchantable());
        fails(IllegalArgumentException.class, () -> meta.setMaxStackSize(100));
        fails(IllegalStateException.class, () -> new ItemStack(Material.STONE).getItemMeta().getMaxStackSize());
    }

    public static void damage() {
        Damageable meta = edited(Material.DIAMOND_SWORD, Damageable.class,
                "{'minecraft:damage':5,'minecraft:max_damage':50}", m -> {
            m.setDamage(5);
            m.setMaxDamage(50);
        });
        holds(meta.hasDamage() && meta.getDamage() == 5 && meta.getMaxDamage() == 50, "damage");
        Repairable repaired = edited(Material.DIAMOND_SWORD, Repairable.class, "{'minecraft:repair_cost':3}",
                m -> m.setRepairCost(3));
        same(3, repaired.getRepairCost());
    }

    public static void attributeModifiers() {
        AttributeModifier modifier = new AttributeModifier(new NamespacedKey("a", "b"), 2.5,
                AttributeModifier.Operation.ADD_NUMBER, EquipmentSlotGroup.MAINHAND);
        ItemMeta meta = edited(Material.DIAMOND_SWORD, ItemMeta.class, "{'minecraft:attribute_modifiers':[{"
                + "type:'minecraft:attack_damage',id:'a:b',amount:2.5d,operation:add_value,slot:mainhand}]}",
                m -> m.addAttributeModifier(Attribute.ATTACK_DAMAGE, modifier));
        same(List.of(modifier), List.copyOf(meta.getAttributeModifiers(Attribute.ATTACK_DAMAGE)));
        same(1, meta.getAttributeModifiers(EquipmentSlot.HAND).size());
        same(0, meta.getAttributeModifiers(EquipmentSlot.FEET).size());
        fails(IllegalArgumentException.class, () -> meta.addAttributeModifier(Attribute.ATTACK_DAMAGE, modifier));
        holds(meta.removeAttributeModifier(EquipmentSlot.HAND) && !meta.hasAttributeModifiers(), "still there");
        same(null, meta.getAttributeModifiers());
        Multimap<Attribute, AttributeModifier> all = LinkedHashMultimap.create();
        all.put(Attribute.ARMOR, modifier);
        meta.setAttributeModifiers(all);
        same(all, meta.getAttributeModifiers());
    }

    public static void noModifiersHideThoseOfTheItem() {
        needsPack();
        edited(Material.DIAMOND_SWORD, ItemMeta.class, "{'minecraft:attribute_modifiers':[]}",
                m -> m.setAttributeModifiers(LinkedHashMultimap.create()));
    }

    public static void componentsOfTheMeta() {
        ItemMeta meta = edited(Material.STONE, ItemMeta.class, "{'minecraft:food':{nutrition:4,saturation:1.5f,"
                + "can_always_eat:1b},'minecraft:use_cooldown':{seconds:2.0f,cooldown_group:'a:b'},"
                + "'minecraft:use_remainder':{id:'minecraft:dirt',count:2},'minecraft:jukebox_playable':'minecraft:cat',"
                + "'minecraft:custom_model_data':{floats:[1.0f],flags:[1b],strings:[s],colors:[255]}}", m -> {
            FoodComponent food = m.getFood();
            food.setNutrition(4);
            food.setSaturation(1.5f);
            food.setCanAlwaysEat(true);
            m.setFood(food);
            UseCooldownComponent cooldown = m.getUseCooldown();
            cooldown.setCooldownSeconds(2);
            cooldown.setCooldownGroup(new NamespacedKey("a", "b"));
            m.setUseCooldown(cooldown);
            m.setUseRemainder(new ItemStack(Material.DIRT, 2));
            CustomModelDataComponent model = m.getCustomModelDataComponent();
            model.setFloats(List.of(1f));
            model.setFlags(List.of(true));
            model.setStrings(List.of("s"));
            model.setColors(List.of(Color.BLUE));
            m.setCustomModelDataComponent(model);
            var playable = new ItemStack(Material.MUSIC_DISC_CAT).getItemMeta().getJukeboxPlayable();
            same(null, playable);
            m.setJukeboxPlayable(songOf(JukeboxSong.CAT));
        });
        same(4, meta.getFood().getNutrition());
        holds(meta.getFood().canAlwaysEat(), "food");
        same(2f, meta.getUseCooldown().getCooldownSeconds());
        same(JukeboxSong.CAT, meta.getJukeboxPlayable().getSong());
        same(List.of(Color.BLUE), meta.getCustomModelDataComponent().getColors());
        same(new ItemStack(Material.DIRT, 2), meta.getUseRemainder());
    }

    /** Where an item has no such component, the API hands out an empty one to fill in. */
    public static void halfFilledComponentsAreAccepted() {
        ItemStack stack = new ItemStack(Material.STONE);
        stack.editMeta(meta -> {
            FoodComponent food = meta.getFood();
            food.setNutrition(5);
            meta.setFood(food);
            ToolComponent tool = meta.getTool();
            tool.setDefaultMiningSpeed(3);
            meta.setTool(tool);
            EquippableComponent equippable = meta.getEquippable();
            same(EquipmentSlot.HEAD, equippable.getSlot());
            equippable.setModel(new NamespacedKey("a", "b"));
            meta.setEquippable(equippable);
            UseCooldownComponent cooldown = meta.getUseCooldown();
            cooldown.setCooldownGroup(new NamespacedKey("a", "b"));
            meta.setUseCooldown(cooldown);
        });
        patch("{'minecraft:food':{nutrition:5,saturation:0.0f},'minecraft:tool':{rules:[],default_mining_speed:3.0f},"
                + "'minecraft:equippable':{slot:head,asset_id:'a:b'},"
                + "'minecraft:use_cooldown':{seconds:0.05f,cooldown_group:'a:b'}}", stack);
    }

    /** The meta of shields was that of any block with content until 1.20.5. */
    public static void shieldsAreStillBlocksWithContent() {
        ItemMeta meta = new ItemStack(Material.SHIELD).getItemMeta();
        holds(meta instanceof ShieldMeta && meta instanceof BlockStateMeta, "older plugins cannot cast it");
    }

    private static JukeboxPlayableComponent songOf(JukeboxSong song) {
        ItemStack stack = Bukkit.getItemFactory().createItemStack("stone[jukebox_playable=\"13\"]");
        var playable = stack.getItemMeta().getJukeboxPlayable();
        playable.setSong(song);
        return playable;
    }

    public static void tools() {
        ItemMeta meta = edited(Material.STICK, ItemMeta.class, "{'minecraft:tool':{rules:[{blocks:'minecraft:stone',"
                + "speed:3.0f,correct_for_drops:1b},{blocks:['minecraft:dirt','minecraft:sand']}],"
                + "damage_per_block:2}}", m -> {
            ToolComponent tool = m.getTool();
            tool.setDamagePerBlock(2);
            tool.setDefaultMiningSpeed(1);
            tool.addRule(Material.STONE, 3f, true);
            tool.addRule(List.of(Material.DIRT, Material.SAND), null, null);
            m.setTool(tool);
        });
        ToolComponent tool = meta.getTool();
        same(2, tool.getRules().size());
        same(1f, tool.getDefaultMiningSpeed());
        same(List.of(Material.DIRT, Material.SAND), List.copyOf(tool.getRules().get(1).getBlocks()));
        same(null, tool.getRules().get(1).getSpeed());
        holds(tool.removeRule(tool.getRules().get(0)) && tool.getRules().size() == 1, "rule is still there");
    }

    public static void equipment() {
        ItemMeta meta = edited(Material.STICK, ItemMeta.class, "{'minecraft:equippable':{slot:head,"
                + "asset_id:'a:b',equip_sound:'minecraft:item.armor.equip_iron',allowed_entities:['minecraft:pig',"
                + "'minecraft:cow'],swappable:0b}}", m -> {
            EquippableComponent equippable = m.getEquippable();
            equippable.setSlot(EquipmentSlot.HEAD);
            equippable.setModel(new NamespacedKey("a", "b"));
            equippable.setEquipSound(Sound.ITEM_ARMOR_EQUIP_IRON);
            equippable.setAllowedEntities(List.of(EntityType.PIG, EntityType.COW));
            equippable.setSwappable(false);
            m.setEquippable(equippable);
        });
        EquippableComponent equippable = meta.getEquippable();
        same(EquipmentSlot.HEAD, equippable.getSlot());
        same(Sound.ITEM_ARMOR_EQUIP_IRON, equippable.getEquipSound());
        same(Set.of(EntityType.PIG, EntityType.COW), Set.copyOf(equippable.getAllowedEntities()));
        holds(!equippable.isSwappable() && equippable.isDispensable(), "defaults");
    }

    public static void adventureMode() {
        ItemMeta meta = edited(Material.STICK, ItemMeta.class,
                "{'minecraft:can_break':{blocks:['minecraft:stone','minecraft:dirt']},"
                + "'minecraft:can_place_on':{blocks:'minecraft:sand'}}", m -> {
            m.setCanDestroy(new LinkedHashSet<>(List.of(Material.STONE, Material.DIRT)));
            m.setCanPlaceOn(Set.of(Material.SAND));
        });
        same(Set.of(Material.STONE, Material.DIRT), meta.getCanDestroy());
        holds(meta.hasPlaceableKeys() && meta.hasDestroyableKeys(), "keys");
    }

    public static void damageResistance() {
        needsPack();
        ItemMeta meta = edited(Material.STICK, ItemMeta.class,
                "{'minecraft:damage_resistant':{types:'#minecraft:is_fire'}}", m -> m.setFireResistant(true));
        holds(meta.isFireResistant() && meta.getDamageResistant() != null, "it burns");
        same("is_fire", meta.getDamageResistant().getKey().getKey());
    }

    public static void books() {
        BookMeta meta = edited(Material.WRITTEN_BOOK, BookMeta.class, "{'minecraft:written_book_content':{title:{raw:T},"
                + "author:A,generation:1,pages:[{raw:{text:p,color:red}},{raw:q}]}}", m -> {
            m.setTitle("T");
            m.setAuthor("A");
            m.setGeneration(BookMeta.Generation.COPY_OF_ORIGINAL);
            m.addPages(Component.text("p", NamedTextColor.RED));
            m.addPages(Component.text("q"));
        });
        same(List.of("\u00a7cp", "q"), meta.getPages());
        same("T", meta.getTitle());
        same(BookMeta.Generation.COPY_OF_ORIGINAL, meta.getGeneration());
        same(2, meta.getPageCount());
        same(Component.text("q"), meta.page(2));
        meta.setPage(1, "x");
        same("x", meta.getPage(1));
        holds(!meta.setTitle("x".repeat(33)), "the title is too long");
        fails(IllegalArgumentException.class, () -> meta.getPage(3));
        same("x", meta.spigot().getPages().get(0)[0].toPlainText());
        WritableBookMeta draft = edited(Material.WRITABLE_BOOK, WritableBookMeta.class,
                "{'minecraft:writable_book_content':{pages:[{raw:a},{raw:b}]}}", m -> {
            m.setPages("a");
            m.addPage("b");
        });
        same(List.of("a", "b"), draft.getPages());
        BookMeta onlyPages = edited(Material.WRITTEN_BOOK, BookMeta.class,
                "{'minecraft:written_book_content':{title:{raw:''},author:'',pages:[{raw:x}]}}",
                m -> m.addPages(Component.text("x")));
        holds(!onlyPages.hasTitle() && !onlyPages.hasAuthor() && onlyPages.hasPages(), "a book without a title");
    }

    public static void armour() {
        edited(Material.IRON_CHESTPLATE, ArmorMeta.class,
                "{'minecraft:trim':{material:'minecraft:gold',pattern:'minecraft:coast'}}", m -> {
            m.setTrim(new ArmorTrim(TrimMaterial.GOLD, TrimPattern.COAST));
            same(TrimMaterial.GOLD, m.getTrim().getMaterial());
        });
        ColorableArmorMeta leather = edited(Material.LEATHER_CHESTPLATE, ColorableArmorMeta.class,
                "{'minecraft:dyed_color':1193046}", m -> m.setColor(Color.fromRGB(0x123456)));
        same(Color.fromRGB(0x123456), leather.getColor());
        leather.setColor(null);
        same(Bukkit.getItemFactory().getDefaultLeatherColor(), leather.getColor());
        holds(!leather.isDyed() && !leather.hasTrim(), "plain leather");
        LeatherArmorMeta horse = edited(Material.LEATHER_HORSE_ARMOR, LeatherArmorMeta.class,
                "{'minecraft:dyed_color':255}", m -> m.setColor(Color.BLUE));
        same(Color.BLUE, horse.getColor());
    }

    public static void blocksKeepTheirContent() {
        ItemStack chest = Bukkit.getItemFactory().createItemStack(
                "minecraft:chest[container=[{slot:3,item:{id:'minecraft:dirt',count:2}}]]");
        BlockStateMeta meta = (BlockStateMeta) chest.getItemMeta();
        holds(meta.hasBlockState(), "the content is not seen");
        meta.itemName(Component.text("x"));
        chest.setItemMeta(meta);
        patch("{'minecraft:container':[{slot:3,item:{id:'minecraft:dirt',count:2}}],'minecraft:item_name':x}", chest);
        meta.clearBlockState();
        chest.setItemMeta(meta);
        patch("{'minecraft:item_name':x}", chest);
    }

    public static void bannersAndShields() {
        BannerMeta banner = edited(Material.WHITE_BANNER, BannerMeta.class, "{'minecraft:banner_patterns':["
                + "{pattern:'minecraft:creeper',color:red},{pattern:'minecraft:border',color:light_blue}]}", m -> {
            m.addPattern(new Pattern(DyeColor.RED, PatternType.CREEPER));
            m.addPattern(new Pattern(DyeColor.LIGHT_BLUE, PatternType.BORDER));
        });
        same(2, banner.numberOfPatterns());
        same(new Pattern(DyeColor.RED, PatternType.CREEPER), banner.removePattern(0));
        same(List.of(new Pattern(DyeColor.LIGHT_BLUE, PatternType.BORDER)), banner.getPatterns());
        ShieldMeta shield = edited(Material.SHIELD, ShieldMeta.class, "{'minecraft:base_color':blue}",
                m -> m.setBaseColor(DyeColor.BLUE));
        same(DyeColor.BLUE, shield.getBaseColor());
    }

    public static void fireworks() {
        FireworkEffect effect = FireworkEffect.builder().with(FireworkEffect.Type.BALL_LARGE)
                .withColor(Color.RED).withFade(Color.BLUE).trail(true).build();
        String stored = "{shape:large_ball,colors:[16711680],fade_colors:[255],has_trail:1b}";
        FireworkMeta rocket = edited(Material.FIREWORK_ROCKET, FireworkMeta.class,
                "{'minecraft:fireworks':{flight_duration:3b,explosions:[" + stored + "]}}", m -> {
            m.addEffect(effect);
            m.setPower(3);
        });
        same(List.of(effect), rocket.getEffects());
        same(3, rocket.getPower());
        rocket.setPower(200);
        same(200, rocket.getPower());
        FireworkEffectMeta star = edited(Material.FIREWORK_STAR, FireworkEffectMeta.class,
                "{'minecraft:firework_explosion':" + stored + "}", m -> m.setEffect(effect));
        same(effect, star.getEffect());
    }

    public static void potions() {
        PotionEffect speed = new PotionEffect(PotionEffectType.SPEED, 600, 1, false, true, true);
        PotionMeta potion = edited(Material.POTION, PotionMeta.class, "{'minecraft:potion_contents':{"
                + "potion:'minecraft:swiftness',custom_color:255,custom_name:n,custom_effects:[{id:'minecraft:speed',"
                + "amplifier:1b,duration:600,show_icon:1b}]}}", m -> {
            m.setBasePotionType(PotionType.SWIFTNESS);
            m.setColor(Color.BLUE);
            m.setCustomPotionName("n");
            holds(m.addCustomEffect(speed, false), "a new effect");
            holds(!m.addCustomEffect(speed.withDuration(5), false), "must not replace");
        });
        same(List.of(speed), potion.getCustomEffects());
        same(PotionType.SWIFTNESS, potion.getBasePotionType());
        same(new PotionData(PotionType.SWIFTNESS, false, false), potion.getBasePotionData());
        holds(potion.addCustomEffect(speed.withDuration(5), true), "replaces");
        holds(potion.removeCustomEffect(PotionEffectType.SPEED) && !potion.hasCustomEffects(), "gone");
        same(Color.BLUE, potion.computeEffectiveColor());
        edited(Material.POTION, PotionMeta.class, "{'minecraft:potion_contents':{potion:'minecraft:long_swiftness'}}",
                m -> m.setBasePotionData(new PotionData(PotionType.SWIFTNESS, true, false)));
        SuspiciousStewMeta stew = edited(Material.SUSPICIOUS_STEW, SuspiciousStewMeta.class,
                "{'minecraft:suspicious_stew_effects':[{id:'minecraft:speed',duration:40}]}",
                m -> m.addCustomEffect(new PotionEffect(PotionEffectType.SPEED, 40, 0), true));
        same(40, stew.getCustomEffects().get(0).getDuration());
        OminousBottleMeta bottle = edited(Material.OMINOUS_BOTTLE, OminousBottleMeta.class,
                "{'minecraft:ominous_bottle_amplifier':2}", m -> m.setAmplifier(2));
        same(2, bottle.getAmplifier());
    }

    public static void basePotionsHaveEffects() {
        needsPack();
        PotionMeta potion = (PotionMeta) new ItemStack(Material.POTION).getItemMeta();
        potion.setBasePotionType(PotionType.STRONG_SWIFTNESS);
        same(List.of(new PotionEffect(PotionEffectType.SPEED, 1800, 1, false, true, true)), potion.getAllEffects());
        same(PotionEffectType.SPEED.getColor(), potion.computeEffectiveColor());
        holds(PotionType.SWIFTNESS.isUpgradeable() && PotionType.SWIFTNESS.isExtendable(), "variants");
        same(PotionEffectType.SPEED, PotionType.LONG_SWIFTNESS.getEffectType());
    }

    public static void skulls() {
        UUID id = UUID.fromString("00112233-4455-6677-8899-aabbccddeeff");
        PlayerProfile profile = Bukkit.createProfileExact(id, "Steve");
        profile.setProperty(new ProfileProperty("textures", "dg==", "c2ln"));
        SkullMeta skull = edited(Material.PLAYER_HEAD, SkullMeta.class, "{'minecraft:profile':{id:[I;1122867,"
                + "1146447479,-2003195205,-857870593],name:Steve,properties:[{name:textures,value:'dg==',"
                + "signature:c2ln}]},'minecraft:note_block_sound':'a:b'}", m -> {
            m.setPlayerProfile(profile);
            m.setNoteBlockSound(new NamespacedKey("a", "b"));
        });
        same(profile, skull.getPlayerProfile());
        same(profile, skull.getOwnerProfile());
        same("Steve", skull.getOwner());
        SkullMeta named = edited(Material.PLAYER_HEAD, SkullMeta.class, "{'minecraft:profile':{name:Notch}}",
                m -> holds(m.setOwner("Notch"), "a valid name"));
        same(null, named.getPlayerProfile().getId());
        holds(!named.setOwner("x".repeat(17)), "the name is too long");
    }

    public static void contents() {
        ItemStack inner = new ItemStack(Material.ARROW, 3);
        inner.editMeta(m -> m.setCustomModelData(1));
        String template = "{id:'minecraft:arrow',count:3,components:{'minecraft:custom_model_data':{floats:[1.0f]}}}";
        BundleMeta bundle = edited(Material.BUNDLE, BundleMeta.class,
                "{'minecraft:bundle_contents':[" + template + "]}", m -> m.addItem(inner));
        same(List.of(inner), bundle.getItems());
        KnowledgeBookMeta knowledge = edited(Material.KNOWLEDGE_BOOK, KnowledgeBookMeta.class,
                "{'minecraft:recipes':['minecraft:stick']}", m -> m.addRecipe(NamespacedKey.minecraft("stick")));
        same(List.of(NamespacedKey.minecraft("stick")), knowledge.getRecipes());
    }

    public static void crossbows() {
        needsPack();
        ItemStack arrow = new ItemStack(Material.ARROW);
        CrossbowMeta crossbow = edited(Material.CROSSBOW, CrossbowMeta.class,
                "{'minecraft:charged_projectiles':[" + single("arrow") + "]}", m -> {
            holds(!m.hasChargedProjectiles(), "charged");
            m.setChargedProjectiles(List.of(arrow));
        });
        same(List.of(arrow), crossbow.getChargedProjectiles());
        fails(IllegalArgumentException.class, () -> crossbow.addChargedProjectile(new ItemStack(Material.STONE)));
    }

    public static void placesAndMaps() {
        CompassMeta compass = edited(Material.COMPASS, CompassMeta.class, "{'minecraft:lodestone_tracker':{target:{"
                + "dimension:'minecraft:overworld',pos:[I;1,2,-3]},tracked:0b}}", m -> {
            m.setLodestone(new Location(Bukkit.getWorld("world"), 1, 2, -3));
            m.setLodestoneTracked(false);
        });
        same(-3, compass.getLodestone().getBlockZ());
        holds(compass.hasLodestone() && !compass.isLodestoneTracked(), "lodestone");
        MapMeta map = edited(Material.FILLED_MAP, MapMeta.class, "{'minecraft:map_id':7}", m -> m.setMapId(7));
        same(7, map.getMapId());
    }

    public static void creatures() {
        AxolotlBucketMeta axolotl = edited(Material.AXOLOTL_BUCKET, AxolotlBucketMeta.class,
                "{'minecraft:axolotl/variant':blue}", m -> m.setVariant(Axolotl.Variant.BLUE));
        same(Axolotl.Variant.BLUE, axolotl.getVariant());
        TropicalFishBucketMeta fish = edited(Material.TROPICAL_FISH_BUCKET, TropicalFishBucketMeta.class,
                "{'minecraft:tropical_fish/pattern':betty,'minecraft:tropical_fish/base_color':red,"
                + "'minecraft:tropical_fish/pattern_color':blue}", m -> {
            m.setPattern(TropicalFish.Pattern.BETTY);
            m.setBodyColor(DyeColor.RED);
            m.setPatternColor(DyeColor.BLUE);
        });
        same(TropicalFish.Pattern.BETTY, fish.getPattern());
        SpawnEggMeta egg = edited(Material.PIG_SPAWN_EGG, SpawnEggMeta.class,
                "{'minecraft:entity_data':{id:'minecraft:cow'}}", m -> m.setCustomSpawnedType(EntityType.COW));
        same(EntityType.COW, egg.getSpawnedType());
        MusicInstrumentMeta horn = edited(Material.GOAT_HORN, MusicInstrumentMeta.class,
                "{'minecraft:instrument':'minecraft:sing_goat_horn'}", m -> m.setInstrument(MusicInstrument.SING_GOAT_HORN));
        same(MusicInstrument.SING_GOAT_HORN, horn.getInstrument());
    }

    public static void blockProperties() {
        needsPack();
        BlockDataMeta meta = edited(Material.OAK_STAIRS, BlockDataMeta.class, "{'minecraft:block_state':{facing:east,"
                + "half:top,shape:straight,waterlogged:'false'}}", m -> m.setBlockData(
                Bukkit.createBlockData("oak_stairs[facing=east,half=top]")));
        same(Bukkit.createBlockData("oak_stairs[facing=east,half=top]"), meta.getBlockData(Material.OAK_STAIRS));
    }

    public static void tagsOfMaterialsWork() {
        needsPack();
        holds(Tag.ITEMS_SWORDS.isTagged(Material.DIAMOND_SWORD), "a sword is a sword");
    }

    /** Stacks only join when nothing is left of what a plugin took back. */
    public static void undoneChangesLeaveNoTrace() {
        ItemStack stack = new ItemStack(Material.STONE);
        ItemMeta meta = stack.getItemMeta();
        meta.setDisplayName("x");
        meta.setDisplayName("");
        meta.setItemName("");
        meta.addItemFlags(ItemFlag.values());
        meta.removeItemFlags(ItemFlag.values());
        meta.setHideTooltip(true);
        meta.setHideTooltip(false);
        meta.setUnbreakable(false);
        meta.addEnchant(Enchantment.MENDING, 1, true);
        meta.removeEnchant(Enchantment.MENDING);
        NamespacedKey key = new NamespacedKey("a", "b");
        meta.getPersistentDataContainer().set(key, PersistentDataType.INTEGER, 1);
        meta.getPersistentDataContainer().remove(key);
        holds(!meta.hasDisplayName() && meta.getItemFlags().isEmpty(), "something is left");
        same(stack.getItemMeta(), meta);
        stack.setItemMeta(meta);
        holds(!stack.hasItemMeta() && stack.isSimilar(new ItemStack(Material.STONE)), "the stack is not plain");
    }
}
