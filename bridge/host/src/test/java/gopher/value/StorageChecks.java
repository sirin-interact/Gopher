package gopher.value;

import static gopher.value.Check.fails;
import static gopher.value.Check.holds;
import static gopher.value.Check.needsPack;
import static gopher.value.Check.same;

import com.google.gson.JsonObject;
import gopher.value.item.Stacks;
import gopher.value.nbt.Compound;
import gopher.value.nbt.NbtWriter;
import gopher.value.nbt.Snbt;
import gopher.value.storage.StackStorage;
import java.io.IOException;
import java.io.InputStream;
import java.io.StringReader;
import java.nio.charset.StandardCharsets;
import java.util.Base64;
import java.util.List;
import java.util.Map;
import org.bukkit.Bukkit;
import org.bukkit.Color;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.attribute.Attribute;
import org.bukkit.configuration.InvalidConfigurationException;
import org.bukkit.configuration.file.YamlConfiguration;
import org.bukkit.enchantments.Enchantment;
import org.bukkit.inventory.ItemFlag;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.meta.ItemMeta;
import org.bukkit.inventory.meta.LeatherArmorMeta;
import org.bukkit.inventory.meta.PotionMeta;
import org.bukkit.inventory.meta.SkullMeta;
import org.bukkit.persistence.PersistentDataType;
import org.bukkit.potion.PotionType;

/** Items in files and byte arrays, of this version and of older ones. */
@SuppressWarnings("deprecation")
final class StorageChecks {
    private StorageChecks() {}

    private static ItemStack rich() {
        ItemStack stack = new ItemStack(Material.DIAMOND_SWORD, 1);
        stack.editMeta(meta -> {
            meta.setDisplayName("\u00a76Blade");
            meta.setLore(List.of("\u00a77one", "two"));
            meta.addEnchant(Enchantment.SHARPNESS, 7, true);
            meta.addItemFlags(ItemFlag.HIDE_ENCHANTS);
            meta.setCustomModelData(3);
            meta.setUnbreakable(true);
            meta.getPersistentDataContainer().set(new NamespacedKey("a", "b"), PersistentDataType.LONG, 5L);
        });
        return stack;
    }

    private static ItemStack read(String yaml) {
        YamlConfiguration configuration = new YamlConfiguration();
        try {
            configuration.loadFromString(yaml);
        } catch (InvalidConfigurationException e) {
            throw new AssertionError(yaml, e);
        }
        return configuration.getItemStack("item");
    }

    public static void filesKeepEverything() {
        ItemStack stack = rich();
        YamlConfiguration configuration = new YamlConfiguration();
        configuration.set("item", stack);
        configuration.set("raw", Stacks.unwrap(stack));
        configuration.set("meta", stack.getItemMeta());
        String yaml = configuration.saveToString();
        holds(yaml.contains("==: org.bukkit.inventory.ItemStack") && yaml.contains("==: ItemMeta"), yaml);
        holds(!yaml.contains("gopher"), yaml);
        same(stack, read(yaml));
        YamlConfiguration again = YamlConfiguration.loadConfiguration(new StringReader(yaml));
        same(stack, again.getItemStack("raw"));
        ItemStack other = new ItemStack(Material.DIAMOND_SWORD);
        other.setItemMeta((ItemMeta) again.get("meta"));
        same(stack, other);
    }

    /** The form in which Paper has written stacks since 1.21.5. */
    public static void presentFilesOfPaperAreRead() {
        ItemStack stack = read("""
                item:
                  ==: org.bukkit.inventory.ItemStack
                  DataVersion: %d
                  id: minecraft:diamond_sword
                  count: 1
                  components:
                    minecraft:custom_name: '{text:"",extra:[{text:"Blade",color:"gold",italic:0b,bold:0b,underlined:0b,strikethrough:0b,obfuscated:0b}]}'
                    minecraft:enchantments: '{"minecraft:sharpness":7}'
                    minecraft:unbreakable: '{}'
                    minecraft:damage: '3'
                  schema_version: 1
                """.formatted(Values.current().dataVersion()));
        same("\u00a76Blade", stack.getItemMeta().getDisplayName());
        same(7, stack.getEnchantmentLevel(Enchantment.SHARPNESS));
        same((short) 3, stack.getDurability());
    }

