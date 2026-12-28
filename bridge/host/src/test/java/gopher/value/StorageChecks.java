package gopher.value;

import static gopher.value.Check.fails;
import static gopher.value.Check.holds;
import static gopher.value.Check.needsPack;
import static gopher.value.Check.patch;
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
import org.bukkit.configuration.serialization.ConfigurationSerialization;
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

    private static final String BLADE = "id:'minecraft:diamond_sword',components:{'minecraft:custom_name':'Blade'}";

    private static String inside(String item) {
        return Values.current().protocol() <= 774 ? "{count:1," + item + "}" : "{" + item + "}";
    }

    /** Boxes and bundles in old files keep their content, which is as old as they are. */
    public static void itemsInsideOldItemsAreUpgraded() {
        String box = "{'minecraft:container':[{slot:3,item:" + inside(BLADE) + "}]}";
        patch(box, fromBytes("""
                {DataVersion:3700,id:"minecraft:shulker_box",Count:1b,tag:{BlockEntityTag:{Items:[{Slot:3b,
                id:"minecraft:diamond_sword",Count:1b,tag:{display:{Name:'{"text":"Blade"}'}}}]}}}"""));
        patch(box, fromBytes("""
                {DataVersion:3955,id:"minecraft:shulker_box",count:1,components:{"minecraft:container":[{slot:3,
                item:{id:"minecraft:diamond_sword",count:1,components:{"minecraft:custom_name":'{"text":"Blade"}'}}}]}}"""));
        String chain = inside("id:'minecraft:iron_chain'");
        patch("{'minecraft:bundle_contents':[" + chain + "]}", fromBytes("""
                {DataVersion:3955,id:"minecraft:bundle",count:1,components:{"minecraft:bundle_contents":[
                {id:"minecraft:chain",count:1},{id:"minecraft:nothing",count:1}]}}"""));
        patch("{'minecraft:charged_projectiles':[" + inside("id:'minecraft:arrow',components:{'minecraft:lore':[a]}")
                + "]}", fromBytes("""
                {DataVersion:4189,id:"minecraft:crossbow",count:1,components:{"minecraft:charged_projectiles":[
                {id:"minecraft:arrow",count:1,components:{"minecraft:lore":['"a"']}}]}}"""));
    }

    /** One broken item in a box must not empty the box. */
    public static void brokenContentLosesOnlyItself() {
        String start = "{DataVersion:" + Values.current().dataVersion() + ",count:1,id:";
        patch("{'minecraft:container':[{slot:3,item:" + inside(BLADE) + "}]}", fromBytes(start
                + "'minecraft:shulker_box',components:{'minecraft:container':[{slot:0,item:{id:'a:b'}},{slot:3,item:{"
                + "id:'minecraft:diamond_sword',components:{'minecraft:custom_name':Blade,'minecraft:damage':x}}}]}}"));
        patch("{'minecraft:enchantments':{'minecraft:sharpness':3}}", fromBytes(start
                + "'minecraft:diamond_sword',components:{'minecraft:enchantments':{'a:b':1,'minecraft:sharpness':3}}}"));
        patch("{'minecraft:custom_data':{a:1},'minecraft:unbreakable':{}}", fromBytes("""
                {DataVersion:3700,id:"minecraft:diamond_sword",Count:1b,tag:{a:1,Unbreakable:1b,Enchantments:[1],
                AttributeModifiers:[{Amount:1.0d}],CanDestroy:[1],display:{Name:3}}}"""));
    }

    public static void rareTagsOfOldItemsAreKept() {
        patch("{'minecraft:axolotl/variant':gold,'minecraft:bucket_entity_data':{Health:14.0f}}",
                fromBytes("{DataVersion:3700,id:'minecraft:axolotl_bucket',Count:1b,tag:{Variant:2,Health:14.0f}}"));
        patch("{'minecraft:tropical_fish/base_color':yellow,'minecraft:tropical_fish/pattern':stripey,"
                + "'minecraft:tropical_fish/pattern_color':yellow}", fromBytes("{DataVersion:3955,count:1,"
                + "id:'minecraft:tropical_fish_bucket',components:{'minecraft:bucket_entity_data':{BucketVariantTag:67371265}}}"));
        patch("{'minecraft:suspicious_stew_effects':[{id:'minecraft:speed',duration:100}]}", fromBytes(
                "{DataVersion:3700,id:'minecraft:suspicious_stew',Count:1b,tag:{effects:[{id:'minecraft:speed',duration:100}]}}"));
        patch("{'minecraft:can_break':{blocks:'minecraft:oak_stairs',state:{facing:north}}}", fromBytes(
                "{DataVersion:3700,id:'minecraft:stone',Count:1b,tag:{CanDestroy:['minecraft:oak_stairs[facing=north]']}}"));
        patch("{'minecraft:block_state':{level:'7',waterlogged:'true'}}", fromBytes(
                "{DataVersion:3700,id:'minecraft:light',Count:1b,tag:{BlockStateTag:{level:7,waterlogged:1b}}}"));
        patch("{'minecraft:enchantment_glint_override':1b}", fromBytes(
                "{DataVersion:3700,id:'minecraft:stick',Count:1b,tag:{Enchantments:[{}]}}"));
        patch("{'minecraft:attribute_modifiers':[{type:'minecraft:max_health',id:"
                + "'minecraft:00000000-0000-0001-0000-000000000002',amount:2.0d,operation:add_value}]}", fromBytes(
                "{DataVersion:2230,id:'minecraft:stick',Count:1b,tag:{AttributeModifiers:[{AttributeName:"
                        + "'generic.maxHealth',Amount:2.0d,Operation:0,UUIDMost:1L,UUIDLeast:2L}]}}"));
        patch("{'minecraft:profile':{id:[I;0,1,0,2],properties:[{name:textures,value:'dg=='}]}}", fromBytes(
                "{DataVersion:2230,id:'minecraft:player_head',Count:1b,tag:{SkullOwner:{Name:'longer than sixteen',"
                        + "Id:'00000000-0000-0001-0000-000000000002',Properties:{textures:[{Value:'dg=='}]}}}}"));
    }

    /** Where the names of types are missing, only the version pack knows them. */
    public static void dataOfBlocksAndEntitiesKeepsItsType() {
        needsPack();
        patch("{'minecraft:entity_data':{Small:1b,id:'minecraft:armor_stand'}}", fromBytes(
                "{DataVersion:3700,id:'minecraft:armor_stand',Count:1b,tag:{EntityTag:{Small:1b}}}"));
        patch("{'minecraft:block_entity_data':{Delay:20s,id:'minecraft:mob_spawner'}}", fromBytes(
                "{DataVersion:3700,id:'minecraft:spawner',Count:1b,tag:{BlockEntityTag:{Delay:20s}}}"));
        patch("{'minecraft:potion_contents':{custom_effects:[{id:'minecraft:slowness',duration:9,show_icon:1b}]}}",
                fromBytes("{DataVersion:3465,id:'minecraft:potion',Count:1b,tag:{CustomPotionEffects:[{Id:2,Duration:9}]}}"));
    }

    /** Keys that mean something on one item belong to a plugin on any other. */
    public static void tagsOfPluginsStayCustomData() {
        String tag = "{author:a,title:t,Items:[x],map:3,effects:[1],Potion:p,instrument:i,Variant:4}";
        patch("{'minecraft:custom_data':" + tag + "}",
                fromBytes("{DataVersion:3700,id:'minecraft:diamond_sword',Count:1b,tag:" + tag + "}"));
    }

    private static ItemStack withMeta(String type, String meta) {
        return read("item:\n  ==: org.bukkit.inventory.ItemStack\n  v: 3700\n  type: " + type
                + "\n  meta:\n    ==: ItemMeta\n    " + meta.strip().replace("\n", "\n    ") + "\n");
    }

    public static void oddFilesLoseOnlyWhatIsOdd() {
        patch("{'minecraft:custom_name':x,'minecraft:enchantments':{'minecraft:sharpness':255,'minecraft:unbreaking':3}}",
                withMeta("DIAMOND_SWORD", """
                meta-type: UNSPECIFIC
                display-name: '"x"'
                enchants:
                  DAMAGE_ALL: 1000
                  DURABILITY: 3
                  NOTHING: 1
                ItemFlags:
                - HIDE_NOTHING
                rarity: STRANGE
                """));
        ItemMeta plain = withMeta("STONE", """
                meta-type: UNSPECIFIC
                display-name: '[Sword]'
                lore:
                - '["a"] b'
                - '[1]'
                """).getItemMeta();
        same("[Sword]", plain.getDisplayName());
        same(List.of("[\"a\"] b", "1"), plain.getLore());
        patch("{'minecraft:entity_data':{Invisible:1b,Small:1b,id:'minecraft:armor_stand'}}", withMeta("ARMOR_STAND", """
                meta-type: ARMOR_STAND
                invisible: true
                small: true
                marker: false
                """));
        String skin = Base64.getEncoder().encodeToString(StackStorage.compress(NbtWriter.file((Compound) Snbt.parse(
                "{SkullProfile:{Id:[I;0,1,0,2],Name:Steve,Properties:{textures:[{Value:'dg=='}]}}}"))));
        holds(((SkullMeta) withMeta("PLAYER_HEAD", """
                meta-type: SKULL
                skull-owner: Steve
                internal: %s
                """.formatted(skin)).getItemMeta()).getPlayerProfile().hasTextures(), "the skin is gone");
    }

    /** Without the item around it nothing else says how old a meta is. */
    public static void metaKnowsItsVersion() {
        ItemStack stack = new ItemStack(Material.APPLE);
        ItemMeta meta = stack.getItemMeta();
        meta.setMaxStackSize(5);
        same(Values.current().dataVersion(), meta.serialize().get("DataVersion"));
        stack.setItemMeta((ItemMeta) ConfigurationSerialization.deserializeObject(Map.of("==", "ItemMeta",
                "meta-type", "UNSPECIFIC", "DataVersion", 3955, "components",
                Map.of("minecraft:item_name", "'\"x\"'", "minecraft:custom_model_data", "3"))));
        patch("{'minecraft:item_name':x,'minecraft:custom_model_data':{floats:[3.0f]}}", stack);
    }
}