    /** The form of Bukkit and Paper up to 1.21.4, with a meta of its own. */
    public static void olderFilesOfPaperAreRead() {
        ItemStack stack = read("""
                item:
                  ==: org.bukkit.inventory.ItemStack
                  v: 3700
                  type: DIAMOND_SWORD
                  amount: 1
                  meta:
                    ==: ItemMeta
                    meta-type: UNSPECIFIC
                    display-name: '{"text":"","extra":[{"text":"Blade","color":"gold","italic":false}]}'
                    lore:
                    - '{"text":"one","color":"gray"}'
                    - '"two"'
                    enchants:
                      DAMAGE_ALL: 7
                      minecraft:unbreaking: 3
                    attribute-modifiers:
                      GENERIC_ATTACK_DAMAGE:
                      - ==: org.bukkit.attribute.AttributeModifier
                        amount: 5.0
                        name: x
                        slot: HAND
                        uuid: 00000000-0000-0001-0000-000000000002
                        operation: 0
                    ItemFlags:
                    - HIDE_ENCHANTS
                    - HIDE_POTION_EFFECTS
                    Unbreakable: true
                    Damage: 10
                    custom-model-data: 4
                    repair-cost: 2
                    PublicBukkitValues:
                      a:b: 5i
                      a:c: text
                      a:d: 1b
                """);
        ItemMeta meta = stack.getItemMeta();
        same("\u00a76Blade", meta.getDisplayName());
        same(List.of("\u00a77one", "two"), meta.getLore());
        same(Map.of(Enchantment.SHARPNESS, 7, Enchantment.UNBREAKING, 3), meta.getEnchants());
        same(5.0, meta.getAttributeModifiers(Attribute.ATTACK_DAMAGE).iterator().next().getAmount());
        holds(meta.hasItemFlag(ItemFlag.HIDE_ENCHANTS) && meta.hasItemFlag(ItemFlag.HIDE_ADDITIONAL_TOOLTIP), "flags");
        holds(meta.isUnbreakable() && meta.getCustomModelData() == 4, "properties");
        same((short) 10, stack.getDurability());
        same(5, meta.getPersistentDataContainer().get(new NamespacedKey("a", "b"), PersistentDataType.INTEGER));
        same((byte) 1, meta.getPersistentDataContainer().get(new NamespacedKey("a", "d"), PersistentDataType.BYTE));
    }

    public static void olderKindsOfMetaAreRead() {
        ItemStack leather = read("""
                item:
                  ==: org.bukkit.inventory.ItemStack
                  v: 2586
                  type: LEATHER_CHESTPLATE
                  meta:
                    ==: ItemMeta
                    meta-type: LEATHER_ARMOR
                    color:
                      ==: Color
                      RED: 1
                      BLUE: 2
                      GREEN: 3
                """);
        same(Color.fromRGB(1, 3, 2), ((LeatherArmorMeta) leather.getItemMeta()).getColor());
        ItemStack potion = read("""
                item:
                  ==: org.bukkit.inventory.ItemStack
                  v: 3700
                  type: POTION
                  meta:
                    ==: ItemMeta
                    meta-type: POTION
                    potion-type: minecraft:strong_swiftness
                    custom-effects:
                    - ==: PotionEffect
                      effect: minecraft:speed
                      duration: 100
                      amplifier: 2
                      ambient: false
                      has-particles: true
                      has-icon: true
                """);
        same(PotionType.STRONG_SWIFTNESS, ((PotionMeta) potion.getItemMeta()).getBasePotionType());
        same(2, ((PotionMeta) potion.getItemMeta()).getCustomEffects().get(0).getAmplifier());
        ItemStack skull = read("""
                item:
                  ==: org.bukkit.inventory.ItemStack
                  v: 3700
                  type: PLAYER_HEAD
                  meta:
                    ==: ItemMeta
                    meta-type: SKULL
                    skull-owner:
                      ==: PlayerProfile
                      uniqueId: 00000000-0000-0001-0000-000000000002
                      name: Steve
                      properties:
                      - name: textures
                        value: dg==
                """);
        same("Steve", ((SkullMeta) skull.getItemMeta()).getOwner());
        holds(((SkullMeta) skull.getItemMeta()).getPlayerProfile().hasTextures(), "the skin is gone");
        same(Material.SHORT_GRASS, read("""
                item:
                  ==: org.bukkit.inventory.ItemStack
                  v: 3465
                  type: GRASS
                """).getType());
    }

    public static void bytesKeepEverything() {
        ItemStack stack = rich();
        same(stack, ItemStack.deserializeBytes(stack.serializeAsBytes()));
        ItemStack[] several = {stack, new ItemStack(Material.STONE, 5), ItemStack.empty()};
        same(several, ItemStack.deserializeItemsFromBytes(ItemStack.serializeItemsAsBytes(several)));
        fails(IllegalArgumentException.class, () -> ItemStack.empty().serializeAsBytes());
        fails(IllegalArgumentException.class, () -> ItemStack.deserializeBytes(new byte[] {1, 2, 3}));
        byte[] newer = StackStorage.compress(NbtWriter.file(
                (Compound) Snbt.parse("{DataVersion:99999,id:'minecraft:stone',count:1}")));
        fails(IllegalArgumentException.class, () -> ItemStack.deserializeBytes(newer));
    }

    public static void jsonKeepsEverything() {
        ItemStack stack = rich();
        JsonObject json = Bukkit.getUnsafe().serializeItemAsJson(stack);
        same("minecraft:diamond_sword", json.get("id").getAsString());
        same(stack, Bukkit.getUnsafe().deserializeItemFromJson(json));
    }

    private static ItemStack fromBytes(String snbt) {
        return ItemStack.deserializeBytes(StackStorage.compress(NbtWriter.file((Compound) Snbt.parse(snbt))));
    }

    /** Items from before 1.20.5 have a tag instead of components. */
    public static void bytesOfOldVersionsAreRead() {
        ItemStack stack = fromBytes("""
                {DataVersion:3700,id:"minecraft:diamond_sword",Count:1b,tag:{Damage:5,Unbreakable:1b,HideFlags:1,
                display:{Name:'{"text":"Blade","color":"gold","italic":false}',Lore:['{"text":"one"}'],color:255},
                Enchantments:[{id:"minecraft:sharpness",lvl:7s}],CustomModelData:3,own:{x:1},
                AttributeModifiers:[{AttributeName:"generic.attack_damage",Amount:2.0d,Operation:0,Slot:"mainhand",
                UUID:[I;0,1,0,2],Name:"x"}],PublicBukkitValues:{"a:b":5}}}""");
        ItemMeta meta = stack.getItemMeta();
        same("\u00a76Blade", meta.getDisplayName());
        same(List.of("one"), meta.getLore());
        same(7, meta.getEnchantLevel(Enchantment.SHARPNESS));
        holds(meta.isUnbreakable() && meta.hasItemFlag(ItemFlag.HIDE_ENCHANTS) && meta.getCustomModelData() == 3, "tag");
        same(5, meta.getPersistentDataContainer().get(new NamespacedKey("a", "b"), PersistentDataType.INTEGER));
        same((short) 5, stack.getDurability());
        same(1, meta.getAttributeModifiers(Attribute.ATTACK_DAMAGE).size());
        holds(meta.getAsString().contains("own:{x:1}"), meta.getAsString());
    }

    /** Kept next to what the converters of the game make of the same items. */
    public static void itemsOfAllVersionsAreRead() throws IOException {
        try (InputStream in = StorageChecks.class.getResourceAsStream("old-items.txt")) {
            for (String line : new String(in.readAllBytes(), StandardCharsets.UTF_8).lines().toList()) {
                if (((Compound) Snbt.parse(line)).integer("DataVersion", 0) > Values.current().dataVersion()) {
                    continue;
                }
                ItemStack stack = fromBytes(line);
                holds(!stack.isEmpty(), line);
                Check.written("old", Snbt.parse(line));
                Check.written("item", Stacks.toTemplate(stack));
            }
        }
    }

    /** From 1.20.5 to 1.21.4 components had other forms. */
    public static void bytesOfTheFirstComponentsAreRead() {
        ItemStack stack = fromBytes("""
                {DataVersion:3955,id:"minecraft:diamond_sword",count:1,components:{
                "minecraft:custom_name":'{"text":"Blade","color":"gold"}',"minecraft:lore":['"one"'],
                "minecraft:enchantments":{levels:{"minecraft:sharpness":7},show_in_tooltip:0b},
                "minecraft:unbreakable":{show_in_tooltip:0b},"minecraft:custom_model_data":3,
                "minecraft:fire_resistant":{},"minecraft:attribute_modifiers":{modifiers:[{type:
                "minecraft:generic.attack_damage",id:"a:b",amount:2.0d,operation:"add_value"}]}}}""");
        ItemMeta meta = stack.getItemMeta();
        same("\u00a76Blade", meta.getDisplayName());
        same(7, meta.getEnchantLevel(Enchantment.SHARPNESS));
        holds(meta.hasItemFlag(ItemFlag.HIDE_ENCHANTS) && meta.hasItemFlag(ItemFlag.HIDE_UNBREAKABLE), "flags");
        same(3, meta.getCustomModelData());
        same(1, meta.getAttributeModifiers(Attribute.ATTACK_DAMAGE).size());
        holds(meta.hasDamageResistant() || Values.current().host().pack().tags("damage_type").isEmpty(), "it burns");
    }

    public static void unknownComponentsDoNotLoseTheItem() {
        ItemStack stack = fromBytes("{DataVersion:" + Values.current().dataVersion()
                + ",id:'minecraft:stone',count:2,components:{'minecraft:max_stack_size':'x','a:b':{},"
                + "'minecraft:damage':1}}");
        same(2, stack.getAmount());
        same("{\"minecraft:damage\":1}", stack.getItemMeta().getAsString());
    }

    public static void packedTagsOfOldMetaAreRead() {
        needsPack();
        String internal = Base64.getEncoder().encodeToString(StackStorage.compress(
                NbtWriter.file((Compound) Snbt.parse("{own:{x:1}}"))));
        ItemStack stack = read("""
                item:
                  ==: org.bukkit.inventory.ItemStack
                  v: 3465
                  type: STONE
                  meta:
                    ==: ItemMeta
                    meta-type: UNSPECIFIC
                    display-name: '"x"'
                    internal: %s
                """.formatted(internal));
        same("{\"minecraft:custom_data\":{own:{x:1}},\"minecraft:custom_name\":\"x\"}", stack.getItemMeta().getAsString());
    }
}
